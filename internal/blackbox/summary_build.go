package blackbox

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// summaryBook is what the store remembers of the summaries between passes, so a pass that finds nothing to do costs one
// folder listing and no file read.
type summaryBook struct {
	mu sync.Mutex
	// known holds the header of each summary file already checked, by recording name, with the size and time the file had.
	known map[string]summaryKnown
	// failed holds what a failed build of a recording left: the size the recording had, so a build that failed on what the
	// recording holds is tried again only once it changed, and for a failed read or write when to try again.
	failed map[string]summaryFailure
}

// summaryFailure is one failed build. retryAt is zero for a failure of the content (latched until the recording changes);
// for a failed read or write it is when the next try is due, later after each failure in a row (tries).
type summaryFailure struct {
	bytes   int64
	tries   int
	retryAt time.Time
}

// summaryBuildProbe is called at the start of each build. Only tests set it.
var summaryBuildProbe func(FileEntry)

// summaryIOError says whether a failed build failed on the file system (a read, a write, a rename: worth another try
// later) and not on what the recording holds.
func summaryIOError(err error) bool {
	var pe *fs.PathError
	var le *os.LinkError
	var se *os.SyscallError
	return errors.As(err, &pe) || errors.As(err, &le) || errors.As(err, &se)
}

// summaryRetryAfter is how long a build that failed on the file system waits: summaryRetryFirst, doubled per failure in a
// row, at most summaryRetryMax.
func summaryRetryAfter(tries int) time.Duration {
	d := summaryRetryFirst
	for i := 1; i < tries && d < summaryRetryMax; i++ {
		d *= 2
	}
	return min(d, summaryRetryMax)
}

// sweepOrphanSummaries removes each summary whose recording is not in files. Housekeeping runs it whatever the setting, so
// a summary whose removal failed (a reader held it) does not stay for good once the summaries are switched off.
func (s *Store) sweepOrphanSummaries(files []FileEntry, onDisk map[string]os.FileInfo) (removed int) {
	byHour := map[time.Time]bool{}
	for _, f := range files {
		byHour[f.Hour] = true
	}
	for name := range onDisk {
		if h, ok := SummaryHourOfName(name); ok && !byHour[h] {
			if os.Remove(filepath.Join(s.dir, name)) == nil {
				removed++
				delete(onDisk, name)
			}
		}
	}
	return removed
}

type summaryKnown struct {
	header summaryHeader
	size   int64
	mod    time.Time
}

// SummaryOptions drive one pass.
type SummaryOptions struct {
	// Stop ends the pass early (the recorder is stopping). Optional.
	Stop func() bool
	// NoRest builds without the rests of the load limit. Only tests and measurements set it.
	NoRest bool
	// MaxBuild is how many hours the pass builds; 0 means summaryMaxPerPass.
	MaxBuild int
	// MaxBytes is the size limit of the folder (recordings plus summaries); 0 means none. A summary is built only while
	// the folder has room for it and for one more hour of recording: a summary never takes room a recording needs, and
	// the pass never builds what housekeeping would remove at once (no build-and-delete loop at a full folder).
	MaxBytes int64
	// SpaceShort says the drive is at or near its free-space limit: nothing is built.
	SpaceShort bool
	// passWork replaces summaryPassWork and sleep replaces time.Sleep. Only tests set them.
	passWork time.Duration
	sleep    func(time.Duration)
	// meter counts the work of a pass.
	meter *summaryMeter
	// room is what is left under MaxBytes during a pass (nil: no limit).
	room *int64
}

// summaryMeter counts what a pass worked: the time since it started less the time it rested.
type summaryMeter struct {
	started time.Time
	rested  time.Duration
}

// spent says whether the pass has done its work for now (summaryPassWork). A pass without rests has no limit.
func (o SummaryOptions) spent() bool {
	limit := o.passWork
	if limit == 0 {
		limit = summaryPassWork
	}
	return o.meter != nil && (!o.NoRest || o.passWork > 0) && time.Since(o.meter.started)-o.meter.rested >= limit
}

