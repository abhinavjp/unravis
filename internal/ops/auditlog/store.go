package auditlog

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/ops/scrub"
	"api-audit-explorer/internal/sealedfile"
)

// dayFile is one ops-audit-YYYYMMDD.jsonl in the folder.
type dayFile struct {
	name string
	size int64
}

// removeFile deletes a day file. It is a variable only so that a test can make the delete fail (antivirus, backup) or crash.
var removeFile = os.Remove

// dayOf returns the YYYYMMDD of a day file name. Any other name (the anchor, the temp file of an anchor write) is not a day file.
func dayOf(name string) (string, bool) {
	if !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, fileSuffix) {
		return "", false
	}
	day := strings.TrimSuffix(strings.TrimPrefix(name, filePrefix), fileSuffix)
	if len(day) != 8 {
		return "", false
	}
	if _, err := time.Parse("20060102", day); err != nil {
		return "", false
	}
	return day, true
}

// listFiles lists the day files, oldest first. A day file that is not a plain file (a link, a folder) is an error: fail closed.
func listFiles(dir string) ([]dayFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []dayFile
	for _, e := range entries {
		if _, ok := dayOf(e.Name()); !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: %s is not a plain file", ErrChainBroken, e.Name())
		}
		files = append(files, dayFile{name: e.Name(), size: info.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return files, nil
}

// anchor says: the line with this seq, whose hash this is, belonged to a file that retention deleted. The anchor file is an
// append-only list of them (the last anchorMax), and the oldest remaining file may start right after ANY of them.
type anchor struct {
	Seq  int    `json:"seq"`
	Hash string `json:"hash"`
}

// readAnchors reads the list. A missing file is no anchors. The first version of the file held one object; that still reads.
func readAnchors(dir string) ([]anchor, error) {
	f, err := os.Open(filepath.Join(dir, anchorName)) //nolint:gosec // fixed name in the fixed folder
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	body, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return nil, err
	}
	var list []anchor
	if json.Unmarshal(body, &list) != nil {
		var one anchor
		if json.Unmarshal(body, &one) != nil {
			return nil, &LineError{File: anchorName, Line: 1}
		}
		list = []anchor{one}
	}
	prev := 0
	for _, a := range list {
		if a.Seq <= prev || len(a.Hash) != sha256.Size*2 {
			return nil, &LineError{File: anchorName, Line: 1}
		}
		prev = a.Seq
	}
	return list, nil
}

// writeAnchors replaces the anchor file (a flushed temp file moved over it) with the last anchorMax entries of list.
func writeAnchors(dir string, list []anchor) error {
	if len(list) > anchorMax {
		list = list[len(list)-anchorMax:]
	}
	body, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return sealedfile.WriteAtomic(filepath.Join(dir, anchorName), "ops-audit-anchor-*.tmp", body)
}

// startOK says whether r may be the first line of the oldest remaining file: the very first line of the log, or the line right after
// a deleted one that an anchor entry names.
func startOK(r Record, anchors []anchor) bool {
	if r.Seq == 1 && r.Prev == firstPrev {
		return true
	}
	for _, a := range anchors {
		if a.Seq == r.Seq-1 && a.Hash == r.Prev {
			return true
		}
	}
	return false
}

// removeOldest deletes a day file. The ORDER is the contract: first the position of the file's last line is APPENDED to the anchor list
// (and flushed), then the file is removed. An anchor entry is never taken away because its file is still there, so a failed remove
// (antivirus, backup) or a crash between the two steps leaves a log that still opens: the file that stayed starts right after an
// earlier entry or at the beginning, and both are accepted.
func removeOldest(dir string, f dayFile) error {
	path := filepath.Join(dir, f.name)
	tl, err := readTail(path)
	if err != nil {
		return err
	}
	if tl.last != nil {
		r, body, err := parseLine(tl.last)
		if err != nil {
			return &LineError{File: f.name}
		}
		anchors, err := readAnchors(dir)
		if err != nil {
			return err
		}
		a := anchor{Seq: r.Seq, Hash: digest(body)}
		if n := len(anchors); n == 0 || anchors[n-1] != a {
			if n > 0 && anchors[n-1].Seq >= a.Seq {
				return fmt.Errorf("%w: the anchor is ahead of %s", ErrChainBroken, f.name)
			}
			if err := writeAnchors(dir, append(anchors, a)); err != nil {
				return err
			}
		}
	}
	return removeFile(path)
}

// parseLine decodes one line (with its newline) and checks that it is in the one canonical form (so its own hash is right). It returns
// the record and the line without the newline.
func parseLine(line []byte) (Record, []byte, error) {
	body := bytes.TrimSuffix(line, []byte{'\n'})
	var r Record
	if json.Unmarshal(body, &r) != nil {
		return r, body, errors.New("not a record")
	}
	canonical, err := encode(r)
	if err != nil || !bytes.Equal(canonical, body) {
		return r, body, errors.New("not canonical")
	}
	return r, body, nil
}

// scan walks lines and keeps the chain state.
type scan struct {
	t     tail
	count int                 // lines accepted
	start func(r Record) bool // says whether r may be the very first line of what is scanned
}

func looseStart(r Record) bool { return r.Seq >= 1 && len(r.Prev) == sha256.Size*2 }

// scanDir reads the WHOLE chain of the folder (Verify, and the re-read of a Log whose folder changed under it). It costs the size of
// the folder; Open does not use it (see quickScan).
func scanDir(dir string) (*scan, error) {
	files, err := listFiles(dir)
	if err != nil {
		return nil, err
	}
	anchors, err := readAnchors(dir)
	if err != nil {
		return nil, err
	}
	sc := &scan{t: tail{hash: firstPrev}}
	sc.start = func(r Record) bool { return startOK(r, anchors) }
	for i, f := range files {
		if err := sc.readFile(filepath.Join(dir, f.name), f.name, i == len(files)-1); err != nil {
			return sc, err
		}
	}
	if sc.count == 0 && len(anchors) > 0 {
		// Every line was deleted by retention: the next line follows the newest anchor entry.
		sc.t.seq, sc.t.hash = anchors[len(anchors)-1].Seq, anchors[len(anchors)-1].Hash
	}
	return sc, nil
}

// readBytesHook, when set (tests only), receives the byte count of each read
// from a day file. Nil in the program.
var readBytesHook func(int64)

type countingReader struct {
	r io.Reader
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 && readBytesHook != nil {
		readBytesHook(int64(n))
	}
	return n, err
}

func wrapReader(r io.Reader) io.Reader {
	if readBytesHook == nil {
		return r
	}
	return countingReader{r: r}
}

// readFile checks every line of one file against the chain state and advances it. The first error is a *LineError naming the line. In
// the NEWEST file (newest true) a last line that has no newline is a line that was never written (a crash in the middle of an append):
// it is not counted and sc.t.torn says so. Anywhere else it is an error.
func (sc *scan) readFile(path, name string, newest bool) error {
	f, err := os.Open(path) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	sc.t.file, sc.t.size, sc.t.length, sc.t.torn = name, 0, 0, false
	rd := bufio.NewReaderSize(wrapReader(f), maxLine)
	for ln := 1; ; ln++ {
		line, err := rd.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) && newest {
				sc.t.torn = true
				return nil
			}
			if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
				return &LineError{File: name, Line: ln} // a last line with no newline in an older file, or a line that is far too long
			}
			return err
		}
		body := line[:len(line)-1]
		var r Record
		if json.Unmarshal(body, &r) != nil {
			return &LineError{File: name, Line: ln}
		}
		linked := r.Seq == sc.t.seq+1 && r.Prev == sc.t.hash
		if sc.count == 0 {
			linked = sc.start != nil && sc.start(r)
		}
		if !linked {
			return &LineError{File: name, Line: ln}
		}
		canonical, err := encode(r)
		if err != nil || !bytes.Equal(canonical, body) {
			return &LineError{File: name, Line: ln}
		}
		sc.t.seq, sc.t.hash = r.Seq, digest(body)
		sc.t.size += int64(len(line))
		sc.t.length = len(line)
		sc.count++
	}
}

