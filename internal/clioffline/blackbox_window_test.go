package clioffline

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// ReadWindow, SamplesInGroups and SummarizeGroups are what `unravis ops blackbox` and `unravis ops coverage` read the recording with.
// record(t, n) (blackbox_test.go) writes n samples 20 s apart from 10:59:30 UTC, so 2 of them are in the 10:00 file and the rest in the
// 11:00 file.

func openRecording(t *testing.T, dir string) (blackbox.Source, blackbox.Manifest) {
	t.Helper()
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	mr, err := src.Manifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return src, mr.Manifest
}

func TestGroupPresenceTableCoversEveryGroup(t *testing.T) {
	var present, copiers []string
	for n := range groupPresent {
		present = append(present, n)
	}
	for n := range groupCopiers {
		copiers = append(copiers, n)
	}
	sort.Strings(present)
	sort.Strings(copiers)
	if !reflect.DeepEqual(present, copiers) {
		t.Errorf("a group has no presence rule (or the other way round):\n%v\n%v", present, copiers)
	}
}

func TestGroupsPresentAndGroupValuesSeeOnlyWhatTheSampleHolds(t *testing.T) {
	cpu, mem := 12.5, uint64(8<<30)
	s := blackbox.Sample{V: 1, Run: "r", Seq: 3, T: t0, CPU: &cpu, MemAvail: &mem, Procs: []blackbox.ProcRow{{PID: 7, Name: "a.exe"}}}
	if got := GroupsPresent(&s); !reflect.DeepEqual(got, []string{"cpu", "memory", "procs"}) {
		t.Errorf("present %v", got)
	}
	if v := GroupValues(&s, "cpu"); len(v) != 1 || v["cpu"].(interface{ String() string }).String() != "12.5" {
		t.Errorf("cpu %v", v)
	}
	if v := GroupValues(&s, "memory"); v["memAvail"].(interface{ String() string }).String() != "8589934592" || len(v) != 1 {
		t.Errorf("memory %v", v)
	}
	for _, g := range []string{"disk", "network", "http", "nope"} {
		if v := GroupValues(&s, g); v == nil || len(v) != 0 {
			t.Errorf("%s: %v (a missing reading is absent, never 0)", g, v)
		}
	}
}

func TestCutGroupsKeepsTheHeaderAndTheNamedGroupsOnly(t *testing.T) {
	cpu, mem := 1.0, uint64(5)
	in := []blackbox.Sample{{V: 1, Run: "r", Seq: 1, T: t0, CPU: &cpu, MemAvail: &mem, Missing: []string{"host: slow"}}}
	out := CutGroups(in, []string{"cpu", "nope"})
	if out[0].CPU == nil || out[0].MemAvail != nil || out[0].Seq != 1 || out[0].Run != "r" || !out[0].T.Equal(t0) || len(out[0].Missing) != 1 {
		t.Errorf("%+v", out[0])
	}
	if in[0].MemAvail == nil {
		t.Error("the input was changed")
	}
}

func TestReadWindowGivesOneHourlyFileAtATimeAndStopsWhenAsked(t *testing.T) {
	src, m := openRecording(t, record(t, 12))
	var batches []int
	wr, e := ReadWindow(context.Background(), src, m, WindowOptions{From: t0, To: t0.Add(2 * time.Hour), Each: func(s []blackbox.Sample) bool {
		batches = append(batches, len(s))
		return true
	}})
	if e != nil || !reflect.DeepEqual(batches, []int{2, 10}) || !wr.Complete() {
		t.Fatalf("batches %v, %+v, %v", batches, wr, e)
	}
	batches = nil
	wr, _ = ReadWindow(context.Background(), src, m, WindowOptions{From: t0, To: t0.Add(2 * time.Hour), Each: func(s []blackbox.Sample) bool {
		batches = append(batches, len(s))
		return false
	}})
	if !wr.Stopped || wr.Complete() || len(batches) != 1 {
		t.Errorf("stopped %v, batches %v", wr.Stopped, batches)
	}
}