// errSummaryNoRoom: the built summary does not fit under the size limit of the folder. Not a failure: the hour waits.
var errSummaryNoRoom = errors.New("blackbox: no room for the per-minute summary under the size limit")

// summaryEstimate is what the summary of a recording of n bytes is assumed to take before it is built: a quarter (a larger
// one is not kept, summaryMaxShare), and never less than 64 KiB.
func summaryEstimate(n int64) int64 { return max(n/summaryMaxShare, 64<<10) }

// SummaryPass is what one pass did.
type SummaryPass struct {
	Built   int // summaries written (Rebuilt and Marked are part of it)
	Rebuilt int // of Built: a summary was there but damaged or older than its recording
	Marked  int // of Built: the hour could not be summarized and the file says why
	Removed int // summaries with no recording any more
	Pending int // finished hours left for a later pass
	Held    int // finished hours not built because the folder or the drive has no room for a summary (not failures)
	Failed  int // builds that failed (a failed read or write is tried again later, any other when the recording changes)
	Panics  int // of Failed: the build panicked; Panic is the text of the last one
	Panic   string
	Bytes   int64
}

func isSummaryTemp(name string) bool {
	base, _, ok := strings.Cut(name, ".tmp-")
	return ok && ValidSummaryName(base)
}

// summaryFiles lists the summary files of the folder with their size and time.
func (s *Store) summaryFiles() map[string]os.FileInfo {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	out := map[string]os.FileInfo{}
	for _, e := range ents {
		if e.IsDir() || !ValidSummaryName(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			out[e.Name()] = info
		}
	}
	return out
}

// summarySizes is the size of each summary file, by the name of its recording. Housekeeping counts them with the recordings.
func (s *Store) summarySizes() map[string]int64 {
	out := map[string]int64{}
	for name, info := range s.summaryFiles() {
		if h, ok := SummaryHourOfName(name); ok {
			out[FileNameFor(h)] = info.Size()
		}
	}
	return out
}

// SummaryBytes is the size of the per-minute summaries in the folder.
func (s *Store) SummaryBytes() int64 {
	var n int64
	for _, b := range s.summarySizes() {
		n += b
	}
	return n
}

// removeSummary deletes the summary of a recording that is gone. A summary never outlives its recording: one that cannot be
// deleted now (a reader holds it) goes at the next pass, as a summary with no recording.
func (s *Store) removeSummary(recording string) {
	_ = s.dropSummaryFile(recording)
	s.sum.mu.Lock()
	delete(s.sum.failed, recording)
	s.sum.mu.Unlock()
}

