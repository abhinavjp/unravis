package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	sqlite3 "github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/sealedfile"
)

// The read-only DATABASE path of the ops reader (docs/ops/OPS-READER-CASE-DB-DESIGN.md, option 1: a quiescent read).
//
// The case store opens case.db for writing (mode=rw, WAL, a folder lock, a heal of a half re-wrap, index builds). The reader must never do
// any of that. The spike in the design document showed that a plain mode=ro open still writes case.db-shm and case.db-wal, and that
// mode=ro&immutable=1 writes nothing but cannot see rows that are only in the WAL. So the reader reads ONLY a case that is at rest:
//
//   - it takes the folder lock (the same named mutex every writer takes: the machine-wide Global\ name, taken with sealedfile.LockWaitShared even though a one-shot reader never names the shared root) with a short wait and HOLDS it
//     until the read is over, so no import, heal or index build can start during the read; a lock that is not free is ErrCaseInUse;
//   - no case.db-shm exists and case.db-wal is empty or absent: a connection that is open (the app, a writer) leaves one of them behind
//     (the last clean close removes them). Otherwise ErrCaseInUse;
//   - the database is opened with mode=ro&immutable=1 and query_only, and the fingerprint of the folder (size and time of case.db, the
//     two journal files) is compared again after the read: any change throws the answer away (ErrCaseInUse).
//
// Only a case sealed with the machine key (kind dpapi) is read. A case under the master key or its own key stays locked: the reader never
// has one, and this code never asks for one. The SQL is a fixed list of statements with ? placeholders; nothing from the caller (an id, a
// window, a source) ever becomes SQL text.

// ErrCaseInUse says the case is not at rest (a writer or the app has it open, an import runs, or it changed during the read), so nothing
// was read. It is a "try again later", never a damage.
var ErrCaseInUse = errors.New("case is in use")

// afterReadHook is a test seam: it runs after the read and before the second look at the folder. Nil in the program.
var afterReadHook func(dir string)

// lockWait is how long the reader waits for the folder lock before it says the case is in use.
const lockWait = 300 * time.Millisecond

// MaxReadHold is the longest the folder lock is held for one read. A read that is not over by then ends with its context's error. It is well under
// the 5 s the app waits for this lock (sealedfile.Lock), so the app is delayed by a read, never failed by it.
const MaxReadHold = 3 * time.Second

// EventsRead is one fixed-shape read of the events of a case: the half-open window [From, To), optionally one source and one kind (exact
// match). Limit is the most rows read (rows mode, at least 1). BucketMs above zero switches to series mode: counts per bucket and source.
type EventsRead struct {
	From, To     time.Time
	Source, Kind string
	Limit        int
	BucketMs     int64
}

// SeriesCell is the count of the events of one source in one bucket. Start is the start of the bucket in Unix milliseconds. Errors counts
// the events whose severity is error or critical.
type SeriesCell struct {
	Start  int64
	Source string
	Count  int64
	Errors int64
}

// EventsResult is what ReadEvents returns. Rows or Series is set by the mode. More says the Limit cut the answer (a row beyond the limit
// exists). FileBytes is the size of case.db: the most that was read from disk.
type EventsResult struct {
	Rows      []evidence.Event
	Series    []SeriesCell
	More      bool
	FileBytes int64
}

// The fixed statements. No caller text is ever added to them: the optional source and kind filters are written as "(? = ” OR source = ?)"
// so that one text serves every shape.
const (
	readEventsSQL = `SELECT evidence_id, source, kind, host, ts_ms, te_ms, duration_ms, value, unit, severity, line, tz_rule, attrs_json
FROM events WHERE ts_ms >= ? AND ts_ms < ? AND (? = '' OR source = ?) AND (? = '' OR kind = ?)
ORDER BY ts_ms, evidence_id LIMIT ?`
	readSeriesSQL = `SELECT (ts_ms - ?) / ? AS b, source, COUNT(*), SUM(CASE WHEN severity IN ('error', 'critical') THEN 1 ELSE 0 END)
FROM events WHERE ts_ms >= ? AND ts_ms < ? AND (? = '' OR source = ?) AND (? = '' OR kind = ?)
GROUP BY b, source ORDER BY b, source LIMIT ?`
)

