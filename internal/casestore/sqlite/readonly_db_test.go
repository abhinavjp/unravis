package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/sealedfile"
)

// dbFixture is a cases folder with one dpapi case holding 40 events (source "toy-csv", kinds cpu and wait alternating, one per second,
// every fifth of severity error) and one case of each locked kind, all stores closed.
type dbFixture struct {
	roFixture
	events []evidence.Event
}

func buildDBFixture(t *testing.T) dbFixture {
	t.Helper()
	f := dbFixture{roFixture: buildRoFixture(t)}
	// buildRoFixture's dpapi case has 3 events; add a case of our own with errors in it.
	s := newStoreAt(t, f.root, f.prot)
	info := mustCreate(t, s, "db case")
	c := mustOpen(t, s, info.ID)
	evs := tEvents(c, "db", 40)
	for i := range evs {
		if i%5 == 0 {
			evs[i].Severity = "error"
		}
	}
	if _, err := c.Import(context.Background(), tMeta("db.csv"), tBody("db"), tRun(evs)); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f.dpapi, f.events = info.ID, evs
	return f
}

func newRO(t *testing.T, f roFixture) *ReadOnly {
	t.Helper()
	r, err := NewReadOnly(Options{Root: f.root, Protector: f.prot})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func noJournalFiles(t *testing.T, snap map[string]roFile) {
	t.Helper()
	for p := range snap {
		for _, bad := range []string{"-wal", "-shm", "-journal", ".tmp"} {
			if strings.HasSuffix(p, bad) {
				t.Errorf("the tree has %s", p)
			}
		}
	}
}

// A read gives the rows the writer's own Events gives, in the same order, and writes nothing: the whole tree (names, sizes, times, hashes,
// DACLs) is the same afterwards, and no -wal or -shm was made.
func TestReadEventsRowsMatchTheStoreAndWriteNothing(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	before := roSnapshot(t, f.root)
	noJournalFiles(t, before)

	r := newRO(t, f.roFixture)
	from, to := testBase.Add(5*time.Second), testBase.Add(25*time.Second)
	res, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 20 || res.More {
		t.Fatalf("rows = %d, more = %v; want 20 (half-open window), false", len(res.Rows), res.More)
	}
	s := newStoreAt(t, f.root, f.prot)
	c := mustOpen(t, s, f.dpapi)
	want, err := c.Events(ctx, casestore.EventQuery{Window: importer.Window{From: from, To: to.Add(-time.Millisecond)}, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	_ = s.Close()
	if len(want) != len(res.Rows) {
		t.Fatalf("the store has %d events in the window, the reader %d", len(want), len(res.Rows))
	}
	for i := range want {
		if want[i].EvidenceID != res.Rows[i].EvidenceID || !want[i].Start.Equal(res.Rows[i].Start) || want[i].Kind != res.Rows[i].Kind {
			t.Fatalf("row %d differs: store %+v, reader %+v", i, want[i], res.Rows[i])
		}
	}
	// The store's own open made files and changed times: take the snapshot again for the reader-only proof below.
	before = roSnapshot(t, f.root)
	if _, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	after := roSnapshot(t, f.root)
	if d := roDiff(before, after); len(d) > 0 {
		t.Fatalf("a read changed the tree: %s", strings.Join(d, "; "))
	}
	noJournalFiles(t, after)
}

func TestReadEventsFiltersLimitAndMore(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	from, to := testBase, testBase.Add(40*time.Second)

	res, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Kind: "wait", Limit: 1000})
	if err != nil || len(res.Rows) != 20 {
		t.Fatalf("kind filter: %d rows, %v; want 20", len(res.Rows), err)
	}
	for _, e := range res.Rows {
		if e.Kind != "wait" {
			t.Fatalf("a row of kind %q came back", e.Kind)
		}
	}
	res, err = r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Source: "nope", Limit: 1000})
	if err != nil || len(res.Rows) != 0 {
		t.Fatalf("an unknown source gave %d rows, %v", len(res.Rows), err)
	}
	res, err = r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Limit: 7})
	if err != nil || len(res.Rows) != 7 || !res.More {
		t.Fatalf("limit 7: %d rows, more %v, %v", len(res.Rows), res.More, err)
	}
	if !res.Rows[0].Start.Equal(testBase) {
		t.Fatalf("the first row starts at %v, want the oldest", res.Rows[0].Start)
	}
	res, err = r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, Limit: 40})
	if err != nil || len(res.Rows) != 40 || res.More {
		t.Fatalf("limit 40 of 40: %d rows, more %v, %v", len(res.Rows), res.More, err)
	}
}

