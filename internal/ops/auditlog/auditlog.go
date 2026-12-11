// Package auditlog is the append-only, hash-chained JSONL log of every "unravis ops" call (spec section 8, OPS-09).
//
// Layout. One folder (DefaultDir) holds one file per UTC day, ops-audit-YYYYMMDD.jsonl. Every line is a Record that carries the
// sha256 of the line before it ("prev"; 64 zeros for the very first line of all), also across files: the first line of a new day's file
// carries the last hash of the previous file, and "seq" goes on counting. The hash of a line is taken over the line without its newline,
// the scheme of internal/remote/audit.
//
// Retention. Day files older than 90 days are deleted, and while the folder holds more than 64 MiB the oldest file goes. The newest
// file is deleted only when the append that is running starts a NEW day file (so a single full file cannot block the log for good; a
// full file of the same day still refuses, ErrFull). Before a file is deleted its last (seq, hash) is APPENDED (and flushed) to the list
// in ops-audit-anchor.json (the last 64 entries), and only then is the file removed. The oldest remaining file is accepted when its first
// line is seq 1 with a zero prev, or when its prev is the hash of ANY anchor entry whose seq is the first line's seq minus one. An
// anchor entry is never taken away because its file is still there, so a delete that fails (antivirus, backup) or a crash between the
// two steps leaves a log that still opens and verifies. A chain whose start was cut off by hand (no matching anchor entry) is reported.
// A prune stops at the first delete that fails.
//
// Cost. Open does NOT read the whole chain. It checks the oldest file's first line against the start rule and the newest file's last
// line against its own hash and its prev link (a few KiB, whatever the size of the folder). VerifyDir (and Verify of a folder) is the
// full check of every line; run it when the whole chain must be proven, not on every call.
//
// A last line that has no terminating newline is a crash in the middle of an append: it is treated as never written. Open reports it in
// Log.Warning, Verify does not count it, and the next Append cuts the file back to the last complete line. A bad line in the middle, or
// a complete line that is wrong, is still a *LineError.
//
// Locking. The cross-process lock is a LockFileEx on ops-audit.lock inside the folder (Windows; a queued request, 5 s of waiting, then ErrLocked), and
// flock on the folder elsewhere. The folder ACL is the access control: no other account can open the lock file. The log does not use a
// named object in the Global namespace and never calls sealedfile.SetSharedRoot.
//
// The folder (Windows). The log folder is a place a low-privilege user may try to prepare first (BUILTIN\Users can add a folder under
// C:\ProgramData\Unravis). Open therefore (a) refuses a reparse point (junction or link) in any element of the path, (b) creates a new
// folder in ONE call (CreateDirectory with a protected DACL: SYSTEM, Administrators and the creating user, inherited by the files; no
// moment with a default ACL), (c) never changes the ACL of a folder that already exists: it checks that the owner is SYSTEM,
// Administrators or this user and that no other account may write, delete or append, and refuses with ErrUnsafeDir (and an Action:
// an administrator deletes the folder) if not. The installer should create the folder. A parent that another account owns could still
// be swapped for a link between the check and the use; the ACL check of the folder itself is what keeps the answer honest.
//
// What this is not: it is tamper-EVIDENT, not tamper-proof, and it does not detect everything. Someone who is SYSTEM can rewrite the
// whole folder, with a new chain and a new anchor. DELETING THE LAST LINES, or the newest file, is NOT detected by a one-shot reader:
// the chain only proves that what remains is intact (a verifier that never saw the later lines cannot know they existed). A second
// copy of the newest (seq, hash) outside the folder would close that; it is a follow-up. The folder ACL keeps everyone else out.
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
)

// ErrChainBroken: a line is not what the chain says it must be. The error that carries the place is a *LineError, which matches it.
var ErrChainBroken = errors.New("ops audit chain is broken")

// ErrFull: the folder is at its size cap and nothing older can be deleted. The call must fail: nothing is answered without a line.
var ErrFull = errors.New("ops audit folder is full")

// ErrNoAudit: there is no log to write to (OpenExisting: the folder, or the chain in it, does not exist).
var ErrNoAudit = errors.New("ops audit log is unavailable")

// ErrLocked: another process kept the folder lock for the whole wait.
var ErrLocked = errors.New("ops audit log is locked by another process")

// ErrUnsafeDir: the folder is not one this program may write to (a link in the path, another owner, or a DACL that lets another
// account write). The error that carries the reason is an *UnsafeDirError, which matches it.
var ErrUnsafeDir = errors.New("ops audit folder is not safe to use")

// UnsafeDirAction is what an administrator does about an ErrUnsafeDir.
const UnsafeDirAction = "An administrator must delete the ops audit folder (C:\\ProgramData\\Unravis\\ops-audit) and run the command again, or let the installer create it."

// UnsafeDirError says, in fixed words, why a folder was refused. Reason never holds a path, a name or a SID.
type UnsafeDirError struct{ Reason string }

func (e *UnsafeDirError) Error() string {
	return "the ops audit folder is not safe to use: " + e.Reason
}

// Is makes errors.Is(err, ErrUnsafeDir) true.
func (e *UnsafeDirError) Is(target error) bool { return target == ErrUnsafeDir }

