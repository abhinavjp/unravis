package blackbox

// Backlog: BL-697.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type autoRig struct {
	t   *testing.T
	cfg Config
	now time.Time
	a   *autoSnap
	// made is the options of every bundle asked for; fail is what the fake answers.
	made []BundleOptions
	fail error
}

func newAutoRig(t *testing.T, set AutoSnapshotSettings) *autoRig {
	cfg, now := bundleRig(t)
	logRig(t, nil, nil, nil)
	cfg.AutoSnapshot = &set
	r := &autoRig{t: t, cfg: cfg, now: now}
	r.restart()
	return r
}

// restart is a new recorder on the same folder.
func (r *autoRig) restart() {
	r.t.Helper()
	if r.a != nil {
		r.a.close()
	}
	r.a = newAutoSnap(r.cfg, tinyDisk{free: 900 << 20}, nil)
	real := r.a.make
	r.a.make = func(c Config, now time.Time, o BundleOptions) (BundleResult, error) {
		r.made = append(r.made, o)
		if r.fail != nil {
			return BundleResult{}, r.fail
		}
		o.BytesPerSecond = 0
		return real(c, now, o)
	}
}

// round is one recorder round after d, with the work it starts waited for.
func (r *autoRig) round(d time.Duration, s Sample) {
	r.t.Helper()
	r.now = r.now.Add(d)
	r.a.tick(r.now, 50, true)
	r.wait()
	r.a.sample(r.now, &s)
}

func (r *autoRig) wait() {
	r.a.mu.Lock()
	run := r.a.running
	r.a.mu.Unlock()
	if run != nil {
		<-run
	}
}

func (r *autoRig) status() *AutoSnapshotStatus { return ReadAutoSnapshots(r.cfg) }

func dumpSample(name string, at time.Time) Sample {
	return Sample{Dumps: &DumpsGroup{Dumps: []DumpEntry{{Name: name, Size: 1, MTime: at, Target: dumpTarget(name)}}}}
}

func svcSample(n uint32) Sample {
	return Sample{Services: &ServicesGroup{Items: []ServiceRow{{Name: "W3SVC", State: ServiceRunning, Restarts: n}}}}
}

func blockSample(n float64) Sample {
	return Sample{SQLHost: &SQLHostGroup{Instances: []SQLHostInstance{{Instance: "MSSQLSERVER", ProcessesBlocked: &n}}}}
}

func TestBL697AutoSnapshotIsOffUnlessAsked(t *testing.T) {
	cfg, _ := bundleRig(t)
	for _, set := range []*AutoSnapshotSettings{nil, {}, {SQLBlockingMinutes: 9}} {
		cfg.AutoSnapshot = set
		if newAutoSnap(cfg, nil, nil) != nil || ReadAutoSnapshots(cfg) != nil {
			t.Fatalf("%+v turned something on", set)
		}
	}
	var none *autoSnap // every call is safe when nothing is on
	none.tick(time.Now(), 1, true)
	none.sample(time.Now(), &Sample{})
	none.close()
	// Each trigger on its own: the other three do nothing.
	r := newAutoRig(t, AutoSnapshotSettings{CrashDump: true})
	r.round(0, svcSample(0))
	r.round(15*time.Second, svcSample(1))
	r.round(5*time.Minute, blockSample(3))
	r.round(5*time.Minute, blockSample(3))
	r.round(2*time.Minute, Sample{Volumes: []VolumeFree{{D: "E", P: 1}}})
	r.round(2*time.Minute, Sample{})
	if len(r.made) != 0 {
		t.Fatalf("made %+v", r.made)
	}
}

