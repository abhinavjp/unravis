package bbsql

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/crashlog"
)

func TestSQLCrashReportDurableFailureRetriesAndTicksPreserve(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	crash := filepath.Join(dir, "crash")
	if err := os.Mkdir(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	var files []crashlog.Finished
	for i, name := range []string{"crash-a.txt", "crash-b.txt"} {
		p := filepath.Join(crash, name)
		if err := os.WriteFile(p, []byte("scrubbed"), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, crashlog.Finished{Path: p, Time: now.Add(-time.Duration(i) * time.Hour)})
	}
	// A real failed replacement must leave both files unmarked.
	if err := os.Mkdir(StatusPath(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := r.ReportCrashes(files); err == nil {
		t.Fatal("failed durable replacement succeeded")
	}
	unmarked, err := crashlog.Unreported(crash)
	if err != nil || len(unmarked) != 2 {
		t.Fatalf("failure marked files: %v %v", unmarked, err)
	}
	if err := os.Remove(StatusPath(dir)); err != nil {
		t.Fatal(err)
	}
	// A sync failure also must not mark; the next write retries the same batch.
	r.statusSync = func(*os.File) error { return errors.New("private sync failure") }
	if err := r.writeStatus(); err == nil {
		t.Fatal("failed status sync succeeded")
	}
	unmarked, err = crashlog.Unreported(crash)
	if err != nil || len(unmarked) != 2 {
		t.Fatalf("sync failure marked files: %v %v", unmarked, err)
	}
	r.statusSync = nil
	r.state = State{State: "auto-off", AutoOff: true}
	if err := r.Tick(now); err != nil {
		t.Fatal(err)
	}
	p := ReadCrashReport(dir)
	if p == nil || p.Count != 2 || !p.NewestUTC.Equal(now) {
		t.Fatalf("batch report = %+v", p)
	}
	unmarked, err = crashlog.Unreported(crash)
	if err != nil || len(unmarked) != 0 {
		t.Fatalf("durable write did not mark: %v %v", unmarked, err)
	}
	for i := 0; i < 3; i++ {
		if err := r.writeStatus(); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(crash)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".reported.reported") {
			t.Fatalf("repeat marking: %s", e.Name())
		}
	}
	// Restart and status-off retain the one summary, not an event list.
	restarted := NewRunner(dir, ConnConfig{})
	restarted.Now = r.Now
	restarted.state = State{State: "off", AutoOff: true}
	if err := restarted.writeStatus(); err != nil {
		t.Fatal(err)
	}
	p = ReadCrashReport(dir)
	if p == nil || p.Count != 2 {
		t.Fatalf("restart/off erased report: %+v", p)
	}
}

func TestSQLCrashReportBounds(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, p := range []*CrashReport{
		{Count: 0, NewestUTC: now}, {Count: 11, NewestUTC: now}, {Count: 1},
		{Count: 1, NewestUTC: now.Add(2 * time.Minute)}, {Count: 1, NewestUTC: now.In(time.FixedZone("offset", 3600))},
	} {
		if ValidCrashReport(p, now) {
			t.Fatalf("accepted invalid report: %+v", p)
		}
	}
}

// bl630Durable writes a durable status file that carries exactly this report.
func bl630Durable(t *testing.T, dir string, p *CrashReport) {
	t.Helper()
	if err := WriteStatus(dir, StatusDoc{State: "on", CrashReport: p}); err != nil {
		t.Fatal(err)
	}
}

// bl630Leftover makes one finished, unmarked crash file older than newest.
func bl630Leftover(t *testing.T, crash string, newest time.Time) []crashlog.Finished {
	t.Helper()
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(crash, "crash-20261201T100000Z-101-go.txt")
	if err := os.WriteFile(p, []byte("scrubbed"), 0o600); err != nil {
		t.Fatal(err)
	}
	older := newest.Add(-time.Hour)
	if err := os.Chtimes(p, older, older); err != nil {
		t.Fatal(err)
	}
	files, err := crashlog.Unreported(crash)
	if err != nil || len(files) != 1 {
		t.Fatalf("the leftover file was not found: %v %v", files, err)
	}
	return files
}

// BL-630 (adversarial review, MUST): a start that died after the durable write but after only some MarkReported calls leaves
// leftover files behind. Rebuilding the summary from those alone would replace an already durable {3, T3} with {1, T1} and
// lose crashes that were already reported. The next start keeps {3, T3}, and still acknowledges the leftover.
func TestSQLCrashReportNeverStepsBackFromAPartiallyMarkedBatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	newest := now.Add(-time.Hour)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	bl630Durable(t, dir, &CrashReport{Count: 3, NewestUTC: newest})
	files := bl630Leftover(t, crash, newest)

	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes(files); err != nil {
		t.Fatalf("the next start refused the leftover batch: %v", err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != 3 || !got.NewestUTC.Equal(newest) {
		t.Fatalf("the next start stepped the durable report back: %+v, want {3, %s}", got, newest)
	}
	left, err := crashlog.Unreported(crash)
	if err != nil || len(left) != 0 {
		t.Fatalf("the leftover file was not acknowledged: %v %v", left, err)
	}
}

// A genuinely new batch still counts: the summary moves forward, never back. The count is cumulative (review round 2), so
// the three new crashes are added to the one already reported.
func TestSQLCrashReportCountsANewBatchForward(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	bl630Durable(t, dir, &CrashReport{Count: 1, NewestUTC: now.Add(-3 * time.Hour)})
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	var files []crashlog.Finished
	for i, name := range []string{"crash-a.txt", "crash-b.txt", "crash-c.txt"} {
		p := filepath.Join(crash, name)
		if err := os.WriteFile(p, []byte("scrubbed"), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, crashlog.Finished{Path: p, Time: now.Add(-time.Duration(i) * time.Minute)})
	}
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes(files); err != nil {
		t.Fatal(err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != 4 || !got.NewestUTC.Equal(now) {
		t.Fatalf("a new batch was not counted forward: %+v, want {4, %s}", got, now)
	}
}

// BL-630 (adversarial review, SHOULD): a clock that stepped back makes the dump look like it is in the future. The writer
// clamps the newest time to now instead of refusing the report on every start forever.
func TestSQLCrashReportClampsADumpTimeAheadOfTheClock(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(crash, "crash-a.txt")
	if err := os.WriteFile(p, []byte("scrubbed"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes([]crashlog.Finished{{Path: p, Time: now.Add(3 * time.Hour)}}); err != nil {
		t.Fatalf("a dump dated ahead of the clock was refused: %v", err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != 1 || !got.NewestUTC.Equal(now) {
		t.Fatalf("clamped report = %+v, want one crash at now", got)
	}
}

// BL-630 (adversarial review, SHOULD): the same clock step back must not erase an already durable report. The writer keeps
// it (count in range, real UTC instant) so the next status write does not drop the summary; readers still refuse to answer
// a time ahead of their clock.
func TestReadCrashReportKeepsADurableReportAheadOfTheClock(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ahead := now.Add(2 * time.Hour)
	dir := t.TempDir()
	bl630Durable(t, dir, &CrashReport{Count: 2, NewestUTC: ahead})

	got := ReadCrashReport(dir)
	if got == nil || got.Count != 2 || !got.NewestUTC.Equal(ahead) {
		t.Fatalf("a durable report ahead of the clock was dropped: %+v", got)
	}
	if ValidCrashReport(got, now) {
		t.Fatal("a reader answered a report dated ahead of its own clock")
	}
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.writeStatus(); err != nil {
		t.Fatal(err)
	}
	if after := ReadCrashReport(dir); after == nil || after.Count != 2 || !after.NewestUTC.Equal(ahead) {
		t.Fatalf("the next status write erased the durable report: %+v", after)
	}
	// A damaged count is still refused: the range rule is unchanged.
	bl630Durable(t, dir, &CrashReport{Count: 99, NewestUTC: ahead})
	if ReadCrashReport(dir) != nil {
		t.Fatal("a durable report with a count outside the retention was kept")
	}
}

// bl630NewCrash makes one finished, unmarked crash file whose crash time is at.
func bl630NewCrash(t *testing.T, crash, name string, at time.Time) crashlog.Finished {
	t.Helper()
	if err := os.MkdirAll(crash, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(crash, name)
	if err := os.WriteFile(p, []byte("scrubbed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return crashlog.Finished{Path: p, Time: at.UTC()}
}

// BL-630 review round 2 (defect 1): the count is cumulative - how many crashes this service has reported, never fewer.
// A durable {3, T-3h} and exactly ONE genuinely new crash must become {4, time of that crash}; max() kept it at 3.
func TestSQLCrashReportCountsOneNewCrashAfterALargerDurableReport(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	bl630Durable(t, dir, &CrashReport{Count: 3, NewestUTC: now.Add(-3 * time.Hour)})
	at := now.Add(-time.Minute)
	files := []crashlog.Finished{bl630NewCrash(t, crash, "crash-20261201T115900Z-201-go.txt", at)}

	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes(files); err != nil {
		t.Fatal(err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != 4 || !got.NewestUTC.Equal(at) {
		t.Fatalf("one new crash after a durable {3, T-3h} = %+v, want {4, %s}", got, at)
	}
	if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
		t.Fatalf("the new crash was not acknowledged: %v %v", left, err)
	}
}

// A start can find both a leftover of the batch the durable report already counted (its time is not after the durable
// newest time) and a genuinely new crash. Only the new one is added; both are acknowledged.
func TestSQLCrashReportCountsOnlyTheNewFilesOfAMixedBatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	durableNewest := now.Add(-2 * time.Hour)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	bl630Durable(t, dir, &CrashReport{Count: 3, NewestUTC: durableNewest})
	leftover := bl630NewCrash(t, crash, "crash-20261201T090000Z-101-go.txt", durableNewest.Add(-time.Hour))
	same := bl630NewCrash(t, crash, "crash-20261201T100000Z-102-go.txt", durableNewest) // the durable newest itself: already counted
	fresh := bl630NewCrash(t, crash, "crash-20261201T115000Z-202-go.txt", now.Add(-10*time.Minute))

	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes([]crashlog.Finished{leftover, same, fresh}); err != nil {
		t.Fatal(err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != 4 || !got.NewestUTC.Equal(fresh.Time) {
		t.Fatalf("mixed batch = %+v, want {4, %s}: the leftovers were counted twice or the new crash was lost", got, fresh.Time)
	}
	if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
		t.Fatalf("a file of the mixed batch was not acknowledged: %v %v", left, err)
	}
}

// A crash loop: every restart finds exactly the one dump the previous run left. Each start must count forward, so the
// operator sees 1, 2, 3 - not 1 for ever.
func TestSQLCrashReportCountsEveryRestartOfACrashLoop(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	for i := 1; i <= 3; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		f := bl630NewCrash(t, crash, fmt.Sprintf("crash-20261201T12%02d00Z-30%d-go.txt", i, i), at)
		r := NewRunner(dir, ConnConfig{})
		r.Now = func() time.Time { return at.Add(time.Second) }
		if err := r.ReportCrashes([]crashlog.Finished{f}); err != nil {
			t.Fatal(err)
		}
		got := ReadCrashReport(dir)
		if got == nil || got.Count != i || !got.NewestUTC.Equal(at) {
			t.Fatalf("restart %d of a crash loop = %+v, want {%d, %s}", i, got, i, at)
		}
	}
}

// The count stays inside the retention bound every reader enforces (crashReportShape): it saturates at
// crashlog.DefaultMaxFiles instead of being refused, so a long crash loop still reports and still marks its files.
func TestSQLCrashReportSaturatesAtTheRetentionBound(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, durable := range []int{crashlog.DefaultMaxFiles - 1, crashlog.DefaultMaxFiles} {
		dir := t.TempDir()
		crash := filepath.Join(dir, "crash")
		bl630Durable(t, dir, &CrashReport{Count: durable, NewestUTC: now.Add(-time.Hour)})
		files := []crashlog.Finished{
			bl630NewCrash(t, crash, "crash-20261201T115000Z-401-go.txt", now.Add(-10*time.Minute)),
			bl630NewCrash(t, crash, "crash-20261201T115500Z-402-go.txt", now.Add(-5*time.Minute)),
			bl630NewCrash(t, crash, "crash-20261201T115800Z-403-go.txt", now.Add(-2*time.Minute)),
		}
		r := NewRunner(dir, ConnConfig{})
		r.Now = func() time.Time { return now }
		if err := r.ReportCrashes(files); err != nil {
			t.Fatalf("durable %d: a report past the retention bound was refused: %v", durable, err)
		}
		got := ReadCrashReport(dir)
		if got == nil || got.Count != crashlog.DefaultMaxFiles || !got.NewestUTC.Equal(now.Add(-2*time.Minute)) {
			t.Fatalf("durable %d plus 3 new = %+v, want {%d, %s}", durable, got, crashlog.DefaultMaxFiles, now.Add(-2*time.Minute))
		}
		if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
			t.Fatalf("durable %d: the files were not acknowledged: %v %v", durable, left, err)
		}
	}
}

// BL-630 review round 3 (finding 1b): the durable report is carried from one status write to the next through
// ReadCrashReport. A key this build does not know (one a newer SQL service wrote before a downgrade) must not make it drop
// the report, or the next write would lose the cumulative count for good.
func TestReadCrashReportIgnoresAKeyANewerRunnerAdds(t *testing.T) {
	dir := t.TempDir()
	body := `{"enabled":true,"state":"on","failures":0,"slowReads":2,"crashReport":{"count":4,"newestUTC":"2026-12-01T12:00:00Z"},"futureKey":[1,2,3]}`
	if err := os.WriteFile(StatusPath(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	p := ReadCrashReport(dir)
	if p == nil || p.Count != 4 || !p.NewestUTC.Equal(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("an unknown key lost the durable report: %+v", p)
	}
	// Still strict where it matters: a second JSON value or a damaged report is not carried over.
	for _, bad := range []string{
		body + ` {}`,
		`{"enabled":true,"state":"on","failures":0,"crashReport":{"count":11,"newestUTC":"2026-12-01T12:00:00Z"},"futureKey":1}`,
	} {
		if err := os.WriteFile(StatusPath(dir), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if p := ReadCrashReport(dir); p != nil {
			t.Fatalf("carried over %+v from %s", p, bad)
		}
	}
}

// BL-630 review round 3 (finding 3): a crash file acknowledged in the durable report and then deleted (by hand, or by a
// prune) can never be renamed. MarkReported's "not there" is an acknowledgement, not a failure: the file leaves the
// pending list and nothing is logged on later status writes. Any other failure stays pending and is retried on every
// write, but its sentence is logged once per file, not on every write for ever.
func TestSQLCrashMarkOfADeletedFileIsAcknowledgedAndOtherFailuresLogOnce(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const sentence = "sql: Could not mark the previous crash report."
	countLogs := func(logs []string) int {
		n := 0
		for _, l := range logs {
			if l == sentence {
				n++
			}
		}
		return n
	}

	t.Run("deleted file", func(t *testing.T) {
		dir := t.TempDir()
		r := NewRunner(dir, ConnConfig{})
		r.Now = func() time.Time { return now }
		var logs []string
		r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
		gone := crashlog.Finished{Path: filepath.Join(dir, "crash", "crash-20261201T110000Z-101-go.txt"), Time: now.Add(-time.Hour)}
		if err := r.ReportCrashes([]crashlog.Finished{gone}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			if err := r.writeStatus(); err != nil {
				t.Fatal(err)
			}
		}
		if len(r.pendingCrashes) != 0 {
			t.Fatalf("a deleted file stays pending for ever: %+v", r.pendingCrashes)
		}
		if n := countLogs(logs); n != 0 {
			t.Fatalf("a deleted file was logged %d times: %q", n, logs)
		}
		if p := ReadCrashReport(dir); p == nil || p.Count != 1 {
			t.Fatalf("the report of the deleted file = %+v", p)
		}
	})

	t.Run("other failure", func(t *testing.T) {
		dir := t.TempDir()
		r := NewRunner(dir, ConnConfig{})
		r.Now = func() time.Time { return now }
		var logs []string
		r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
		crash := filepath.Join(dir, "crash")
		f := bl630NewCrash(t, crash, "crash-20261201T110000Z-101-go.txt", now.Add(-time.Hour))
		// The rename target is taken by a non-empty folder: the rename fails on every platform, and not with "not there".
		blocker := strings.TrimSuffix(f.Path, ".txt") + ".reported.txt"
		if err := os.MkdirAll(filepath.Join(blocker, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := r.ReportCrashes([]crashlog.Finished{f}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			if err := r.writeStatus(); err != nil {
				t.Fatal(err)
			}
		}
		if len(r.pendingCrashes) != 1 {
			t.Fatalf("a file that could not be marked was dropped: %+v", r.pendingCrashes)
		}
		if n := countLogs(logs); n != 1 {
			t.Fatalf("the failure was logged %d times over 6 writes, want once: %q", n, logs)
		}
		// Once the obstacle is gone the retry marks it, and nothing more is logged.
		if err := os.RemoveAll(blocker); err != nil {
			t.Fatal(err)
		}
		if err := r.writeStatus(); err != nil {
			t.Fatal(err)
		}
		if len(r.pendingCrashes) != 0 {
			t.Fatalf("the retry did not mark the file: %+v", r.pendingCrashes)
		}
		if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
			t.Fatalf("still unreported: %v %v", left, err)
		}
		if n := countLogs(logs); n != 1 {
			t.Fatalf("logged %d times, want once: %q", n, logs)
		}
	})
}

// BL-630 review round 3 (finding 4): when more finished, unreported files exist than are kept (a prune failed, or a crash
// loop outran it), the report used to be refused outright - nothing was written and nothing was marked, so every start
// found the same pile and the crashes were never reported. Now the newest crashlog.DefaultMaxFiles are reported (the
// count saturates there anyway) and every file is acknowledged.
func TestSQLCrashReportMoreFilesThanKeptStillReportsAndAcknowledgesAll(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	crash := filepath.Join(dir, "crash")
	var files []crashlog.Finished
	total := crashlog.DefaultMaxFiles + 3
	for i := 0; i < total; i++ {
		at := now.Add(-time.Duration(total-i) * time.Minute)
		files = append(files, bl630NewCrash(t, crash, fmt.Sprintf("crash-20261201T11%02d00Z-%d-go.txt", i, 500+i), at))
	}
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	if err := r.ReportCrashes(files); err != nil {
		t.Fatalf("%d files were refused: %v", total, err)
	}
	got := ReadCrashReport(dir)
	if got == nil || got.Count != crashlog.DefaultMaxFiles || !got.NewestUTC.Equal(now.Add(-time.Minute)) {
		t.Fatalf("report = %+v, want {%d, %s}", got, crashlog.DefaultMaxFiles, now.Add(-time.Minute))
	}
	if left, err := crashlog.Unreported(crash); err != nil || len(left) != 0 {
		t.Fatalf("not every file was acknowledged: %d left, %v", len(left), err)
	}
	// The input order does not matter: the newest are chosen by time, not by position.
	dir2 := t.TempDir()
	crash2 := filepath.Join(dir2, "crash")
	var rev []crashlog.Finished
	for i := total - 1; i >= 0; i-- {
		at := now.Add(-time.Duration(total-i) * time.Minute)
		rev = append(rev, bl630NewCrash(t, crash2, fmt.Sprintf("crash-20261201T11%02d00Z-%d-go.txt", i, 500+i), at))
	}
	r2 := NewRunner(dir2, ConnConfig{})
	r2.Now = func() time.Time { return now }
	if err := r2.ReportCrashes(rev); err != nil {
		t.Fatal(err)
	}
	if got := ReadCrashReport(dir2); got == nil || got.Count != crashlog.DefaultMaxFiles || !got.NewestUTC.Equal(now.Add(-time.Minute)) {
		t.Fatalf("reverse order report = %+v", got)
	}
}