// Action tells what an administrator must do.
func (e *UnsafeDirError) Action() string { return UnsafeDirAction }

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
	lockName   = "ops-audit.lock" // the file of the cross-process lock (Windows); it is not a day file

	// maxLine bounds one line; a longer one is a broken chain, not a reason to read without limit.
	maxLine = 64 << 10

	maxArgsBytes = 4000
	// maxRefusedArgsBytes bounds the arguments stored for a REFUSED call: raw text that was not valid must not fill the log.
	maxRefusedArgsBytes = 256
	maxGuardBytes       = 512
	maxShortBytes       = 256

	// anchorMax is how many entries the anchor list keeps.
	anchorMax = 64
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

// CheckDir says whether dir is a safe audit folder (owner, access list, not a link), without opening or creating anything. A reader of the
// log that does not go through Open uses it first (BL-1022).
func CheckDir(dir string) error { return checkDir(dir) }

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

// LineError names the first line that does not fit the chain. Lines are numbered from one inside File; Line is 0 when only the end of
// the file was read (Open) and the line cannot be counted.
type LineError struct {
	File string
	Line int
}

func (e *LineError) Error() string {
	if e.Line == 0 {
		return fmt.Sprintf("invalid ops audit record near the end of %s", e.File)
	}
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
	torn   bool // the file has bytes after its last complete line (a crash in the middle of an append)
}

// Log is safe for concurrent use inside a process, and, through the folder lock, between processes.
type Log struct {
	dir  string
	mu   sync.Mutex
	tail tail
	// Warning is set by Open when it found something that is not an error: the newest file ended in a line that was never completed
	// (a crash in the middle of an append). That line is ignored and the next Append removes it. Fixed words, "" when all is well.
	Warning string
}

// tornWarning is the fixed text of Log.Warning.
const tornWarning = "the newest file ended in an incomplete line (a crash while it was written); it is ignored and the next append removes it"

// Open makes the folder when it does not exist (one call, with the protected ACL, see ensureDir), refuses a folder that is not safe
// (ErrUnsafeDir), and does the cheap check of the chain: the first line of the oldest file against the start rule and the last line of
// the newest file against its hash and its prev link. It does not read the rest (VerifyDir does). A broken chain is ErrChainBroken (a
// *LineError says where). No line is written.
func Open(dir string) (*Log, error) {
	if dir == "" {
		return nil, ErrNoAudit
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	return openLog(dir)
}

// OpenExisting opens a log that already exists and never creates anything: it returns ErrNoAudit when the folder is absent or holds no
// log yet (no day file and no anchor). A refused call uses it for its best-effort line, so a call that is going to read nothing does
// not make the folder. A folder that is there but not safe is ErrUnsafeDir.
func OpenExisting(dir string) (*Log, error) {
	if dir == "" {
		return nil, ErrNoAudit
	}
	if err := checkDir(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoAudit
		}
		return nil, err
	}
	l, err := openLog(dir)
	if err != nil {
		return nil, err
	}
	if l.tail.file == "" && l.tail.seq == 0 {
		return nil, ErrNoAudit
	}
	return l, nil
}

func openLog(dir string) (*Log, error) {
	unlock, err := lockDir(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	sc, err := quickScan(dir)
	if err != nil {
		return nil, err
	}
	l := &Log{dir: dir, tail: sc.t}
	if sc.t.torn {
		l.Warning = tornWarning
	}
	return l, nil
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
	if l.tail.torn {
		// A crash in the middle of an earlier append left bytes after the last complete line. They were never a record: cut them off,
		// under the lock, before anything else is written (also before a rotation, so no older file ends in a torn line).
		if err := truncateTo(filepath.Join(l.dir, l.tail.file), l.tail.size); err != nil {
			return err
		}
		l.tail.torn = false
		if files, err = listFiles(l.dir); err != nil {
			return err
		}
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

	files, pruneErr := l.prune(files, day, int64(len(line)), created)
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
			_ = os.Remove(filepath.Join(l.dir, name)) //nolint:gosec,nolintlint // version-dependent (gosec 2.2x raises it, older does not); G703: name comes from the audit folder listing of this reader, not from a caller
		}
		return errors.Join(err, rollback)
	}
	l.tail = tail{file: name, size: want + int64(len(line)), length: len(line), seq: r.Seq, hash: digest(line[:len(line)-1])}
	return nil
}

// refresh returns the day files, after making sure l.tail is what is on disk (re-reading the end of the chain if it is not).
func (l *Log) refresh() ([]dayFile, error) {
	files, err := listFiles(l.dir)
	if err != nil {
		return nil, err
	}
	if l.tailMatches(files) {
		return files, nil
	}
	sc, err := quickScan(l.dir)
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
	f, err := os.Open(filepath.Join(l.dir, last.name)) //nolint:gosec,nolintlint // version-dependent; fixed folder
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

// truncateTo cuts a file back to size bytes and flushes it.
func truncateTo(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0o600) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return err
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// prune deletes day files older than the retention, then the oldest files while the folder would be over its size cap with the new
// line. The newest file is kept, unless rotating is true: the append is about to start a NEW day file, so the old newest is no longer
// the one the log writes to and may go too (without this a single full file would block the log for good). Each deletion first stores the
// file's last (seq, hash) in the anchor list (see removeOldest). It returns the files that are left. It STOPS at the first file that
// cannot be deleted (housekeeping; the size check after it decides whether the append goes on) and returns that error: it never goes
// on to newer files, which would leave a hole in the chain.
func (l *Log) prune(files []dayFile, today time.Time, add int64, rotating bool) ([]dayFile, error) {
	cutoff := today.AddDate(0, 0, -retentionDays).Format("20060102")
	keep := 1
	if rotating {
		keep = 0
	}
	for len(files) > keep {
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
