package blackbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	iisDay      = "u_ex261206.log"
	iisNextDay  = "u_ex261207.log"
	iisFields   = "#Software: Microsoft Internet Information Services 10.0\r\n#Version: 1.0\r\n#Date: 2026-12-06 00:00:00\r\n#Fields: date time cs-uri-stem cs-uri-query c-ip cs-username cs(Cookie) sc-status time-taken\r\n"
	iisFieldsNT = "#Fields: date time cs-uri-stem sc-status\r\n"
)

func iisRow(status, ms int) string {
	return fmt.Sprintf("2026-12-06 01:02:03 /secret/path?x=1 q=token 198.51.100.77 jdoe sid=abc123 %d %d\r\n", status, ms)
}

// iisFixture is a set of W3SVC folders under a temp root and a fake folder list over them.
type iisFixture struct {
	t     *testing.T
	root  string
	sites []IISLogSiteDir
	lists int
}

func newIISFixture(t *testing.T, ids ...int) *iisFixture {
	t.Helper()
	f := &iisFixture{t: t, root: logTempDir(t)}
	for _, id := range ids {
		f.add(id, fmt.Sprintf("Site %d", id), iisFields)
	}
	return f
}

func (f *iisFixture) dir(id int) string { return filepath.Join(f.root, fmt.Sprintf("W3SVC%d", id)) }