// A filter text that looks like SQL is only ever a value.
func TestReadEventsFilterTextIsNeverSQL(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	for _, evil := range []string{"x' OR '1'='1", "'; DROP TABLE events; --", `" OR 1=1 --`} {
		res, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Source: evil, Kind: evil, Limit: 100})
		if err != nil || len(res.Rows) != 0 {
			t.Fatalf("filter %q: %d rows, %v", evil, len(res.Rows), err)
		}
	}
	res, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 100})
	if err != nil || len(res.Rows) != 40 {
		t.Fatalf("after the evil filters: %d rows, %v", len(res.Rows), err)
	}
}

// The package builds SQL from fixed text only: no formatting verb in the statements and no Sprintf or concatenation with a caller value in
// the file. (A source scan: cheap, and it fails the moment someone splices text into a statement.)
func TestReadEventsSQLIsFixed(t *testing.T) {
	for _, q := range []string{readEventsSQL, readSeriesSQL} {
		if strings.Contains(q, "%") || strings.Count(q, "?") < 6 {
			t.Errorf("a statement is not a fixed parameterised text: %q", q)
		}
	}
	b, err := os.ReadFile("readonly_db.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, bad := range []string{"Sprintf", "ExecContext(", "Exec(\"INSERT", "Exec(\"UPDATE", "Exec(\"DELETE", "q.Source +", "q.Kind +", "+ q.Source", "+ q.Kind"} {
		if strings.Contains(src, bad) {
			t.Errorf("readonly_db.go contains %q", bad)
		}
	}
	fixed := regexp.MustCompile(`Context\(ctx, (readEventsSQL|readSeriesSQL|"[^"+%]*")[,)]`)
	for _, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "QueryContext(") || strings.Contains(line, "QueryRowContext(") {
			if !fixed.MatchString(line) {
				t.Errorf("a query that is not a fixed statement: %s", strings.TrimSpace(line))
			}
		}
	}
}

func TestReadEventsSeriesMatchesRows(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	from, to := testBase, testBase.Add(40*time.Second)
	res, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, BucketMs: 10_000})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Series) != 4 || res.More {
		t.Fatalf("series = %+v", res.Series)
	}
	var total, errs int64
	for i, cell := range res.Series {
		if cell.Start != from.UnixMilli()+int64(i)*10_000 || cell.Count != 10 || cell.Source != testImporter {
			t.Errorf("cell %d = %+v", i, cell)
		}
		total, errs = total+cell.Count, errs+cell.Errors
	}
	if total != 40 || errs != 8 { // every fifth of 40 is an error
		t.Errorf("total %d (want 40), errors %d (want 8)", total, errs)
	}
	res, err = r.ReadEvents(ctx, f.dpapi, EventsRead{From: from, To: to, BucketMs: 10_000, Kind: "cpu"})
	if err != nil {
		t.Fatal(err)
	}
	var cpu int64
	for _, cell := range res.Series {
		cpu += cell.Count
	}
	if cpu != 20 {
		t.Errorf("cpu events = %d, want 20", cpu)
	}
}

// A case under the master key or its own key is locked: nothing is read, no key is asked for, nothing is written.
func TestReadEventsLockedKindsStayLocked(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	before := roSnapshot(t, f.root)
	for name, id := range map[string]casestore.CaseID{"master key": f.master, "own key": f.ownKeyed} {
		_, err := r.ReadEvents(ctx, id, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10})
		if !errors.Is(err, casestore.ErrCaseLocked) {
			t.Errorf("%s case: err = %v, want ErrCaseLocked", name, err)
		}
	}
	if d := roDiff(before, roSnapshot(t, f.root)); len(d) > 0 {
		t.Fatalf("a refused read changed the tree: %s", strings.Join(d, "; "))
	}
}

