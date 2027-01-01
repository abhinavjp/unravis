package blackbox

import (
	"archive/zip"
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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// B8 (bundle part): one zip for one question, "what happened on this server in the last N hours". It holds the hourly
// recordings of the window, the settings (written again from the checked settings, so unknown keys are dropped; they hold no password, those live in sealed files elsewhere),
// the newest server facts, the recorder's own manifest and a list of every file with its SHA-256. A second copy of that
// list, with the SHA-256 of the zip itself, is written NEXT to the zip, so a zip that was cut or changed in transit is
// told apart from a good one.
//
// It also holds the end of the SQL Server ERRORLOG and of the Redis and MongoDB logs, reduced to times, fixed words and numbers
// (bundle_logs.go). The recorder can make a small one by itself on a trigger (autosnapshot.go).
//
// From the SQL service's folder it takes only the hourly numbers and check states, line by line through the strict reader
// (bundle_sql.go). Its query text files, status, state and login are never read.

// bundleMaxBytes is the unpacked size of one bundle (a variable so a test can lower it).
var bundleMaxBytes int64 = 500 << 20

const (
	bundleMinSince = time.Minute
	bundleMaxSince = 7 * 24 * time.Hour
	bundleDefault  = 2 * time.Hour
)

var bundleOutRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// BundleOptions are the choices of one bundle. Zero values are the defaults.
type BundleOptions struct {
	Since time.Duration // how far back; 0 means two hours
	Out   string        // file name without folder and without .zip; "" means <name>-bundle-<UTC time>
	Disk  DiskSpace

	// The rest is for the bundle the recorder makes by itself (autosnapshot.go); a person's bundle leaves it empty.
	Triggers        []AutoTrigger   // what set it off, written into the file list
	MaxBytes        int64           // unpacked size limit when lower than the usual one; 0 means the usual one
	KeepFreePercent float64         // refuse when the bundle could leave less than this free on the drive; 0 means only that it must fit
	BytesPerSecond  int64           // read no faster than this, so the work never competes with the recording; 0 means no limit
	Stop            <-chan struct{} // closed: give up and leave nothing behind
}

// errBundleStopped ends a bundle whose Stop channel was closed.
var errBundleStopped = errors.New("bundle stopped")

// bundleReader applies Stop and BytesPerSecond to a file being copied.
type bundleReader struct {
	src io.Reader
	o   *BundleOptions
}

func (r bundleReader) Read(p []byte) (int, error) {
	select {
	case <-r.o.Stop: // a nil channel is never ready
		return 0, errBundleStopped
	default:
	}
	n, err := r.src.Read(p)
	if r.o.BytesPerSecond > 0 && n > 0 {
		t := time.NewTimer(time.Duration(float64(n) / float64(r.o.BytesPerSecond) * float64(time.Second)))
		defer t.Stop()
		select {
		case <-r.o.Stop:
			return 0, errBundleStopped
		case <-t.C:
		}
	}
	return n, err
}

// BundleEntry is one file of the bundle.
type BundleEntry struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// BundleManifest lists the bundle. The copy inside the zip cannot hold the zip's own hash; the one beside it does.
type BundleManifest struct {
	Version int           `json:"version"`
	Name    string        `json:"name"` // the Blackbox name
	Created time.Time     `json:"created"`
	From    time.Time     `json:"from"`
	To      time.Time     `json:"to"`
	Files   []BundleEntry `json:"files"`
	// Triggers is set only on a bundle the recorder made by itself, and says what set it off (autosnapshot.go). Only a bundle
	// that has it is ever removed by the recorder.
	Triggers []AutoTrigger `json:"triggers,omitempty"`
	// Logs says what was read of each server log, and why not for the ones that were not.
	Logs      []BundleLog `json:"logs,omitempty"`
	Notes     []string    `json:"notes,omitempty"`
	ZipSHA256 string      `json:"zipSha256,omitempty"`
	ZipBytes  int64       `json:"zipBytes,omitempty"`
}

// BundleResult is a finished bundle.
type BundleResult struct {
	Path         string
	ManifestPath string
	Files        int
	Bytes        int64 // unpacked
	ZipBytes     int64
	SHA256       string // of the zip
	From, To     time.Time
	Notes        []string
	Logs         []BundleLog
}

// ParseBundleSince reads "2h", "90m", "1d" style windows. Whole days are accepted for convenience.
func ParseBundleSince(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return bundleDefault, nil
	}
	var d time.Duration
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || n < 1 || n > 7 { // checked before the multiplication, which would overflow for huge counts
			return 0, errors.New("--since must look like 90m, 2h or 1d")
		}
		d = time.Duration(n) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(s); err != nil {
			return 0, errors.New("--since must look like 90m, 2h or 1d")
		}
	}
	if d < bundleMinSince || d > bundleMaxSince {
		return 0, errors.New("--since must be between 1 minute and 7 days")
	}
	return d, nil
}