func TestBL697AutoSnapshotCrashDump(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{CrashDump: true})
	old := r.now.Add(-time.Hour)
	r.round(0, dumpSample("old.exe.1.dmp", old))
	r.round(2*time.Minute, dumpSample("old.exe.1.dmp", old))
	at := r.now.Add(10 * time.Second)
	r.round(15*time.Second, dumpSample("w3wp.exe.77.dmp", at))
	r.round(15*time.Second, dumpSample("w3wp.exe.77.dmp", at))
	if len(r.made) != 0 {
		t.Fatal("it must wait for triggers that come together")
	}
	r.round(time.Minute, dumpSample("w3wp.exe.77.dmp", at))
	if len(r.made) != 1 {
		t.Fatalf("%d bundles", len(r.made))
	}
	it := r.status().Items[0]
	if it.Result != AutoMade || it.Name == "" || it.Bytes == 0 || it.Gone || len(it.Triggers) != 1 || it.Triggers[0] != (AutoTrigger{AutoCrashDump, "w3wp"}) {
		t.Fatalf("%+v", it)
	}
	// The bundle itself says what set it off, inside and beside the zip.
	zip := filepath.Join(r.cfg.Folder, SnapshotsDir, it.Name)
	var in, out BundleManifest
	_ = json.Unmarshal([]byte(readZip(t, zip+".zip")["bundle-manifest.json"]), &in)
	raw, _ := os.ReadFile(zip + ".manifest.json") //nolint:gosec // G304: a file this test made
	_ = json.Unmarshal(raw, &out)
	if len(in.Triggers) != 1 || in.Triggers[0].Kind != AutoCrashDump || !slices.Equal(in.Triggers, out.Triggers) {
		t.Fatalf("in %+v, beside %+v", in.Triggers, out.Triggers)
	}
	// Neither the same dump nor a restart of the recorder fires again, also long after the quiet time.
	r.restart()
	r.round(2*time.Hour, dumpSample("w3wp.exe.77.dmp", at))
	r.round(2*time.Minute, dumpSample("w3wp.exe.77.dmp", at))
	if len(r.made) != 1 {
		t.Fatal("an old dump fired again after a restart")
	}
	// A dump written while the recorder was down (the crash of the whole server) is new.
	down := r.now.Add(time.Minute)
	r.restart()
	r.round(5*time.Minute, dumpSample("MEMORY.dmp", down))
	r.round(time.Minute, Sample{})
	if len(r.made) != 2 || r.status().Items[0].Triggers[0].Subject != "" {
		t.Fatalf("%d bundles, %+v", len(r.made), r.status().Items[0])
	}
}

func TestBL697AutoSnapshotOneBundleForAStorm(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{ServiceRestart: true, CrashDump: true})
	r.round(0, svcSample(0))
	r.round(15*time.Second, dumpSample("w3wp.exe.1.dmp", r.now.Add(15*time.Second)))
	for i := uint32(1); i <= 80; i++ { // a service that restarts every 15 seconds for 20 minutes
		r.round(15*time.Second, svcSample(i))
	}
	if len(r.made) != 1 || len(r.made[0].Triggers) != 2 {
		t.Fatalf("made %+v", r.made)
	}
	r.round(15*time.Second, svcSample(80))
	if it := r.status().Items[0]; it.HeldBack < 70 {
		t.Fatalf("the ones held back are not counted: %+v", it)
	}
	// The quiet time survives a restart, and ends.
	r.restart()
	r.round(15*time.Second, svcSample(0))
	r.round(15*time.Second, svcSample(1))
	r.round(2*time.Minute, svcSample(1))
	if len(r.made) != 1 {
		t.Fatal("a restart of the recorder ended the quiet time")
	}
	r.round(30*time.Minute, svcSample(2))
	r.round(time.Minute, svcSample(2))
	if len(r.made) != 2 {
		t.Fatalf("%d bundles after the quiet time", len(r.made))
	}
	// An attempt that failed starts the quiet time too.
	r.fail = errors.New("disk on fire at C:\\secret")
	r.round(31*time.Minute, svcSample(3))
	r.round(time.Minute, svcSample(4))
	r.round(time.Minute, svcSample(5))
	r.round(time.Minute, svcSample(5))
	it := r.status().Items[0]
	if len(r.made) != 3 || it.Result != AutoFailed || it.Reason != "other" || it.HeldBack == 0 {
		t.Fatalf("%d, %+v", len(r.made), it)
	}
	if raw, _ := os.ReadFile(autoStatePath(r.cfg.Folder)); strings.Contains(string(raw), "secret") {
		t.Fatal("error text was kept")
	}
}