// dropSummaryFile deletes the summary of a recording that stays: housekeeping gives the room back to the recordings.
func (s *Store) dropSummaryFile(recording string) error {
	name := SummaryNameOf(recording)
	if name == "" {
		return nil
	}
	rm := os.Remove
	if s.removeSummaryFile != nil {
		rm = s.removeSummaryFile
	}
	if err := rm(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.sum.mu.Lock()
	delete(s.sum.known, recording)
	s.sum.mu.Unlock()
	return nil
}

// SummarizePass brings the per-minute summaries up to date: it removes a summary whose recording is gone and builds, newest
// first and at most MaxBuild of them, the summary of every finished hour that has none, a damaged one, or one older than its
// recording (a late sample was written, or the hour before it changed). The hour being written and an hour that ended less
// than SummaryGrace ago are left alone. A build reads the recording once, in a stream, resting between slices of work; it
// writes the summary through a temporary file and a rename, so a reader sees the old one, the new one or none. It never
// touches a recording or the manifest, and it is safe to run while the recorder samples.
func (s *Store) SummarizePass(now time.Time, o SummaryOptions) SummaryPass {
	var res SummaryPass
	now = now.UTC()
	stopped := func() bool { return o.Stop != nil && o.Stop() }
	perPass := o.MaxBuild
	if perPass <= 0 {
		perPass = summaryMaxPerPass
	}
	o.meter = &summaryMeter{started: time.Now()}
	files := s.fileEntries()
	sortFiles(files)
	cur := s.CurrentFile()
	onDisk := s.summaryFiles()
	res.Removed = s.sweepOrphanSummaries(files, onDisk)
	if o.MaxBytes > 0 {
		// Room: the limit, less what the folder holds, less one more hour of recording (the largest hour seen).
		var total, hour int64
		for _, f := range files {
			total += f.Bytes
			hour = max(hour, f.Bytes)
		}
		for _, info := range onDisk {
			total += info.Size()
		}
		room := o.MaxBytes - total - hour
		o.room = &room
	}
	type job struct {
		i       int
		rebuilt bool
	}
	var jobs []job
	var planned int64
	// After a start every summary is read once to check it: that is paced like a build.
	var checking time.Duration
	for i := len(files) - 1; i >= 0 && !stopped(); i-- {
		f := files[i]
		if f.Name == cur || now.Before(f.Hour.Add(time.Hour+SummaryGrace)) {
			continue
		}
		var prev *FileEntry
		if i > 0 {
			prev = &files[i-1]
		}
		looked := time.Now()
		h, have := s.summaryHeaderOf(f.Name, onDisk)
		if checking += time.Since(looked); checking >= summaryWorkSlice {
			o.rest(checking)
			checking = 0
		}
		if have && summaryCurrent(h, f, prev) {
			continue
		}
		s.sum.mu.Lock()
		was, failed := s.sum.failed[f.Name]
		s.sum.mu.Unlock()
		if failed && was.bytes == f.Bytes && (was.retryAt.IsZero() || now.Before(was.retryAt)) {
			res.Failed++
			continue
		}
		if o.SpaceShort || o.room != nil && planned+summaryEstimate(f.Bytes) > *o.room {
			res.Held++
			continue
		}
		if len(jobs) >= perPass {
			res.Pending++
			continue
		}
		planned += summaryEstimate(f.Bytes)
		_, there := onDisk[SummaryNameOf(f.Name)]
		jobs = append(jobs, job{i: i, rebuilt: there})
	}
	o.rest(checking)
	// Oldest of the chosen first: each then finds the seed of its first sample in the summary just written before it.
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].i < jobs[b].i })
	for n, j := range jobs {
		if stopped() || n > 0 && o.spent() { // one hour is always built, so a backlog always shrinks
			res.Pending++
			continue
		}
		var prev *FileEntry
		if j.i > 0 {
			prev = &files[j.i-1]
		}
		marked, panicked, err := s.buildSummaryGuarded(files[j.i], prev, o)
		if panicked != "" {
			res.Panics++
			res.Panic = panicked
		}
		switch {
		case err == nil:
			s.sum.mu.Lock()
			delete(s.sum.failed, files[j.i].Name)
			s.sum.mu.Unlock()
			res.Built++
			if j.rebuilt {
				res.Rebuilt++
			}
			if marked {
				res.Marked++
			}
		case errors.Is(err, io.ErrClosedPipe):
			res.Pending++
		case errors.Is(err, errSummaryNoRoom):
			res.Held++
		default:
			res.Failed++
			s.sum.mu.Lock()
			if s.sum.failed == nil {
				s.sum.failed = map[string]summaryFailure{}
			}
			fail := summaryFailure{bytes: files[j.i].Bytes}
			if summaryIOError(err) {
				// A failed read or write says nothing about the recording: tried again, later each time.
				if was := s.sum.failed[files[j.i].Name]; was.bytes == fail.bytes {
					fail.tries = was.tries
				}
				fail.tries++
				fail.retryAt = now.Add(summaryRetryAfter(fail.tries))
			}
			s.sum.failed[files[j.i].Name] = fail
			s.sum.mu.Unlock()
		}
	}
	res.Bytes = s.SummaryBytes()
	return res
}

