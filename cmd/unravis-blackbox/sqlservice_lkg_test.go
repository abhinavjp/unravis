package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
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
	if err := os.MkdirAll(blackbox.SQLDataDir(folder), 0o755); err != nil {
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
	if len(reads) != 2 || reads[1] != path+blackbox.LastKnownGoodSuffix {
		t.Fatalf("reads = %v, want the live file then its .lkg copy", reads)
	}
	if !blackbox.SQLSettingsFellBack(folder) || !strings.Contains(strings.Join(r.logged, "\n"), "settings fallback") {
		t.Fatalf("no visible marker or log line: %v", r.logged)
	}
	run, _ := blackbox.ReadSQLStatusFacts(folder, time.Now())
	if !run.SettingsFallback {
		t.Fatal("sql-status does not see the marker")
	}

	// The next start on a good live file clears the marker.
	d := deps{readSettings: func(string) ([]byte, error) { return good, nil }, sqlRun: func(context.Context, sqlRunOptions) error { return nil }}
	if err := runSQLService(context.Background(), blackbox.Paths{ConfigPath: path}, d, nil); err != nil {
		t.Fatal(err)
	}
	if blackbox.SQLSettingsFellBack(folder) {
		t.Fatal("the marker stayed after a good start")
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
