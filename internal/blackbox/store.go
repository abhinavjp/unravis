package blackbox

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrCurrentFile is returned when something asks to remove the file being
// written.
var ErrCurrentFile = errors.New("blackbox: that is the file being written")

// StoreOptions say who is opening the folder.
type StoreOptions struct {
	Name            string
	Version         string
	Host            string
	IntervalSeconds int
	RunID           string
	Now             func() time.Time
}

// recFile is the open hour file: what Append needs of it.
type recFile interface {
	Write([]byte) (int, error)
	Sync() error
	Seek(int64, int) (int64, error)
	Truncate(int64) error
	Close() error
}

// Store keeps the recordings: hourly NDJSON files plus the manifest. Files are
// append-only and each sample is flushed to disk before Append returns. All
// methods are safe to call from several goroutines (the sampling loop writes,
// the status server reads).
type Store struct {
	dir  string
	opt  StoreOptions
	now  func() time.Time
	mu   sync.Mutex
	m    Manifest
	cur  recFile
	curN string
	// cutN and cutAt remember a failed write that could not be cut off its file (rollbackLocked): the file and the size it
	// must go back to. openFileLocked mends it before anything is written after it (BL-1564).
	cutN  string
	cutAt int64

	// wrapFile lets tests put a failing writer around the opened file.
	wrapFile func(*os.File) recFile
	// removeFile is os.Remove; tests make it fail to stand for a file a
	// reader holds open (which Windows will not delete).
	removeFile func(string) error
	// sleep is time.Sleep; tests replace it to see when the store pauses.
	sleep func(time.Duration)
	// statFn is os.Stat; tests replace it to count stat calls.
	statFn func(string) (os.FileInfo, error)
	// mkdirFn is os.MkdirAll; tests make it fail to test throttled error events.
	mkdirFn func(string, os.FileMode) error

	firstOfRun    bool
	priorClean    bool
	lastMax       time.Time                  // newest sample time written (by time, not by order)
	lastT         time.Time                  // time of the sample written last (by order); the newest on record at the open
	lastThrottle  map[throttleMark]time.Time // most recent marker per group and reason
	lastScheduled map[string]scheduledSeen   // most recent scheduled marker per group
	manifestOK    bool                       // false when the last manifest write failed

	// gapInterval is the sample cadence in seconds used for gap detection.
	// The host recorder leaves it at the configured core interval.
	gapInterval int

	// priorInterval is the interval (seconds) the previous run was ticking at,
	// read from the manifest before this run overwrites it. The first sample of
	// this run judges the restart hole against 1.5 x this value.
	priorInterval int

	// Durability bookkeeping. The in-memory manifest is always current; the file
	// is rewritten on events (gap, hour roll, interval change, stop) and every
	// manifestWriteEvery. Sample lines are fsynced per sample only when the
	// interval is 30 s or more, else every syncEveryN samples or syncEvery.
	lastWrite                 time.Time
	lastSync                  time.Time
	lastFolderCheck           time.Time
	lastFolderErr             time.Time
	lastFileMissing           time.Time
	lastManifestRebuilt       time.Time
	suppressedFileMissing     int
	suppressedManifestRebuilt int
	needManifestWrite         bool
	// fullSum is the hash of what the last whole manifest write held, without the figures ManifestProgressName carries (BL-1676).
	fullSum [sha256.Size]byte
	// manifestWrites and manifestBytes count what this run wrote for the manifest, both files together. For the diag log.
	manifestWrites int
	manifestBytes  int64
	unsynced       int

	// sum is what the store remembers of the per-minute summaries (summary_build.go). It has its own lock.
	sum summaryBook
	// removeSummaryFile replaces os.Remove for a summary housekeeping drops. Only tests set it.
	removeSummaryFile func(string) error
}

// Sample fsync batching, used only at an interval under syncPerSampleFrom.
const (
	syncPerSampleFrom = 30 // seconds
	syncEveryN        = 4
	syncEvery         = 60 * time.Second
)

// Folder/manifest health check cadence and error-event throttle.
const (
	folderCheckEvery = 10 * time.Second
	folderErrorEvery = time.Minute
)