func TestReadEventsBadIDAndMissingCase(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	q := EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}
	for _, id := range []casestore.CaseID{"", "..", `..\x`, "../x", "short", casestore.CaseID(strings.Repeat("A", 26))} {
		if _, err := r.ReadEvents(ctx, id, q); !errors.Is(err, casestore.ErrBadID) {
			t.Errorf("id %q: err = %v, want ErrBadID", id, err)
		}
	}
	if _, err := r.ReadEvents(ctx, casestore.CaseID("aaaaaaaaaaaaaaaaaaaaaaaaaa"), q); !errors.Is(err, casestore.ErrNotFound) {
		t.Errorf("an unknown id: err = %v, want ErrNotFound", err)
	}
	for _, bad := range []EventsRead{{From: testBase, To: testBase.Add(time.Minute)}, {From: testBase.Add(time.Minute), To: testBase, Limit: 1}, {To: testBase, Limit: 1}} {
		if _, err := r.ReadEvents(ctx, f.dpapi, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("query %+v: err = %v, want ErrInvalid", bad, err)
		}
	}
}

// A case the app has open leaves case.db-shm (and a WAL): the reader says "in use" and never opens the database.
func TestReadEventsCaseOpenInAStoreIsInUse(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "cases")
	p := storetest.RandomProtector()
	s := newStoreAt(t, root, p)
	info := mustCreate(t, s, "busy")
	c := mustOpen(t, s, info.ID)
	mustImport(t, c, "one", 5)
	// A reading connection of the app's pool (it stays for the idle time) is what leaves case.db-shm behind.
	var n int
	if err := c.db.QueryRowContext(ctx, "SELECT count(*) FROM events").Scan(&n); err != nil || n != 5 {
		t.Fatalf("the store's own count = %d, %v", n, err)
	}
	r, err := NewReadOnly(Options{Root: root, Protector: p})
	if err != nil {
		t.Fatal(err)
	}
	q := EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}
	before := roSnapshot(t, root)
	if _, err := r.ReadEvents(ctx, info.ID, q); !errors.Is(err, ErrCaseInUse) {
		t.Fatalf("a case open in a store: err = %v, want ErrCaseInUse", err)
	}
	if d := roDiff(before, roSnapshot(t, root)); len(d) > 0 {
		t.Fatalf("a refused read changed the tree: %s", strings.Join(d, "; "))
	}
	// Once the store lets go of the case the same read works.
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := r.ReadEvents(ctx, info.ID, q)
	if err != nil || len(res.Rows) != 5 {
		t.Fatalf("after the close: %d rows, %v", len(res.Rows), err)
	}
}

// A non-empty -wal alone, or a -shm alone, is "in use"; an empty -wal alone is not.
func TestReadEventsJournalFilesDecideRest(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	q := EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}
	dir := filepath.Join(f.root, string(f.dpapi))
	wal, shm, journal := filepath.Join(dir, dbName+"-wal"), filepath.Join(dir, dbName+"-shm"), filepath.Join(dir, dbName+"-journal")
	cases := []struct {
		name  string
		setup func()
		inUse bool
	}{
		{"empty wal", func() { _ = os.WriteFile(wal, nil, 0o600) }, false},
		{"wal with bytes", func() { _ = os.WriteFile(wal, []byte("x"), 0o600) }, true},
		{"shm alone", func() { _ = os.WriteFile(shm, make([]byte, 32), 0o600) }, true},
		{"rollback journal", func() { _ = os.WriteFile(journal, []byte("x"), 0o600) }, true},
	}
	for _, tc := range cases {
		_ = os.Remove(wal)
		_ = os.Remove(shm)
		_ = os.Remove(journal)
		tc.setup()
		_, err := r.ReadEvents(ctx, f.dpapi, q)
		if got := errors.Is(err, ErrCaseInUse); got != tc.inUse {
			t.Errorf("%s: err = %v, in use = %v, want %v", tc.name, err, got, tc.inUse)
		}
	}
}

