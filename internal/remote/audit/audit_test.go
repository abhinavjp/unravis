package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testLog(t *testing.T) (*Log, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit", "servers-audit.jsonl")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return l, path
}

func TestVerifyDetectsTampering(t *testing.T) {
	l, path := testLog(t)
	for _, verb := range []string{"browse", "plan", "read"} {
		if err := l.Append(Record{Verb: verb, Outcome: OK}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := Verify(path); n != 3 || err != nil {
		t.Fatalf("verify = %d, %v", n, err)
	}
	body, err := os.ReadFile(path) //nolint:gosec // test file in a temp folder
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(body, []byte("\n"))
	var first, second Record
	if err := json.Unmarshal(lines[0], &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(lines[1], &second); err != nil {
		t.Fatal(err)
	}
	if first.Prev != firstPrev || second.Prev != digest(bytes.TrimSuffix(lines[0], []byte("\n"))) {
		t.Fatal("previous link is not the hash of the preceding line")
	}
	if stamp, err := time.Parse(time.RFC3339, first.Time); err != nil || stamp.Location() != time.UTC {
		t.Fatalf("time = %q, %v", first.Time, err)
	}
	for _, tc := range []struct {
		name string
		body []byte
		bad  int
	}{
		{"changed byte", bytes.Replace(body, []byte("plan"), []byte("plaz"), 1), 2},
		{"deleted line", bytes.Join([][]byte{lines[0], lines[2]}, nil), 2},
		{"reordered lines", bytes.Join([][]byte{lines[1], lines[0], lines[2]}, nil), 1},
		{"torn final line", body[:len(body)-1], 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, tc.body, 0o600); err != nil {
				t.Fatal(err)
			}
			n, err := Verify(path)
			var line *LineError
			if !errors.As(err, &line) || line.Line != tc.bad || n != tc.bad-1 {
				t.Fatalf("verify = %d, %v, want bad line %d", n, err, tc.bad)
			}
			if _, err := Open(path); !errors.As(err, &line) {
				t.Fatalf("open accepted a damaged chain: %v", err)
			}
		})
	}
}

func TestConcurrentAppendsAndReopen(t *testing.T) {
	l, path := testLog(t)
	const writers, perWriter = 8, 12
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			for range perWriter {
				if err := l.Append(Record{Verb: "read", Outcome: OK}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Record{Verb: "plan", Outcome: OK}); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(path); n != writers*perWriter+1 || err != nil {
		t.Fatalf("verify = %d, %v", n, err)
	}
}

func TestAppendFailureDoesNotAdvance(t *testing.T) {
	var l *Log
	if err := l.Append(Record{}); !errors.Is(err, ErrNoAudit) {
		t.Fatalf("nil log append = %v", err)
	}
	l, path := testLog(t)
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Error(err)
		}
	})
	if err := l.Append(Record{Verb: "browse", Outcome: OK}); err == nil {
		t.Fatal("append to read-only log succeeded")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Record{Verb: "plan", Outcome: OK}); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(path); n != 1 || err != nil {
		t.Fatalf("verify = %d, %v", n, err)
	}
}

