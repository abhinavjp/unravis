package blackbox

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// SWP-1213-3: the server facts read decodes only the hourly facts and paths lines of a window, not every sample.

// groupsRecording writes hours of 15-second samples, each with a busy process list, and a facts and paths reading at the top of every
// hour whose certificate list changes every hour. It returns the source, the manifest and the window.
func groupsRecording(t testing.TB, hours int) (mapSource, Manifest, time.Time, time.Time) {
	t.Helper()
	files := map[string][]byte{}
	var m Manifest
	m.Format = 1
	cpu := 12.5
	ws := uint64(1 << 30)
	procs := make([]ProcRow, 40)
	for i := range procs {
		procs[i] = ProcRow{PID: uint32(1000 + i), Name: "w3wp" + strconv.Itoa(i) + ".exe", CPUPct: &cpu, WS: &ws}
	}
	seq := uint64(0)
	for h := 0; h < hours; h++ {
		hour := t0.Add(time.Duration(h) * time.Hour)
		var b strings.Builder
		for i := 0; i < 240; i++ {
			seq++
			s := Sample{V: FormatVersion, Run: "r1", Seq: seq, T: hour.Add(time.Duration(i) * 15 * time.Second), CPU: &cpu, Procs: procs}
			if i == 0 {
				s.Facts = &FactsGroup{OS: "Windows Server 2019", Services: []ServiceFact{{Name: "W3SVC", State: "running"}},
					Certs: []CertFact{{Thumbprint: strings.Repeat(strconv.Itoa(h%10), 40), NotAfter: "2027-06-01T00:00:00Z"}}}
				s.Paths = &PathsGroup{Paths: []PathFact{{Path: `C:\inetpub\logs`, Exists: true, Dir: true}}} // winok: fixture text, never opened
			}
			line, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(line)
			b.WriteByte('\n')
		}
		name := FileNameFor(hour)
		files[name] = []byte(b.String())
		m.Files = append(m.Files, FileEntry{Name: name, Hour: hour})
	}
	return mapSource{files: files}, m, t0, t0.Add(time.Duration(hours) * time.Hour)
}

func TestFactsReadDecodesOnlyTheHourlyLinesAndGivesTheSameAnswer(t *testing.T) {
	src, m, from, to := groupsRecording(t, 6)
	all, allRep, err := ReadSamples(context.Background(), src, m, from, to)
	if err != nil {
		t.Fatal(err)
	}
	some, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if len(some) != 6 {
		t.Fatalf("kept %d samples, want only the 6 hourly ones", len(some))
	}
	if rep.Samples != allRep.Samples || rep.Samples != 6*240 || rep.Files != allRep.Files || rep.CoverageIncomplete() {
		t.Fatalf("the report must still count every sample of the window: %+v vs %+v", rep, allRep)
	}
	if !reflect.DeepEqual(BuildFactsView(some), BuildFactsView(all)) {
		t.Fatal("the facts answer must not change")
	}
	pa, pat := BuildPathsView(all)
	ps, pst := BuildPathsView(some)
	if !reflect.DeepEqual(pa, ps) || !reflect.DeepEqual(pat, pst) {
		t.Fatal("the paths answer must not change")
	}
}

func TestFactsReadStillReportsTornCorruptAndNewerLines(t *testing.T) {
	name := FileNameFor(t0)
	good := func(i int, facts bool) string {
		s := Sample{V: FormatVersion, Run: "r1", Seq: uint64(i + 1), T: t0.Add(time.Duration(i) * 15 * time.Second)}
		if facts {
			s.Facts = &FactsGroup{OS: "Windows"}
		}
		b, _ := json.Marshal(s)
		return string(b) + "\n"
	}
	opts := ReadOptions{Groups: FactsReadGroups()}
	read := func(body string) ([]Sample, ReadReport) {
		src := mapSource{files: map[string][]byte{name: []byte(body)}}
		got, rep, err := ReadSamplesWith(context.Background(), src, Manifest{Format: 1, Files: []FileEntry{{Name: name, Hour: t0}}}, t0, t0.Add(time.Hour), opts)
		if err != nil {
			t.Fatal(err)
		}
		return got, rep
	}
	if got, rep := read(good(0, true) + good(1, false) + `{"v":1,"run":"r1","t":"2026-10-27T10:`); len(got) != 1 || len(rep.Torn) != 1 || len(rep.Corrupt) != 0 {
		t.Fatalf("a cut last line must be torn: %d %+v", len(got), rep)
	}
	if got, rep := read(good(0, true) + "{not json\n" + good(2, false)); len(got) != 1 || len(rep.Corrupt) != 1 {
		t.Fatalf("a bad line in the middle must be corrupt: %d %+v", len(got), rep)
	}
	if _, rep := read(good(0, true) + `{"v":` + strconv.Itoa(FormatVersion+1) + `,"run":"r1","t":"2026-10-27T10:00:30Z"}` + "\n"); !rep.Newer {
		t.Fatalf("a line of a newer recorder must be flagged: %+v", rep)
	}
	if _, rep := read(good(0, false) + good(400, false)); rep.Samples != 1 {
		t.Fatalf("a line outside the window must not be counted: %+v", rep)
	}
}