// The folder lock is what an import holds for its whole run: a held lock is "in use".
func TestReadEventsHeldFolderLockIsInUse(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	dir := filepath.Join(f.root, string(f.dpapi))
	held, release := make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// The app side: it names the shared root and takes the machine-wide lock. The reader runs WITHOUT a shared root (as it does under
		// Salt), so it must still see this lock.
		sealedfile.SetSharedRoot(f.root)
		rel, err := sealedfile.Lock(dir)
		sealedfile.SetSharedRoot("")
		if err != nil {
			t.Error(err)
			close(held)
			return
		}
		close(held)
		<-release
		rel()
	}()
	<-held
	start := time.Now()
	_, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10})
	close(release)
	wg.Wait()
	if !errors.Is(err, ErrCaseInUse) {
		t.Fatalf("a held folder lock: err = %v, want ErrCaseInUse", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("waited %v for the lock; the wait is short", time.Since(start))
	}
	// And after the release the read works, and the reader let go of the lock again.
	if _, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}); err != nil {
		t.Fatalf("after the release: %v", err)
	}
	sealedfile.SetSharedRoot(f.root)
	defer sealedfile.SetSharedRoot("")
	rel, err := sealedfile.Lock(dir)
	if err != nil {
		t.Fatalf("the reader kept the folder lock: %v", err)
	}
	rel()
}

// A case that changes during the read is thrown away.
func TestReadEventsChangeDuringTheReadIsDiscarded(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	q := EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}
	for name, change := range map[string]func(dir string){
		"time of case.db": func(dir string) {
			_ = os.Chtimes(filepath.Join(dir, dbName), time.Now(), time.Now().Add(time.Hour))
		},
		"a wal appears": func(dir string) { _ = os.WriteFile(filepath.Join(dir, dbName+"-wal"), []byte("x"), 0o600) },
		"a shm appears": func(dir string) { _ = os.WriteFile(filepath.Join(dir, dbName+"-shm"), []byte("x"), 0o600) },
	} {
		afterReadHook = change
		_, err := r.ReadEvents(ctx, f.dpapi, q)
		afterReadHook = nil
		if !errors.Is(err, ErrCaseInUse) {
			t.Errorf("%s: err = %v, want ErrCaseInUse", name, err)
		}
		dir := filepath.Join(f.root, string(f.dpapi))
		_ = os.Remove(filepath.Join(dir, dbName+"-wal"))
		_ = os.Remove(filepath.Join(dir, dbName+"-shm"))
	}
}

// A database that is not the case's (damaged, or the wrong key) is an error, not a panic and not rows.
func TestReadEventsDamagedDatabase(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	db := filepath.Join(f.root, string(f.dpapi), dbName)
	fi, err := os.Stat(db)
	if err != nil {
		t.Fatal(err)
	}
	junk := make([]byte, fi.Size())
	for i := range junk {
		junk[i] = byte(i * 7)
	}
	if err := os.WriteFile(db, junk, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10})
	if !errors.Is(err, ErrWrongKey) && !errors.Is(err, ErrDamaged) {
		t.Fatalf("a junk database: err = %v, want ErrWrongKey or ErrDamaged", err)
	}
}

// An archived or erasing case is not read.
func TestReadEventsErasingCaseIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	if err := os.WriteFile(filepath.Join(f.root, string(f.dpapi), eraseMarker), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10})
	if !errors.Is(err, casestore.ErrNotFound) {
		t.Fatalf("an erasing case: err = %v, want ErrNotFound", err)
	}
}

// A cancelled context stops the read and leaves nothing held.
func TestReadEventsCancelledContext(t *testing.T) {
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled context: err = %v", err)
	}
}