func TestBL697AutoSnapshotLowDiskNeverMakesItWorse(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{LowDisk: true})
	vol := func(p float64) Sample { return Sample{Volumes: []VolumeFree{{D: "E", P: 3}, {D: "F", P: p}}} }
	limit := float64(r.cfg.MinFreePercent)
	r.round(0, vol(50)) // E is already low when the trigger is switched on: not new
	r.round(time.Minute, vol(50))
	r.round(2*time.Minute, vol(limit+4))
	r.round(time.Minute, vol(limit+4))
	if len(r.made) != 1 || !slices.Equal(r.made[0].Triggers, []AutoTrigger{{AutoLowDisk, "F"}}) {
		t.Fatalf("%+v", r.made)
	}
	// It stays low, wobbles, and the recorder restarts: once is enough.
	r.round(time.Hour, vol(limit+5.5))
	r.restart()
	r.round(time.Hour, vol(limit+4))
	r.round(time.Minute, vol(limit+4))
	if len(r.made) != 1 {
		t.Fatal("the same shortage fired twice")
	}
	r.round(time.Hour, vol(50))
	r.round(time.Hour, vol(1))
	r.round(time.Minute, vol(1))
	if len(r.made) != 2 {
		t.Fatal("a new shortage must fire")
	}

	// The recordings drive itself is short: nothing is written, and the reason is kept. The recorder is paused, so no sample comes.
	dir := filepath.Join(r.cfg.Folder, SnapshotsDir)
	count := func() int { e, _ := os.ReadDir(dir); return len(e) }
	for _, c := range []struct {
		disk   DiskSpace
		reason SnapshotReason
	}{{tinyDisk{free: 60 << 20}, SnapDriveFull}, {errDisk{}, SnapNoReading}} {
		r.restart()
		r.a.disk = c.disk
		r.now = r.now.Add(time.Hour)
		r.a.tick(r.now, 50, true)
		r.wait()
		before := count()
		put(t, filepath.Join(r.cfg.Folder, "bb-"+r.now.UTC().Format("20060102-15")+".ndjson"), []byte("{}\n"))
		for i := 0; i < 8; i++ {
			r.now = r.now.Add(15 * time.Second)
			r.a.tick(r.now, 6, true)
			r.wait()
		}
		it := r.status().Items[0]
		if it.Result != AutoSkipped || it.Reason != string(c.reason) || it.Name != "" || count() != before {
			t.Fatalf("%s: %+v, files %d then %d", c.reason, it, before, count())
		}
	}
}

func TestBL697AutoSnapshotSQLBlocking(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{SQLBlocking: true, SQLBlockingMinutes: 3})
	run := func(minutes int, n float64) {
		for i := 0; i < minutes*4; i++ {
			r.round(15*time.Second, blockSample(n))
		}
	}
	run(2, 1)
	r.round(15*time.Second, blockSample(0))
	run(2, 1) // two short blocks are not one long one
	r.round(5*time.Minute, Sample{})
	run(2, 1) // nor is a block on both sides of a stretch with no reading
	if len(r.made) != 0 {
		t.Fatal("fired on short blocks")
	}
	run(3, 2)
	if len(r.made) != 1 || r.made[0].Triggers[0] != (AutoTrigger{AutoSQLBlocking, "MSSQLSERVER"}) {
		t.Fatalf("%+v", r.made)
	}
	r.restart()
	run(60, 2)
	if len(r.made) != 1 {
		t.Fatal("the same block fired twice")
	}
	r.round(15*time.Second, blockSample(0))
	run(5, 1)
	if len(r.made) != 2 {
		t.Fatal("the next long block must fire")
	}
}