func TestReadWindowCutsTheWindowExactly(t *testing.T) {
	src, m := openRecording(t, record(t, 6)) // 10:59:30, 10:59:50, 11:00:10, 11:00:30, 11:00:50, 11:01:10
	times := func(from, to time.Time) []string {
		var out []string
		_, _ = ReadWindow(context.Background(), src, m, WindowOptions{From: from, To: to, Each: func(s []blackbox.Sample) bool {
			for _, x := range s {
				out = append(out, x.T.Format("15:04:05"))
			}
			return true
		}})
		return out
	}
	at := time.Date(2026, 10, 27, 10, 59, 50, 0, time.UTC)
	if got := times(at, at.Add(40*time.Second)); !reflect.DeepEqual(got, []string{"10:59:50", "11:00:10"}) {
		t.Errorf("from included, to excluded: %v", got) // 11:00:30 is AT to
	}
	if got := times(at.Add(time.Second), at.Add(time.Second+time.Minute)); !reflect.DeepEqual(got, []string{"11:00:10", "11:00:30", "11:00:50"}) {
		t.Errorf("%v", got)
	}
}

func TestReadWindowByteBudgetStopsAfterTheFileThatSpentIt(t *testing.T) {
	src, m := openRecording(t, record(t, 12))
	var asked []int64
	var batches []int
	wr, e := ReadWindow(context.Background(), src, m, WindowOptions{From: t0, To: t0.Add(2 * time.Hour),
		AddRead: func(n int64) bool {
			asked = append(asked, n)
			return len(asked) == 1 // the first chunk is paid for, the next one is not
		},
		Each: func(s []blackbox.Sample) bool { batches = append(batches, len(s)); return true }})
	if e != nil || !wr.BytesCut || wr.Complete() {
		t.Fatalf("%+v %v", wr, e)
	}
	if !reflect.DeepEqual(batches, []int{2}) { // the 10 samples of the second file were not delivered: they were not paid for
		t.Errorf("batches %v", batches)
	}
	if len(asked) != 2 || asked[0] <= 0 {
		t.Errorf("asked %v", asked)
	}
}

func TestSamplesInGroupsRowBudgetStopsAtTheRowThatIsNotPaidFor(t *testing.T) {
	src, m := openRecording(t, record(t, 12))
	paid := 0
	rows, wr, e := SamplesInGroups(context.Background(), src, m, WindowOptions{From: t0, To: t0.Add(2 * time.Hour)}, []string{"cpu"}, func() bool {
		paid++
		return paid <= 5
	})
	if e != nil || len(rows) != 5 || !wr.Stopped {
		t.Fatalf("%d rows, %+v, %v", len(rows), wr, e)
	}
	for i, r := range rows {
		if r.CPU == nil || *r.CPU != float64(i) || r.MemAvail != nil {
			t.Errorf("row %d: %+v", i, r)
		}
	}
}

func TestSummarizeGroupsOverSeveralFilesIsTheSummaryOfAllSamples(t *testing.T) {
	src, m := openRecording(t, record(t, 6))
	sums, wr, e := SummarizeGroups(context.Background(), src, m, WindowOptions{From: t0, To: t0.Add(2 * time.Hour)}, []string{"cpu", "memory"}, nil)
	if e != nil || !wr.Complete() || len(sums) != 2 {
		t.Fatalf("%+v %v", wr, e)
	}
	if sums[0].Group != "cpu" || len(sums[0].Figures) != 1 {
		t.Fatalf("%+v", sums[0])
	}
	if f := sums[0].Figures[0]; f.Name != "cpu" || f.Count != 6 || f.Min != 0 || f.Max != 5 || f.Avg != 2.5 {
		t.Errorf("%+v", f)
	}
	if len(sums[1].Figures) != 0 { // the recording has no memory reading: nothing is counted as 0
		t.Errorf("memory %+v", sums[1])
	}
}

func TestHoldsCaseDataSeesACaseStoreAndLeavesARecordingAlone(t *testing.T) {
	dir := record(t, 2)
	if HoldsCaseData(dir) {
		t.Error("a recording folder was taken for case data")
	}
	if err := os.WriteFile(filepath.Join(dir, "case.key"), []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !HoldsCaseData(dir) {
		t.Error("a case key was not seen")
	}
	if HoldsCaseData(filepath.Join(dir, "nope")) {
		t.Error("a folder that cannot be read counts as clean here")
	}
}

func TestValidGroupAndGroupNamesAgree(t *testing.T) {
	for _, n := range GroupNames() {
		if !ValidGroup(n) {
			t.Errorf("%s", n)
		}
	}
	if ValidGroup("") || ValidGroup("nope") {
		t.Error("an unknown name is valid")
	}
}