// OpenStore opens (and when needed creates) the recordings folder. It repairs
// what an unclean stop can leave: a torn last line, a file missing from the
// manifest, a manifest that is not there or not readable. A folder written by a
// newer recorder is refused. A drive that is full does not stop the open: the
// store then reports ManifestWritable false until a later write lands.
func OpenStore(dir string, opt StoreOptions) (*Store, error) {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, opt: opt, now: opt.Now, firstOfRun: true, manifestOK: true, gapInterval: opt.IntervalSeconds}
	now := s.now().UTC()

	m, err := readManifest(dir)
	rebuilt, unreadable := false, false
	switch {
	case err == nil:
	case errors.Is(err, os.ErrNotExist):
		m = Manifest{Format: FormatVersion, Created: now}
		rebuilt = len(listRecordingFiles(dir)) > 0
	case errors.Is(err, ErrNewerFormat):
		return nil, err
	default:
		// Unreadable: keep the bad file for a person to look at and rebuild.
		bad := filepath.Join(dir, fmt.Sprintf("%s.bad-%s", ManifestName, now.Format("20060102T150405Z")))
		_ = os.Rename(filepath.Join(dir, ManifestName), bad)
		m = Manifest{Format: FormatVersion, Created: now}
		rebuilt, unreadable = true, true
	}
	// The interval the previous run ticked at, before this run's settings go in.
	prior := m.EffectiveIntervalSeconds
	if prior <= 0 {
		prior = m.IntervalSeconds
	}
	if prior <= 0 {
		prior = opt.IntervalSeconds
	}
	s.priorInterval = prior
	s.m = m
	s.m.normalize()
	s.m.Format = FormatVersion
	s.m.Name, s.m.Version, s.m.Host, s.m.IntervalSeconds = opt.Name, opt.Version, opt.Host, opt.IntervalSeconds
	s.m.EffectiveIntervalSeconds = opt.IntervalSeconds
	if s.m.Created.IsZero() {
		s.m.Created = now
	}
	if rebuilt {
		s.event(now, EventManifestRebuilt, "from the recording files")
	}

	removeStrayTemps(dir)
	s.reconcile(now)

	// A manifest that still says running means the last run did not stop cleanly.
	// So does a manifest that could not be read: a clean stop writes "stopped" with a flush, so what is left unreadable
	// is what a crash or a power loss leaves (BL-1503). Its runs are gone with it; the restart is still told as one.
	s.priorClean = s.m.State != ManifestRunning && !unreadable
	if !s.priorClean && len(s.m.Runs) > 0 {
		last := &s.m.Runs[len(s.m.Runs)-1]
		if last.Stop == nil {
			stop := s.m.Updated
			if s.m.LastSample != nil {
				stop = *s.m.LastSample
			}
			last.Stop, last.Reason = &stop, "crash"
		}
	}
	// Every start after an earlier run says so, whether or not the hole is long
	// enough to be a gap (a short restart is otherwise invisible).
	if len(s.m.Runs) > 0 || unreadable {
		detail := RestartAfterCrash
		if s.priorClean {
			detail = RestartAfterStop
		}
		s.event(now, EventRestart, detail)
	}
	if s.m.LastSample != nil {
		s.lastMax = *s.m.LastSample
		s.lastT = s.lastMax
	}
	s.m.Runs = append(s.m.Runs, RunEntry{ID: opt.RunID, Start: now, Version: opt.Version})
	if len(s.m.Runs) > maxRuns {
		s.m.Runs = s.m.Runs[len(s.m.Runs)-maxRuns:]
	}
	s.m.State = ManifestRunning
	s.m.Probe = Probe{Enabled: false}
	if err := s.writeManifestLocked(true); err != nil {
		// A drive with no room left is the one start failure the recorder can cure itself: its housekeeping removes old
		// recordings, and a pause ends when space comes back. Refusing to start leaves a service that is restarted every
		// minute into the same failure, with no status page and no disk-low state (BL-1500). The manifest is current in memory and is
		// written by the next event or sample. Any other failure (no right to write, no such drive) still stops the start.
		if !isDiskFull(err) {
			return nil, err
		}
		s.needManifestWrite = true
	}
	return s, nil
}