// An audit file written before the actor field existed must still verify, and new lines (with an actor) must chain onto it.
func TestOldChainStillVerifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit", "servers-audit.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// Three lines exactly as the struct without Actor wrote them: Actor is not in the JSON at all.
	type oldRecord struct {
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
	}
	var file bytes.Buffer
	prev := firstPrev
	for i, verb := range []string{"plan", "pull-start", "pull-finish"} {
		r := oldRecord{Seq: i + 1, Time: "2026-12-01T10:00:00Z", Server: "srv-0123456789abcdef01234567", Transport: "salt", Verb: verb, Outcome: OK, Reason: "old", Prev: prev}
		body, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		r.Hash = digest(body)
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		prev = digest(line) // the next line links to the hash of this whole line
		file.Write(append(line, '\n'))
	}
	if err := os.WriteFile(path, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(path); n != 3 || err != nil {
		t.Fatalf("old file verify = %d, %v", n, err)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range []Record{{Verb: "pull-start", Outcome: OK, Actor: ActorCLI}, {Verb: "plan", Outcome: OK}} {
		if err := l.Append(rec); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := Verify(path); n != 5 || err != nil {
		t.Fatalf("mixed file verify = %d, %v", n, err)
	}
}

func TestActorEditedFailsVerify(t *testing.T) {
	l, path := testLog(t)
	if err := l.Append(Record{Verb: "pull-start", Outcome: OK, Actor: ActorCLI}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path) //nolint:gosec // test file in a temp folder
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(`"actor":"cli"`)) {
		t.Fatalf("the line does not name its actor: %s", body)
	}
	if err := os.WriteFile(path, bytes.Replace(body, []byte(`"actor":"cli"`), []byte(`"actor":"ui"`), 1), 0o600); err != nil { //nolint:gosec // a test file under t.TempDir()
		t.Fatal(err)
	}
	var line *LineError
	if n, err := Verify(path); n != 0 || !errors.As(err, &line) || line.Line != 1 {
		t.Fatalf("edited actor verify = %d, %v", n, err)
	}
}

func TestActorValuesRefused(t *testing.T) {
	l, path := testLog(t)
	for _, rec := range []Record{
		{Verb: "pull-start", Outcome: OK},                  // a write names its actor
		{Verb: "pull-cancel", Outcome: OK},                 // the same
		{Verb: "pull-finish", Outcome: OK, Actor: "admin"}, // an unknown actor
		{Verb: "plan", Outcome: OK, Actor: "root"},         // also on a read, when one is given
	} {
		if err := l.Append(rec); !errors.Is(err, ErrInvalidActor) {
			t.Fatalf("append %+v = %v, want ErrInvalidActor", rec, err)
		}
	}
	if n, err := Verify(path); n != 0 || err != nil {
		t.Fatalf("a refused line left bytes: %d, %v", n, err)
	}
	for _, a := range []string{ActorUI, ActorCLI, ActorSchedule, ActorMCP, ActorCode, ActorHTTP} {
		if err := l.Append(Record{Verb: "pull-start", Outcome: OK, Actor: a}); err != nil {
			t.Fatalf("actor %s refused: %v", a, err)
		}
	}
}

func TestActorFromContext(t *testing.T) {
	ctx := context.Background()
	if got := ActorFrom(ctx); got != ActorHTTP {
		t.Fatalf("default actor = %q, want http (a request with no actor is not proven to be the window)", got)
	}
	if _, ok := ActorIn(ctx); ok {
		t.Fatal("ActorIn of a bare context says it holds an actor")
	}
	if got := ActorFrom(WithActor(ctx, ActorCLI)); got != ActorCLI {
		t.Fatalf("actor = %q", got)
	}
	// A value that is not an actor falls back to http, never ui, and a plain string key cannot set it.
	if got := ActorFrom(WithActor(ctx, "mallory")); got != ActorHTTP {
		t.Fatalf("unknown actor = %q", got)
	}
	//nolint:staticcheck // the point of the test: a string key must not reach the actor
	if got := ActorFrom(context.WithValue(ctx, "actor", ActorCLI)); got != ActorHTTP {
		t.Fatalf("string key actor = %q", got)
	}
}

// A chain written before the "http" actor existed (lines that name ui, cli or nothing) still verifies, and new lines that name http extend it.
func TestChainWithOldUIAndNewHTTPActorsVerifies(t *testing.T) {
	l, path := testLog(t)
	for _, a := range []string{ActorUI, "", ActorCLI, ActorHTTP, ActorUI} {
		if err := l.Append(Record{Verb: "plan", Outcome: OK, Actor: a}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := Verify(path); n != 5 || err != nil {
		t.Fatalf("verify = %d, %v", n, err)
	}
	l2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := l2.Append(Record{Verb: "pull-start", Outcome: OK, Actor: ActorHTTP}); err != nil {
		t.Fatal(err)
	}
	if n, err := Verify(path); n != 6 || err != nil {
		t.Fatalf("verify after reopen = %d, %v", n, err)
	}
}

// WO16-F04: a log cut short behind this process's back is refused with words that say so, not with a bare "EOF" from reading its
// remembered last line past the new end.
func TestAppendRefusesAShortenedLogInPlainWords(t *testing.T) {
	l, path := testLog(t)
	for _, verb := range []string{"browse", "plan"} {
		if err := l.Append(Record{Verb: verb, Outcome: OK}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	err := l.Append(Record{Verb: "read", Outcome: OK})
	if err == nil || err.Error() != "servers audit log was shortened" {
		t.Fatalf("append after the log was cut: %v", err)
	}
}
