package blackbox

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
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
	// failed holds the size a recording had when a build of it failed, so the build is tried again only once it changed.
	failed map[string]int64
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
}

// SummaryPass is what one pass did.
type SummaryPass struct {
	Built   int // summaries written (Rebuilt and Marked are part of it)
	Rebuilt int // of Built: a summary was there but damaged or older than its recording
	Marked  int // of Built: the hour could not be summarized and the file says why
	Removed int // summaries with no recording any more
	Pending int // finished hours left for a later pass
	Failed  int // builds that failed (tried again when the recording changes or the recorder restarts)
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
	if name := SummaryNameOf(recording); name != "" {
		_ = os.Remove(filepath.Join(s.dir, name))
	}
	s.sum.mu.Lock()
	delete(s.sum.known, recording)
	delete(s.sum.failed, recording)
	s.sum.mu.Unlock()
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
	max := o.MaxBuild
	if max <= 0 {
		max = summaryMaxPerPass
	}
	files := s.fileEntries()
	sortFiles(files)
	cur := s.CurrentFile()
	onDisk := s.summaryFiles()
	byHour := map[time.Time]bool{}
	for _, f := range files {
		byHour[f.Hour] = true
	}
	for name := range onDisk {
		if h, ok := SummaryHourOfName(name); ok && !byHour[h] {
			if os.Remove(filepath.Join(s.dir, name)) == nil {
				res.Removed++
				delete(onDisk, name)
			}
		}
	}
	type job struct {
		i       int
		rebuilt bool
	}
	var jobs []job
	for i := len(files) - 1; i >= 0 && !stopped(); i-- {
		f := files[i]
		if f.Name == cur || now.Before(f.Hour.Add(time.Hour+SummaryGrace)) {
			continue
		}
		var prev *FileEntry
		if i > 0 {
			prev = &files[i-1]
		}
		h, have := s.summaryHeaderOf(f.Name, onDisk)
		if have && summaryCurrent(h, f, prev) {
			continue
		}
		s.sum.mu.Lock()
		failedAt, failed := s.sum.failed[f.Name]
		s.sum.mu.Unlock()
		if failed && failedAt == f.Bytes {
			res.Failed++
			continue
		}
		if len(jobs) >= max {
			res.Pending++
			continue
		}
		_, there := onDisk[SummaryNameOf(f.Name)]
		jobs = append(jobs, job{i: i, rebuilt: there})
	}
	// Oldest of the chosen first: each then finds the seed of its first sample in the summary just written before it.
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].i < jobs[b].i })
	for _, j := range jobs {
		if stopped() {
			res.Pending++
			continue
		}
		var prev *FileEntry
		if j.i > 0 {
			prev = &files[j.i-1]
		}
		marked, err := s.buildSummary(files[j.i], prev, o)
		switch {
		case err == nil:
			res.Built++
			if j.rebuilt {
				res.Rebuilt++
			}
			if marked {
				res.Marked++
			}
		case errors.Is(err, io.ErrClosedPipe):
			res.Pending++
		default:
			res.Failed++
			s.sum.mu.Lock()
			if s.sum.failed == nil {
				s.sum.failed = map[string]int64{}
			}
			s.sum.failed[files[j.i].Name] = files[j.i].Bytes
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

// rest is the load limit of a build: after worked it rests summaryRestFactor times as long, in pieces so a stop is seen.
func (o SummaryOptions) rest(worked time.Duration) {
	if o.NoRest {
		return
	}
	for left := worked * summaryRestFactor; left > 0; left -= summaryMaxRest {
		if o.Stop != nil && o.Stop() {
			return
		}
		time.Sleep(min(left, summaryMaxRest))
	}
}

// buildSummary writes the summary of one finished hour. marked says the file holds a reason and no figures.
func (s *Store) buildSummary(f FileEntry, prev *FileEntry, o SummaryOptions) (marked bool, err error) {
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
		file, oerr := os.Open(filepath.Join(s.dir, f.Name)) //nolint:gosec // G304: a recording file of the store's own folder
		if oerr != nil {
			return false, oerr
		}
		in := &summaryCountReader{r: io.LimitReader(file, f.Bytes)}
		r, samples, h.Samples, h.Tail, h.Skipped, err = foldHour(in, f.Hour, seed, o.rest, o.Stop)
		file.Close()
		if err != nil {
			return false, err
		}
		if in.n != f.Bytes {
			return false, io.ErrUnexpectedEOF // shorter than the manifest says: not a state to summarize
		}
	}
	data, err := encodeSummary(h, r, samples)
	if err == nil && len(data) > summaryMaxBytes {
		h.Skipped = SummaryTooLarge
		data, err = encodeSummary(h, nil, nil)
	}
	if err != nil {
		return false, err
	}
	name := SummaryNameOf(f.Name)
	path := filepath.Join(s.dir, name)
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
	return h.Skipped != "", nil
}

// summarySeed is the newest sample of the recording before: from its summary when that is of the file as it is now, else
// from one pass over the recording that decodes only the time, the run and the two network counters of each line.
func (s *Store) summarySeed(prev FileEntry, o SummaryOptions) (*rollupSeed, error) {
	if h, ok := s.summaryHeaderOf(prev.Name, s.summaryFiles()); ok && h.Src.Name == prev.Name && h.Src.Bytes == prev.Bytes && h.Tail != nil {
		return h.Tail, nil
	}
	file, err := os.Open(filepath.Join(s.dir, prev.Name)) //nolint:gosec // G304: a recording file of the store's own folder
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()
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