// listRecordingFiles lists the recording file names in dir.
func listRecordingFiles(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && ValidFileName(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// removeStrayTemps deletes the temporary files an interrupted write of the store left behind (the manifest's and the
// summaries'). Another program's file with ".tmp-" in its name is not ours and stays (BL-1593).
func removeStrayTemps(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() && (isStoreTemp(e.Name()) || isSummaryTemp(e.Name())) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// reconcile makes the manifest agree with the files: entries without a file are
// dropped, files that differ from their entry (or have none) are scanned, and a
// torn last line is cut off.
func (s *Store) reconcile(now time.Time) {
	s.reconcileFiles(now, true)
}

// reconcileQuiet reconciles the manifest with the files on disk without
// emitting per-file events, returning the number of dropped file entries and
// their total sample count.
func (s *Store) reconcileQuiet(now time.Time) (dropped, droppedSamples int) {
	return s.reconcileFiles(now, false)
}

func (s *Store) reconcileFiles(now time.Time, emitEvents bool) (dropped, droppedSamples int) {
	onDisk := map[string]os.FileInfo{}
	for _, n := range listRecordingFiles(s.dir) {
		if st, err := os.Stat(filepath.Join(s.dir, n)); err == nil {
			onDisk[n] = st
		}
	}
	kept := s.m.Files[:0]
	have := map[string]bool{}
	for _, f := range s.m.Files {
		st, ok := onDisk[f.Name]
		if !ok {
			dropped++
			droppedSamples += f.Samples
			if emitEvents {
				s.event(now, EventFileMissing, f.Name)
			}
			continue
		}
		have[f.Name] = true
		if st.Size() != f.Bytes {
			if e, repaired, err := scanFile(filepath.Join(s.dir, f.Name)); err == nil {
				if repaired && emitEvents {
					s.event(now, EventFileRepaired, f.Name)
				}
				f = e
			}
		}
		kept = append(kept, f)
	}
	s.m.Files = kept
	for n := range onDisk {
		if have[n] {
			continue
		}
		if e, repaired, err := scanFile(filepath.Join(s.dir, n)); err == nil {
			if repaired && emitEvents {
				s.event(now, EventFileRepaired, n)
			}
			s.m.Files = append(s.m.Files, e)
		}
	}
	// The newest file may end in a torn line even when its size matches.
	sortFiles(s.m.Files)
	if n := len(s.m.Files); n > 0 {
		if e, repaired, err := scanFile(filepath.Join(s.dir, s.m.Files[n-1].Name)); err == nil && repaired {
			if emitEvents {
				s.event(now, EventFileRepaired, e.Name)
			}
			s.m.Files[n-1] = e
		}
	}
	s.recomputeCoverage()
	return dropped, droppedSamples
}

// scanFile reads one recording file: it cuts off a torn last line (no final
// newline, or not JSON), then counts the samples and finds the first and last
// time. repaired says whether bytes were cut.
func scanFile(path string) (FileEntry, bool, error) {
	name := filepath.Base(path)
	hour, ok := HourOfName(name)
	if !ok {
		return FileEntry{}, false, errors.New("not a recording file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return FileEntry{}, false, err
	}
	repaired := false
	// Cut after the last newline when the file does not end with one.
	if len(data) > 0 && data[len(data)-1] != '\n' {
		cut := bytes.LastIndexByte(data, '\n') + 1
		if err := os.Truncate(path, int64(cut)); err != nil {
			return FileEntry{}, false, err
		}
		data = data[:cut]
		repaired = true
	}
	// A last line that ends in a newline but is not a sample is cut too.
	for len(data) > 0 {
		end := len(data) - 1
		start := bytes.LastIndexByte(data[:end], '\n') + 1
		var probe struct {
			T time.Time `json:"t"`
		}
		if json.Unmarshal(data[start:end], &probe) == nil && !probe.T.IsZero() {
			break
		}
		if err := os.Truncate(path, int64(start)); err != nil {
			return FileEntry{}, false, err
		}
		data = data[:start]
		repaired = true
	}
	e := FileEntry{Name: name, Hour: hour, Bytes: int64(len(data))}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		var probe struct {
			T time.Time `json:"t"`
		}
		if json.Unmarshal(sc.Bytes(), &probe) != nil || probe.T.IsZero() {
			continue
		}
		t := probe.T.UTC()
		if e.Samples == 0 || t.Before(e.First) {
			e.First = t
		}
		if e.Samples == 0 || t.After(e.Last) {
			e.Last = t
		}
		e.Samples++
	}
	return e, repaired, sc.Err()
}

func (s *Store) recomputeCoverage() {
	s.m.FirstSample, s.m.LastSample = nil, nil
	for _, f := range s.m.Files {
		if f.Samples == 0 {
			continue
		}
		if s.m.FirstSample == nil || f.First.Before(*s.m.FirstSample) {
			t := f.First
			s.m.FirstSample = &t
		}
		if s.m.LastSample == nil || f.Last.After(*s.m.LastSample) {
			t := f.Last
			s.m.LastSample = &t
		}
	}
}

func (s *Store) event(t time.Time, kind, detail string) {
	// The pause is kept as its own field, set and cleared with the event that
	// raises it, so the 200 event window cannot lose it (RV-BB-9).
	switch kind {
	case EventPausedDiskLow:
		s.m.PausedDiskLow, s.m.PausedSince = true, t.UTC()
	case EventResumed:
		s.m.PausedDiskLow, s.m.PausedSince = false, time.Time{}
	}
	s.m.Events = append(s.m.Events, Event{T: t.UTC(), Kind: kind, Detail: detail})
	if len(s.m.Events) > maxEvents {
		s.m.Events = trimEvents(s.m.Events, maxEvents)
	}
}

// repeatEvents marks the events of the window that only repeat a condition that is still going on (BL-622): every
// host-still-slow, collect-still-failing and write-still-failing event (raised at most every failureEventEvery, each
// after its own first event: host-slow, collect-failed, write-failed), and every throttled marker after the oldest one
// with the same detail (reason and group) still in the window (at most one every throttleMarkEvery per marker). A
// throttled marker has no first event of its own, so the oldest marker of each detail is the only record of when that
// hold-back began and is not a repeat. The same holds for recorder-crashed: the oldest stays, later ones are repeats. A condition that lasts for days raises far more repeats than the window holds.
func repeatEvents(evs []Event) []bool {
	rep := make([]bool, len(evs))
	var seen map[string]bool
	for i, e := range evs {
		switch e.Kind {
		case EventHostStillSlow, EventCollectStillFailing, EventWriteStillFailing:
			rep[i] = true
		case EventThrottled, EventCrashed:
			// A crash loop adds one crash event per restart (BL-632), so every one after the oldest is a repeat too. The key of a
			// crash is its kind alone: each event's detail carries its own time.
			key := e.Detail
			if e.Kind == EventCrashed {
				key = e.Kind
			}
			if seen[key] {
				rep[i] = true
			} else {
				if seen == nil {
					seen = make(map[string]bool)
				}
				seen[key] = true
			}
		}
	}
	return rep
}

// trimEvents cuts the window down to keep events, in order. The oldest repeat events (repeatEvents) go first, so a
// condition that lasts for days cannot push the other events out of the window: the event before it, its first event
// (host-slow, collect-failed, write-failed, or the oldest throttled marker of each detail), any other event raised
// while it went on, and the event that closes it stay, while its newest repeats fill the rest (BL-622). Only when every
// repeat has gone and the window is still too long do the oldest of the other events go.
func trimEvents(evs []Event, keep int) []Event {
	over := len(evs) - keep
	if over <= 0 {
		return evs
	}
	rep := repeatEvents(evs)
	repeats := 0
	for _, r := range rep {
		if r {
			repeats++
		}
	}
	// Every repeat that has to go goes first; when there are too few, the oldest of the other events make up the rest.
	dropRepeats := min(over, repeats)
	dropOthers := over - dropRepeats
	kept := evs[:0]
	for i, e := range evs {
		if rep[i] {
			if dropRepeats > 0 {
				dropRepeats--
				continue
			}
		} else if dropOthers > 0 {
			dropOthers--
			continue
		}
		kept = append(kept, e)
	}
	return kept
}

// Event records something about the recording in the manifest.
func (s *Store) Event(kind, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.event(s.now(), kind, detail)
	_ = s.writeManifestLocked(false)
}

// EventDurable is Event that waits for the manifest to reach the disk and says
// when it did not. Event ignores a failed write (the next write carries the event
// along); a caller that must know the event is stored before it does something
// it cannot take back (RV-BB-10: marking a crash file as reported) uses this one.
// After an error the event is still in memory and is stored by the next write,
// so a retry can show it twice, never not at all.
func (s *Store) EventDurable(kind, detail string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.event(s.now(), kind, detail)
	return s.writeManifestLocked(true)
}

// SetInterval sets the interval in seconds that gap detection judges samples
// against, and persists it as the manifest's effective interval for offline
// readers. OpenStore initializes it to the configured interval.
// Values <= 0 are ignored. The manifest is rewritten only when the effective
// interval actually changes, so a steady cadence adds no per-tick write.
func (s *Store) SetInterval(seconds int) {
	if seconds <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gapInterval = seconds
	if s.m.EffectiveIntervalSeconds != seconds {
		s.m.EffectiveIntervalSeconds = seconds
		_ = s.writeManifestLocked(false)
	}
}

// SetBudget stores the optional cadence and its reason on change. The legacy
// probation shape is retained for callers reading older manifests.
func (s *Store) SetBudget(st BudgetState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.m.Budget
	sameGroups := prev != nil && sameProbationNames(prev.Probation, st.Probation)
	if sameGroups && len(st.Probation) == 0 && prev.Base == st.Base && prev.Effective == st.Effective && prev.Reason == st.Reason {
		return
	}
	changed := !sameGroups || (len(st.Probation) == 0 && (prev.Effective != st.Effective || prev.Reason != st.Reason))
	cp := st
	cp.Probation = append([]GroupProbation(nil), st.Probation...)
	s.m.Budget = &cp
	if changed {
		_ = s.writeManifestLocked(false)
	}
}

func sameProbationNames(a, b []GroupProbation) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Group != b[i].Group {
			return false
		}
	}
	return true
}

// SetSelf sets the self block of this run's record (heap, private bytes,
// handles, tick time and their peaks). It is in memory only; the file picks it
// up at the next manifest write (manifestWriteEvery, an event, or the stop).
func (s *Store) SetSelf(st SelfStats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.m.Runs); n > 0 && s.m.Runs[n-1].ID == s.opt.RunID {
		cp := st
		s.m.Runs[n-1].Self = &cp
	}
}

