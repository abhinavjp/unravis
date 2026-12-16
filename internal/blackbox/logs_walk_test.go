package blackbox

import (
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// SWP-1129-1: the logs catalogue walk must not run on the tick goroutine. The walk is held inside the logReadDir seam;
// the tick must come back on its own, the recorder must keep recording, and no sample may carry a catalogue while the
// walk is still running. Fails on the code where Recorder.Tick calls CatalogueLogsStatus inline.
func TestTickDoesNotWaitForTheLogsWalk(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a.log")
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{dir} })

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var once sync.Once
	releaseWalk := func() { once.Do(func() { close(release) }) }

	old := logReadDir
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return old(f, n)
	}

	ticked := make(chan struct{})
	go func() { g.r.Tick(g.clk.t); close(ticked) }()

	// Cleanup is registered after the temp folders, so it runs before they are removed: the walk is let go and has
	// finished (its result is in a sample) before logReadDir is restored, so nothing reads the seam afterwards.
	t.Cleanup(func() {
		releaseWalk()
		select {
		case <-ticked:
		case <-time.After(30 * time.Second):
		}
		logReadDir = old
	})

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
	armed.Store(true)
	old := logReadDir
	logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) {
		if armed.CompareAndSwap(true, false) {
			panic("walk boom")
		}
		return old(f, n)
	}
	t.Cleanup(func() { logReadDir = old })

	g.r.Tick(g.clk.t) // first walk, on the real seam
	g.tick(15 * time.Second)
	if n := len(g.r.logs); n != 1 {
		t.Fatalf("the first walk kept %d entries, want 1", n)
	}

	armed.Store(true)
	g.tick(5 * time.Minute) // second walk panics inside the seam: the recorder must survive it
	g.tick(15 * time.Second)

	if n := len(g.r.logs); n != 1 {
		t.Fatalf("after a panicking walk the recorder holds %d entries, want the last completed result (1)", n)
	}
	if got := g.s.Manifest().SampleCount(); got != 4 {
		t.Fatalf("samples %d, want 4: a panicking walk must not stop the recorder", got)
	}
}