// tailLines is what readTail finds at the end of a file.
type tailLines struct {
	last, prev []byte // the last and the one before it, complete, with their newlines; nil when the file has fewer
	validEnd   int64  // the offset just after the last complete line (0 when there is none)
	size       int64  // the size of the file
}

var errLongLine = errors.New("line is too long")

// readTail reads only the end of a file (at most about 3 lines of the largest size), whatever its size.
func readTail(path string) (tailLines, error) {
	var tl tailLines
	f, err := os.Open(path) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return tl, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	info, err := f.Stat()
	if err != nil {
		return tl, err
	}
	tl.size = info.Size()
	start := tl.size - int64(3*maxLine+3)
	if start < 0 {
		start = 0
	}
	buf := make([]byte, tl.size-start)
	if len(buf) == 0 {
		return tl, nil
	}
	n, err := f.ReadAt(buf, start)
	if n > 0 && readBytesHook != nil {
		readBytesHook(int64(n))
	}
	if err != nil && (!errors.Is(err, io.EOF) || n != len(buf)) {
		return tl, err
	}
	end := bytes.LastIndexByte(buf, '\n')
	if end < 0 {
		if start > 0 || len(buf) > maxLine {
			return tl, errLongLine
		}
		return tl, nil // no complete line (an empty file, or only a torn line)
	}
	tl.validEnd = start + int64(end) + 1
	if tl.size-tl.validEnd > maxLine {
		return tl, errLongLine
	}
	s := bytes.LastIndexByte(buf[:end], '\n') // the newline before the last line
	if s < 0 {
		if start > 0 {
			return tl, errLongLine
		}
		tl.last = buf[:end+1]
	} else {
		tl.last = buf[s+1 : end+1]
		s2 := bytes.LastIndexByte(buf[:s], '\n')
		switch {
		case s2 >= 0:
			tl.prev = buf[s2+1 : s+1]
		case start == 0:
			tl.prev = buf[:s+1]
		}
	}
	if len(tl.last) > maxLine+1 || len(tl.prev) > maxLine+1 {
		return tl, errLongLine
	}
	return tl, nil
}

