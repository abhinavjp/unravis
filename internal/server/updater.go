package server

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/update"
	"api-audit-explorer/internal/version"
)

// The auto-updater's checker (docs/auto-updater/SPEC.md sections 6 and 7). It only finds out whether a newer, signed release
// exists. It downloads nothing and installs nothing; those are later slices and always wait for a click.

const (
	// A release candidate looks every 30 minutes; a stable build every 6 hours (a stable fleet does not need to chase a day's work,
	// and a pause still reaches it because the last look before a start is made fresh).
	updateDefaultMinutesRC     = 30
	updateDefaultMinutesStable = 360
	updateMinMinutes           = 5
	updateMaxMinutes           = 7 * 24 * 60
	updateSettingsLimit        = 4 * 1024
)

// updateFirstDelay is the wait before the first check after start; a variable only so a test can shorten it.
var updateFirstDelay = 60 * time.Second

// UpdaterSettings is what the person can change. A new install checks automatically: every 30 minutes (release candidate) or every 6 hours (stable).
type UpdaterSettings struct {
	Auto            bool `json:"auto"`
	IntervalMinutes int  `json:"intervalMinutes"`
	// ApplyAuto lets a verified update be applied by itself while nobody is using the app (default on).
	ApplyAuto bool `json:"applyAuto"`
}

// Updater owns the background check, its settings file and the last answer.
type Updater struct {
	dir     string
	fetcher *update.Fetcher
	channel string // channel of this build; "" for a development build

	mu          sync.Mutex
	settings    UpdaterSettings
	last        update.Result
	checked     time.Time
	haveLast    bool
	failures    int
	wake        chan struct{}
	checkMu     sync.Mutex       // one check at a time
	avail       *update.Manifest // newest verified newer release; a later failed check does not erase it
	dl          *update.Downloader
	launch      Launcher
	silent      Launcher // starts the setup program without a window (see updater_auto.go)
	silentOpen  Launcher // the same, for Apply now: the new version also opens its page (nil: use silent)
	canSilently func() bool
	busy        func() bool
	presence    Presence
	mcp         Presence
	inflight    atomic.Int32
	busyMu      sync.Mutex
	extraBusy   []func() bool
	powerMu     sync.RWMutex
	powerTouch  func()
	auto        autoState
	resultDir   string // where the setup program leaves the result of an unattended update
	inst        installState
	clock       func() time.Time // nil: the real clock; a test sets it to move time without sleeping
	setupAlive  func() bool      // a setup program this app started still runs (update.SetupRunning); nil: the time limit alone decides
	saveMu      sync.Mutex       // one settings save at a time
	rnd         *rand.Rand
}

// NewUpdater reads the saved settings from dir (created on first save). keys are the public keys this program trusts.
func NewUpdater(dir string, keys []update.Key) *Updater {
	u := &Updater{
		dir:  dir,
		wake: make(chan struct{}, 1),
		rnd:  rand.New(rand.NewSource(time.Now().UnixNano())),
		// A launch is not given up on while the setup program it started still runs, however long it takes (BL-621, expireStaleLaunch).
		setupAlive: update.SetupRunning,
	}
	if v, err := update.ParseVersion(version.Version); err == nil {
		u.channel = update.ChannelOf(v)
	}
	u.settings = UpdaterSettings{Auto: true, IntervalMinutes: defaultUpdateMinutes(u.channel), ApplyAuto: true}
	u.fetcher = &update.Fetcher{
		Keys: keys, Build: u.channel, Current: version.Version,
		StatePath: filepath.Join(dir, "state.json"),
	}
	u.loadSettings()
	return u
}

func (u *Updater) settingsPath() string { return filepath.Join(u.dir, "settings.json") }

func (u *Updater) loadSettings() {
	fi, err := os.Stat(u.settingsPath())
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > updateSettingsLimit {
		return
	}
	b, err := os.ReadFile(u.settingsPath())
	if err != nil {
		return
	}
	s := UpdaterSettings{Auto: true, IntervalMinutes: defaultUpdateMinutes(u.channel), ApplyAuto: true}
	if json.Unmarshal(b, &s) != nil {
		return
	}
	if cleaned, err := cleanUpdaterSettings(s, defaultUpdateMinutes(u.channel)); err == nil {
		u.settings = cleaned
	} else {
		u.settings.Auto = s.Auto // keep the on/off choice; only the bad interval falls back to the default
	}
}

