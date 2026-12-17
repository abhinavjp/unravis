//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/crashlog"
)

// BL-630 review round 2 (defect 2, security), with the REAL SecureSQLCrashDir and a REAL junction: the crash folder is a
// junction to another folder that holds a finished, unmarked Go crash file. SecureSQLCrashDir refuses it, and the start
// must then leave the other folder exactly as it was - before the fix crashlog.Unreported listed the file through the
// junction and MarkReported renamed it there, and the durable report counted a crash nobody vouched for.
func TestSQLCrashJunctionedFolderIsRefusedAndNothingBehindItIsTouched(t *testing.T) {
	dir := bl630SQLDir(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	behind := filepath.Join(elsewhere, "crash-20261201T120000Z-101-go.txt")
	if err := os.WriteFile(behind, []byte("not vouched for"), 0o600); err != nil {
		t.Fatal(err)
	}
	newest := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	at := newest.Add(time.Hour) // would count as a genuinely new crash if anything read it
	if err := os.Chtimes(behind, at, at); err != nil {
		t.Fatal(err)
	}
	if err := bbsql.WriteStatus(dir, bbsql.StatusDoc{State: "on", CrashReport: &bbsql.CrashReport{Count: 2, NewestUTC: newest}}); err != nil {
		t.Fatal(err)
	}
	link := blackbox.CrashDir(dir)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, elsewhere).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s - a junction needs no privilege, so this box refusing to make one is a fact worth failing on",
			err, strings.TrimSpace(string(out)))
	}
	t.Cleanup(func() { _ = os.Remove(link) }) // removes the junction, never the target

	hooks := bl630HooksFor(bl630Config(), "", nil)
	hooks.crashOptions.SecureDir = blackbox.SecureSQLCrashDir
	hooks.crashOptions.SecureFile = blackbox.SecureSQLCrashFile
	listed := 0
	hooks.unreported = func(d string) ([]crashlog.Finished, error) { listed++; return crashlog.Unreported(d) }

	logs := bl630StartHooks(t, bl630Config(), dir, hooks)

	if listed != 0 {
		t.Fatalf("a junctioned crash folder was listed %d time(s)", listed)
	}
	if _, err := os.Stat(behind); err != nil {
		t.Fatalf("the file behind the junction was renamed or removed: %v", err)
	}
	if _, err := os.Stat(strings.TrimSuffix(behind, ".txt") + ".reported.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file behind the junction was marked reported: %v", err)
	}
	got := bbsql.ReadCrashReport(dir)
	if got == nil || got.Count != 2 || !got.NewestUTC.Equal(newest) {
		t.Fatalf("a junctioned crash folder changed the durable report: %+v, want {2, %s}", got, newest)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "sql: Crash capture could not be made private.") {
		t.Fatalf("the refusal was not logged as the fixed privacy sentence: %v", logs)
	}
	if strings.Contains(joined, dir) || strings.Contains(joined, elsewhere) {
		t.Fatalf("a path reached a log line: %v", logs)
	}
}
