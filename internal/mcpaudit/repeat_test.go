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

// The global cap counts rows. A host that keeps writing and losing rows pushes the highest id up without adding rows; that must not delete the
// other hosts' older rows (the cap was once "highest id minus the cap").
func TestGlobalCapCountsRowsNotIds(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	defer mcpaudit.SetCapsForTest(50, 20)()
	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		if err := db.Record(ctx, mcpaudit.Event{ProfileID: "quiet", ProfileRev: 1, Kind: mcpaudit.KindEnd, Tool: "t", Time: now}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 400; i++ { // eight times the global cap in ids, 20 rows kept
		if err := db.Record(ctx, mcpaudit.Event{ProfileID: "loud", ProfileRev: 1, Kind: mcpaudit.KindEnd, Tool: "t", Time: now}); err != nil {
			t.Fatal(err)
		}
		if i%10 == 9 {
			if _, err := db.Prune(ctx, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	if q, _ := mcpaudit.CountForTest(db, "quiet"); q != 5 {
		t.Fatalf("the quiet host keeps %d rows, want 5", q)
	}
	if l, _ := mcpaudit.CountForTest(db, "loud"); l != 20 {
		t.Fatalf("the loud host keeps %d rows, want 20", l)
	}
	// and the global cap still holds when it is really exceeded: many hosts at 20 rows each
	for h := 0; h < 5; h++ {
		for i := 0; i < 20; i++ {
			if err := db.Record(ctx, mcpaudit.Event{ProfileID: "h" + string(rune('a'+h)), ProfileRev: 1, Kind: mcpaudit.KindEnd, Tool: "t", Time: now}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Prune(ctx, now); err != nil {
		t.Fatal(err)
	}
	if n, _ := db.CountEvents(ctx); n != 50 {
		t.Fatalf("rows after the global cap: %d, want 50", n)
	}
}

// A folded denial is the newest row: the ledger lists newest first, and the count and the latest time are on the row that sorts first.
func TestFoldedDenialSortsNewest(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, e := range []mcpaudit.Event{
		denied("a", "budget", t0),
		denied("b", "budget", t0.Add(time.Second)),
		denied("a", "budget", t0.Add(2*time.Second)), // folds into a's row, which becomes the newest
	} {
		if err := db.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.RecentEvents(ctx, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows: %v %+v", err, rows)
	}
	if rows[0].ProfileID != "a" || rows[0].Repeat != 2 || !rows[0].Time.Equal(t0.Add(2*time.Second)) || rows[1].ProfileID != "b" {
		t.Fatalf("the folded row is not the newest: %+v", rows)
	}
}

// Only truly consecutive identical denied rows fold: whatever row of the profile came last in the ledger, in order of writing, ends the run,
// even when its time is older (a slow call that ends after a later denial).
func TestAdmitOrEndRowWrittenBetweenBreaksTheRun(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	fp := []byte("keyed-digest")
	d1 := denied("a", "budget", t0.Add(10*time.Second))
	d1.Fingerprint = fp
	d2 := denied("a", "budget", t0.Add(11*time.Second))
	d2.Fingerprint = fp
	for _, e := range []mcpaudit.Event{
		d1,
		{ProfileID: "a", ProfileRev: 1, Kind: mcpaudit.KindEnd, Tool: "t", Time: t0}, // written later, timed earlier
		d2,
	} {
		if err := db.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := db.CountEvents(ctx); n != 3 {
		t.Fatalf("a denial folded across an end row: %d rows, want 3", n)
	}
	// the same digest folds, another digest does not
	d3 := d2
	d3.Time = t0.Add(12 * time.Second)
	if err := db.Record(ctx, d3); err != nil {
		t.Fatal(err)
	}
	d4 := d3
	d4.Fingerprint = []byte("another-digest")
	if err := db.Record(ctx, d4); err != nil {
		t.Fatal(err)
	}
	rows, _ := db.RecentEvents(ctx, 10)
	if len(rows) != 4 || rows[0].Repeat != 1 || rows[1].Repeat != 2 {
		t.Fatalf("want 4 rows, newest with count 1 then the folded pair: %+v", rows)
	}
}

// Many writers of the same denial lose no count.
func TestConcurrentIdenticalDenialsLoseNoCount(t *testing.T) {
	db, _, err := mcpaudit.Open(ctx, t.TempDir(), prot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	const writers, each = 6, 20
	errs := make(chan error, writers)
	for w := 0; w < writers; w++ {
		go func() {
			var e error
			for i := 0; i < each && e == nil; i++ {
				e = db.Record(ctx, denied("a", "budget", t0))
			}
			errs <- e
		}()
	}
	for w := 0; w < writers; w++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	rows, _ := db.RecentEvents(ctx, 10)
	total := 0
	for _, r := range rows {
		total += r.Repeat
	}
	if total != writers*each {
		t.Fatalf("counted %d denials in %d rows, want %d", total, len(rows), writers*each)
	}
}