// defaultUpdateMinutes is the check interval of a channel: stable 6 hours, anything else 30 minutes.
func defaultUpdateMinutes(channel string) int {
	if channel == update.ChannelStable {
		return updateDefaultMinutesStable
	}
	return updateDefaultMinutesRC
}

func cleanUpdaterSettings(s UpdaterSettings, def int) (UpdaterSettings, error) {
	if s.IntervalMinutes == 0 {
		s.IntervalMinutes = def
	}
	if s.IntervalMinutes < updateMinMinutes || s.IntervalMinutes > updateMaxMinutes {
		return s, errors.New("the check interval must be between 5 minutes and 7 days")
	}
	return s, nil
}

// errSettingsInvalid marks a refusal that is the person's input, not a failure to save (the screen answers 400, not 500).
type errSettingsInvalid struct{ error }

// SettingsPatch is a change to the settings: a field left nil keeps its current value.
type SettingsPatch struct {
	Auto            *bool `json:"auto"`
	IntervalMinutes *int  `json:"intervalMinutes"`
	ApplyAuto       *bool `json:"applyAuto"`
}

func (p SettingsPatch) applyTo(s UpdaterSettings) UpdaterSettings {
	if p.Auto != nil {
		s.Auto = *p.Auto
	}
	if p.IntervalMinutes != nil {
		s.IntervalMinutes = *p.IntervalMinutes
	}
	if p.ApplyAuto != nil {
		s.ApplyAuto = *p.ApplyAuto
	}
	return s
}

// SetSettings validates, saves and applies new settings. A failed save is an error: the person sees that the choice was not kept.
func (u *Updater) SetSettings(s UpdaterSettings) (UpdaterSettings, error) {
	return u.change(func(UpdaterSettings) UpdaterSettings { return s })
}

// PatchSettings merges a partial change into the current settings and saves the result. The read, the merge and the write happen under
// one lock, so two requests that change different fields both keep their change.
func (u *Updater) PatchSettings(p SettingsPatch) (UpdaterSettings, error) {
	return u.change(p.applyTo)
}

// change reads the current settings, builds the new ones with next, validates, saves and applies them, all under saveMu.
func (u *Updater) change(next func(UpdaterSettings) UpdaterSettings) (UpdaterSettings, error) {
	u.saveMu.Lock()
	defer u.saveMu.Unlock()
	s, err := cleanUpdaterSettings(next(u.currentSettings()), defaultUpdateMinutes(u.channel))
	if err != nil {
		return s, errSettingsInvalid{err}
	}
	b, _ := json.Marshal(s)
	if err := os.MkdirAll(u.dir, 0o700); err != nil {
		return s, errors.New("could not save the update settings")
	}
	tmp, err := os.CreateTemp(u.dir, ".settings-*")
	if err != nil {
		return s, errors.New("could not save the update settings")
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return s, errors.New("could not save the update settings")
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return s, errors.New("could not save the update settings")
	}
	if err := tmp.Close(); err != nil {
		return s, errors.New("could not save the update settings")
	}
	if err := os.Rename(tmp.Name(), u.settingsPath()); err != nil {
		return s, errors.New("could not save the update settings")
	}
	u.mu.Lock()
	u.settings = s
	u.mu.Unlock()
	select { // wake the loop so a new interval or an off switch applies now
	case u.wake <- struct{}{}:
	default:
	}
	return s, nil
}

// Settings returns the current settings.
func (u *Updater) Settings() UpdaterSettings {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.settings
}

