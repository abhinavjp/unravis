package pull

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/grammar"
	"api-audit-explorer/internal/remote/transport"
)

const (
	checkpointEvery = 4 << 20 // raw bytes between saved resume points
	diskMargin      = 256 << 20
	// RecordName is the provenance file of a job. It is not manifest.json, so a pulled recorder folder keeps the recorder's own manifest.
	RecordName      = "pull-record.json"
	originName      = "pull-origin.txt"
	statusDone      = "done"
	statusFailed    = "failed"
	statusInterrupt = "interrupted"
	rateWindow      = 15 * time.Second
	rateSampleEvery = 250 * time.Millisecond
	readEmitEvery   = 500 * time.Millisecond
)

// Options configure one pull job.
type Options struct {
	StagingDir string // the job folder is StagingDir/JobID
	JobID      string // letters, digits, . _ - ; the same id resumes an earlier run
	Server     string // label written to the provenance record
	// Origin names what this job reads (machine, kind, folder). A job folder that already holds a different origin is refused, so a
	// resume can never mix files from another machine or folder into an earlier run.
	Origin string
	Fresh  bool // ignore earlier jobs, read everything
	Limits Limits
	// Free reports free bytes on the staging drive at startup and at checkpoints. Nil uses the OS check.
	Free func(dir string) (int64, error)
	// Progress is called from several goroutines, one call at a time.
	Progress func(Progress)
}

// Progress is a snapshot for the screen or the CLI.
type Progress struct {
	JobID       string
	File        string
	FileBytes   int64 // raw bytes of File copied so far
	JobBytes    int64 // raw bytes of the whole job copied in this run
	FilesTotal  int
	FilesDone   int
	PlanBytes   int64
	BytesDone   int64
	BytesPerSec float64
	LastDataAt  time.Time
	Active      []ActiveFile
	FilesFailed int
	// CompletedFile is set once for each remote file read attempt, including a refused or interrupted read.
	CompletedFile *FileResult
}

// ActiveFile tracks raw bytes read, including any resumed offset.
type ActiveFile struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Size  int64  `json:"size"`
}

// FileResult is the outcome for one file.
type FileResult struct {
	Name          string `json:"name"`
	OutName       string `json:"outName"`
	RawBytes      int64  `json:"rawBytes"`
	OutBytes      int64  `json:"outBytes"`
	SHA256        string `json:"sha256"` // of the file as the server sent it
	ServerDigest  string `json:"serverDigest,omitempty"`
	Verified      bool   `json:"verified"`
	Changed       bool   `json:"changedWhileCopying,omitempty"`
	Scrubbed      int    `json:"linesScrubbed"`
	Dropped       int    `json:"linesDropped"`
	Status        string `json:"status"` // done, failed, interrupted
	Note          string `json:"note,omitempty"`
	Reason        string `json:"reason,omitempty"`
	Reused        bool   `json:"reused,omitempty"`
	ReusedFrom    string `json:"reusedFrom,omitempty"`
	readAttempted bool
}

// Result is the whole job. It is also written as pull-record.json next to the files, so a pulled recorder folder keeps its own manifest.json.
type Result struct {
	JobID       string       `json:"jobId"`
	Server      string       `json:"server"`
	Kind        string       `json:"kind"`
	Dir         string       `json:"serverFolder"`
	StagedAt    string       `json:"stagedAt"`
	Started     time.Time    `json:"started"`
	Finished    time.Time    `json:"finished"`
	Files       []FileResult `json:"files"`
	Skipped     []Skipped    `json:"skipped"`
	Interrupted bool         `json:"interrupted"`
	StopReason  string       `json:"stopReason,omitempty"`
	Bytes       int64        `json:"bytesCopied"`
	ReusedFiles int          `json:"reusedFiles,omitempty"`
	ReusedBytes int64        `json:"reusedBytes,omitempty"`
}

// OK reports whether every planned file finished (done, with or without a changed-while-copying note).
func (r Result) OK() bool {
	if r.Interrupted {
		return false
	}
	for _, f := range r.Files {
		if f.Status != statusDone {
			return false
		}
	}
	return true
}

