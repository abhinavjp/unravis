package sqlite

// RV-DAT-4 (plan W-34): the event counts preferScan reads follow an import by
// adding that import's own per-kind counts, counted as its events were written,
// instead of running a full GROUP BY over the case once per import. A full
// recount stays the fallback when no counts are cached or the cached ones are
// not those of the case just before the import. Whatever path made them, the
// counts must always equal a full GROUP BY. The case store has no way to delete
// or undo an import (events only arrive with an import, and nothing deletes
// from imports or events), so there is no delete case to test.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"reflect"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

// rvdat4Full is the full GROUP BY the cache stands for, and the newest import id.
func rvdat4Full(t *testing.T, db *sql.DB) (int64, int64, map[string]int64) {
	t.Helper()
	var gen int64
	if err := db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&gen); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT kind, count(*) FROM events GROUP BY kind`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var total int64
	kinds := map[string]int64{}
	for rows.Next() {
		var kind sql.NullString
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			t.Fatal(err)
		}
		kinds[kind.String] += n
		total += n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return gen, total, kinds
}

// rvdat4Check calls eventStats and fails unless it equals a full recount.
func rvdat4Check(t *testing.T, c *Case, db *sql.DB, step string) {
	t.Helper()
	st := c.eventStats(context.Background(), db)
	if st == nil {
		t.Fatalf("%s: eventStats returned nil", step)
	}
	gen, total, kinds := rvdat4Full(t, db)
	got := map[string]int64{}
	for k, n := range st.kinds {
		if n != 0 {
			got[k] = n
		}
	}
	if st.gen != gen || st.total != total || !reflect.DeepEqual(got, kinds) {
		t.Fatalf("%s: eventStats gen=%d total=%d kinds=%v, a full recount gives gen=%d total=%d kinds=%v",
			step, st.gen, st.total, got, gen, total, kinds)
	}
}

func rvdat4Recounts(c *Case) int {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	return c.statsRecounts
}

func TestRVDAT4ImportAddsItsOwnCountsWithoutARecount(t *testing.T) {
	ctx := context.Background()
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "RV-DAT-4")
	c := mustOpen(t, s, info.ID)
	db, err := c.handle()
	if err != nil {
		t.Fatal(err)
	}

	importSeries(t, c, "one", 30, 10)
	rvdat4Check(t, c, db, "after the first import")
	if n := rvdat4Recounts(c); n != 1 {
		t.Fatalf("first eventStats made %d full recounts, want 1", n)
	}

	// Later imports, one with kinds the case did not have yet: each adds its
	// own counts, and no full recount runs.
	mustImport(t, c, "two", 21) // cpu and wait
	rvdat4Check(t, c, db, "after an import of new kinds")
	importSeries(t, c, "three", 5, 50)
	rvdat4Check(t, c, db, "after a third import")
	mustImport(t, c, "four", 0) // an import with no events still moves the generation
	rvdat4Check(t, c, db, "after an empty import")
	if n := rvdat4Recounts(c); n != 1 {
		t.Fatalf("after three more imports eventStats made %d full recounts, want 1 (each import should add its own counts)", n)
	}

	// Imports that are refused commit nothing: the counts stay exact and no
	// recount runs.
	failing := func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		for _, e := range tEvents(c, "five", 6) {
			if err := emit(e); err != nil {
				return importer.Report{}, err
			}
		}
		return importer.Report{Rows: 6}, errors.New("the importer failed half way")
	}
	if _, err := c.Import(ctx, tMeta("five.csv"), tBody("five"), failing); err == nil {
		t.Fatal("a failing importer was accepted")
	}
	rvdat4Check(t, c, db, "after a failed import")
	if _, err := c.Import(ctx, tMeta("two-again.csv"), tBody("two"), tRun(tEvents(c, "two", 21))); !errors.Is(err, casestore.ErrDuplicate) {
		t.Fatalf("re-import of the same file: err=%v, want ErrDuplicate", err)
	}
	rvdat4Check(t, c, db, "after a duplicate file")
	if _, err := c.Import(ctx, tMeta("six.csv"), tBody("six"), tRun(tEvents(c, "two", 4))); !errors.Is(err, casestore.ErrDuplicateEvent) {
		t.Fatalf("an import repeating event ids: err=%v, want ErrDuplicateEvent", err)
	}
	rvdat4Check(t, c, db, "after a file with duplicate events")
	quarantined := func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		for _, e := range tEvents(c, "seven", 5) {
			_ = emit(e)
		}
		return importer.Report{Rows: 1}, &importer.QuarantineError{Reason: importer.ReasonUnscrubbedColumn, Column: "sql_text"}
	}
	if _, err := c.Import(ctx, tMeta("seven.csv"), bytes.NewReader([]byte("seven\n")), quarantined); !errors.Is(err, importer.ErrQuarantine) {
		t.Fatalf("quarantined import: err=%v", err)
	}
	rvdat4Check(t, c, db, "after a quarantined file")
	importSeries(t, c, "eight", 7, 0)
	rvdat4Check(t, c, db, "after an import that follows the refused ones")
	if n := rvdat4Recounts(c); n != 1 {
		t.Fatalf("after refused imports eventStats made %d full recounts, want 1", n)
	}

	// A reopened case has no counts cached: the first call recounts in full.
	_ = c.Close()
	c = mustOpen(t, s, info.ID)
	if db, err = c.handle(); err != nil {
		t.Fatal(err)
	}
	before := rvdat4Recounts(c)
	rvdat4Check(t, c, db, "after a reopen")
	if n := rvdat4Recounts(c) - before; n != 1 {
		t.Fatalf("eventStats on a reopened case made %d full recounts, want 1", n)
	}
	importSeries(t, c, "nine", 3, 3)
	rvdat4Check(t, c, db, "after an import on the reopened case")
	if n := rvdat4Recounts(c) - before; n != 1 {
		t.Fatalf("an import on the reopened case led to %d full recounts, want 1", n)
	}
}

// No counts cached, or counts that are not those of the case just before the
// import: the import leaves them alone and the next call recounts in full.
func TestRVDAT4MissingOrStaleCountsFallBackToAFullRecount(t *testing.T) {
	s, _ := newTestStore(t)
	c := mustOpen(t, s, mustCreate(t, s, "RV-DAT-4 fallback").ID)
	db, err := c.handle()
	if err != nil {
		t.Fatal(err)
	}

	importSeries(t, c, "one", 12, 4)
	importSeries(t, c, "two", 3, 9)
	c.statsMu.Lock()
	cached := c.stats
	c.statsMu.Unlock()
	if cached != nil {
		t.Fatalf("imports with no counts cached made counts of their own: %+v", cached)
	}
	rvdat4Check(t, c, db, "first call after imports with nothing cached")
	if n := rvdat4Recounts(c); n != 1 {
		t.Fatalf("%d full recounts, want 1", n)
	}

	// Counts that belong to an older generation, and wrong ones at that.
	gen, _, _ := rvdat4Full(t, db)
	c.statsMu.Lock()
	c.stats = &evStats{gen: gen - 1, total: 3, kinds: map[string]int64{"counter": 3}}
	c.statsMu.Unlock()
	importSeries(t, c, "three", 5, 5)
	rvdat4Check(t, c, db, "after an import over stale counts")
	if n := rvdat4Recounts(c); n != 2 {
		t.Fatalf("%d full recounts, want 2 (stale counts must be recounted)", n)
	}
}

// Readers that recount while imports commit never see, or leave behind, counts
// that differ from a full recount of the same generation: a recount stored under
// an older generation than the events it counted would have the next import's
// counts added twice.
func TestRVDAT4CountsStayExactWhileImportsAndReadsOverlap(t *testing.T) {
	s, _ := newTestStore(t)
	c := mustOpen(t, s, mustCreate(t, s, "RV-DAT-4 overlap").ID)
	db, err := c.handle()
	if err != nil {
		t.Fatal(err)
	}
	importSeries(t, c, "seed", 4, 4)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					// Drop the cache so recounts run while imports commit.
					c.statsMu.Lock()
					c.stats = nil
					c.statsMu.Unlock()
					c.eventStats(context.Background(), db)
				}
			}
		}()
	}
	for i, label := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		importSeries(t, c, label, 10+i, 20-i)
		rvdat4Check(t, c, db, "after overlapping import "+label)
	}
	close(stop)
	wg.Wait()
	rvdat4Check(t, c, db, "after overlapping imports and reads")
}

// An import that commits while a recount is between its read of the newest
// import id and its count is not counted by that recount; the import then adds
// its own counts once, and the result equals a full recount.
func TestRVDAT4ImportCommittedDuringARecountIsCountedOnce(t *testing.T) {
	s, _ := newTestStore(t)
	c := mustOpen(t, s, mustCreate(t, s, "RV-DAT-4 mid-recount").ID)
	db, err := c.handle()
	if err != nil {
		t.Fatal(err)
	}
	importSeries(t, c, "one", 6, 6)
	gen, _, _ := rvdat4Full(t, db)

	imported := make(chan error, 1)
	recountHook = func() {
		recountHook = nil
		go func() {
			_, err := c.Import(context.Background(), tMeta("two.csv"), tBody("two"), tRun(seriesEvents(c, "two", 9, 3)))
			imported <- err
		}()
		// Wait for the commit (the import then waits for the counts lock this
		// recount holds, to add its own counts).
		deadline := time.Now().Add(20 * time.Second)
		for {
			var now int64
			if err := db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&now); err == nil && now > gen {
				return
			}
			select {
			case err := <-imported:
				imported <- err
				return
			default:
			}
			if time.Now().After(deadline) {
				t.Error("the import did not commit")
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	defer func() { recountHook = nil }()
	if st := c.eventStats(context.Background(), db); st == nil || st.gen != gen {
		t.Fatalf("the recount during the import: %+v, want generation %d", st, gen)
	}
	if err := <-imported; err != nil {
		t.Fatal(err)
	}
	rvdat4Check(t, c, db, "after an import that committed during a recount")
	if n := rvdat4Recounts(c); n != 1 {
		t.Fatalf("%d full recounts, want 1", n)
	}
}

// An import that commits while a reader holds the counts lock (as it does across
// a full recount) waits for that lock only after it has let go of the import
// lock, the folder lock and its connection: a second import commits meanwhile.
// The updates that then arrive late, in either order, never leave or return
// counts that differ from a full recount, and a delta applied after a newer
// import never moves the cache.
func TestRVDAT4ImportDoesNotHoldItsLocksWhileWaitingForTheCounts(t *testing.T) {
	s, _ := newTestStore(t)
	c := mustOpen(t, s, mustCreate(t, s, "RV-DAT-4 lock wait").ID)
	db, err := c.handle()
	if err != nil {
		t.Fatal(err)
	}
	importSeries(t, c, "one", 6, 6)
	rvdat4Check(t, c, db, "before the imports")
	c.statsMu.Lock()
	before := c.stats // exact counts of generation gen
	c.statsMu.Unlock()
	gen := before.gen

	// Hold the counts lock, as a reader's recount does, while two imports run.
	c.statsMu.Lock()
	locked := true
	defer func() {
		if locked {
			c.statsMu.Unlock()
		}
	}()
	imported := make(chan error, 2)
	deadline := time.Now().Add(30 * time.Second)
	for i, label := range []string{"two", "three"} {
		go func() {
			_, err := c.Import(context.Background(), tMeta(label+".csv"), tBody(label), tRun(seriesEvents(c, label, 9, 3)))
			imported <- err
		}()
		want := gen + int64(i) + 1
		for {
			var now int64
			if err := db.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&now); err != nil {
				t.Fatal(err)
			}
			if now >= want {
				break
			}
			select {
			case err := <-imported:
				t.Fatalf("an import returned while the counts lock was held: %v", err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("with the counts lock held, the newest import is %d, want %d: an import holds its locks while it waits for the counts", now, want)
			}
			time.Sleep(time.Millisecond)
		}
		// The import may still be finishing after its commit; it then lets go of
		// the import lock without waiting for the counts. Only then does the next
		// one start: overlapping imports are refused after importWaitMax, so on a
		// busy PC the second one failed for a reason this test is not about.
		for !c.importMu.TryLock() {
			if time.Now().After(deadline) {
				t.Fatal("the import lock is held while an import waits for the counts lock")
			}
			time.Sleep(time.Millisecond)
		}
		c.importMu.Unlock()
	}
	if c.stats != before {
		t.Fatalf("the counts moved while their lock was held: %+v", c.stats)
	}

	// Release the lock: a read now races the two late updates and must still
	// equal a full recount.
	c.statsMu.Unlock()
	locked = false
	rvdat4Check(t, c, db, "while the late updates land")
	for i := 0; i < 2; i++ {
		if err := <-imported; err != nil {
			t.Fatal(err)
		}
	}
	rvdat4Check(t, c, db, "after both late updates")

	// The window itself, made deterministic: the cache still holds generation
	// gen, two newer imports have committed, and their updates have not run yet.
	// eventStats must recount, and the late updates must then change nothing.
	c.statsMu.Lock()
	c.stats = before
	c.statsMu.Unlock()
	recounts := rvdat4Recounts(c)
	rvdat4Check(t, c, db, "with the counts of an older generation cached")
	if n := rvdat4Recounts(c) - recounts; n != 1 {
		t.Fatalf("an older cache led to %d full recounts, want 1", n)
	}
	c.statsMu.Lock()
	after := c.stats
	c.statsMu.Unlock()
	c.addImportStats(gen, gen+1, map[string]int64{"counter": 9, "metric": 3})
	c.addImportStats(gen+1, gen+2, map[string]int64{"counter": 9, "metric": 3})
	c.statsMu.Lock()
	moved := c.stats != after
	c.statsMu.Unlock()
	if moved {
		t.Fatal("a late update moved counts that were already of a newer generation")
	}
	rvdat4Check(t, c, db, "after late updates")
	if n := rvdat4Recounts(c) - recounts; n != 1 {
		t.Fatalf("%d full recounts after the late updates, want 1", n)
	}
}