// syncDueLocked says whether the sample just written must be fsynced now. At an
// interval of 30 s or more every sample is (a lost minute is a lost sample); at a
// shorter interval an fsync every few seconds would cost more than the sample, so
// it is every syncEveryN samples or syncEvery, and always on an hour roll and at
// Close.
func (s *Store) syncDueLocked(now time.Time) bool {
	if s.gapInterval >= syncPerSampleFrom {
		return true
	}
	return s.unsynced+1 >= syncEveryN || s.lastSync.IsZero() || now.Sub(s.lastSync) >= syncEvery || now.Before(s.lastSync)
}

// Append writes one sample as one line and updates the manifest in memory. The
// line is fsynced per the policy in syncDueLocked; the manifest file is written
// on an hour roll, a gap or an event, and its small progress file every manifestWriteEvery otherwise.
// causeHint names why a gap before this sample happened when the recorder knows
// (for example "disk-low"); otherwise a gap inside a run is "late". On a write
// error the file is cut back to its size before the write, so a half line is
// never left behind.
func (s *Store) Append(smp Sample, causeHint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	smp.T = smp.T.UTC().Truncate(time.Millisecond)
	smp.V = FormatVersion
	line, err := json.Marshal(smp)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	name := FileNameFor(smp.T)
	rolled := s.curN != name // an hour roll (or the first sample of a run)
	mustWrite := rolled
	repaired := s.checkFolderLocked(s.now(), &mustWrite)
	if err := s.openFileLocked(name); err != nil {
		return err
	}
	if rolled || repaired {
		s.unsynced = 0 // the roll or repair synced the file it left
	}
	before, err := s.cur.Seek(0, 2)
	if err != nil {
		// A handle whose drive went away stays dead after the drive is back. Kept, it would refuse every sample until the
		// hour rolls; closed, the next sample opens the file again (BL-1560).
		_ = s.cur.Close()
		s.cur, s.curN = nil, ""
		return err
	}
	if _, err := s.cur.Write(line); err != nil {
		s.rollbackLocked(before)
		return err
	}
	clock := s.now()
	if s.syncDueLocked(clock) {
		if err := s.cur.Sync(); err != nil {
			s.rollbackLocked(before)
			return err
		}
		s.unsynced, s.lastSync = 0, clock
	} else {
		s.unsynced++
	}

	// The sample is on disk; now the bookkeeping.
	// A sample is judged against the one written just before it, not against the newest time on record: after the
	// clock is set back, every sample until the clock passes the old newest time is "before the newest one", and one
	// event each would push everything else out of the event window and hide a real hole in that stretch (BL-1501).
	// The step back itself is the event, once; the detail still says how far behind the newest time it is.
	if !s.lastT.IsZero() {
		if smp.T.Before(s.lastT) {
			s.event(smp.T, EventClockBack, fmt.Sprintf("sample is %.1f s before the newest one", s.lastMax.Sub(smp.T).Seconds()))
			mustWrite = true
		} else {
			cause := causeHint
			if s.firstOfRun {
				cause = CauseCrash
				if s.priorClean {
					cause = CauseRestart
				}
			} else if cause == "" {
				cause = CauseLate
			}
			var g Gap
			var ok bool
			if s.firstOfRun {
				// A restart is judged against 1.5 x the interval the earlier run
				// was ticking at, not 3 x the new run's base.
				g, ok = gapOver(s.lastT, smp.T, RestartGapLimit(s.priorInterval), cause)
			} else {
				g, ok = GapBetween(s.lastT, smp.T, s.gapInterval, cause)
			}
			if ok {
				s.m.Gaps = append(s.m.Gaps, g)
				if len(s.m.Gaps) > maxGaps {
					s.m.Gaps = s.m.Gaps[len(s.m.Gaps)-maxGaps:]
				}
				mustWrite = true
			}
		}
	}
	s.firstOfRun = false
	s.lastT = smp.T
	if smp.T.After(s.lastMax) {
		s.lastMax = smp.T
	}
	e := s.entryLocked(name, smp.T)
	e.Bytes = before + int64(len(line))
	e.Samples++
	if e.Samples == 1 || smp.T.Before(e.First) {
		e.First = smp.T
	}
	if e.Samples == 1 || smp.T.After(e.Last) {
		e.Last = smp.T
	}
	if e.Samples == 1 {
		mustWrite = true
	}
	if s.m.FirstSample == nil || smp.T.Before(*s.m.FirstSample) {
		t := smp.T
		s.m.FirstSample = &t
	}
	if s.m.LastSample == nil || smp.T.After(*s.m.LastSample) {
		t := smp.T
		s.m.LastSample = &t
	}
	if mustWrite || s.needManifestWrite || s.lastWrite.IsZero() || clock.Before(s.lastWrite) {
		_ = s.writeManifestLocked(false)
	} else if clock.Sub(s.lastWrite) >= manifestWriteEvery && !s.writeProgressLocked() {
		_ = s.writeManifestLocked(false)
	}
	return nil
}

