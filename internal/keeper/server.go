package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/stall"
)

// Handler runs one operation. It returns the result to encode, or an error (a *WireError, or a store/driver error that classify turns
// into one). A streaming handler calls call.Stream before returning; its result is then the stream's header.
type Handler func(ctx context.Context, call *Call) (any, error)

// StreamFunc writes the body of a streaming answer.
type StreamFunc func(ctx context.Context, w io.Writer) error

// Call is one request as a handler sees it.
type Call struct {
	Caller Caller
	Op     string
	Args   json.RawMessage
	// Record is the saved record the call touched, for the audit log. Handlers set it.
	Record string
	// ReqID and Reason are for the keeper's own log only (OPS-R4b-4): the request id the reader also wrote in its log, and why a refusal
	// happened. Neither reaches the caller.
	ReqID  string
	Reason string
	// at is when the connection was taken up, before its request was read (R4b-3: a process must have started before it).
	at time.Time
	// begin writes a durable "start" line and reports whether it was written. Set by the server for ops.read and ops.mark.
	begin  func(reason string) error
	stream StreamFunc
	// gone closes when the client's side of the connection ended (set for audit reads, which watch for it).
	gone <-chan struct{}
}

// Decode reads the arguments strictly: unknown fields are refused.
func (c *Call) Decode(v any) error {
	if len(c.Args) == 0 {
		c.Args = json.RawMessage("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(c.Args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &WireError{Code: CodeInvalid, Message: "The request to the key keeper was not understood."}
	}
	return nil
}

// Stream makes the answer a stream written by f.
func (c *Call) Stream(f StreamFunc) { c.stream = f }

type opEntry struct {
	class   string
	timeout time.Duration
	h       Handler
	stream  bool // timeout is how long nothing may arrive, not the total (HandleStream)
}

// ServerOptions configures a Server.
type ServerOptions struct {
	Log           *AuditLog
	Limiter       *RateLimiter
	MaxConns      int // 0 means 16
	MaxPerSession int // open connections one Windows session may hold; 0 means half of MaxConns
	// MaxAuditConns bounds the connections busy with audit reads (running or waiting for a run slot) at once; 0 means 6. The rest of
	// the pool is always left for sql, mongo and bb operations. MaxAuditRuns bounds the audit reads running at once; 0 means 4.
	MaxAuditConns int
	MaxAuditRuns  int
	AuditWait     time.Duration // how long an admitted audit read waits for a run slot; 0 means 20 s
	ReadTimeout   time.Duration // time allowed for the request frame; 0 means 5 s
	Now           func() time.Time
}

// maxRefusers bounds the connections being answered "busy" at once; beyond it a connection is closed without a word.
const maxRefusers = 4

// refuseTimeout is how long a connection that will be refused may take to send its request.
const refuseTimeout = time.Second

// unknownSession is the per-session bucket for connections whose Windows session cannot be told. No real session has this number.
const unknownSession = ^uint32(0)

// Audit reads are long: each holds a pipe connection while it runs. They get their own budget inside the pool so a burst of them (one
// dashboard load sends several at once) can never take the connections the short sql, mongo and bb operations need.
const (
	defaultAuditConns = 6
	defaultAuditRuns  = 4
	defaultAuditWait  = 20 * time.Second
	// auditReadCap is the longest one audit read may take in the keeper, waiting for a run slot included. A caller may ask for less
	// (AuditArgs.TimeoutMs), never for more.
	auditReadCap = 90 * time.Second
)

// errAuditBusy answers an audit read when the audit budget is full. The detail says it is the audit budget, so the person is told to
// try again rather than that a check is already running.
var errAuditBusy = &WireError{Code: CodeBusy, Message: "The key keeper is busy with other audit reads. Try again in a few seconds.", Detail: json.RawMessage(`{"scope":"audit"}`)}

// maxAuditOp is the most of any caller-chosen text (an operation name, a record id) that reaches the audit log.
const maxAuditOp = 32

// auditOp is how caller-chosen text (an operation name, a record id) is written to the audit log: only letters, digits, '.', '_' and '-', at
// most maxAuditOp of them, with a trailing '~' when anything was dropped, and "?" when nothing is left. A caller controls this text,
// so it must not be able to fill the log or write anything but a short name into it.
func auditOp(op string) string {
	var b []byte
	cut := false
	for i := 0; i < len(op); i++ {
		ch := op[i]
		ok := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '_' || ch == '-'
		if !ok || len(b) >= maxAuditOp {
			cut = true
			if len(b) >= maxAuditOp {
				break
			}
			continue
		}
		b = append(b, ch)
	}
	if len(b) == 0 {
		return "?"
	}
	if cut {
		b = append(b, '~')
	}
	return string(b)
}

// Server answers keeper requests.
type Server struct {
	mu       sync.RWMutex
	ops      map[string]opEntry
	log      *AuditLog
	limit    *RateLimiter
	sem      chan struct{}
	refusers chan struct{}
	// auditConns holds a token for every connection admitted to an audit read; auditRuns for every audit read running.
	auditConns chan struct{}
	auditRuns  chan struct{}
	auditWait  time.Duration
	// systemOps are the operations SYSTEM and session 0 may call (OPS-R4a): ping and status, and what AllowSystem adds.
	systemOps map[string]bool
	// opsAdmit holds a token for the ops read running and the one waiting; opsRun for the one running (OPS-R4b-2: its own class, apart from the
	// audit budget that people use).
	opsAdmit chan struct{}
	opsRun   chan struct{}
	pmu      sync.Mutex
	open     map[uint32]int // open connections per Windows session
	maxPer   int
	readTO   time.Duration
	now      func() time.Time
	started  time.Time
}

// NewServer makes a server with ping and status registered.
func NewServer(o ServerOptions) *Server {
	if o.MaxConns <= 0 {
		o.MaxConns = 16
	}
	if o.MaxPerSession <= 0 {
		o.MaxPerSession = (o.MaxConns + 1) / 2
	}
	if o.ReadTimeout <= 0 {
		o.ReadTimeout = 5 * time.Second
	}
	if o.MaxAuditConns <= 0 {
		o.MaxAuditConns = defaultAuditConns
	}
	if o.MaxAuditRuns <= 0 {
		o.MaxAuditRuns = defaultAuditRuns
	}
	if o.AuditWait <= 0 {
		o.AuditWait = defaultAuditWait
	}
	// The audit budget is a part of the pool, never the whole of it.
	if o.MaxAuditConns > o.MaxConns/2 {
		o.MaxAuditConns = o.MaxConns / 2
	}
	if o.MaxAuditConns < 1 {
		o.MaxAuditConns = 1
	}
	if o.MaxAuditRuns > o.MaxAuditConns {
		o.MaxAuditRuns = o.MaxAuditConns
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &Server{ops: map[string]opEntry{}, log: o.Log, limit: o.Limiter, sem: make(chan struct{}, o.MaxConns), refusers: make(chan struct{}, maxRefusers),
		open: map[uint32]int{}, maxPer: o.MaxPerSession, readTO: o.ReadTimeout, now: o.Now,
		auditConns: make(chan struct{}, o.MaxAuditConns), auditRuns: make(chan struct{}, o.MaxAuditRuns), auditWait: o.AuditWait,
		systemOps: map[string]bool{OpPing: true, OpStatus: true}, opsAdmit: make(chan struct{}, 2), opsRun: make(chan struct{}, 1)}
	s.started = o.Now()
	s.Handle(OpPing, classRead, 5*time.Second, func(context.Context, *Call) (any, error) {
		return map[string]any{"v": ProtocolVersion}, nil
	})
	s.Handle(OpStatus, classRead, 5*time.Second, func(context.Context, *Call) (any, error) {
		return map[string]any{"v": ProtocolVersion, "since": s.started.UTC()}, nil
	})
	return s
}

// Handle registers an operation. This is the extension point: P14b registers the audit.* operations here (the keeper hosting
// internal/store behind the pipe), with class "reach" for opening a source and a streaming handler for query results. An operation
// registered here must never return a saved secret.
func (s *Server) Handle(op, class string, timeout time.Duration, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops[op] = opEntry{class: class, timeout: timeout, h: h}
}

// HandleStream is Handle for an operation that passes a file through: timeout is how long it may receive nothing (stall.With), and the
// client has streamIdle to take each piece. A stream that keeps moving is not cut (BL-814); the connection and rate limits are the same.
func (s *Server) HandleStream(op, class string, timeout time.Duration, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops[op] = opEntry{class: class, timeout: timeout, h: h, stream: true}
}

// streamIdle is how long one piece of a stream may wait for the other side of the keeper connection.
const streamIdle = time.Minute

// rollingConn gives each write its own time.
type rollingConn struct {
	Conn
	now func() time.Time
}

func (c rollingConn) Write(p []byte) (int, error) {
	_ = c.SetDeadline(c.now().Add(streamIdle))
	return c.Conn.Write(p)
}

// Serve accepts connections until ctx ends or the listener fails.
func (s *Server) Serve(ctx context.Context, l Listener) error {
	go func() {
		<-ctx.Done()
		_ = l.Close()
	}()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, ErrListenerClosed) {
				return nil
			}
			return err
		}
		// One person (one Windows session) may hold only part of the slots, so a loop of connections from one session cannot keep
		// the keeper from everyone else. A connection whose session cannot be told shares one bucket of the same size with every other
		// such connection: the cap fails closed, it is never skipped.
		var pid, session uint32
		known := false
		if p, ok := c.(peerConn); ok {
			pid, session, known = p.Peer()
		}
		if !known {
			pid, session = 0, unknownSession
		}
		if !s.enter(session) {
			s.refuse(&wg, c, pid, session)
			continue
		}
		select {
		case s.sem <- struct{}{}:
		default:
			s.leave(session)
			s.refuse(&wg, c, pid, session)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-s.sem }()
			defer s.leave(session)
			s.serveConn(ctx, c)
		}()
	}
}