func bundleErr(reason SnapshotReason, msg string, cause error) error {
	return &SnapshotError{Reason: reason, Message: msg, Cause: cause}
}

// lastFacts finds the newest "facts" block in the recording files (newest file first, last line first).
func lastFacts(dir string, names []string) (json.RawMessage, bool) {
	for i := len(names) - 1; i >= 0; i-- {
		f, err := os.Open(filepath.Join(dir, names[i])) //nolint:gosec // a recording file chosen by name rules
		if err != nil {
			continue
		}
		var found json.RawMessage
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
		for sc.Scan() {
			line := sc.Bytes()
			if !bytes.Contains(line, []byte(`"facts":`)) {
				continue
			}
			var s struct {
				Facts json.RawMessage `json:"facts"`
			}
			if json.Unmarshal(line, &s) == nil && len(s.Facts) > 2 {
				found = append(json.RawMessage(nil), s.Facts...)
			}
		}
		scanErr := sc.Err()
		_ = f.Close()
		if found != nil {
			return found, true
		}
		if scanErr != nil {
			return nil, false // a line too long to read: say nothing rather than hand back an older block as the newest
		}
	}
	return nil, false
}

var errSnapshotsLink = errors.New("the snapshots folder is a link")

// makeSnapshotsDir makes the snapshots folder when it is missing and refuses one that is a link.
func makeSnapshotsDir(folder string) (string, error) {
	base := filepath.Join(folder, SnapshotsDir)
	if fi, err := os.Lstat(base); err == nil && fi.Mode().Type() != os.ModeDir {
		return "", errSnapshotsLink
	}
	if err := os.MkdirAll(base, 0o750); err != nil {
		return "", err
	}
	if fi, err := os.Lstat(base); err != nil || fi.Mode().Type() != os.ModeDir {
		return "", errSnapshotsLink
	}
	return base, nil
}