func (f *iisFixture) add(id int, name, head string) {
	f.t.Helper()
	if err := os.MkdirAll(f.dir(id), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if head != "" {
		writeFile(f.t, filepath.Join(f.dir(id), iisDay), []byte(head))
	}
	f.sites = append(f.sites, IISLogSiteDir{ID: fmt.Sprint(id), Name: name, Dir: f.dir(id)})
}

func (f *iisFixture) append(id int, rows ...string) {
	f.t.Helper()
	appendFile(f.t, filepath.Join(f.dir(id), iisDay), []byte(strings.Join(rows, "")))
}

func (f *iisFixture) discovery() IISLogDiscovery {
	f.lists++
	return IISLogDiscovery{Sites: append([]IISLogSiteDir(nil), f.sites...)}
}

func (f *iisFixture) group(t *testing.T) *iisLogGroup {
	t.Helper()
	g, err := newIISLogGroup(GroupDeps{IISLogSites: f.discovery})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	return g.(*iisLogGroup)
}

func collectIISLog(t *testing.T, g Group, now time.Time) *IISLogGroup {
	t.Helper()
	v, err := g.Collect(now, 15)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	out, ok := v.(*IISLogGroup)
	if !ok || out == nil {
		t.Fatalf("collect returned %T", v)
	}
	return out
}

func iisRowOf(t *testing.T, g *IISLogGroup, name string) IISLogSite {
	t.Helper()
	for _, s := range g.Sites {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no row %s in %+v", name, g.Sites)
	return IISLogSite{}
}

func iisHasFlag(s IISLogSite, flag string) bool {
	for _, f := range s.Flags {
		if f == flag {
			return true
		}
	}
	return false
}

var iisT0 = time.Date(2026, 12, 6, 1, 0, 0, 0, time.UTC)

func TestIISLogGroupCountsAndAttaches(t *testing.T) {
	fx := newIISFixture(t, 1, 2, 3)
	g := fx.group(t)

	first := collectIISLog(t, g, iisT0)
	if len(first.Sites) != 3 || first.CoverSec != 0 {
		t.Fatalf("first read: %+v", first)
	}
	for _, s := range first.Sites {
		// The round that attaches counts nothing: a reset, never a row of zeros.
		if s.IISLogCounts != nil || s.IISLogTimes != nil || !iisHasFlag(s, IISLogFlagReset) {
			t.Fatalf("attach row of %s: %+v", s.Name, s)
		}
	}
	if iisRowOf(t, first, "W3SVC2").SiteName != "Site 2" {
		t.Fatalf("site name missing: %+v", first.Sites)
	}

	fx.append(1, iisRow(200, 5), iisRow(200, 1200), iisRow(404, 10), iisRow(503, 31000), iisRow(500, 7), iisRow(302, 2))
	fx.append(2, iisRow(200, 3))
	second := collectIISLog(t, g, iisT0.Add(15*time.Second))
	if second.CoverSec != 15 {
		t.Fatalf("cover %d", second.CoverSec)
	}
	one := iisRowOf(t, second, "W3SVC1")
	if one.IISLogCounts == nil || one.Requests != 6 || one.Status2xx != 2 || one.Status3xx != 1 || one.Status4xx != 1 || one.Status5xx != 2 || one.Status500 != 1 || one.Status503 != 1 || one.Status502 != 0 {
		t.Fatalf("site 1 counts: %+v", one)
	}
	if one.IISLogTimes == nil || one.Timed != 6 || one.Over1s != 2 || one.Over5s != 1 || one.Over30s != 1 || one.MaxMs != 31000 || one.P99Ms != 31000 || one.P50Ms != 7 || len(one.Flags) != 0 {
		t.Fatalf("site 1 times: %+v", one.IISLogTimes)
	}
	two := iisRowOf(t, second, "W3SVC2")
	if two.Requests != 1 || two.IISLogTimes == nil || two.MaxMs != 3 {
		t.Fatalf("site 2: %+v", two)
	}
	// A quiet site is a real zero: counted, no durations, so no percentile to chart.
	three := iisRowOf(t, second, "W3SVC3")
	if three.IISLogCounts == nil || three.Requests != 0 || three.IISLogTimes != nil || len(three.Flags) != 0 {
		t.Fatalf("quiet site: %+v", three)
	}
	// The next round starts where the last ended: nothing is counted twice.
	third := collectIISLog(t, g, iisT0.Add(30*time.Second))
	if one := iisRowOf(t, third, "W3SVC1"); one.Requests != 0 || one.IISLogTimes != nil {
		t.Fatalf("counted twice: %+v", one)
	}
}

func TestIISLogGroupIsolatesSites(t *testing.T) {
	fx := newIISFixture(t, 1, 2)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(500, 9000))
	fx.append(2, iisRow(200, 4))
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	a, b := iisRowOf(t, out, "W3SVC1"), iisRowOf(t, out, "W3SVC2")
	if a.Status5xx != 1 || b.Status5xx != 0 || a.MaxMs != 9000 || b.MaxMs != 4 {
		t.Fatalf("sites mixed up: %+v / %+v", a, b)
	}
}

func TestIISLogGroupAbsentOrNotLogging(t *testing.T) {
	m := newMachine()
	// No IIS at all.
	disc := DiscoverIISLogSites(m.env())
	if len(disc.Sites) != 0 || disc.Why == "" {
		t.Fatalf("no IIS: %+v", disc)
	}
	_, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return disc }})
	if !errors.Is(err, errNotApplicable) || notApplicableReason(err) != disc.Why {
		t.Fatalf("an absent IIS must be silent with a reason, got %v", err)
	}

	// IIS with logging switched off for every site.
	m.iis(iisXML(``, `<site name="A" id="1"><logFile enabled="false"/></site><site name="B" id="2"><logFile enabled="False"/></site>`, ``))
	disc = DiscoverIISLogSites(m.env())
	if len(disc.Sites) != 0 || !strings.Contains(disc.Why, "switched off") || disc.LeftOut.Off != 2 {
		t.Fatalf("logging off: %+v", disc)
	}
	g, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return disc }})
	if err != nil {
		t.Fatal(err)
	}
	if out := collectIISLog(t, g, iisT0); len(out.Sites) != 0 || out.LeftOut == nil || out.LeftOut.Off != 2 {
		t.Fatalf("logging off: %+v", out)
	}

	// Central logging: no per-site folders.
	m.iis(iisXML(`centralLogFileMode="CentralW3C"`, defSite, `<log><centralW3CLogFile directory="F:\Central"/></log>`)) // winok: the drive-letter path is IIS config text the parser reads as a string, not a file the test opens
	disc = DiscoverIISLogSites(m.env())
	if len(disc.Sites) != 0 || !strings.Contains(disc.Why, "central") {
		t.Fatalf("central: %+v", disc)
	}
	g, err = newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return disc }})
	if err != nil {
		t.Fatal(err)
	}
	if out := collectIISLog(t, g, iisT0); len(out.Sites) != 0 || out.LeftOut == nil || out.LeftOut.Central != 1 {
		t.Fatalf("central: %+v", out)
	}
}

