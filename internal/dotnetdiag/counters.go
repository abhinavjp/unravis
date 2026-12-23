package dotnetdiag

// A counter session: one EventPipe session on one .NET Core or .NET 5+ process
// that keeps the latest value of a fixed list of runtime, ASP.NET Core and
// Kestrel counters. Like the probe it sends only constants: no caller can name
// a provider, a keyword or a counter.

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// CounterIntervalSec is how often the runtime sends each counter.
const CounterIntervalSec = 5

// CollectTracing2 is known to .NET 5 and later; the probe's CollectTracing3 is unknown before .NET 9.
const idCollectTracing2 byte = 0x03

const (
	providerRuntime = "System.Runtime"
	providerHosting = "Microsoft.AspNetCore.Hosting"
	providerKestrel = "Microsoft-AspNetCore-Server-Kestrel"
)

// Counter is one fixed measurement.
type Counter int

// The measurements, in the order of counterTable.
const (
	CounterCPUPct Counter = iota
	CounterWorkingSetBytes
	CounterGCHeapBytes
	CounterGen0Bytes
	CounterGen1Bytes
	CounterGen2Bytes
	CounterLOHBytes
	CounterPctTimeInGC
	CounterAllocBytesPerSec
	CounterExceptionsPerSec
	CounterContentionPerSec
	CounterThreads
	CounterThreadQueueLength
	CounterRequestsPerSec
	CounterRequestsCurrent
	CounterRequestsFailedPerSec
	CounterConnections
	CounterRequestsQueued
	counterCount
)

// counterTable names each measurement's source. The runtime reports the heap
// sizes and the working set in megabytes of 1,000,000 bytes.
var counterTable = [counterCount]struct {
	provider, name string
	rate           bool // an increment per interval, turned into a per-second figure
	scale          float64
}{
	CounterCPUPct:               {providerRuntime, "cpu-usage", false, 1},
	CounterWorkingSetBytes:      {providerRuntime, "working-set", false, 1e6},
	CounterGCHeapBytes:          {providerRuntime, "gc-heap-size", false, 1e6},
	CounterGen0Bytes:            {providerRuntime, "gen-0-size", false, 1},
	CounterGen1Bytes:            {providerRuntime, "gen-1-size", false, 1},
	CounterGen2Bytes:            {providerRuntime, "gen-2-size", false, 1},
	CounterLOHBytes:             {providerRuntime, "loh-size", false, 1},
	CounterPctTimeInGC:          {providerRuntime, "time-in-gc", false, 1},
	CounterAllocBytesPerSec:     {providerRuntime, "alloc-rate", true, 1},
	CounterExceptionsPerSec:     {providerRuntime, "exception-count", true, 1},
	CounterContentionPerSec:     {providerRuntime, "monitor-lock-contention-count", true, 1},
	CounterThreads:              {providerRuntime, "threadpool-thread-count", false, 1},
	CounterThreadQueueLength:    {providerRuntime, "threadpool-queue-length", false, 1},
	CounterRequestsPerSec:       {providerHosting, "requests-per-second", true, 1},
	CounterRequestsCurrent:      {providerHosting, "current-requests", false, 1},
	CounterRequestsFailedPerSec: {providerHosting, "failed-requests", false, 1},
	CounterConnections:          {providerKestrel, "current-connections", false, 1},
	CounterRequestsQueued:       {providerKestrel, "request-queue-length", false, 1},
}

func knownProvider(p string) bool {
	return p == providerRuntime || p == providerHosting || p == providerKestrel
}

// encodeCounterStart builds the one fixed CollectTracing2 message of a counter
// session. The level is Critical: counters are sent at every level, and a
// higher one would add an event for every web request.
func encodeCounterStart() []byte {
	b := make([]byte, 0, 512)
	b = appendHeader(b, 0, setEvtPipe, idCollectTracing2)
	b = binary.LittleEndian.AppendUint32(b, 1) // circularBufferMB
	b = binary.LittleEndian.AppendUint32(b, 1) // format: NetTrace
	b = append(b, 0)                           // requestRundown
	providers := []string{providerRuntime, providerHosting, providerKestrel}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(providers))) //nolint:gosec // three constants
	for _, p := range providers {
		b = binary.LittleEndian.AppendUint64(b, 0xFFFFFFFF) // keywords
		b = binary.LittleEndian.AppendUint32(b, 1)          // level: critical
		b = appendUTF16(b, p)
		b = appendUTF16(b, startArgs)
	}
	binary.LittleEndian.PutUint16(b[ipcMagicLen:], uint16(len(b))) //nolint:gosec // a fixed message well under 64 kB
	return b
}

// idleLimit is how long the stream may be silent before the session is given
// up: the runtime sends every CounterIntervalSec.
const idleLimit = 6 * CounterIntervalSec * time.Second

// CounterSession is an open counter session on one process.
type CounterSession struct {
	d       Dialer
	peer    Target
	conn    Conn
	id      uint64
	done    chan struct{} // closed when the reader has ended
	stop    sync.Once
	mu      sync.Mutex
	latest  [counterCount]float64
	at      [counterCount]time.Time
	failure *Error
	// finished is set when the runtime itself ended the stream: only then is there no session left to stop.
	finished atomic.Bool
}

