package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// fakeShares answers a read per path from a table. A path in block waits for release first. Calls are counted per path.
type fakeShares struct {
	mu      sync.Mutex
	answers map[string]shareAnswer
	block   map[string]bool
	release chan struct{}
	calls   map[string]*atomic.Int32
}

type shareAnswer struct {
	info DiskInfo
	err  error
}

func newFakeShares() *fakeShares {
	return &fakeShares{answers: map[string]shareAnswer{}, block: map[string]bool{}, release: make(chan struct{}), calls: map[string]*atomic.Int32{}}
}

func (f *fakeShares) counter(p string) *atomic.Int32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls[p] == nil {
		f.calls[p] = &atomic.Int32{}
	}
	return f.calls[p]
}

func (f *fakeShares) Read(p string) (DiskInfo, error) {
	f.counter(p).Add(1)
	f.mu.Lock()
	a, blocked := f.answers[p], f.block[p]
	f.mu.Unlock()
	if blocked {
		<-f.release
	}
	return a.info, a.err
}

func (f *fakeShares) set(p string, a shareAnswer, blocked bool) {
	f.mu.Lock()
	f.answers[p], f.block[p] = a, blocked
	f.mu.Unlock()
}

const shareA = `\\fileserver\backups`

func shareClock() (func() time.Time, func(time.Duration)) {
	var mu sync.Mutex
	t := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	return func() time.Time { mu.Lock(); defer mu.Unlock(); return t },
		func(d time.Duration) { mu.Lock(); t = t.Add(d); mu.Unlock() }
}

// waitFor polls until cond holds; reads finish on other goroutines. The deadline is generous on purpose: it only
// matters when the condition is truly never reached, never as a speed check.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func rowOf(t *testing.T, w *shareWatch, now time.Time, i int) DiskRow {
	t.Helper()
	r := w.rows(now)
	if len(r) <= i {
		t.Fatalf("rows = %+v", r)
	}
	return r[i]
}

func TestShareReadOK(t *testing.T) {
	f := newFakeShares()
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 1580, Total: 3600}}, false)
	now, _ := shareClock()
	w := newShareWatch(f, []string{shareA}, now)
	w.poll(now())
	waitFor(t, "the read", func() bool { return rowOf(t, w, now(), 0).State == DiskOK })
	r := rowOf(t, w, now(), 0)
	if r.Path != shareA || r.Type != DiskTypeShare || r.Letter != "" || r.FreePercent == nil || *r.FreePercent != 43.9 || *r.FreeBytes != 1580 || *r.TotalBytes != 3600 || r.LastGoodAt == nil || !r.LastGoodAt.Equal(now()) {
		t.Fatalf("row %+v", r)
	}
}

// The three closed Windows answers are the only things that make a share unreachable.
func TestShareUnreachableOnlyOnWindowsAnswer(t *testing.T) {
	for _, c := range []struct {
		no     syscall.Errno
		reason string
	}{{53, ReasonNotFound}, {3, ReasonNotFound}, {67, ReasonNotFound}, {5, ReasonAccessDenied}, {1326, ReasonAccessDenied},
		{1231, ReasonUnavailable}, {1222, ReasonUnavailable}, {64, ReasonUnavailable}} {
		waitShareGuardClear() // the last round's read may still hold its guard after its answer is recorded
		f := newFakeShares()
		f.set(shareA, shareAnswer{err: c.no}, false)
		now, _ := shareClock()
		w := newShareWatch(f, []string{shareA}, now)
		w.poll(now())
		waitFor(t, "the answer", func() bool { return rowOf(t, w, now(), 0).State == DiskUnreachable })
		r := rowOf(t, w, now(), 0)
		if r.Reason != c.reason || r.FreePercent != nil || r.LastGoodAt != nil {
			t.Errorf("errno %d: row %+v, want unreachable/%s with no value", c.no, r, c.reason)
		}
		// A wrapped error is still Windows' answer.
		if got, ok := classifyDiskErr(errors.Join(errors.New("read"), c.no)); !ok || got != c.reason {
			t.Errorf("errno %d wrapped: %q %v", c.no, got, ok)
		}
	}
}