func (s *Server) enter(session uint32) bool {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if s.open[session] >= s.maxPer {
		return false
	}
	s.open[session]++
	return true
}

func (s *Server) leave(session uint32) {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	if s.open[session]--; s.open[session] <= 0 {
		delete(s.open, session)
	}
}

// refuse answers "busy" on a few connections at a time and closes the rest at once, so refusals cannot pile up either. Each refusal
// is an audit line, folded per caller and minute by the audit log.
func (s *Server) refuse(wg *sync.WaitGroup, c Conn, pid, session uint32) {
	s.log.Write(AuditEntry{Op: "?", Outcome: CodeBusy, PID: pid, Session: session})
	select {
	case s.refusers <- struct{}{}:
	default:
		_ = c.Close()
		return
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() { <-s.refusers }()
		s.refuseBusy(c)
	}()
}

func (s *Server) refuseBusy(c Conn) {
	defer c.Close()
	_ = c.SetDeadline(s.now().Add(refuseTimeout))
	if _, err := ReadFrame(c); err != nil {
		return
	}
	_ = writeJSONFrame(c, Response{Error: &WireError{Code: CodeBusy, Message: "The key keeper is busy. Try again in a few seconds."}})
	_ = c.SetDeadline(s.now().Add(refuseTimeout))
	_, _ = io.Copy(io.Discard, io.LimitReader(c, 64<<10))
}