// rollbackLocked cuts the hour file back to size before, so a half-written line
// never stays in it. The file is opened for plain writing at the end (never
// O_APPEND): on Windows a handle opened with O_APPEND has no right to change the
// file's length, so Truncate on it is refused and the half line would stay and
// get the next sample glued onto it. If the handle still cannot truncate, the
// file is closed and cut by name; the next Append reopens it. When that fails
// too (the drive is gone), the cut is left for the reopening (BL-1564).
func (s *Store) rollbackLocked(before int64) {
	if err := s.cur.Truncate(before); err == nil {
		return
	}
	name := s.curN
	_ = s.cur.Close()
	s.cur, s.curN = nil, ""
	if err := os.Truncate(filepath.Join(s.dir, name), before); err != nil {
		s.cutN, s.cutAt = name, before
		// Fixed code only (C10): the file name, the folder path and the OS
		// error text must never reach the manifest, which ships in snapshots.
		s.event(s.now(), EventWriteFailed, codeWriteFailed)
	}
}

// entryLocked finds or adds the manifest entry of a file.
func (s *Store) entryLocked(name string, t time.Time) *FileEntry {
	for i := range s.m.Files {
		if s.m.Files[i].Name == name {
			return &s.m.Files[i]
		}
	}
	hour, _ := HourOfName(name)
	s.m.Files = append(s.m.Files, FileEntry{Name: name, Hour: hour})
	sortFiles(s.m.Files)
	for i := range s.m.Files {
		if s.m.Files[i].Name == name {
			return &s.m.Files[i]
		}
	}
	return nil
}