// readFirstLine returns the first line of a file without its newline; ok is false when the file has no complete line.
func readFirstLine(path string) (line []byte, ok bool, err error) {
	f, err := os.Open(path) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return nil, false, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	rd := bufio.NewReaderSize(wrapReader(f), maxLine)
	b, err := rd.ReadSlice('\n')
	switch {
	case err == nil:
		return append([]byte(nil), b[:len(b)-1]...), true, nil
	case errors.Is(err, io.EOF):
		return nil, false, nil
	case errors.Is(err, bufio.ErrBufferFull):
		return nil, false, errLongLine
	}
	return nil, false, err
}

// quickScan is what Open does: it does NOT read the chain. It checks (1) that the oldest file starts the chain (its first line is seq 1
// with a zero prev, or follows an anchor entry), and (2) that the last line of the newest file is in its canonical form (its own hash)
// and links to the line before it (its prev is that line's hash and its seq is one more). From the last line it takes the state the
// next append needs. The cost is a few KiB whatever the size of the folder. A flipped byte in the middle is for VerifyDir to find.
func quickScan(dir string) (*scan, error) {
	files, err := listFiles(dir)
	if err != nil {
		return nil, err
	}
	anchors, err := readAnchors(dir)
	if err != nil {
		return nil, err
	}
	sc := &scan{t: tail{hash: firstPrev}}
	if len(anchors) > 0 {
		sc.t.seq, sc.t.hash = anchors[len(anchors)-1].Seq, anchors[len(anchors)-1].Hash
	}
	if len(files) == 0 {
		return sc, nil
	}
	for _, f := range files { // the oldest file that has a line
		first, ok, err := readFirstLine(filepath.Join(dir, f.name))
		if errors.Is(err, errLongLine) {
			return nil, &LineError{File: f.name, Line: 1}
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		r, _, perr := parseLine(append(first, '\n'))
		if perr != nil || !startOK(r, anchors) {
			return nil, &LineError{File: f.name, Line: 1}
		}
		break
	}
	newest := len(files) - 1
	sc.t.file = files[newest].name
	for i := newest; i >= 0; i-- {
		name := files[i].name
		tl, err := readTail(filepath.Join(dir, name))
		if errors.Is(err, errLongLine) {
			return nil, &LineError{File: name}
		}
		if err != nil {
			return nil, err
		}
		if i == newest {
			sc.t.size, sc.t.torn = tl.validEnd, tl.size > tl.validEnd
		} else if tl.size > tl.validEnd {
			return nil, &LineError{File: name} // an unterminated line in a file that is not the newest
		}
		if tl.last == nil {
			continue
		}
		last, body, err := parseLine(tl.last)
		if err != nil {
			return nil, &LineError{File: name}
		}
		if !linkedBefore(dir, files, i, tl, last, anchors) {
			return nil, &LineError{File: name}
		}
		sc.t.seq, sc.t.hash = last.Seq, digest(body)
		if i == newest {
			sc.t.length = len(tl.last)
		}
		sc.count = 1
		return sc, nil
	}
	return sc, nil
}

// linkedBefore checks that the last line of files[i] follows the line before it: the one above it in the same file, else the last line
// of the nearest older file that has one, else (it is the first line of the log) the start rule.
func linkedBefore(dir string, files []dayFile, i int, tl tailLines, last Record, anchors []anchor) bool {
	follows := func(before []byte) bool {
		r, body, err := parseLine(before)
		return err == nil && last.Seq == r.Seq+1 && last.Prev == digest(body)
	}
	if tl.prev != nil {
		return follows(tl.prev)
	}
	for j := i - 1; j >= 0; j-- {
		older, err := readTail(filepath.Join(dir, files[j].name))
		if err != nil {
			return false
		}
		if older.last != nil {
			return follows(older.last)
		}
	}
	return startOK(last, anchors)
}

// Verify checks a log and returns the number of valid records before the first error. path is the folder (the whole chain, across day
// files, from the beginning or from an anchor entry: see VerifyDir) or one day file (only the links inside it). An error that names a
// line is a *LineError.
func Verify(path string) (int, error) {
	if path == "" {
		return 0, ErrNoAudit
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return VerifyDir(path)
	}
	unlock, err := lockDir(filepath.Dir(path))
	if err != nil {
		return 0, err
	}
	defer unlock()
	sc := &scan{t: tail{hash: firstPrev}, start: looseStart}
	err = sc.readFile(path, filepath.Base(path), true)
	return sc.count, err
}

// VerifyDir reads and checks EVERY line of the folder (the full chain check that Open does not do) and returns how many records are
// valid before the first error. It takes the folder lock. A last line without a newline in the newest file is a line that was never
// written and is not counted.
func VerifyDir(dir string) (int, error) {
	if dir == "" {
		return 0, ErrNoAudit
	}
	info, err := os.Stat(dir)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, ErrNoAudit
	}
	unlock, err := lockDir(dir)
	if err != nil {
		return 0, err
	}
	defer unlock()
	sc, err := scanDir(dir)
	if sc == nil {
		return 0, err
	}
	return sc.count, err
}

