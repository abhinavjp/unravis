package blackbox

import (
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// heldWalk installs a logReadDir seam that holds every walk until the test lets it go. It returns the channel that says
// a walk reached the seam, a count of seam reads (so a second walk can be told from the first), and the function that
// lets the walk go (safe to call more than once).
func heldWalk(t *testing.T, g *rig) (entered <-chan struct{}, reads *atomic.Int64, release func()) {
	t.Helper()
	in := make(chan struct{}, 1)
	gate := make(chan struct{})
	count := &atomic.Int64{}
	var once sync.Once
	let := func() { once.Do(func() { close(gate) }) }
	old := logReadDir
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		count.Add(1)
		select {
		case in <- struct{}{}:
		default:
		}
		<-gate
		return old(f, n)
	}
	// Cleanup is registered after the temp folders, so it runs before they are removed: the walk is let go and has
	// ended before logReadDir is restored, so nothing reads the seam afterwards.
	t.Cleanup(func() {
		let()
		g.r.walk.close()
		if !g.r.walk.idle(30 * time.Second) {
			t.Error("a logs walk was left running")
		}
		logReadDir = old
	})
	return in, count, let
}

// SWP-1129-1: the logs catalogue walk must not run on the tick goroutine. The walk is held inside the logReadDir seam;
// the tick must come back on its own, the recorder must keep recording, and no sample may carry a catalogue while the
// walk is still running. Fails on the code where Recorder.Tick calls CatalogueLogsStatus inline.
func TestTickDoesNotWaitForTheLogsWalk(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, _, releaseWalk := heldWalk(t, g)

	ticked := make(chan struct{})
	go func() { g.r.Tick(g.clk.t); close(ticked) }()

	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		releaseWalk()
		t.Fatal("the logs catalogue walk never started")
	}

	select {
	case <-ticked:
	case <-time.After(5 * time.Second):
		releaseWalk() // let the round finish, so the recorder is not left in the middle of a tick
		<-ticked
		t.Fatal("the tick waited for the logs catalogue walk: it must only read the last completed result")
	}

	// The recorder keeps recording while the walk is held, and no sample carries a catalogue yet.
	g.tick(15 * time.Second)
	smp := readSamples(t, g.s.Dir())
	if len(smp) != 2 {
		t.Fatalf("samples %d, want 2: the recorder must keep recording while the walk runs", len(smp))
	}
	for i, s := range smp {
		if len(s.Logs) != 0 {
			t.Fatalf("sample %d carries %d log entries while the walk is still running", i, len(s.Logs))
		}
	}

	// Let the walk go: its result must reach a later sample.
	releaseWalk()
	carried := 0
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		g.tick(15 * time.Second)
		smp = readSamples(t, g.s.Dir())
		if n := len(smp[len(smp)-1].Logs); n > 0 {
			carried = n
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if carried != 1 {
		t.Fatalf("the completed walk's result never reached a sample (carried %d entries)", carried)
	}
}

// SWP-1129-1: a panic inside the walk must not take the recorder down and must not leave a half-written result: the
// catalogue of the last completed walk stays. Fails on the code where the walk runs on the tick goroutine.
func TestLogsWalkPanicDoesNotStopTheRecorder(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })

	var armed atomic.Bool
	old := logReadDir
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		if armed.CompareAndSwap(true, false) {
			panic("walk boom")
		}
		return old(f, n)
	}
	t.Cleanup(func() {
		g.r.walk.close()
		if !g.r.walk.idle(30 * time.Second) {
			t.Error("a logs walk was left running")
		}
		logReadDir = old
	})

	g.r.Tick(g.clk.t) // first walk, on the real seam
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the first logs walk never finished")
	}
	g.tick(15 * time.Second)
	if n := len(g.r.logs); n != 1 {
		t.Fatalf("the first walk kept %d entries, want 1", n)
	}

	armed.Store(true)
	g.tick(5 * time.Minute) // second walk panics inside the seam: the recorder must survive it
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the panicking walk never ended")
	}
	g.tick(15 * time.Second)

	if n := len(g.r.logs); n != 1 {
		t.Fatalf("after a panicking walk the recorder holds %d entries, want the last completed result (1)", n)
	}
	if got := g.s.Manifest().SampleCount(); got != 4 {
		t.Fatalf("samples %d, want 4: a panicking walk must not stop the recorder", got)
	}
}

// SWP-1129-1: at most one walk is in flight. While one runs, the next due round is skipped and never queued.
func TestLogsWalkInFlightIsSkippedNotQueued(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, reads, releaseWalk := heldWalk(t, g)

	g.r.Tick(g.clk.t) // starts the first walk, held in the seam
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the first walk never started")
	}

	g.tick(5 * time.Minute) // due, but the walk is still running: skipped
	g.tick(5 * time.Minute) // due again: still skipped
	if got := reads.Load(); got != 1 {
		t.Fatalf("the seam was read %d times: a walk in flight must be skipped, not queued", got)
	}
	if got := g.s.Manifest().SampleCount(); got != 3 {
		t.Fatalf("samples %d, want 3: a skipped walk must not stop the recorder", got)
	}
	if n := len(g.r.logs); n != 0 {
		t.Fatalf("the recorder holds %d entries although no walk completed", n)
	}

	releaseWalk()
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the held walk never finished")
	}
	g.tick(15 * time.Second)
	if n := len(g.r.logs); n != 1 {
		t.Fatalf("the completed walk kept %d entries, want 1", n)
	}
}

// SWP-1129-1: a recorder stop ends the walk and never waits for it, so a hung system call cannot deadlock the stop. A
// cancelled walk publishes nothing.
func TestLogsWalkEndsWhenTheRecorderStops(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, _, releaseWalk := heldWalk(t, g)

	g.r.Tick(g.clk.t)
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the walk never started")
	}

	g.r.walk.close() // the recorder stops: it must not wait for the walk
	releaseWalk()    // the system call finally answers
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the walk did not end after the recorder stopped")
	}
	if _, _, seq := g.r.walk.snapshot(); seq != 0 {
		t.Fatalf("a cancelled walk published a result (completed walks %d)", seq)
	}
	if g.r.walk.start(g.r.logRoots) {
		t.Fatal("a walk started after the recorder stopped")
	}
	g.tick(15 * time.Second)
	if got := g.s.Manifest().SampleCount(); got != 2 {
		t.Fatalf("samples %d, want 2", got)
	}
	if n := len(g.r.logs); n != 0 {
		t.Fatalf("a cancelled walk left %d entries in the recorder", n)
	}
}