func (s *Store) stat(path string) (os.FileInfo, error) {
	if s.statFn != nil {
		return s.statFn(path)
	}
	return os.Stat(path)
}

func (s *Store) mkdirAll(path string, perm os.FileMode) error {
	if s.mkdirFn != nil {
		return s.mkdirFn(path, perm)
	}
	return os.MkdirAll(path, perm)
}

func (s *Store) folderCheckFailLocked(clock time.Time) {
	if !s.lastFolderErr.IsZero() && clock.Sub(s.lastFolderErr) < folderErrorEvery && !clock.Before(s.lastFolderErr) {
		return
	}
	s.lastFolderErr = clock
	s.event(clock, EventWriteFailed, codeWriteFailed)
}

func (s *Store) recordRepairEventLocked(clock time.Time, kind, detail string) {
	var last *time.Time
	var suppressed *int
	switch kind {
	case EventFileMissing:
		last = &s.lastFileMissing
		suppressed = &s.suppressedFileMissing
	case EventManifestRebuilt:
		last = &s.lastManifestRebuilt
		suppressed = &s.suppressedManifestRebuilt
	default:
		s.event(clock, kind, detail)
		return
	}
	if !last.IsZero() && clock.Sub(*last) < folderErrorEvery && !clock.Before(*last) {
		*suppressed++
		return
	}
	if *suppressed > 0 {
		detail = fmt.Sprintf("%s; %d earlier repairs suppressed", detail, *suppressed)
		*suppressed = 0
	}
	*last = clock
	s.event(clock, kind, detail)
}

