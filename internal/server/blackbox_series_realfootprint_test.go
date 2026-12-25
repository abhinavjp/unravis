package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// TestRealWeekSeriesFootprint measures the week chart's server work on a real
// recording folder: the read plus the series build, as bbSeries does them
// (BL-AUD-075). It runs only when UNRAVIS_REAL_BB_DIR names a folder.
func TestRealWeekSeriesFootprint(t *testing.T) {
	dir := os.Getenv("UNRAVIS_REAL_BB_DIR")
	if dir == "" {
		t.Skip("UNRAVIS_REAL_BB_DIR not set")
	}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	ctx := context.Background()
	rd, err := blackbox.ProbeSource(ctx, src, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	debug.FreeOSMemory()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var peak atomic.Uint64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if m.HeapInuse > peak.Load() {
				peak.Store(m.HeapInuse)
			}
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	})
	// UNRAVIS_REAL_BB_TO fixes the window's end so two runs answer the same question;
	// UNRAVIS_REAL_BB_PACKED=1 measures the streamed build the chart route uses.
	to := time.Now().UTC()
	if v := os.Getenv("UNRAVIS_REAL_BB_TO"); v != "" {
		if to, err = time.Parse(time.RFC3339, v); err != nil {
			t.Fatal(err)
		}
	}
	win := bbWindow{Start: to.Add(-7 * 24 * time.Hour), End: to}
	t0 := time.Now()
	var ans bbSeriesAnswer
	var rep blackbox.ReadReport
	if os.Getenv("UNRAVIS_REAL_BB_PACKED") == "1" {
		var packed *blackbox.PackedSamples
		if packed, rep, err = blackbox.ReadPacked(ctx, src, rd.Manifest, win.Start, win.End); err != nil {
			t.Fatal(err)
		}
		ans = buildBBSeriesPacked(rd.Manifest, packed, rep, func(blackbox.ReadReport) blackbox.StateInfo { return blackbox.StateInfo{} }, win, 600, true, true, nil)
	} else {
		var samples []blackbox.Sample
		if samples, rep, err = blackbox.ReadSamples(ctx, src, rd.Manifest, win.Start, win.End); err != nil {
			t.Fatal(err)
		}
		ans = buildBBSeriesWith(rd.Manifest, samples, rep, blackbox.StateInfo{}, win, 600, true, true, nil)
	}
	el := time.Since(t0)
	close(stop)
	wg.Wait()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	last := time.Time{}
	if ans.Last != nil {
		last = *ans.Last
	}
	whole, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("window answerBytes=%d answerSHA=%x", len(whole), sha256.Sum256(whole))
	t.Logf("samples=%d lines=%d lastSample=%s behindNow=%s limited=%v elapsed=%s heapPeakMB=%.0f allocTotalMB=%.0f gcRuns=%d",
		ans.Samples, len(ans.Lines), last.Format(time.RFC3339), to.Sub(last).Round(time.Minute), rep.Limited, el,
		float64(peak.Load())/(1<<20), float64(after.TotalAlloc-base.TotalAlloc)/(1<<20), after.NumGC-base.NumGC)

	// The same answer before and after the change: one fixed, fully read day.
	if day := os.Getenv("UNRAVIS_REAL_BB_DAY"); day != "" {
		d, perr := time.Parse("2006-01-02T15", day)
		if perr != nil {
			t.Fatal(perr)
		}
		dw := bbWindow{Start: d, End: d.Add(24 * time.Hour)}
		ds, drep, derr := blackbox.ReadSamples(ctx, src, rd.Manifest, dw.Start, dw.End)
		if derr != nil {
			t.Fatal(derr)
		}
		raw, merr := json.Marshal(buildBBSeriesWith(rd.Manifest, ds, drep, blackbox.StateInfo{}, dw, 600, true, true, nil))
		if merr != nil {
			t.Fatal(merr)
		}
		t.Logf("day=%s samples=%d limited=%v answerBytes=%d answerSHA=%x", day, len(ds), drep.Limited, len(raw), sha256.Sum256(raw))
	}
}
