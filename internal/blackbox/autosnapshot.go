package blackbox

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Row 108 (BL-697): the recorder makes a small bundle (MakeBundle) by itself when something goes wrong, so the evidence is kept
// before housekeeping or a person removes it. It is off unless a trigger is switched on in "autoSnapshot" of blackbox.json.
//
// The rules that keep it harmless:
//   - The tick only looks at the sample it already has and remembers what it saw. The bundle is made on a goroutine of its own,
//     one at a time, reading no faster than autoBytesPerSecond.
//   - Triggers that come together make one bundle: it starts autoDebounce after the first and names them all. For autoCooldown
//     after an attempt, whether it worked or not, new triggers are only counted (HeldBack), so a storm cannot make a second one.
//   - Free space is read first. A bundle that could leave the recordings drive near its limit is not made, and the reason is kept.
//   - At most autoKeep bundles and autoKeepBytes in all; the oldest goes. Only a file with the automatic name AND with triggers in
//     the list beside it is ever removed, so a person's own bundle never is.
//   - What was already seen is kept in a small file, so a restart does not fire again on it. A trigger that is switched on starts
//     from what is true then: old dumps and drives that are already short do not count.
//
// Limits, stated plainly: a service that restarts while the recorder is stopped is not seen. "SQL blocking" means that Windows'
// own counter of blocked processes was above zero in every reading for that long; it cannot say that it was the same block.

// CapAutoSnapshot is the capability of a recorder that reads "autoSnapshot" from blackbox.json.
const CapAutoSnapshot = "auto.snapshot"

// SupportsAutoSnapshot says whether a recorder that reported these capabilities reads "autoSnapshot". The default-off collectors
// web.iisroutes and host.tcpports came with it.
func SupportsAutoSnapshot(capabilities []string) bool {
	return slices.Contains(capabilities, CapAutoSnapshot)
}

// Trigger words, a closed set.
const (
	AutoCrashDump      = "crash-dump"
	AutoServiceRestart = "service-restart"
	AutoLowDisk        = "low-disk"
	AutoSQLBlocking    = "sql-blocking"
)

// AutoTriggers is every trigger word, in the order they are shown.
func AutoTriggers() []string {
	return []string{AutoCrashDump, AutoServiceRestart, AutoLowDisk, AutoSQLBlocking}
}

const (
	autoKeep           = 5
	autoKeepBytes      = 500 << 20
	autoMaxBytes       = 100 << 20 // unpacked size of one, so five always fit autoKeepBytes
	autoSince          = time.Hour
	autoDebounce       = time.Minute
	autoCooldown       = 30 * time.Minute
	autoTooLate        = time.Hour // a trigger older than the window of the bundle is not worth one
	autoBytesPerSecond = 4 << 20
	autoStopWait       = 3 * time.Second
	autoMaxItems       = 10
	autoMaxTriggers    = 6
	autoLowMargin      = 5.0 // points above minFreePercent at which a drive counts as low: before the recorder itself has to pause
	autoLowClear       = 7.0 // points above it at which it no longer does
	autoClockSlack     = 2 * time.Minute

	autoDefaultBlockingMinutes = 5
	autoMaxBlockingMinutes     = 120

	autoStateFile     = "auto-snapshots.json"
	autoStateMaxBytes = 64 << 10
	autoPrefix        = "auto-"
)

var autoNameRe = regexp.MustCompile(`^auto-\d{8}-\d{6}(-\d{1,3})?$`)

// AutoSnapshotSettings is the "autoSnapshot" block of blackbox.json. Every trigger is off unless it is named true.
type AutoSnapshotSettings struct {
	CrashDump      bool `json:"crashDump,omitempty"`
	ServiceRestart bool `json:"serviceRestart,omitempty"`
	LowDisk        bool `json:"lowDisk,omitempty"`
	SQLBlocking    bool `json:"sqlBlocking,omitempty"`
	// SQLBlockingMinutes is how long SQL Server must report blocked processes without a break: 1 to 120, 5 when absent.
	SQLBlockingMinutes int `json:"sqlBlockingMinutes,omitempty"`
}

func (s AutoSnapshotSettings) validate() error {
	if s.SQLBlockingMinutes < 0 || s.SQLBlockingMinutes > autoMaxBlockingMinutes {
		return invalidf(`"autoSnapshot.sqlBlockingMinutes" must be 1 to %d`, autoMaxBlockingMinutes)
	}
	return nil
}