// A line the read does not need does not spend the sample budget, so a long window of facts is not cut by the samples around them.
func TestFactsReadIsNotCutByTheSampleBudget(t *testing.T) {
	old := maxReadTotalSamples
	maxReadTotalSamples = 50
	t.Cleanup(func() { maxReadTotalSamples = old })
	src, m, from, to := groupsRecording(t, 3)
	got, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || rep.Limited {
		t.Fatalf("kept %d, limited %v: the hourly lines must all be read", len(got), rep.Limited)
	}
	if _, full, _ := ReadSamples(context.Background(), src, m, from, to); !full.Limited {
		t.Fatal("control: the full read must hit the budget of 50")
	}
}

// Footprint budget: the facts read of a day allocates far less than decoding every sample (measured at about 1/40 on 4 hours; the
// budget is 1/4 so the test is not tied to one machine).
func TestFactsReadAllocatesAQuarterOfAFullRead(t *testing.T) {
	src, m, from, to := groupsRecording(t, 4)
	ctx := context.Background()
	full := testing.AllocsPerRun(3, func() { _, _, _ = ReadSamples(ctx, src, m, from, to) })
	facts := testing.AllocsPerRun(3, func() { _, _, _ = ReadSamplesWith(ctx, src, m, from, to, ReadOptions{Groups: FactsReadGroups()}) })
	t.Logf("allocations: full read %.0f, facts read %.0f", full, facts)
	if facts*4 > full {
		t.Fatalf("facts read allocates %.0f, more than a quarter of the full read's %.0f", facts, full)
	}
}

// The changes list stops at FactsMaxChanges while it is built (it never holds every change of the window); the rest is counted.
func TestFactsViewCountsChangesPastTheCapWithoutKeepingThem(t *testing.T) {
	var samples []Sample
	n := 5*FactsMaxChanges + 50 // a flapping service: every reading is a change
	for i := 0; i < n; i++ {
		state := "running"
		if i%2 == 1 {
			state = "stopped"
		}
		samples = append(samples, factsSample(t0.Add(time.Duration(i)*time.Hour), &FactsGroup{Services: []ServiceFact{{Name: "W3SVC", State: state}}}))
	}
	v := BuildFactsView(samples)
	if len(v.Changes) != FactsMaxChanges || v.ChangesMore != n-1-FactsMaxChanges || cap(v.Changes) > 2*FactsMaxChanges {
		t.Fatalf("changes %d (cap %d), more %d", len(v.Changes), cap(v.Changes), v.ChangesMore)
	}
}

// Lines that are only checked have their own budget: a recording of many tiny lines stops as Limited.
func TestFactsReadStopsAtTheCheckBudget(t *testing.T) {
	old := maxReadTotalChecks
	maxReadTotalChecks = 20
	t.Cleanup(func() { maxReadTotalChecks = old })
	src, m, from, to := groupsRecording(t, 1)
	_, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Limited || !rep.CoverageIncomplete() {
		t.Fatalf("the check budget must stop the read as Limited: %+v", rep)
	}
}

// A read with no options never spends the check budget, even when it is spent out.
func TestFullReadIgnoresTheCheckBudget(t *testing.T) {
	old := maxReadTotalChecks
	maxReadTotalChecks = 0
	t.Cleanup(func() { maxReadTotalChecks = old })
	src, m, from, to := groupsRecording(t, 1)
	got, rep, err := ReadSamples(context.Background(), src, m, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Limited || len(got) != 240 {
		t.Fatalf("kept %d, limited %v: a full read must not use the check budget", len(got), rep.Limited)
	}
}