// ReadEvents reads the events of one case without writing anything. id must be the id of a case of this store (never a path). See the
// package comment above for what makes it read-only and when it answers ErrCaseInUse. Errors: casestore.ErrBadID, ErrNotFound,
// casestore.ErrCaseLocked (not a dpapi case), casestore.ErrArchived, ErrCaseInUse, ErrWrongKey, ErrDamaged, or the context's error.
func (r *ReadOnly) ReadEvents(ctx context.Context, id casestore.CaseID, q EventsRead) (EventsResult, error) {
	if err := ctx.Err(); err != nil {
		return EventsResult{}, err
	}
	if q.Limit < 1 && q.BucketMs < 1 || q.From.IsZero() || !q.From.Before(q.To) {
		return EventsResult{}, fmt.Errorf("%w: events read", ErrInvalid)
	}
	s := r.s
	dir, err := s.caseDir(id)
	if err != nil {
		return EventsResult{}, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return EventsResult{}, casestore.ErrNotFound
	}
	lctx, cancel := context.WithTimeout(ctx, lockWait)
	release, err := sealedfile.LockWaitShared(lctx, dir)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return EventsResult{}, ctx.Err()
		}
		return EventsResult{}, ErrCaseInUse
	}
	defer release()
	hold, stop := context.WithTimeout(ctx, MaxReadHold)
	defer stop()

	keys, err := r.readKeys(dir, id)
	if err != nil {
		return EventsResult{}, err
	}
	defer keys.Zero()
	before, err := restFingerprint(dir)
	if err != nil {
		return EventsResult{}, err
	}
	res, err := readEventsOpen(hold, dir, keys.DB, q)
	if afterReadHook != nil {
		afterReadHook(dir)
	}
	after, ferr := restFingerprint(dir)
	if err != nil {
		if ferr != nil || after != before {
			return EventsResult{}, ErrCaseInUse // it changed while it was read: a torn read is "in use", not "damaged"
		}
		if hold.Err() != nil && ctx.Err() == nil {
			return EventsResult{}, hold.Err() // the hold time passed: the caller says "partial"
		}
		return EventsResult{}, err
	}
	if ferr != nil || after != before {
		return EventsResult{}, ErrCaseInUse // it changed while it was read: nothing read counts
	}
	res.FileBytes = before.size
	return res, nil
}

// readKeys is the part of Store.readCaseFiles the reader needs, WITHOUT its folder lock (the caller holds it) and without its heal or its
// legacy rule: the key and the manifest must both be sealed with the machine key, name this case, and the case must not be archived or
// being erased. Anything sealed under another key is casestore.ErrCaseLocked.
func (r *ReadOnly) readKeys(dir string, id casestore.CaseID) (casestore.Keys, error) {
	s := r.s
	if erasePending(dir) {
		return casestore.Keys{}, casestore.ErrNotFound
	}
	if err := requirePlainFiles(dir); err != nil {
		return casestore.Keys{}, err
	}
	if wrapExists(dir) {
		return casestore.Keys{}, casestore.ErrCaseLocked
	}
	kind, err := casestore.FileKind(filepath.Join(dir, keyName))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return casestore.Keys{}, casestore.ErrNotFound
	case err != nil:
		return casestore.Keys{}, casestore.ErrKeyFile
	case kind != casestore.KindDPAPI:
		return casestore.Keys{}, casestore.ErrCaseLocked // the master key and a case key are never available to the reader
	}
	if mk, mkErr := casestore.FileKind(filepath.Join(dir, manifestName)); mkErr == nil && mk != casestore.KindDPAPI {
		return casestore.Keys{}, casestore.ErrCaseLocked // a re-wrap cut short: not the reader's to finish
	}
	m, err := readManifest(dir, s.sealer(dir, casestore.KindDPAPI))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return casestore.Keys{}, ErrDamaged
		}
		return casestore.Keys{}, err
	}
	if m.CaseID != string(id) {
		return casestore.Keys{}, ErrDamaged
	}
	if archived(m) {
		return casestore.Keys{}, casestore.ErrArchived
	}
	keys, got, err := casestore.ReadKeyFileAny(filepath.Join(dir, keyName), casestore.DPAPIOnly(s.opt.Protector))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return casestore.Keys{}, casestore.ErrNotFound
		}
		return casestore.Keys{}, err
	}
	if got != casestore.KindDPAPI || keys.CaseID != string(id) {
		keys.Zero()
		return casestore.Keys{}, ErrDamaged
	}
	return keys, nil
}

// fingerprint is what must not change while a case is read: the database file and the two journal files.
type fingerprint struct {
	size, wal            int64
	mtime, walTime       int64
	walExists, shmExists bool
}

