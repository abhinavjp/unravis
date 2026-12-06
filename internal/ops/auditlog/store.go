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

// anchor says where the oldest remaining file starts: right after this record of a file that was deleted.
type anchor struct {
	Seq  int    `json:"seq"`
	Hash string `json:"hash"`
}

func readAnchor(dir string) (*anchor, error) {
	f, err := os.Open(filepath.Join(dir, anchorName)) //nolint:gosec // fixed name in the fixed folder
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	body, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return nil, err
	}
	var a anchor
	if json.Unmarshal(body, &a) != nil || a.Seq < 1 || len(a.Hash) != sha256.Size*2 {
		return nil, &LineError{File: anchorName, Line: 1}
	}
	return &a, nil
}

func writeAnchor(dir string, a anchor) error {
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sealedfile.WriteAtomic(filepath.Join(dir, anchorName), "ops-audit-anchor-*.tmp", body)
}

// removeOldest deletes a day file after storing the position of its last line in the anchor. The order matters: a crash between the two
// leaves an anchor that is ahead of a file that still exists, which Verify accepts (it may start at the beginning or at the anchor).
func removeOldest(dir string, f dayFile) error {
	path := filepath.Join(dir, f.name)
	sc := &scan{start: looseStart}
	if err := sc.readFile(path, f.name); err != nil {
		return err
	}
	if sc.count > 0 {
		if err := writeAnchor(dir, anchor{Seq: sc.t.seq, Hash: sc.t.hash}); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

// scan walks lines and keeps the chain state.
type scan struct {
	t     tail
	count int                 // lines accepted
	start func(r Record) bool // says whether r may be the very first line of what is scanned
}

func looseStart(r Record) bool { return r.Seq >= 1 && len(r.Prev) == sha256.Size*2 }

// scanDir reads the whole chain of the folder.
func scanDir(dir string) (*scan, error) {
	files, err := listFiles(dir)
	if err != nil {
		return nil, err
	}
	anch, err := readAnchor(dir)
	if err != nil {
		return nil, err
	}
	sc := &scan{t: tail{hash: firstPrev}}
	sc.start = func(r Record) bool {
		if r.Seq == 1 && r.Prev == firstPrev {
			return true
		}
		return anch != nil && r.Seq == anch.Seq+1 && r.Prev == anch.Hash
	}
	for _, f := range files {
		if err := sc.readFile(filepath.Join(dir, f.name), f.name); err != nil {
			return sc, err
		}
	}
	if sc.count == 0 && anch != nil {
		// Every line was deleted by retention except none: the next line follows the anchor.
		sc.t.seq, sc.t.hash = anch.Seq, anch.Hash
	}
	return sc, nil
}

// readFile checks every line of one file against the chain state and advances it. The first error is a *LineError naming the line.
func (sc *scan) readFile(path, name string) error {
	f, err := os.Open(path) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // read-only handle
	sc.t.file, sc.t.size, sc.t.length = name, 0, 0
	rd := bufio.NewReaderSize(f, maxLine)
	for ln := 1; ; ln++ {
		line, err := rd.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
				return &LineError{File: name, Line: ln} // a last line with no newline, or a line that is far too long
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

// Verify checks a log and returns the number of valid records before the first error. path is the folder (the whole chain, across day
// files, from the beginning or the anchor) or one day file (only the links inside it). An error that names a line is a *LineError.
func Verify(path string) (int, error) {
	if path == "" {
		return 0, ErrNoAudit
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		unlock, err := lockDir(path)
		if err != nil {
			return 0, err
		}
		defer unlock()
		sc, err := scanDir(path)
		if sc == nil {
			return 0, err
		}
		return sc.count, err
	}
	unlock, err := lockDir(filepath.Dir(path))
	if err != nil {
		return 0, err
	}
	defer unlock()
	sc := &scan{t: tail{hash: firstPrev}, start: looseStart}
	err = sc.readFile(path, filepath.Base(path))
	return sc.count, err
}

// lockDir takes the cross-process lock of the folder: the named mutex of internal/sealedfile (Windows) and, where the platform has it,
// an advisory lock on the folder itself. The release must run on the goroutine that took it.
func lockDir(dir string) (func(), error) {
	unlock, err := sealedfile.Lock(filepath.Join(dir, lockName))
	if err != nil {
		return nil, err
	}
	unlockOS, err := osLock(dir)
	if err != nil {
		unlock()
		return nil, err
	}
	return func() { unlockOS(); unlock() }, nil
}

// sanitize scrubs every free-text field again, so a caller that forgot cannot put a secret into the log. Outcome is checked by Append.
func sanitize(r Record) Record {
	r.Verb = scrub.Clean(r.Verb, maxShortBytes)
	r.Args = scrub.Clean(r.Args, maxArgsBytes)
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
