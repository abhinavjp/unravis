package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// BL-630, the SQL service half. These tests drive the REAL wiring
// (runSQLServiceLoopWith) through its sqlLoopHooks seams: no SQL server, no
// service install, no real ACL (that is proven by the Windows security tests in
// internal/blackbox), no sleeping and no ordering assumption - the clock is
// injected and every assertion is made on files on disk.
//
// A crash dump can only be produced by a process that really dies: an in-process
// panic that a test recovers writes nothing to the crash output file
// runtime/debug installed. So the crashing half runs in a child copy of this
// test binary (TestSQLCrashChildProcess), and the "next start" runs here.

const (
	bl630ChildDirEnv   = "BL630_SQL_CRASH_DIR"
	bl630ChildWhereEnv = "BL630_SQL_CRASH_WHERE"
	// bl630CrashRunner dies inside the runner, after this start has already reported what earlier starts left.
	bl630CrashRunner = "runner"
	// bl630CrashWiring dies in the wiring, BEFORE this start could report anything: the earlier dumps must survive
	// untouched for the next start.
	bl630CrashWiring = "wiring"
)

func bl630Config() blackbox.Config {
	return blackbox.Config{KeepDays: 7, MaxGB: 2, MinFreePercent: 10}
}

// bl630Hooks is the seam set every start here uses. The crash options carry the
// SAME byte reserve the production wiring computes
// (blackbox.SQLCrashBudget(cfg.MaxBytes()/sqlBudgetShare)) and the same negative
// grace; only the two ACL callbacks are left out, because a test folder is owned
// by the account running the test and SecureSQLCrashDir rightly refuses to adopt
// it. The clock is injected so nothing depends on wall-clock ordering.
func bl630Hooks(where string, run func(context.Context, *bbsql.Runner) error) sqlLoopHooks {
	return bl630HooksFor(bl630Config(), where, run)
}

func bl630HooksFor(cfg blackbox.Config, where string, run func(context.Context, *bbsql.Runner) error) sqlLoopHooks {
	now := time.Now().UTC()
	hooks := sqlLoopHooks{
		checkFolder: func(string) error { return nil },
		crashOptions: &crashlog.Options{
			Grace:    -time.Nanosecond,
			MaxBytes: blackbox.SQLCrashBudget(cfg.MaxBytes() / sqlBudgetShare),
		},
		configureRunner: func(r *bbsql.Runner) { r.Now = func() time.Time { return now } },
		runRunner:       func(context.Context, *bbsql.Runner) error { return nil },
	}
	if run != nil {
		hooks.runRunner = run
	}
	switch where {
	case bl630CrashWiring:
		hooks.configureRunner = func(*bbsql.Runner) { panic("bl-630: the process died before it could report") }
	case bl630CrashRunner:
		hooks.runRunner = func(context.Context, *bbsql.Runner) error { panic("bl-630: the process died in the runner") }
	}
	return hooks
}

// bl630SQLDir is <temp>/sql, so the crash folder is <temp>/sql/crash - the only
// shape blackbox.SecureSQLCrashDir accepts.
func bl630SQLDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// bl630Start runs one start of the SQL service loop and returns what it logged.
func bl630Start(t *testing.T, dir string, run func(context.Context, *bbsql.Runner) error) []string {
	t.Helper()
	return bl630StartWith(t, bl630Config(), dir, run)
}

func bl630StartWith(t *testing.T, cfg blackbox.Config, dir string, run func(context.Context, *bbsql.Runner) error) []string {
	t.Helper()
	return bl630StartHooks(t, cfg, dir, bl630HooksFor(cfg, "", run))
}

// bl630StartHooks runs one start with exactly these hooks and returns what it logged.
func bl630StartHooks(t *testing.T, cfg blackbox.Config, dir string, hooks sqlLoopHooks) []string {
	t.Helper()
	var logs []string
	o := sqlRunOptions{Config: cfg, Dir: dir, Log: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }}
	if err := runSQLServiceLoopWith(context.Background(), o, hooks); err != nil {
		t.Fatalf("the SQL service start failed: %v", err)
	}
	return logs
}

