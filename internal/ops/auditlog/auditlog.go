// Package auditlog is the append-only, hash-chained JSONL log of every "unravis ops" call (spec section 8, OPS-09).
//
// Layout. One folder (DefaultDir) holds one file per UTC day, ops-audit-YYYYMMDD.jsonl. Every line is a Record that carries the
// sha256 of the line before it ("prev"; 64 zeros for the very first line of all), also across files: the first line of a new day's file
// carries the last hash of the previous file, and "seq" goes on counting. The hash of a line is taken over the line without its newline,
// the scheme of internal/remote/audit.
//
// Retention. Day files older than 90 days are deleted, and while the folder holds more than 64 MiB the oldest file goes (the newest
// file is never deleted). Before a file is deleted its last (seq, hash) is written to ops-audit-anchor.json; Verify accepts a chain
// that starts either at the very beginning (seq 1, prev of zeros) or right after the anchor. So a deleted old file does not break
// the rest, and a chain whose start was cut off by hand (no anchor, or an anchor that does not match) is reported.
//
// What this is not: it is tamper-EVIDENT, not tamper-proof. Someone who is SYSTEM can rewrite the whole folder, with a new chain and
// a new anchor. The folder ACL keeps everyone else out.
package auditlog

import (
	"crypto/sha256"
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

// ErrChainBroken: a line is not what the chain says it must be. The error that carries the place is a *LineError, which matches it.
var ErrChainBroken = errors.New("ops audit chain is broken")

// ErrFull: the folder is at its size cap and nothing older can be deleted. The call must fail: nothing is answered without a line.
var ErrFull = errors.New("ops audit folder is full")

// ErrNoAudit: there is no log to write to.
var ErrNoAudit = errors.New("ops audit log is unavailable")

// Outcomes of a call.
const (
	OK      = "ok"
	Refused = "refused"
	Partial = "partial"
	Failed  = "failed"
)

const (
	filePrefix = "ops-audit-"
	fileSuffix = ".jsonl"
	anchorName = "ops-audit-anchor.json"
	lockName   = "ops-audit.lock" // names the cross-process lock only; no file of this name is made on Windows

	// maxLine bounds one line; a longer one is a broken chain, not a reason to read without limit.
	maxLine = 64 << 10

	maxArgsBytes  = 4000
	maxGuardBytes = 512
	maxShortBytes = 256
)

// These are variables only so that a test can change them. No environment variable and no flag reaches them.
var (
	defaultDir          = platformDefaultDir
	retentionDays       = 90
	maxDirBytes   int64 = 64 << 20
	now                 = time.Now
	writeLine           = func(f *os.File, b []byte) (int, error) { return f.Write(b) }
	syncFile            = func(f *os.File) error { return f.Sync() }
)

// DefaultDir is where the log lives: %ProgramData%\Unravis\ops-audit on Windows (from the system, not from an environment variable).
func DefaultDir() string { return defaultDir() }

var firstPrev = strings.Repeat("0", sha256.Size*2)

// Record is one line of the log. The caller fills everything except Seq, Time, Prev and Hash. Text fields are scrubbed again by Append.
type Record struct {
	Seq         int      `json:"seq"`
	Time        string   `json:"time"` // UTC, RFC 3339; set by Append
	Verb        string   `json:"verb"`
	Args        string   `json:"args"` // scrubbed
	From        string   `json:"from"`
	To          string   `json:"to"`
	CallerSID   string   `json:"callerSid"`
	ParentImage string   `json:"parentImage"`
	Rows        int      `json:"rows"`
	BytesOut    int64    `json:"bytesOut"`
	BytesRead   int64    `json:"bytesRead"`
	Caps        []string `json:"caps"`
	Outcome     string   `json:"outcome"` // ok, refused, partial or failed
	Code        string   `json:"code"`
	DurationMs  int64    `json:"durationMs"`
	Guard       string   `json:"guard"` // the Report summarised in fixed words
	Prev        string   `json:"prev"`
	Hash        string   `json:"hash,omitempty"`
}

// LineError names the first line that does not fit the chain. Lines are numbered from one inside File.
type LineError struct {
	File string
	Line int
}

func (e *LineError) Error() string {
	return fmt.Sprintf("invalid ops audit record at line %d of %s", e.Line, e.File)
}

// Is makes errors.Is(err, ErrChainBroken) true.
func (e *LineError) Is(target error) bool { return target == ErrChainBroken }

// tail is what the next append needs to know, and where the last scan stopped.
type tail struct {
	file   string // newest file ("" when there is none)
	size   int64  // its size at the end of the last line
	length int    // length of its last line with the newline (0 when it has none)
	seq    int
	hash   string
}

// Log is safe for concurrent use inside a process, and, through the folder lock, between processes.
type Log struct {
	dir  string
	mu   sync.Mutex
	tail tail
}

// Open makes the folder (with the protected ACL, see secureDir) and checks the whole existing chain. A broken chain is
// ErrChainBroken (a *LineError says where). No line is written.
func Open(dir string) (*Log, error) {
	if dir == "" {
		return nil, ErrNoAudit
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := secureDir(dir); err != nil {
		return nil, err
	}
	// The lock must be one machine-wide mutex, not one per sign-in session: Salt runs as SYSTEM in session 0 while an administrator may
	// run the reader in another. internal/sealedfile does that for paths under its shared root, so this folder becomes the root. The
	// "unravis ops" process uses no other shared folder.
	sealedfile.SetSharedRoot(dir)
	unlock, err := lockDir(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	sc, err := scanDir(dir)
	if err != nil {
		return nil, err
	}
	return &Log{dir: dir, tail: sc.t}, nil
}

// Append writes one line and syncs it. It takes the cross-process lock, re-reads the chain when another process (or another Log) wrote
// since the last append, rotates to today's file, applies the retention rules, and on any failure removes its own partial bytes and
// returns the error. The caller must treat an error as "the call fails": nothing is answered without a line.
func (l *Log) Append(r Record) error {
	if l == nil || l.dir == "" {
		return ErrNoAudit
	}
	switch r.Outcome {
	case OK, Refused, Partial, Failed:
	default:
		return errors.New("ops audit: unknown outcome")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	unlock, err := lockDir(l.dir)
	if err != nil {
		return err
	}
	defer unlock()

	files, err := l.refresh()
	if err != nil {
		return err
	}
	day := now().UTC()
	name := filePrefix + day.Format("20060102") + fileSuffix
	if n := len(files); n > 0 && files[n-1].name > name {
		name = files[n-1].name // the clock went back: keep writing to the newest file, never to an older name
	}
	created := len(files) == 0 || files[len(files)-1].name != name

	r = sanitize(r)
	r.Seq, r.Prev, r.Time = l.tail.seq+1, l.tail.hash, day.Format(time.RFC3339)
	line, err := encode(r)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	files, pruneErr := l.prune(files, day, int64(len(line)))
	if dirSize(files)+int64(len(line)) > maxDirBytes {
		return errors.Join(ErrFull, pruneErr)
	}

	f, err := os.OpenFile(filepath.Join(l.dir, name), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // closing after the work is done
	var want int64
	if !created {
		want = l.tail.size
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrNoAudit
	}
	if info.Size() != want {
		return fmt.Errorf("%w: %s changed while it was locked", ErrChainBroken, name)
	}
	if _, err = f.Seek(0, io.SeekEnd); err == nil {
		if _, err = writeLine(f, line); err == nil {
			err = syncFile(f)
		}
	}
	if err != nil {
		// Remove only the bytes of this unsuccessful append.
		rollback := f.Truncate(want)
		if rollback == nil {
			rollback = f.Sync()
		}
		if created && rollback == nil {
			_ = f.Close()
			_ = os.Remove(filepath.Join(l.dir, name))
		}
		return errors.Join(err, rollback)
	}
	l.tail = tail{file: name, size: want + int64(len(line)), length: len(line), seq: r.Seq, hash: digest(line[:len(line)-1])}
	return nil
}

// refresh returns the day files, after making sure l.tail is what is on disk (re-scanning the whole chain if it is not).
func (l *Log) refresh() ([]dayFile, error) {
	files, err := listFiles(l.dir)
	if err != nil {
		return nil, err
	}
	if l.tailMatches(files) {
		return files, nil
	}
	sc, err := scanDir(l.dir)
	if err != nil {
		return nil, err
	}
	if sc.t.seq < l.tail.seq {
		return nil, fmt.Errorf("%w: the log was shortened", ErrChainBroken)
	}
	l.tail = sc.t
	return listFiles(l.dir)
}

// tailMatches is true when the newest file is the one this Log wrote last, has the size it left, and still ends in the line it wrote.
func (l *Log) tailMatches(files []dayFile) bool {
	t := l.tail
	if len(files) == 0 {
		return t.file == ""
	}
	last := files[len(files)-1]
	if last.name != t.file || last.size != t.size {
		return false
	}
	if t.length == 0 {
		return true
	}
	f, err := os.Open(filepath.Join(l.dir, last.name)) //nolint:gosec // fixed folder
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read-only handle
	buf := make([]byte, t.length)
	if _, err := f.ReadAt(buf, t.size-int64(t.length)); err != nil {
		return false
	}
	return buf[len(buf)-1] == '\n' && digest(buf[:len(buf)-1]) == t.hash
}

func dirSize(files []dayFile) int64 {
	var n int64
	for _, f := range files {
		n += f.size
	}
	return n
}

// prune deletes day files older than the retention, then the oldest files while the folder would be over its size cap with the new
// line. The newest file is never deleted. Each deletion first stores the file's last (seq, hash) in the anchor. It returns the files
// that are left. A file that cannot be deleted stays (this is housekeeping; the size check after it decides whether the append goes
// on) and its error is returned too.
func (l *Log) prune(files []dayFile, today time.Time, add int64) ([]dayFile, error) {
	cutoff := today.AddDate(0, 0, -retentionDays).Format("20060102")
	for len(files) > 1 {
		day, _ := dayOf(files[0].name) // files holds only valid names
		if day >= cutoff && dirSize(files)+add <= maxDirBytes {
			break
		}
		if err := removeOldest(l.dir, files[0]); err != nil {
			return files, err
		}
		files = files[1:]
	}
	return files, nil
}