type fileState struct {
	Size     int64       `json:"size"`
	MTime    int64       `json:"mtime"`
	RawOff   int64       `json:"rawOff"`
	OutBytes int64       `json:"outBytes"`
	Hash     string      `json:"hash"` // base64 of the SHA-256 state at RawOff
	Scrubbed int         `json:"scrubbed"`
	Dropped  int         `json:"dropped"`
	ScrubRev int         `json:"scrubRev,omitempty"`
	Result   *FileResult `json:"result,omitempty"`
}

func (st fileState) currentScrubRev() bool {
	if st.ScrubRev == 0 {
		return scrubRev == 1
	}
	return st.ScrubRev == scrubRev
}

var (
	errJobLimit  = errors.New("the job reached its total size limit")
	errFileLimit = errors.New("the file reached its size limit")
)

type diskSpaceError struct{ error }

// ioWhy names why a local file step failed in fixed words. The error text itself is never repeated: it holds the path on this PC and
// the account name, and a note travels to the screen, the command line and the AI tools.
func ioWhy(err error) string {
	var en syscall.Errno
	var ds diskSpaceError
	switch {
	case errors.As(err, &ds):
		return ds.Error() // our own sentence: sizes only, no path
	case errors.Is(err, syscall.ENOSPC), runtime.GOOS == "windows" && errors.As(err, &en) && (en == 112 || en == 39): // ERROR_DISK_FULL, ERROR_HANDLE_DISK_FULL
		return "the disk is full"
	case errors.Is(err, os.ErrPermission):
		return "access was denied"
	case errors.Is(err, os.ErrNotExist):
		return "the folder or file was not found"
	}
	return "the system gave an error"
}

// Run copies the planned files into StagingDir/JobID. Raw server text never touches the disk: each line is scrubbed first.
func Run(ctx context.Context, t transport.Transport, req Request, plan Plan, opt Options) (Result, error) {
	lim := opt.Limits.withDefaults()
	if plan.Problem != "" {
		return Result{}, ErrPlanTooLarge{plan.Problem}
	}
	if r := grammar.SafeWord(opt.JobID); r != "" {
		return Result{}, errors.New("The job name is not valid.") //nolint:staticcheck // shown to the person as a sentence
	}
	dir := filepath.Join(opt.StagingDir, opt.JobID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Result{}, fmt.Errorf("Could not create the staging folder: %w", err) //nolint:staticcheck // shown to the person as a sentence
	}
	if opt.Origin != "" {
		op := filepath.Join(dir, originName)
		if b, err := os.ReadFile(op); err == nil { //nolint:gosec // path comes from a checked, app-owned location
			if strings.TrimSpace(string(b)) != opt.Origin {
				return Result{}, errors.New("That job id belongs to a pull of another machine or folder, so it cannot be resumed here.") //nolint:staticcheck // shown to the person as a sentence
			}
		} else if err := os.WriteFile(op, []byte(opt.Origin+"\n"), 0o600); err != nil {
			return Result{}, fmt.Errorf("Could not create the staging folder: %w", err) //nolint:staticcheck // shown to the person as a sentence
		}
	}
	if err := checkDisk(opt, dir, plan.Bytes); err != nil {
		return Result{}, err
	}
	if lim.MaxDuration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, lim.MaxDuration)
		defer cancel()
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	j := &job{t: t, req: req, opt: opt, lim: lim, dir: dir, cancel: cancel, th: newThrottle(lim.BytesPerSec), total: len(plan.Files), planBytes: plan.Bytes}
	res := Result{JobID: opt.JobID, Server: opt.Server, Kind: req.Kind, Dir: req.Dir, StagedAt: dir, Started: time.Now().UTC(), Skipped: plan.Skipped, Files: make([]FileResult, len(plan.Files))}

	used := map[string]bool{}
	outs := make([]string, len(plan.Files))
	states := make([]fileState, len(plan.Files))
	settled := make([]bool, len(plan.Files))
	// Find every reusable file before the first snapshot so resumed progress starts with those bytes.
	for i, pf := range plan.Files {
		out := safeName(pf.Name, used)
		outs[i] = out
		st := &states[i]
		if b, err := os.ReadFile(filepath.Join(dir, out+".state")); err == nil { //nolint:gosec // path comes from a checked, app-owned location
			_ = json.Unmarshal(b, st)
		}
		if st.Size == pf.Size && st.MTime == pf.MTime.Unix() && st.currentScrubRev() && st.Result != nil && st.Result.Status == statusDone {
			if fi, err := os.Stat(filepath.Join(dir, out)); err == nil && fi.Size() == st.Result.OutBytes {
				settled[i] = true
			}
		}
	}
	seedFromEarlierJobs(opt, plan, outs, states, settled)
	for i, pf := range plan.Files {
		if settled[i] {
			f := *states[i].Result
			res.Files[i] = f
			j.settle(pf, statusDone)
			if f.Reused {
				res.ReusedFiles++
				res.ReusedBytes += f.OutBytes
			}
		}
	}
	j.progress("", 0)
	sem := make(chan struct{}, lim.Parallel)
	var wg sync.WaitGroup
	for i := range plan.Files {
		if res.Files[i].Status == statusDone {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			pf := plan.Files[i]
			res.Files[i] = j.copyFile(ctx, pf, outs[i], states[i])
			j.fileDone(pf, res.Files[i])
		}(i)
	}
	wg.Wait()
	for _, f := range res.Files {
		if f.Status == statusInterrupt {
			res.Interrupted = true
		}
	}
	if res.Interrupted {
		switch ctx.Err() {
		case context.DeadlineExceeded:
			res.StopReason = "time-limit"
		case context.Canceled:
			res.StopReason = "user"
		default:
			res.StopReason = "connection"
		}
	}
	res.Bytes = j.bytes()
	res.Finished = time.Now().UTC()
	if err := writeJSON(filepath.Join(dir, RecordName), res); err != nil {
		return res, fmt.Errorf("Could not write the provenance record: %w", err) //nolint:staticcheck // shown to the person as a sentence
	}
	return res, nil
}