// UpdateStatus is what the screens show.
type UpdateStatus struct {
	Status          string `json:"status"` // latest, available, unreachable, unverified, dev or none (no check has run yet)
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	URL             string `json:"url"`
	Channel         string `json:"channel"`
	CheckedAt       string `json:"checkedAt"`
	Auto            bool   `json:"auto"`
	IntervalMinutes int    `json:"intervalMinutes"`
	// CanInstall is true when this build can download and start the installer (Windows). Install is the state of that step.
	CanInstall bool         `json:"canInstall"`
	Install    *InstallInfo `json:"install,omitempty"`
	// ApplyAuto: a verified update is applied by itself while nobody uses the app. InUse: the app counts as in use now.
	ApplyAuto bool `json:"applyAuto"`
	InUse     bool `json:"inUse"`
	// Result is what the last unattended update did, until the person dismisses it.
	Result *UpdateNotice `json:"result,omitempty"`
	// Held is plain words when a newer release exists but the publisher is holding it back (paused, withdrawn, staged rollout).
	Held string `json:"held,omitempty"`
	// ReturnSecret is set by the server only in a reply whose Install says "launched" (page_returned.go).
	ReturnSecret string `json:"returnSecret,omitempty"`
}

// UpdateNotice is the plain-words result of an update nobody watched.
type UpdateNotice struct {
	Outcome string `json:"outcome"` // done, rolled-back or failed
	From    string `json:"from"`
	To      string `json:"to"`
	Message string `json:"message"`
}

// Status is the last known answer plus the settings. It makes no network call.
func (u *Updater) Status() UpdateStatus {
	// The result file is read before the lock is taken: a slow disk must not hold up the check loop and the minute tick.
	lastRes := u.readApplyResult()
	u.expireStaleLaunch(lastRes) // a "launched" that never got a result becomes "ready" again (RV-SUP-1)
	u.mu.Lock()
	defer u.mu.Unlock()
	st := UpdateStatus{Status: "none", Current: version.Version, Channel: u.channel, Auto: u.settings.Auto, IntervalMinutes: u.settings.IntervalMinutes, ApplyAuto: u.settings.ApplyAuto, InUse: u.InUse()}
	if lastRes != nil {
		st.Result = &UpdateNotice{Outcome: lastRes.Outcome, From: lastRes.From, To: lastRes.To, Message: lastRes.Message}
	}
	if n := u.launchTimeoutNote(lastRes); n != nil {
		st.Result = n // newer than an earlier run's note on disk: it is about the launch that just timed out
	}
	if u.channel == "" {
		st.Status = "dev"
		return st
	}
	if !u.haveLast {
		return st
	}
	st.CheckedAt = u.checked.UTC().Format(time.RFC3339)
	switch u.last.Status {
	case update.StatusAvailable:
		if m := u.validAvail(); m != nil {
			u.fillAvailable(&st, m)
		} else {
			st.Status = "unreachable" // the signed answer has expired; the next check replaces it
		}
	case update.StatusLatest:
		st.Status = "latest"
		if u.last.Held {
			st.Held = u.last.Detail
		}
	case update.StatusRejected:
		st.Status = "unverified"
	case update.StatusDev:
		st.Status = "dev"
	default:
		st.Status = "unreachable"
	}
	// A run nobody watched that ended badly: the bar must not go on saying "being applied".
	if st.Result != nil && st.Result.Outcome != "done" && st.Install != nil && st.Install.State == "launched" && st.Install.Version == st.Result.To && u.resultIsFromThisLaunch(lastRes) {
		c := *st.Install
		c.State, c.Error = "failed", st.Result.Message
		st.Install = &c
	}
	// An update found earlier stays on offer while a later check fails: it was verified, and the file may already be downloaded.
	if st.Status == "unreachable" || st.Status == "unverified" {
		if m := u.validAvail(); m != nil {
			u.fillAvailable(&st, m)
		}
	}
	return st
}