func TestDiscoverIISLogSitesUsesTheManifestsParser(t *testing.T) {
	m := newMachine()
	m.iis(iisXML(``, `<site name="Ten" id="10"/><site name="Two" id="2"><logFile directory="E:\Logs\B/"/></site><site name="Off" id="3"><logFile enabled="false"/></site><site name="Bad" id="x1"/><site name="Nine" id="09"/>`, ``)) // winok: the drive-letter paths are IIS config text the parser reads as strings, not files the test opens
	disc := DiscoverIISLogSites(m.env())
	var got []string
	for _, s := range disc.Sites {
		got = append(got, s.ID+"="+s.Name+"@"+s.Dir)
	}
	want := []string{`2=Two@E:\Logs\B\W3SVC2`, `09=Nine@C:\inetpub\logs\LogFiles\W3SVC09`, `10=Ten@C:\inetpub\logs\LogFiles\W3SVC10`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("sites %v, want %v", got, want)
	}
	// The sources manifest lists the same folders, from the same parser.
	doc := discover(m, Config{})
	for _, id := range []string{"iis.site.2", "iis.site.10"} {
		if !hasSource(doc, id) {
			t.Errorf("manifest lost %s: %v", id, ids(doc))
		}
	}
	if e := find(t, doc, "iis.site.3"); !strings.HasSuffix(e.Label, "(logging off)") {
		t.Errorf("manifest label changed: %q", e.Label)
	}
}

func TestIISLogGroupNoTimeTaken(t *testing.T) {
	fx := newIISFixture(t, 1)
	writeFile(t, filepath.Join(fx.dir(1), iisDay), []byte(iisFieldsNT))
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, "2026-12-06 01:02:03 /a 200\r\n", "2026-12-06 01:02:03 /b 503\r\n")
	row := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1")
	if row.IISLogCounts == nil || row.Requests != 2 || row.Status503 != 1 || row.IISLogTimes != nil || !iisHasFlag(row, IISLogFlagNoTime) {
		t.Fatalf("no time-taken: %+v", row)
	}
	raw, _ := json.Marshal(row)
	for _, key := range []string{"p50Ms", "p95Ms", "maxMs", "timed", "over1s"} {
		if strings.Contains(string(raw), key) {
			t.Errorf("a row with no durations must not carry %s: %s", key, raw)
		}
	}
}

func TestIISLogGroupMissingFolderIsSilentAndLatchesNothing(t *testing.T) {
	fx := newIISFixture(t, 1)
	fx.sites = append(fx.sites, IISLogSiteDir{ID: "2", Name: "No folder yet", Dir: fx.dir(2)})
	g := fx.group(t)
	for i := 0; i < 6; i++ {
		out := collectIISLog(t, g, iisT0.Add(time.Duration(i)*15*time.Second))
		if len(out.Sites) != 1 || out.Sites[0].Name != "W3SVC1" {
			t.Fatalf("round %d: a folder that is not there must have no row: %+v", i, out.Sites)
		}
	}
	// The folder appears later: it attaches then, with a reset.
	if err := os.MkdirAll(fx.dir(2), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(fx.dir(2), iisDay), []byte(iisFields+iisRow(200, 1)))
	out := collectIISLog(t, g, iisT0.Add(2*time.Minute))
	if two := iisRowOf(t, out, "W3SVC2"); two.IISLogCounts != nil || !iisHasFlag(two, IISLogFlagReset) {
		t.Fatalf("new folder: %+v", two)
	}
}

func TestIISLogGroupEveryFolderMissingIsNotApplicableNotAnError(t *testing.T) {
	fx := newIISFixture(t)
	fx.sites = []IISLogSiteDir{{ID: "1", Name: "A", Dir: fx.dir(1)}, {ID: "2", Name: "B", Dir: fx.dir(2)}}
	g := fx.group(t)
	for i := 0; i < 10; i++ {
		v, err := g.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15)
		if v != nil || !errors.Is(err, errNotApplicable) {
			t.Fatalf("round %d: %v, %v", i, v, err)
		}
	}
	// Through the collector's back-off bookkeeping this is never a failure.
	var w workerSlot
	for i := 0; i < 10; i++ {
		if w.noteResult(iisT0, 15*time.Second, errNotApplicable) || w.failures != 0 {
			t.Fatal("a quiet group entered back-off")
		}
	}
}