// checkFolderLocked checks at most once every folderCheckEvery that the
// recording folder, manifest, and open hour file still exist, repairing what
// went missing so recording and status keep working. It returns true when the
// open hour file was synced and closed during repair.
func (s *Store) checkFolderLocked(clock time.Time, mustWrite *bool) bool {
	if !s.lastFolderCheck.IsZero() && clock.Sub(s.lastFolderCheck) < folderCheckEvery && !clock.Before(s.lastFolderCheck) {
		return false
	}
	s.lastFolderCheck = clock

	if _, err := s.stat(s.dir); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.folderCheckFailLocked(clock)
			return false
		}
		if s.cur != nil {
			_ = s.cur.Sync()
			_ = s.cur.Close()
			s.cur, s.curN = nil, ""
		}
		if err := s.mkdirAll(s.dir, 0o755); err != nil {
			s.folderCheckFailLocked(clock)
			return false
		}
		dropped, _ := s.reconcileQuiet(clock)
		detail := "recording folder was removed; created again"
		if dropped > 0 {
			detail = fmt.Sprintf("%s; %d earlier recording files were gone", detail, dropped)
		}
		detail += "; recording may have missed up to 10 seconds"
		s.recordRepairEventLocked(clock, EventFileMissing, detail)
		s.needManifestWrite = true
		*mustWrite = true
		return true
	}

	if _, err := s.stat(filepath.Join(s.dir, ManifestName)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			dropped, _ := s.reconcileQuiet(clock)
			detail := "manifest file was missing; written again from memory"
			if dropped > 0 {
				detail = fmt.Sprintf("%s; %d earlier recording files were gone", detail, dropped)
			}
			s.recordRepairEventLocked(clock, EventManifestRebuilt, detail)
			s.needManifestWrite = true
			*mustWrite = true
			_ = s.writeManifestLocked(false)
			if !s.manifestOK {
				s.folderCheckFailLocked(clock)
			}
		} else {
			s.folderCheckFailLocked(clock)
		}
	}

	repaired := false
	if s.cur != nil && s.curN != "" {
		if _, err := s.stat(filepath.Join(s.dir, s.curN)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				_ = s.cur.Sync()
				_ = s.cur.Close()
				s.cur, s.curN = nil, ""
				dropped, _ := s.reconcileQuiet(clock)
				detail := "recording file was missing"
				if dropped > 0 {
					detail = fmt.Sprintf("%s; %d earlier recording files were gone", detail, dropped)
				}
				detail += "; recording may have missed up to 10 seconds"
				s.recordRepairEventLocked(clock, EventFileMissing, detail)
				s.needManifestWrite = true
				*mustWrite = true
				repaired = true
			} else {
				s.folderCheckFailLocked(clock)
			}
		}
	}
	return repaired
}

func (s *Store) openFileLocked(name string) error {
	if s.cur != nil && s.curN == name {
		return nil
	}
	if s.cur != nil {
		_ = s.cur.Sync()
		_ = s.cur.Close()
		s.cur, s.curN = nil, ""
	}
	// Not O_APPEND, see rollbackLocked. Append seeks to the end before each write
	// and the store is the only writer.
	f, err := os.OpenFile(filepath.Join(s.dir, name), os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	s.cur, s.curN = recFile(f), name
	if s.wrapFile != nil {
		s.cur = s.wrapFile(f)
	}
	if s.cutN == name {
		if err := s.finishCutLocked(); err != nil {
			_ = s.cur.Close()
			s.cur, s.curN = nil, ""
			return err
		}
		s.cutN = ""
	}
	return nil
}

// finishCutLocked takes the rest of a failed write off the file just opened, so the next sample is not glued onto half a line and
// lost with it (BL-1564). When the file still cannot be cut, a line end closes the half line: readers skip a line that is no sample.
func (s *Store) finishCutLocked() error {
	end, err := s.cur.Seek(0, 2)
	if err != nil || end <= s.cutAt { // never made longer: the file may have been replaced or cut since
		return err
	}
	if s.cur.Truncate(s.cutAt) == nil {
		return nil
	}
	_, err = s.cur.Write([]byte{'\n'})
	return err
}

// manifestRetryPause is the one pause before the single retry of a manifest
// write that must land.
const manifestRetryPause = 20 * time.Millisecond

func (s *Store) pause(d time.Duration) {
	if s.sleep != nil {
		s.sleep(d)
		return
	}
	time.Sleep(d)
}

// writeManifestLocked rewrites the manifest through a temporary file and a
// rename. A remote reader holding the file open can make the rename fail on
// Windows; a write on the way is left for the next sample and a write that must
// land is retried once, so a reader never stops the recording. sync says the
// write must land (one retry, and the error is returned); the data is flushed
// to disk before the rename either way.
func (s *Store) writeManifestLocked(sync bool) error {
	s.m.normalize()
	s.m.Updated = s.now().UTC()
	// Compact JSON: the file is read by programs, and the indent was most of its
	// size at 30 days of hourly entries.
	data, err := json.Marshal(s.m)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, ManifestName)
	// The store lock is held here, so a pause stalls every reader (status
	// server, snapshot). A write made on the way (sync false) tries once: the
	// next sample tries again, as lastWrite is not moved by a failure. A write
	// that must land (start, stop, an event that cannot be lost) retries once
	// after a short pause, and never pauses after the last try.
	attempts := 1
	if sync {
		attempts = 2
	}
	var werr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			s.pause(manifestRetryPause)
		}
		// Always flushed before the rename (BL-1503): a rename can outlive a power loss that the bytes did not, which
		// leaves a manifest of the right length holding nothing, and with it the events, gaps and runs of the recording.
		// The file is small and is written on an event, an hour roll or every manifestWriteEvery, never per sample.
		if werr = manifestWriteFn(path, data, 0o644, true); werr == nil {
			s.manifestOK = true
			s.needManifestWrite = false
			s.lastWrite = s.now()
			s.fullSum = s.m.withoutProgressSum()
			s.countManifestWriteLocked(len(data))
			return nil
		}
	}
	s.manifestOK = false
	if sync {
		return werr
	}
	return nil
}