// Anything else, a timeout or an unknown failure, is not an error: the row keeps waiting and keeps its last good value.
func TestShareOtherErrorsKeepWaiting(t *testing.T) {
	for _, e := range []error{syscall.Errno(121), syscall.Errno(995), errors.New("something odd"), context.DeadlineExceeded} {
		waitShareGuardClear() // the last round's read may still hold its guard after its answer is recorded
		f := newFakeShares()
		f.set(shareA, shareAnswer{info: DiskInfo{Free: 10, Total: 100}}, false)
		now, adv := shareClock()
		w := newShareWatch(f, []string{shareA}, now)
		w.poll(now())
		waitFor(t, "first read", func() bool { return rowOf(t, w, now(), 0).State == DiskOK })
		adv(time.Minute + time.Second)
		f.set(shareA, shareAnswer{err: e}, false)
		w.poll(now())
		waitFor(t, "second read", func() bool { return f.counter(shareA).Load() == 2 && rowOf(t, w, now(), 0).State == DiskWaiting })
		r := rowOf(t, w, now(), 0)
		if r.FreePercent == nil || *r.FreePercent != 10 || r.LastGoodAt == nil || r.Reason != "" {
			t.Errorf("%v: row %+v, want waiting with the last good 10%% and no reason", e, r)
		}
	}
}

// LOAD NOT DURATION: a slow read is waiting with the last good value; one read at a time; no pile-up; the late answer is taken.
func TestShareSlowReadWaitsWithLastGoodAndNeverPilesUp(t *testing.T) {
	old := shareGrace
	shareGrace = 2 * time.Second
	t.Cleanup(func() { shareGrace = old })
	f := newFakeShares()
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 25, Total: 100}}, false)
	now, adv := shareClock()
	w := newShareWatch(f, []string{shareA}, now)
	t0 := now()
	w.poll(t0)
	waitFor(t, "first read", func() bool { return rowOf(t, w, now(), 0).State == DiskOK })

	adv(time.Minute + time.Second)
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 50, Total: 100}}, true) // the next read hangs
	w.poll(now())
	waitFor(t, "the hanging read to start", func() bool { return f.counter(shareA).Load() == 2 })
	started := now()

	// Inside the grace the row still shows the answer of the minute before, as ok.
	if r := rowOf(t, w, started.Add(time.Second), 0); r.State != DiskOK {
		t.Fatalf("inside the grace: %+v", r)
	}
	// Past it: waiting, with the last good value and its time. Not an error, and not a timeout.
	later := started.Add(10 * time.Minute)
	for i := 0; i < 10; i++ {
		w.poll(started.Add(time.Duration(i+1) * time.Minute))
	}
	r := rowOf(t, w, later, 0)
	if r.State != DiskWaiting || r.Reason != "" || *r.FreePercent != 25 || r.LastGoodAt == nil || !r.LastGoodAt.Equal(t0) {
		t.Fatalf("slow share: %+v, want waiting, no reason, last good 25%% at %v", r, t0)
	}
	if n := f.counter(shareA).Load(); n != 2 {
		t.Fatalf("%d reads started for one share, want 2 (the first and the one still outstanding): no pile-up", n)
	}
	// The late answer is taken whenever it comes.
	adv(11 * time.Minute)
	close(f.release)
	waitFor(t, "the late answer", func() bool { return rowOf(t, w, now(), 0).State == DiskOK })
	waitShareGuardClear()
	if r := rowOf(t, w, now(), 0); *r.FreePercent != 50 || !r.LastGoodAt.Equal(now()) {
		t.Fatalf("late answer: %+v", r)
	}
}

// A share that was unreachable and then becomes slow stays honest: waiting wins while a read is outstanding.
func TestShareNeverAnsweredIsWaitingNotError(t *testing.T) {
	f := newFakeShares()
	f.set(shareA, shareAnswer{}, true)
	t.Cleanup(func() { close(f.release); waitShareGuardClear() })
	now, _ := shareClock()
	w := newShareWatch(f, []string{shareA}, now)
	w.poll(now())
	r := rowOf(t, w, now().Add(time.Hour), 0)
	if r.State != DiskWaiting || r.FreePercent != nil || r.LastGoodAt != nil || r.Reason != "" {
		t.Fatalf("%+v", r)
	}
}

// Shares are read at most once a minute each.
func TestShareReadOncePerMinute(t *testing.T) {
	f := newFakeShares()
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 1, Total: 2}}, false)
	now, adv := shareClock()
	w := newShareWatch(f, []string{shareA}, now)
	w.poll(now())
	waitFor(t, "read", func() bool { return rowOf(t, w, now(), 0).State == DiskOK })
	waitShareGuardClear() // the read releases its guard after it records the answer: a poll before that starts nothing
	for i := 0; i < 3; i++ {
		adv(15 * time.Second)
		w.poll(now())
	}
	if n := f.counter(shareA).Load(); n != 1 {
		t.Fatalf("%d reads in 45 s, want 1", n)
	}
	adv(16 * time.Second)
	w.poll(now())
	waitFor(t, "second read", func() bool { return f.counter(shareA).Load() == 2 })
	waitShareGuardClear() // the counter moves when the read starts; wait for it to finish, or the next poll sees it outstanding
	adv(-time.Hour)       // the clock went back: read again
	w.poll(now())
	waitFor(t, "third read", func() bool { return f.counter(shareA).Load() == 3 })
}

