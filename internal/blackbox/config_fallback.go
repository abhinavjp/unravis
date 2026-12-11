package blackbox

import (
	"bytes"
	"os"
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
	startRetryPause = 200 * time.Millisecond
	startRetryHook  func(attempt int)
)

// StartSettings holds the settings loaded for a service start, whether a
// fallback copy was used, and any error from reading the primary file.
type StartSettings struct {
	Config     Config
	FellBackTo string
	LoadErr    error
}

// LoadStartSettings loads the startup settings from path using
// LoadConfigWithFallback. On a fallback start, Bind is clamped to DefaultBind
// so a loopback hardening change is not undone.
func LoadStartSettings(path string) (StartSettings, error) {
	cfg, fellBackTo, loadErr, err := LoadConfigWithFallback(path)
	if err != nil {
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
		}
	})
	return func() {
		t.Stop()
	}
}

// LoadConfigWithFallback loads the settings file at path, retrying the primary
// file up to 3 attempts with a short pause between attempts. If loading or
// validation still fails, it keeps that error as loadErr and tries path+".lkg"
// then path+".bak" in order. It never writes or deletes any file.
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
	for _, cand := range []struct {
		kind   string
		suffix string
	}{
		{kind: "lkg", suffix: LastKnownGoodSuffix},
		{kind: "bak", suffix: ".bak"},
	} {
		if c, cerr := LoadConfig(path + cand.suffix); cerr == nil {
			return c, cand.kind, loadErr, nil
		}
	}
	return Config{}, "", loadErr, loadErr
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

// SettingsFallbackDetail returns the fixed event detail sentence for the given
// fallback kind ("lkg" or "bak").
func SettingsFallbackDetail(kind string) string {
	switch kind {
	case "lkg":
		return "The settings file could not be read, so the recorder started with the last settings that worked. Fix or restore blackbox.json, then restart the recorder." + fallbackLoopbackNotice
	case "bak":
		return "The settings file could not be read, so the recorder started with the copy from before the last change (blackbox.json.bak). Fix or restore blackbox.json, then restart the recorder." + fallbackLoopbackNotice
	default:
		return ""
	}
}