func TestBL697AutoSnapshotKeepsFiveAndNeverAPersonsBundle(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{ServiceRestart: true})
	// A person's own bundles, one with a name just like an automatic one.
	for _, n := range []string{"case-1", "auto-20200101-000000"} {
		if _, err := MakeBundle(r.cfg, r.now, BundleOptions{Since: time.Hour, Out: n}); err != nil {
			t.Fatal(err)
		}
	}
	for i := uint32(0); i < 8; i++ {
		// The hour files of the rig must still be in the window of each bundle.
		name := "bb-" + r.now.Add(32*time.Minute).UTC().Format("20060102-15") + ".ndjson"
		put(t, filepath.Join(r.cfg.Folder, name), []byte("{}\n"))
		r.round(31*time.Minute, svcSample(i))
		r.round(time.Minute, svcSample(i))
	}
	dir := filepath.Join(r.cfg.Folder, SnapshotsDir)
	files := listAutoFiles(dir)
	if len(r.made) != 7 || len(files) != autoKeep {
		t.Fatalf("%d made, %d kept", len(r.made), len(files))
	}
	st := r.status()
	if st.Items[0].Gone || files[autoKeep-1].name != st.Items[0].Name || !st.Items[6].Gone {
		t.Fatalf("the oldest must go, the newest stay: %+v", st.Items)
	}
	for _, n := range []string{"case-1.zip", "auto-20200101-000000.zip", "auto-20200101-000000.manifest.json"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("a person's bundle was removed: %v", err)
		}
	}
	// The size limit counts too, and the one just made is never the one that goes.
	big, err := os.OpenFile(filepath.Join(dir, files[2].name+".zip"), os.O_WRONLY, 0) //nolint:gosec // G304: a file this test made
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(autoKeepBytes); err != nil { // a sparse file
		t.Fatal(err)
	}
	_ = big.Close()
	pruneAuto(dir, files[4].name)
	if left := listAutoFiles(dir); len(left) != 2 || left[1].name != files[4].name {
		t.Fatalf("%+v", left)
	}
	if n := removeAutoSnapshots(dir); n != 2 {
		t.Fatalf("removed %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "case-1.zip")); err != nil {
		t.Error("uninstall took a person's bundle")
	}
}

func TestBL697AutoSnapshotCleansUpAfterACrashAndAStop(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{ServiceRestart: true})
	dir := filepath.Join(r.cfg.Folder, SnapshotsDir)
	st := autoState{Version: 1, Making: "auto-20261126-122900", MakingAt: r.now, Pending: []AutoTrigger{{Kind: AutoServiceRestart, Subject: "W3SVC"}}, PendingAt: r.now}
	raw, _ := json.Marshal(st)
	if _, err := makeSnapshotsDir(r.cfg.Folder); err != nil {
		t.Fatal(err)
	}
	plant := func() {
		put(t, filepath.Join(dir, st.Making+".zip"), []byte("half a zip"))
		put(t, filepath.Join(dir, st.Making+".manifest.json"), nil)
		put(t, autoStatePath(r.cfg.Folder), raw)
	}
	plant()
	r.a = nil
	r.restart()
	r.round(0, svcSample(0))
	r.round(5*time.Minute, svcSample(0))
	if it := r.status().Items[0]; len(r.made) != 0 || it.Result != AutoFailed || it.Reason != autoReasonInterrupted {
		t.Fatalf("made %d, %+v", len(r.made), it)
	}
	if _, err := os.Stat(filepath.Join(dir, st.Making+".zip")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the half bundle is still there")
	}

	// Stopping the recorder while a bundle is made ends it at once and leaves nothing.
	r.a.close()
	r.a = newAutoSnap(r.cfg, tinyDisk{free: 900 << 20}, nil)
	entered := make(chan struct{})
	real := r.a.make
	r.a.make = func(c Config, now time.Time, o BundleOptions) (BundleResult, error) {
		close(entered)
		<-o.Stop
		return real(c, now, o)
	}
	later := r.now.Add(time.Hour)
	s := svcSample(0)
	r.a.sample(later, &s)
	s = svcSample(1)
	r.a.sample(later, &s)
	r.a.tick(later, 50, true)
	r.wait()
	r.a.tick(later.Add(time.Minute), 50, true)
	<-entered
	r.a.sample(later.Add(time.Minute), &s) // the tick never waits for the bundle
	s = svcSample(2)
	r.a.sample(later.Add(time.Minute), &s)
	r.a.close()
	it := r.status().Items[0]
	if it.Reason != string(SnapStopped) || it.HeldBack != 1 || len(listAutoFiles(dir)) != 0 {
		t.Fatalf("%+v", it)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatalf("left behind: %v", ents)
	}
	// A damaged list is said, and never stops the recorder or fires on old things.
	put(t, autoStatePath(r.cfg.Folder), []byte("{half"))
	if !r.status().Unreadable {
		t.Fatal("a list that cannot be read must say so")
	}
	r.restart()
	r.round(3*time.Hour, svcSample(5))
	if len(r.made) != 0 {
		t.Fatal("fired on an old restart count")
	}
	// A trigger that waited while the recorder was down for hours is not worth a bundle of the wrong hour.
	st = autoState{Version: 1, Pending: st.Pending, PendingAt: r.now}
	raw, _ = json.Marshal(st)
	r.a.close()
	put(t, autoStatePath(r.cfg.Folder), raw)
	r.a = nil
	r.restart()
	r.round(3*time.Hour, svcSample(0))
	if it := r.status().Items[0]; len(r.made) != 0 || it.Result != AutoSkipped || it.Reason != autoReasonLate {
		t.Fatalf("%+v", it)
	}
}

