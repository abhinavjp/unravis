package localci

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

// fullIndexParse is the reference: every line of the file parsed from the start, the way the first version of ReadIndex did.
func fullIndexParse(t *testing.T, path string) []IndexEntry {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // a test file
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []IndexEntry
	for _, l := range bytes.Split(b, []byte("\n")) {
		var e IndexEntry
		if json.Unmarshal(l, &e) == nil && e.RunID != "" {
			out = append(out, e)
		}
	}
	return out
}

func idxEntry(i int) IndexEntry {
	return IndexEntry{RunID: fmt.Sprintf("20261201-0000%02d-pr%d-ci", i%60, i), Workflow: "ci.yml", Event: "pull_request", Repo: "o/r", PR: i,
		Conclusion: "success", Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC)}
}

func writeIndexLines(t *testing.T, s *Store, es ...IndexEntry) {
	t.Helper()
	for _, e := range es {
		if err := s.AppendIndex(e, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func appendRaw(t *testing.T, s *Store, text string) {
	t.Helper()
	f, err := os.OpenFile(s.IndexPath(), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(text)
	_ = f.Close()
}

func mustSame(t *testing.T, s *Store, step string) []IndexEntry {
	t.Helper()
	got, err := s.ReadIndex()
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	want := fullIndexParse(t, s.IndexPath())
	if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
		t.Fatalf("%s: incremental read gave %d entries, a full parse gives %d", step, len(got), len(want))
	}
	return got
}

func newIndexStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReadIndexParsesOnlyTheAppendedTail(t *testing.T) {
	s := newIndexStore(t)
	writeIndexLines(t, s, idxEntry(1), idxEntry(2), idxEntry(3))
	base := IndexLinesParsed()
	mustSame(t, s, "first read")
	if got := IndexLinesParsed() - base; got != 3 {
		t.Fatalf("the first read parsed %d lines, want 3", got)
	}
	base = IndexLinesParsed()
	for i := 0; i < 3; i++ {
		if es, _ := s.ReadIndex(); len(es) != 3 {
			t.Fatalf("%d entries", len(es))
		}
	}
	if got := IndexLinesParsed() - base; got != 0 {
		t.Fatalf("reading an unchanged index parsed %d lines, want 0", got)
	}
	writeIndexLines(t, s, idxEntry(4), idxEntry(5))
	base = IndexLinesParsed()
	es := mustSame(t, s, "after append")
	if len(es) != 5 || es[4].PR != 5 {
		t.Fatalf("appended lines not picked up: %d entries", len(es))
	}
	if got := IndexLinesParsed() - base; got != 2 {
		t.Fatalf("after an append of 2 lines the read parsed %d lines, want 2", got)
	}
}

func TestReadIndexEqualsAFullParseThroughEveryKindOfChange(t *testing.T) {
	s := newIndexStore(t)
	mustSame(t, s, "no file")
	writeIndexLines(t, s, idxEntry(1), idxEntry(2))
	mustSame(t, s, "two lines")

	// A torn last line is left for the next read, and does not hide the others.
	appendRaw(t, s, `{"run_id":"20261201-000900-torn`)
	if es := mustSame(t, s, "torn tail"); len(es) != 2 {
		t.Fatalf("torn tail: %d entries", len(es))
	}
	// The torn line is finished: now it is a line (here it cannot parse, so it is skipped, like a full read does), and the
	// next entry is read after it.
	appendRaw(t, s, "\n")
	mustSame(t, s, "torn line finished")
	writeIndexLines(t, s, idxEntry(3))
	if es := mustSame(t, s, "append after torn line"); len(es) != 3 {
		t.Fatalf("append after a torn line: %d entries", len(es))
	}

	// A torn line followed straight by an append is one broken line for a full read, so it is for the tail read too.
	appendRaw(t, s, `{"run_id":"half`)
	mustSame(t, s, "second torn tail")
	writeIndexLines(t, s, idxEntry(4))
	mustSame(t, s, "torn tail then append")
	writeIndexLines(t, s, idxEntry(5))
	if es := mustSame(t, s, "append after merged line"); len(es) != 4 {
		t.Fatalf("append after a merged line: %d entries", len(es))
	}

	// An unterminated last line that is already a whole entry is returned (as a full read does), then read again when finished.
	b, _ := json.Marshal(idxEntry(6))
	appendRaw(t, s, string(b))
	if es := mustSame(t, s, "whole entry without newline"); len(es) != 5 {
		t.Fatalf("whole entry without newline: %d entries", len(es))
	}
	appendRaw(t, s, "\n")
	if es := mustSame(t, s, "newline arrives"); len(es) != 5 {
		t.Fatalf("newline arrives: %d entries", len(es))
	}

	// Blank lines and CRLF line ends.
	appendRaw(t, s, "\n\r\n")
	b7, _ := json.Marshal(idxEntry(7))
	appendRaw(t, s, string(b7)+"\r\n")
	if es := mustSame(t, s, "blank and CRLF"); len(es) != 6 {
		t.Fatalf("blank and CRLF: %d entries", len(es))
	}
}

func TestReadIndexReadsAgainAfterATruncateOrARewrite(t *testing.T) {
	s := newIndexStore(t)
	writeIndexLines(t, s, idxEntry(1), idxEntry(2), idxEntry(3), idxEntry(4))
	mustSame(t, s, "four lines")

	// Truncated to the first two lines.
	b, _ := os.ReadFile(s.IndexPath())
	lines := bytes.SplitAfter(b, []byte("\n"))
	//nolint:gosec // a test file in a temp folder
	if err := os.WriteFile(s.IndexPath(), bytes.Join(lines[:2], nil), 0o600); err != nil {
		t.Fatal(err)
	}
	base := IndexLinesParsed()
	if es := mustSame(t, s, "truncated"); len(es) != 2 {
		t.Fatalf("truncated: %d entries", len(es))
	}
	if got := IndexLinesParsed() - base; got != 2 {
		t.Fatalf("a truncated index must be read from the start: parsed %d lines, want 2", got)
	}

	// Rewritten with other lines that are longer, so the size grew past the old offset and the first bytes changed.
	var nb bytes.Buffer
	for i := 10; i < 16; i++ {
		e := idxEntry(i)
		e.Workflow = "release-gate.yml"
		line, _ := json.Marshal(e)
		nb.Write(line)
		nb.WriteByte('\n')
	}
	if err := os.WriteFile(s.IndexPath(), nb.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	es := mustSame(t, s, "rewritten")
	if len(es) != 6 || es[0].PR != 10 {
		t.Fatalf("rewritten: %d entries, first PR %d", len(es), es[0].PR)
	}

	// Same first bytes and a bigger file, but the lines just before the old offset changed: the guard before the offset catches it.
	old, _ := os.ReadFile(s.IndexPath())
	from, to := []byte(`T00:01:00Z"`), []byte(`T00:02:00Z"`)
	at := bytes.LastIndex(old, from)
	mod := append(append([]byte{}, old[:at]...), to...)
	mod = append(mod, old[at+len(from):]...)
	more, _ := json.Marshal(idxEntry(20))
	mod = append(mod, append(more, '\n')...)
	//nolint:gosec // a test file in a temp folder
	if err := os.WriteFile(s.IndexPath(), mod, 0o600); err != nil {
		t.Fatal(err)
	}
	es = mustSame(t, s, "changed before the offset")
	if len(es) != 7 || es[5].End.Minute() != 2 {
		t.Fatalf("changed before the offset: %d entries, last end %v", len(es), es[5].End)
	}

	// Removed: an empty answer, and a new file starts clean.
	if err := os.Remove(s.IndexPath()); err != nil {
		t.Fatal(err)
	}
	if es := mustSame(t, s, "removed"); len(es) != 0 {
		t.Fatalf("removed: %d entries", len(es))
	}
	writeIndexLines(t, s, idxEntry(30))
	mustSame(t, s, "recreated")
}

func TestReadIndexAnswerCanBeChangedByTheCaller(t *testing.T) {
	s := newIndexStore(t)
	writeIndexLines(t, s, idxEntry(1), idxEntry(2))
	es, _ := s.ReadIndex()
	es[0].Repo = "changed"
	_ = append(es, IndexEntry{RunID: "x"})
	again, _ := s.ReadIndex()
	if len(again) != 2 || again[0].Repo != "o/r" {
		t.Fatalf("a caller changing its slice changed the remembered one: %+v", again)
	}
}

func TestReadIndexSharedIsClippedSoAppendCannotTouchTheCache(t *testing.T) {
	s := newIndexStore(t)
	writeIndexLines(t, s, idxEntry(1), idxEntry(2))
	a, _ := s.ReadIndexShared()
	if cap(a) != len(a) {
		t.Fatalf("cap %d len %d", cap(a), len(a))
	}
	_ = append(a, IndexEntry{RunID: "intruder"})
	writeIndexLines(t, s, idxEntry(3))
	b, _ := s.ReadIndexShared()
	if len(b) != 3 || b[2].PR != 3 {
		t.Fatalf("append to a shared slice leaked into the cache: %+v", b)
	}
}