// lockDir takes the cross-process lock of the folder (osLock: LockFileEx on a file inside the folder on Windows, flock on the folder
// elsewhere). The folder ACL is the access control: no other account can open the lock file.
func lockDir(dir string) (func(), error) { return osLock(dir) }

// sanitize scrubs every free-text field again, so a caller that forgot cannot put a secret into the log. Outcome is checked by Append.
// The arguments of a REFUSED call are cut at maxRefusedArgsBytes: what a caller typed that was not valid must not fill the log.
func sanitize(r Record) Record {
	r.Verb = scrub.Clean(r.Verb, maxShortBytes)
	argsLimit := maxArgsBytes
	if r.Outcome == Refused {
		argsLimit = maxRefusedArgsBytes
	}
	r.Args = scrub.Clean(r.Args, argsLimit)
	r.From = scrub.Clean(r.From, maxShortBytes)
	r.To = scrub.Clean(r.To, maxShortBytes)
	r.CallerSID = scrub.Clean(r.CallerSID, maxShortBytes)
	r.ParentImage = scrub.Clean(r.ParentImage, maxShortBytes*2)
	r.Code = scrub.Clean(r.Code, maxShortBytes)
	r.Guard = scrub.Clean(r.Guard, maxGuardBytes)
	caps := make([]string, 0, len(r.Caps))
	for _, c := range r.Caps {
		caps = append(caps, scrub.Clean(c, maxShortBytes))
	}
	r.Caps = caps
	return r
}

// encode is the one form of a line: the record with its hash field set to the sha256 of the same record without it.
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