// MakeBundle writes <folder>\snapshots\<out>.zip and <out>.manifest.json. Nothing is left behind on failure.
func MakeBundle(cfg Config, now time.Time, o BundleOptions) (res BundleResult, err error) {
	now = now.UTC()
	if o.Since == 0 {
		o.Since = bundleDefault
	}
	if o.Since < bundleMinSince || o.Since > bundleMaxSince {
		return res, bundleErr(SnapOther, "--since must be between 1 minute and 7 days.", nil)
	}
	if o.Disk == nil {
		o.Disk = OSDisk{}
	}
	maxBytes := bundleMaxBytes
	if o.MaxBytes > 0 {
		maxBytes = min(maxBytes, o.MaxBytes)
	}
	out := o.Out
	if out == "" {
		stamp := "-bundle-" + now.Format("2006-01-02-1504")
		out = CutText(cfg.Name, 63-len(stamp)) + stamp
	}
	if !bundleOutRe.MatchString(out) || strings.HasSuffix(strings.ToLower(out), ".zip") || strings.Contains(out, "..") || reservedDeviceBase(out) {
		return res, bundleErr(SnapOther, "--out must be a plain name (letters, digits, dot, dash, underscore), without a folder and without .zip.", nil)
	}
	from := now.Add(-o.Since)
	ents, rerr := os.ReadDir(cfg.Folder)
	if rerr != nil {
		return res, bundleErr(SnapOther, "The recordings folder cannot be read.", rerr)
	}
	var names []string
	var total int64
	sizes := map[string]int64{}
	for _, e := range ents {
		h, ok := HourOfName(e.Name())
		if !ok || e.IsDir() || !e.Type().IsRegular() {
			continue
		}
		if !h.Add(time.Hour).After(from) || h.After(now) {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		names = append(names, e.Name())
		sizes[e.Name()] = info.Size()
		total += info.Size()
	}
	sort.Strings(names)
	recordingBytes := total
	sqlNames, sqlBytes, sqlNote := bundleSQLFiles(cfg.Folder, from, now)
	if recordingBytes+sqlBytes <= maxBytes {
		total += sqlBytes
	} else {
		sqlNames, sqlNote = nil, "SQL service files left out: with them the bundle would be too big; use a shorter --since"
	}
	if len(names) == 0 {
		return res, bundleErr(SnapNoRecordings, "There are no recordings in that window.", nil)
	}
	if total > maxBytes {
		return res, bundleErr(SnapTooBig, fmt.Sprintf("That window holds %s of recordings, more than one bundle may hold (%s). Use a shorter --since.", mb(nonNeg(total)), mb(nonNeg(maxBytes))), nil)
	}
	info, derr := o.Disk.Free(cfg.Folder)
	if o.KeepFreePercent > 0 {
		// The recorder's own bundle must never make a short drive worse: an unknown amount of space is not enough space. The
		// copies are packed, so counting them unpacked errs on the safe side.
		if derr != nil || info.Total == 0 {
			return res, bundleErr(SnapNoReading, "The free space of the drive could not be read, so nothing was written.", nil)
		}
		if info.Free < nonNeg(total) || (DiskInfo{Free: info.Free - nonNeg(total), Total: info.Total}).FreePercent() < o.KeepFreePercent {
			return res, bundleErr(SnapDriveFull, "The drive is short of space, so nothing was written.", nil)
		}
	}
	if derr == nil && nonNeg(total) > info.Free {
		return res, bundleErr(SnapDriveFull, fmt.Sprintf("The drive is full: %s needed, %s free. Free space, then bundle again.", mb(nonNeg(total)), mb(info.Free)), nil)
	}

	base, derr := makeSnapshotsDir(cfg.Folder)
	if errors.Is(derr, errSnapshotsLink) {
		return res, bundleErr(SnapOther, "The snapshots folder is a link, not a folder. Nothing was written.", nil)
	} else if derr != nil {
		return res, classifySnapErr(derr, total)
	}
	// Claim both names at once, exclusively: a second bundle, a leftover file or a planted link is never overwritten or
	// followed. Only the files this run made are removed on failure.
	var zf, mf *os.File
	var zipPath, manPath string
	for i := 1; ; i++ {
		final := out
		if i > 1 {
			final = fmt.Sprintf("%s-%d", out, i)
		}
		zipPath, manPath = filepath.Join(base, final+".zip"), filepath.Join(base, final+".manifest.json")
		z, zerr := os.OpenFile(zipPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) //nolint:gosec // inside the recordings folder
		if zerr != nil {
			if errors.Is(zerr, os.ErrExist) && i < 1000 {
				continue
			}
			return res, classifySnapErr(zerr, total)
		}
		m, merr := os.OpenFile(manPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644) //nolint:gosec // inside the recordings folder
		if merr != nil {
			_ = z.Close()
			_ = os.Remove(zipPath)
			if errors.Is(merr, os.ErrExist) && i < 1000 {
				continue
			}
			return res, classifySnapErr(merr, total)
		}
		zf, mf = z, m
		break
	}
	done := false
	defer func() {
		if !done {
			_ = zf.Close()
			_ = mf.Close()
			_ = os.Remove(zipPath)
			_ = os.Remove(manPath)
		}
	}()
	zw := zip.NewWriter(zf)
	// The files are whole hours, so the real coverage starts at the first included hour, up to 59 minutes before the
	// requested start.
	firstHour, _ := HourOfName(names[0])
	man := BundleManifest{Version: 1, Name: cfg.Name, Created: now.Truncate(time.Second), From: firstHour, To: now.Truncate(time.Second), Triggers: o.Triggers}
	add := func(name string, src io.Reader) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(bundleReader{src, &o}, maxBytes-res.Bytes+1))
		if err != nil {
			return err
		}
		if res.Bytes+n > maxBytes {
			return errBundleTooBig // a file grew while it was copied
		}
		man.Files = append(man.Files, BundleEntry{Name: name, Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))})
		res.Bytes += n
		return nil
	}
	fail := func(err error) (BundleResult, error) {
		_ = zw.Close()
		if errors.Is(err, errBundleStopped) {
			return res, bundleErr(SnapStopped, "The bundle was stopped before it was finished. Nothing was left behind.", nil)
		}
		if errors.Is(err, errBundleTooBig) {
			return res, bundleErr(SnapTooBig, "The recordings grew past the size one bundle may hold while it was written. Use a shorter --since.", nil)
		}
		return res, classifySnapErr(err, total)
	}
	for _, n := range names {
		f, err := os.Open(filepath.Join(cfg.Folder, n)) //nolint:gosec // a recording file chosen by name rules
		if err != nil {
			return fail(&openErr{err})
		}
		err = add("recordings/"+n, f)
		_ = f.Close()
		if err != nil {
			return fail(err)
		}
	}
	if b, merr := cfg.Marshal(); merr == nil {
		if err := add("blackbox.json", strings.NewReader(string(b))); err != nil {
			return fail(err)
		}
	}
	if raw, rerr := os.ReadFile(filepath.Join(cfg.Folder, ManifestName)); rerr == nil && len(raw) < 4<<20 {
		raw = withProgress(raw, cfg.Folder)
		if err := add("recorder-manifest.json", strings.NewReader(string(raw))); err != nil {
			return fail(err)
		}
	} else {
		man.Notes = append(man.Notes, "the recorder's manifest.json was not readable")
	}
	if facts, ok := lastFacts(cfg.Folder, names); ok {
		if err := add("facts.json", strings.NewReader(string(facts))); err != nil {
			return fail(err)
		}
	} else {
		man.Notes = append(man.Notes, "no server facts in this window (they are written once an hour)")
	}
	note, serr := addBundleSQL(cfg.Folder, sqlNames, &o, add)
	if serr != nil {
		return fail(serr)
	}
	if sqlNote != "" {
		note = sqlNote
	}
	man.Notes = append(man.Notes, note)
	logs, lerr := bundleLogTails(cfg, now, func(name string, data []byte) error { return add(name, bytes.NewReader(data)) })
	if lerr != nil {
		return fail(lerr)
	}
	man.Logs = logs
	man.Notes = append(man.Notes, "logs: each line is reduced to its time, a fixed kind and numbers; every other line is only counted, and no log text is in this bundle")
	man.Notes = append(man.Notes, "recordings are whole hours: they start at 'from', which can be earlier than the requested start; bundle-manifest.json lists every other file but not itself")
	mb2, _ := json.MarshalIndent(man, "", "  ")
	if err := add("bundle-manifest.json", strings.NewReader(string(mb2))); err != nil {
		return fail(err)
	}
	if err := zw.Close(); err != nil {
		return res, classifySnapErr(err, total)
	}
	if err := zf.Sync(); err != nil {
		return res, classifySnapErr(err, total)
	}
	if err := zf.Close(); err != nil {
		return res, classifySnapErr(err, total)
	}
	sum, size, herr := fileSHA256Size(zipPath)
	if herr != nil {
		return res, classifySnapErr(herr, total)
	}
	man.ZipSHA256, man.ZipBytes = sum, size
	outer, _ := json.MarshalIndent(man, "", "  ")
	if _, err := mf.Write(append(outer, '\n')); err != nil {
		return res, classifySnapErr(err, total)
	}
	if err := mf.Sync(); err != nil {
		return res, classifySnapErr(err, total)
	}
	if err := mf.Close(); err != nil {
		return res, classifySnapErr(err, total)
	}
	done = true
	res.Path, res.ManifestPath, res.Files = zipPath, manPath, len(man.Files)
	res.ZipBytes, res.SHA256, res.From, res.To, res.Notes, res.Logs = size, sum, man.From, man.To, man.Notes, man.Logs
	return res, nil
}

var errBundleTooBig = errors.New("bundle too big")

func fileSHA256Size(path string) (string, int64, error) {
	f, err := os.Open(path) //nolint:gosec // the zip just written
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// reservedDeviceBase says whether name (the part before the first dot) is a Windows device name. A file called NUL.zip
// is the device, not a file.
func reservedDeviceBase(name string) bool {
	base := strings.ToUpper(name)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
		return true
	}
	return false
}

// nonNeg turns a byte count into an unsigned one; a negative count (never expected) becomes 0.
func nonNeg(n int64) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}