// summaryHeaderOf is the checked header of a recording's summary file; false when there is none or it is damaged. A file
// whose size and time are as at the last check is not read again.
func (s *Store) summaryHeaderOf(recording string, onDisk map[string]os.FileInfo) (summaryHeader, bool) {
	info, ok := onDisk[SummaryNameOf(recording)]
	if !ok {
		return summaryHeader{}, false
	}
	s.sum.mu.Lock()
	k, known := s.sum.known[recording]
	s.sum.mu.Unlock()
	if known && k.size == info.Size() && k.mod.Equal(info.ModTime()) {
		return k.header, true
	}
	if info.Size() > summaryMaxBytes {
		return summaryHeader{}, false
	}
	data, err := os.ReadFile(filepath.Join(s.dir, SummaryNameOf(recording)))
	if err != nil {
		return summaryHeader{}, false
	}
	h, err := readSummaryHeader(data)
	if err != nil {
		return summaryHeader{}, false
	}
	s.rememberSummary(recording, h, info)
	return h, true
}

func (s *Store) rememberSummary(recording string, h summaryHeader, info os.FileInfo) {
	s.sum.mu.Lock()
	if s.sum.known == nil {
		s.sum.known = map[string]summaryKnown{}
	}
	s.sum.known[recording] = summaryKnown{header: h, size: info.Size(), mod: info.ModTime()}
	s.sum.mu.Unlock()
}

// rest is the load limit of a pass: after worked it rests summaryRestFactor times as long, or summarySlowRestFactor times
// once the pass has done its work (spent), in pieces so a stop is seen. At most summaryMaxWork counts as work.
func (o SummaryOptions) rest(worked time.Duration) {
	if o.NoRest {
		return
	}
	factor := time.Duration(summaryRestFactor)
	if o.spent() {
		factor = summarySlowRestFactor
	}
	sleep := o.sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	started := time.Now()
	defer func() {
		if o.meter != nil {
			o.meter.rested += time.Since(started)
		}
	}()
	for left := min(worked, summaryMaxWork) * factor; left > 0; left -= summaryMaxRest {
		if o.Stop != nil && o.Stop() {
			return
		}
		sleep(min(left, summaryMaxRest))
	}
}

// buildSummaryGuarded is buildSummary that survives a panic: an hour whose build panics is a failed build of that hour
// (latched like any failure of the content, so it is not built again until the recording changes), never the end of the
// recorder. panicked is the text of the panic.
func (s *Store) buildSummaryGuarded(f FileEntry, prev *FileEntry, o SummaryOptions) (marked bool, panicked string, err error) {
	defer func() {
		if p := recover(); p != nil {
			panicked = fmt.Sprint(p)
			marked, err = false, fmt.Errorf("blackbox: the summary build of %s panicked: %v", f.Name, p)
		}
	}()
	marked, err = s.buildSummary(f, prev, o)
	return marked, "", err
}

