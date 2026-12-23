package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testFallbackConfig(t *testing.T, name string, port int) Config {
	t.Helper()
	cfg := Default()
	cfg.Name = name
	cfg.Port = port
	cfg.Folder = filepath.Join(t.TempDir(), "recordings")
	cfg.LogPaths = []string{filepath.Join(t.TempDir(), "logs")}
	return cfg
}

func writeTestConfigFile(t *testing.T, path string, cfg Config) {
	t.Helper()
	if err := SaveConfig(path, cfg, false); err != nil {
		t.Fatalf("SaveConfig(%s): %v", path, err)
	}
}

func TestLoadConfigWithFallback_ValidNoFallbackNoWrite(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	want := testFallbackConfig(t, "primary", 7788)
	writeTestConfigFile(t, cfgPath, want)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil || loadErr != nil {
		t.Fatalf("unexpected errors: loadErr=%v err=%v", loadErr, err)
	}
	if fellBackTo != "" {
		t.Fatalf("fellBackTo = %q, want empty", fellBackTo)
	}
	if got.Name != want.Name || got.Port != want.Port {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, suffix := range []string{LastKnownGoodSuffix, ".bak"} {
		if _, serr := os.Stat(cfgPath + suffix); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("unexpected file created at %s: %v", cfgPath+suffix, serr)
		}
	}
}

func TestLoadConfigWithFallback_CorruptUsesLKG(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	lkg := testFallbackConfig(t, "from-lkg", 7789)
	writeTestConfigFile(t, cfgPath+LastKnownGoodSuffix, lkg)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if loadErr == nil {
		t.Fatal("expected non-nil loadErr")
	}
	if fellBackTo != "lkg" {
		t.Fatalf("fellBackTo = %q, want lkg", fellBackTo)
	}
	if got.Name != lkg.Name || got.Port != lkg.Port {
		t.Fatalf("got %+v, want %+v", got, lkg)
	}
}

func TestLoadConfigWithFallback_CorruptNoLKGUsesBak(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	bak := testFallbackConfig(t, "from-bak", 7790)
	writeTestConfigFile(t, cfgPath+".bak", bak)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if loadErr == nil {
		t.Fatal("expected non-nil loadErr")
	}
	if fellBackTo != "bak" {
		t.Fatalf("fellBackTo = %q, want bak", fellBackTo)
	}
	if got.Name != bak.Name || got.Port != bak.Port {
		t.Fatalf("got %+v, want %+v", got, bak)
	}
}

func TestLoadConfigWithFallback_CorruptAndBadLKGUsesBak(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath+LastKnownGoodSuffix, []byte("{bad-lkg"), 0o600); err != nil {
		t.Fatal(err)
	}
	bak := testFallbackConfig(t, "from-bak", 7791)
	writeTestConfigFile(t, cfgPath+".bak", bak)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if loadErr == nil {
		t.Fatal("expected non-nil loadErr")
	}
	if fellBackTo != "bak" {
		t.Fatalf("fellBackTo = %q, want bak", fellBackTo)
	}
	if got.Name != bak.Name {
		t.Fatalf("got name %q, want %q", got.Name, bak.Name)
	}
}

func TestLoadConfigWithFallback_MissingUsesLKG(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	lkg := testFallbackConfig(t, "from-lkg", 7792)
	writeTestConfigFile(t, cfgPath+LastKnownGoodSuffix, lkg)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !errors.Is(loadErr, os.ErrNotExist) {
		t.Fatalf("loadErr = %v, want os.ErrNotExist", loadErr)
	}
	if fellBackTo != "lkg" {
		t.Fatalf("fellBackTo = %q, want lkg", fellBackTo)
	}
	if got.Name != lkg.Name {
		t.Fatalf("got name %q, want %q", got.Name, lkg.Name)
	}
}

func TestLoadConfigWithFallback_EverythingBadKeepsLoadErr(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt-primary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath+LastKnownGoodSuffix, []byte("{corrupt-lkg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath+".bak", []byte("{corrupt-bak"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err == nil || loadErr == nil {
		t.Fatalf("expected non-nil errors, got loadErr=%v err=%v", loadErr, err)
	}
	if !errors.Is(err, loadErr) && err.Error() != loadErr.Error() {
		t.Fatalf("err = %v, want same as loadErr = %v", err, loadErr)
	}
	if fellBackTo != "" {
		t.Fatalf("fellBackTo = %q, want empty", fellBackTo)
	}
}

func TestLoadConfigWithFallback_InvalidValidationTreatedAsBad(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")

	// Valid JSON with known fields, but fails Validate() (invalid IntervalSeconds).
	badPrimary := testFallbackConfig(t, "bad-primary", 7788)
	badPrimary.IntervalSeconds = 7
	badData, err := badPrimary.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, badData, 0o600); err != nil {
		t.Fatal(err)
	}

	// .lkg also parses as JSON but fails Validate().
	badLKG := testFallbackConfig(t, "bad-lkg", 7788)
	badLKG.Port = 0
	badLKGData, err := badLKG.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath+LastKnownGoodSuffix, badLKGData, 0o600); err != nil {
		t.Fatal(err)
	}

	// .bak is valid.
	goodBak := testFallbackConfig(t, "good-bak", 7793)
	writeTestConfigFile(t, cfgPath+".bak", goodBak)

	got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !errors.Is(loadErr, ErrInvalidConfig) {
		t.Fatalf("loadErr = %v, want ErrInvalidConfig", loadErr)
	}
	if fellBackTo != "bak" {
		t.Fatalf("fellBackTo = %q, want bak", fellBackTo)
	}
	if got.Name != goodBak.Name {
		t.Fatalf("got name %q, want %q", got.Name, goodBak.Name)
	}
}

