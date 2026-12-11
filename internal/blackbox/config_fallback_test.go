package blackbox

import (
	"errors"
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
	if lkg == "" || bak == "" || lkg == bak {
		t.Fatalf("unexpected details: lkg=%q bak=%q", lkg, bak)
	}
	for _, s := range []string{lkg, bak} {
		if strings.ContainsAny(s, `/\:`) {
			t.Fatalf("detail %q must not contain a file path", s)
		}
		if !strings.Contains(s, "blackbox.json") {
			t.Fatalf("detail %q should mention blackbox.json", s)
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