// bl630SpawnCrash runs one crashing child process against dir.
func bl630SpawnCrash(t *testing.T, dir, where string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSQLCrashChildProcess$", "-test.count=1") //nolint:gosec // re-runs this test binary with fixed arguments
	cmd.Env = append(os.Environ(), bl630ChildDirEnv+"="+dir, bl630ChildWhereEnv+"="+where)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the child process did not crash, so no dump was written: %s", out)
	}
	if !strings.Contains(string(out), "panic:") {
		t.Fatalf("the child process failed without a panic: %v\n%s", err, out)
	}
}

// TestSQLCrashChildProcess is the child half: it runs the real loop and dies.
// The parents below spawn it; run on its own (no env) it has nothing to do.
func TestSQLCrashChildProcess(t *testing.T) {
	dir := os.Getenv(bl630ChildDirEnv)
	if dir == "" {
		t.Skip("the child half of the SQL crash tests; the parents spawn it with " + bl630ChildDirEnv)
	}
	o := sqlRunOptions{Config: bl630Config(), Dir: dir}
	_ = runSQLServiceLoopWith(context.Background(), o, bl630Hooks(os.Getenv(bl630ChildWhereEnv), nil))
	t.Fatal("the child process was expected to die in the crash hook")
}

type bl630CrashFiles struct {
	finished, reported, pending []string
	bytes                       int64
}

func bl630List(t *testing.T, dir string) bl630CrashFiles {
	t.Helper()
	var out bl630CrashFiles
	entries, err := os.ReadDir(blackbox.CrashDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		out.bytes += info.Size()
		switch {
		case strings.HasSuffix(e.Name(), ".reported.txt"):
			out.reported = append(out.reported, e.Name())
		case strings.HasSuffix(e.Name(), ".pending"):
			out.pending = append(out.pending, e.Name())
		case strings.HasSuffix(e.Name(), ".txt"):
			out.finished = append(out.finished, e.Name())
		default:
			t.Fatalf("the crash folder holds a file this package never writes: %s", e.Name())
		}
	}
	return out
}

