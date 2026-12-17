package blackbox

import (
	"io/fs"
	"os"
	"strings"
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

// tickWithin is g.tick with a guard: the tick runs on its own goroutine and the test fails if it does not come back
// within five seconds. A regression that puts the walk back on the tick goroutine then fails here, where the reason is
// plain, instead of blocking in the held seam until the go test timeout.
func tickWithin(t *testing.T, g *rig, d time.Duration) {
	t.Helper()
	g.clk.t = g.clk.t.Add(d)
	g.mono += d
	at := g.clk.t
	done := make(chan struct{})
	go func() { g.r.Tick(at); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the tick did not return within 5 s: it must never wait for the logs catalogue walk")
	}
}

// countDiag counts the diagnostics lines that carry want.
func countDiag(d *DiagLog, want string) int {
	n := 0
	for _, line := range strings.Split(string(d.Tail(DiagTailBytes)), "\n") {
		if strings.Contains(line, want) {
			n++
		}
	}
	return n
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

// SWP-1129-1: the one line a panicking walk writes. Every other rig passes no Diag, so this is the only test that runs
// that line — and it also proves the in-flight state is cleared, so the next due round starts a walk again.
func TestLogsWalkPanicWritesOneDiagLineAndClearsTheState(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRigDiag(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })

	var armed atomic.Bool
	var reads atomic.Int64
	old := logReadDir
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		reads.Add(1)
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

	armed.Store(true)
	tickWithin(t, g, 0) // the walk panics inside the seam
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the panicking walk never ended")
	}
	if n := countDiag(g.diag, " logs walk=panic"); n != 1 {
		t.Fatalf("the panic line was written %d times, want 1:\n%s", n, g.diag.Tail(DiagTailBytes))
	}
	if _, _, seq := g.r.walk.snapshot(); seq != 0 {
		t.Fatalf("a panicking walk published a result (completed walks %d)", seq)
	}

	// The state was cleared: the next due round starts a walk again, and that one completes.
	tickWithin(t, g, 5*time.Minute)
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the second walk never ended")
	}
	if got := reads.Load(); got < 2 {
		t.Fatalf("the seam was read %d times: a panicking walk must leave the walk startable", got)
	}
	if _, _, seq := g.r.walk.snapshot(); seq != 1 {
		t.Fatalf("completed walks %d, want 1", seq)
	}
}

// SWP-1129-1: a walk Windows never answers freezes the catalogue for the life of the process, and the walk itself
// cannot say so. The tick says it, in fixed words, once a walk has been in flight for longer than twice logsEvery and
// then at most once every logsEvery while the same walk stays in flight.
func TestLogsWalkInFlightTooLongIsReportedRateLimited(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRigDiag(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, _, releaseWalk := heldWalk(t, g)

	// The walk's own clock only measures how long a walk has been in flight; it is read by the tick, never by the
	// walk goroutine, and only ever changed between two ticks.
	var walkClock atomic.Int64
	g.r.walk.now = func() time.Time { return t0.Add(time.Duration(walkClock.Load())) }

	tickWithin(t, g, 0) // starts the walk, held in the seam
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		releaseWalk()
		t.Fatal("the walk never started")
	}

	// One minute in flight: nothing to say.
	walkClock.Add(int64(time.Minute))
	tickWithin(t, g, time.Minute)
	if n := countDiag(g.diag, " logs walk=slow"); n != 0 {
		t.Fatalf("the slow line was written %d times while the walk had been in flight for a minute", n)
	}

	// Past twice logsEvery: said once.
	walkClock.Add(int64(2 * logsEvery))
	tickWithin(t, g, time.Minute)
	if n := countDiag(g.diag, " logs walk=slow"); n != 1 {
		t.Fatalf("the slow line was written %d times, want 1 once the walk passed twice logsEvery", n)
	}

	// Still in flight, less than logsEvery later: nothing more.
	tickWithin(t, g, time.Minute)
	if n := countDiag(g.diag, " logs walk=slow"); n != 1 {
		t.Fatalf("the slow line was written %d times inside one logsEvery, want 1", n)
	}

	// A whole logsEvery later: one more line, and no more than that.
	walkClock.Add(int64(logsEvery))
	tickWithin(t, g, time.Minute)
	if n := countDiag(g.diag, " logs walk=slow"); n != 2 {
		t.Fatalf("the slow line was written %d times, want 2", n)
	}

	// The walk ends: a walk that is not in flight is never reported, however far the clock moves.
	releaseWalk()
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the held walk never finished")
	}
	walkClock.Add(int64(2 * logsEvery))
	tickWithin(t, g, time.Minute)
	if n := countDiag(g.diag, " logs walk=slow"); n != 2 {
		t.Fatalf("the slow line was written %d times for a walk that had already ended, want 2", n)
	}
}

// SWP-1129-1: at most one walk is in flight. While one runs, the next due round is skipped and never queued. Every
// tick here runs behind the guard, so a walk put back on the tick goroutine fails the test instead of hanging it.
func TestLogsWalkInFlightIsSkippedNotQueued(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, reads, releaseWalk := heldWalk(t, g)

	tickWithin(t, g, 0) // starts the first walk, held in the seam
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		releaseWalk()
		t.Fatal("the first walk never started")
	}

	tickWithin(t, g, 5*time.Minute) // due, but the walk is still running: skipped
	tickWithin(t, g, 5*time.Minute) // due again: still skipped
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
	tickWithin(t, g, 15*time.Second)
	if n := len(g.r.logs); n != 1 {
		t.Fatalf("the completed walk kept %d entries, want 1", n)
	}
}

