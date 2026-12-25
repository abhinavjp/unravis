package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// LastKnownGoodSuffix is appended to the settings path for the last settings
// file that loaded cleanly.
const LastKnownGoodSuffix = ".lkg"

// LastKnownGoodAfter is how long the service must keep running before the
// loaded settings are promoted to last-known-good.
const LastKnownGoodAfter = 90 * time.Second

const (
	primaryLoadAttempts    = 3
	fallbackLoopbackNotice = " The status port listens on this PC only until the settings are fixed."
)

var (
	startRetryPause    = 200 * time.Millisecond
	startRetryHook     func(attempt int)
	driveExists        = func(root string) bool { _, err := os.Stat(root); return err == nil }
	degradedBaseConfig = Default
	degradedFolder     = func() string { return ChooseFolder(driveExists) }
	degradedNow        = time.Now
)

// StartSettings holds the settings loaded for a service start, whether a
// fallback copy was used, and any error from reading the primary file.
type StartSettings struct {
	Config     Config
	FellBackTo string
	LoadErr    error
	// SecureCopy, when set, runs after PromoteWhenHealthy kept the settings: the write replaces the file, which drops the SQL service's read
	// entry (BL-1104). It runs even when the bytes were the same, so a copy kept by an older version gets the entry too.
	SecureCopy func() error
}

// LoadStartSettings loads the startup settings from path using
// LoadConfigWithFallback. On a fallback start, Bind is clamped to DefaultBind
// so a loopback hardening change is not undone. If every saved copy fails and
// the primary file exists, it falls back to DegradedStartSettings when safe.
func LoadStartSettings(path string) (StartSettings, error) {
	cfg, fellBackTo, loadErr, err := LoadConfigWithFallback(path)
	if err != nil {
		if s, ok := DegradedStartSettings(path, loadErr); ok {
			return s, nil
		}
		return StartSettings{LoadErr: loadErr}, err
	}
	if fellBackTo != "" {
		cfg.Bind = DefaultBind
	}
	return StartSettings{
		Config:     cfg,
		FellBackTo: fellBackTo,
		LoadErr:    loadErr,
	}, nil
}

// degradedManifestMaxAge is how recently the recordings folder's manifest must have been written for it to count as the folder in use
// (a recorder rewrites it every few minutes). An old manifest may belong to a host that moved to another folder.
const degradedManifestMaxAge = 7 * 24 * time.Hour

// DegradedStartSettings builds a safe default StartSettings when path exists
// but could not be read or validated and every saved copy also failed. It
// succeeds only when the chosen default recordings folder holds a manifest
// that was written recently. The name and interval come from that manifest.
// Housekeeping is set to its widest limits (365 days, 10000 GB) so a start on
// defaults never deletes recordings made under the real settings; the free
// space rule still protects the drive.
func DegradedStartSettings(path string, loadErr error) (StartSettings, bool) {
	if errors.Is(loadErr, os.ErrNotExist) {
		return StartSettings{}, false
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return StartSettings{}, false
	}
	cfg := degradedBaseConfig()
	cfg.Folder = degradedFolder()
	info, err := os.Stat(cfg.Folder)
	if err != nil || !info.IsDir() {
		return StartSettings{}, false
	}
	raw, err := os.ReadFile(filepath.Join(cfg.Folder, ManifestName))
	if err != nil {
		return StartSettings{}, false
	}
	var m Manifest
	if json.Unmarshal(raw, &m) != nil || m.Updated.IsZero() || degradedNow().Sub(m.Updated) > degradedManifestMaxAge {
		return StartSettings{}, false
	}
	name := m.Name
	if name == "" || len(name) > maxNameLen || !nameRe.MatchString(name) {
		name, _ = os.Hostname()
	}
	if name == "" || len(name) > maxNameLen || !nameRe.MatchString(name) {
		name = "this-pc"
	}
	cfg.Name = name
	cfg.Bind = DefaultBind
	cfg.KeepDays = maxKeepDays
	cfg.MaxGB = maxMaxGB
	if m.IntervalSeconds > 0 {
		kept := cfg.IntervalSeconds
		cfg.IntervalSeconds = m.IntervalSeconds
		if cfg.Validate() != nil {
			cfg.IntervalSeconds = kept // only the allowed steps are kept; anything else goes back to the default
		}
	}
	if err := cfg.Validate(); err != nil {
		return StartSettings{}, false
	}
	return StartSettings{
		Config:     cfg,
		FellBackTo: "defaults",
		LoadErr:    loadErr,
	}, true
}

// PromoteWhenHealthy schedules WriteLastKnownGood(path, s.Config) after after
// when s is a primary start (FellBackTo == "") and running() is still true.
// Any write error is passed to report as a fixed sentence. The returned stop
// function cancels the timer and is safe to call more than once.
func (s StartSettings) PromoteWhenHealthy(path string, after time.Duration, running func() bool, report func(string)) (stop func()) {
	if s.FellBackTo != "" {
		return func() {}
	}
	t := time.AfterFunc(after, func() {
		if running != nil && !running() {
			return
		}
		if err := WriteLastKnownGood(path, s.Config); err != nil && report != nil {
			msg := "The settings that worked could not be kept as a copy (last-known-good)."
			if reason := PlainReason(err); reason != "" {
				msg += " " + reason
			}
			report(msg)
			return
		}
		s.secureCopy(report)
	})
	return func() {
		t.Stop()
	}
}