func TestIISLogGroupFolderNotADirectoryIsUnreadableRow(t *testing.T) {
	fx := newIISFixture(t, 1)
	bad := filepath.Join(fx.root, "W3SVC7")
	writeFile(t, bad, []byte("a file where the folder should be"))
	fx.sites = append(fx.sites, IISLogSiteDir{ID: "7", Name: "Odd", Dir: bad})
	g := fx.group(t)
	for i := 0; i < 8; i++ {
		v, err := g.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil {
			t.Fatalf("round %d: an unreadable folder is a flag on its row, never a group error: %v", i, err)
		}
		row := iisRowOf(t, v.(*IISLogGroup), "W3SVC7")
		if !iisHasFlag(row, IISLogFlagUnreadable) || row.IISLogCounts != nil {
			t.Fatalf("round %d: %+v", i, row)
		}
	}
}

func TestIISLogGroupRestartAttachesAtTheEndAndSaysReset(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1))
	if r := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1"); r.Requests != 1 {
		t.Fatalf("before the restart: %+v", r)
	}
	_ = g.Close()

	// The recorder restarts; a request is logged while it is down.
	fx.append(1, iisRow(500, 99))
	g2 := fx.group(t)
	first := iisRowOf(t, collectIISLog(t, g2, iisT0.Add(5*time.Minute)), "W3SVC1")
	if first.IISLogCounts != nil || !iisHasFlag(first, IISLogFlagReset) {
		t.Fatalf("first sample after a restart must be a reset with no counts: %+v", first)
	}
	fx.append(1, iisRow(200, 2))
	second := iisRowOf(t, collectIISLog(t, g2, iisT0.Add(5*time.Minute+15*time.Second)), "W3SVC1")
	// The request logged during the gap is not counted (a stated limit), the one after is.
	if second.Requests != 1 || second.Status5xx != 0 || iisHasFlag(second, IISLogFlagReset) {
		t.Fatalf("after the restart: %+v", second)
	}
}

func TestIISLogGroupRolloverAndReplacedFile(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1))
	writeFile(t, filepath.Join(fx.dir(1), iisNextDay), []byte(iisFields+iisRow(503, 8)))
	row := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1")
	if row.Requests != 2 || row.Status503 != 1 || !iisHasFlag(row, IISLogFlagRollover) {
		t.Fatalf("rollover: %+v", row)
	}
}

func TestIISLogGroupReadCapFairShareAndMarker(t *testing.T) {
	fx := newIISFixture(t, 1, 2, 3)
	g := fx.group(t)
	g.roundBytes = 30 << 10 // 10 KiB each in the first pass
	collectIISLog(t, g, iisT0)
	var big strings.Builder
	for i := 0; i < 1000; i++ {
		big.WriteString(iisRow(200, 5))
	}
	fx.append(1, big.String()) // about 100 KiB: far more than its share
	fx.append(2, iisRow(500, 9), iisRow(200, 1))
	fx.append(3, iisRow(200, 2))

	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	a, b, c := iisRowOf(t, out, "W3SVC1"), iisRowOf(t, out, "W3SVC2"), iisRowOf(t, out, "W3SVC3")
	if !out.ReadCapped || !iisHasFlag(a, IISLogFlagBehind) || a.BehindBytes == 0 || a.Requests == 0 || a.Requests >= 1000 {
		t.Fatalf("the busy site should be capped with a backlog: %+v (capped %v)", a, out.ReadCapped)
	}
	// A busy site cannot starve its siblings: they are read in full in the same round.
	if b.Requests != 2 || b.Status5xx != 1 || iisHasFlag(b, IISLogFlagBehind) || b.BehindBytes != 0 || c.Requests != 1 {
		t.Fatalf("siblings starved: %+v / %+v", b, c)
	}
	// The pool is shared: the 20 KiB the quiet sites did not use went to the busy one in pass 2.
	if a.Requests*uint64(len(iisRow(200, 5))) < 20<<10 {
		t.Fatalf("leftover share not handed on: busy site counted only %d requests", a.Requests)
	}
	// The backlog is carried: it is counted in later rounds, in full, and nothing is counted twice.
	total := a.Requests
	for i := 2; i < 40 && total < 1000; i++ {
		total += iisRowOf(t, collectIISLog(t, g, iisT0.Add(time.Duration(i)*15*time.Second)), "W3SVC1").Requests
	}
	if total != 1000 {
		t.Fatalf("the backlog was not carried exactly: counted %d of 1000", total)
	}
}

