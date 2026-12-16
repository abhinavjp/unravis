package bbsql

import (
	"errors"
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

// A genuinely new batch still counts: the summary moves forward, never back.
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
	if got == nil || got.Count != 3 || !got.NewestUTC.Equal(now) {
		t.Fatalf("a new batch was not counted forward: %+v", got)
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
