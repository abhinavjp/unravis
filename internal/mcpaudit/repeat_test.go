package mcpaudit_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"

	"api-audit-explorer/internal/mcpaudit"
)

func denied(profile, code string, at time.Time) mcpaudit.Event {
	return mcpaudit.Event{ProfileID: profile, ProfileRev: 1, Kind: mcpaudit.KindDenied, Tool: "t", OpClass: "read", Outcome: mcpaudit.OutcomeDenied, Code: code, Time: at}
}

// SWP-1125-1: identical consecutive denied rows are one row with a count; a different row or another profile breaks the run.
func TestIdenticalDeniedRowsFoldIntoOneWithACount(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		if err := db.Record(ctx, denied("a", "budget", t0.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	// another host's row between two of ours does not break our run
	if err := db.Record(ctx, denied("b", "budget", t0)); err != nil {
		t.Fatal(err)
	}
	if err := db.Record(ctx, denied("a", "budget", t0.Add(9*time.Second))); err != nil {
		t.Fatal(err)
	}
	rows, err := db.RecentEvents(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want one row per host, got %d: %+v", len(rows), rows)
	}
	for _, r := range rows {
		switch r.ProfileID {
		case "a":
			if r.Repeat != 6 {
				t.Errorf("a: repeat %d, want 6", r.Repeat)
			}
			if !r.Time.Equal(t0.Add(9 * time.Second)) {
				t.Errorf("a: time %v, want the latest of the run", r.Time)
			}
		case "b":
			if r.Repeat != 1 {
				t.Errorf("b: repeat %d, want 1", r.Repeat)
			}
		}
	}
	// a different code breaks the run, and the next identical one folds into the new row
	for _, c := range []string{"permission", "permission"} {
		if err := db.Record(ctx, denied("a", c, t0.Add(20*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	// an admit row in between also breaks a run
	if err := db.Record(ctx, mcpaudit.Event{ProfileID: "a", Kind: mcpaudit.KindAdmit, Time: t0.Add(30 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if err := db.Record(ctx, denied("a", "permission", t0.Add(31*time.Second))); err != nil {
		t.Fatal(err)
	}
	n, _ := db.CountEvents(ctx)
	if n != 5 {
		t.Fatalf("rows: %d, want 5", n)
	}
}

func TestOnlyDeniedRowsFoldAndTheCountIsBounded(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if err := db.Record(ctx, mcpaudit.Event{ProfileID: "a", Kind: mcpaudit.KindEnd, Tool: "t", Time: t0}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := db.CountEvents(ctx); n != 3 {
		t.Fatalf("end rows were folded: %d", n)
	}
	// a caller that carries a huge count cannot overflow the column
	if err := db.Record(ctx, mcpaudit.Event{ProfileID: "c", ProfileRev: 1, Kind: mcpaudit.KindDenied, Repeat: 1 << 62, Time: t0}); err != nil {
		t.Fatal(err)
	}
	if err := db.Record(ctx, mcpaudit.Event{ProfileID: "c", ProfileRev: 1, Kind: mcpaudit.KindDenied, Repeat: 1 << 62, Time: t0}); err != nil {
		t.Fatal(err)
	}
	rows, _ := db.RecentEvents(ctx, 10)
	for _, r := range rows {
		if r.ProfileID == "c" && (r.Repeat < 1 || r.Repeat > 1_000_000_000) {
			t.Fatalf("the count escaped its bound: %d", r.Repeat)
		}
	}
}

// SWP-1125-1 (a): one host cannot push the others out of the ledger.
func TestOneHostCannotFillTheLedger(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	now := time.Now().UTC()
	if _, err := mcpaudit.ExecForTest(db, `INSERT INTO audit_events(ts,profile_id,profile_rev,kind) VALUES(?,?,?,?)`, now.UnixMilli(), "quiet", 1, "end"); err != nil {
		t.Fatal(err)
	}
	over := mcpaudit.MaxEventsPerProfile + 700
	if _, err := mcpaudit.ExecForTest(db, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?) INSERT INTO audit_events(ts,profile_id,profile_rev,kind) SELECT ?,'loud',1,'end' FROM n`, over, now.UnixMilli()+1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Prune(ctx, now); err != nil {
		t.Fatal(err)
	}
	loud, _ := mcpaudit.CountForTest(db, "loud")
	quiet, _ := mcpaudit.CountForTest(db, "quiet")
	if loud != mcpaudit.MaxEventsPerProfile {
		t.Errorf("the loud host keeps %d rows, want %d", loud, mcpaudit.MaxEventsPerProfile)
	}
	if quiet != 1 {
		t.Errorf("the quiet host's row was lost: %d", quiet)
	}
}

// A store from before the count existed is upgraded in place; its rows read as one call each.
func TestVersionFiveStoreGainsTheRepeatColumn(t *testing.T) {
	dir := t.TempDir()
	db, _, err := mcpaudit.Open(ctx, dir, prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Record(ctx, mcpaudit.Event{ProfileID: "a", Kind: mcpaudit.KindEnd, Tool: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	raw := openRaw(t, dir)
	for _, q := range []string{"ALTER TABLE audit_events DROP COLUMN repeats", "PRAGMA user_version=5"} {
		if _, err := raw.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = raw.Close()
	db, _, err = mcpaudit.Open(ctx, dir, prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.RecentEvents(ctx, 5)
	if err != nil || len(rows) != 1 || rows[0].Repeat != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	if got := userVersionOf(t, filepath.Join(dir, mcpaudit.FileName)); got != 6 {
		t.Fatalf("version %d, want 6", got)
	}
}

func openRaw(t *testing.T, dir string) *sql.DB {
	t.Helper()
	raw, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(filepath.Join(dir, mcpaudit.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