func TestBL697AutoSnapshotStatusIsClosedWords(t *testing.T) {
	in := &AutoSnapshotStatus{On: []string{AutoCrashDump, "SELECT 1"}, NotWatched: []string{"x"}, SQLBlockingMinutes: 9999, Items: []AutoSnapshot{
		{Result: AutoMade, Name: `..\..\hunter2`, Reason: "password hunter2", Bytes: -4, Triggers: []AutoTrigger{{Kind: "SELECT 1"}, {Kind: AutoLowDisk, Subject: `CORP\hunter2 x`}}},
		{Result: "hunter2"},
	}}
	out := CleanAutoSnapshots(in)
	raw, _ := json.Marshal(out)
	text := string(raw) + strings.Join(AutoSnapshotLines(out), "\n")
	if strings.Contains(text, "hunter2") || strings.Contains(text, "SELECT") || len(out.Items) != 1 || len(out.Items[0].Triggers) != 1 || out.SQLBlockingMinutes != 0 {
		t.Fatalf("%s", text)
	}
	// Every trigger and reason has plain words.
	for _, tr := range AutoTriggers() {
		if autoTriggerWords[tr] == "" {
			t.Errorf("%s has no words", tr)
		}
	}
	for _, reason := range autoReasons {
		if autoReasonWords[reason] == "" {
			t.Errorf("%s has no words", reason)
		}
	}
	off := false
	cfg := Default()
	cfg.AutoSnapshot = &AutoSnapshotSettings{CrashDump: true, LowDisk: true, SQLBlocking: true}
	cfg.Collectors = map[string]CollectorSetting{"host.dumps": {On: &off}}
	cfg.SQL = &SQLSettings{HostCounters: []string{"batchRequestsPerSec"}}
	if got := autoNotWatched(cfg); !slices.Equal(got, []string{AutoCrashDump, AutoSQLBlocking}) {
		t.Errorf("not watched: %v", got)
	}
}