func TestIISLogReadCapMarkerIsThrottledNotAFailure(t *testing.T) {
	r := newRig(t, func(cfg *Config) { cfg.IntervalSeconds = 15 })
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	g.roundBytes = 8 << 10
	collectIISLog(t, g, r.clk.t) // attach
	var big strings.Builder
	for i := 0; i < 600; i++ {
		big.WriteString(iisRow(200, 5))
	}
	fx.append(1, big.String())
	groups := []Group{g}
	for _, cg := range testCoreGroups() {
		groups = append(groups, cg)
	}
	r.r.o.Collector = NewGroupCollector(r.col, groups, NewBudget(15))
	for range 3 {
		r.tick(15 * time.Second)
	}
	samples := readSamples(t, r.s.Dir())
	if len(samples) != 3 {
		t.Fatalf("stored %d samples, want 3", len(samples))
	}
	for i, s := range samples {
		if s.IISLog == nil || !s.IISLog.ReadCapped || len(s.IISLog.Sites) != 1 || !iisHasFlag(s.IISLog.Sites[0], IISLogFlagBehind) {
			t.Fatalf("round %d: %+v", i, s.IISLog)
		}
		if s.CPU == nil || s.DiskCPU == nil {
			t.Fatalf("round %d lost core samples: %v", i, s.Missing)
		}
	}
	m, err := ReadManifest(r.s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	marks := eventsOfKinds(m, EventThrottled)
	if len(marks) != 1 || marks[0].Detail != "read-cap:iisLog" {
		t.Fatalf("throttled markers = %+v, want one read-cap:iisLog", marks)
	}
	if got, ok := parseThrottleDetail("read-cap:iisLog"); !ok || got.group != "iisLog" || got.reason != throttleReadCap {
		t.Fatalf("read-cap:iisLog does not parse: %+v %v", got, ok)
	}
}

func TestIISLogGroupCapsTheNumberOfSites(t *testing.T) {
	ids := make([]int, 40)
	for i := range ids {
		ids[i] = i + 1
	}
	fx := newIISFixture(t, ids...)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	for _, id := range ids {
		fx.append(id, iisRow(200, 12), iisRow(502, 3400))
	}
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	if len(out.Sites) != iisLogMaxSites || out.Omitted != uint32(len(ids)-iisLogMaxSites) { //nolint:gosec // a small test count
		t.Fatalf("%d rows, omitted %d", len(out.Sites), out.Omitted)
	}
	if out.Sites[0].Name != "W3SVC1" || out.Sites[iisLogMaxSites-1].Name != fmt.Sprintf("W3SVC%d", iisLogMaxSites) {
		t.Fatalf("the lowest site ids are the ones read: %s .. %s", out.Sites[0].Name, out.Sites[iisLogMaxSites-1].Name)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	// The sample bytes are bounded: 32 busy rows with long site names stay under 14 KiB.
	if len(raw) > 14<<10 {
		t.Fatalf("a full group is %d bytes", len(raw))
	}
	t.Logf("32 sites: %d bytes of JSON (%d per site)", len(raw), len(raw)/iisLogMaxSites)
}

func TestIISLogGroupPrivacyNothingFromARequestIsStored(t *testing.T) {
	fx := newIISFixture(t, 1, 2)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	secrets := []string{"/secret/path", "x=1", "q=token", "198.51.100.77", "jdoe", "sid=abc123", "Mozilla", "https://referer.example", "evil.example"}
	fx.append(1,
		iisRow(200, 5),
		"2026-12-06 01:02:03 /secret/path?x=1 q=token 198.51.100.77 jdoe sid=abc123 500 12\r\n",
		"2026-12-06 01:02:03 https://referer.example/p Mozilla/5.0 evil.example 404 8\r\n", // wrong width: skipped, not stored
		"198.51.100.77 jdoe /secret/path\r\n",
	)
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	s := Sample{V: 1, Run: "r", Seq: 2, T: iisT0.Add(15 * time.Second), IISLog: out}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%q reached the sample: %s", secret, raw)
		}
	}
	if row := iisRowOf(t, out, "W3SVC1"); row.Requests != 2 || row.Skipped != 2 {
		t.Fatalf("lines: %+v", row)
	}
	// The only strings in a row are the folder name, the configuration's site name and fixed flag words.
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	for _, site := range tree["iisLog"].(map[string]any)["sites"].([]any) {
		for k, v := range site.(map[string]any) {
			switch x := v.(type) {
			case string:
				if k != "name" && k != "siteName" {
					t.Errorf("free text in field %s: %q", k, x)
				}
			case []any:
				for _, f := range x {
					switch f {
					case IISLogFlagReset, IISLogFlagRollover, IISLogFlagNoTime, IISLogFlagUnverified, IISLogFlagBehind, IISLogFlagUnreadable:
					default:
						t.Errorf("unknown flag %v", f)
					}
				}
			}
		}
	}
}