func TestWriteLastKnownGood_AtomicAndSkipsIdentical(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	cfg := testFallbackConfig(t, "lkg-host", 7788)

	if err := WriteLastKnownGood(cfgPath, cfg); err != nil {
		t.Fatalf("WriteLastKnownGood: %v", err)
	}
	lkgPath := cfgPath + LastKnownGoodSuffix
	loaded, err := LoadConfig(lkgPath)
	if err != nil {
		t.Fatalf("LoadConfig(%s): %v", lkgPath, err)
	}
	if loaded.Name != cfg.Name || loaded.Port != cfg.Port {
		t.Fatalf("loaded %+v, want %+v", loaded, cfg)
	}

	oldTime := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(lkgPath, oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if err := WriteLastKnownGood(cfgPath, cfg); err != nil {
		t.Fatalf("second WriteLastKnownGood: %v", err)
	}
	st, err := os.Stat(lkgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !st.ModTime().Equal(oldTime) {
		t.Fatalf("mod time changed from %v to %v on identical rewrite", oldTime, st.ModTime())
	}

	cfg.Port = 7799
	if err := WriteLastKnownGood(cfgPath, cfg); err != nil {
		t.Fatalf("third WriteLastKnownGood: %v", err)
	}
	updated, err := LoadConfig(lkgPath)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Port != 7799 {
		t.Fatalf("updated port = %d, want 7799", updated.Port)
	}
}

func TestSettingsFallbackDetail_FixedSentences(t *testing.T) {
	lkg := SettingsFallbackDetail("lkg")
	bak := SettingsFallbackDetail("bak")
	thisPC := SettingsFallbackDetail("this-pc")
	defaults := SettingsFallbackDetail("defaults")
	seen := make(map[string]bool)
	for _, s := range []string{lkg, bak, thisPC, defaults} {
		if s == "" || seen[s] {
			t.Fatalf("unexpected or duplicate detail %q", s)
		}
		seen[s] = true
		if strings.ContainsAny(s, `/\`) {
			t.Fatalf("detail %q must not contain a file path", s)
		}
		if s != defaults && strings.Contains(s, ":") {
			t.Fatalf("detail %q must not contain a colon", s)
		}
		if !strings.Contains(s, "blackbox.json") {
			t.Fatalf("detail %q should mention blackbox.json", s)
		}
		if !strings.Contains(s, "The status port listens on this PC only until the settings are fixed.") {
			t.Fatalf("detail %q should mention loopback status port", s)
		}
	}
	if got := SettingsFallbackDetail(""); got != "" {
		t.Fatalf("SettingsFallbackDetail(\"\") = %q, want empty", got)
	}
	if got := SettingsFallbackDetail("other"); got != "" {
		t.Fatalf("SettingsFallbackDetail(\"other\") = %q, want empty", got)
	}
}

func TestRecordSettingsFallback_WritesManifestEvent(t *testing.T) {
	dir := t.TempDir()
	fixedNow := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	store, err := OpenStore(dir, StoreOptions{
		Name:            "test-host",
		Version:         "1.0.0",
		Host:            "test-host",
		IntervalSeconds: 15,
		RunID:           "run-1",
		Now:             func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer func() { _ = store.Close("stopped") }()

	opts := HostOptions{SettingsFallback: "lkg"}
	var logged string
	recordSettingsFallback(store, opts.SettingsFallback, func(format string, a ...any) {
		logged = format
	})
	if logged == "" {
		t.Fatal("expected fallback to be logged")
	}

	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatalf("ReadManifest: %v", err)
	}
	var found []Event
	for _, ev := range m.Events {
		if ev.Kind == EventSettingsFallback {
			found = append(found, ev)
		}
	}
	if len(found) != 1 {
		t.Fatalf("found %d %s events, want 1", len(found), EventSettingsFallback)
	}
	if found[0].Detail != SettingsFallbackDetail("lkg") {
		t.Fatalf("event detail = %q, want %q", found[0].Detail, SettingsFallbackDetail("lkg"))
	}
	if !found[0].T.Equal(fixedNow) {
		t.Fatalf("event time = %v, want %v", found[0].T, fixedNow)
	}
}

// RunHost itself leaves the visible marker: a start from a fallback settings file records exactly one settings-fallback event, and a
// normal start records none.
func TestRunHostRecordsSettingsFallbackEvent(t *testing.T) {
	for _, tc := range []struct {
		fallback string
		want     int
	}{{"lkg", 1}, {"bak", 1}, {"", 0}} {
		g := newHostRig(t)
		o := g.opts()
		o.SettingsFallback = tc.fallback
		g.start(t, o)
		select {
		case <-g.ready:
		case err := <-g.done:
			t.Fatalf("fallback %q: RunHost ended before it listened: %v", tc.fallback, err)
		case <-time.After(30 * time.Second):
			t.Fatalf("fallback %q: the status server never listened", tc.fallback)
		}
		g.tick(t, time.Now())
		g.waitProcessed(t)
		if err := g.stop(t); err != nil {
			t.Fatal(err)
		}
		m, err := ReadManifest(g.cfg.Folder)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, ev := range m.Events {
			if ev.Kind == EventSettingsFallback {
				n++
				if ev.Detail != SettingsFallbackDetail(tc.fallback) {
					t.Errorf("detail %q", ev.Detail)
				}
			}
		}
		if n != tc.want {
			t.Errorf("fallback %q: %d settings-fallback events, want %d", tc.fallback, n, tc.want)
		}
	}
}

func TestPromoteWhenHealthy_WritesAfterDelayWhenRunning(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	want := testFallbackConfig(t, "healthy", 7788)
	s := StartSettings{Config: want}

	reported := make(chan string, 1)
	lkgPath := cfgPath + LastKnownGoodSuffix
	const after = 30 * time.Millisecond
	began := time.Now()
	// The health question comes right before the write, so the order is checked there and not against a clock a busy PC can outrun.
	early := make(chan string, 1)
	stop := s.PromoteWhenHealthy(cfgPath, after, func() bool {
		if _, err := os.Stat(lkgPath); time.Since(began) < after || !errors.Is(err, os.ErrNotExist) {
			select {
			case early <- fmt.Sprintf("asked after %s, last known good file: %v", time.Since(began), err):
			default:
			}
		}
		return true
	}, func(msg string) {
		reported <- msg
	})
	defer stop()

	deadline := time.Now().Add(20 * time.Second)
	var loaded Config
	var err error
	for time.Now().Before(deadline) {
		loaded, err = LoadConfig(lkgPath)
		if err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("lkg was not written after delay: %v", err)
	}
	if waited := time.Since(began); waited < after {
		t.Fatalf("written after %s, before the %s delay", waited, after)
	}
	if loaded.Name != want.Name || loaded.Port != want.Port {
		t.Fatalf("loaded %+v, want %+v", loaded, want)
	}
	select {
	case msg := <-early:
		t.Fatalf("written or asked before the delay elapsed: %s", msg)
	case msg := <-reported:
		t.Fatalf("unexpected report: %s", msg)
	default:
	}
}

func TestPromoteWhenHealthy_SkipsWhenNotRunning(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	s := StartSettings{Config: testFallbackConfig(t, "not-running", 7788)}

	stop := s.PromoteWhenHealthy(cfgPath, 15*time.Millisecond, func() bool { return false }, func(msg string) {
		t.Errorf("unexpected report: %s", msg)
	})
	defer stop()

	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(cfgPath + LastKnownGoodSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lkg should not be written when not running: %v", err)
	}
}

func TestPromoteWhenHealthy_SkipsOnFallbackStart(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	s := StartSettings{
		Config:     testFallbackConfig(t, "fallback", 7788),
		FellBackTo: "lkg",
	}

	stop := s.PromoteWhenHealthy(cfgPath, 15*time.Millisecond, func() bool { return true }, func(msg string) {
		t.Errorf("unexpected report: %s", msg)
	})
	defer stop()

	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(cfgPath + LastKnownGoodSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lkg should not be written on fallback start: %v", err)
	}
}

func TestPromoteWhenHealthy_StopPreventsWriteAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	s := StartSettings{Config: testFallbackConfig(t, "stopped", 7788)}

	stop := s.PromoteWhenHealthy(cfgPath, 25*time.Millisecond, func() bool { return true }, nil)
	stop()
	stop()

	time.Sleep(60 * time.Millisecond)
	if _, err := os.Stat(cfgPath + LastKnownGoodSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lkg should not be written after stop: %v", err)
	}
}

func TestPromoteWhenHealthy_ReportsWriteError(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.MkdirAll(cfgPath+LastKnownGoodSuffix, 0o750); err != nil {
		t.Fatal(err)
	}
	s := StartSettings{Config: testFallbackConfig(t, "err-host", 7788)}

	reported := make(chan string, 1)
	stop := s.PromoteWhenHealthy(cfgPath, 15*time.Millisecond, func() bool { return true }, func(msg string) {
		reported <- msg
	})
	defer stop()

	select {
	case msg := <-reported:
		if !strings.Contains(msg, "The settings that worked could not be kept as a copy (last-known-good).") {
			t.Fatalf("unexpected report message: %q", msg)
		}
	case <-time.After(5 * time.Second): // generous: the report arrives after ~15 ms; the wait only matters when it never comes
		t.Fatal("expected report on write error")
	}
}

func TestLoadStartSettings_RetriesPrimaryBeforeFallback(t *testing.T) {
	prevPause := startRetryPause
	prevHook := startRetryHook
	t.Cleanup(func() {
		startRetryPause = prevPause
		startRetryHook = prevHook
	})
	startRetryPause = time.Millisecond

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeTestConfigFile(t, cfgPath+LastKnownGoodSuffix, testFallbackConfig(t, "from-lkg", 7789))

	want := testFallbackConfig(t, "repaired-primary", 7788)
	startRetryHook = func(attempt int) {
		if attempt == 1 {
			writeTestConfigFile(t, cfgPath, want)
		}
	}

	s, err := LoadStartSettings(cfgPath)
	if err != nil {
		t.Fatalf("LoadStartSettings: %v", err)
	}
	if s.FellBackTo != "" {
		t.Fatalf("FellBackTo = %q, want empty", s.FellBackTo)
	}
	if s.LoadErr != nil {
		t.Fatalf("LoadErr = %v, want nil", s.LoadErr)
	}
	if s.Config.Name != want.Name || s.Config.Port != want.Port {
		t.Fatalf("got %+v, want %+v", s.Config, want)
	}
}

func TestLoadStartSettings_ClampsBindOnFallbackOnly(t *testing.T) {
	prevPause := startRetryPause
	t.Cleanup(func() { startRetryPause = prevPause })
	startRetryPause = time.Millisecond

	// Normal start preserves Bind = 0.0.0.0.
	dir1 := t.TempDir()
	primaryPath := filepath.Join(dir1, "blackbox.json")
	primaryCfg := testFallbackConfig(t, "primary-open", 7788)
	primaryCfg.Bind = "0.0.0.0"
	writeTestConfigFile(t, primaryPath, primaryCfg)

	s1, err := LoadStartSettings(primaryPath)
	if err != nil {
		t.Fatalf("normal LoadStartSettings: %v", err)
	}
	if s1.FellBackTo != "" {
		t.Fatalf("FellBackTo = %q, want empty", s1.FellBackTo)
	}
	if s1.Config.Bind != "0.0.0.0" {
		t.Fatalf("normal Bind = %q, want 0.0.0.0", s1.Config.Bind)
	}

	// Fallback start clamps Bind to DefaultBind (127.0.0.1).
	dir2 := t.TempDir()
	fallbackPath := filepath.Join(dir2, "blackbox.json")
	if err := os.WriteFile(fallbackPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	lkgCfg := testFallbackConfig(t, "lkg-open", 7789)
	lkgCfg.Bind = "0.0.0.0"
	writeTestConfigFile(t, fallbackPath+LastKnownGoodSuffix, lkgCfg)

	s2, err := LoadStartSettings(fallbackPath)
	if err != nil {
		t.Fatalf("fallback LoadStartSettings: %v", err)
	}
	if s2.FellBackTo != "lkg" {
		t.Fatalf("FellBackTo = %q, want lkg", s2.FellBackTo)
	}
	if s2.Config.Bind != DefaultBind {
		t.Fatalf("fallback Bind = %q, want %q", s2.Config.Bind, DefaultBind)
	}
}

func TestSaveConfig_KeepsGoodBakWhenPrimaryCorrupt(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	bakPath := cfgPath + ".bak"

	goodBak := testFallbackConfig(t, "good-bak", 7788)
	writeTestConfigFile(t, bakPath, goodBak)
	wantBakBytes, err := os.ReadFile(bakPath) //nolint:gosec // a test file in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}

	nextCfg := testFallbackConfig(t, "next-cfg", 7799)
	if err := SaveConfig(cfgPath, nextCfg, true); err != nil {
		t.Fatalf("SaveConfig over corrupt primary: %v", err)
	}
	gotBakBytes, err := os.ReadFile(bakPath) //nolint:gosec // a test file in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBakBytes, wantBakBytes) {
		t.Fatalf(".bak was overwritten when primary was corrupt")
	}

	// Now primary is valid; saving again must update .bak to nextCfg.
	thirdCfg := testFallbackConfig(t, "third-cfg", 7800)
	if err := SaveConfig(cfgPath, thirdCfg, true); err != nil {
		t.Fatalf("SaveConfig over valid primary: %v", err)
	}
	updatedBak, err := LoadConfig(bakPath)
	if err != nil {
		t.Fatalf("LoadConfig(.bak): %v", err)
	}
	if updatedBak.Name != nextCfg.Name || updatedBak.Port != nextCfg.Port {
		t.Fatalf("updated .bak = %+v, want %+v", updatedBak, nextCfg)
	}
}

func TestLoadStartSettings_FallbackLeavesFilesUntouched(t *testing.T) {
	prevPause := startRetryPause
	t.Cleanup(func() { startRetryPause = prevPause })
	startRetryPause = time.Millisecond

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	lkgPath := cfgPath + LastKnownGoodSuffix
	bakPath := cfgPath + ".bak"

	if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	lkgCfg := testFallbackConfig(t, "from-lkg", 7789)
	lkgCfg.Bind = "0.0.0.0"
	writeTestConfigFile(t, lkgPath, lkgCfg)
	writeTestConfigFile(t, bakPath, testFallbackConfig(t, "from-bak", 7790))

	wantPrimary, err := os.ReadFile(cfgPath) //nolint:gosec // a test file in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	wantLKG, err := os.ReadFile(lkgPath) //nolint:gosec // a test file in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	wantBak, err := os.ReadFile(bakPath) //nolint:gosec // a test file in t.TempDir()
	if err != nil {
		t.Fatal(err)
	}

	s, err := LoadStartSettings(cfgPath)
	if err != nil {
		t.Fatalf("LoadStartSettings: %v", err)
	}
	if s.FellBackTo != "lkg" || s.Config.Bind != DefaultBind {
		t.Fatalf("unexpected StartSettings: fellBackTo=%q bind=%q", s.FellBackTo, s.Config.Bind)
	}

	for _, tc := range []struct {
		name string
		path string
		want []byte
	}{
		{"primary", cfgPath, wantPrimary},
		{"lkg", lkgPath, wantLKG},
		{"bak", bakPath, wantBak},
	} {
		got, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", tc.name, err)
		}
		if !bytes.Equal(got, tc.want) {
			t.Fatalf("%s bytes changed during fallback start", tc.name)
		}
	}
}

// The fallback tests must never read this PC's real settings copy or recordings folder (an installed PC has both): default both to nothing.
func init() {
	PublicConfigDir = func() string { return "" }
	degradedFolder = func() string { return filepath.Join(os.TempDir(), "unravis-no-such-recordings-folder") }
}

func withPublicConfigDir(t *testing.T, dir string) {
	t.Helper()
	prev := PublicConfigDir
	PublicConfigDir = func() string { return dir }
	t.Cleanup(func() { PublicConfigDir = prev })
	trustPublicFolderForTest(t)
}

func writeDegradedManifest(t *testing.T, dir, name string, updated time.Time, interval int) {
	t.Helper()
	data, err := json.Marshal(Manifest{Format: 1, Name: name, IntervalSeconds: interval, Updated: updated})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestName), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func withDegradedRig(t *testing.T, folder string, base Config) {
	t.Helper()
	prevBase := degradedBaseConfig
	prevFolder := degradedFolder
	degradedBaseConfig = func() Config { return base }
	degradedFolder = func() string { return folder }
	t.Cleanup(func() {
		degradedBaseConfig = prevBase
		degradedFolder = prevFolder
	})
}

func TestLoadConfigWithFallback_ThisPC(t *testing.T) {
	prevPause := startRetryPause
	t.Cleanup(func() { startRetryPause = prevPause })
	startRetryPause = time.Millisecond

	t.Run("used when primary corrupt and no lkg or bak", func(t *testing.T) {
		dir := t.TempDir()
		pubDir := t.TempDir()
		withPublicConfigDir(t, pubDir)

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		want := testFallbackConfig(t, "from-this-pc", 7794)
		want.Bind = "0.0.0.0"
		pubPath := filepath.Join(pubDir, PublicConfigName)
		writeTestConfigFile(t, pubPath, want)

		wantPrimary, err := os.ReadFile(cfgPath) //nolint:gosec // a test file in t.TempDir()
		if err != nil {
			t.Fatal(err)
		}
		wantPub, err := os.ReadFile(pubPath) //nolint:gosec // a test file in t.TempDir()
		if err != nil {
			t.Fatal(err)
		}

		s, err := LoadStartSettings(cfgPath)
		if err != nil {
			t.Fatalf("LoadStartSettings: %v", err)
		}
		if s.FellBackTo != "this-pc" {
			t.Fatalf("FellBackTo = %q, want this-pc", s.FellBackTo)
		}
		if s.LoadErr == nil {
			t.Fatal("expected non-nil LoadErr")
		}
		if s.Config.Name != want.Name || s.Config.Port != want.Port {
			t.Fatalf("got %+v, want %+v", s.Config, want)
		}
		if s.Config.Bind != DefaultBind {
			t.Fatalf("Bind = %q, want %q", s.Config.Bind, DefaultBind)
		}

		gotPrimary, err := os.ReadFile(cfgPath) //nolint:gosec // a test file in t.TempDir()
		if err != nil || !bytes.Equal(gotPrimary, wantPrimary) {
			t.Fatalf("primary file modified or unreadable: err=%v", err)
		}
		gotPub, err := os.ReadFile(pubPath) //nolint:gosec // a test file in t.TempDir()
		if err != nil || !bytes.Equal(gotPub, wantPub) {
			t.Fatalf("this-pc file modified or unreadable: err=%v", err)
		}
		for _, suffix := range []string{LastKnownGoodSuffix, ".bak"} {
			if _, serr := os.Stat(cfgPath + suffix); !errors.Is(serr, os.ErrNotExist) {
				t.Fatalf("unexpected file created at %s: %v", cfgPath+suffix, serr)
			}
		}
	})

	t.Run("lkg preferred over this-pc", func(t *testing.T) {
		dir := t.TempDir()
		pubDir := t.TempDir()
		withPublicConfigDir(t, pubDir)

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		lkg := testFallbackConfig(t, "from-lkg", 7795)
		writeTestConfigFile(t, cfgPath+LastKnownGoodSuffix, lkg)
		writeTestConfigFile(t, filepath.Join(pubDir, PublicConfigName), testFallbackConfig(t, "from-this-pc", 7796))

		got, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
		if err != nil || loadErr == nil {
			t.Fatalf("unexpected errors: loadErr=%v err=%v", loadErr, err)
		}
		if fellBackTo != "lkg" || got.Name != lkg.Name {
			t.Fatalf("got fellBackTo=%q name=%q, want lkg / %q", fellBackTo, got.Name, lkg.Name)
		}
	})

	t.Run("skipped when invalid", func(t *testing.T) {
		dir := t.TempDir()
		pubDir := t.TempDir()
		withPublicConfigDir(t, pubDir)

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pubDir, PublicConfigName), []byte("{invalid-json"), 0o600); err != nil {
			t.Fatal(err)
		}

		_, fellBackTo, loadErr, err := LoadConfigWithFallback(cfgPath)
		if err == nil || loadErr == nil {
			t.Fatalf("expected error, got loadErr=%v err=%v", loadErr, err)
		}
		if fellBackTo != "" {
			t.Fatalf("fellBackTo = %q, want empty", fellBackTo)
		}
	})
}

func TestEnsureLastKnownGood_WritesOnceAndKeepsExisting(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	first := testFallbackConfig(t, "first-copy", 7788)

	wrote, err := EnsureLastKnownGood(cfgPath, first)
	if err != nil {
		t.Fatalf("first EnsureLastKnownGood: %v", err)
	}
	if !wrote {
		t.Fatal("first EnsureLastKnownGood wrote = false, want true")
	}

	lkgPath := cfgPath + LastKnownGoodSuffix
	loaded, err := LoadConfig(lkgPath)
	if err != nil {
		t.Fatalf("LoadConfig(%s): %v", lkgPath, err)
	}
	if loaded.Name != first.Name || loaded.Port != first.Port {
		t.Fatalf("loaded %+v, want %+v", loaded, first)
	}

	second := testFallbackConfig(t, "second-copy", 7799)
	wrote, err = EnsureLastKnownGood(cfgPath, second)
	if err != nil {
		t.Fatalf("second EnsureLastKnownGood: %v", err)
	}
	if wrote {
		t.Fatal("second EnsureLastKnownGood wrote = true, want false")
	}

	stillFirst, err := LoadConfig(lkgPath)
	if err != nil {
		t.Fatalf("LoadConfig(%s): %v", lkgPath, err)
	}
	if stillFirst.Name != first.Name || stillFirst.Port != first.Port {
		t.Fatalf("existing .lkg was overwritten: got %+v, want %+v", stillFirst, first)
	}
}

func TestDegradedStartSettings(t *testing.T) {
	prevPause := startRetryPause
	t.Cleanup(func() { startRetryPause = prevPause })
	startRetryPause = time.Millisecond

	wantHostName := "this-pc"
	if hn, err := os.Hostname(); err == nil && hn != "" && len(hn) <= maxNameLen && nameRe.MatchString(hn) {
		wantHostName = hn
	}

	t.Run("corrupt primary with existing manifest starts degraded", func(t *testing.T) {
		dir := t.TempDir()
		withPublicConfigDir(t, t.TempDir())
		recDir := filepath.Join(t.TempDir(), "recordings")
		if err := os.MkdirAll(recDir, 0o750); err != nil {
			t.Fatal(err)
		}
		writeDegradedManifest(t, recDir, "UK-01", time.Now(), 30)
		base := testFallbackConfig(t, "ignored", DefaultPort)
		base.Bind = "0.0.0.0"
		withDegradedRig(t, recDir, base)

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}

		s, err := LoadStartSettings(cfgPath)
		if err != nil {
			t.Fatalf("LoadStartSettings: %v", err)
		}
		if s.FellBackTo != "defaults" {
			t.Fatalf("FellBackTo = %q, want defaults", s.FellBackTo)
		}
		if s.LoadErr == nil {
			t.Fatal("expected non-nil LoadErr")
		}
		if s.Config.Bind != DefaultBind {
			t.Fatalf("Bind = %q, want %q", s.Config.Bind, DefaultBind)
		}
		if s.Config.Name != "UK-01" {
			t.Fatalf("Name = %q, want the name kept in the manifest", s.Config.Name)
		}
		if s.Config.IntervalSeconds != 30 {
			t.Fatalf("IntervalSeconds = %d, want 30 from the manifest", s.Config.IntervalSeconds)
		}
		// Nothing recorded under the real settings may be pruned by a start on defaults (housekeeping at its widest limits).
		if s.Config.KeepDays != maxKeepDays || s.Config.MaxGB != maxMaxGB {
			t.Fatalf("housekeeping = %d days / %v GB, want the widest limits", s.Config.KeepDays, s.Config.MaxGB)
		}
		if s.Config.Folder != recDir {
			t.Fatalf("Folder = %q, want %q", s.Config.Folder, recDir)
		}
	})

	t.Run("refused when folder has no manifest", func(t *testing.T) {
		dir := t.TempDir()
		withPublicConfigDir(t, t.TempDir())
		recDir := filepath.Join(t.TempDir(), "recordings")
		if err := os.MkdirAll(recDir, 0o750); err != nil {
			t.Fatal(err)
		}
		withDegradedRig(t, recDir, testFallbackConfig(t, "ignored", DefaultPort))

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, ok := DegradedStartSettings(cfgPath, errors.New("corrupt")); ok {
			t.Fatal("expected DegradedStartSettings to refuse folder without manifest")
		}
		if _, err := LoadStartSettings(cfgPath); err == nil {
			t.Fatal("expected LoadStartSettings to fail when folder has no manifest")
		}
	})

	t.Run("refused when primary is absent", func(t *testing.T) {
		dir := t.TempDir()
		withPublicConfigDir(t, t.TempDir())
		recDir := filepath.Join(t.TempDir(), "recordings")
		if err := os.MkdirAll(recDir, 0o750); err != nil {
			t.Fatal(err)
		}
		writeDegradedManifest(t, recDir, "UK-01", time.Now(), 30)
		withDegradedRig(t, recDir, testFallbackConfig(t, "ignored", DefaultPort))

		missingPath := filepath.Join(dir, "blackbox.json")
		if _, ok := DegradedStartSettings(missingPath, os.ErrNotExist); ok {
			t.Fatal("expected DegradedStartSettings to refuse absent primary")
		}
		if _, err := LoadStartSettings(missingPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("LoadStartSettings err = %v, want os.ErrNotExist", err)
		}
	})

	t.Run("refused when Validate fails", func(t *testing.T) {
		dir := t.TempDir()
		withPublicConfigDir(t, t.TempDir())
		recDir := filepath.Join(t.TempDir(), "recordings")
		if err := os.MkdirAll(recDir, 0o750); err != nil {
			t.Fatal(err)
		}
		writeDegradedManifest(t, recDir, "UK-01", time.Now(), 30)
		badBase := testFallbackConfig(t, "ignored", DefaultPort)
		badBase.Port = 0
		withDegradedRig(t, recDir, badBase)

		cfgPath := filepath.Join(dir, "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, ok := DegradedStartSettings(cfgPath, errors.New("corrupt")); ok {
			t.Fatal("expected DegradedStartSettings to refuse invalid config")
		}
		if _, err := LoadStartSettings(cfgPath); err == nil {
			t.Fatal("expected LoadStartSettings to fail when Validate fails")
		}
	})

	degradedRig := func(t *testing.T, name string, updated time.Time, interval int) (cfgPath string) {
		t.Helper()
		withPublicConfigDir(t, t.TempDir())
		recDir := filepath.Join(t.TempDir(), "recordings")
		if err := os.MkdirAll(recDir, 0o750); err != nil {
			t.Fatal(err)
		}
		writeDegradedManifest(t, recDir, name, updated, interval)
		withDegradedRig(t, recDir, testFallbackConfig(t, "ignored", DefaultPort))
		cfgPath = filepath.Join(t.TempDir(), "blackbox.json")
		if err := os.WriteFile(cfgPath, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		return cfgPath
	}

	t.Run("refused when the manifest is old (the host may have moved folders)", func(t *testing.T) {
		cfgPath := degradedRig(t, "UK-01", time.Now().Add(-degradedManifestMaxAge-time.Hour), 30)
		if _, ok := DegradedStartSettings(cfgPath, errors.New("corrupt")); ok {
			t.Fatal("expected DegradedStartSettings to refuse a manifest older than a week")
		}
	})

	t.Run("refused when the manifest is unreadable or has no time", func(t *testing.T) {
		cfgPath := degradedRig(t, "UK-01", time.Time{}, 30)
		if _, ok := DegradedStartSettings(cfgPath, errors.New("corrupt")); ok {
			t.Fatal("expected DegradedStartSettings to refuse a manifest without an update time")
		}
	})

	t.Run("refused when the folder is a file", func(t *testing.T) {
		cfgPath := degradedRig(t, "UK-01", time.Now(), 30)
		file := filepath.Join(t.TempDir(), "recordings-file")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		withDegradedRig(t, file, testFallbackConfig(t, "ignored", DefaultPort))
		if _, ok := DegradedStartSettings(cfgPath, errors.New("corrupt")); ok {
			t.Fatal("expected DegradedStartSettings to refuse a folder that is a file")
		}
	})

	t.Run("name falls back to the host name and an odd interval to the default", func(t *testing.T) {
		cfgPath := degradedRig(t, "not a valid name!", time.Now(), 7)
		s, ok := DegradedStartSettings(cfgPath, errors.New("corrupt"))
		if !ok {
			t.Fatal("expected a degraded start")
		}
		if s.Config.Name != wantHostName {
			t.Fatalf("Name = %q, want %q", s.Config.Name, wantHostName)
		}
		if s.Config.IntervalSeconds != DefaultIntervalSecond {
			t.Fatalf("IntervalSeconds = %d, want the default %d", s.Config.IntervalSeconds, DefaultIntervalSecond)
		}
	})

	t.Run("driveExists controls default folder choice", func(t *testing.T) {
		prev := driveExists
		t.Cleanup(func() { driveExists = prev })

		driveExists = func(root string) bool { return root == `D:\` }
		if got := ChooseFolder(driveExists); got != DefaultFolder {
			t.Fatalf("ChooseFolder(driveExists) with D: = %q, want %q", got, DefaultFolder)
		}
		driveExists = func(string) bool { return false }
		if got := ChooseFolder(driveExists); got != FallbackFolder {
			t.Fatalf("ChooseFolder(driveExists) without D: = %q, want %q", got, FallbackFolder)
		}
	})
}

func TestPromoteWhenHealthy_SkipsDefaultsFallback(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "blackbox.json")
	s := StartSettings{
		Config:     testFallbackConfig(t, "degraded", DefaultPort),
		FellBackTo: "defaults",
	}

	stop := s.PromoteWhenHealthy(cfgPath, 15*time.Millisecond, func() bool { return true }, func(msg string) {
		t.Errorf("unexpected report: %s", msg)
	})
	defer stop()

	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(cfgPath + LastKnownGoodSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lkg should not be written on defaults start: %v", err)
	}
}

// BL-1104: every realistic way a settings file gets damaged (power loss, editor, sync tool) must start the recorder on the last good copy.
func TestLoadStartSettings_DamagedShapesUseLKG(t *testing.T) {
	good := `{"name":"x","port":7789}`
	shapes := map[string][]byte{
		"empty":        {},
		"truncated":    []byte(good[:len(good)/2]),
		"nul-bytes":    bytes.Repeat([]byte{0}, 64),
		"utf16-bom":    {0xff, 0xfe, '{', 0, '}', 0},
		"binary":       {0x89, 'P', 'N', 'G', 0x0d, 0x0a},
		"json-array":   []byte("[]"),
		"json-null":    []byte("null"),
		"wrong-types":  []byte(`{"name":5,"port":"x"}`),
		"bad-port":     []byte(`{"name":"x","port":99999999}`),
		"trailing-bin": append([]byte(good), 0, 0, 0),
	}
	for label, raw := range shapes {
		t.Run(label, func(t *testing.T) {
			startRetryPause = 0
			t.Cleanup(func() { startRetryPause = 200 * time.Millisecond })
			cfgPath := filepath.Join(t.TempDir(), "blackbox.json")
			if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			lkg := testFallbackConfig(t, "from-lkg", 7790)
			writeTestConfigFile(t, cfgPath+LastKnownGoodSuffix, lkg)
			s, err := LoadStartSettings(cfgPath)
			if err != nil {
				t.Fatalf("service must start on the last good copy: %v", err)
			}
			if s.FellBackTo != "lkg" || s.LoadErr == nil || s.Config.Name != "from-lkg" || s.Config.Bind != DefaultBind {
				t.Fatalf("got fellBackTo=%q loadErr=%v name=%q bind=%q", s.FellBackTo, s.LoadErr, s.Config.Name, s.Config.Bind)
			}
			if SettingsFallbackDetail(s.FellBackTo) == "" {
				t.Fatal("no marker sentence for the fallback")
			}
			after, _ := os.ReadFile(cfgPath) //nolint:gosec // test temp file
			if !bytes.Equal(after, raw) {
				t.Fatal("the damaged file must be left as found")
			}
		})
	}
}
