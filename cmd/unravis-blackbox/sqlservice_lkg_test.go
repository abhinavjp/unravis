package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/crashlog"
)

// BL-1104: the SQL service starts on the last-known-good settings when the live file is corrupt, through the verified reader only.

// lkgSettings is settings bytes whose recordings folder is folder.
func lkgSettings(t *testing.T, folder string) []byte {
	t.Helper()
	cfg, err := blackbox.ParseConfig(settingsJSON(t, "lastgood"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Folder = folder
	cfg.SQL = &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, QueryText: true}
	data, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func corruptLive(path string, lkg func() ([]byte, error), reads *[]string) func(string) ([]byte, error) {
	return func(p string) ([]byte, error) {
		*reads = append(*reads, p)
		if p == path {
			return []byte("{not json"), nil
		}
		return lkg()
	}
}

func TestRunSQLServiceFallsBackToVerifiedLastKnownGood(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(blackbox.SQLDataDir(folder), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "blackbox.json")
	var reads []string
	good := lkgSettings(t, folder)
	r := startWith(t, path, corruptLive(path, func() ([]byte, error) { return good, nil }, &reads), func(string) error {
		t.Fatal("the by-path proof ran")
		return nil
	})
	if r.err != nil || !r.started || r.cfg.Name != "lastgood" {
		t.Fatalf("err=%v started=%v cfg=%+v, want a start on the last good settings", r.err, r.started, r.cfg)
	}
	if on, _ := r.cfg.SQLQueryText(); on || r.cfg.SQL == nil || r.cfg.SQL.QueryText || r.cfg.SQL.Profile != blackbox.SQLProfileDeep {
		t.Fatalf("sql settings = %+v, want the copy's settings with query text off", r.cfg.SQL)
	}
	if len(reads) != 2 || reads[1] != path+blackbox.LastKnownGoodSuffix {
		t.Fatalf("reads = %v, want the live file then its .lkg copy", reads)
	}
	if !strings.Contains(strings.Join(r.logged, "\n"), "settings fallback") {
		t.Fatalf("no log line: %v", r.logged)
	}
	if err := blackbox.PublishSQLSettingsFallback(folder, true); err != nil {
		t.Fatal(err)
	}
	if run, _ := blackbox.ReadSQLStatusFacts(folder, time.Now()); !run.SettingsFallback {
		t.Fatal("sql-status does not see the marker")
	}
	var fellBack bool
	d := deps{readSettings: corruptLive(path, func() ([]byte, error) { return good, nil }, &reads),
		sqlRun: func(_ context.Context, o sqlRunOptions) error { fellBack = o.FellBack; return nil }}
	if err := runSQLService(context.Background(), blackbox.Paths{ConfigPath: path}, d, nil); err != nil || !fellBack {
		t.Fatalf("err=%v fellBack=%v, want the runner told", err, fellBack)
	}

	// The next start on a good live file is not marked as a fallback.
	d = deps{readSettings: func(string) ([]byte, error) { return good, nil }, sqlRun: func(_ context.Context, o sqlRunOptions) error {
		if o.FellBack {
			t.Fatal("a good start was marked as a fallback")
		}
		return nil
	}}
	if err := runSQLService(context.Background(), blackbox.Paths{ConfigPath: path}, d, nil); err != nil {
		t.Fatal(err)
	}
}

// The marker is written and removed only after the folder check, and a fallback start keeps the query text already on disk.
func TestSQLLoopFallbackMarkerAndKeptQueryText(t *testing.T) {
	folder := t.TempDir()
	dir := blackbox.SQLDataDir(folder)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, "bb-sqlq-20260101-10.ndjson")
	if err := os.WriteFile(kept, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := withoutQueryText(bl630Config())
	cfg.Folder = folder
	stop := errors.New("stop")
	run := func(fellBack bool, check error) {
		t.Helper()
		err := runSQLServiceLoopWith(context.Background(), sqlRunOptions{Config: cfg, Dir: dir, FellBack: fellBack}, sqlLoopHooks{
			checkFolder:  func(string) error { return check },
			crashOptions: &crashlog.Options{},
			runRunner:    func(context.Context, *bbsql.Runner) error { return stop },
		})
		if err == nil {
			t.Fatal("the loop ran past the stub")
		}
	}
	run(true, stop)
	if blackbox.SQLSettingsFellBack(folder) {
		t.Fatal("a refused folder got the marker")
	}
	run(true, nil)
	if _, err := os.Stat(kept); err != nil || !blackbox.SQLSettingsFellBack(folder) {
		t.Fatalf("fallback start: text %v, marker %v", err, blackbox.SQLSettingsFellBack(folder))
	}
	run(false, stop)
	if !blackbox.SQLSettingsFellBack(folder) {
		t.Fatal("a refused folder lost the marker")
	}
	run(false, nil)
	if _, err := os.Stat(kept); !errors.Is(err, os.ErrNotExist) || blackbox.SQLSettingsFellBack(folder) {
		t.Fatalf("normal start with text off: %v, marker %v", err, blackbox.SQLSettingsFellBack(folder))
	}
}

func TestRunSQLServiceRefusesAnUnprovenOrBadLastKnownGood(t *testing.T) {
	for name, lkg := range map[string]func() ([]byte, error){
		// Each of these is what the reader says about the copy itself. "access" at the open stage is the one that falls back to a
		// by-path read for the live file; it must never do so for the copy.
		"owner":       func() ([]byte, error) { return refusing(blackbox.WordOwner)("") },
		"list":        func() ([]byte, error) { return refusing(blackbox.WordList)("") },
		"open access": func() ([]byte, error) { return refusingAt(blackbox.StageOpen, blackbox.WordAccess)("") },
		"corrupt":     func() ([]byte, error) { return []byte("{also not json"), nil },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "blackbox.json")
			// A readable, valid copy sits on disk: only an unverified read could use it.
			if err := os.WriteFile(path+blackbox.LastKnownGoodSuffix, settingsJSON(t, "onDisk"), 0o600); err != nil {
				t.Fatal(err)
			}
			var reads []string
			r := startWith(t, path, corruptLive(path, lkg, &reads), func(string) error {
				t.Fatal("the by-path proof ran for the copy")
				return nil
			})
			if r.started || r.err == nil || errors.Is(r.err, errSQLSettingsNotLocked) {
				t.Fatalf("err=%v started=%v, want the live file's own settings error and no start", r.err, r.started)
			}
			noLeak(t, r)
		})
	}
}