func TestIISLogGroupAdversarialLogContent(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	huge := strings.Repeat("A", 40<<10)
	fx.append(1,
		"\x00\x01\x02\xff\xfe binary \x00\r\n",
		huge+"\r\n",
		"#Fields: date time sc-status time-taken date\r\n", // repeated name: layout invalid
		iisRow(200, 1),
		"#Fields: sc-status time-taken date time\r\n",
		"500 99999999999 2026-12-06 01:02:03\r\n", // too large
		"500 7 2026-12-06 01:02:03\r\n",
		"\r\n\r\n",
		"#Remark: nothing\r\n",
	)
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	row := iisRowOf(t, out, "W3SVC1")
	if row.IISLogCounts == nil || row.Requests != 1 || row.Status5xx != 1 || row.MaxMs != 7 || row.Skipped < 3 {
		t.Fatalf("hostile lines: %+v", row)
	}
	// Truncated last line, then completed: counted once.
	fx.append(1, "500 7 2026-12-")
	if r := iisRowOf(t, collectIISLog(t, g, iisT0.Add(30*time.Second)), "W3SVC1"); r.Requests != 0 || r.BehindBytes == 0 {
		t.Fatalf("partial line: %+v", r)
	}
	fx.append(1, "06 01:02:03\r\n")
	if r := iisRowOf(t, collectIISLog(t, g, iisT0.Add(45*time.Second)), "W3SVC1"); r.Requests != 1 || r.Status5xx != 1 || r.BehindBytes != 0 {
		t.Fatalf("completed line: %+v", r)
	}
}

func TestIISLogGroupFileRewrittenInPlaceIsAResetNotAGrowth(t *testing.T) {
	fx := newIISFixture(t, 1)
	path := filepath.Join(fx.dir(1), iisDay)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1), iisRow(200, 2))
	collectIISLog(t, g, iisT0.Add(15*time.Second))
	info, _ := os.Stat(path)
	// Same size, different content (a different start time in the header).
	fresh := strings.Replace(iisFields, "00:00:00", "07:07:07", 1) + iisRow(500, 1) + iisRow(500, 2)
	if int64(len(fresh)) != info.Size() {
		t.Fatalf("fixture sizes differ: %d, %d", len(fresh), info.Size())
	}
	writeFile(t, path, []byte(fresh))
	row := iisRowOf(t, collectIISLog(t, g, iisT0.Add(30*time.Second)), "W3SVC1")
	if !iisHasFlag(row, IISLogFlagReset) {
		t.Fatalf("an in-place rewrite must be flagged: %+v", row)
	}
}