func checkDisk(opt Options, dir string, need int64) error {
	free := opt.Free
	if free == nil {
		free = func(d string) (int64, error) {
			di, err := blackbox.OSDisk{}.Free(d)
			return int64(di.Free), err //nolint:gosec // value is range-checked or small by construction
		}
	}
	f, err := free(dir)
	if err != nil {
		return nil //nolint:nilerr // deliberate: when free space cannot be read the pull is not blocked
	}
	if f < need+diskMargin {
		return diskSpaceError{fmt.Errorf("There is not enough free disk space for this pull: it needs about %s and %s is free. Free some space or narrow the pull.", human(need+diskMargin), human(f))} //nolint:staticcheck // shown to the person as a sentence
	}
	return nil
}

type job struct {
	t      transport.Transport
	req    Request
	opt    Options
	lim    Limits
	dir    string
	cancel context.CancelCauseFunc
	th     *throttle
	total  int

	mu          sync.Mutex
	jobBytes    int64
	planBytes   int64
	doneBytes   int64
	filesDone   int
	filesFailed int
	active      []ActiveFile
	lastData    time.Time
	lastEmit    time.Time
	rateSamples [rateWindow/rateSampleEvery + 1]rateSample
	rateFirst   int
	rateCount   int
}

type rateSample struct {
	at    time.Time
	bytes int64
}

func (j *job) bytes() int64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.jobBytes
}

func (j *job) tick(file string, n int64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.jobBytes += n
	now := time.Now()
	j.lastData = now
	j.pruneRate(now)
	last := (j.rateFirst + j.rateCount + len(j.rateSamples) - 1) % len(j.rateSamples)
	if j.rateCount == 0 || now.Sub(j.rateSamples[last].at) >= rateSampleEvery {
		j.rateSamples[(last+1)%len(j.rateSamples)] = rateSample{at: now, bytes: j.jobBytes}
		j.rateCount++
	}
	for i := range j.active {
		if j.active[i].Name == file {
			j.active[i].Bytes += n
			if now.Sub(j.lastEmit) >= readEmitEvery {
				j.emit(now, file, j.active[i].Bytes, nil)
			}
			break
		}
	}
	if j.jobBytes > j.lim.PerJob {
		return errJobLimit
	}
	return nil
}

func (j *job) pruneRate(now time.Time) {
	for j.rateCount > 0 && now.Sub(j.rateSamples[j.rateFirst].at) > rateWindow {
		j.rateFirst = (j.rateFirst + 1) % len(j.rateSamples)
		j.rateCount--
	}
}

func (j *job) progress(file string, fileBytes int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.emit(time.Now(), file, fileBytes, nil)
}

