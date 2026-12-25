// Package audit stores the Servers audit trail as a hash-chained JSONL file.
package audit

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/sealedfile"
)

var ErrNoAudit = errors.New("servers audit log is unavailable")

// errShortened refuses an append to a log that lost lines since this process last read or wrote it.
var errShortened = errors.New("servers audit log was shortened")

const (
	OK      = "ok"
	Refused = "refused"
	Failed  = "failed"
)

var firstPrev = strings.Repeat("0", sha256.Size*2)

// Record holds operation metadata. Callers supply only paths, identifiers and fixed reasons.
type Record struct {
	Seq       int    `json:"seq"`
	Time      string `json:"time"`
	Server    string `json:"server"`
	Machine   string `json:"machine"`
	Transport string `json:"transport"`
	Verb      string `json:"verb"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason"`
	Prev      string `json:"prev"`
	Hash      string `json:"hash,omitempty"`
	// Actor says who asked for the operation (ActorUI, ActorCLI and so on). It is the last field and omitted when empty, so a line
	// written before it existed re-encodes to the same bytes and still verifies. It is inside the hashed line: editing it later breaks
	// the chain. Reads that go through the MCP bridge leave it empty (the dashboard cannot tell who asked); the writes always name it.
	Actor string `json:"actor,omitempty"`
}

// Actors that may be named on a line. The actor is chosen by the code that carries the request out (WithActor), never by a client header.
const (
	ActorUI       = "ui"
	ActorCLI      = "cli"
	ActorSchedule = "schedule"
	ActorMCP      = "mcp"
	ActorCode     = "code"
	// ActorHTTP is a request that reached the dashboard over HTTP and was not proven to come from the app's own page (no in-process door
	// set an actor, and the browser's same-origin marker was missing). Any local program that holds the session token looks like this.
	ActorHTTP = "http"
)

// ErrInvalidActor: the actor is not one of the six above, or a write line has none.
var ErrInvalidActor = errors.New("servers audit line has no valid actor")

func validActor(a string) bool {
	switch a {
	case ActorUI, ActorCLI, ActorSchedule, ActorMCP, ActorCode, ActorHTTP:
		return true
	}
	return false
}

// writeVerbs are the lines that change something on this PC or in the saved list; they must name their actor.
var writeVerbs = map[string]bool{"pull-start": true, "pull-finish": true, "pull-cancel": true, "pin": true, "replace-key": true,
	// The case writes of the command line (BL-954); they go to their own log, cases-audit.jsonl.
	"case-create-start": true, "case-create-finish": true, "case-close-start": true, "case-close-finish": true,
	"case-reopen-start": true, "case-reopen-finish": true, "case-import-start": true, "case-import-finish": true}

type actorKey struct{}

// WithActor returns a context that carries the actor of a request. Only code in this process can set it: an HTTP client cannot, because
// the value lives in the Go context and is never read from a header.
func WithActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

// ActorIn is the actor a context carries, and whether it carries a valid one.
func ActorIn(ctx context.Context) (string, bool) {
	a, ok := ctx.Value(actorKey{}).(string)
	return a, ok && validActor(a)
}

// ActorFrom is the actor a context carries; ActorHTTP when it carries none: a request that came in over HTTP is not proven to be the
// person's own window, so it is never named "ui" here. The Servers routes name "ui" themselves, from the browser's same-origin marker.
func ActorFrom(ctx context.Context) string {
	if a, ok := ActorIn(ctx); ok {
		return a
	}
	return ActorHTTP
}

type tail struct {
	seq    int
	size   int64
	length int
	hash   string
}

// Log is safe for concurrent use. Open one per app.
type Log struct {
	path     string
	mu       sync.Mutex
	tail     tail
	unusable bool
}

