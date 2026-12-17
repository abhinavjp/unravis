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
//     stop — the limit the share reads document;
//   - a walk that never answers keeps the catalogue frozen, so the tick says so
//     (slowNote), rate limited and in fixed words.
type logsWalk struct {
	scan func(roots []string, stop <-chan struct{}) ([]LogEntry, LogScanStatus, bool)
	diag *DiagLog
	// now is the clock the in-flight bookkeeping uses (when a walk started, when
	// it was last reported). Only start and slowNote read it, and both run on
	// the goroutine that drives the walk, never on the walk goroutine.
	now func() time.Time
	// spawn runs the walk; it is `go f()`. Tests replace it with a call that runs the walk to its end before start
	// returns, so the order of the tick's snapshot read and its start is checked by construction, not by the
	// scheduler (SWP-1129-1 review finding M1).
	spawn func(f func())

	mu        sync.Mutex
	stop      chan struct{}
	closed    bool
	running   bool
	done      chan struct{} // closed when the walk in flight ends; nil when none is
	startedAt time.Time     // when the walk in flight was started; zero when none is
	notedAt   time.Time     // when the walk in flight was last reported as slow
	seq       uint64        // completed walks published so far
	entries   []LogEntry
	status    LogScanStatus
}

// newLogsWalk builds the walk. diag is optional (a nil *DiagLog writes nothing).
func newLogsWalk(diag *DiagLog) *logsWalk {
	return &logsWalk{scan: catalogueLogsStatus, stop: make(chan struct{}), diag: diag, now: time.Now,
		spawn: func(f func()) { go f() }}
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
	w.startedAt, w.notedAt = w.now(), time.Time{}
	stop := w.stop
	w.mu.Unlock()
	w.spawn(func() { w.run(roots, stop, done) })
	return true
}

// run is the one walk in flight. Whatever happens, it clears the in-flight mark
// and closes done exactly once.
func (w *logsWalk) run(roots func() []string, stop <-chan struct{}, done chan struct{}) {
	var entries []LogEntry
	var st LogScanStatus
	ok := false
	// Registered FIRST, so it runs LAST: whatever happens above it — including a
	// panic raised inside the recovering function below — the in-flight mark is
	// cleared, the result is published or it is not, and done is closed exactly
	// once. With one defer that recovers and then writes the log line, a panic in
	// that write would skip all of it: running would stay true for the rest of
	// the process (start would refuse every later round and the catalogue would
	// freeze) and the panic would escape the goroutine and take the process down.
	defer func() {
		w.mu.Lock()
		w.running, w.done, w.startedAt = false, nil, time.Time{}
		if ok {
			w.entries, w.status, w.seq = entries, st, w.seq+1
		}
		w.mu.Unlock()
		close(done)
	}()
	defer func() {
		if p := recover(); p != nil {
			// A panic in the walk publishes nothing: the last completed result
			// stays, and the recorder is not taken down.
			entries, st, ok = nil, LogScanStatus{}, false
			w.note("walk", "panic")
		}
	}()
	entries, st, ok = w.scan(roots(), stop)
}

// note writes one diagnostics line, in fixed words only: never a path, an error
// text or a measured value. The write is contained, so a panic inside the log
// can neither escape the walk goroutine nor keep the state from being cleared. A
// nil *DiagLog writes nothing.
func (w *logsWalk) note(key, value string) {
	defer func() { _ = recover() }()
	w.diag.Line("logs", key, value)
}

// slowNote says that a walk has been in flight for longer than 2d, at most once
// every d while the same walk stays in flight. A walk Windows never answers (a
// hung ReadDir or Open on an unreachable share) keeps running for the life of
// the process, so the catalogue freezes with nothing said: the walk cannot
// report it, so the goroutine that drives the walk must. It never blocks and
// never touches the scan.
func (w *logsWalk) slowNote(d time.Duration) {
	w.mu.Lock()
	if !w.running || w.startedAt.IsZero() {
		w.mu.Unlock()
		return
	}
	now := w.now()
	if now.Sub(w.startedAt) < 2*d || (!w.notedAt.IsZero() && now.Sub(w.notedAt) < d) {
		w.mu.Unlock()
		return
	}
	w.notedAt = now
	w.mu.Unlock()
	w.note("walk", "slow")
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
