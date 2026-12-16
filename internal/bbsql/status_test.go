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
	p := ReadCrashReport(dir, now)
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
	p = ReadCrashReport(dir, now)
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