// Open creates the log if needed and checks the existing chain before opening it for appends.
func Open(path string) (*Log, error) {
	if path == "" {
		return nil, ErrNoAudit
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	unlock, err := sealedfile.Lock(path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600) //nolint:gosec // the audit path is chosen by the app, not by a request
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	t, err := scan(f)
	if err != nil {
		return nil, err
	}
	return &Log{path: path, tail: t}, nil
}

// Append writes and syncs a record before advancing the cached chain.
func (l *Log) Append(r Record) error {
	if l == nil {
		return ErrNoAudit
	}
	if (r.Actor != "" || writeVerbs[r.Verb]) && !validActor(r.Actor) {
		return ErrInvalidActor
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.unusable {
		return ErrNoAudit
	}
	unlock, err := sealedfile.Lock(l.path)
	if err != nil {
		return err
	}
	defer unlock()

	dir, err := os.Stat(filepath.Dir(l.path))
	if err != nil {
		return err
	}
	if dir.Mode().Perm()&0o222 == 0 {
		return os.ErrPermission
	}
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // closing after the work is done
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrNoAudit
	}
	if info.Mode().Perm()&0o222 == 0 {
		return os.ErrPermission
	}
	t := l.tail
	if info.Size() < t.size {
		// Checked before the last line is read back: a read past the end would only say "EOF".
		return errShortened
	}
	if t.length != 0 {
		last := make([]byte, t.length)
		if _, err := f.ReadAt(last, t.size-int64(t.length)); err != nil {
			return err
		}
		if last[len(last)-1] != '\n' || digest(last[:len(last)-1]) != t.hash {
			return &LineError{Line: t.seq}
		}
	}
	// A separate app instance may have appended since we last wrote.
	if info.Size() != t.size {
		t, err = scan(f)
		if err != nil {
			return err
		}
		if t.seq <= l.tail.seq {
			return errShortened
		}
	}
	r.Seq, r.Prev = t.seq+1, t.hash
	r.Time = time.Now().UTC().Format(time.RFC3339)
	line, err := encode(r)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if _, err = f.Write(line); err == nil {
		err = f.Sync()
	}
	if err != nil {
		// Remove only bytes from this unsuccessful append.
		rollback := restoreSize(l.path, t.size)
		l.unusable = rollback != nil
		return errors.Join(err, rollback)
	}
	l.tail = tail{seq: r.Seq, size: t.size + int64(len(line)), length: len(line), hash: digest(line[:len(line)-1])}
	return nil
}

func restoreSize(path string, size int64) error {
	// Windows append handles have no permission to truncate.
	f, err := os.OpenFile(path, os.O_WRONLY, 0o600) //nolint:gosec // the audit path is chosen by the app, not by a request
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // best-effort rollback
	if err := f.Truncate(size); err != nil {
		return err
	}
	return f.Sync()
}

// LineError identifies the first invalid line, numbered from one.
type LineError struct{ Line int }

func (e *LineError) Error() string { return fmt.Sprintf("invalid audit record at line %d", e.Line) }

// Verify returns the number of valid records before the first error.
func Verify(path string) (int, error) {
	if path == "" {
		return 0, ErrNoAudit
	}
	unlock, err := sealedfile.Lock(path)
	if err != nil {
		return 0, err
	}
	defer unlock()
	f, err := os.Open(path) //nolint:gosec // the audit path is chosen by the app, not by a request
	if err != nil {
		return 0, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	t, err := scan(f)
	return t.seq, err
}

func scan(f *os.File) (tail, error) {
	t := tail{hash: firstPrev}
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			return t, nil
		}
		if err != nil {
			if err == io.EOF {
				return t, &LineError{Line: t.seq + 1}
			}
			return t, err
		}
		line = line[:len(line)-1]
		var r Record
		if json.Unmarshal(line, &r) != nil || r.Seq != t.seq+1 || r.Prev != t.hash {
			return t, &LineError{Line: t.seq + 1}
		}
		canonical, err := encode(r)
		if err != nil || !bytes.Equal(canonical, line) {
			return t, &LineError{Line: t.seq + 1}
		}
		t = tail{seq: r.Seq, size: t.size + int64(len(line)+1), length: len(line) + 1, hash: digest(line)}
	}
}

func encode(r Record) ([]byte, error) {
	r.Hash = ""
	body, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	r.Hash = digest(body)
	return json.Marshal(r)
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
