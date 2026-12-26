package blackbox

import (
	"bufio"
	"context"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestBL1009Measure prints the numbers of docs/blackbox/BL-1009-footprint.md: bytes and time, raw against per-minute summary,
// for 1 hour, 24 hours and 7 days of the synthetic busy-server recording at 15 s. It runs only when asked:
//
//	UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox -run TestBL1009Measure -count=1 -v
func TestBL1009Measure(t *testing.T) {
	if os.Getenv("UNRAVIS_BL1009_MEASURE") != "1" {
		t.Skip("set UNRAVIS_BL1009_MEASURE=1 to measure")
	}
	const hours = 7 * 24
	dir := logTempDir(t)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rng := rand.New(rand.NewSource(1009)) //nolint:gosec // a fixed synthetic workload
	var netIn, netOut uint64
	var rawBytes int64
	seq := uint64(0)
	for h := range hours {
		f, err := os.Create(filepath.Join(dir, FileNameFor(start.Add(time.Duration(h)*time.Hour)))) //nolint:gosec // test data in a temp folder made by this test
		if err != nil {
			t.Fatal(err)
		}
		w := bufio.NewWriter(f)
		for i := range 240 {
			seq++
			netIn += uint64(20000 + rng.Intn(60000))  //nolint:gosec // test data in a temp folder made by this test
			netOut += uint64(40000 + rng.Intn(90000)) //nolint:gosec // test data in a temp folder made by this test
			s := sumSample(rng, start.Add(time.Duration(h)*time.Hour+time.Duration(i)*15*time.Second), "run", seq, netIn, netOut)
			// A busy server's process rows: most of a real sample's bytes, and never part of a summary.
			for p := range 15 {
				s.Procs = append(s.Procs, ProcRow{PID: uint32(1000 + p), Name: "worker" + string(rune('a'+p)), CPUPct: sumF(rng.Float64() * 10), WS: sumU(uint64(rng.Intn(1 << 30))), Private: sumU(uint64(rng.Intn(1 << 30)))}) //nolint:gosec // test data in a temp folder made by this test
			}
			line, _ := json.Marshal(s)
			n, _ := w.Write(append(line, '\n'))
			rawBytes += int64(n)
		}
		w.Flush() //nolint:errcheck,gosec // a measurement file of this test
		f.Close() //nolint:errcheck,gosec // a measurement file of this test
	}
	end := start.Add(hours * time.Hour)
	clk := &clock{t: end.Add(time.Hour)}
	s := openT(t, dir, "measure", clk)
	m := s.Manifest()
	if len(m.Files) != hours {
		t.Fatalf("%d files", len(m.Files))
	}
	t.Logf("recording: %d hours, %d samples, %.1f MiB raw, %.0f bytes a sample, %.2f MiB an hour", hours, m.SampleCount(), float64(rawBytes)/(1<<20), float64(rawBytes)/float64(m.SampleCount()), float64(rawBytes)/hours/(1<<20))

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	t0 := time.Now()
	res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: hours})
	build := time.Since(t0)
	runtime.ReadMemStats(&after)
	if res.Built != hours || res.Marked != 0 {
		t.Fatalf("pass = %+v", res)
	}
	t.Logf("build: %d summaries in %s without rests = %.0f ms an hour of recording (with the load limit: about %.1f s an hour, at most a fifth of one core); %.1f MiB allocated an hour",
		res.Built, build.Round(time.Millisecond), float64(build.Milliseconds())/hours, float64(build.Milliseconds())/hours*(1+summaryRestFactor)/1000, float64(after.TotalAlloc-before.TotalAlloc)/hours/(1<<20))
	t.Logf("disk: summaries %.2f MiB = %.0f KiB an hour = %.2f%% of the raw bytes", float64(res.Bytes)/(1<<20), float64(res.Bytes)/hours/1024, 100*float64(res.Bytes)/float64(rawBytes))
	one, _ := os.ReadFile(filepath.Join(dir, SummaryNameFor(start))) //nolint:gosec // test data in a temp folder made by this test
	sum, err := decodeSummary(one)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("one summary: %d figures, %d bytes", len(sum.Rollup), len(one))
	// The busiest-processes list (decision D-6) is part of each summary: its share of the summary and of the raw hour.
	var procBytes int64
	for h := range hours {
		data, _ := os.ReadFile(filepath.Join(dir, SummaryNameFor(start.Add(time.Duration(h)*time.Hour)))) //nolint:gosec // test data in a temp folder made by this test
		if hd, err := readSummaryHeader(data); err == nil {
			enc, _ := json.Marshal(hd.Procs)
			procBytes += int64(len(enc))
		}
	}
	t.Logf("busiest-processes list: %d programs in the first hour, %.0f bytes an hour = %.2f%% of a summary = %.3f%% of the raw bytes; summaries without it %.2f%% of raw",
		len(sum.Header.Procs), float64(procBytes)/hours, 100*float64(procBytes)/float64(res.Bytes), 100*float64(procBytes)/float64(rawBytes), 100*float64(res.Bytes-procBytes)/float64(rawBytes))

	src := NewFolderSource(Location{Kind: LocFolder, Path: dir})
	ctx := context.Background()
	for _, win := range []struct {
		name string
		span time.Duration
	}{{"1 hour", time.Hour}, {"24 hours", 24 * time.Hour}, {"7 days", 7 * 24 * time.Hour}} {
		from := end.Add(-win.span)
		t1 := time.Now()
		samples, rr, err := ReadSamples(ctx, src, m, from, end)
		if err != nil {
			t.Fatal(err)
		}
		rawFold := FoldRollup(samples)
		rawTook := time.Since(t1)
		var rawRead int64
		for _, f := range m.Files {
			if !f.Hour.Before(rr.CoveredFrom.Truncate(time.Hour)) && f.Hour.Before(end) && !f.Hour.Before(from) {
				rawRead += f.Bytes
			}
		}
		samples = nil
		runtime.GC()
		t2 := time.Now()
		got, rep, err := ReadMinuteRollup(ctx, src, m, from, end, clk.t)
		sumTook := time.Since(t2)
		if err != nil || len(rep.RawHours) != 0 {
			t.Fatalf("%s: %v %+v", win.name, err, rep.RawHours)
		}
		var sumRead int64
		for _, f := range m.Files {
			if !f.Hour.Before(from) && f.Hour.Before(end) {
				if st, err := os.Stat(filepath.Join(dir, SummaryNameOf(f.Name))); err == nil {
					sumRead += st.Size()
				}
			}
		}
		note := ""
		if rr.Limited || rr.Capped {
			note = " (the raw read hit its budget: complete only from " + rr.CoveredFrom.Format(time.RFC3339) + ")"
		} else if from.Equal(start) {
			sumEqual(t, win.name, got, rawFold) // a window that starts inside the recording has one rate more: the seed of its first sample
		} else if len(got) != len(rawFold) {
			t.Fatalf("%s: %d figures, raw %d", win.name, len(got), len(rawFold))
		}
		t.Logf("%s: raw %.1f MiB in %s%s; summary %.2f MiB in %s; %.0fx fewer bytes, %.0fx faster; %d figures",
			win.name, float64(rawRead)/(1<<20), rawTook.Round(time.Millisecond), note, float64(sumRead)/(1<<20), sumTook.Round(time.Millisecond),
			float64(rawRead)/float64(sumRead), float64(rawTook)/float64(sumTook), len(got))
	}
}
