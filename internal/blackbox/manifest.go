package blackbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// ManifestName is the manifest file in the recordings folder.
const ManifestName = "manifest.json"

// States the manifest can hold. Running is written at start; Stopped is written
// only by a clean stop, so a manifest that still says running with an old last
// sample means the recorder ended without a clean stop.
const (
	ManifestRunning = "running"
	ManifestStopped = "stopped"
)

// Caps that keep the manifest small.
const (
	maxGaps   = 1000
	maxEvents = 200
	maxRuns   = 200
)

// FileEntry is one hourly NDJSON file.
type FileEntry struct {
	Name    string    `json:"name"`
	Hour    time.Time `json:"hour"` // start of the UTC hour the file covers
	Bytes   int64     `json:"bytes"`
	Samples int       `json:"samples"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

// RunEntry is one start of the recorder.
type RunEntry struct {
	ID      string     `json:"id"`
	Start   time.Time  `json:"start"`
	Version string     `json:"version"`
	Stop    *time.Time `json:"stop,omitempty"`
	Reason  string     `json:"reason,omitempty"` // "stopped", "crash", ...
	// Self is the Blackbox's own cost during this run (heap, private bytes,
	// handles, tick time, with peaks). Optional: absent in older manifests and in
	// a run that has not measured yet.
	Self *SelfStats `json:"self,omitempty"`
}

// Event is something worth knowing about the recording that is not a sample.
type Event struct {
	T      time.Time `json:"t"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

// Event kinds.
const (
	EventThrottled       = "throttled"
	EventScheduled       = "scheduled"
	EventClockJump       = "clock-jump"
	EventClockBack       = "clock-back"
	EventManifestRebuilt = "manifest-rebuilt"
	EventFileMissing     = "file-missing"
	EventFileRepaired    = "file-repaired"
	EventPausedDiskLow   = "paused-disk-low"
	EventResumed         = "resumed"
	EventHousekeeping    = "housekeeping"
	EventCollectFailed   = "collect-failed"
	EventWriteFailed     = "write-failed"
	// The repeat and recovered events of a collect or write failure (W-03). The
	// first failure keeps its own event above; while the failure goes on, one
	// still-failing event is raised at most every failureEventEvery, and one
	// recovered event closes it. Their detail is fixed keys and numbers only:
	// "code=<fixed code> rounds=<n>" and "rounds=<n> seconds=<n>".
	EventCollectStillFailing = "collect-still-failing"
	EventCollectRecovered    = "collect-recovered"
	EventWriteStillFailing   = "write-still-failing"
	EventWriteRecovered      = "write-recovered"
	// The host read (RV-BB-1): a round whose CPU, memory, disk, network and process
	// read was slow still records the groups, and these events say so, the same way
	// as the failure events above (first, still, recovered).
	EventHostSlow         = "host-slow"
	EventHostStillSlow    = "host-still-slow"
	EventHostRecovered    = "host-recovered"
	EventSettingsRestart  = "settings-applied"
	EventSettingsFallback = "settings-fallback"
	// EventEventsQueryFallback (R-10) is noted when the event service refused the structured event query for a channel and a
	// fallback form opened instead. Detail is a fixed code "<form>:<channel>": form is per-row or flat (eventsQueryForm), channel
	// is 1 (System) or 2 (Application). In the flat form only the original storage, WAS and crash rows are read.
	EventEventsQueryFallback = "events-query-fallback"
	// EventDiagStopped (RV-BB-12) is raised when the diagnostics file could be
	// neither moved nor emptied, so it stopped being written to keep it small.
	// The detail is the fixed code "diag-log-stuck".
	EventDiagStopped = "diag-log-stopped"
	// EventDiagResumed closes it: the diagnostics file could be moved or emptied
	// again and is written to again. The detail is the fixed code "diag-log-ok".
	EventDiagResumed = "diag-log-resumed"
	// EventSQLWaiting (BL-1104) is raised once when the SQL reader has been unable
	// to reach SQL Server for a long run of tries; EventSQLRecovered closes it.
	EventSQLWaiting   = "sql-waiting"
	EventSQLRecovered = "sql-recovered"
	// EventRestart is written at every start that follows an earlier run. The
	// detail is a fixed code: "after-stop" (the earlier run stopped cleanly) or
	// "after-crash" (it did not). It is recorded even when the hole is too short
	// to be a gap, so a restart is always visible.
	EventRestart = "restart"
	// EventCrashed is written at a start that finds a crash file an earlier run
	// left (RV-BB-10). One event per start; the detail is "crashes=<n> at=<UTC time>".
	EventCrashed = "recorder-crashed"
)

// Restart event details.
const (
	RestartAfterStop  = "after-stop"
	RestartAfterCrash = "after-crash"
)

// How often the manifest is written to disk when nothing else asks for it (an
// event, a gap, an hour roll, an interval change, a stop). The in-memory
// manifest is always current, and that is what the status server serves. The
// periodic write only brings per-file counts and the run's own figures up to
// date: the samples are in the hour files, which the next start reads again when
// the manifest is behind them, and a folder reader takes the newest sample time
// from the file itself (freshLast). So it is rare, because it is the whole file
// (BL-1676).
const manifestWriteEvery = 10 * time.Minute

// Manifest is manifest.json: what the folder holds and how complete it is. The
// file is rewritten whole through a temporary file and a rename, so a reader
// sees either the old or the new one.
type Manifest struct {
	Format          int    `json:"format"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Host            string `json:"host"`
	IntervalSeconds int    `json:"intervalSeconds"`
	// EffectiveIntervalSeconds is the interval the recorder is actually ticking
	// at after the light budget widens or steps back (0 when never set, e.g. an
	// older manifest or a run without a budget). IntervalSeconds stays the
	// configured base; readers judge lateness against the effective interval
	// when it is present so a widened cadence is not mistaken for running late.
	EffectiveIntervalSeconds int `json:"effectiveIntervalSeconds,omitempty"`
	// Budget is the state the light budget settled on (effective interval, groups
	// on probation), kept so a restart does not start over. Optional.
	Budget      *BudgetState `json:"budget,omitempty"`
	Created     time.Time    `json:"created"`
	Updated     time.Time    `json:"updated"`
	State       string       `json:"state"`
	FirstSample *time.Time   `json:"firstSample,omitempty"`
	LastSample  *time.Time   `json:"lastSample,omitempty"`
	Runs        []RunEntry   `json:"runs"`
	Files       []FileEntry  `json:"files"`
	Gaps        []Gap        `json:"gaps"`
	Events      []Event      `json:"events"`
	Probe       Probe        `json:"probe"`
	// PausedDiskLow is true while recording is paused because the drive is almost
	// full (RV-BB-9). It is stored, not worked out from the event list: that list
	// holds at most maxEvents and, when full, drops the oldest repeat events first
	// and then the oldest of any kind (trimEvents), so after enough later events
	// the pause event is gone while recording is still paused. PausedSince is when the pause
	// began. Both are absent in a manifest an older recorder wrote (resolvePaused
	// fills them from the events once), and an older reader ignores them.
	PausedDiskLow bool      `json:"pausedDiskLow,omitempty"`
	PausedSince   time.Time `json:"pausedSince,omitzero"`
	// Removed is the ledger of hours whose recording file was removed from this folder (housekeeping by age, size or free space, or an
	// owner removal), as merged spans of whole UTC hours, oldest first. It is kept apart from Events (at most 200, see trimEvents) so that a reader can
	// prove an hour was recorded and then removed. Only removals made by a recorder that writes the ledger are in it (see RemovedSince).
	Removed []RemovedSpan `json:"removed,omitempty"`
	// RemovedSince is when this folder began keeping the ledger. An hour removed before it is not in Removed.
	RemovedSince time.Time `json:"removedSince,omitzero"`
}

// resolvePaused fills the stored pause from the event list when the manifest
// holds none (an older recorder wrote it, or the drive was never full). The
// newest of the pause and resume events wins. A manifest that already stores a
// pause is left as it is, so the answer no longer depends on the event window.
func (m *Manifest) resolvePaused() {
	if m.PausedDiskLow || !m.PausedSince.IsZero() {
		return
	}
	for i := len(m.Events) - 1; i >= 0; i-- {
		switch m.Events[i].Kind {
		case EventPausedDiskLow:
			m.PausedDiskLow, m.PausedSince = true, m.Events[i].T
			return
		case EventResumed:
			return
		}
	}
}

// ErrNewerFormat is returned when the manifest was written by a newer recorder.
// The store refuses to touch such a folder.
var ErrNewerFormat = errors.New("blackbox: the recordings folder was written by a newer version")

var fileNameRe = regexp.MustCompile(`^bb-(\d{4})(\d{2})(\d{2})-(\d{2})\.ndjson$`)

// FileNameFor is the hourly file that holds a sample taken at t.
func FileNameFor(t time.Time) string {
	return "bb-" + t.UTC().Format("20060102-15") + ".ndjson"
}

// HourOfName reads the hour a recording file name stands for.
func HourOfName(name string) (time.Time, bool) {
	if !fileNameRe.MatchString(name) {
		return time.Time{}, false
	}
	h, err := time.Parse("bb-20060102-15", name[:len(name)-len(".ndjson")])
	if err != nil {
		return time.Time{}, false
	}
	return h.UTC(), true
}

// ValidFileName says whether name is one of the recording files, for downloads.
func ValidFileName(name string) bool {
	_, ok := HourOfName(name)
	return ok
}

// Coverage is the span from the first to the last sample.
func (m Manifest) Coverage() (first, last time.Time, ok bool) {
	if m.FirstSample == nil || m.LastSample == nil {
		return time.Time{}, time.Time{}, false
	}
	return *m.FirstSample, *m.LastSample, true
}

// CadenceSeconds is the interval the recorder actually ticks at: the effective
// interval when the manifest carries one (>0), else the configured base, else
// the fixed default. Readers that integrate a per-second rate over time must
// use this rather than IntervalSeconds alone: the light budget widens and
// narrows the cadence while the configured base stays put (W12-02). It is a
// single latest value, so a reader reconstructing historical cadence changes
// still needs the observed sample times, not this field alone.
func (m Manifest) CadenceSeconds() int {
	if m.EffectiveIntervalSeconds > 0 {
		return m.EffectiveIntervalSeconds
	}
	if m.IntervalSeconds > 0 {
		return m.IntervalSeconds
	}
	return DefaultIntervalSecond
}

// TotalBytes is the size of the recording files.
func (m Manifest) TotalBytes() int64 {
	var n int64
	for _, f := range m.Files {
		n += f.Bytes
	}
	return n
}

// SampleCount is the number of samples in the recording files.
func (m Manifest) SampleCount() int {
	n := 0
	for _, f := range m.Files {
		n += f.Samples
	}
	return n
}

// readManifest reads the manifest in dir. A missing file is os.ErrNotExist.
func readManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("blackbox: manifest unreadable: %w", err)
	}
	if m.Format > FormatVersion {
		return Manifest{}, ErrNewerFormat
	}
	if m.Format < 1 {
		return Manifest{}, errors.New("blackbox: manifest has no format version")
	}
	m.normalize()
	m.resolvePaused()
	if b, err := os.ReadFile(filepath.Join(dir, ManifestProgressName)); err == nil { //nolint:gosec // a fixed name in the recordings folder
		m.applyProgress(b)
	}
	return m, nil
}

// normalize turns nil lists into empty ones, so the manifest always marshals
// them as [] and never as null (readers that expect an array must not break on
// a manifest an older recorder wrote with null).
func (m *Manifest) normalize() {
	if m.Runs == nil {
		m.Runs = []RunEntry{}
	}
	if m.Files == nil {
		m.Files = []FileEntry{}
	}
	if m.Gaps == nil {
		m.Gaps = []Gap{}
	}
	if m.Events == nil {
		m.Events = []Event{}
	}
}

// ReadManifest reads the manifest of a recordings folder, for readers.
func ReadManifest(dir string) (Manifest, error) { return readManifest(dir) }

// LatestRun returns the last run entry the store wrote, or false when the manifest has no runs.
// The store closes or crash-marks the last entry and appends a new one for each start, so the last entry is the latest run even when the clock was stepped back.
func (m Manifest) LatestRun() (RunEntry, bool) {
	if len(m.Runs) == 0 {
		return RunEntry{}, false
	}
	return m.Runs[len(m.Runs)-1], true
}

// sortFiles orders entries oldest first.
func sortFiles(files []FileEntry) {
	sort.Slice(files, func(i, j int) bool { return files[i].Hour.Before(files[j].Hour) })
}

// nearestExisting walks up from path to the first folder that exists, so the
// free space of a folder that is not made yet can still be asked.
func nearestExisting(path string) string {
	p := filepath.Clean(path)
	for {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// RemovedSpan is a run of whole UTC hours whose recording files were removed: From is the start of the first hour, To the end of the last
// (From inclusive, To exclusive).
type RemovedSpan struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// maxRemovedSpans bounds the ledger. Removals are oldest first, so spans merge into one run in practice; if the bound is ever hit the
// OLDEST span is dropped and RemovedSince moves to its end: a reader then treats older hours as unproven, never as proven.
const maxRemovedSpans = 512

// addRemovedLocked records one removed hour in the ledger, merging it into a neighbouring span.
func (m *Manifest) addRemovedLocked(hour time.Time, now time.Time) {
	hour = hour.UTC().Truncate(time.Hour)
	end := hour.Add(time.Hour)
	if m.RemovedSince.IsZero() {
		m.RemovedSince = now.UTC()
	}
	for i := range m.Removed {
		sp := &m.Removed[i]
		if !hour.Before(sp.From) && hour.Before(sp.To) {
			return
		}
		if sp.To.Equal(hour) {
			sp.To = end
			m.mergeRemovedLocked()
			return
		}
		if sp.From.Equal(end) {
			sp.From = hour
			m.mergeRemovedLocked()
			return
		}
	}
	m.Removed = append(m.Removed, RemovedSpan{From: hour, To: end})
	sort.Slice(m.Removed, func(i, j int) bool { return m.Removed[i].From.Before(m.Removed[j].From) })
	m.mergeRemovedLocked()
	if len(m.Removed) > maxRemovedSpans {
		m.RemovedSince = m.Removed[0].To
		m.Removed = append([]RemovedSpan(nil), m.Removed[1:]...)
	}
}

func (m *Manifest) mergeRemovedLocked() {
	sort.Slice(m.Removed, func(i, j int) bool { return m.Removed[i].From.Before(m.Removed[j].From) })
	out := m.Removed[:0]
	for _, sp := range m.Removed {
		if n := len(out); n > 0 && !sp.From.After(out[n-1].To) {
			if sp.To.After(out[n-1].To) {
				out[n-1].To = sp.To
			}
			continue
		}
		out = append(out, sp)
	}
	m.Removed = out
}