func (s *Server) serveConn(ctx context.Context, c Conn) {
	defer c.Close()
	connectedAt := s.now()
	_ = c.SetDeadline(connectedAt.Add(s.readTO))
	frame, err := ReadFrame(c)
	if err != nil {
		return
	}
	caller, err := c.Identify()
	if err != nil || caller.SID == "" {
		s.log.Write(AuditEntry{Op: "?", Outcome: CodeRefused, PID: caller.PID, Session: caller.Session})
		_ = writeJSONFrame(c, Response{Error: &WireError{Code: CodeRefused, Message: "The key keeper could not tell who is asking."}})
		drain(c, s.now)
		return
	}
	// A request the keeper will not run (not understood, another version, an operation it does not know) counts against the caller's
	// "bad" limit before it is logged, and its operation name is logged only in short, cleaned form: a loop of them cannot fill the
	// audit log or push real lines out of the kept files.
	bad := func(op string, werr *WireError) {
		if !s.limit.Allow(caller.SID, classBad) {
			op, werr = "?", &WireError{Code: CodeRateLimited, Message: "Too many requests to the key keeper in the last minute. Wait a minute, then try again."}
		}
		s.finish(c, caller, op, "", nil, werr) // AuditLog.Write cleans op
	}
	var req Request
	uerr := json.Unmarshal(frame, &req)
	wipeBytes(frame) // the frame holds the password; Args is a copy, so this changes nothing the call reads
	if uerr != nil || req.Op == "" {
		bad("?", &WireError{Code: CodeInvalid, Message: "The request to the key keeper was not understood."})
		return
	}
	if req.V != ProtocolVersion {
		bad(req.Op, &WireError{Code: CodeVersion, Message: "This Unravis and the key keeper are different versions. Install the same version of both."})
		return
	}
	s.mu.RLock()
	op, ok := s.ops[req.Op]
	s.mu.RUnlock()
	if !ok {
		bad(req.Op, &WireError{Code: CodeUnknownOp, Message: "The key keeper does not know that request."})
		return
	}
	if systemCaller(caller) && !s.systemMayCall(req.Op) {
		// OPS-R4a: SYSTEM and services (Windows session 0) have no business with the saved secrets. Before this check any SYSTEM process could
		// call every operation below, writes included. A refusal counts as a "bad" request, so a loop of them cannot flood the log.
		bad(req.Op, &WireError{Code: CodeRefused, Message: "The key keeper does not serve that caller."})
		return
	}
	if op.class == classOpsRead && !strings.EqualFold(caller.SID, sidSystem) {
		// Only SYSTEM can ever pass the caller check of ops.read, so anyone else is refused before they can take a place in its queue
		// (session 0 service accounts are let through systemMayCall for ops.read, but they are not SYSTEM).
		bad(req.Op, &WireError{Code: CodeRefused, Message: "The key keeper does not serve that caller."})
		return
	}
	if !s.limit.Allow(caller.SID, op.class) {
		s.finish(c, caller, req.Op, "", nil, &WireError{Code: CodeRateLimited, Message: "Too many requests to the key keeper in the last minute. Wait a minute, then try again."})
		return
	}
	call := &Call{Caller: caller, Op: req.Op, Args: req.Args, at: connectedAt}
	if op.class == classOpsRead || req.Op == OpOpsMark {
		call.begin = func(reason string) error {
			return s.log.Try(AuditEntry{SID: caller.SID, Name: caller.Name, PID: caller.PID, Session: caller.Session, Op: call.Op, Record: call.Record, Outcome: "start", ReqID: call.ReqID, Reason: reason})
		}
	}
	audit := op.class == classAudit
	runSlot := false
	if audit {
		// Admission is at once or not at all: a read the audit budget cannot take is answered "busy" with no wait, so it never holds
		// a connection another operation needs.
		select {
		case s.auditConns <- struct{}{}:
			defer func() { <-s.auditConns }()
		default:
			s.finish(c, caller, req.Op, "", nil, errAuditBusy)
			return
		}
	}
	opsHeld := func() {}
	if op.class == classOpsRead {
		// One ops read at a time and one waiting; a third is answered "busy" at once. Both places are given back before the answer is
		// written, so a client that keeps its pipe open cannot hold them.
		_ = c.SetDeadline(s.now().Add(opsReadWait + op.timeout + 10*time.Second))
		select {
		case s.opsAdmit <- struct{}{}:
		default:
			s.finish(c, caller, req.Op, "", nil, errOpsBusy)
			return
		}
		wait := time.NewTimer(opsReadWait)
		defer wait.Stop()
		select {
		case s.opsRun <- struct{}{}:
			var once sync.Once
			opsHeld = func() { once.Do(func() { <-s.opsRun; <-s.opsAdmit }) }
			defer opsHeld()
		case <-wait.C:
			<-s.opsAdmit
			s.finish(c, caller, req.Op, "", nil, errOpsBusy)
			return
		case <-ctx.Done():
			<-s.opsAdmit
			return
		}
	}
	limit := context.WithTimeout
	if op.stream {
		limit = stall.With
	}
	opCtx, cancel := limit(ctx, op.timeout)
	defer cancel()
	_ = c.SetDeadline(s.now().Add(op.timeout + 10*time.Second))
	if op.stream {
		c = rollingConn{Conn: c, now: s.now}
	}
	if audit {
		// An audit read can run a long time. Watch the client: when it goes away the read stops and its connection and run slot are freed
		// at once, rather than when the read would have ended.
		call.gone = watchClient(c, cancel)
		wait := time.NewTimer(s.auditWait)
		defer wait.Stop()
		select {
		case s.auditRuns <- struct{}{}:
			runSlot = true
		case <-wait.C:
			s.finishCall(opCtx, c, caller, call, nil, errAuditBusy)
			return
		case <-opCtx.Done():
			s.finishCall(opCtx, c, caller, call, nil, opCtx.Err())
			return
		}
	}
	result, herr := runHandler(opCtx, op.h, call)
	if runSlot {
		// The read is over: its slot goes back before the answer is written, so a slow client cannot keep others waiting.
		<-s.auditRuns
	}
	opsHeld()
	s.finishCall(opCtx, c, caller, call, result, herr)
}