// SWP-1129-1: a recorder stop ends the walk and never waits for it, so a hung system call cannot deadlock the stop. A
// cancelled walk publishes nothing. This drives Recorder.stop, the only production caller of the walk's close.
func TestLogsWalkEndsWhenTheRecorderStops(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })
	entered, _, releaseWalk := heldWalk(t, g)

	tickWithin(t, g, 0)
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		releaseWalk()
		t.Fatal("the walk never started")
	}

	// The recorder stops while the system call is still out: it must signal the walk and come back.
	stopped := make(chan error, 1)
	go func() { stopped <- g.r.stop("stopped") }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("stop: %v", err)
		}
	case <-time.After(5 * time.Second):
		releaseWalk()
		t.Fatal("the recorder stop waited for the walk: it must signal it and return")
	}

	releaseWalk() // the system call finally answers
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the walk did not end after the recorder stopped")
	}
	if _, _, seq := g.r.walk.snapshot(); seq != 0 {
		t.Fatalf("a cancelled walk published a result (completed walks %d)", seq)
	}
	if g.r.walk.start(g.r.logRoots) {
		t.Fatal("a walk started after the recorder stopped")
	}
	tickWithin(t, g, 15*time.Second)
	if got := g.s.Manifest().SampleCount(); got != 2 {
		t.Fatalf("samples %d, want 2", got)
	}
	if n := len(g.r.logs); n != 0 {
		t.Fatalf("a cancelled walk left %d entries in the recorder", n)
	}
}

// SWP-1129-1 review finding S5: no walk may outlive close, whichever of start and close wins the race. Start and close
// are released together many times on a fresh walk whose scan only ends when stop closes. Afterwards no walk is in
// flight (so no goroutine is left behind), a walk that did start ran its scan once and was cancelled, nothing was
// published, and no later start begins a walk. Run it under -race: start and close share the walk's lock.
func TestLogsWalkCloseRacingStartLeavesNoWalkRunning(t *testing.T) {
	noRoots := func() []string { return nil }
	for i := 0; i < 200; i++ {
		w := newLogsWalk(nil)
		var scans atomic.Int64
		w.scan = func(_ []string, stop <-chan struct{}) ([]LogEntry, LogScanStatus, bool) {
			scans.Add(1)
			<-stop // a walk that close never reaches stays here and fails the idle check below
			return nil, LogScanStatus{}, false
		}
		gate := make(chan struct{})
		started := make(chan bool, 1)
		closed := make(chan struct{})
		go func() { <-gate; started <- w.start(noRoots) }()
		go func() { <-gate; w.close(); close(closed) }()
		close(gate)
		won := <-started
		<-closed

		if !w.idle(10 * time.Second) {
			t.Fatalf("round %d: a walk was still running 10 s after close (start won: %v)", i, won)
		}
		if want := map[bool]int64{true: 1, false: 0}[won]; scans.Load() != want {
			t.Fatalf("round %d: the scan ran %d times, want %d (start won: %v)", i, scans.Load(), want, won)
		}
		if _, _, seq := w.snapshot(); seq != 0 {
			t.Fatalf("round %d: a cancelled walk published a result", i)
		}
		if w.start(noRoots) {
			t.Fatalf("round %d: a walk started after close", i)
		}
		w.close() // a second close is a no-op, never a double close of stop
	}
}

// SWP-1129-1 review finding S2: the walk's panic handling writes one diagnostics line, and that write may itself
// panic. Here the scan panics and the log's clock panics while the line is written. The process must survive, nothing
// may be published, the in-flight mark must be cleared and done closed (idle returns), and the next start must run a
// walk again. The write is contained twice: note recovers, and run's state-clearing defer is registered first so it
// runs even if a panic got past the recovering one. This test fails (the process dies) if the write is not contained.
func TestLogsWalkPanicInsideTheDiagWriteStillClearsTheState(t *testing.T) {
	var clockPanics atomic.Bool
	diag := OpenDiagLog(t.TempDir(), func() time.Time {
		if clockPanics.Load() {
			panic("diag clock boom")
		}
		return t0
	})
	t.Cleanup(func() { diag.Close() })
	w := newLogsWalk(diag)
	t.Cleanup(w.close)
	var scans atomic.Int64
	w.scan = func(_ []string, _ <-chan struct{}) ([]LogEntry, LogScanStatus, bool) {
		if scans.Add(1) == 1 {
			panic("walk boom")
		}
		return []LogEntry{{Path: "a.log"}}, LogScanStatus{Visited: 1}, true
	}
	noRoots := func() []string { return nil }

	clockPanics.Store(true)
	if !w.start(noRoots) {
		t.Fatal("the first walk did not start")
	}
	if !w.idle(10 * time.Second) {
		t.Fatal("a walk whose panic line panicked was left marked in flight")
	}
	if _, _, seq := w.snapshot(); seq != 0 {
		t.Fatalf("a panicking walk published a result (completed walks %d)", seq)
	}

	clockPanics.Store(false)
	if !w.start(noRoots) {
		t.Fatal("the walk could not start again after a panic inside its panic line")
	}
	if !w.idle(10 * time.Second) {
		t.Fatal("the second walk never ended")
	}
	if e, _, seq := w.snapshot(); seq != 1 || len(e) != 1 {
		t.Fatalf("completed walks %d with %d entries, want 1 and 1", seq, len(e))
	}
}