// manifestWriteFn writes the manifest file. Tests replace it to stand for a drive with no room left.
var manifestWriteFn = writeFileAtomicSync

func writeFileAtomicSync(path string, data []byte, perm os.FileMode, sync bool) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if sync {
		if err := tmp.Sync(); err != nil {
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// Remove deletes one recording file and its manifest entry. The file being
// written is never removed.
func (s *Store) Remove(name string) error { return s.remove(name, true) }

// fileEntries is a copy of the file entries only (housekeeping reads this once
// per pass instead of copying the whole manifest for every decision).
func (s *Store) fileEntries() []FileEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]FileEntry(nil), s.m.Files...)
}

// remove deletes one recording file and its entry; write says whether the
// manifest file is rewritten at once.
func (s *Store) remove(name string, write bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ValidFileName(name) {
		return errors.New("blackbox: not a recording file")
	}
	if name == s.curN {
		return ErrCurrentFile
	}
	rm := os.Remove
	if s.removeFile != nil {
		rm = s.removeFile
	}
	if err := rm(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.removeSummary(name) // the per-minute summary goes with its recording (BL-1009)
	kept := s.m.Files[:0]
	for _, f := range s.m.Files {
		if f.Name != name {
			kept = append(kept, f)
		} else {
			s.m.addRemovedLocked(f.Hour, s.now()) // the ledger: this hour was recorded, then removed
		}
	}
	s.m.Files = kept
	s.pruneGapsLocked()
	s.recomputeCoverage()
	if write {
		_ = s.writeManifestLocked(false)
	}
	return nil
}

// pruneGapsLocked drops gaps that lie wholly before the oldest remaining file.
func (s *Store) pruneGapsLocked() {
	if len(s.m.Files) == 0 {
		return
	}
	oldest := s.m.Files[0].Hour
	kept := s.m.Gaps[:0]
	for _, g := range s.m.Gaps {
		if !g.To.Before(oldest) {
			kept = append(kept, g)
		}
	}
	s.m.Gaps = kept
}

// Close ends the run cleanly: the last file is flushed and the manifest says
// stopped, with the reason.
func (s *Store) Close(reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		_ = s.cur.Sync()
		_ = s.cur.Close()
		s.cur, s.curN = nil, ""
	}
	now := s.now().UTC()
	if n := len(s.m.Runs); n > 0 && s.m.Runs[n-1].ID == s.opt.RunID {
		s.m.Runs[n-1].Stop, s.m.Runs[n-1].Reason = &now, reason
	}
	s.m.State = ManifestStopped
	return s.writeManifestLocked(true)
}

// Manifest returns a copy of the manifest as it stands.
func (s *Store) Manifest() Manifest {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.m
	// Empty, never nil, so a reader that marshals the copy still gets [].
	m.Files = append([]FileEntry{}, s.m.Files...)
	m.Gaps = append([]Gap{}, s.m.Gaps...)
	m.Events = append([]Event{}, s.m.Events...)
	m.Runs = append([]RunEntry{}, s.m.Runs...)
	for i := range m.Runs {
		if p := m.Runs[i].Self; p != nil {
			cp := *p
			m.Runs[i].Self = &cp
		}
	}
	if b := s.m.Budget; b != nil {
		cp := *b
		cp.Probation = append([]GroupProbation(nil), b.Probation...)
		m.Budget = &cp
	}
	return m
}

// CurrentFile is the name of the file being written ("" before the first
// sample).
func (s *Store) CurrentFile() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.curN
}

// PausedDiskLow says whether the manifest holds a pause for low disk space.
func (s *Store) PausedDiskLow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m.PausedDiskLow
}

// Dir is the recordings folder.
func (s *Store) Dir() string { return s.dir }

// ManifestWritable says whether the last manifest write worked.
func (s *Store) ManifestWritable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.manifestOK
}
