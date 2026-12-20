package blackbox

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestRealReadFootprint measures one whole-week read of a real recording folder
// (BL-AUD-075). It runs only when UNRAVIS_REAL_BB_DIR names a folder; CI skips it.
func TestRealReadFootprint(t *testing.T) {
	dir := os.Getenv("UNRAVIS_REAL_BB_DIR")
	if dir == "" {
		t.Skip("UNRAVIS_REAL_BB_DIR not set")
	}
	src := NewFolderSource(Location{Kind: LocFolder, Path: dir})
	ctx := context.Background()
	rd, err := ProbeSource(ctx, src, time.Now)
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
	wg.Add(1)
	go func() {
		defer wg.Done()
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
	}()
	t0 := time.Now()
	to := time.Now().UTC()
	samples, rep, err := ReadSamples(ctx, src, rd.Manifest, to.Add(-8*24*time.Hour), to)
	el := time.Since(t0)
	close(stop)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if prof := os.Getenv("UNRAVIS_REAL_BB_HEAP"); prof != "" {
		f, ferr := os.Create(prof)
		if ferr == nil {
			_ = pprof.WriteHeapProfile(f)
			_ = f.Close()
		}
	}
	h := sha256.New()
	for _, s := range samples {
		fmt.Fprintf(h, "%s|%s|%d\n", s.T.Format(time.RFC3339Nano), s.Run, s.Seq)
	}
	if len(samples) > 0 {
		t.Logf("first=%s last=%s to=%s hash=%x", samples[0].T, samples[len(samples)-1].T, to, h.Sum(nil)[:8])
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	t.Logf("samples=%d files=%d limited=%v elapsed=%s heapPeakMB=%.0f baseMB=%.0f allocTotalMB=%.0f",
		len(samples), rep.Files, rep.Limited, el, float64(peak.Load())/(1<<20), float64(base.HeapInuse)/(1<<20),
		float64(after.TotalAlloc-base.TotalAlloc)/(1<<20))
	runtime.KeepAlive(samples)
}
