package blackbox

import (
	"context"
	"io"
	"testing"
	"time"
)

// SWP-1213-3: the facts read checks the lines it does not need without spending the read's byte budget on them, so a 7-day window of
// a busy recorder (far more than the 128 MB budget in all) still returns every hour's facts. The budget is made small here instead of
// writing a recording of more than 128 MB.

func recordingBytes(src mapSource) int64 {
	var n int64
	for _, b := range src.files {
		n += int64(len(b))
	}
	return n
}

func TestSWP12133FactsReadIsNotCutBySkippedBytes(t *testing.T) {
	const hours = 7 * 24
	src, m, from, to := groupsRecording(t, hours)
	total := recordingBytes(src)
	old := maxReadTotalBytes
	// A tenth of the recording: a full read is cut, but the hourly facts lines (one of 240 lines an hour) fit many times over.
	maxReadTotalBytes = total / 10
	t.Cleanup(func() { maxReadTotalBytes = old })

	got, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != hours || rep.Limited || rep.OmittedFiles != 0 || rep.CoverageIncomplete() {
		t.Fatalf("kept %d of %d hourly readings, limited %v, omitted %d: the skipped lines spent the byte budget", len(got), hours, rep.Limited, rep.OmittedFiles)
	}
	if rep.Samples != hours*240 {
		t.Fatalf("counted %d samples, want every line of the window (%d)", rep.Samples, hours*240)
	}
	if got[0].T != from || !got[len(got)-1].T.Equal(to.Add(-time.Hour)) {
		t.Fatalf("first %s last %s: the oldest or newest hour is missing", got[0].T, got[len(got)-1].T)
	}
	// Control: the same budget still cuts a full read (the change is only on the facts path).
	if _, full, _ := ReadSamples(context.Background(), src, m, from, to); !full.Limited {
		t.Fatal("control: a full read must still be cut by the byte budget")
	}
}

// The decoded facts lines still spend the byte budget: a budget smaller than one hourly facts line stops the read as Limited.
func TestSWP12133FactsReadDecodedLinesStillSpendTheByteBudget(t *testing.T) {
	src, m, from, to := groupsRecording(t, 3)
	old := maxReadTotalBytes
	maxReadTotalBytes = 100
	t.Cleanup(func() { maxReadTotalBytes = old })
	_, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Limited {
		t.Fatalf("the decoded lines must still spend the byte budget: %+v", rep)
	}
}

// The checked lines have their own byte budget, so a recording of huge lines the read does not need still stops (Limited).
func TestSWP12133FactsReadStopsAtTheCheckByteBudget(t *testing.T) {
	src, m, from, to := groupsRecording(t, 3)
	old := maxReadCheckBytes
	maxReadCheckBytes = recordingBytes(src) / 10
	t.Cleanup(func() { maxReadCheckBytes = old })
	got, rep, err := ReadSamplesWith(context.Background(), src, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Limited || !rep.CoverageIncomplete() {
		t.Fatalf("the check byte budget must stop the read as Limited: %+v", rep)
	}
	// BL-AUD-075 still holds: what is kept is the newest hour.
	if len(got) != 1 || !got[0].T.Equal(to.Add(-time.Hour)) {
		t.Fatalf("kept %d readings: want the newest hour only", len(got))
	}
}

// slowShare is a recording on a share that takes a minute per hourly file (on the read's clock, readNow).
type slowShare struct {
	mapSource
	clock *time.Time
}

func (s slowShare) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	*s.clock = s.clock.Add(time.Minute)
	return s.mapSource.OpenFile(ctx, name)
}

// SWP-1213-3 review: on a slow share a 7-day facts read must not run into the read's deadline and fail the whole answer. With
// StopBefore it stops as Limited when the deadline is that close and keeps the newest hours read so far.
func TestSWP12133FactsReadStopsBeforeTheDeadlineAndKeepsTheNewestHours(t *testing.T) {
	const hours = 7 * 24
	src, m, from, to := groupsRecording(t, hours)
	clock := time.Now()
	old := readNow
	readNow = func() time.Time { return clock }
	t.Cleanup(func() { readNow = old })
	// The deadline is an hour away on the read's clock; each file takes a minute, so about 52 files are read before 8 s are left.
	ctx, cancel := context.WithDeadline(context.Background(), clock.Add(time.Hour))
	defer cancel()
	got, rep, err := ReadSamplesWith(ctx, slowShare{src, &clock}, m, from, to, ReadOptions{Groups: FactsReadGroups(), StopBefore: 8 * time.Second})
	if err != nil {
		t.Fatalf("the read must answer with what it has, not fail: %v", err)
	}
	if !rep.Limited || !rep.CoverageIncomplete() || rep.OmittedFiles == 0 {
		t.Fatalf("a read stopped by the deadline must say Limited and the files it left out: %+v", rep)
	}
	if len(got) == 0 || len(got) >= hours {
		t.Fatalf("kept %d of %d hours: want part of the window", len(got), hours)
	}
	// The kept hours are the newest, with no hole.
	for i, s := range got {
		want := to.Add(-time.Duration(len(got)-i) * time.Hour)
		if !s.T.Equal(want) {
			t.Fatalf("reading %d at %s, want %s: the newest hours must be kept without a hole", i, s.T, want)
		}
	}
	if len(got)+rep.OmittedFiles != hours {
		t.Fatalf("kept %d and omitted %d of %d hours", len(got), rep.OmittedFiles, hours)
	}

	// Control: without StopBefore the same slow read goes on (the hard deadline is far on the real clock).
	clock = time.Now()
	all, full, err := ReadSamplesWith(ctx, slowShare{src, &clock}, m, from, to, ReadOptions{Groups: FactsReadGroups()})
	if err != nil || full.Limited || len(all) != hours {
		t.Fatalf("control: kept %d, limited %v, err %v", len(all), full.Limited, err)
	}
}

// The check byte budget fits the read's share of the 40 s read timeout at a slow share's rate (see maxReadCheckBytes).
func TestSWP12133CheckByteBudgetFitsTheReadTimeout(t *testing.T) {
	const slowShareBytesPerSecond = 32 << 20
	if secs := maxReadCheckBytes / slowShareBytesPerSecond; secs > 32 {
		t.Fatalf("the check byte budget takes %d s at 32 MiB/s, more than the 32 s the facts read has", secs)
	}
}
