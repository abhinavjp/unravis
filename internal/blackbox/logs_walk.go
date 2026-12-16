package blackbox

import (
	"sync"
	"time"
)

// logsWalk runs the logs catalogue scan on its own goroutine (SWP-1129-1), so a
// slow share or a huge folder can never delay a recording tick — the promise the
// sources keeper makes for its own work. The tick only starts a walk and reads
// the last completed result:
//
//   - at most one walk is in flight; while it runs, a due round is skipped and
//     never queued;
//   - the result is published under one lock as a whole, so the tick reads one
//     consistent snapshot and the scan's slice is never written again;
//   - a panic inside the walk is contained and publishes nothing, so the last
//     completed result stays;
//   - close stops the walk at its next batch or folder boundary and starts no
//     new one. It never waits, so a hung system call cannot deadlock a recorder
//     stop — the limit the share reads document.
type logsWalk struct {
	scan func(roots []string, stop <-chan struct{}) ([]LogEntry, LogScanStatus, bool)
	diag *DiagLog

	mu      sync.Mutex
	stop    chan struct{}
	closed  bool
	running bool
	done    chan struct{} // closed when the walk in flight ends; nil when none is
	seq     uint64        // completed walks published so far
	entries []LogEntry
	status  LogScanStatus
}

// newLogsWalk builds the walk. diag is optional (a nil *DiagLog writes nothing).
func newLogsWalk(diag *DiagLog) *logsWalk {
	return &logsWalk{scan: catalogueLogsStatus, stop: make(chan struct{}), diag: diag}
}

// start begins a walk of the folders roots returns, unless one is in flight or
// the walk is closed. It never blocks: the tick only hands the work over, and
// roots is called on the walk goroutine.
func (w *logsWalk) start(roots func() []string) bool {
	w.mu.Lock()
	if w.closed || w.running {
		w.mu.Unlock()
		return false
	}
	w.running = true
	done := make(chan struct{})
	w.done = done
	stop := w.stop
	w.mu.Unlock()
	go w.run(roots, stop, done)
	return true
}

// run is the one walk in flight. Whatever happens, it clears the in-flight mark
// and closes done exactly once.
func (w *logsWalk) run(roots func() []string, stop <-chan struct{}, done chan struct{}) {
	var entries []LogEntry
	var st LogScanStatus
	ok := false
	defer func() {
		if p := recover(); p != nil {
			// A panic in the walk publishes nothing: the last completed result
			// stays, and the recorder is not taken down.
			entries, st, ok = nil, LogScanStatus{}, false
			w.diag.Line("logs", "walk", "panic")
		}
		w.mu.Lock()
		w.running, w.done = false, nil
		if ok {
			w.entries, w.status, w.seq = entries, st, w.seq+1
		}
		w.mu.Unlock()
		close(done)
	}()
	entries, st, ok = w.scan(roots(), stop)
}

// snapshot is the last completed walk: its entries, its scan status and how many
// walks have completed. The entries are never written again once published.
func (w *logsWalk) snapshot() ([]LogEntry, LogScanStatus, uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.entries, w.status, w.seq
}

// close ends the walk: no new one starts and the one in flight stops at its
// next batch or folder boundary. It never waits for it.
func (w *logsWalk) close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	stop := w.stop
	w.mu.Unlock()
	close(stop)
}

// idle reports whether no walk is in flight, waiting up to d for one that is.
// Tests use it so no walk goroutine is left reading a replaced seam.
func (w *logsWalk) idle(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		w.mu.Lock()
		done, running := w.done, w.running
		w.mu.Unlock()
		if !running {
			return true
		}
		select {
		case <-done:
		case <-timer.C:
			return false
		}
	}
}
