package audit

import (
	"bytes"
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