// OpenCounters starts a counter session on process t through d. The server of
// the connection is verified to be that process before a byte is written.
func OpenCounters(ctx context.Context, d Dialer, t Target) (*CounterSession, error) {
	if t.PID == 0 || t.PID == ownPID() {
		return nil, ErrBadTarget
	}
	c, peer, err := d.Dial(ctx, t)
	if err != nil {
		return nil, asErr(ctx, err, ReasonOther)
	}
	if c == nil {
		return nil, newErr(ReasonOther, 0)
	}
	fail := func(e error) (*CounterSession, error) { _ = c.Close(); return nil, e }
	if peer.PID != t.PID || (t.StartTicks != 0 && peer.StartTicks != t.StartTicks) {
		return fail(newErr(ReasonPeerMismatch, 0))
	}
	if e := setDeadline(c, time.Now().Add(DefaultOptions().ReplyTimeout)); e != nil {
		return fail(e)
	}
	if err := writeAll(c, encodeCounterStart()); err != nil {
		return fail(asErr(ctx, err, ReasonBadReply))
	}
	r, err := decodeReply(c)
	if err != nil {
		return fail(asErr(ctx, err, ReasonBadReply))
	}
	if e := r.err(); e != nil {
		return fail(e)
	}
	s := &CounterSession{d: d, peer: Target{PID: t.PID, StartTicks: peer.StartTicks}, conn: c, id: r.SessionID, done: make(chan struct{})}
	go s.run() //nolint:gosec // the session outlives the open call's context; Close ends it
	return s, nil
}

// idleReader moves the deadline forward before each read, so a runtime that
// stops sending ends the session.
type idleReader struct{ c Conn }

func (r idleReader) Read(p []byte) (int, error) {
	if e := setDeadline(r.c, time.Now().Add(idleLimit)); e != nil {
		return 0, e
	}
	return r.c.Read(p)
}

func (s *CounterSession) run() {
	defer close(s.done)
	defer func() {
		if recover() != nil {
			s.end(newErr(ReasonBadStream, 0))
		}
	}()
	sr := newStreamReader(idleReader{s.conn}, s.take)
	if _, err := sr.preamble(); err != nil {
		s.end(asErr(context.Background(), err, ReasonBadStream))
		return
	}
	for {
		done, err := sr.object()
		if errors.Is(err, io.EOF) {
			s.finished.Store(true)
		}
		if err != nil {
			s.end(asErr(context.Background(), err, ReasonBadStream))
			return
		}
		if done {
			s.finished.Store(true)
			s.end(newErr(ReasonNotRunning, 0))
			return
		}
	}
}

func (s *CounterSession) end(e *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure == nil {
		s.failure = e
	}
}

func (s *CounterSession) take(provider string, v values) {
	for i, c := range counterTable {
		if c.provider != provider || c.name != v.name {
			continue
		}
		x, ok := v.mean, v.hasMean
		if v.hasIncrement {
			x, ok = v.increment, true
			if c.rate {
				if !(v.secs > 0) {
					return
				}
				x /= v.secs
			}
		}
		x *= c.scale
		if !ok || math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
			return
		}
		s.mu.Lock()
		s.latest[i], s.at[i] = x, time.Now()
		s.mu.Unlock()
		return
	}
}

// Latest calls f for every counter received within the last three intervals.
// The error is why the session has ended, or nil while it runs.
func (s *CounterSession) Latest(f func(Counter, float64)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	for i := range s.latest {
		if !s.at[i].IsZero() && time.Since(s.at[i]) < 3*CounterIntervalSec*time.Second {
			f(Counter(i), s.latest[i])
		}
	}
	return nil
}

// Close stops the session and closes the connection. It is safe to call twice.
func (s *CounterSession) Close() error {
	s.stop.Do(s.shutdown)
	return nil
}

// shutdown sends the fixed stop message on a second connection, unless the runtime ended the stream itself. A reader that
// gave up (silence, a bad stream) leaves the session running, so it is stopped too. The reader keeps draining the first
// connection while the runtime flushes it. The whole stop has one time limit.
func (s *CounterSession) shutdown() {
	defer func() {
		_ = s.conn.Close()
		<-s.done
	}()
	if s.finished.Load() {
		return
	}
	end := time.Now().Add(DefaultOptions().StopTimeout)
	ctx, cancel := context.WithDeadline(context.Background(), end)
	defer cancel()
	c, peer, err := s.d.Dial(ctx, s.peer)
	if err != nil || c == nil {
		return
	}
	defer func() { _ = c.Close() }()
	if peer.PID != s.peer.PID || peer.StartTicks != s.peer.StartTicks || setDeadline(c, end) != nil {
		return
	}
	if writeAll(c, encodeStop(s.id)) != nil {
		return
	}
	if _, err := decodeReply(c); err != nil {
		return
	}
	select {
	case <-s.done:
	case <-time.After(time.Until(end)):
	}
}