func (s *AutoSnapshotSettings) flag(trigger string) *bool {
	switch trigger {
	case AutoCrashDump:
		return &s.CrashDump
	case AutoServiceRestart:
		return &s.ServiceRestart
	case AutoLowDisk:
		return &s.LowDisk
	case AutoSQLBlocking:
		return &s.SQLBlocking
	}
	return nil
}

// AutoSnapshotOn lists the triggers that are on.
func (c Config) AutoSnapshotOn() []string {
	var out []string
	if c.AutoSnapshot != nil {
		for _, t := range AutoTriggers() {
			if *c.AutoSnapshot.flag(t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// AutoSnapshotBlockingMinutes is the time limit of the SQL blocking trigger.
func (c Config) AutoSnapshotBlockingMinutes() int {
	if c.AutoSnapshot != nil && c.AutoSnapshot.SQLBlockingMinutes > 0 {
		return c.AutoSnapshot.SQLBlockingMinutes
	}
	return autoDefaultBlockingMinutes
}

// autoSource is the collector each trigger reads. Low disk needs none: the free space is always read.
var autoSource = map[string]string{AutoCrashDump: "host.dumps", AutoServiceRestart: "host.services", AutoSQLBlocking: "sql.host"}

// autoNotWatched lists the triggers that are on but cannot fire, because the collector they read is off.
func autoNotWatched(c Config) []string {
	var out []string
	for _, t := range c.AutoSnapshotOn() {
		id := autoSource[t]
		off := id != "" && !c.CollectorOn(id)
		if t == AutoSQLBlocking && !off {
			fields, restricted := c.SQLHostCounterFields()
			off = restricted && !slices.Contains(fields, "processesBlocked")
		}
		if off {
			out = append(out, t)
		}
	}
	return out
}

// AutoTrigger is one thing that set a bundle off.
type AutoTrigger struct {
	Kind string `json:"kind"`
	// Subject is the service name, the drive letter, the SQL Server instance or the crashed program, when it is a plain word.
	Subject string `json:"subject,omitempty"`
}

// Results of an attempt, a closed set.
const (
	AutoMade    = "made"
	AutoSkipped = "skipped" // on purpose, to protect the drive or because there was nothing to keep
	AutoFailed  = "failed"
)

// Reasons only an automatic bundle has, beside the SnapshotReason words.
const (
	autoReasonLate        = "recorder-was-stopped" // the trigger is older than the window of the bundle
	autoReasonInterrupted = "interrupted"          // the recorder ended while it was being made
)

// AutoSnapshot is one automatic bundle, or one that was not made.
type AutoSnapshot struct {
	At       time.Time     `json:"at"`
	Triggers []AutoTrigger `json:"triggers"`
	Result   string        `json:"result"`
	Reason   string        `json:"reason,omitempty"`
	Name     string        `json:"name,omitempty"`  // of the zip in the snapshots folder, without .zip
	Bytes    int64         `json:"bytes,omitempty"` // of the zip
	// HeldBack is how many more triggers came in the quiet time after it and made no bundle of their own.
	HeldBack int `json:"heldBack,omitempty"`
	// Gone says the file is no longer there: removed to stay under the limit, or by a person.
	Gone bool `json:"gone,omitempty"`
}

// AutoSnapshotStatus is the "autoSnapshots" part of /status and of `status`.
type AutoSnapshotStatus struct {
	On                 []string       `json:"on"` // the triggers that are on
	SQLBlockingMinutes int            `json:"sqlBlockingMinutes,omitempty"`
	NotWatched         []string       `json:"notWatched,omitempty"` // on, but the collector they read is off
	Unreadable         bool           `json:"unreadable,omitempty"` // the list could not be read, so an empty one does not mean none
	Items              []AutoSnapshot `json:"items"`                // newest first, at most 10
}

// autoState is the file the recorder keeps: what it has already seen, and the last attempts.
type autoState struct {
	Version  int       `json:"version"`
	Known    []string  `json:"known,omitempty"` // triggers whose starting point was taken
	DumpMark time.Time `json:"dumpMark"`        // newest dump already accounted for
	Low      []string  `json:"low,omitempty"`   // drives that are low and have fired
	// Drives are the other drives whose starting point was taken, each on its own first reading: a drive that shows up
	// later and is already short is where it started, not news.
	Drives []string `json:"drives,omitempty"`
	// Partials are half bundles of an interrupted run that could not be removed yet; each is tried again until it is gone.
	Partials  []string       `json:"partials,omitempty"`
	Blocked   []string       `json:"blocked,omitempty"`
	Pending   []AutoTrigger  `json:"pending,omitempty"`
	PendingAt time.Time      `json:"pendingAt"`
	Making    string         `json:"making,omitempty"` // the bundle being written, to clean up after a crash
	MakingAt  time.Time      `json:"makingAt"`
	Items     []AutoSnapshot `json:"items,omitempty"`
}

func (s autoState) clone() autoState {
	s.Known, s.Low, s.Blocked, s.Pending = slices.Clone(s.Known), slices.Clone(s.Low), slices.Clone(s.Blocked), slices.Clone(s.Pending)
	s.Drives, s.Partials = slices.Clone(s.Drives), slices.Clone(s.Partials)
	s.Items = slices.Clone(s.Items)
	return s
}

func autoStatePath(folder string) string { return filepath.Join(folder, SnapshotsDir, autoStateFile) }

// readAutoState reads the state file: a plain small file only. A missing one is an empty state.
func readAutoState(folder string) (autoState, error) {
	var st autoState
	path := autoStatePath(folder)
	raw, err := readSmallPlain(path, autoStateMaxBytes)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return autoState{}, err
	}
	st.Items = cleanAutoItems(st.Items)
	return st, nil
}

func readSmallPlain(path string, limit int64) ([]byte, error) {
	if fi, err := os.Lstat(filepath.Dir(path)); err != nil {
		return nil, err
	} else if fi.Mode().Type() != os.ModeDir {
		return nil, errSnapshotsLink
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, errors.New("not a small plain file")
	}
	f, err := os.Open(path) //nolint:gosec // a fixed or checked name in the recordings folder
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}

var autoReasons = []string{string(SnapDriveFull), string(SnapFileOpen), string(SnapOther), string(SnapTooBig), string(SnapNoRecordings),
	string(SnapNoReading), string(SnapStopped), autoReasonLate, autoReasonInterrupted}

func cleanAutoTriggers(in []AutoTrigger) []AutoTrigger {
	out := []AutoTrigger{}
	for _, t := range in {
		if !slices.Contains(AutoTriggers(), t.Kind) || len(out) >= autoMaxTriggers {
			continue
		}
		if !safeServiceName(t.Subject) {
			t.Subject = ""
		}
		out = append(out, t)
	}
	return out
}

func cleanAutoItems(in []AutoSnapshot) []AutoSnapshot {
	out := []AutoSnapshot{}
	for _, it := range in[:min(len(in), autoMaxItems)] {
		if !slices.Contains([]string{AutoMade, AutoSkipped, AutoFailed}, it.Result) {
			continue
		}
		if it.Reason != "" && !slices.Contains(autoReasons, it.Reason) {
			it.Reason = string(SnapOther)
		}
		if !autoNameRe.MatchString(it.Name) {
			it.Name = ""
		}
		it.At, it.Triggers = it.At.UTC(), cleanAutoTriggers(it.Triggers)
		it.Bytes, it.HeldBack = max(0, it.Bytes), max(0, it.HeldBack)
		out = append(out, it)
	}
	return out
}

// CleanAutoSnapshots rebuilds the block from its closed words, for a door that got it from a recorder on another server.
func CleanAutoSnapshots(in *AutoSnapshotStatus) *AutoSnapshotStatus {
	if in == nil {
		return nil
	}
	known := func(list []string) []string {
		out := []string{}
		for _, t := range AutoTriggers() {
			if slices.Contains(list, t) {
				out = append(out, t)
			}
		}
		return out
	}
	out := &AutoSnapshotStatus{On: known(in.On), Unreadable: in.Unreadable, Items: cleanAutoItems(in.Items)}
	if m := in.SQLBlockingMinutes; m >= 1 && m <= autoMaxBlockingMinutes {
		out.SQLBlockingMinutes = m
	}
	if n := known(in.NotWatched); len(n) > 0 {
		out.NotWatched = n
	}
	return out
}

// ReadAutoSnapshots is the automatic snapshots of a recordings folder, for every door. It only reads. nil when no trigger is on
// and none was ever made.
func ReadAutoSnapshots(cfg Config) *AutoSnapshotStatus {
	st, err := readAutoState(cfg.Folder)
	on := cfg.AutoSnapshotOn()
	if len(on) == 0 && len(st.Items) == 0 {
		return nil
	}
	out := &AutoSnapshotStatus{On: append([]string{}, on...), NotWatched: autoNotWatched(cfg), Unreadable: err != nil, Items: append([]AutoSnapshot{}, st.Items...)}
	if slices.Contains(on, AutoSQLBlocking) {
		out.SQLBlockingMinutes = cfg.AutoSnapshotBlockingMinutes()
	}
	for i, it := range out.Items {
		if it.Result == AutoMade {
			_, lerr := os.Lstat(filepath.Join(cfg.Folder, SnapshotsDir, it.Name+".zip"))
			out.Items[i].Gone = errors.Is(lerr, os.ErrNotExist)
		}
	}
	return out
}

var autoTriggerWords = map[string]string{
	AutoCrashDump: "a new crash dump", AutoServiceRestart: "a watched service restarted", AutoLowDisk: "a drive low on space", AutoSQLBlocking: "long SQL blocking",
}

var autoReasonWords = map[string]string{
	string(SnapDriveFull): "the recordings drive is short of space", string(SnapFileOpen): "a recording could not be opened",
	string(SnapOther): "it could not be written", string(SnapTooBig): "the last hour of recordings is larger than an automatic snapshot may be",
	string(SnapNoRecordings): "there were no recordings of the last hour", string(SnapNoReading): "the free space could not be read",
	string(SnapStopped): "the recorder was stopping", autoReasonLate: "the recorder was stopped for more than an hour after the trigger",
	autoReasonInterrupted: "the recorder ended while it was being made",
}

// AutoSnapshotLines is the one text form of the automatic snapshots for every door.
func AutoSnapshotLines(s *AutoSnapshotStatus) []string {
	if s == nil {
		return nil
	}
	on := "off"
	if len(s.On) > 0 {
		var words []string
		for _, t := range s.On {
			w := autoTriggerWords[t]
			if t == AutoSQLBlocking && s.SQLBlockingMinutes > 0 {
				w += " (" + strconv.Itoa(s.SQLBlockingMinutes) + " minutes)"
			}
			words = append(words, w)
		}
		on = "on for " + strings.Join(words, ", ")
	}
	lines := []string{"Automatic snapshots: " + on}
	for _, t := range s.NotWatched {
		lines = append(lines, "  Cannot fire: "+autoTriggerWords[t]+". The collector it reads ("+autoSource[t]+") is off or does not read it.")
	}
	if s.Unreadable {
		lines = append(lines, "  The list of automatic snapshots could not be read, so none being listed does not mean none was made.")
	} else if len(s.Items) == 0 {
		lines = append(lines, "  None yet.")
	}
	for _, it := range s.Items {
		var why []string
		for _, t := range it.Triggers {
			w := autoTriggerWords[t.Kind]
			if t.Subject != "" {
				w += " (" + t.Subject + ")"
			}
			why = append(why, w)
		}
		l := "  " + it.At.UTC().Format("2006-01-02 15:04:05Z") + "  " + it.Result + "  " + strings.Join(why, ", ")
		if it.Name != "" {
			l += "  " + it.Name + ".zip, " + mb(nonNeg(it.Bytes))
		}
		if it.Reason != "" {
			l += "  because " + autoReasonWords[it.Reason]
		}
		if it.Gone {
			l += "  (no longer there)"
		}
		if it.HeldBack > 0 {
			l += "  (" + strconv.Itoa(it.HeldBack) + " more in the quiet time after it)"
		}
		lines = append(lines, l)
	}
	return lines
}

// autoFile is one automatic bundle on disk.
type autoFile struct {
	name  string
	bytes int64
}

// listAutoFiles finds the automatic bundles in the snapshots folder, oldest first: the automatic name and, in the list beside the
// zip, the triggers only the recorder writes. A person's bundle has none, whatever it is called.
func listAutoFiles(dir string) []autoFile {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []autoFile
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), ".manifest.json")
		if !ok || !autoNameRe.MatchString(name) || !e.Type().IsRegular() {
			continue
		}
		raw, err := readSmallPlain(filepath.Join(dir, e.Name()), 1<<20)
		var man BundleManifest
		if err != nil || json.Unmarshal(raw, &man) != nil || len(man.Triggers) == 0 {
			continue
		}
		f := autoFile{name: name, bytes: int64(len(raw))}
		if fi, err := os.Lstat(filepath.Join(dir, name+".zip")); err == nil {
			if !fi.Mode().IsRegular() {
				continue
			}
			f.bytes += fi.Size()
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// removeAutoFile removes the zip first: when a reader holds it open, the list stays beside it and it is found again next time.
func removeAutoFile(dir, name string) bool {
	if err := os.Remove(filepath.Join(dir, name+".zip")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false
	}
	return os.Remove(filepath.Join(dir, name+".manifest.json")) == nil
}

// pruneAuto removes the oldest automatic bundles over the limits, never the one called keep.
func pruneAuto(dir, keep string) (removed int) {
	files := listAutoFiles(dir)
	var total int64
	for _, f := range files {
		total += f.bytes
	}
	left := len(files)
	for _, f := range files {
		if left <= autoKeep && total <= autoKeepBytes {
			break
		}
		if f.name != keep && removeAutoFile(dir, f.name) {
			left, total, removed = left-1, total-f.bytes, removed+1
		}
	}
	return removed
}

// removeAutoSnapshots removes every automatic bundle and the state file (uninstall with the recordings).
func removeAutoSnapshots(dir string) (n int) {
	for _, f := range listAutoFiles(dir) {
		if removeAutoFile(dir, f.name) {
			n++
		}
	}
	_ = os.Remove(filepath.Join(dir, autoStateFile))
	return n
}

type blockRun struct{ since, last time.Time }

// autoSnap watches the samples and makes the bundles. nil does nothing.
type autoSnap struct {
	cfg  Config
	disk DiskSpace
	diag *DiagLog
	make func(Config, time.Time, BundleOptions) (BundleResult, error)
	on   []string
	stop chan struct{}

	// The tick goroutine's alone.
	restarts map[string]uint32
	blocking map[string]blockRun

	mu      sync.Mutex // guards the rest; never held over a file
	st      autoState
	dirty   bool
	unsaved bool // the last save failed
	held    int  // triggers that came while a bundle was being made
	closed  bool
	running chan struct{} // closed when the work in flight ends; nil when none is
}

func newAutoSnap(cfg Config, disk DiskSpace, diag *DiagLog) *autoSnap {
	on := cfg.AutoSnapshotOn()
	if len(on) == 0 {
		return nil
	}
	a := &autoSnap{cfg: cfg, disk: disk, diag: diag, make: MakeBundle, on: on, stop: make(chan struct{}),
		restarts: map[string]uint32{}, blocking: map[string]blockRun{}}
	st, err := readAutoState(cfg.Folder)
	if err != nil {
		diag.Line("auto-snapshot", "state", "unreadable") // starts over: only what is new from now on counts
	}
	st.Version = 1
	// A trigger that was off is forgotten, so switching it on again starts from what is true then.
	st.Known = slices.DeleteFunc(st.Known, func(t string) bool { return !slices.Contains(on, strings.TrimSuffix(t, "-others")) })
	st.Pending = cleanAutoTriggers(st.Pending)
	if !slices.Contains(on, AutoLowDisk) {
		st.Drives = nil
	}
	st.Drives = st.Drives[:min(len(st.Drives), autoMaxDrives)]
	dir := filepath.Join(cfg.Folder, SnapshotsDir)
	st.Partials = retryPartials(dir, st.Partials)
	if autoNameRe.MatchString(st.Making) {
		it, left := settleMaking(dir, st)
		st.addItem(it)
		st.Pending = nil
		if left {
			// The half bundle is still there (something holds it): it stays on record until its removal succeeds.
			st.Partials = append(st.Partials, st.Making)
			st.Partials = st.Partials[max(0, len(st.Partials)-autoMaxPartials):]
		}
	}
	st.Making = ""
	a.st, a.dirty = st, true
	return a
}

// settleMaking says how a bundle ended that was being made when the recorder ended. The list beside the zip is written last: a
// complete one is a finished bundle, and an empty or missing one is a half bundle of ours, which is removed. left says the
// half bundle could not be removed.
func settleMaking(dir string, st autoState) (it AutoSnapshot, left bool) {
	it = AutoSnapshot{At: st.MakingAt, Triggers: st.Pending, Result: AutoFailed, Reason: autoReasonInterrupted}
	for _, f := range listAutoFiles(dir) {
		if fi, err := os.Lstat(filepath.Join(dir, st.Making+".zip")); f.name == st.Making && err == nil {
			it.Result, it.Reason, it.Name, it.Bytes = AutoMade, "", f.name, fi.Size()
			return it, false
		}
	}
	return it, !removePartial(dir, st.Making)
}

// autoMaxPartials bounds the half bundles kept on record, and autoMaxDrives the drives with a starting point.
const (
	autoMaxPartials = 4
	autoMaxDrives   = 32
)

// removePartial removes a half bundle of ours (the list beside the zip is empty, or there is none and the zip is empty).
// gone is false only when such a half bundle is still there after the try.
func removePartial(dir, name string) (gone bool) {
	man, err := os.Lstat(filepath.Join(dir, name+".manifest.json"))
	zip, zerr := os.Lstat(filepath.Join(dir, name+".zip"))
	if (err == nil && man.Mode().IsRegular() && man.Size() == 0) || (errors.Is(err, os.ErrNotExist) && zerr == nil && zip.Size() == 0) {
		if removeAutoFile(dir, name) {
			return true
		}
		_, err = os.Lstat(filepath.Join(dir, name+".manifest.json"))
		_, zerr = os.Lstat(filepath.Join(dir, name+".zip"))
		return errors.Is(err, os.ErrNotExist) && errors.Is(zerr, os.ErrNotExist)
	}
	return true
}

// retryPartials tries again to remove the half bundles on record and returns the ones still there. A name that is not an
// automatic bundle's is dropped unread: the state file is only a file.
func retryPartials(dir string, names []string) []string {
	var left []string
	for _, name := range names {
		if autoNameRe.MatchString(name) && !removePartial(dir, name) && len(left) < autoMaxPartials {
			left = append(left, name)
		}
	}
	return left
}

func (s *autoState) addItem(it AutoSnapshot) {
	s.Items = append([]AutoSnapshot{it}, s.Items...)
	s.Items = s.Items[:min(len(s.Items), autoMaxItems)]
}

func (a *autoSnap) has(trigger string) bool { return slices.Contains(a.on, trigger) }

// firstLook says this trigger was only just switched on, and takes its starting point. Called with the lock held.
func (a *autoSnap) firstLook(trigger string) bool {
	if slices.Contains(a.st.Known, trigger) {
		return false
	}
	a.st.Known, a.dirty = append(a.st.Known, trigger), true
	return true
}

// fire notes one trigger. Called with the lock held.
func (a *autoSnap) fire(now time.Time, kind, subject string) {
	if !safeServiceName(subject) {
		subject = ""
	}
	if a.st.Making != "" {
		a.held++
		return
	}
	a.dirty = true
	if len(a.st.Pending) == 0 && len(a.st.Items) > 0 {
		if since := now.Sub(a.st.Items[0].At); since > -autoCooldown && since < autoCooldown {
			a.st.Items[0].HeldBack++
			return
		}
	}
	t := AutoTrigger{Kind: kind, Subject: subject}
	if len(a.st.Pending) == 0 {
		a.st.PendingAt = now
	}
	if !slices.Contains(a.st.Pending, t) && len(a.st.Pending) < autoMaxTriggers {
		a.st.Pending = append(a.st.Pending, t)
	}
}

// drive judges one drive for the low disk trigger. Called with the lock held.
func (a *autoSnap) drive(now time.Time, name string, free float64, first bool) {
	limit := float64(a.cfg.MinFreePercent)
	i := slices.Index(a.st.Low, name)
	switch {
	case i < 0 && free < limit+autoLowMargin:
		a.st.Low, a.dirty = append(a.st.Low, name), true
		if !first {
			a.fire(now, AutoLowDisk, name)
		}
	case i >= 0 && free >= limit+autoLowClear:
		a.st.Low, a.dirty = slices.Delete(a.st.Low, i, i+1), true
	}
}

const (
	autoRecordingDrive = "recordings" // the recordings drive when it has no letter to name it by
)

// tick runs every round, also while the recorder is paused: the recordings drive, and the work that is due.
func (a *autoSnap) tick(now time.Time, free float64, freeKnown bool) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.has(AutoLowDisk) && freeKnown {
		name := RecordingLetter(a.cfg.Folder)
		if name == "" {
			name = autoRecordingDrive
		}
		a.drive(now, name, free, a.firstLook(AutoLowDisk))
	}
	if a.closed || a.running != nil {
		return
	}
	due := len(a.st.Pending) > 0 && (now.Sub(a.st.PendingAt) >= autoDebounce || now.Before(a.st.PendingAt))
	if !due && !a.dirty {
		return
	}
	done := make(chan struct{})
	a.running = done
	go a.work(now, due, done)
}

// sample looks at one round's readings. It only compares and remembers; it never waits and never touches a file.
func (a *autoSnap) sample(now time.Time, s *Sample) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.has(AutoCrashDump) {
		if a.firstLook(AutoCrashDump) || a.st.DumpMark.After(now.Add(autoClockSlack)) {
			a.st.DumpMark = now
		}
		if s.Dumps != nil {
			newest := DumpEntry{MTime: a.st.DumpMark}
			for _, d := range s.Dumps.Dumps {
				if d.MTime.After(newest.MTime) && !d.MTime.After(now.Add(autoClockSlack)) {
					newest = d
				}
			}
			if newest.MTime.After(a.st.DumpMark) {
				a.st.DumpMark = newest.MTime
				a.fire(now, AutoCrashDump, newest.Target)
			}
		}
	}
	if a.has(AutoServiceRestart) {
		a.firstLook(AutoServiceRestart)
		if s.Services != nil {
			for _, r := range s.Services.Items {
				// The count starts at 0 in every run, so the first look only sets what later ones compare with.
				if prev, seen := a.restarts[r.Name]; seen && r.Restarts > prev {
					a.fire(now, AutoServiceRestart, r.Name)
				}
				a.restarts[r.Name] = r.Restarts
			}
		}
	}
	if a.has(AutoLowDisk) && len(s.Volumes) > 0 {
		for _, v := range s.Volumes {
			if v.D == RecordingLetter(a.cfg.Folder) {
				continue
			}
			// The starting point is per drive: one that is first read later (it was unreadable, or was just attached) and
			// is already short must not fire. A drive past the bound never gets one and so never fires.
			first := !slices.Contains(a.st.Drives, v.D)
			if first && len(a.st.Drives) < autoMaxDrives {
				a.st.Drives, a.dirty = append(a.st.Drives, v.D), true
			}
			a.drive(now, v.D, v.P, first)
		}
	}
	if a.has(AutoSQLBlocking) && s.SQLHost != nil {
		a.firstLook(AutoSQLBlocking)
		for _, in := range s.SQLHost.Instances {
			if in.ProcessesBlocked != nil {
				a.blocked(now, in.Instance, *in.ProcessesBlocked >= 1)
			}
		}
	}
}

// blocked follows one SQL Server instance. A stretch with no reading is unknown, so the time starts again after it.
func (a *autoSnap) blocked(now time.Time, inst string, is bool) {
	i := slices.Index(a.st.Blocked, inst)
	if !is {
		delete(a.blocking, inst)
		if i >= 0 {
			a.st.Blocked, a.dirty = slices.Delete(a.st.Blocked, i, i+1), true
		}
		return
	}
	b, ok := a.blocking[inst]
	if gap := now.Sub(b.last); !ok || gap < 0 || gap > max(2*time.Minute, 3*a.cfg.CollectorEvery(autoSource[AutoSQLBlocking])) {
		b.since = now
	}
	b.last = now
	a.blocking[inst] = b
	if i < 0 && now.Sub(b.since) >= time.Duration(a.cfg.AutoSnapshotBlockingMinutes())*time.Minute {
		a.st.Blocked = append(a.st.Blocked, inst) // once per block, also after a restart
		a.fire(now, AutoSQLBlocking, inst)
	}
}

// work is the one job in flight: it writes what was seen and, when due, makes the bundle.
func (a *autoSnap) work(now time.Time, due bool, done chan struct{}) {
	defer func() {
		if p := recover(); p != nil {
			a.diag.Line("auto-snapshot", "result", "panic")
		}
		a.mu.Lock()
		if a.st.Making != "" { // it did not come back from the bundle
			a.finish(now, BundleResult{}, errors.New("panic"))
		}
		a.running = nil
		a.mu.Unlock()
		close(done)
	}()
	a.mu.Lock()
	partials := slices.Clone(a.st.Partials)
	a.mu.Unlock()
	if len(partials) > 0 { // a half bundle that could not be removed at the start: tried again here, off the tick
		left := retryPartials(filepath.Join(a.cfg.Folder, SnapshotsDir), partials)
		a.mu.Lock()
		if len(left) != len(a.st.Partials) {
			a.st.Partials, a.dirty = left, true
		}
		a.mu.Unlock()
	}
	if !due {
		a.save()
		return
	}
	name := autoPrefix + now.UTC().Format("20060102-150405")
	a.mu.Lock()
	trigs := slices.Clone(a.st.Pending)
	if now.Sub(a.st.PendingAt) > autoTooLate {
		a.st.addItem(AutoSnapshot{At: now.UTC(), Triggers: trigs, Result: AutoSkipped, Reason: autoReasonLate})
		a.st.Pending, a.dirty = nil, true
		a.mu.Unlock()
		a.save()
		return
	}
	a.st.Making, a.st.MakingAt, a.dirty = name, now.UTC(), true
	a.mu.Unlock()
	a.save()

	res, err := a.make(a.cfg, now, BundleOptions{Since: autoSince, Out: name, Disk: a.disk, Triggers: trigs, MaxBytes: autoMaxBytes,
		KeepFreePercent: float64(a.cfg.MinFreePercent) + 1, BytesPerSecond: autoBytesPerSecond, Stop: a.stop})
	a.mu.Lock()
	it := a.finish(now, res, err)
	a.mu.Unlock()
	removed := 0
	if err == nil {
		removed = pruneAuto(filepath.Join(a.cfg.Folder, SnapshotsDir), it.Name)
	}
	a.save()
	a.diag.Line("auto-snapshot", "result", it.Result, "reason", it.Reason, "trigger", trigs[0].Kind, "removed", removed)
}

// finish records how the bundle ended. Called with the lock held.
func (a *autoSnap) finish(now time.Time, res BundleResult, err error) AutoSnapshot {
	it := AutoSnapshot{At: now.UTC(), Triggers: a.st.Pending, Result: AutoMade, HeldBack: a.held}
	a.held = 0
	if err == nil {
		it.Name, it.Bytes = strings.TrimSuffix(filepath.Base(res.Path), ".zip"), res.ZipBytes
	} else {
		it.Result, it.Reason = AutoFailed, string(SnapOther)
		var se *SnapshotError
		if errors.As(err, &se) {
			it.Reason = string(se.Reason)
		}
		switch SnapshotReason(it.Reason) {
		case SnapDriveFull, SnapNoReading, SnapNoRecordings, SnapTooBig:
			it.Result = AutoSkipped
		}
	}
	a.st.addItem(it)
	a.st.Pending, a.st.Making, a.dirty = nil, "", true
	return it
}

// save writes the state when it changed. A failure is said once and tried again next round; the recording never depends on it.
func (a *autoSnap) save() {
	a.mu.Lock()
	if !a.dirty {
		a.mu.Unlock()
		return
	}
	a.dirty = false
	st := a.st.clone()
	a.mu.Unlock()
	raw, err := json.Marshal(st)
	if err == nil {
		_, err = makeSnapshotsDir(a.cfg.Folder)
	}
	if err == nil {
		err = writeFileAtomic(autoStatePath(a.cfg.Folder), raw, 0o644)
	}
	a.mu.Lock()
	said := a.unsaved
	a.unsaved = err != nil
	a.dirty = a.dirty || err != nil // tried again next round
	a.mu.Unlock()
	if err != nil && !said {
		a.diag.Line("auto-snapshot", "state", "not-saved")
	}
}

// close stops a bundle in flight (nothing of it is left behind) and writes the last state. It waits a short time at most.
func (a *autoSnap) close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	running := a.running
	a.mu.Unlock()
	close(a.stop)
	if running != nil {
		t := time.NewTimer(autoStopWait)
		defer t.Stop()
		select {
		case <-running:
		case <-t.C:
			return // the next start cleans up what is left
		}
	}
	a.save()
}