// The tick never waits for a share: a stuck read does not delay a sample, over five simulated minutes of ticks.
func TestStuckShareDoesNotDelayASample(t *testing.T) {
	f := newFakeShares()
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 25, Total: 100}}, false)
	g := newRig(t, func(c *Config) { c.DiskDrives = &DiskDrivesSettings{Mode: "recording", Shares: []string{shareA}} })
	g.r.shares = newShareWatch(f, []string{shareA}, g.clk.now)
	g.r.vols.lister = &fakeVolumes{list: []VolumeRead{fixedVol("C")}}
	g.r.Tick(g.clk.t)
	waitFor(t, "first share read", func() bool { return shareRowState(g) == DiskOK })
	waitShareGuardClear() // the read releases its guard after it records the answer: a poll before that starts nothing

	f.set(shareA, shareAnswer{info: DiskInfo{Free: 99, Total: 100}}, true)
	// A tick that waited for the stuck share would never return, because the read is only released below. So the
	// check is that all ticks return (a hang detector with a generous limit), not how long they took.
	ticked := make(chan struct{})
	go func() {
		defer close(ticked)
		for i := 0; i < 20; i++ { // 20 ticks of 15 s = five minutes
			g.tick(15 * time.Second)
		}
	}()
	select {
	case <-ticked:
	case <-time.After(30 * time.Second):
		t.Fatal("the ticks did not return with a stuck share: the sample path must never wait for a share")
	}
	// The read starts on its own goroutine: wait until it has been entered, then check none piled up behind it.
	waitFor(t, "the stuck read to start", func() bool { return f.counter(shareA).Load() >= 2 })
	if n := f.counter(shareA).Load(); n != 2 {
		t.Fatalf("%d reads for one stuck share, want 2: one outstanding at a time", n)
	}
	if g.s.Manifest().SampleCount() != 21 {
		t.Fatalf("%d samples, want 21: every tick must still record", g.s.Manifest().SampleCount())
	}
	st := g.r.Status(g.clk.t)
	var share *DiskRow
	for i := range st.Disks.Rows {
		if st.Disks.Rows[i].Path == shareA {
			share = &st.Disks.Rows[i]
		}
	}
	if share == nil || share.State != DiskWaiting || share.FreePercent == nil || *share.FreePercent != 25 || share.LastGoodAt == nil {
		t.Fatalf("stuck share row: %+v", share)
	}
	close(f.release)
	waitFor(t, "late answer", func() bool { return shareRowState(g) == DiskOK })
	waitShareGuardClear()
	if n := f.counter(shareA).Load(); n != 2 {
		t.Fatalf("%d reads for one stuck share once it answered, want 2: no read piled up behind it", n)
	}
}

func shareRowState(g *rig) string {
	st := g.r.Status(g.clk.now())
	if st.Disks == nil {
		return ""
	}
	for _, r := range st.Disks.Rows {
		if r.Path == shareA {
			return r.State
		}
	}
	return ""
}

// A share is never written into the sample line, which holds drive letters only.
func TestSharesNeverEnterTheSampleLine(t *testing.T) {
	f := newFakeShares()
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 25, Total: 100}}, false)
	g := newRig(t, func(c *Config) { c.DiskDrives = &DiskDrivesSettings{Mode: "all", Shares: []string{shareA}} })
	g.r.shares = newShareWatch(f, []string{shareA}, g.clk.now)
	g.r.vols.lister = &fakeVolumes{list: []VolumeRead{fixedVol("C")}}
	g.r.Tick(g.clk.t)
	waitFor(t, "read", func() bool { return shareRowState(g) == DiskOK })
	g.tick(15 * time.Second)
	got, _, err := ReadSamples(context.Background(), portableFolderSource(g.s.Dir()), g.s.Manifest(), t0, t0.Add(time.Hour))
	if err != nil || len(got) != 2 {
		t.Fatalf("%d samples, %v", len(got), err)
	}
	for _, s := range got {
		b, _ := json.Marshal(s)
		if strings.Contains(string(b), "fileserver") {
			t.Fatalf("a share path reached the sample line: %s", b)
		}
	}
}