// A database whose events is not the plain table the store makes is refused: a view would run SQL a stranger wrote, a missing table has
// nothing to read, and a table with other columns is not this store's.
func TestReadEventsRefusesAnEventsThatIsNotThePlainTable(t *testing.T) {
	ctx := context.Background()
	for name, ddl := range map[string][]string{
		"a view":        {"ALTER TABLE events RENAME TO events_real", "CREATE VIEW events AS SELECT * FROM events_real"},
		"no table":      {"DROP TABLE events"},
		"other columns": {"ALTER TABLE events ADD COLUMN extra TEXT"},
	} {
		t.Run(name, func(t *testing.T) {
			f := buildDBFixture(t)
			s := newStoreAt(t, f.root, f.prot)
			c := mustOpen(t, s, f.dpapi)
			for _, stmt := range ddl {
				if _, err := c.db.ExecContext(ctx, stmt); err != nil {
					t.Skipf("the store's own connection cannot make this shape (%s): %v", stmt, err)
				}
			}
			_ = c.Close()
			_ = s.Close()
			r := newRO(t, f.roFixture)
			_, err := r.ReadEvents(ctx, f.dpapi, EventsRead{From: testBase, To: testBase.Add(time.Minute), Limit: 10})
			if !errors.Is(err, ErrDamaged) {
				t.Fatalf("%s: err = %v, want ErrDamaged", name, err)
			}
		})
	}
}

// The premise of the rest check: a pooled connection of the case store leaves case.db-shm behind (the store keeps the WAL), so an app that
// has the case open is seen. A store that used exclusive locking would leave no -shm and this test would fail: it pins the premise.
func TestReadEventsPremiseAnOpenConnectionLeavesAShm(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cases")
	s := newStoreAt(t, root, storetest.RandomProtector())
	info := mustCreate(t, s, "premise")
	c := mustOpen(t, s, info.ID)
	var mode string
	if err := c.db.QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v; the rest check assumes wal", mode, err)
	}
	if _, err := os.Stat(filepath.Join(root, string(info.ID), dbName+"-shm")); err != nil {
		t.Fatalf("an open connection left no case.db-shm: %v", err)
	}
	var excl string
	if err := c.db.QueryRowContext(context.Background(), "PRAGMA locking_mode").Scan(&excl); err != nil || excl != "normal" {
		t.Fatalf("locking_mode = %q, %v; the rest check assumes normal", excl, err)
	}
}

// A read that collects more text than the budget stops with "more" and keeps what it has: a hostile case cannot fill the memory of the
// reader.
func TestReadEventsTextBudgetStopsWithMore(t *testing.T) {
	f := buildDBFixture(t)
	r := newRO(t, f.roFixture)
	q := EventsRead{From: testBase, To: testBase.Add(time.Hour), Limit: 1000}
	all, err := r.ReadEvents(context.Background(), f.dpapi, q)
	if err != nil || len(all.Rows) < 2 {
		t.Fatalf("the fixture needs two or more rows in the window: %d rows, %v", len(all.Rows), err)
	}
	old := maxReadBytes
	maxReadBytes = eventBytes(all.Rows[0]) + 1
	t.Cleanup(func() { maxReadBytes = old })
	got, err := r.ReadEvents(context.Background(), f.dpapi, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || !got.More {
		t.Errorf("rows = %d, more = %v: want one row and more", len(got.Rows), got.More)
	}
}

// The app locks a case folder under the machine-wide name; the reader takes that same name even though it never named the shared root.
func TestReadEventsLockNameIsTheMachineWideOne(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the machine-wide name is a Windows named mutex")
	}
	f := buildDBFixture(t)
	dir := filepath.Join(f.root, string(f.dpapi))
	sealedfile.SetSharedRoot("")
	rel, err := sealedfile.LockWaitShared(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	// The app side, with the shared root named, must NOT get it while the reader-style lock is held.
	sealedfile.SetSharedRoot(f.root)
	defer sealedfile.SetSharedRoot("")
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	// A named mutex is recursive for the thread that owns it, so the app side waits on another goroutine (its own OS thread).
	got := make(chan error, 1)
	go func() {
		rel2, err := sealedfile.LockWait(ctx, dir)
		if err == nil {
			rel2()
		}
		got <- err
	}()
	if err := <-got; err == nil {
		t.Fatal("the app's lock was granted while the reader's lock was held: the names differ")
	}
}
