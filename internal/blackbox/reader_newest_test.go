package blackbox

import (
	"context"
	"strings"
	"testing"
	"time"
)

// BL-AUD-075: when the byte budget runs out, the OLDEST hours are left out, never
// the newest. A week read on a busy recorder used to stop about 39 hours before
// now, because the files were read oldest first until the budget was spent.
func TestReadSamplesBudgetKeepsNewestHours(t *testing.T) {
	const hours, perHour = 6, 20
	files := map[string][]byte{}
	var entries []FileEntry
	fileBytes := 0
	for h := 0; h < hours; h++ {
		start := t0.Add(time.Duration(h) * time.Hour)
		var b strings.Builder
		for i := 0; i < perHour; i++ {
			b.WriteString(sampleLine(start.Add(time.Duration(i)*time.Minute), uint64(h*perHour+i+1)))
		}
		files[FileNameFor(start)] = []byte(b.String())
		fileBytes = b.Len()
		entries = append(entries, FileEntry{Name: FileNameFor(start), Hour: start})
	}
	old := maxReadTotalBytes
	// Room for two and a half files: the newest two are read whole, the third is
	// stopped part way and must be left out with every older one.
	maxReadTotalBytes = int64(fileBytes*5/2) + 1
	t.Cleanup(func() { maxReadTotalBytes = old })
	var opens []string
	got, rep, err := ReadSamples(context.Background(), mapSource{files: files, opens: &opens}, Manifest{Format: 1, Files: entries},
		t0, t0.Add(hours*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Limited || !rep.CoverageIncomplete() || rep.Incomplete() {
		t.Fatalf("budget stop not reported as limited coverage: %+v", rep)
	}
	if rep.OmittedFiles != hours-2 {
		t.Fatalf("OmittedFiles = %d, want %d (the stopped file and every older one)", rep.OmittedFiles, hours-2)
	}
	if len(got) != 2*perHour || rep.Samples != len(got) {
		t.Fatalf("got %d samples (report %d), want the two newest hours whole (%d)", len(got), rep.Samples, 2*perHour)
	}
	if want := t0.Add((hours - 2) * time.Hour); !rep.CoveredFrom.Equal(want) {
		t.Fatalf("CoveredFrom = %v, want %v", rep.CoveredFrom, want)
	}
	newest := t0.Add((hours-1)*time.Hour + (perHour-1)*time.Minute)
	if !got[len(got)-1].T.Equal(newest) {
		t.Fatalf("last sample %v, want the newest %v", got[len(got)-1].T, newest)
	}
	if want := t0.Add((hours - 2) * time.Hour); !got[0].T.Equal(want) {
		t.Fatalf("first sample %v, want the start of the second newest hour %v (no head of a stopped file)", got[0].T, want)
	}
	for i := 1; i < len(got); i++ {
		if !got[i-1].T.Before(got[i].T) {
			t.Fatalf("samples not in time order at %d: %v then %v", i, got[i-1].T, got[i].T)
		}
	}
	if opens[0] != FileNameFor(t0.Add((hours-1)*time.Hour)) {
		t.Fatalf("first file opened %s, want the newest", opens[0])
	}
	for _, name := range opens {
		if name == FileNameFor(t0) {
			t.Fatal("the oldest file was opened after the budget was spent")
		}
	}
}

// A read within the budget is unchanged by the newest-first order: every file,
// in time order, nothing omitted.
func TestReadSamplesNewestFirstWholeReadIsInOrder(t *testing.T) {
	files := map[string][]byte{}
	var entries []FileEntry
	for h := 0; h < 4; h++ {
		start := t0.Add(time.Duration(h) * time.Hour)
		files[FileNameFor(start)] = []byte(sampleLine(start, uint64(2*h+1)) + sampleLine(start.Add(30*time.Minute), uint64(2*h+2)))
		entries = append(entries, FileEntry{Name: FileNameFor(start), Hour: start})
	}
	got, rep, err := ReadSamples(context.Background(), mapSource{files: files}, Manifest{Format: 1, Files: entries}, t0, t0.Add(4*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.CoveredFrom.Equal(t0) || rep.CoverageIncomplete() || rep.OmittedFiles != 0 || rep.Files != 4 || len(got) != 8 || rep.Samples != 8 {
		t.Fatalf("whole read: %d samples, report %+v", len(got), rep)
	}
	for i, s := range got {
		if s.Seq != uint64(i+1) {
			t.Fatalf("sample %d has seq %d: not in time order", i, s.Seq)
		}
	}
}

// Not even the newest file fits: nothing is complete, so CoveredFrom is the end.
func TestReadSamplesNewestFileOverBudgetCoversNothing(t *testing.T) {
	body := []byte(sampleLine(t0, 1) + sampleLine(t0.Add(time.Minute), 2))
	old := maxReadTotalBytes
	maxReadTotalBytes = int64(len(body) / 2)
	t.Cleanup(func() { maxReadTotalBytes = old })
	_, rep, err := ReadSamples(context.Background(), mapSource{files: map[string][]byte{FileNameFor(t0): body}},
		Manifest{Format: 1, Files: []FileEntry{{Name: FileNameFor(t0), Hour: t0}}}, t0, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Limited || !rep.CoveredFrom.Equal(t0.Add(time.Hour)) {
		t.Fatalf("report %+v", rep)
	}
}