// The recorder itself: a restart seen in the samples ends as a bundle that /status shows, and recording goes on meanwhile.
func TestBL697RecorderMakesTheBundle(t *testing.T) {
	cfg, now := bundleRig(t)
	logRig(t, nil, nil, nil)
	cfg.AutoSnapshot = &AutoSnapshotSettings{ServiceRestart: true}
	clock := now
	store, err := OpenStore(cfg.Folder, StoreOptions{Name: cfg.Name, IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	col := &svcCollector{}
	rec := NewRecorder(RecorderOptions{Config: cfg, Store: store, Collector: col, Disk: tinyDisk{free: 900 << 20}, RunID: "r1", Now: func() time.Time { return clock }})
	for i := 0; i < 12; i++ {
		if i == 3 {
			col.n = 1
		}
		clock = clock.Add(15 * time.Second)
		rec.Tick(clock)
		rec.auto.mu.Lock()
		run := rec.auto.running
		rec.auto.mu.Unlock()
		if run != nil {
			<-run
		}
	}
	doc := BuildStatusDoc(clock, cfg, store.Manifest(), rec.Status(clock), true)
	if doc.AutoSnapshots == nil || len(doc.AutoSnapshots.Items) != 1 || doc.AutoSnapshots.Items[0].Result != AutoMade {
		t.Fatalf("%+v", doc.AutoSnapshots)
	}
	if rec.seq != 12 {
		t.Fatalf("%d samples", rec.seq)
	}
	if err := rec.stop("stopped"); err != nil {
		t.Fatal(err)
	}
}

type svcCollector struct{ n uint32 }

func (c *svcCollector) Collect(time.Time) (Sample, error) { return svcSample(c.n), nil }
func (c *svcCollector) Close() error                      { return nil }

func BenchmarkBL697AutoSnapshotTick(b *testing.B) {
	cfg := Default()
	cfg.Folder = b.TempDir()
	cfg.AutoSnapshot = &AutoSnapshotSettings{CrashDump: true, ServiceRestart: true, LowDisk: true, SQLBlocking: true}
	a := newAutoSnap(cfg, tinyDisk{}, nil)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	zero := 0.0
	s := Sample{Dumps: &DumpsGroup{}, Services: &ServicesGroup{}, SQLHost: &SQLHostGroup{Instances: []SQLHostInstance{{Instance: "MSSQLSERVER", ProcessesBlocked: &zero}}}}
	for i := range 200 {
		s.Dumps.Dumps = append(s.Dumps.Dumps, DumpEntry{Name: "a.dmp", MTime: now.Add(-time.Duration(i) * time.Hour)})
	}
	for i := range 16 {
		s.Services.Items = append(s.Services.Items, ServiceRow{Name: fmt.Sprintf("svc%d", i)})
		s.Volumes = append(s.Volumes, VolumeFree{D: string(rune('D' + i)), P: 50})
	}
	b.ReportAllocs()
	for b.Loop() {
		a.tick(now, 50, true)
		a.sample(now, &s)
	}
	a.close()
}

// The settings verb: each trigger alone, off by default, the minutes kept or forgotten, and taken back by a roll-back.
func TestBL697AutoSnapshotSettingsChange(t *testing.T) {
	yes, no := true, false
	cfg := testConfig(t)
	set := func(c Config, trigger string, on *bool, minutes int) Config {
		t.Helper()
		out, err := ChangeOp{Verb: OpAutoSnapshot, Trigger: trigger, On: on, Minutes: minutes}.Apply(c)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	one := set(cfg, AutoLowDisk, &yes, 0)
	if !slices.Equal(one.AutoSnapshotOn(), []string{AutoLowDisk}) || len(cfg.AutoSnapshotOn()) != 0 {
		t.Fatalf("%v", one.AutoSnapshotOn())
	}
	two := set(set(one, AutoSQLBlocking, &yes, 12), AutoSQLBlocking, &yes, 0)
	if two.AutoSnapshotBlockingMinutes() != 12 || len(two.AutoSnapshotOn()) != 2 {
		t.Fatalf("%+v", two.AutoSnapshot)
	}
	if back := set(set(two, AutoSQLBlocking, &no, 0), AutoLowDisk, &no, 0); back.AutoSnapshot != nil {
		t.Fatalf("an empty block stays: %+v", back.AutoSnapshot)
	}
	if rolled, err := tunables(two, cfg); err != nil || rolled.AutoSnapshot != nil {
		t.Fatalf("%v %+v", err, rolled.AutoSnapshot)
	}
	for _, op := range []ChangeOp{{Verb: OpAutoSnapshot, Trigger: "x", On: &yes}, {Verb: OpAutoSnapshot, Trigger: AutoLowDisk}, {Verb: OpAutoSnapshot, Trigger: AutoSQLBlocking, On: &yes, Minutes: 121}} {
		if _, err := op.Apply(cfg); err == nil {
			t.Errorf("%+v was accepted", op)
		}
	}
}

func TestBL697DoctorJudgesAutoSnapshots(t *testing.T) {
	item := func(result, reason string) []AutoSnapshot { return []AutoSnapshot{{Result: result, Reason: reason}} }
	on := []string{AutoCrashDump}
	for _, c := range []struct {
		s    *AutoSnapshotStatus
		want string
	}{
		{nil, ""}, {&AutoSnapshotStatus{Items: item(AutoFailed, "other")}, ""}, // nothing is on: nothing to judge
		{&AutoSnapshotStatus{On: on}, autoDoctorReady},
		{&AutoSnapshotStatus{On: on, Items: item(AutoMade, "")}, autoDoctorReady},
		{&AutoSnapshotStatus{On: on, Unreadable: true}, autoDoctorUnreadable},
		{&AutoSnapshotStatus{On: on, NotWatched: on}, autoDoctorNotWatched},
		{&AutoSnapshotStatus{On: on, Items: item(AutoFailed, "other")}, autoDoctorFailed},
		{&AutoSnapshotStatus{On: on, Items: item(AutoFailed, string(SnapStopped))}, autoDoctorReady},
		{&AutoSnapshotStatus{On: on, Items: item(AutoSkipped, string(SnapDriveFull))}, autoDoctorDisk},
		{&AutoSnapshotStatus{On: on, Items: item(AutoSkipped, string(SnapTooBig))}, autoDoctorSkipped},
	} {
		got := judgeAutoSnapshots(c.s)
		if (got == nil) != (c.want == "") || (got != nil && got.Reason != c.want) {
			t.Errorf("%+v: %+v, want %q", c.s, got, c.want)
		}
	}
	forged := RebuildAutoDoctor(&DoctorAutoSnapshots{Reason: autoDoctorReady, Say: "hunter2", Fix: []string{"rm"}})
	if forged.Say == "hunter2" || len(forged.Fix) != 0 || RebuildAutoDoctor(&DoctorAutoSnapshots{Reason: "hunter2"}) != nil {
		t.Errorf("%+v", forged)
	}
	// A full run carries it, and it never changes the verdict.
	now := time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC)
	env := &sampledDoctorEnv{fakeDoctorEnv: healthyFakeDoctorEnv(now)}
	env.settings.Config.Folder = t.TempDir()
	verdict := RunDoctor(env, now).Verdict
	env.settings.Config.AutoSnapshot = &AutoSnapshotSettings{LowDisk: true}
	if rep := RunDoctor(env, now); rep.AutoSnapshots == nil || rep.AutoSnapshots.Reason != autoDoctorReady || rep.Verdict != verdict {
		t.Errorf("%+v, verdict %s then %s", rep.AutoSnapshots, verdict, rep.Verdict)
	}
}

// The largest bundle the recorder makes by itself, without the pace, to know what it costs.
func BenchmarkBL697LargestAutoBundle(b *testing.B) {
	cfg := Default()
	cfg.Name, cfg.Folder = "bench", b.TempDir()
	now := time.Date(2026, 11, 26, 12, 30, 0, 0, time.UTC)
	var body strings.Builder
	for i := 0; body.Len() < 49<<20; i++ {
		fmt.Fprintf(&body, `{"v":1,"seq":%d,"cpuPct":%d.%d,"mem":{"free":%d},"procs":[{"pid":%d,"name":"w3wp","cpuSec":%d.5}]}`+"\n", i, i*7%100, i%10, i*7919, i%9000, i*13%100000)
	}
	for _, h := range []string{"11", "12"} {
		if err := os.WriteFile(filepath.Join(cfg.Folder, "bb-20261126-"+h+".ndjson"), []byte(body.String()), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		res, err := MakeBundle(cfg, now, BundleOptions{Since: autoSince, Out: "x", Disk: tinyDisk{free: 1 << 30}, MaxBytes: autoMaxBytes})
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(res.Bytes)/(1<<20), "unpackedMB")
		b.ReportMetric(float64(res.ZipBytes)/(1<<20), "zipMB")
	}
}