func TestIISLogGroupFolderListRefreshIsNotPerTick(t *testing.T) {
	fx := newIISFixture(t, 1)
	changed := false
	g, err := newIISLogGroup(GroupDeps{IISLogSites: fx.discovery, ProcessSetChanged: func() bool { return changed }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	if fx.lists != 1 {
		t.Fatalf("the factory listed %d times", fx.lists)
	}
	now := iisT0
	for i := 0; i < 200; i++ { // 50 minutes at 15 s
		now = now.Add(15 * time.Second)
		if _, err := g.Collect(now, 15); err != nil {
			t.Fatal(err)
		}
	}
	// Once at start, then on the manifest cadence (every 15 minutes): three more in 50 minutes.
	if fx.lists != 4 {
		t.Fatalf("listed %d times in 50 minutes, want 4 (start plus every %d minutes)", fx.lists, sourcesRefreshMin)
	}
	// A process change refreshes sooner, but not on every tick.
	changed = true
	before := fx.lists
	for i := 0; i < 40; i++ { // 10 minutes
		now = now.Add(15 * time.Second)
		if _, err := g.Collect(now, 15); err != nil {
			t.Fatal(err)
		}
	}
	if got := fx.lists - before; got < 1 || got > 3 {
		t.Fatalf("a process change caused %d reads of the settings in 10 minutes, want 1 to 3", got)
	}
}

func TestIISLogGroupFolderListChangesKeepAndDropReaders(t *testing.T) {
	fx := newIISFixture(t, 1, 2)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1))
	keep := g.folders[0].rd
	// Site 2 goes (logging switched off), site 3 appears.
	fx.add(3, "Three", iisFields)
	fx.sites = []IISLogSiteDir{fx.sites[0], fx.sites[2]}
	g.apply(fx.discovery())
	if len(g.folders) != 2 || g.folders[0].rd != keep || g.folders[1].key != "W3SVC3" {
		t.Fatalf("folders after the change: %+v", g.folders)
	}
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	if one := iisRowOf(t, out, "W3SVC1"); one.Requests != 1 || iisHasFlag(one, IISLogFlagReset) {
		t.Fatalf("a folder that stayed keeps its cursor: %+v", one)
	}
	if three := iisRowOf(t, out, "W3SVC3"); three.IISLogCounts != nil || !iisHasFlag(three, IISLogFlagReset) {
		t.Fatalf("the new folder attaches with a reset: %+v", three)
	}
	// Everything goes: silence.
	g.apply(IISLogDiscovery{})
	if _, err := g.Collect(iisT0.Add(30*time.Second), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no folders: %v", err)
	}
}

func TestIISLogGroupSiteNamesAreCleanedAndBounded(t *testing.T) {
	fx := newIISFixture(t)
	long := strings.Repeat("é", 100)
	fx.add(1, "Evil\x00\r\n\tname\x1b[31m "+long, iisFields)
	g := fx.group(t)
	if name := g.folders[0].name; len(name) > iisLogMaxName || strings.ContainsAny(name, "\x00\r\n\t\x1b") || !strings.HasPrefix(name, "Evil") {
		t.Fatalf("name %q", name)
	}
	if got := cleanIISSiteName("  Default Web Site  "); got != "Default Web Site" {
		t.Fatalf("trim: %q", got)
	}
}