// secureCopy runs SecureCopy and reports a failure as a fixed sentence.
func (s StartSettings) secureCopy(report func(string)) {
	if s.SecureCopy == nil {
		return
	}
	if err := s.SecureCopy(); err != nil && report != nil {
		report("The SQL service could not be given read access to the last settings that worked.")
	}
}

// KeepFirstCopy makes the last-known-good copy when there is none yet and secures the one that is there. It does nothing on a fallback start.
func (s StartSettings) KeepFirstCopy(path string, report func(string)) {
	if s.FellBackTo != "" {
		return
	}
	if _, err := EnsureLastKnownGood(path, s.Config); err != nil {
		if report != nil {
			msg := "The settings that worked could not be kept as a copy (last-known-good)."
			if reason := PlainReason(err); reason != "" {
				msg += " " + reason
			}
			report(msg)
		}
		return
	}
	s.secureCopy(report)
}

// LoadConfigWithFallback loads the settings file at path, retrying the primary
// file up to 3 attempts with a short pause between attempts. If loading or
// validation still fails, it keeps that error as loadErr and tries path+".lkg",
// path+".bak", and TrustedPublicConfigPath() in order (the copy only when its folder passes the administrator-only check). It never writes or deletes any
// file.
func LoadConfigWithFallback(path string) (cfg Config, fellBackTo string, loadErr error, err error) {
	for attempt := 0; attempt < primaryLoadAttempts; attempt++ {
		if attempt > 0 {
			if startRetryPause > 0 {
				time.Sleep(startRetryPause)
			}
			if startRetryHook != nil {
				startRetryHook(attempt)
			}
		}
		cfg, loadErr = LoadConfig(path)
		if loadErr == nil {
			return cfg, "", nil, nil
		}
	}
	candidates := []struct {
		kind string
		path string
	}{
		{kind: "lkg", path: path + LastKnownGoodSuffix},
		{kind: "bak", path: path + ".bak"},
	}
	if p := TrustedPublicConfigPath(); p != "" {
		candidates = append(candidates, struct {
			kind string
			path string
		}{kind: "this-pc", path: p})
	}
	for _, cand := range candidates {
		if c, cerr := LoadConfig(cand.path); cerr == nil {
			return c, cand.kind, loadErr, nil
		}
	}
	return Config{}, "", loadErr, loadErr
}

// EnsureLastKnownGood writes cfg to path+LastKnownGoodSuffix when that copy does
// not yet exist, returning true if it wrote the file. When a copy already
// exists, it does nothing and returns false, nil.
func EnsureLastKnownGood(path string, cfg Config) (wrote bool, err error) {
	lkgPath := path + LastKnownGoodSuffix
	if _, err := os.Stat(lkgPath); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := WriteLastKnownGood(path, cfg); err != nil {
		return false, err
	}
	return true, nil
}

// WriteLastKnownGood writes cfg atomically to path+LastKnownGoodSuffix with
// mode 0o644, skipping the write when the existing file already has identical
// bytes.
func WriteLastKnownGood(path string, cfg Config) error {
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	lkgPath := path + LastKnownGoodSuffix
	if existing, err := os.ReadFile(lkgPath); err == nil && bytes.Equal(existing, data) { //nolint:gosec // our own settings copy beside the settings file
		return nil
	}
	return writeFileAtomic(lkgPath, data, 0o644)
}

// writeLastKnownGood is a variable only so a test can make the write fail.
var writeLastKnownGood = WriteLastKnownGood

// replaceLastKnownGood keeps settings that were just saved as the last-known-good copy. When that fails the old copy is deleted: it holds the
// settings the person just changed, and a later fallback must not bring them back.
func replaceLastKnownGood(path string, cfg Config) {
	if writeLastKnownGood(path, cfg) != nil {
		_ = os.Remove(path + LastKnownGoodSuffix)
	}
}

// SettingsFallbackDetail returns the fixed event detail sentence for the given
// fallback kind ("lkg", "bak", "this-pc", or "defaults").
func SettingsFallbackDetail(kind string) string {
	switch kind {
	case "lkg":
		return "The settings file could not be read, so the recorder started with the last settings that worked. Fix or restore blackbox.json, then restart the recorder." + fallbackLoopbackNotice
	case "bak":
		return "The settings file could not be read, so the recorder started with the copy from before the last change (blackbox.json.bak). Fix or restore blackbox.json, then restart the recorder." + fallbackLoopbackNotice
	case "this-pc":
		return "The settings file could not be read, so the recorder started with the settings copy kept for Scan this PC. Fix or restore blackbox.json, then restart the recorder." + fallbackLoopbackNotice
	case "defaults":
		return "The settings file could not be read and no saved copy exists, so the recorder started with its default settings and is still recording to its existing folder. Nothing is deleted while it runs like this. Fix or restore blackbox.json, then restart the recorder. Check the settings after restoring: port, retention and which servers are recorded may differ." + fallbackLoopbackNotice
	default:
		return ""
	}
}