// The caller holds j.mu through emit so snapshots arrive in order.
func (j *job) emit(now time.Time, file string, fileBytes int64, completed *FileResult) {
	if j.opt.Progress == nil {
		return
	}
	j.lastEmit = now
	j.pruneRate(now)
	var rate float64
	if j.rateCount > 0 {
		first := j.rateSamples[j.rateFirst]
		if elapsed := j.lastData.Sub(first.at); elapsed >= time.Second {
			rate = float64(j.jobBytes-first.bytes) / elapsed.Seconds()
		}
	}
	bytesDone := j.doneBytes
	for _, f := range j.active {
		bytesDone += f.Bytes
	}
	j.opt.Progress(Progress{
		JobID: j.opt.JobID, File: file, FileBytes: fileBytes, JobBytes: j.jobBytes,
		FilesTotal: j.total, FilesDone: j.filesDone, FilesFailed: j.filesFailed,
		PlanBytes: j.planBytes, BytesDone: bytesDone, BytesPerSec: rate, LastDataAt: j.lastData,
		Active: slices.Clone(j.active[:min(len(j.active), 3)]), CompletedFile: completed,
	})
}

func (j *job) fileStarted(pf PlanFile, offset int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.active = append(j.active, ActiveFile{Name: pf.Name, Bytes: offset, Size: pf.Size})
	j.emit(time.Now(), pf.Name, offset, nil)
}

func (j *job) fileDone(pf PlanFile, result FileResult) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.settle(pf, result.Status)
	var completed *FileResult
	if result.readAttempted {
		completed = &result
	}
	j.emit(time.Now(), pf.Name, 0, completed)
}

// settle runs before workers start or with j.mu held.
func (j *job) settle(pf PlanFile, status string) {
	var copied int64
	for i, file := range j.active {
		if file.Name == pf.Name {
			copied = file.Bytes
			j.active = slices.Delete(j.active, i, i+1)
			break
		}
	}
	switch status {
	case statusDone:
		j.doneBytes += max(pf.Size, copied)
		j.filesDone++
	case statusFailed:
		j.doneBytes += pf.Size
		j.filesFailed++
	case statusInterrupt:
		j.doneBytes += copied
	}
}