// A live file that is not locked stops the start: the copy is not even read.
func TestRunSQLServiceUnlockedLiveFileNeverReadsTheCopy(t *testing.T) {
	var reads []string
	read := func(p string) ([]byte, error) { reads = append(reads, p); return refusing(blackbox.WordOwner)(p) }
	r := startWith(t, `C:\nowhere\settings.json`, read, pass)
	if r.started || !errors.Is(r.err, errSQLSettingsNotLocked) || len(reads) != 1 {
		t.Fatalf("err=%v started=%v reads=%v, want the not-locked refusal after one read", r.err, r.started, reads)
	}
}

// A copy with no sql section has nothing to switch off and must not crash the start.
func TestWithoutQueryTextIsNilSafeAndDoesNotTouchItsInput(t *testing.T) {
	if got := withoutQueryText(blackbox.Config{}); got.SQL != nil {
		t.Fatalf("sql = %+v, want none", got.SQL)
	}
	in := blackbox.Config{SQL: &blackbox.SQLSettings{QueryText: true, QueryStore: true}}
	if got := withoutQueryText(in); got.SQL.QueryText || got.SQL.QueryStore || !in.SQL.QueryStore || !in.SQL.QueryText {
		t.Fatalf("out = %+v, in = %+v", got.SQL, in.SQL)
	}
}

// With a damaged settings file sql-status finds the marker through the install record, and still fails when there is none.
func TestSQLStatusShowsTheFallbackWithADamagedSettingsFile(t *testing.T) {
	g := portableSQLRig(t)
	for _, verb := range []string{"install-sql", "enable-sql"} {
		if c, out, errs := g.do(verb); c != 0 {
			t.Fatalf("%s: %d %s %s", verb, c, out, errs)
		}
	}
	folder := filepath.Join(g.dir, "rec")
	if err := os.MkdirAll(blackbox.SQLDataDir(folder), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.env.prog, defaultConfigName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, out, _ := g.do("sql-status"); c == 0 {
		t.Fatalf("no marker, but it answered: %s", out)
	}
	if err := blackbox.PublishSQLSettingsFallback(folder, true); err != nil {
		t.Fatal(err)
	}
	if c, out, errs := g.do("sql-status"); c != 0 || !strings.Contains(out, "started on the last settings that worked") || !strings.Contains(out, "net start "+blackbox.SQLServiceName) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if c, out, _ := g.do("sql-status", "--json"); c != 0 || !strings.Contains(out, `"settingsFallback":"lkg"`) {
		t.Fatalf("%d %s", c, out)
	}
}
