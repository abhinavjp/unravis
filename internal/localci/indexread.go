package localci

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
)

// Reading runs/index.jsonl without parsing the whole file on every call. The index is append-only and never pruned,
// and the Releases app reads it every few seconds, so each read remembers how far it parsed and the next read parses
// only what was appended since. A file that shrank, whose first bytes or last parsed bytes changed (it was rewritten),
// is read again from the start. A last line with no newline yet (a write in progress, or a torn one) is never
// remembered: it is read again from its first byte on the next call.

const (
	indexGuard    = 64              // bytes at the start of the file, and just before the offset, that must still match
	indexLineMax  = 4 * 1024 * 1024 // a longer line is skipped
	indexCacheMax = 16              // index files remembered at once
)

type indexReadState struct {
	offset  int64 // bytes parsed: up to and including the last newline read
	head    []byte
	tail    []byte // up to indexGuard bytes that end at offset
	entries []IndexEntry
	bad     bool // the guards could not be read: the next call starts again
}

var (
	indexReadMu    sync.Mutex
	indexReadCache = map[string]*indexReadState{}
	// indexLinesParsed counts the lines handed to the JSON parser (tests read it to see that a read parsed only the tail).
	indexLinesParsed atomic.Int64
)

// IndexLinesParsed is how many index lines this process has parsed so far. It exists so a test can show that a read
// of an unchanged index parses nothing and a read after an append parses only the new lines.
func IndexLinesParsed() int64 { return indexLinesParsed.Load() }

// ReadIndex returns every readable line of the index, oldest first. A line that does not parse (a torn
// write after a crash) is skipped. The slice is the caller's to change.
func (s *Store) ReadIndex() ([]IndexEntry, error) {
	es, err := s.ReadIndexShared()
	return slices.Clone(es), err
}

// ReadIndexShared is ReadIndex for a reader that only looks: the slice is shared with later reads, so it must not
// be changed (appending to it is safe: its capacity is cut to its length).
func (s *Store) ReadIndexShared() ([]IndexEntry, error) {
	path := s.IndexPath()
	indexReadMu.Lock()
	defer indexReadMu.Unlock()
	//nolint:gosec // the path is the store's own index file
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		delete(indexReadCache, path)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	st := indexReadCache[path]
	if st != nil && !st.matches(f, size) {
		st = nil
	}
	if st == nil {
		if len(indexReadCache) >= indexCacheMax {
			clear(indexReadCache)
		}
		st = &indexReadState{}
		indexReadCache[path] = st
	}
	extra, rerr := st.readFrom(f, size)
	if st.bad { // what was remembered cannot be checked next time: forget it (this call's answer is still right)
		delete(indexReadCache, path)
	}
	n := len(st.entries)
	out := st.entries[:n:n]
	if extra != nil {
		out = append(out, *extra) // copies: the shared array stays as it was
	}
	return out, rerr
}

// matches says whether the file still starts with what was parsed: it did not shrink, and its first bytes and the
// bytes just before the offset are the ones seen last time.
func (st *indexReadState) matches(f *os.File, size int64) bool {
	if size < st.offset {
		return false
	}
	return sameAt(f, 0, st.head) && sameAt(f, st.offset-int64(len(st.tail)), st.tail)
}

func sameAt(f *os.File, at int64, want []byte) bool {
	if len(want) == 0 {
		return true
	}
	got := make([]byte, len(want))
	if _, err := f.ReadAt(got, at); err != nil {
		return false
	}
	return bytes.Equal(got, want)
}

// readFrom parses the complete lines between the offset and size and keeps them. It returns the last line too
// when that has no newline yet but is already a whole entry (it is not kept: the next call reads it again).
func (st *indexReadState) readFrom(f *os.File, size int64) (*IndexEntry, error) {
	if size <= st.offset {
		return nil, nil
	}
	br := bufio.NewReaderSize(io.NewSectionReader(f, st.offset, size-st.offset), 64*1024)
	var extra *IndexEntry
	consumed := int64(0)
	var rerr error
	for {
		line, over, n, complete, err := readIndexLine(br)
		if err != nil {
			rerr = err
			break
		}
		if n == 0 {
			break
		}
		var e IndexEntry
		ok := !over && parseIndexLine(line, &e)
		if !complete {
			if ok {
				extra = &e
			}
			break
		}
		consumed += int64(n)
		if ok {
			st.entries = append(st.entries, e)
		}
	}
	if consumed > 0 {
		st.offset += consumed
		st.refreshGuards(f)
	}
	return extra, rerr
}

func (st *indexReadState) refreshGuards(f *os.File) {
	n := min(st.offset, indexGuard)
	if len(st.head) == 0 {
		st.head = make([]byte, n)
		if got, err := f.ReadAt(st.head, 0); err != nil && got != len(st.head) {
			st.bad = true
		}
	}
	st.tail = make([]byte, n)
	if got, err := f.ReadAt(st.tail, st.offset-n); err != nil && got != len(st.tail) {
		st.bad = true
	}
}

func parseIndexLine(line []byte, e *IndexEntry) bool {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return false
	}
	indexLinesParsed.Add(1)
	return json.Unmarshal(line, e) == nil && e.RunID != ""
}

// readIndexLine reads one line. n is the bytes it used (the newline included), complete is false for a last line
// with no newline, and over is true for a line longer than indexLineMax (its text is dropped).
func readIndexLine(br *bufio.Reader) (line []byte, over bool, n int, complete bool, err error) {
	for {
		chunk, e := br.ReadSlice('\n')
		n += len(chunk)
		if !over {
			if len(line)+len(chunk) > indexLineMax {
				over, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case e == nil:
			return line, over, n, true, nil
		case errors.Is(e, bufio.ErrBufferFull):
			continue
		case errors.Is(e, io.EOF):
			return line, over, n, false, nil
		default:
			return line, over, n, false, e
		}
	}
}