// ServerPath joins the folder and a file name with the folder's own separator.
func ServerPath(dir, name string) string {
	sep := "/"
	if len(dir) >= 2 && dir[1] == ':' {
		sep = `\`
	}
	return strings.TrimRight(dir, `\/`) + sep + name
}

func (j *job) checkCheckpointDisk(ctx context.Context) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err, ok := context.Cause(ctx).(diskSpaceError); ok {
		return err
	}
	if err := checkDisk(j.opt, j.dir, 0); err != nil {
		j.cancel(err)
		return err
	}
	return nil
}

func (j *job) copyFile(ctx context.Context, pf PlanFile, out string, st fileState) (result FileResult) {
	fr := FileResult{Name: pf.Name, OutName: out}
	fail := func(reason, note string) FileResult {
		fr.Status, fr.Reason, fr.Note = statusFailed, reason, note
		return fr
	}
	if ctx.Err() != nil {
		return j.stopped(ctx, fr, "")
	}
	statePath := filepath.Join(j.dir, out+".state")
	partPath := filepath.Join(j.dir, out+".part")
	finalPath := filepath.Join(j.dir, out)
	planned := min(max(0, pf.Size), j.lim.PerFile)
	limit := planned + min(max(1<<20, planned/10), j.lim.PerFile-planned)

	if st.Size != pf.Size || st.MTime != pf.MTime.Unix() || !st.currentScrubRev() || st.RawOff > limit {
		st = fileState{Size: pf.Size, MTime: pf.MTime.Unix()}
		_ = os.Remove(partPath)
	}
	if st.Result != nil && st.Result.Status == statusDone {
		// The completed output was missing or short during the initial scan.
		st = fileState{Size: pf.Size, MTime: pf.MTime.Unix()}
	}

	part, err := os.OpenFile(partPath, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // path comes from a checked, app-owned location
	if err != nil {
		return fail("disk", "Could not create the staging file.")
	}
	defer part.Close() //nolint:errcheck // best-effort cleanup, nothing to do on failure
	if fi, err := part.Stat(); err != nil || fi.Size() < st.OutBytes {
		st = fileState{Size: pf.Size, MTime: pf.MTime.Unix()} // the staged part is gone or short: restart
	}
	if err := part.Truncate(st.OutBytes); err != nil {
		return fail("disk", "Could not prepare the staging file.")
	}
	if _, err := part.Seek(st.OutBytes, io.SeekStart); err != nil {
		return fail("disk", "Could not prepare the staging file.")
	}
	h := sha256.New()
	if st.Hash != "" {
		raw, err := base64.StdEncoding.DecodeString(st.Hash)
		if err == nil {
			err = h.(encoding.BinaryUnmarshaler).UnmarshalBinary(raw)
		}
		if err != nil {
			st = fileState{Size: pf.Size, MTime: pf.MTime.Unix()}
			_ = part.Truncate(0)
			_, _ = part.Seek(0, io.SeekStart)
			h = sha256.New()
		}
	}

	j.fileStarted(pf, st.RawOff)
	if ctx.Err() != nil {
		return j.stopped(ctx, fr, "")
	}
	fr.readAttempted = true
	path := ServerPath(j.req.Dir, pf.Name)
	rc, err := j.t.Open(ctx, path, st.RawOff)
	if err != nil {
		if errors.Is(err, transport.ErrNotAllowed) {
			return fail("not-allowed", transport.ErrNotAllowed.Error())
		}
		return j.stopped(ctx, fr, "Could not open the file on the server: "+err.Error())
	}
	defer rc.Close() //nolint:errcheck // best-effort cleanup, nothing to do on failure
	br := bufio.NewReaderSize(&meter{r: rc, ctx: ctx, j: j, file: pf.Name, remaining: limit - st.RawOff}, 64<<10)
	bw := bufio.NewWriterSize(part, 64<<10)

	off, outBytes := st.RawOff, st.OutBytes
	hashedBytes := st.RawOff
	defer func() {
		result.RawBytes = hashedBytes
		result.SHA256 = hex.EncodeToString(h.Sum(nil))
	}()
	scrubbed, dropped := st.Scrubbed, st.Dropped
	sinceCP := int64(0)
	checkpoint := func() error {
		if err := j.checkCheckpointDisk(ctx); err != nil {
			return err
		}
		if err := bw.Flush(); err != nil {
			return err
		}
		if err := part.Sync(); err != nil {
			return err
		}
		state, err := h.(encoding.BinaryMarshaler).MarshalBinary()
		if err != nil {
			return err
		}
		st.RawOff, st.OutBytes, st.Scrubbed, st.Dropped = off, outBytes, scrubbed, dropped
		st.ScrubRev = scrubRev
		st.Hash = base64.StdEncoding.EncodeToString(state)
		sinceCP = 0
		j.progress(pf.Name, off)
		return writeJSON(statePath, st)
	}

	for {
		line, n, partial, rerr := readLine(br, h, j.lim.MaxLine)
		hashedBytes += int64(n)
		if errors.Is(rerr, transport.ErrNotAllowed) {
			return fail("not-allowed", transport.ErrNotAllowed.Error())
		}
		if errors.Is(rerr, errFileLimit) {
			_ = part.Close()
			_ = os.Remove(partPath)
			_ = os.Remove(statePath)
			return fail("too-big", fmt.Sprintf("The file grew past the %s limit while it was being copied.", human(limit)))
		}
		if errors.Is(rerr, errJobLimit) {
			return fail("job-limit", fmt.Sprintf("The job reached its %s total limit. Narrow the time range or the pattern.", human(j.lim.PerJob)))
		}
		if rerr != nil && rerr != io.EOF {
			if partial == 0 { // stopped on a line boundary: keep everything so far
				if err, ok := checkpoint().(diskSpaceError); ok {
					return fail("disk", err.Error())
				}
			}
			return j.stopped(ctx, fr, "The connection stopped before the file finished. Run the pull again to continue.")
		}
		if n > 0 || line != nil {
			off += int64(n)
			sinceCP += int64(n)
			switch {
			case line == nil: // a line longer than MaxLine, or the scrubber failed: dropped
				dropped++
			case bytes.IndexByte(line, 0) >= 0:
				_ = os.Remove(partPath)
				_ = os.Remove(statePath)
				return fail("not-plain-text", "This is not a plain text file (it may be UTF-16 or binary), so it was not copied.")
			default:
				s := strings.TrimRight(string(line), "\r\n")
				clean, changed, ok := scrubLine(j.req.Kind, s)
				if !ok {
					dropped++
					break
				}
				if changed {
					scrubbed++
				}
				m, werr := bw.WriteString(clean + "\n")
				outBytes += int64(m)
				if werr != nil {
					return fail("disk", "Could not write to the staging folder ("+ioWhy(werr)+").")
				}
			}
			if sinceCP >= checkpointEvery {
				if err := checkpoint(); err != nil {
					return fail("disk", "Could not save progress ("+ioWhy(err)+").")
				}
			}
		}
		if rerr == io.EOF {
			break
		}
	}
	if err := bw.Flush(); err != nil {
		return fail("disk", "Could not write to the staging folder ("+ioWhy(err)+").")
	}
	if err := part.Sync(); err != nil {
		return fail("disk", "Could not write to the staging folder ("+ioWhy(err)+").")
	}
	part.Close() //nolint:errcheck,gosec // best-effort cleanup, nothing to do on failure

	fr.RawBytes, fr.OutBytes, fr.Scrubbed, fr.Dropped = off, outBytes, scrubbed, dropped
	fr.SHA256 = hex.EncodeToString(h.Sum(nil))
	if d, err := j.t.Digest(ctx, path); err != nil {
		if errors.Is(err, transport.ErrNotAllowed) {
			return fail("not-allowed", transport.ErrNotAllowed.Error())
		}
		if ctx.Err() != nil {
			return j.stopped(ctx, fr, "")
		}
		fr.Note = "The copy could not be checked against the server (the server did not give its check value)."
	} else {
		fr.ServerDigest = d
		fr.Verified = strings.EqualFold(d, fr.SHA256)
	}
	if !fr.Verified {
		stable, err := j.stable(ctx, pf, off)
		if errors.Is(err, transport.ErrNotAllowed) {
			return fail("not-allowed", transport.ErrNotAllowed.Error())
		}
		if stable {
			if fr.ServerDigest != "" {
				_ = os.Remove(partPath)
				_ = os.Remove(statePath)
				return fail("mismatch", "The copy does not match the file on the server, so it was thrown away. Try again.")
			}
		} else {
			vanished, err := j.vanished(ctx, pf)
			if errors.Is(err, transport.ErrNotAllowed) {
				return fail("not-allowed", transport.ErrNotAllowed.Error())
			}
			if vanished {
				_ = os.Remove(partPath)
				_ = os.Remove(statePath)
				return fail("gone", "The file is gone from the server, or is no longer a plain file, so the copy was thrown away.")
			}
			fr.Changed = true
			fr.Note = "The file changed on the server while it was being copied, so this copy is a snapshot that could not be checked."
		}
	}
	if err := j.checkCheckpointDisk(ctx); err != nil {
		return fail("disk", err.Error())
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		return fail("disk", "Could not finish the staged file ("+ioWhy(err)+").")
	}
	fr.Status = statusDone
	st.ScrubRev = scrubRev
	st.Result = &fr
	_ = writeJSON(statePath, st)
	return fr
}

// vanished reports whether a listing that worked no longer shows the file (listings hold plain files only).
func (j *job) vanished(ctx context.Context, pf PlanFile) (bool, error) {
	infos, err := j.t.List(ctx, j.req.Dir)
	if err != nil {
		return false, err
	}
	for _, fi := range infos {
		if fi.Name == pf.Name {
			return false, nil
		}
	}
	return true, nil
}

// stable reports whether the server file still has the planned time and the size we read.
func (j *job) stable(ctx context.Context, pf PlanFile, read int64) (bool, error) {
	infos, err := j.t.List(ctx, j.req.Dir)
	if err != nil {
		return false, err
	}
	for _, fi := range infos {
		if fi.Name == pf.Name {
			return fi.Size == read && fi.MTime.Unix() == pf.MTime.Unix(), nil
		}
	}
	return false, nil
}

func (j *job) stopped(ctx context.Context, fr FileResult, note string) FileResult {
	if err, ok := context.Cause(ctx).(diskSpaceError); ok {
		fr.Status, fr.Reason, fr.Note = statusFailed, "disk", err.Error()
		return fr
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		fr.Status, fr.Note = statusInterrupt, "Stopped. Run the pull again to continue."
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		fr.Status, fr.Note = statusInterrupt, "The job reached its time limit. Run the pull again to continue."
	default:
		fr.Status, fr.Note = statusInterrupt, note
	}
	return fr
}

// readLine reads one line, hashing every raw byte it consumes. n is the raw bytes consumed. line is nil when the line was dropped (longer than max).
// partial is the number of bytes of an unfinished line when an error cut it short. io.EOF comes with the last line, if any.
func readLine(br *bufio.Reader, h io.Writer, max int) (line []byte, n int, partial int, err error) {
	var buf []byte
	tooLong := false
	for {
		chunk, e := br.ReadSlice('\n')
		if len(chunk) > 0 {
			h.Write(chunk) //nolint:errcheck,gosec // best-effort cleanup, nothing to do on failure
			n += len(chunk)
			if !tooLong {
				if len(buf)+len(chunk) > max {
					tooLong, buf = true, nil
				} else {
					buf = append(buf, chunk...)
				}
			}
		}
		if e == bufio.ErrBufferFull {
			continue
		}
		if e != nil && e != io.EOF {
			return nil, n, n, e
		}
		if tooLong {
			return nil, n, 0, e
		}
		if len(buf) == 0 && e == io.EOF {
			return nil, 0, 0, io.EOF
		}
		return buf, n, 0, e
	}
}

// meter enforces file and job size limits and the shared speed ceiling.
type meter struct {
	r         io.Reader
	ctx       context.Context
	j         *job
	file      string
	remaining int64
}

func (m *meter) Read(p []byte) (int, error) {
	if err := m.ctx.Err(); err != nil {
		return 0, err
	}
	// Read at most one byte beyond the cap to distinguish an oversized file from EOF.
	if int64(len(p)) > m.remaining {
		p = p[:m.remaining+1]
	}
	n, err := m.r.Read(p)
	if n > 0 {
		if e := m.j.tick(m.file, int64(n)); e != nil {
			return n, e
		}
		if int64(n) > m.remaining {
			m.remaining = 0
			return n - 1, errFileLimit
		}
		m.remaining -= int64(n)
		if e := m.j.th.wait(m.ctx, int64(n)); e != nil {
			return n, e
		}
	}
	return n, err
}

// throttle keeps the whole job under a bytes-per-second ceiling.
type throttle struct {
	mu    sync.Mutex
	rate  int64
	start time.Time
	sent  int64
}

func newThrottle(rate int64) *throttle { return &throttle{rate: rate, start: time.Now()} }

func (t *throttle) wait(ctx context.Context, n int64) error {
	t.mu.Lock()
	t.sent += n
	due := t.start.Add(time.Duration(float64(t.sent) / float64(t.rate) * float64(time.Second)))
	t.mu.Unlock()
	d := time.Until(due)
	if d <= 0 {
		return nil
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

var reservedWin = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\..*)?$`)
var reUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// safeName makes a name safe to create on a Windows disk and unique within the job.
func safeName(name string, used map[string]bool) string {
	n := path.Base(strings.ReplaceAll(name, `\`, "/"))
	n = reUnsafe.ReplaceAllString(n, "_")
	n = strings.Trim(n, ". ")
	if n == "" {
		n = "file"
	}
	if reservedWin.MatchString(n) {
		n = "_" + n
	}
	if len(n) > 100 {
		// The cut can end the name in a dot, which Windows drops when it creates the file: "x." and "x" would then be one
		// staged file and the second copy would overwrite the first.
		n = strings.TrimRight(n[:100], ".")
	}
	low := strings.ToLower(n)
	if strings.HasSuffix(low, ".part") || strings.HasSuffix(low, ".state") || strings.HasSuffix(low, ".tmp") || low == RecordName || low == originName {
		n += "_"
	}
	base, ext := n, ""
	if i := strings.LastIndex(n, "."); i > 0 {
		base, ext = n[:i], n[i:]
	}
	cand := n
	for k := 2; used[strings.ToLower(cand)]; k++ {
		cand = fmt.Sprintf("%s-%d%s", base, k, ext)
	}
	used[strings.ToLower(cand)] = true
	return cand
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	_ = os.Remove(p)
	return os.Rename(tmp, p)
}