// watchClient reads the connection while an audit read runs. The client sends nothing after its request, so a read that ends (the
// client closed, or the pipe broke) means it went away: cancel is called. The channel closes when the watcher stops, which lets the
// server wait for the client to close after the answer, in place of a second reader.
func watchClient(c Conn, cancel context.CancelFunc) <-chan struct{} {
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		var buf [512]byte
		extra := 0
		for {
			n, err := c.Read(buf[:])
			extra += n
			if err != nil || extra > 64<<10 {
				cancel()
				return
			}
		}
	}()
	return gone
}

func runHandler(ctx context.Context, h Handler, call *Call) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			result, err = nil, &WireError{Code: CodeInternal, Message: "The key keeper failed on that request."}
		}
	}()
	return h(ctx, call)
}

func (s *Server) finish(c Conn, caller Caller, op, record string, result any, werr *WireError) {
	call := &Call{Caller: caller, Op: op, Record: record}
	var err error
	if werr != nil {
		err = werr
	}
	s.finishCall(context.Background(), c, caller, call, result, err)
}

func (s *Server) finishCall(ctx context.Context, c Conn, caller Caller, call *Call, result any, err error) {
	resp := Response{OK: err == nil}
	outcome := "ok"
	if err != nil {
		resp.Error = classify(err)
		outcome = resp.Error.Code
	} else {
		raw, merr := json.Marshal(result)
		if merr != nil {
			resp = Response{Error: &WireError{Code: CodeInternal, Message: "The key keeper could not prepare the answer."}}
			outcome = CodeInternal
		} else {
			resp.Result = raw
			resp.Stream = call.stream != nil
		}
	}
	// The line is written before the answer, so a keeper that stops right after answering has still recorded the request.
	entry := AuditEntry{SID: caller.SID, Name: caller.Name, PID: caller.PID, Session: caller.Session, Op: call.Op, Record: call.Record, Outcome: outcome, ReqID: call.ReqID, Reason: call.Reason}
	s.log.Write(entry)
	werr := writeJSONFrame(c, resp)
	if werr == nil && resp.OK && resp.Stream {
		if serr := writeStream(ctx, c, call.stream); serr != nil {
			entry.Time, entry.Outcome = time.Time{}, "stream-failed"
			s.log.Write(entry)
		}
	}
	if werr == nil {
		if call.gone != nil {
			t := time.NewTimer(5 * time.Second)
			select {
			case <-call.gone:
			case <-t.C:
			}
			t.Stop()
		} else {
			drain(c, s.now)
		}
	}
}

