package blackbox

import (
	"bytes"
	"context"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func sumF(v float64) *float64 { return &v }
func sumU(v uint64) *uint64   { return &v }

// sumSample is one synthetic reading of a busy web and SQL server: host figures, three application pools, two SQL instances,
// processes, TCP states, an IIS request log and more, all moving with i in a fixed pseudo-random way.
func sumSample(rng *rand.Rand, t time.Time, run string, seq uint64, netIn, netOut uint64) Sample {
	wave := math.Sin(float64(t.Unix()%3600) / 3600 * 2 * math.Pi)
	j := func(base, spread float64) *float64 {
		return sumF(math.Round((base+spread*wave+spread*rng.Float64())*1000) / 1000)
	}
	s := Sample{
		V: FormatVersion, Run: run, Seq: seq, T: t,
		CPU: j(35, 20), MemAvail: sumU(uint64(6<<30) + uint64(rng.Intn(1<<28))), MemCommit: sumU(uint64(20<<30) + uint64(rng.Intn(1<<28))), //nolint:gosec // test data in a temp folder made by this test
		DiskQueue: j(1, 0.8), DiskMs: j(6, 3), DiskFreePct: sumF(41.5), NetIn: sumU(netIn), NetOut: sumU(netOut),
		SysHandles: sumU(uint64(90000 + rng.Intn(500))), SysProcesses: sumU(uint64(180 + rng.Intn(4))), SysThreads: sumU(uint64(2900 + rng.Intn(40))), //nolint:gosec // test data in a temp folder made by this test
		Procs:         []ProcRow{{PID: 4012, Name: "sqlservr", CPUPct: j(20, 10), WS: sumU(9 << 30)}, {PID: 7, Name: "w3wp", CPUPct: j(8, 5)}},
		TCP:           &TCPGroup{RetransmitsPerSec: j(1, 1), States: []TCPStateCount{{State: 5, Count: uint32(200 + rng.Intn(50))}, {State: 11, Count: uint32(rng.Intn(30))}}}, //nolint:gosec // test data in a temp folder made by this test
		ASPNET:        &ASPNETGroup{RequestsQueued: sumF(float64(rng.Intn(3))), RequestWaitTimeMs: j(8, 6)},
		MemPressure:   &MemPressureGroup{HardFaultsPerSec: j(3, 2), PoolPagedBytes: sumU(4 << 20)},
		Volumes:       []VolumeFree{{D: "C", P: 41.5, F: 50 << 30}, {D: "D", P: 70, F: 300 << 30}},
		HTTP:          &HTTPGroup{},
		IIS:           &IISGroup{},
		SQLHost:       &SQLHostGroup{},
		DiskCPU:       &DiskCPUGroup{Total: &DiskTotal{ReadMs: j(2.5, 1), WriteMs: j(4, 2)}, Disks: []DiskSplit{{Name: "C:", ReadMs: j(2, 1), WriteMs: j(3, 1)}, {Name: "D:", ReadMs: j(5, 2), WriteMs: j(6, 2)}}},
		ExtraCounters: &ExtraCountersGroup{Values: map[string]float64{"c1": float64(rng.Intn(100)), "c2": 7}},
	}
	for p, pool := range []string{"api", "portal", "reports"} {
		s.HTTP.Queues = append(s.HTTP.Queues, HTTPQueue{Pool: pool, CurrentQueueSize: sumF(float64(rng.Intn(4 + p))), ArrivalRate: j(20+10*float64(p), 8)})
		s.IIS.Workers = append(s.IIS.Workers, IISWorker{Pool: pool, PID: uint32(100 + p), ActiveRequests: sumF(float64(rng.Intn(12))), PingLatencyMs: j(10, 4)})
	}
	for _, inst := range []string{"MSSQLSERVER", "REPORTING"} {
		s.SQLHost.Instances = append(s.SQLHost.Instances, SQLHostInstance{Instance: inst, BatchRequestsPerSec: j(400, 150), PageLifeExpectancy: sumF(float64(900 + rng.Intn(300)))})
	}
	s.Procs = append(s.Procs, sumProcs(rng, 14)...)
	if seq%2 == 0 { // the request log is read every other round
		s.IISLog = &IISLogGroup{CoverSec: 30, Sites: []IISLogSite{{Name: "W3SVC1", SiteName: "Default Web Site",
			IISLogCounts: &IISLogCounts{Requests: uint64(100 + rng.Intn(80)), Status5xx: uint64(rng.Intn(3))},                                                                                //nolint:gosec // test data in a temp folder made by this test
			IISLogTimes:  &IISLogTimes{Timed: 100, P95Ms: uint32(80 + rng.Intn(40)), P99Ms: uint32(200 + rng.Intn(100)), MaxMs: uint32(900 + rng.Intn(2000)), Over1s: uint64(rng.Intn(4))}}}} //nolint:gosec // test data in a temp folder made by this test
	}
	return s
}

// sumProcs is n process rows with the fields the process collector fills: a good part of a real sample's bytes, and never
// part of a summary's figures.
func sumProcs(rng *rand.Rand, n int) []ProcRow {
	rows := make([]ProcRow, 0, n)
	for p := range n {
		rows = append(rows, ProcRow{PID: uint32(1000 + p), Name: "worker" + string(rune('a'+p%26)), CPUPct: sumF(rng.Float64() * 5), WS: sumU(uint64(rng.Intn(1 << 30))), Private: sumU(uint64(rng.Intn(1 << 30)))}) //nolint:gosec // synthetic test data
	}
	return rows
}

// sumRecording is hours of synthetic recording at 15 s with what a real one has: a restart inside an hour (a new run, the
// network counters start again), a 7 minute hole, a pause of 70 minutes inside one run that leaves a whole hour with no file,
// and a restart exactly on an hour boundary.
func sumRecording(start time.Time, hours int) []Sample {
	rng := rand.New(rand.NewSource(1009)) //nolint:gosec // a fixed synthetic workload, not a secret
	var out []Sample
	run, seq := "run-a", uint64(0)
	var netIn, netOut uint64
	restart := func(name string) { run, seq, netIn, netOut = name, 0, 0, 0 }
	for i := 0; i < hours*240; i++ {
		t := start.Add(time.Duration(i) * 15 * time.Second)
		off := t.Sub(start)
		switch {
		case off >= 25*time.Minute && off < 32*time.Minute: // a hole of 7 minutes
			continue
		case off >= 2*time.Hour+50*time.Minute && off < 4*time.Hour: // a pause: hour 3 has no file at all
			continue
		}
		if off == 80*time.Minute {
			restart("run-b") // inside hour 1
		}
		if off == 5*time.Hour {
			restart("run-c") // exactly on an hour boundary
		}
		seq++
		netIn += uint64(20000 + rng.Intn(60000))  //nolint:gosec // test data in a temp folder made by this test
		netOut += uint64(40000 + rng.Intn(90000)) //nolint:gosec // test data in a temp folder made by this test
		out = append(out, sumSample(rng, t, run, seq, netIn, netOut))
	}
	return out
}

type sumRig struct {
	t     *testing.T
	dir   string
	clk   *clock
	s     *Store
	start time.Time
	end   time.Time // the clock after the last sample plus the grace: every hour but the last is finished
}

func newSumRig(t *testing.T, hours int) *sumRig {
	t.Helper()
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	g := &sumRig{t: t, dir: logTempDir(t), clk: &clock{t: start}, start: start}
	g.s = openT(t, g.dir, "store", g.clk)
	for _, smp := range sumRecording(start, hours) {
		g.clk.t = smp.T
		if err := g.s.Append(smp, ""); err != nil {
			t.Fatal(err)
		}
	}
	g.end = start.Add(time.Duration(hours) * time.Hour)
	g.clk.t = g.end
	return g
}

func (g *sumRig) pass(max int) SummaryPass {
	return g.s.SummarizePass(g.clk.t, SummaryOptions{NoRest: true, MaxBuild: max})
}

func (g *sumRig) raw() []Sample {
	g.t.Helper()
	samples, rep, err := ReadSamples(context.Background(), NewFolderSource(Location{Kind: LocFolder, Path: g.dir}), g.s.Manifest(), g.start, g.end)
	if err != nil || rep.CoverageIncomplete() {
		g.t.Fatalf("raw read: %v %+v", err, rep)
	}
	return samples
}

func (g *sumRig) minute(from, to time.Time) (Rollup, MinuteReport) {
	g.t.Helper()
	r, rep, err := ReadMinuteRollup(context.Background(), NewFolderSource(Location{Kind: LocFolder, Path: g.dir}), g.s.Manifest(), from, to, g.clk.t)
	if err != nil {
		g.t.Fatal(err)
	}
	return r, rep
}

func (g *sumRig) summaries() []string {
	g.t.Helper()
	ents, err := os.ReadDir(g.dir)
	if err != nil {
		g.t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		if ValidSummaryName(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// sumEqual fails unless the two rollups hold the same figures with the same bins, bit for bit.
func sumEqual(t *testing.T, what string, got, want Rollup) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d figures, want %d", what, len(got), len(want))
	}
	for key, w := range want {
		g := got[key]
		if g == nil || g.Percentile != w.Percentile || g.Entity != w.Entity || len(g.Bins) != len(w.Bins) {
			t.Fatalf("%s: figure %q differs: %+v", what, key, g)
		}
		for i, wb := range w.Bins {
			gb := g.Bins[i]
			if !gb.T.Equal(wb.T) {
				t.Fatalf("%s: %q bin %d at %s, want %s", what, key, i, gb.T, wb.T)
			}
			gb.T = wb.T
			if gb != wb {
				t.Fatalf("%s: %q at %s = %+v, want %+v", what, key, wb.T, gb, wb)
			}
		}
	}
}

// TestBL1009StoredSummariesEqualTheRawFold is the equality the feature rests on: over several hours of a synthetic busy
// server, with a hole, a pause, and restarts inside an hour and on an hour boundary, the stored per-minute summaries hold
// exactly what a fold of the raw samples gives, and so does any mix of stored and missing summaries.
func TestBL1009StoredSummariesEqualTheRawFold(t *testing.T) {
	g := newSumRig(t, 8)
	if res := g.pass(100); res.Built != 6 || res.Marked != 0 || res.Failed != 0 || res.Pending != 0 || res.Bytes == 0 {
		t.Fatalf("first pass = %+v, want 6 built (8 hours, one with no file, the last still open)", res)
	}
	if n := len(g.summaries()); n != 6 {
		t.Fatalf("%d summary files, want 6", n)
	}
	want := FoldRollup(g.raw())
	if len(want) < 50 {
		t.Fatalf("the synthetic recording has only %d figures", len(want))
	}
	got, rep := g.minute(g.start, g.end)
	sumEqual(t, "stored summaries", got, want)
	if rep.SummaryHours != 6 || len(rep.RawHours) != 1 || rep.RawHours[0].Reason != SummaryNotFinished || !rep.RawHours[0].Hour.Equal(g.start.Add(7*time.Hour)) || rep.Limited {
		t.Fatalf("report = %+v", rep)
	}
	// An independent check that does not use the fold: CPU per minute straight from the samples.
	type acc struct {
		n        uint64
		sum      float64
		min, max float64
	}
	cpu := map[time.Time]*acc{}
	total := uint64(0)
	for _, s := range g.raw() {
		m := s.T.Truncate(time.Minute)
		a := cpu[m]
		if a == nil {
			a = &acc{min: *s.CPU, max: *s.CPU}
			cpu[m] = a
		}
		a.n, a.sum, a.min, a.max = a.n+1, a.sum+*s.CPU, math.Min(a.min, *s.CPU), math.Max(a.max, *s.CPU)
		total++
	}
	if len(got["cpu"].Bins) != len(cpu) {
		t.Fatalf("cpu has %d minutes, the samples %d", len(got["cpu"].Bins), len(cpu))
	}
	for _, b := range got["cpu"].Bins {
		a := cpu[b.T]
		if a == nil || b.Count != a.n || b.Sum != a.sum || b.Min != a.min || b.Max != a.max {
			t.Fatalf("cpu at %s = %+v, the samples say %+v", b.T, b, a)
		}
	}
	var counted uint64
	for _, b := range rep.Samples {
		counted += b.Count
	}
	if counted != total {
		t.Fatalf("the report counts %d samples, the recording holds %d", counted, total)
	}
	// Gaps stay gaps: no minute of the hole, of the pause or of the hour with no file is in any figure.
	for key, fig := range got {
		for _, b := range fig.Bins {
			off := b.T.Sub(g.start)
			if off >= 25*time.Minute && off < 32*time.Minute || off >= 2*time.Hour+50*time.Minute && off < 4*time.Hour {
				t.Fatalf("%s has a value at %s, where nothing was recorded", key, b.T)
			}
		}
	}
	// A rate never spans a restart, and it does span an hour boundary inside one run (the stored seed).
	rate := map[time.Time]MinuteBin{}
	for _, b := range got["netInBps"].Bins {
		rate[b.T] = b
	}
	if b := rate[g.start.Add(80*time.Minute)]; b.Count != 3 {
		t.Fatalf("the minute of the restart inside hour 1 has %d rates, want 3", b.Count)
	}
	if b := rate[g.start.Add(5*time.Hour)]; b.Count != 3 {
		t.Fatalf("the minute of the restart on the hour has %d rates, want 3", b.Count)
	}
	if b := rate[g.start.Add(2*time.Hour)]; b.Count != 4 {
		t.Fatalf("the first minute of hour 2 has %d rates, want 4: the first comes from the last sample of hour 1", b.Count)
	}

	// Any window inside it: the bins of the window, nothing else.
	from, to := g.start.Add(47*time.Minute+20*time.Second), g.start.Add(5*time.Hour+3*time.Minute)
	part, prep := g.minute(from, to)
	if !prep.From.Equal(g.start.Add(47*time.Minute)) || !prep.To.Equal(to) {
		t.Fatalf("window = %s to %s", prep.From, prep.To)
	}
	clip := Rollup{}
	for key, fig := range want {
		c := &RollupFigure{Percentile: fig.Percentile, Entity: fig.Entity}
		for _, b := range fig.Bins {
			if !b.T.Before(prep.From) && b.T.Before(prep.To) {
				c.Bins = append(c.Bins, b)
			}
		}
		if len(c.Bins) > 0 {
			clip[key] = c
		}
	}
	sumEqual(t, "a window", part, clip)

	// Every mix of stored and missing summaries gives the same numbers, and says which hours were folded from raw.
	names := g.summaries()
	slices.Sort(names)
	for _, drop := range [][]int{{2}, {0, 1}, {1, 3, 5}, {0, 1, 2, 3, 4, 5}} {
		kept := map[string][]byte{}
		for _, i := range drop {
			p := filepath.Join(g.dir, names[i])
			kept[p], _ = os.ReadFile(p) //nolint:gosec // test data in a temp folder made by this test
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
		}
		mixed, mrep := g.minute(g.start, g.end)
		sumEqual(t, "a mix", mixed, want)
		if mrep.SummaryHours != 6-len(drop) || len(mrep.RawHours) != len(drop)+1 {
			t.Fatalf("drop %v: report = %+v", drop, mrep)
		}
		for _, h := range mrep.RawHours[:len(drop)] {
			if h.Reason != SummaryMissing {
				t.Fatalf("drop %v: reason %q", drop, h.Reason)
			}
		}
		for p, b := range kept {
			if err := os.WriteFile(p, b, 0o644); err != nil { //nolint:gosec // test data in a temp folder made by this test
				t.Fatal(err)
			}
		}
	}
}

// TestBL1009SummaryIsRebuiltWhenMissingDamagedOrOlderThanItsRecording covers the crash-safe part: whatever state a summary
// is left in, a reader never uses it wrongly and the next pass puts it right.
func TestBL1009SummaryIsRebuiltWhenMissingDamagedOrOlderThanItsRecording(t *testing.T) {
	g := newSumRig(t, 6)
	g.pass(100)
	names := g.summaries()
	slices.Sort(names)
	check := func(what string, wantRaw map[time.Time]string) {
		t.Helper()
		got, rep := g.minute(g.start, g.end)
		sumEqual(t, what, got, FoldRollup(g.raw()))
		seen := map[time.Time]string{}
		for _, h := range rep.RawHours {
			seen[h.Hour] = h.Reason
		}
		wantRaw[g.start.Add(5*time.Hour)] = SummaryNotFinished
		if len(seen) != len(wantRaw) {
			t.Fatalf("%s: raw hours %v, want %v", what, seen, wantRaw)
		}
		for h, r := range wantRaw {
			if seen[h] != r {
				t.Fatalf("%s: raw hours %v, want %v", what, seen, wantRaw)
			}
		}
	}
	check("clean", map[time.Time]string{})

	// Damaged: one byte changed, a file cut short, an empty file, a file that is not a summary at all.
	path := filepath.Join(g.dir, names[1])
	good, _ := os.ReadFile(path) //nolint:gosec // test data in a temp folder made by this test
	for name, bad := range map[string][]byte{
		"a changed byte": bytes.Replace(good, []byte(`"cpu"`), []byte(`"cpv"`), 1),
		"cut short":      good[:len(good)/2],
		"empty":          {},
		"not a summary":  []byte("{\"v\":1}\n"),
	} {
		if bytes.Equal(bad, good) {
			t.Fatalf("%s: the damage changed nothing", name)
		}
		if err := os.WriteFile(path, bad, 0o644); err != nil { //nolint:gosec // test data in a temp folder made by this test
			t.Fatal(err)
		}
		check(name, map[time.Time]string{g.start.Add(time.Hour): SummaryDamaged})
		if res := g.pass(100); res.Built != 1 || res.Rebuilt != 1 {
			t.Fatalf("%s: pass = %+v, want the one summary rebuilt", name, res)
		}
		if now, _ := os.ReadFile(path); !bytes.Equal(now, good) { //nolint:gosec // test data in a temp folder made by this test
			t.Fatalf("%s: the rebuilt summary is not the same bytes as the first build", name)
		}
		check(name+", rebuilt", map[time.Time]string{})
	}

	// Missing.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("missing", map[time.Time]string{g.start.Add(time.Hour): SummaryMissing})
	if res := g.pass(100); res.Built != 1 || res.Rebuilt != 0 {
		t.Fatalf("missing: pass = %+v", res)
	}

	// Older than its recording: a late sample lands in hour 1 after its summary was built (the clock stepped back, or a
	// restart inside the hour wrote more). The summary of hour 1 no longer speaks for the file, and the first rate of hour 2
	// was seeded from the old end of hour 1, so both are stale until rebuilt.
	late := sumSample(rand.New(rand.NewSource(7)), g.start.Add(time.Hour+59*time.Minute+50*time.Second), "run-late", 1, 5, 5) //nolint:gosec // synthetic
	if err := g.s.Append(late, ""); err != nil {
		t.Fatal(err)
	}
	next := late
	next.T, next.Seq = g.end.Add(-time.Second), 2 // recording goes on in the current hour
	if err := g.s.Append(next, ""); err != nil {
		t.Fatal(err)
	}
	check("a late write", map[time.Time]string{g.start.Add(time.Hour): SummaryStale, g.start.Add(2 * time.Hour): SummaryStale})
	if res := g.pass(100); res.Built != 2 || res.Rebuilt != 2 {
		t.Fatalf("late write: pass = %+v, want both rebuilt", res)
	}
	check("a late write, rebuilt", map[time.Time]string{})

	// A crash between the temporary file and the rename leaves a stray temporary file: no reader takes it for anything, and
	// the next start removes it.
	stray := filepath.Join(g.dir, names[0]+".tmp-123")
	if err := os.WriteFile(stray, good[:100], 0o644); err != nil { //nolint:gosec // test data in a temp folder made by this test
		t.Fatal(err)
	}
	check("a stray temporary file", map[time.Time]string{})
	before := g.s.Manifest().SampleCount()
	s2 := openT(t, g.dir, "after-crash", g.clk)
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Fatalf("the stray temporary file is still there: %v", err)
	}
	// A restart finds the summaries as they are and builds nothing again; the manifest it rebuilds lists recordings only.
	if n := s2.Manifest().SampleCount(); n != before {
		t.Fatalf("after a restart the manifest counts %d samples, before %d", n, before)
	}
	for _, f := range s2.Manifest().Files {
		if !ValidFileName(f.Name) || ValidSummaryName(f.Name) {
			t.Fatalf("the manifest lists %q", f.Name)
		}
	}
	if res := s2.SummarizePass(g.clk.t, SummaryOptions{NoRest: true}); res.Built != 0 || res.Failed != 0 {
		t.Fatalf("after a restart the pass built %+v", res)
	}
}

// TestBL1009AnHourTheFoldCannotSpeakForIsMarkedNotGuessed: samples out of time order, a line that does not read, too many
// figures. The file then holds the reason and no figure, the reader folds the raw samples and says why.
func TestBL1009AnHourTheFoldCannotSpeakForIsMarkedNotGuessed(t *testing.T) {
	g := newSumRig(t, 3)
	// Hour 0 gets a sample older than its last one (the clock stepped back inside the hour).
	back := sumSample(rand.New(rand.NewSource(3)), g.start.Add(10*time.Minute+7*time.Second), "run-back", 1, 1, 1) //nolint:gosec // synthetic
	if err := g.s.Append(back, ""); err != nil {
		t.Fatal(err)
	}
	cont := back
	cont.T, cont.Seq = g.end.Add(-time.Second), 2
	if err := g.s.Append(cont, ""); err != nil {
		t.Fatal(err)
	}
	if res := g.pass(100); res.Built != 2 || res.Marked != 1 {
		t.Fatalf("pass = %+v, want 2 built, one of them marked", res)
	}
	data, err := os.ReadFile(filepath.Join(g.dir, SummaryNameFor(g.start)))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := decodeSummary(data)
	if err != nil || sum.Header.Skipped != SummaryUnordered || len(sum.Rollup) != 0 || sum.Header.Tail == nil {
		t.Fatalf("marker = %+v, %v", sum, err)
	}
	got, rep := g.minute(g.start, g.end)
	sumEqual(t, "unordered hour", got, FoldRollup(g.raw()))
	if len(rep.RawHours) != 2 || rep.RawHours[0].Reason != SummaryUnordered {
		t.Fatalf("report = %+v", rep.RawHours)
	}
	// A marked hour is not built again every pass.
	if res := g.pass(100); res.Built != 0 {
		t.Fatalf("second pass = %+v", res)
	}

	// Too many figures.
	var big bytes.Buffer
	rng := rand.New(rand.NewSource(5)) //nolint:gosec // synthetic
	for i := range 4 {
		s := sumSample(rng, g.start.Add(time.Duration(i)*15*time.Second), "r", uint64(i+1), 1, 1)
		s.ExtraCounters.Values = map[string]float64{}
		for k := range summaryMaxFigures + 10 {
			s.ExtraCounters.Values["c"+strings.Repeat("x", 3)+string(rune('a'+k%26))+time.Duration(k).String()] = float64(k)
		}
		line, _ := jsonLine(s)
		big.WriteString(line + "\n")
	}
	r, _, n, tail, skipped, err := foldHour(&big, g.start, nil, nil, nil)
	if err != nil || skipped != SummaryTooMany || r != nil || n != 4 || tail == nil {
		t.Fatalf("fold = %v figures, %d samples, %q, %v", len(r), n, skipped, err)
	}
	// A line that does not read in the middle, and a line of a newer recorder.
	for body, want := range map[string]string{
		"{\"v\":1,\"run\":\"a\",\"t\":\"2026-12-20T06:00:00Z\",\"cpu\":1}\nnot json\n{\"v\":1,\"run\":\"a\",\"t\":\"2026-12-20T06:00:15Z\",\"cpu\":2}\n": SummarySourceBad,
		"{\"v\":99,\"run\":\"a\",\"t\":\"2026-12-20T06:00:00Z\",\"cpu\":1}\n":                                                                            SummarySourceNewer,
		"{\"v\":1,\"run\":\"a\",\"t\":\"2026-12-20T09:00:00Z\",\"cpu\":1}\n":                                                                             SummarySourceBad, // not of this hour
	} {
		if _, _, _, _, skipped, err := foldHour(strings.NewReader(body), g.start, nil, nil, nil); err != nil || skipped != want {
			t.Fatalf("%q: %q, %v; want %q", body, skipped, err, want)
		}
	}
}

// TestBL1009HousekeepingAndTheSizeLimitKnowTheSummaries: a summary goes with its recording, counts toward the size limit,
// never outlives its recording, and nothing that lists recordings takes it for one.
func TestBL1009HousekeepingAndTheSizeLimitKnowTheSummaries(t *testing.T) {
	g := newSumRig(t, 6)
	g.pass(100)
	names := g.summaries()
	if len(names) != 4 { // six hours, one with no file, the last still open
		t.Fatalf("%d summaries", len(names))
	}
	for _, n := range names {
		if ValidFileName(n) {
			t.Fatalf("%q passes for a recording file", n)
		}
		if _, ok := HourOfName(n); ok {
			t.Fatalf("%q has a recording hour", n)
		}
		if ok, _ := filepath.Match("bb-*.ndjson", n); ok {
			t.Fatalf("%q matches the recording file pattern of the sources", n)
		}
		if !isBlackboxFile(g.dir, n) || !isBlackboxFile(g.dir, n+".tmp-1") {
			t.Fatalf("%q is not known as a file the recorder writes", n)
		}
	}
	for _, n := range listRecordingFiles(g.dir) {
		if ValidSummaryName(n) {
			t.Fatalf("the recording list holds %q", n)
		}
	}
	if ValidSummaryName(FileNameFor(g.start)) || ValidSummaryName("bb-20261220-06.minute.ndjson") || ValidSummaryName("../bb-20261220-06.minute") {
		t.Fatal("a name that is not a summary passes for one")
	}
	recBytes, sumBytes := g.s.Manifest().TotalBytes(), g.s.SummaryBytes()
	if sumBytes == 0 || sumBytes >= recBytes {
		t.Fatalf("summaries %d bytes, recordings %d", sumBytes, recBytes)
	}

	// The size limit counts both, and the summaries give way first (decisions D-1b): a limit the recordings alone are under,
	// but not with their summaries, removes the oldest summary and no recording.
	disk := &pctDisk{pct: 80}
	res, err := g.s.Housekeep(Limits{KeepDays: 30, MaxBytes: recBytes + sumBytes - 1, MinFreePercent: 5}, disk, g.clk.t)
	if err != nil || len(res.Removed) != 0 || res.Summaries != 1 {
		t.Fatalf("housekeeping = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(g.dir, SummaryNameFor(g.start))); !os.IsNotExist(err) {
		t.Fatalf("the oldest summary is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(g.dir, FileNameFor(g.start))); err != nil {
		t.Fatalf("a recording went while a summary was left to give: %v", err)
	}
	if want := g.s.Manifest().TotalBytes() + g.s.SummaryBytes(); res.Bytes != want {
		t.Fatalf("housekeeping says %d bytes, the folder holds %d", res.Bytes, want)
	}
	// A limit both are under removes nothing.
	if res, _ := g.s.Housekeep(Limits{KeepDays: 30, MaxBytes: res.Bytes, MinFreePercent: 5}, disk, g.clk.t); len(res.Removed) != 0 || res.Summaries != 0 {
		t.Fatalf("housekeeping removed %v and %d summaries", res.Removed, res.Summaries)
	}
	if err := g.s.Remove(FileNameFor(g.start)); err != nil {
		t.Fatal(err)
	}
	// Age: the hour goes with its summary.
	if err := g.s.Remove(FileNameFor(g.start.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(g.dir, SummaryNameFor(g.start.Add(time.Hour)))); !os.IsNotExist(err) {
		t.Fatal("an owner removal left the summary")
	}
	// A summary with no recording (it could not be deleted then: a reader held it) goes at the next pass.
	orphan := filepath.Join(g.dir, SummaryNameFor(g.start.Add(-48*time.Hour)))
	if err := os.WriteFile(orphan, []byte("x"), 0o644); err != nil { //nolint:gosec // test data in a temp folder made by this test
		t.Fatal(err)
	}
	// Removing the two oldest hours left the summary of the next one as it is: its first rate was worked out while the hour
	// before was still there.
	if res := g.pass(100); res.Removed != 1 || res.Built != 0 {
		t.Fatalf("pass = %+v", res)
	}
	if _, rep := g.minute(g.start, g.end); rep.SummaryHours != 2 || len(rep.RawHours) != 1 {
		t.Fatalf("after the removals: %+v", rep)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("the summary with no recording is still there")
	}
	// Removing the recordings (uninstall) removes the summaries too.
	if len(g.summaries()) == 0 {
		t.Fatal("no summary left to remove")
	}
	_ = g.s.Close("test")
	if _, err := RemoveRecordings(g.dir); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(g.dir); len(left) != 0 {
		t.Fatalf("RemoveRecordings left %d entries", len(left))
	}
}

// TestBL1009APassIsBounded: a backlog goes in steps, newest first, and a stop ends a pass at once.
func TestBL1009APassIsBounded(t *testing.T) {
	g := newSumRig(t, 8)
	res := g.s.SummarizePass(g.clk.t, SummaryOptions{NoRest: true})
	if res.Built != summaryMaxPerPass || res.Pending != 6-summaryMaxPerPass {
		t.Fatalf("first pass = %+v", res)
	}
	have := g.summaries()
	slices.Sort(have)
	if have[len(have)-1] != SummaryNameFor(g.start.Add(6*time.Hour)) || have[0] == SummaryNameFor(g.start) {
		t.Fatalf("the newest finished hours come first; built %v", have)
	}
	stopped := g.s.SummarizePass(g.clk.t, SummaryOptions{NoRest: true, Stop: func() bool { return true }})
	if stopped.Built != 0 {
		t.Fatalf("a stopped pass built %+v", stopped)
	}
	if res := g.pass(0); res.Built != 2 || res.Pending != 0 {
		t.Fatalf("second pass = %+v", res)
	}
	got, _ := g.minute(g.start, g.end)
	sumEqual(t, "after the backlog", got, FoldRollup(g.raw()))
	// The load limit rests summaryRestFactor times the work, in pieces no longer than summaryMaxRest.
	started := time.Now()
	SummaryOptions{}.rest(5 * time.Millisecond)
	if took := time.Since(started); took < 5*time.Millisecond*summaryRestFactor {
		t.Fatalf("the rest took %s", took)
	}
	n := 0
	SummaryOptions{Stop: func() bool { n++; return n > 1 }}.rest(time.Hour)
	if n != 2 {
		t.Fatalf("a stop did not end the rest (%d checks)", n)
	}
}

// TestBL1009NoTextReachesASummary is the sentinel: a summary holds figure keys, numbers and, in its busiest-processes list
// (owner decision D-6), image base names as the raw process rows carry them. A process "name" that is a path, log names,
// start names and anything else that is text in a sample but not a figure's name never reach the file; nor does a process id.
func TestBL1009NoTextReachesASummary(t *testing.T) {
	const sentinel = "SELECT-secret-7f3a"
	g := &sumRig{t: t, dir: logTempDir(t), clk: &clock{t: t0}, start: t0}
	g.s = openT(t, g.dir, "store", g.clk)
	rng := rand.New(rand.NewSource(11)) //nolint:gosec // synthetic
	for i := range 60 {
		s := sumSample(rng, t0.Add(time.Duration(i)*15*time.Second), "r", uint64(i+1), uint64(i), uint64(i))
		s.Procs = append(s.Procs, ProcRow{PID: 987654321, Name: `C:\apps\` + sentinel + `.exe`, CPUPct: sumF(99)}, ProcRow{PID: 987654322, Name: "plain-image.exe", CPUPct: sumF(98)})
		s.ProcStartNames = []string{sentinel}
		s.Logs = []LogEntry{{Path: `C:\logs\` + sentinel + `.log`}}
		s.Missing = []string{"clr: " + sentinel}
		s.Absent = []string{sentinel}
		s.Dumps = &DumpsGroup{Dumps: []DumpEntry{{Name: sentinel + ".dmp", Size: 10}}}
		if err := g.s.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(g.dir, FileNameFor(t0)))
	if !bytes.Contains(raw, []byte(sentinel)) {
		t.Fatal("the sentinel is not in the recording, so the test proves nothing")
	}
	g.clk.t = t0.Add(2 * time.Hour)
	_ = g.s.Append(sumSample(rng, g.clk.t, "r", 99, 1, 1), "")
	if res := g.pass(10); res.Built != 1 {
		t.Fatalf("pass = %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(g.dir, SummaryNameFor(t0)))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{sentinel, "secret", "98765432", `apps`, `\\`} {
		if bytes.Contains(data, []byte(bad)) {
			t.Fatalf("text of a sample reached the summary: %q", bad)
		}
	}
	if !bytes.Contains(data, []byte(`"name":"plain-image.exe"`)) {
		t.Fatal("the busiest-processes list does not hold the plain image name, so the test proves nothing about it")
	}
}

// These tests belong to backlog item BL-1009 (per-minute summaries); docs/BACKLOG.md names this file under it.