func TestIISLogGroupBadIDsAreIgnored(t *testing.T) {
	fx := newIISFixture(t, 1)
	fx.sites = append(fx.sites,
		IISLogSiteDir{ID: "", Name: "none", Dir: fx.dir(2)},
		IISLogSiteDir{ID: "1x", Name: "letters", Dir: fx.dir(3)},
		IISLogSiteDir{ID: "99999999999", Name: "long", Dir: fx.dir(4)},
		IISLogSiteDir{ID: "5", Name: "no dir", Dir: ""})
	g := fx.group(t)
	if len(g.folders) != 1 || g.folders[0].key != "W3SVC1" {
		t.Fatalf("folders: %+v", g.folders)
	}
	if n, ok := IISLogSiteNumber("W3SVC12"); !ok || n != 12 {
		t.Fatalf("number: %d %v", n, ok)
	}
	for _, bad := range []string{"W3SVC", "W3SVCx", "w3svc1", "W3SVC1 ", "W3SVC-1", ""} {
		if _, ok := IISLogSiteNumber(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestIISLogGroupSurvivesTheClockStepBack(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	fx.append(1, iisRow(200, 1))
	out := collectIISLog(t, g, iisT0.Add(-time.Hour))
	if out.CoverSec != 0 || iisRowOf(t, out, "W3SVC1").Requests != 1 {
		t.Fatalf("clock back: %+v", out)
	}
}

func TestIISLogGroupIsAnOptionalGroupOutsideTheCoreTier(t *testing.T) {
	g := &iisLogGroup{}
	if g.Name() != "iisLog" || !g.Optional() || coreTier(g.Name()) {
		t.Fatal("the request-log reader must be an optional, non-core group so the recorder's own overspend can slow it")
	}
	info, ok := CollectorOfGroup("iisLog")
	if !ok || info.ID != "web.iislog" || info.Always || info.Kind != KindFile || info.Load != LoadLight {
		t.Fatalf("catalogue entry: %+v", info)
	}
	// It can be switched off like its neighbours.
	cfg := Default()
	off := false
	cfg.Collectors = map[string]CollectorSetting{"web.iislog": {On: &off}}
	if cfg.CollectorOn("web.iislog") {
		t.Fatal("web.iislog cannot be switched off")
	}
}

func TestIISLogSampleRoundTripsAndOldSamplesDecode(t *testing.T) {
	zero := uint64(0)
	in := Sample{V: 1, T: iisT0, IISLog: &IISLogGroup{CoverSec: 15, Omitted: 2, ReadCapped: true, Sites: []IISLogSite{
		{Name: "W3SVC1", SiteName: "A", IISLogCounts: &IISLogCounts{Requests: zero, Status5xx: 3}, IISLogTimes: &IISLogTimes{Timed: 3, P95Ms: 0, MaxMs: 0}, Flags: []string{IISLogFlagBehind}},
		{Name: "W3SVC2", Flags: []string{IISLogFlagReset}},
	}}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Sample
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	a, b := out.IISLog.Sites[0], out.IISLog.Sites[1]
	if a.IISLogCounts == nil || a.Status5xx != 3 || a.IISLogTimes == nil || a.Timed != 3 || b.IISLogCounts != nil || b.IISLogTimes != nil || !out.IISLog.ReadCapped {
		t.Fatalf("round trip: %s -> %+v", raw, out.IISLog)
	}
	// A sample written before this group existed decodes with no iisLog.
	var old Sample
	if err := json.Unmarshal([]byte(`{"v":1,"run":"r","seq":1,"t":"2026-12-06T01:00:00Z","cpu":1.5}`), &old); err != nil || old.IISLog != nil {
		t.Fatalf("old sample: %v %+v", err, old.IISLog)
	}
	// A requests count of 0 is written (a measured zero); a row that counted nothing has no counts at all.
	if !strings.Contains(string(raw), `"requests":0`) || strings.Count(string(raw), `"requests"`) != 1 {
		t.Fatalf("requests field: %s", raw)
	}
	applied := Sample{}
	applyGroup(&applied, "iisLog", in.IISLog)
	applyGroup(&applied, "iisLog", &HTTPGroup{}) // a wrong type leaves the field alone
	if applied.IISLog != in.IISLog {
		t.Fatal("applyGroup did not set the iisLog field")
	}
}

// A sample of this group has a hard size: the site cap times the largest row any value can make.
func TestIISLogWorstCaseSampleBytes(t *testing.T) {
	const maxU64 = ^uint64(0)
	row := IISLogSite{
		Name: "W3SVC4294967295", SiteName: strings.Repeat("n", iisLogMaxName),
		IISLogCounts: &IISLogCounts{Requests: maxU64, Status2xx: maxU64, Status3xx: maxU64, Status4xx: maxU64, Status5xx: maxU64, Status500: maxU64, Status502: maxU64, Status503: maxU64, Status504: maxU64},
		IISLogTimes:  &IISLogTimes{Timed: maxU64, Over1s: maxU64, Over5s: maxU64, Over30s: maxU64, P50Ms: 1<<32 - 1, P95Ms: 1<<32 - 1, P99Ms: 1<<32 - 1, MaxMs: 1<<32 - 1},
		Skipped:      maxU64, BehindBytes: maxU64,
		Flags: []string{IISLogFlagReset, IISLogFlagRollover, IISLogFlagNoTime, IISLogFlagUnverified, IISLogFlagBehind, IISLogFlagUnreadable},
	}
	g := IISLogGroup{CoverSec: 1<<32 - 1, Omitted: 1<<32 - 1, ReadCapped: true}
	for i := 0; i < iisLogMaxSites; i++ {
		g.Sites = append(g.Sites, row)
	}
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 32 << 10
	if len(raw) > limit {
		t.Fatalf("the largest possible sample of this group is %d bytes, limit %d", len(raw), limit)
	}
	t.Logf("largest possible group: %d bytes for %d sites", len(raw), iisLogMaxSites)
}