// restFingerprint reads the fingerprint and says ErrCaseInUse when the case is not at rest: a case.db-shm exists, or case.db-wal holds
// bytes. A missing case.db is ErrNotFound (a case with no database is not readable here).
func restFingerprint(dir string) (fingerprint, error) {
	var f fingerprint
	fi, err := statFresh(filepath.Join(dir, dbName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return f, casestore.ErrNotFound
		}
		return f, err
	}
	f.size, f.mtime = fi.Size(), fi.ModTime().UnixNano()
	if wi, err := statFresh(filepath.Join(dir, dbName+"-wal")); err == nil {
		f.walExists, f.wal, f.walTime = true, wi.Size(), wi.ModTime().UnixNano()
		if wi.Size() > 0 {
			return f, ErrCaseInUse
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return f, err
	}
	if _, err := statFresh(filepath.Join(dir, dbName+"-shm")); err == nil {
		f.shmExists = true
		return f, ErrCaseInUse
	} else if !errors.Is(err, os.ErrNotExist) {
		return f, err
	}
	// A rollback journal that is left behind is a half-finished write: immutable=1 would ignore it, so it is "in use" too.
	if _, err := statFresh(filepath.Join(dir, dbName+"-journal")); err == nil {
		return f, ErrCaseInUse
	} else if !errors.Is(err, os.ErrNotExist) {
		return f, err
	}
	return f, nil
}

// statFresh is os.Stat by a handle: the size and time come from the open file, not from a directory entry that another process's open
// handle may not have updated yet. The file is opened for its attributes only and shared for read, write and delete.
func statFresh(path string) (os.FileInfo, error) {
	f, err := openForStat(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Stat()
}

// readEventsOpen opens case.db read-only and immutable and runs the one fixed statement of the mode. The key travels only through the
// connection hook; every error that could carry it is replaced.
func readEventsOpen(ctx context.Context, dir string, dbKey []byte, q EventsRead) (EventsResult, error) {
	path := filepath.Join(dir, dbName)
	dsn := "file:" + escapeURIPath(path) + "?vfs=adiantum&mode=ro&immutable=1"
	hexKey := hex.EncodeToString(dbKey)
	db, err := driver.Open(dsn, func(c *sqlite3.Conn) error { return initReadOnlyConn(c, hexKey) })
	if err != nil {
		return EventsResult{}, errors.New("opening case database failed")
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		return EventsResult{}, mapOpenErr(err)
	}
	if err := checkEventsTable(ctx, db); err != nil {
		return EventsResult{}, err
	}
	if q.BucketMs > 0 {
		return readSeries(ctx, db, q)
	}
	return readRows(ctx, db, q)
}

// initReadOnlyConn is the per-connection hook: the key first, then the hardening of initConn without any statement that writes (no
// journal_mode, no journal_size_limit) and with query_only on.
func initReadOnlyConn(c *sqlite3.Conn, hexKey string) error {
	if err := c.Exec("PRAGMA hexkey='" + hexKey + "'"); err != nil {
		return errKeySetup
	}
	if _, err := c.Config(sqlite3.DBCONFIG_DEFENSIVE, true); err != nil {
		return err
	}
	for _, stmt := range []string{
		"PRAGMA query_only=ON",
		"PRAGMA busy_timeout=0",
		"PRAGMA trusted_schema=OFF",
		"PRAGMA cell_size_check=ON",
		"PRAGMA cache_size=-4096",
		// No temporary file: a sorter or a grouping that would spill goes to memory, so no case data is ever written to SYSTEM's temp folder.
		"PRAGMA temp_store=MEMORY",
		"PRAGMA hard_heap_limit=67108864",
	} {
		if err := c.Exec(stmt); err != nil {
			return err
		}
	}
	// The file is read by another account than the one that wrote it: lower what a hostile file or statement could cost. The fixed
	// statements need none of this room (a row is a few hundred bytes, attrs_json at most 16 values of 256 bytes).
	for cat, v := range map[sqlite3.LimitCategory]int{
		sqlite3.LIMIT_LENGTH: 1 << 16, sqlite3.LIMIT_SQL_LENGTH: 1 << 16, sqlite3.LIMIT_COLUMN: 64, sqlite3.LIMIT_EXPR_DEPTH: 50,
		sqlite3.LIMIT_COMPOUND_SELECT: 4, sqlite3.LIMIT_VDBE_OP: 50000, sqlite3.LIMIT_FUNCTION_ARG: 8, sqlite3.LIMIT_ATTACHED: 0,
		sqlite3.LIMIT_LIKE_PATTERN_LENGTH: 64, sqlite3.LIMIT_VARIABLE_NUMBER: 16, sqlite3.LIMIT_TRIGGER_DEPTH: 1,
	} {
		c.Limit(cat, v)
	}
	return nil
}

// eventsColumns are the columns of the events table, in order (schema.go). The reader reads nothing from a table that is not exactly this.
var eventsColumns = []string{"evidence_id", "import_id", "source", "kind", "host", "ts_ms", "te_ms", "duration_ms", "value", "unit",
	"severity", "line", "tz_rule", "attrs_json"}

// checkEventsTable refuses a database whose events is not the plain table the store makes: a view (it would run SQL a stranger wrote), a
// virtual table, a table with generated or hidden columns, or a different set of columns. The answer is ErrDamaged. It runs fixed
// statements and reads only the schema.
func checkEventsTable(ctx context.Context, db *sql.DB) error {
	var typ, ddl sql.NullString
	err := db.QueryRowContext(ctx, "SELECT type, sql FROM sqlite_schema WHERE name = 'events'").Scan(&typ, &ddl)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrDamaged
	}
	if err != nil {
		return mapReadErr(err)
	}
	head := strings.ToUpper(strings.TrimSpace(ddl.String))
	if typ.String != "table" || !strings.HasPrefix(head, "CREATE TABLE") || strings.Contains(head, "VIRTUAL") {
		return ErrDamaged
	}
	rows, err := db.QueryContext(ctx, "SELECT name, hidden FROM pragma_table_xinfo('events') ORDER BY cid")
	if err != nil {
		return mapReadErr(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var name string
		var hidden int
		if err := rows.Scan(&name, &hidden); err != nil {
			return mapReadErr(err)
		}
		if hidden != 0 {
			return ErrDamaged
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		return mapReadErr(err)
	}
	if !slices.Equal(got, eventsColumns) {
		return ErrDamaged
	}
	return nil
}

func readRows(ctx context.Context, db *sql.DB, q EventsRead) (EventsResult, error) {
	var out EventsResult
	size := 0
	rows, err := db.QueryContext(ctx, readEventsSQL,
		q.From.UnixMilli(), q.To.UnixMilli(), q.Source, q.Source, q.Kind, q.Kind, q.Limit+1)
	if err != nil {
		return EventsResult{}, mapReadErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return EventsResult{}, mapReadErr(err)
		}
		if len(out.Rows) >= q.Limit {
			out.More = true // one row beyond the limit exists
			break
		}
		if size += eventBytes(e); size > maxReadBytes {
			out.More = true // a hostile or huge case: stop collecting, the answer says "more"
			break
		}
		out.Rows = append(out.Rows, e)
	}
	if err := rows.Err(); err != nil {
		return EventsResult{}, mapReadErr(err)
	}
	return out, nil
}

// maxReadBytes is the most text one rows read collects in memory (the length limit bounds one value; this bounds the sum). A normal row is
// a few hundred bytes, so 5000 rows are well under it.
var maxReadBytes = 16 << 20

// eventBytes is the size of the text of one event.
func eventBytes(e evidence.Event) int {
	n := len(e.EvidenceID) + len(e.Source) + len(e.Kind) + len(e.Host) + len(e.Unit) + len(e.Severity) + len(e.TZRule) + 64
	for k, v := range e.Attrs {
		n += len(k) + len(v)
	}
	return n
}

// maxSeriesCells is the most cells one series read returns: a window of 24 hours in buckets of one minute with a handful of sources.
const maxSeriesCells = 20000

func readSeries(ctx context.Context, db *sql.DB, q EventsRead) (EventsResult, error) {
	var out EventsResult
	from := q.From.UnixMilli()
	rows, err := db.QueryContext(ctx, readSeriesSQL,
		from, q.BucketMs, from, q.To.UnixMilli(), q.Source, q.Source, q.Kind, q.Kind, maxSeriesCells+1)
	if err != nil {
		return EventsResult{}, mapReadErr(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var b, n, errs int64
		var source sql.NullString
		if err := rows.Scan(&b, &source, &n, &errs); err != nil {
			return EventsResult{}, mapReadErr(err)
		}
		if len(out.Series) >= maxSeriesCells {
			out.More = true
			break
		}
		out.Series = append(out.Series, SeriesCell{Start: from + b*q.BucketMs, Source: source.String, Count: n, Errors: errs})
	}
	if err := rows.Err(); err != nil {
		return EventsResult{}, mapReadErr(err)
	}
	return out, nil
}

// mapReadErr keeps a context error as it is (the caller maps the cap) and turns a database error into this package's errors. A wrong key
// shows up as NOTADB on the first read.
func mapReadErr(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrDamaged):
		return ErrDamaged
	}
	return mapOpenErr(err)
}