func bl630StatusText(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(bbsql.StatusPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A panic in the runner leaves the raw dump behind; the NEXT start sanitizes it, reports it exactly once and marks it.
func TestSQLCrashPanicInTheRunnerIsReportedOnceAtTheNextStart(t *testing.T) {
	dir := bl630SQLDir(t)
	bl630SpawnCrash(t, dir, bl630CrashRunner)

	before := bl630List(t, dir)
	if len(before.pending) != 1 || len(before.finished) != 0 {
		t.Fatalf("the crashed start left %d raw and %d finished dumps, want one raw dump", len(before.pending), len(before.finished))
	}
	if b, err := os.ReadFile(filepath.Join(blackbox.CrashDir(dir), before.pending[0])); err != nil || len(b) == 0 {
		t.Fatalf("the raw dump is empty or unreadable: %v", err)
	}
	if _, err := os.Stat(bbsql.StatusPath(dir)); err == nil {
		t.Fatal("a crashed start wrote a status file")
	}

	bl630Start(t, dir, nil)
	p := bbsql.ReadCrashReport(dir)
	if p == nil || p.Count != 1 {
		t.Fatalf("the next start reported %+v, want one crash", p)
	}
	after := bl630List(t, dir)
	if len(after.pending) != 0 || len(after.reported) != 1 {
		t.Fatalf("after the report: %d raw, %d finished, %d reported, want only the marked file", len(after.pending), len(after.finished), len(after.reported))
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 0 {
		t.Fatalf("the report did not mark the file: %v %v", left, err)
	}

	// An immediate restart reports nothing new and keeps the one summary.
	bl630Start(t, dir, nil)
	if p2 := bbsql.ReadCrashReport(dir); p2 == nil || p2.Count != 1 || !p2.NewestUTC.Equal(p.NewestUTC) {
		t.Fatalf("a restart changed the report: %+v then %+v", p, p2)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 0 {
		t.Fatalf("a restart reported again: %v %v", left, err)
	}
	// The report carries a count and a UTC time only: never a path, a panic or driver text.
	text := bl630StatusText(t, dir)
	if strings.Contains(text, "panic") || strings.Contains(text, dir) || strings.Contains(text, "goroutine") {
		t.Fatalf("the status file carries dump text: %s", text)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	crash, ok := doc["crashReport"].(map[string]any)
	if !ok || len(crash) != 2 || crash["count"] != float64(1) {
		t.Fatalf("the report is not one bounded count/newest pair: %v", doc["crashReport"])
	}
}

// Several crashes that each died before they could report leave every dump for the next start, which turns them into ONE report.
func TestSQLCrashSeveralCrashesProduceExactlyOneBoundedReport(t *testing.T) {
	dir := bl630SQLDir(t)
	const crashes = 3
	for i := 0; i < crashes; i++ {
		bl630SpawnCrash(t, dir, bl630CrashWiring)
	}
	if before := bl630List(t, dir); len(before.pending) != 1 || len(before.finished) != crashes-1 {
		t.Fatalf("after %d crashes: %d raw and %d finished dumps", crashes, len(before.pending), len(before.finished))
	}

	bl630Start(t, dir, nil)
	p := bbsql.ReadCrashReport(dir)
	if p == nil || p.Count != crashes {
		t.Fatalf("the report is %+v, want one report counting %d crashes", p, crashes)
	}
	if p.Count > crashlog.DefaultMaxFiles {
		t.Fatalf("the report counted %d crashes, more than the retention keeps", p.Count)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 0 {
		t.Fatalf("the one report did not mark every file: %v %v", left, err)
	}
	if after := bl630List(t, dir); len(after.reported) != crashes || len(after.pending) != 0 {
		t.Fatalf("after the report: %d marked, %d raw", len(after.reported), len(after.pending))
	}
}

// A durable status write that fails leaves the files unmarked; the next start retries the same batch.
func TestSQLCrashFailedDurableWriteLeavesTheFilesUnmarkedAndRetries(t *testing.T) {
	dir := bl630SQLDir(t)
	bl630SpawnCrash(t, dir, bl630CrashRunner)
	// A folder where status.json has to be: the atomic replacement cannot succeed, so nothing may be acknowledged.
	blocker := bbsql.StatusPath(dir)
	if err := os.Mkdir(blocker, 0o700); err != nil {
		t.Fatal(err)
	}

	logs := bl630Start(t, dir, nil)
	if !strings.Contains(strings.Join(logs, "\n"), "Could not store the previous crash report") {
		t.Fatalf("the failed store was not logged: %v", logs)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 1 {
		t.Fatalf("a failed durable write marked the file: %v %v", left, err)
	}

	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	bl630Start(t, dir, nil)
	if p := bbsql.ReadCrashReport(dir); p == nil || p.Count != 1 {
		t.Fatalf("the retry did not report: %+v", p)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 0 {
		t.Fatalf("the retry did not mark the file: %v %v", left, err)
	}
}

// A tick, the status-off record and a clean stop all keep the one report.
func TestSQLCrashTickStatusOffAndCleanStopPreserveTheReport(t *testing.T) {
	dir := bl630SQLDir(t)
	bl630SpawnCrash(t, dir, bl630CrashRunner)
	// An auto-off state is the one tick that needs no server; it still writes the status file.
	if err := os.WriteFile(filepath.Join(dir, "state.json"),
		[]byte(`{"interval":60000000000,"failures":0,"autoOff":true,"slowStrikes":0,"state":"auto-off"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bl630Start(t, dir, func(_ context.Context, r *bbsql.Runner) error { return r.Tick(time.Now().UTC()) })
	want := bbsql.ReadCrashReport(dir)
	if want == nil || want.Count != 1 {
		t.Fatalf("the report after a tick is %+v", want)
	}
	if !strings.Contains(bl630StatusText(t, dir), `"auto-off"`) {
		t.Fatalf("the tick did not write its own status: %s", bl630StatusText(t, dir))
	}

	// A clean stop writes the off record and must carry the report over.
	if err := blackbox.PublishSQLStopped(filepath.Dir(dir)); err != nil {
		t.Fatal(err)
	}
	stopped := bl630StatusText(t, dir)
	if !strings.Contains(stopped, `"state":"off"`) || !strings.Contains(stopped, `"crashReport"`) {
		t.Fatalf("the clean stop erased the report: %s", stopped)
	}
	if got := bbsql.ReadCrashReport(dir); got == nil || got.Count != want.Count || !got.NewestUTC.Equal(want.NewestUTC) {
		t.Fatalf("the clean stop changed the report: %+v then %+v", want, got)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 0 {
		t.Fatalf("the clean stop unmarked a file: %v %v", left, err)
	}
}

// The persistent footprint: finished, reported and pending crash files together stay inside the reserved budget, and the sample
// share is reduced by exactly that budget.
func TestSQLCrashFootprintStaysInsideTheReservedBudget(t *testing.T) {
	// The smallest owner budget the validator accepts, so the reserve is a few MiB and the fixture stays small.
	cfg := blackbox.Config{KeepDays: 1, MaxGB: 0.1, MinFreePercent: 1}
	share := cfg.MaxBytes() / sqlBudgetShare
	budget := blackbox.SQLCrashBudget(share)
	if _, _, maxBytes := sqlDiskBounds(cfg); maxBytes != share-budget {
		t.Fatalf("the sample cap is %d, want the share %d minus the crash reserve %d", maxBytes, share, budget)
	}

	dir := bl630SQLDir(t)
	crash := blackbox.CrashDir(dir)
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	// More raw, finished and already-reported bytes than the reserve holds, each file well under it so the prune can always
	// leave the newest one whole.
	const each = 2 << 20
	names := []string{
		"crash-20261201T120000Z-101-go.pending",
		"crash-20261201T120100Z-102-go.txt",
		"crash-20261201T120200Z-103-go.reported.txt",
		"crash-20261201T120300Z-104-go.txt",
		"crash-20261201T120400Z-105-go.reported.txt",
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(crash, n), make([]byte, each), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if before := bl630List(t, dir); before.bytes <= budget {
		t.Fatalf("the fixture is %d bytes, which the reserve %d already holds: the assertion proves nothing", before.bytes, budget)
	}

	bl630StartWith(t, cfg, dir, nil)

	after := bl630List(t, dir)
	if after.bytes > budget {
		t.Fatalf("the crash folder holds %d bytes, over the reserved %d: %+v", after.bytes, budget, after)
	}
	if len(after.finished)+len(after.reported) > crashlog.DefaultMaxFiles {
		t.Fatalf("the crash folder holds %d finished files, over the retention count", len(after.finished)+len(after.reported))
	}
	// The pruned files are gone, not renamed: nothing but this package's own names is ever in the folder.
	if len(after.finished)+len(after.reported)+len(after.pending) == 0 {
		t.Fatal("the prune left nothing at all")
	}
}

// BL-630 (adversarial review, MUST), through the real wiring: a start that died after the durable write but after only some
// MarkReported calls leaves leftover files behind. The next start must keep the durable {3, T} and only acknowledge the
// leftover - never rebuild a smaller report from it.
func TestSQLCrashPartiallyMarkedBatchKeepsTheDurableReport(t *testing.T) {
	dir := bl630SQLDir(t)
	crash := blackbox.CrashDir(dir)
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	newest := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	if err := bbsql.WriteStatus(dir, bbsql.StatusDoc{State: "on", CrashReport: &bbsql.CrashReport{Count: 3, NewestUTC: newest}}); err != nil {
		t.Fatal(err)
	}
	// The one file the dead start never marked; it is older than the durable newest time.
	leftover := filepath.Join(crash, "crash-20261201T120000Z-101-go.txt")
	if err := os.WriteFile(leftover, []byte("scrubbed"), 0o600); err != nil {
		t.Fatal(err)
	}
	older := newest.Add(-time.Hour)
	if err := os.Chtimes(leftover, older, older); err != nil {
		t.Fatal(err)
	}

	bl630Start(t, dir, nil)

	got := bbsql.ReadCrashReport(dir)
	if got == nil || got.Count != 3 || !got.NewestUTC.Equal(newest) {
		t.Fatalf("the next start stepped the durable report back: %+v, want {3, %s}", got, newest)
	}
	if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
		t.Fatalf("the leftover file was not acknowledged: %v %v", left, err)
	}
}

// bl630RefusalFixture is a crash folder holding one finished, unmarked dump and a durable report {2, newest} that an
// earlier start wrote.
func bl630RefusalFixture(t *testing.T) (dir, earlier string, newest time.Time) {
	t.Helper()
	dir = bl630SQLDir(t)
	crash := blackbox.CrashDir(dir)
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	newest = time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	if err := bbsql.WriteStatus(dir, bbsql.StatusDoc{State: "on", CrashReport: &bbsql.CrashReport{Count: 2, NewestUTC: newest}}); err != nil {
		t.Fatal(err)
	}
	earlier = filepath.Join(crash, "crash-20261201T120000Z-101-go.txt")
	if err := os.WriteFile(earlier, []byte("scrubbed"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := newest.Add(time.Hour) // a genuinely new crash: it WOULD be counted if anything read the folder
	if err := os.Chtimes(earlier, at, at); err != nil {
		t.Fatal(err)
	}
	return dir, earlier, newest
}

// BL-630 review round 2 (defect 2, security): when the crash folder is refused (what SecureSQLCrashDir does for a reparse
// point, a hard link, an untrusted owner or an unexpected child), nothing vouches for what is in it - a junction would
// lead the scan and MarkReported somewhere else. So this start must not read, count or rename anything there: the file
// stays as it was, the durable report stays exactly as an earlier start left it, and only the fixed privacy sentence is
// logged, never a path or an OS error. (This replaces TestSQLCrashRefusedCaptureStillReportsEarlierDumps, which pinned
// the opposite.)
func TestSQLCrashRefusedFolderIsNeverReadCountedOrMarked(t *testing.T) {
	dir, earlier, newest := bl630RefusalFixture(t)
	hooks := bl630HooksFor(bl630Config(), "", nil)
	hooks.crashOptions.SecureDir = func(string) error { return errors.New("private refusal of the test") }
	listed := 0
	hooks.unreported = func(d string) ([]crashlog.Finished, error) { listed++; return crashlog.Unreported(d) }

	logs := bl630StartHooks(t, bl630Config(), dir, hooks)

	if listed != 0 {
		t.Fatalf("a refused crash folder was listed %d time(s)", listed)
	}
	if _, err := os.Stat(earlier); err != nil {
		t.Fatalf("a file in a refused crash folder was renamed or removed: %v", err)
	}
	if left, err := crashlog.Unreported(blackbox.CrashDir(dir)); err != nil || len(left) != 1 {
		t.Fatalf("a file in a refused crash folder was marked: %v %v", left, err)
	}
	got := bbsql.ReadCrashReport(dir)
	if got == nil || got.Count != 2 || !got.NewestUTC.Equal(newest) {
		t.Fatalf("a refused crash folder changed the durable report: %+v, want {2, %s}", got, newest)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "sql: Crash capture could not be made private.") {
		t.Fatalf("the privacy refusal was not logged as its own fixed sentence: %v", logs)
	}
	for _, forbidden := range []string{"Could not complete crash capture preparation.", "Could not read previous crash reports.",
		"Could not store the previous crash report", "Could not mark the previous crash report."} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("a refused folder logged %q: %v", forbidden, logs)
		}
	}
	if strings.Contains(joined, "private refusal") || strings.Contains(joined, dir) {
		t.Fatalf("a path or an OS error reached a log line: %v", logs)
	}
}

// The other half of the earlier finding still holds: a capture that fails AFTER the folder was proved private (here the
// pending file cannot be made private, so the runtime's crash output is not installed) must not silence the dumps an
// earlier start already captured and sanitized. The folder was verified, so they are scanned, counted and marked, and the
// generic fixed sentence is logged, not the privacy one.
func TestSQLCrashVerifiedFolderStillReportsWhenCaptureCannotStart(t *testing.T) {
	dir, earlier, newest := bl630RefusalFixture(t)
	hooks := bl630HooksFor(bl630Config(), "", nil)
	hooks.crashOptions.SecureDir = func(string) error { return nil }
	hooks.crashOptions.SecureFile = func(string) error { return errors.New("private file refusal of the test") }
	listed := 0
	hooks.unreported = func(d string) ([]crashlog.Finished, error) { listed++; return crashlog.Unreported(d) }

	logs := bl630StartHooks(t, bl630Config(), dir, hooks)

	if listed != 1 {
		t.Fatalf("a verified crash folder was listed %d time(s), want once", listed)
	}

	if _, err := os.Stat(earlier); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the earlier dump in a verified folder was not marked: %v", err)
	}
	got := bbsql.ReadCrashReport(dir)
	if got == nil || got.Count != 3 || !got.NewestUTC.Equal(newest.Add(time.Hour)) {
		t.Fatalf("a verified folder whose capture could not start = %+v, want {3, %s}", got, newest.Add(time.Hour))
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "sql: Could not complete crash capture preparation.") {
		t.Fatalf("the capture failure was not logged with the generic fixed sentence: %v", logs)
	}
	if strings.Contains(joined, "Crash capture could not be made private.") {
		t.Fatalf("a capture failure in a verified folder was logged as a privacy refusal: %v", logs)
	}
	if strings.Contains(joined, "private file refusal") || strings.Contains(joined, dir) {
		t.Fatalf("a path or an OS error reached a log line: %v", logs)
	}
}

// The decision itself, on every platform: only a folder SecureDir proved private may be listed, counted or marked, and
// the fixed sentence names a privacy refusal apart from any other capture trouble.
func TestSQLCrashScanDecisionOnlyTrustsAVerifiedFolder(t *testing.T) {
	other := errors.New("private capture trouble of the test")
	for _, c := range []struct {
		name       string
		folder     sqlCrashFolder
		captureErr error
		scan       bool
		line       string
	}{
		{"verified, capture running", sqlCrashFolderVerified, nil, true, ""},
		{"verified, capture failed later", sqlCrashFolderVerified, other, true, "sql: Could not complete crash capture preparation."},
		{"refused by the privacy check", sqlCrashFolderRefused, other, false, "sql: Crash capture could not be made private."},
		{"refused, whatever error came back", sqlCrashFolderRefused, nil, false, "sql: Crash capture could not be made private."},
		{"never checked (folder not created)", sqlCrashFolderUnchecked, other, false, "sql: Could not complete crash capture preparation."},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sqlCrashMayScan(c.folder); got != c.scan {
				t.Fatalf("sqlCrashMayScan = %v, want %v", got, c.scan)
			}
			if got := sqlCrashPrepLine(c.folder, c.captureErr); got != c.line {
				t.Fatalf("sqlCrashPrepLine = %q, want %q", got, c.line)
			}
		})
	}
	// The zero value is the unchecked state, so a start that never reached SecureDir can never scan by default.
	var zero sqlCrashFolder
	if sqlCrashMayScan(zero) {
		t.Fatal("the zero state of the crash folder is trusted")
	}
}

// Through the real wiring: a crash folder that cannot be created (a FILE sits where it should be) is never checked, so it
// is never listed either, and the generic sentence is logged.
func TestSQLCrashUncreatableFolderIsNeverListed(t *testing.T) {
	dir := bl630SQLDir(t)
	if err := os.WriteFile(blackbox.CrashDir(dir), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	hooks := bl630HooksFor(bl630Config(), "", nil)
	checked := false
	hooks.crashOptions.SecureDir = func(string) error { checked = true; return nil }
	listed := 0
	hooks.unreported = func(d string) ([]crashlog.Finished, error) { listed++; return crashlog.Unreported(d) }

	logs := bl630StartHooks(t, bl630Config(), dir, hooks)

	if checked || listed != 0 {
		t.Fatalf("a crash folder that could not be created was checked (%v) or listed (%d)", checked, listed)
	}
	if joined := strings.Join(logs, "\n"); !strings.Contains(joined, "sql: Could not complete crash capture preparation.") ||
		strings.Contains(joined, dir) {
		t.Fatalf("logs = %v", logs)
	}
}