// drain waits (briefly) for the client to close after reading the answer, so nothing written is lost when the pipe is torn down.
func drain(c Conn, now func() time.Time) {
	_ = c.SetDeadline(now().Add(5 * time.Second))
	_, _ = io.Copy(io.Discard, io.LimitReader(c, 64<<10))
}

type chunkWriter struct {
	w io.Writer
}

func (cw chunkWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n := len(p)
		if n > MaxFrame-1 {
			n = MaxFrame - 1
		}
		buf := make([]byte, 1+n)
		buf[0] = chunkData
		copy(buf[1:], p[:n])
		if err := WriteFrame(cw.w, buf); err != nil {
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func writeStream(ctx context.Context, w io.Writer, f StreamFunc) error {
	if err := f(ctx, chunkWriter{w: w}); err != nil {
		b, _ := json.Marshal(classify(err))
		_ = WriteFrame(w, append([]byte{chunkErr}, b...))
		return err
	}
	return WriteFrame(w, []byte{chunkEnd})
}

// sidSystem is NT AUTHORITY\SYSTEM, the account Salt and other services run as.
const sidSystem = "S-1-5-18"

// systemCaller says whether the caller is SYSTEM or runs in Windows session 0 (services). The person's own Unravis is neither: it runs in
// an interactive session as the person. Both values come from the operating system (the pipe token), never from the request.
func systemCaller(c Caller) bool {
	return strings.EqualFold(c.SID, sidSystem) || c.Session == 0 || serviceSID(c.SID)
}

// serviceSID says whether the SID is one of the Windows service accounts: LocalService (S-1-5-19), NetworkService (S-1-5-20) or a service's
// own account (NT SERVICE\*, S-1-5-80-...). Services normally run in session 0, which already refuses them; this also refuses them by who they
// are, so a service account that somehow holds a token in another session is still not the person (OPS-R4B-F1).
func serviceSID(sid string) bool {
	return strings.EqualFold(sid, "S-1-5-19") || strings.EqualFold(sid, "S-1-5-20") || strings.HasPrefix(strings.ToUpper(sid), "S-1-5-80-")
}

// AllowSystem adds an operation to the ones SYSTEM and session 0 may call. Only the operation of the live ops reader (OPS-R4b) belongs here;
// it does its own checks of the caller. Everything else stays refused for them.
func (s *Server) AllowSystem(op string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.systemOps[op] = true
}

func (s *Server) systemMayCall(op string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.systemOps[op]
}

// opsReadWait is how long the one waiting ops read waits for the one running.
const opsReadWait = 15 * time.Second

var errOpsBusy = &WireError{Code: CodeBusy, Message: "The key keeper is busy with another read. Try again in a moment."}