// buildSummary writes the summary of one finished hour. marked says the file holds a reason and no figures.
func (s *Store) buildSummary(f FileEntry, prev *FileEntry, o SummaryOptions) (marked bool, err error) {
	if summaryBuildProbe != nil {
		summaryBuildProbe(f)
	}
	h := summaryHeader{Hour: f.Hour, Src: summarySrc{Name: f.Name, Bytes: f.Bytes}}
	var seed *rollupSeed
	if prev != nil {
		h.Prev = &summarySrc{Name: prev.Name, Bytes: prev.Bytes}
		if seed, err = s.summarySeed(*prev, o); err != nil {
			return false, err
		}
	}
	var r Rollup
	var samples []MinuteBin
	if f.Bytes > summaryMaxSourceBytes {
		h.Skipped = SummaryTooLarge
	} else {
		file, oerr := os.Open(filepath.Join(s.dir, f.Name))
		if oerr != nil {
			return false, oerr
		}
		in := &summaryCountReader{r: io.LimitReader(file, f.Bytes)}
		r, samples, h.Procs, h.Samples, h.Tail, h.Skipped, err = foldHourBusy(in, f.Hour, seed, o.rest, o.Stop)
		file.Close() //nolint:errcheck,gosec // a file opened for reading: nothing to lose on close
		if err != nil {
			return false, err
		}
		if in.n != f.Bytes {
			return false, io.ErrUnexpectedEOF // shorter than the manifest says: not a state to summarize
		}
	}
	writing := time.Now()
	data, err := encodeSummary(h, r, samples)
	if err == nil && h.Skipped == "" && (len(data) > summaryMaxBytes || int64(len(data)) > f.Bytes/summaryMaxShare) {
		// The share is the owner's target for the space (at most a quarter of the recording), kept hour by hour.
		h.Skipped, h.Procs = SummaryTooLarge, nil
		if len(data) <= summaryMaxBytes {
			h.Skipped = SummaryOverQuarter
		}
		data, err = encodeSummary(h, nil, nil)
	}
	if err != nil {
		return false, err
	}
	name := SummaryNameOf(f.Name)
	path := filepath.Join(s.dir, name)
	if o.room != nil {
		if int64(len(data)) > *o.room {
			return false, errSummaryNoRoom
		}
		*o.room -= int64(len(data))
	}
	if err := writeFileAtomicSync(path, data, 0o644, true); err != nil {
		return false, err
	}
	// The recording may have been removed while its summary was built: a summary never outlives its recording.
	s.mu.Lock()
	still := false
	for _, e := range s.m.Files {
		still = still || e.Name == f.Name
	}
	s.mu.Unlock()
	if !still {
		_ = os.Remove(path)
		return h.Skipped != "", nil
	}
	if info, serr := os.Stat(path); serr == nil {
		h.Summary = summaryFormat
		s.rememberSummary(f.Name, h, info)
	}
	o.rest(time.Since(writing))
	return h.Skipped != "", nil
}

// summarySeed is the newest sample of the recording before: from its summary when that is of the file as it is now, else
// from one pass over the recording that decodes only the time, the run and the two network counters of each line.
func (s *Store) summarySeed(prev FileEntry, o SummaryOptions) (*rollupSeed, error) {
	if h, ok := s.summaryHeaderOf(prev.Name, s.summaryFiles()); ok && h.Src.Name == prev.Name && h.Src.Bytes == prev.Bytes && h.Tail != nil {
		return h.Tail, nil
	}
	file, err := os.Open(filepath.Join(s.dir, prev.Name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close() //nolint:errcheck // a file opened for reading: nothing to lose on close
	return tailSeed(io.LimitReader(file, prev.Bytes), o.rest, o.Stop)
}

// tailSeed reads the newest sample of a recording (the later line when two share a time), as a reader's sort would give it.
func tailSeed(in io.Reader, rest func(time.Duration), stop func() bool) (*rollupSeed, error) {
	br := bufio.NewReaderSize(in, 64<<10)
	var tail *rollupSeed
	var scratch []byte
	started := time.Now()
	for {
		line, rerr := readLine(br, scratch[:0])
		if cap(line) > cap(scratch) {
			scratch = line
		}
		if rerr != nil && rerr != io.EOF {
			return nil, rerr
		}
		if len(bytes.TrimSpace(line)) > 0 {
			var row struct {
				V int `json:"v"`
				rollupSeed
			}
			if json.Unmarshal(line, &row) == nil && row.V <= FormatVersion && !row.T.IsZero() {
				row.T = row.T.UTC()
				if tail == nil || !row.T.Before(tail.T) {
					seed := row.rollupSeed
					tail = &seed
				}
			}
		}
		if rerr == io.EOF {
			return tail, nil
		}
		if stop != nil && stop() {
			return nil, io.ErrClosedPipe
		}
		if rest != nil {
			if worked := time.Since(started); worked >= summaryWorkSlice {
				rest(worked)
				started = time.Now()
			}
		}
	}
}

type summaryCountReader struct {
	r io.Reader
	n int64
}

func (c *summaryCountReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