// checkOnce runs one check and stores the answer. Only one runs at a time, so the timer and the button never overlap.
// ok is false when ctx ended first (nothing is stored then).
func (u *Updater) checkOnce(ctx context.Context) (res update.Result, ok bool) {
	u.checkMu.Lock()
	defer u.checkMu.Unlock()
	res = u.fetcher.Check(ctx)
	if ctx.Err() != nil {
		return res, false
	}
	// A version that failed to run on this PC and was rolled back is not offered again (docs/auto-updater/SPEC.md section 9).
	// Only that exact version is skipped; the next one is offered as usual.
	if res.Status == update.StatusAvailable && res.Manifest != nil && (&update.Tracker{StateDir: u.dir}).Skipped(res.Manifest.Version) {
		res.Status, res.Manifest = update.StatusLatest, nil
	}
	u.mu.Lock()
	u.last, u.checked, u.haveLast = res, time.Now(), true
	switch res.Status {
	case update.StatusAvailable:
		u.avail = res.Manifest
	case update.StatusLatest, update.StatusDev:
		u.avail = nil
	}
	if res.Backoff {
		u.failures++
	} else {
		u.failures = 0
	}
	keep := u.validAvail()
	u.mu.Unlock()
	u.noteCheck(keep)
	return res, true
}

// fillAvailable fills st for a verified newer release. Call with u.mu held.
func (u *Updater) fillAvailable(st *UpdateStatus, m *update.Manifest) {
	st.Status = "available"
	st.CanInstall = u.channel != "" && u.dl != nil && u.launch != nil
	if m != nil {
		st.Latest = m.Version
		st.Install = u.installInfo(m.Version)
		// Built here from the signed version, never taken from the feed.
		st.URL = "https://github.com/abhinavjp/unravis/releases/tag/v" + m.Version
	}
}

// CheckNow runs one check at once (the "Check for updates" button) and returns the new status.
func (u *Updater) CheckNow(ctx context.Context) UpdateStatus {
	u.checkOnce(ctx)
	return u.Status()
}

// Run is the background loop. It does nothing for a development build and while checking is switched off. It stops when ctx ends.
func (u *Updater) Run(ctx context.Context) {
	if u.channel == "" {
		return
	}
	delay := updateFirstDelay
	var nextAt time.Time // when the next check was planned (kept while off, so a server-requested wait survives off and on)
	wasOff := !u.currentSettings().Auto
	if !wasOff {
		nextAt = time.Now().Add(delay)
	}
	for {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-u.wake:
			timer.Stop()
			// The settings changed. Keep a wait the server asked for; otherwise follow the new interval.
			st := u.currentSettings()
			u.mu.Lock()
			failures := u.failures
			u.mu.Unlock()
			switch {
			case !st.Auto:
				delay, wasOff = 24*time.Hour, true
			case wasOff:
				wasOff = false
				delay = updateFirstDelay // just turned on
				if wait := time.Until(nextAt); failures > 0 && wait > delay {
					delay = wait // the feed asked us to wait: off and on does not skip that
				}
				nextAt = time.Now().Add(delay)
			default:
				remaining := time.Until(nextAt)
				if remaining < time.Second {
					remaining = time.Second
				}
				if iv := time.Duration(st.IntervalMinutes) * time.Minute; failures == 0 && iv < remaining {
					remaining = iv
				}
				delay = remaining
				nextAt = time.Now().Add(delay)
			}
			continue
		case <-timer.C:
		}
		st := u.currentSettings()
		if !st.Auto {
			delay, wasOff = 24*time.Hour, true
			continue
		}
		res, ok := u.checkOnce(ctx)
		if !ok {
			return
		}
		u.mu.Lock()
		failures := u.failures
		u.mu.Unlock()
		delay = update.NextDelay(time.Duration(st.IntervalMinutes)*time.Minute, failures, res.RetryIn, u.rnd)
		nextAt = time.Now().Add(delay)
	}
}

func (u *Updater) currentSettings() UpdaterSettings {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.settings
}

// resultIsFromThisLaunch says the note on disk was written after the last successful launch, so it is that run's, not an earlier one's.
func (u *Updater) resultIsFromThisLaunch(r *update.ApplyResult) bool {
	if r == nil {
		return false
	}
	u.inst.mu.Lock()
	defer u.inst.mu.Unlock()
	return !u.inst.launchedAt.IsZero() && r.At.After(u.inst.launchedAt)
}
