package keeper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// AuditEntry is one line of the keeper's audit log: who asked for what, on which saved record, and how it went. Arguments are never
// written: no password, no key, no address, no query window. Record is the saved record's id (an opaque random id).
type AuditEntry struct {
	Time    time.Time `json:"time"`
	SID     string    `json:"sid"`
	Name    string    `json:"name,omitempty"`
	PID     uint32    `json:"pid"`
	Session uint32    `json:"session"`
	Op      string    `json:"op"`
	Record  string    `json:"record,omitempty"`
	Outcome string    `json:"outcome"`
	// Repeated, on a summary line, is how many more times the line before it (same caller, request and refusal) happened within a
	// minute; such repeats are counted instead of written one by one.
	Repeated int `json:"repeated,omitempty"`
	// ReqID is the request id of an ops read; the reader writes the same id in its own log (OPS-R4b-4). Reason is the log-only reason of a
	// refusal or a start: the check that failed, the image, the policy generation. It never reaches the caller.
	ReqID  string `json:"reqId,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// noisy reports whether an entry is a refusal that a loop of requests could repeat thousands of times a minute, or a read of an audit
// source the keeper hosts (P14b), which one page of Unravis makes many of: those are written once per caller, read and outcome a
// minute, then counted. Opening, removing and closing audit sources are written one by one.
func noisy(e AuditEntry) bool {
	switch e.Outcome {
	case CodeRateLimited, CodeBusy, CodeInvalid, CodeVersion, CodeUnknownOp:
		return true
	}
	if e.Op == OpOpsRead && e.Outcome != "ok" && e.Outcome != "start" && e.ReqID == "" {
		return true // a stream of refused ops reads folds like any other refusal; one that carries a request id is written, so the reader's log and ours match line by line
	}
	return e.Op == "?" || isAuditRead(e.Op)
}

// isAuditRead reports whether op is an audit.* read.
func isAuditRead(op string) bool {
	if !strings.HasPrefix(op, ReservedPrefixP14b) {
		return false
	}
	switch op {
	case OpAuditAdd, OpAuditDelete, OpAuditClose:
		return false
	}
	return true
}

// burst is a noisy line already written in the current minute, and how many repeats of it were held back.
type burst struct {
	first AuditEntry
	start time.Time
	n     int
}

const (
	burstWindow = time.Minute
	maxBursts   = 256
)

// AuditLog writes NDJSON lines to a file and rotates it once it passes MaxBytes, keeping AuditKeep older files (<name>.1 is the newest).
// Refusals a loop could repeat (busy, rate-limited, unidentified) are written once per caller, request and minute, then counted, so one
// person cannot push everyone's earlier lines out of the log.
type AuditLog struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	w        io.Writer // tests
	now      func() time.Time
	bursts   map[string]*burst
}

// DefaultAuditMaxBytes is the size at which the log rotates.
const DefaultAuditMaxBytes = 4 << 20

// AuditKeep is how many rotated files are kept.
const AuditKeep = 8

// NewAuditLog writes to path. An empty path writes nowhere.
func NewAuditLog(path string, maxBytes int64) *AuditLog {
	if maxBytes <= 0 {
		maxBytes = DefaultAuditMaxBytes
	}
	return &AuditLog{path: path, maxBytes: maxBytes, now: time.Now, bursts: map[string]*burst{}}
}

// NewAuditWriter writes to w (tests).
func NewAuditWriter(w io.Writer) *AuditLog {
	return &AuditLog{w: w, now: time.Now, bursts: map[string]*burst{}}
}

// Write records one entry. A log that cannot be written does not stop the keeper.
func (l *AuditLog) Write(e AuditEntry) {
	if l == nil {
		return
	}
	// Every line passes here, so this is where text a caller chose (the operation name, the saved record id) is cut to a short, clean
	// form: no handler can write a long or odd string into the log. Real ids are at most 32 characters, so they pass unchanged. SID and
	// Name come from Windows (the pipe client's token), not from the request.
	l.clean(&e)
	now := l.now().UTC()
	if e.Time.IsZero() {
		e.Time = now
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushBursts(now, false)
	if noisy(e) {
		key := fmt.Sprintf("%s|%d|%d|%s|%s|%s", e.SID, e.PID, e.Session, e.Op, e.Outcome, e.Record)
		if len(l.bursts) >= maxBursts {
			key = "*" // too many different callers at once: fold them together
		}
		if b, ok := l.bursts[key]; ok {
			b.n++
			return
		}
		l.bursts[key] = &burst{first: e, start: now}
	}
	_ = l.writeLocked(e, false)
}

// clean cuts the text a caller or a check chose to a short, clean form.
func (l *AuditLog) clean(e *AuditEntry) {
	e.Op, e.Outcome = auditOp(e.Op), auditOp(e.Outcome)
	if e.Record != "" {
		e.Record = auditOp(e.Record)
	}
	if e.ReqID != "" && !okReqID(e.ReqID) {
		e.ReqID = auditOp(e.ReqID)
	}
	e.Reason = auditReason(e.Reason)
}

// maxAuditReason bounds the log-only reason.
const maxAuditReason = 300

// auditReason keeps printable text only and cuts it to maxAuditReason bytes.
func auditReason(s string) string {
	b := make([]rune, 0, len(s))
	n := 0
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == 0x2028 || r == 0x2029 {
			r = ' ' // control characters, and the invisible format characters (bidi marks, zero-width) that can hide or reorder text
		}
		if n+len(string(r)) > maxAuditReason {
			break
		}
		n += len(string(r))
		b = append(b, r)
	}
	return string(b)
}

// errLogUnavailable is a log that has nowhere to write or could not write the line.
var errLogUnavailable = errors.New("the keeper log cannot be written")

// Try writes one entry and says whether it was written. Unlike Write it never folds the line into a count, and a log with nowhere to write
// is an error: ops.read does not read unless this line is on disk (OPS-R4b-4).
func (l *AuditLog) Try(e AuditEntry) error {
	if l == nil || (l.w == nil && l.path == "") {
		return errLogUnavailable
	}
	l.clean(&e)
	if e.Time.IsZero() {
		e.Time = l.now().UTC()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.writeLocked(e, true)
}

// Flush writes the counts of repeats still held back (on stop).
func (l *AuditLog) Flush() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushBursts(l.now().UTC(), true)
}

func (l *AuditLog) flushBursts(now time.Time, all bool) {
	for key, b := range l.bursts {
		if !all && now.Sub(b.start) < burstWindow {
			continue
		}
		delete(l.bursts, key)
		if b.n > 0 {
			sum := b.first
			sum.Time, sum.Repeated = now, b.n
			_ = l.writeLocked(sum, false)
		}
	}
}

// writeLocked appends one line. durable asks the disk to confirm it (fsync) before it returns: only the start line of an ops.read needs that,
// because no start line on disk means no read, and a crash must not lose a line the read already relied on (OPS-R4B-F3). Other lines do not
// pay for it, so a flood of refusals cannot slow the keeper.
func (l *AuditLog) writeLocked(e AuditEntry, durable bool) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if l.w != nil {
		_, err := l.w.Write(b)
		return err
	}
	if l.path == "" {
		return nil
	}
	if info, err := os.Stat(l.path); err == nil && info.Size()+int64(len(b)) > l.maxBytes {
		_ = os.Remove(fmt.Sprintf("%s.%d", l.path, AuditKeep))
		for i := AuditKeep - 1; i >= 1; i-- {
			_ = os.Rename(fmt.Sprintf("%s.%d", l.path, i), fmt.Sprintf("%s.%d", l.path, i+1))
		}
		_ = os.Rename(l.path, l.path+".1")
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if durable {
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return err
		}
	}
	return f.Close()
}
