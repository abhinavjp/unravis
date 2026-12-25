package sqlite

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	sqlite3 "github.com/ncruces/go-sqlite3"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/sealedfile"
)

const (
	// maxEvents is the most one Events call returns (plan section 1.5).
	maxEvents = 50000
	// maxFilter bounds each Kinds, Sources and Hosts list.
	maxFilter = 200

	maxLabelRune = 128
	maxNameBytes = 255
)

var importerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

// caseState is what every handle of one case shares: the database pool, keys,
// manifest and the import lock. A running import holds one pooled connection
// inside its transaction; readers use the others and, in WAL mode, see only
// what was committed before they started.
type caseState struct {
	s    *Store
	id   casestore.CaseID
	dir  string
	refs int // open handles; guarded by mu

	importMu sync.Mutex
	// importRun is true while an Import holds importMu (not while an index build or
	// a shutdown does). The other writers read it to fail fast with
	// casestore.ErrImportRunning instead of waiting for the folder lock.
	importRun atomic.Bool
	// importPend counts Imports inside lockImport. It is raised before the first
	// TryLock, so an Import that loses that race always finds the winner either
	// pending or already in importRun, never in the gap between the two.
	importPend atomic.Int32

	mu     sync.Mutex // guards the fields below
	db     *sql.DB
	keys   casestore.Keys
	man    manifest
	erased bool // Erase destroyed the case: handles answer ErrNotFound, not ErrHandleClosed

	// stop is closed by shutdown, after the database is detached, so a running
	// Each stops at once instead of holding the files open through an Erase.
	stop     chan struct{}
	stopOnce sync.Once

	// quit is closed first thing in shutdown, before it waits for importMu, so an
	// index build that holds importMu gives way (see ensureAttrIndexes).
	quit     chan struct{}
	quitOnce sync.Once

	// attrIdx is 0 until the series-key indexes are known to exist (1) or
	// building them failed (2); attrIdxMu serialises the check and the build.
	attrIdx   atomic.Int32
	attrIdxMu sync.Mutex
	// idxPending is set when open migrated a case from before schema 3: the
	// load then builds the indexes in the background (see Store.load).
	idxPending bool
	// preparing is true from open until the background series-key index build
	// ends (set and cleared by startAttrBuild, however the build ends). The
	// case page reads it through Preparing, to say "Preparing this case".
	preparing atomic.Bool
	// bg is the background timeline index build of this open case, if one is running
	// (guarded by mu). It holds a reference of its own (see startTimelineBuild).
	bg *tlBuild
	// attrBg is the background series-key index build, if one is running (guarded by
	// mu). Like bg it holds a reference of its own and is cancelled by
	// stopTimelineBuild (see startAttrBuild).
	attrBg *tlBuild

	// gate is this handle pool's hold on the process-wide quick_check cache (see
	// verify_cache.go); set by verify, released by shutdown.
	gate *verifyEntry

	// tagEnvs and tagSources cache the row counts of case_envs and case_sources
	// for Info (see tags.go); the tag writes keep them current.
	tagEnvs, tagSources atomic.Int64

	// stats caches the event counts preferScan reads; statsMu guards it and
	// statsRecounts, the number of full recounts made (read by tests).
	stats         *evStats
	statsRecounts int
	statsMu       sync.Mutex
}

// Case is one handle from Store.Open. Handles of the same case share a
// caseState; closing one handle leaves the others working.
type Case struct {
	*caseState
	closed atomic.Bool
}

var (
	_ casestore.Case        = (*Case)(nil)
	_ casestore.Quarantiner = (*Case)(nil)
)

func (c *Case) handle() (*sql.DB, error) {
	if c.closed.Load() {
		return nil, ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db == nil {
		if c.erased {
			return nil, casestore.ErrNotFound
		}
		return nil, ErrClosed
	}
	return c.db, nil
}

// manifestBytes sums the bytes of the imports a manifest lists: what the case
// holds, as the plan's per-case cap counts it (not the size of the database).
func manifestBytes(m manifest) int64 {
	var n int64
	for _, im := range m.Imports {
		n += im.Bytes
	}
	return n
}

// Info reports the case summary. Bytes is the total size of the imported files
// (quarantined, duplicate and failed files do not count).
func (c *Case) Info() casestore.CaseInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return casestore.CaseInfo{
		ID: c.id, Title: c.man.Title, Created: c.man.Created, Closed: c.man.Closed,
		Bytes: manifestBytes(c.man), Imports: len(c.man.Imports),
		Envs: int(c.tagEnvs.Load()), Sources: int(c.tagSources.Load()),
		Mark: c.man.Mark, RequestID: c.man.RequestID, History: historyOf(c.man), Archive: c.man.Arch.info(),
		OwnKey: c.ownKey(), KeyEnding: c.keyEnding(),
	}
}

// Close releases this handle; closing twice is harmless. The database closes
// when the last handle of the case is closed.
func (c *Case) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.mu.Lock()
	if c.db == nil {
		c.mu.Unlock()
		return nil
	}
	c.refs--
	last := c.refs <= 0
	c.mu.Unlock()
	if !last {
		return nil
	}
	if c.s.open[c.id] == c.caseState {
		delete(c.s.open, c.id)
	}
	return c.shutdown()
}

// shutdown closes the database and zeroes the keys. Erase calls it directly.
func (c *caseState) shutdown() error {
	c.quitOnce.Do(func() {
		if c.quit != nil {
			close(c.quit)
		}
	})
	c.importMu.Lock() // let a running import finish first
	defer c.importMu.Unlock()
	c.mu.Lock()
	db := c.db
	c.db = nil
	c.mu.Unlock()
	if db == nil {
		return nil
	}
	if c.stop != nil {
		c.stopOnce.Do(func() { close(c.stop) })
	}
	_, _ = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	err := db.Close()
	// The file is at rest now (checkpointed and closed): stamp it for the next open.
	verified.release(c.gate, err == nil)
	c.gate = nil
	c.mu.Lock()
	c.keys.Zero()
	c.mu.Unlock()
	return err
}

// Pseudonymize is HMAC-SHA256 under the case pseudonym key, shown as
// "<kind>-<8 hex>". The key lives in case.key and dies with it.
//
// An empty value maps to "" (there is nothing to hide). After Close, Erase or
// Sweep the keys are gone and the method fails closed, as F0's fake does: it
// returns "", never a value derived from a zeroed key and never the input. (The
// casestore.Case signature has no error to return.)
func (c *Case) Pseudonymize(kind, value string) string {
	if value == "" || c.closed.Load() {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db == nil || len(c.keys.Pseudo) != 32 || allZero(c.keys.Pseudo) {
		return ""
	}
	m := hmac.New(sha256.New, c.keys.Pseudo)
	m.Write([]byte(kind + "\x00" + value))
	return kind + "-" + hex.EncodeToString(m.Sum(nil))[:8]
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// damagedUnlessCancelled is ErrDamaged, unless the context is done: a query that
// failed because the caller gave up says nothing about the case, so the context's
// own error is returned instead.
func damagedUnlessCancelled(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrDamaged
}

// verify is the open-time check: quick_check, schema version, and the manifest
// against the database. A database that is missing something the manifest
// records is damaged. A database that is ahead of the manifest (a crash between
// commit and mirror) is accepted and the manifest is rebuilt from it.
func (c *Case) verify(ctx context.Context) (err error) {
	if err := c.quickCheckOnce(ctx); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			verified.abort(c.gate) // any failure to open: the case is not trusted
			c.gate = nil
		}
	}()
	// The database must belong to this folder's case. The key blob and manifest
	// were already matched in readCaseFiles; this catches a database swapped in
	// under a key that was copied along with it.
	var dbCase string
	if err := c.db.QueryRowContext(ctx, "SELECT v FROM meta WHERE k='case_id'").Scan(&dbCase); err != nil || dbCase != string(c.id) {
		return damagedUnlessCancelled(ctx)
	}
	var version string
	if err := c.db.QueryRowContext(ctx, "SELECT v FROM meta WHERE k='schema_version'").Scan(&version); err != nil {
		return damagedUnlessCancelled(ctx)
	}
	v, err := strconv.Atoi(version)
	if err != nil {
		return ErrDamaged
	}
	if refusesSchema(v, schemaVersion) {
		return ErrNewerSchema
	}
	if v < 1 {
		return ErrDamaged
	}
	if err := c.migrate(ctx, v); err != nil {
		return mapOpenErr(err)
	}
	dbImports, err := c.dbManifestImports(ctx)
	if err != nil {
		return damagedUnlessCancelled(ctx)
	}
	for i, want := range c.man.Imports {
		if i >= len(dbImports) || !sameImport(dbImports[i], want) {
			return ErrDamaged
		}
	}
	if len(dbImports) > len(c.man.Imports) {
		c.man.Imports = dbImports
		c.rebuildManifest()
	}
	return nil
}

// quickCheckOnce runs PRAGMA quick_check unless this process already passed it on
// this file (rule in verify_cache.go). A skipped check still reads the database
// once, so a wrong key or an unreadable file answers the same errors as before.
func (c *Case) quickCheckOnce(ctx context.Context) error {
	e, skipped, err := verified.acquire(c.dir, sha256.Sum256(c.keys.DB), func() error { return c.quickCheck(ctx) })
	if err != nil {
		return err
	}
	c.gate = e
	if skipped {
		var n int
		if err := c.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&n); err != nil {
			verified.abort(e)
			c.gate = nil
			return mapOpenErr(err)
		}
	}
	return nil
}

// quickCheck is the full PRAGMA quick_check.
func (c *Case) quickCheck(ctx context.Context) error {
	quickCheckRuns.Add(1)
	rows, err := c.db.QueryContext(ctx, "PRAGMA quick_check")
	if err != nil {
		return mapOpenErr(err)
	}
	ok := false
	for i := 0; rows.Next(); i++ {
		var line string
		if err := rows.Scan(&line); err != nil || line != "ok" || i > 0 {
			_ = rows.Close()
			return ErrDamaged
		}
		ok = true
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil || !ok {
		return ErrDamaged
	}
	return nil
}

// rebuildManifest writes c.man under the folder lock, taking the on-disk
// manifest's Closed stamp so a CloseCase in another process is not undone. It is
// best effort; the next open or import retries.
func (c *Case) rebuildManifest() {
	release, err := sealedfile.Lock(c.dir)
	if err != nil {
		return
	}
	defer release()
	if disk, err := readManifest(c.dir, c.s.sealer(c.dir, "")); err == nil && disk.CaseID == string(c.id) {
		c.man.Closed, c.man.Mark, c.man.RequestID, c.man.History, c.man.Arch = disk.Closed, disk.Mark, disk.RequestID, disk.History, disk.Arch
	}
	_ = c.s.writeMan(c.dir, c.man)
}

// dbManifestImports reads the imports table with per-import event counts, in the
// manifest's shape.
func (c *Case) dbManifestImports(ctx context.Context) ([]manifestImport, error) {
	counts := map[int64]int64{}
	crows, err := c.db.QueryContext(ctx, "SELECT import_id, COUNT(*) FROM events GROUP BY import_id")
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var id, n int64
		if err := crows.Scan(&id, &n); err != nil {
			_ = crows.Close()
			return nil, err
		}
		counts[id] = n
	}
	err = crows.Err()
	_ = crows.Close()
	if err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT id, importer, file_name, sha256, bytes, rows, rejected,
		host_label, tz_rule, imported_utc, status, ack_gating, ack_text FROM imports ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []manifestImport{}
	for rows.Next() {
		var m manifestImport
		var ms, gating int64
		var host, tz sql.NullString
		var bytes, nrows, rejected sql.NullInt64
		if err := rows.Scan(&m.ID, &m.Importer, &m.FileName, &m.SHA256, &bytes, &nrows, &rejected,
			&host, &tz, &ms, &m.Status, &gating, &m.AckText); err != nil {
			return nil, err
		}
		m.Bytes, m.Rows, m.Rejected = bytes.Int64, nrows.Int64, rejected.Int64
		m.HostLabel, m.TZRule = host.String, tz.String
		m.Imported = time.UnixMilli(ms).UTC()
		m.AckGating = gating == 1
		m.Events = counts[m.ID]
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	supplied, err := loadSupplied(ctx, c.db)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Supplied = supplied[out[i].ID]
	}
	return out, nil
}

// IntegrityCheck runs the full PRAGMA integrity_check (the maintenance menu
// item). Anything but "ok" is ErrDamaged.
func (c *Case) IntegrityCheck(ctx context.Context) (err error) {
	// A case reported damaged is no longer trusted: drop the cached quick_check so
	// the file is not stamped as verified at shutdown (see noteDamage).
	defer func() { _ = c.noteDamage(err) }()
	db, err := c.handle()
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return ErrDamaged
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil || line != "ok" {
			return ErrDamaged
		}
		n++
	}
	if rows.Err() != nil || n != 1 {
		return ErrDamaged
	}
	return nil
}

// capErr is ErrCapExceeded for what, in the narrowest kind: the cap of one file
// ("file size", "file rows") is ErrFileCapExceeded, the cap of the case ("case
// size", "case database size") is ErrCaseCapExceeded, the rest plain
// ErrCapExceeded.
func capErr(what string) error {
	base := casestore.ErrCapExceeded
	switch what {
	case "file size", "file rows":
		base = casestore.ErrFileCapExceeded
	case "case size", "case database size":
		base = casestore.ErrCaseCapExceeded
	}
	return fmt.Errorf("%w: %s", base, what)
}

// importWaitMax is how long a second Import waits for a running one before it
// answers casestore.ErrImportRunning. A variable so a test can shorten it.
var importWaitMax = time.Second

// lockImport takes importMu for an Import. When another Import holds it, it waits
// at most importWaitMax and then answers ErrImportRunning; when an index build or
// a shutdown holds it, it waits for them (they end on their own) but gives up with
// ctx's error as soon as ctx ends.
func (c *caseState) lockImport(ctx context.Context) error {
	c.importPend.Add(1)
	defer c.importPend.Add(-1)
	if c.importMu.TryLock() {
		c.importRun.Store(true)
		return nil
	}
	// The holder is an Import when another one is pending (its own raise came
	// before its TryLock) or has already published importRun; that is judged
	// before every wait, so the bound starts as soon as the holder is known to be
	// an Import.
	var deadline <-chan time.Time
	// idle-ok: lives only while a call waits for a running import or index build (bounded by importWaitMax or ctx).
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if deadline == nil && (c.importPend.Load() >= 2 || c.importRun.Load()) {
			t := time.NewTimer(importWaitMax)
			defer t.Stop()
			deadline = t.C
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return casestore.ErrImportRunning
		case <-tick.C:
			if c.importMu.TryLock() {
				c.importRun.Store(true)
				return nil
			}
		}
	}
}

// cleanText drops control characters and cuts to max runes.
func cleanText(s string, max int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if unicode.IsControl(r) {
			continue
		}
		if n++; n > max {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// cleanName keeps the display base name only (section 4 rule 7).
func cleanName(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	s = cleanText(s, 1<<16)
	for len(s) > maxNameBytes {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	if s == "" {
		return "import"
	}
	return s
}

func cleanMeta(m casestore.ImportMeta) (casestore.ImportMeta, error) {
	if !m.AckGating || strings.TrimSpace(m.AckText) == "" {
		return m, casestore.ErrAckRequired
	}
	// An empty importer is allowed: the events then carry their own Source and
	// each is checked against it (F0 contract).
	if m.Importer != "" && !importerName.MatchString(m.Importer) {
		return m, fmt.Errorf("%w: importer name", ErrInvalid)
	}
	if len(m.AckText) > casestore.MaxAckText {
		return m, casestore.ErrAckTooLong
	}
	m.FileName = cleanName(m.FileName)
	m.HostLabel = cleanText(m.HostLabel, maxLabelRune)
	m.TZRule = cleanText(m.TZRule, maxLabelRune)
	supplied, err := casestore.CleanSupplied(m.Supplied)
	if err != nil {
		return m, err
	}
	m.Supplied = supplied
	return m, nil
}

// Supplied settings live in the meta table, one row per import
// ("import.<id>.supplied", canonical JSON), written in the import's own
// transaction. That adds no table and needs no schema change: a case from an
// earlier build has no such rows and reads back with nothing supplied.
const (
	suppliedPrefix = "import."
	suppliedSuffix = ".supplied"
)

func suppliedMetaKey(importID int64) string {
	return suppliedPrefix + strconv.FormatInt(importID, 10) + suppliedSuffix
}

// suppliedJSON is the canonical stored form of a supplied map (keys sorted).
func suppliedJSON(m map[string]string) (string, error) {
	if len(m) == 0 {
		return "", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// loadSupplied reads every import's supplied JSON, keyed by import id.
func loadSupplied(ctx context.Context, db queryer) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT k, v FROM meta WHERE k LIKE 'import.%.supplied'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(k, suppliedPrefix), suppliedSuffix), 10, 64)
		if err != nil {
			continue // not one of ours
		}
		out[id] = v
	}
	return out, rows.Err()
}

// parseSupplied decodes the stored JSON and re-checks its shape. A value that
// does not decode, or breaks the bounds, is damage.
func parseSupplied(s string) (map[string]string, error) {
	if s == "" {
		return nil, nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, ErrDamaged
	}
	clean, err := casestore.CleanSupplied(m)
	if err != nil {
		return nil, ErrDamaged
	}
	return clean, nil
}

// capReader counts bytes and fails once more than max have been read.
type capReader struct {
	r      io.Reader
	max, n int64
	err    error
}

func (c *capReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.max {
		c.err = capErr("file size")
		return n, c.err
	}
	return n, err
}

// importedBytes is the total size of the files imported so far.
func (c *Case) importedBytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return manifestBytes(c.man)
}

// precheck refuses an import before any byte is read: free-disk floor, the size
// of this case's database, all cases' size, and, when the body reports its
// size, the file cap, the imported-bytes cap and the expected database growth.
func (c *Case) precheck(body io.Reader) error {
	o := c.s.opt
	if o.MinFreeBytes > 0 {
		if free, err := freeBytes(c.s.root); err == nil && free < uint64(o.MinFreeBytes) {
			return capErr("free disk space")
		}
	}
	used := dirBytes(c.dir)
	if used >= o.MaxDBBytes {
		return capErr("case database size")
	}
	if sz, ok := body.(interface{ Size() int64 }); ok {
		n := sz.Size()
		if n > o.MaxFileBytes {
			return capErr("file size")
		}
		if c.importedBytes()+n > o.MaxCaseBytes {
			return capErr("case size")
		}
		if used+n*expansionRatio > o.MaxDBBytes {
			return capErr("case database size")
		}
	}
	if c.s.totalBytes() >= o.MaxTotalBytes {
		return capErr("all cases size")
	}
	return nil
}

const insertEvent = `INSERT INTO events(evidence_id, import_id, source, kind, host, ts_ms, te_ms, duration_ms, value,
	unit, severity, line, tz_rule, attrs_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`

// Import runs run over body inside one transaction. Nothing is committed unless
// the file is accepted whole: a limit, a quarantine, a duplicate hash, a cap or
// any error rolls everything back.
//
// A quarantined file returns both a populated result (Status "quarantined") and
// an error satisfying errors.Is(err, importer.ErrQuarantine); the refusal is
// recorded in the quarantine table. A duplicate returns the earlier record with
// Status "duplicate" and casestore.ErrDuplicate.
func (c *Case) Import(ctx context.Context, meta casestore.ImportMeta, body io.Reader, run casestore.RunFunc) (casestore.ImportResult, error) {
	if err := ctx.Err(); err != nil {
		return casestore.ImportResult{}, err
	}
	meta, err := cleanMeta(meta)
	if err != nil {
		return casestore.ImportResult{}, err
	}
	if body == nil || run == nil {
		return casestore.ImportResult{}, fmt.Errorf("%w: missing body or importer", ErrInvalid)
	}
	if err := c.lockImport(ctx); err != nil {
		return casestore.ImportResult{}, err
	}
	buildAfter := false // set when the commit left the timeline indexes to the background build
	// statsAfter, set after the commit, adds this import's counts to the cached
	// event counts (RV-DAT-4). It waits for statsMu, which a reader holds across a
	// full recount, so it runs here, after the import lock, the folder lock and
	// the connection are released: an import never holds them while it waits.
	var statsAfter func()
	defer func() {
		c.importRun.Store(false)
		c.importMu.Unlock()
		if buildAfter {
			c.startTimelineBuild() // needs importMu, so only after it is released
		}
		if statsAfter != nil {
			statsAfter()
		}
	}()
	db, err := c.handle()
	if err != nil {
		return casestore.ImportResult{}, err
	}
	release, err := sealedfile.Lock(c.dir)
	if err != nil {
		return casestore.ImportResult{}, fmt.Errorf("case is busy: %w", err)
	}
	defer release()
	if err := c.syncManifest(ctx, db); err != nil {
		return casestore.ImportResult{}, err
	}
	// A closed case takes no more files. The folder lock is held, and CloseCase
	// writes the stamp under the same lock, so this read cannot race a close.
	if c.isClosed() {
		return casestore.ImportResult{}, casestore.ErrCaseClosed
	}
	if err := c.precheck(body); err != nil {
		return casestore.ImportResult{}, err
	}

	hash := sha256.New()
	cr := &capReader{r: body, max: c.s.opt.MaxFileBytes}
	src := io.TeeReader(cr, hash)

	conn, err := db.Conn(ctx)
	if err != nil {
		return casestore.ImportResult{}, err
	}
	defer conn.Close()
	// The import connection gets the large page cache (the bulk insert and its
	// index maintenance are 30 to 40 percent slower with the read-sized one) and is
	// then thrown away, not returned to the pool: its cache and SQLite working
	// memory are released with it, and reads keep the small cache. Registered
	// before the resets below, so it runs after them.
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA cache_size=-%d", importCacheKiB)); err != nil {
		return casestore.ImportResult{}, err
	}
	defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }) }()
	if _, err := conn.ExecContext(ctx, "PRAGMA synchronous=FULL"); err != nil {
		return casestore.ImportResult{}, err
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "PRAGMA synchronous=NORMAL") }()
	// On every exit, a failed or quarantined import included, give the WAL space
	// back so spilled frames never count against the case size cap.
	defer func() { _, _ = conn.ExecContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)") }()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return casestore.ImportResult{}, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()

	// The newest import before this one, for the cached event counts (RV-DAT-4).
	var prevGen int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&prevGen); err != nil {
		return casestore.ImportResult{}, c.mapDBErr(err)
	}
	started := c.s.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO imports(importer, file_name, sha256, bytes, rows, rejected, host_label,
		tz_rule, imported_utc, status, ack_gating, ack_text) VALUES(?, ?, 'pending', 0, 0, 0, ?, ?, ?, 'ok', 1, ?)`,
		meta.Importer, meta.FileName, meta.HostLabel, meta.TZRule, started.UnixMilli(), meta.AckText)
	if err != nil {
		return casestore.ImportResult{}, c.mapDBErr(err)
	}
	importID, err := res.LastInsertId()
	if err != nil {
		return casestore.ImportResult{}, err
	}
	suppliedStr, err := suppliedJSON(meta.Supplied)
	if err != nil {
		return casestore.ImportResult{}, err
	}
	if suppliedStr != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta(k, v) VALUES(?, ?)`, suppliedMetaKey(importID), suppliedStr); err != nil {
			return casestore.ImportResult{}, c.mapDBErr(err)
		}
	}
	stmt, err := tx.PrepareContext(ctx, insertEvent)
	if err != nil {
		return casestore.ImportResult{}, c.mapDBErr(err)
	}
	defer stmt.Close()

	caseID := string(c.id)
	var emitted int64
	kindCounts := map[string]int64{} // events written per kind, for the cached counts
	// emitErr is sticky: the first refusal fails the import, and every later emit
	// repeats it, whether or not run passes the error on.
	var emitErr error
	emit := func(e evidence.Event) error {
		if emitErr != nil {
			return emitErr
		}
		if emitted >= c.s.opt.MaxFileRows {
			emitErr = capErr("file rows")
			return emitErr
		}
		who := meta.Importer
		if who == "" {
			who = e.Source
		}
		allowed := meta.AllowedAttrs
		if allowed == nil {
			// No allowlist supplied: only the generic bounds apply.
			allowed = make(map[string]bool, len(e.Attrs))
			for k := range e.Attrs {
				allowed[k] = true
			}
		}
		if err := e.ValidateFor(caseID, who, allowed); err != nil {
			emitErr = err
			return err
		}
		args, err := eventArgs(importID, e)
		if err != nil {
			emitErr = err
			return err
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			if errors.Is(err, sqlite3.CONSTRAINT_PRIMARYKEY) || errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) {
				emitErr = casestore.ErrDuplicateEvent
			} else {
				emitErr = c.mapDBErr(err)
			}
			return emitErr
		}
		emitted++
		kindCounts[e.Kind]++
		return nil
	}
	rep, runErr := run(src, emit)
	if emitErr != nil {
		runErr = emitErr
	}
	if cr.err != nil {
		runErr = cr.err
	}
	if runErr == nil || errors.Is(runErr, importer.ErrQuarantine) || errors.Is(runErr, casestore.ErrDuplicateEvent) {
		// The hash must cover the whole file even if the importer stopped early.
		_, drainErr := io.Copy(io.Discard, src)
		if cr.err != nil {
			runErr = cr.err
		} else if drainErr != nil {
			runErr = drainErr // the body failed: no hash, so no import and no record
		}
	}
	if runErr == nil {
		if err := ctx.Err(); err != nil {
			runErr = err
		}
	}
	if runErr == nil && c.importedBytes()+cr.n > c.s.opt.MaxCaseBytes {
		runErr = capErr("case size")
	}
	if runErr != nil {
		_ = tx.Rollback()
		done = true
		switch {
		case errors.Is(runErr, importer.ErrQuarantine) && cr.err == nil:
			return c.quarantine(ctx, conn, meta, runErr, rep, cr, hash)
		case errors.Is(runErr, casestore.ErrDuplicateEvent) && cr.err == nil:
			// Re-importing the same file repeats its event IDs. Report that as a
			// duplicate file, not as a duplicate event, when the bytes are known.
			if res, err := c.duplicate(ctx, conn, hex.EncodeToString(hash.Sum(nil))); res.Record.ID != 0 {
				return res, err
			}
		}
		return casestore.ImportResult{Report: rep}, c.mapDBErr(runErr)
	}
	if rep.Rows > c.s.opt.MaxFileRows {
		return casestore.ImportResult{Report: rep}, capErr("file rows")
	}

	sum := hex.EncodeToString(hash.Sum(nil))
	qualityJSON, err := json.Marshal(rep.Quality)
	if err != nil {
		return casestore.ImportResult{Report: rep}, err
	}
	gaps := rep.KnownGaps
	if gaps == nil {
		gaps = []string{}
	}
	gapsJSON, err := json.Marshal(gaps)
	if err != nil {
		return casestore.ImportResult{Report: rep}, err
	}
	meta.TZRule = cleanText(meta.DerivedTZRule(rep), maxLabelRune)
	// The report says the label the rows really went to: one label replaces the
	// picked one, several name none, and none falls back to the picked one.
	meta.HostLabel = cleanText(meta.DerivedHostLabel(rep), maxLabelRune)
	if _, err := tx.ExecContext(ctx, `UPDATE imports SET sha256=?, bytes=?, rows=?, rejected=?, quality_json=?, gaps_json=?, tz_rule=?, host_label=?
		WHERE id=?`, sum, cr.n, rep.Rows, rep.Rejected, string(qualityJSON), string(gapsJSON), meta.TZRule, meta.HostLabel, importID); err != nil {
		if errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) {
			_ = tx.Rollback()
			done = true
			return c.duplicate(ctx, conn, sum)
		}
		return casestore.ImportResult{Report: rep}, c.mapDBErr(err)
	}
	// The timeline indexes of a case that has earlier events and lacks them are not
	// made here: that is a scan of the whole case, and it could fail on a case near
	// its size cap or a full disk, failing an import that needs only a few pages.
	// The background build makes them after the commit.
	lateTimeline := timelineLate(ctx, tx, importID)
	idxSQL := indexSQL
	if lateTimeline {
		idxSQL = coreIndexSQL
	}
	if _, err := tx.ExecContext(ctx, idxSQL); err != nil {
		return casestore.ImportResult{Report: rep}, c.mapDBErr(err)
	}
	if err := bumpCaseRevision(ctx, tx); err != nil {
		return casestore.ImportResult{Report: rep}, c.mapDBErr(err)
	}
	if err := tx.Commit(); err != nil {
		done = true
		return casestore.ImportResult{Report: rep}, c.mapDBErr(err)
	}
	done = true
	buildAfter = lateTimeline
	statsAfter = func() { c.addImportStats(prevGen, importID, kindCounts) }

	rec := casestore.ImportRecord{
		ID: importID, Importer: meta.Importer, FileName: meta.FileName, SHA256: sum,
		Bytes: cr.n, Rows: rep.Rows, Rejected: rep.Rejected, HostLabel: meta.HostLabel, TZRule: meta.TZRule, AckText: meta.AckText,
		Quality: rep.Quality, KnownGaps: rep.KnownGaps, Imported: time.UnixMilli(started.UnixMilli()).UTC(), Status: "ok",
		Supplied: meta.Supplied,
	}
	_, _ = conn.ExecContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)")
	c.mirror(manifestImport{
		ID: importID, Importer: meta.Importer, FileName: meta.FileName, SHA256: sum, Bytes: cr.n, Rows: rep.Rows,
		Rejected: rep.Rejected, Events: emitted, HostLabel: meta.HostLabel, TZRule: meta.TZRule,
		Imported: rec.Imported, Status: "ok", AckGating: true, AckText: meta.AckText, Supplied: suppliedStr,
	})
	c.s.logf("case %s import %s file=%q sha256=%s rows=%d rejected=%d events=%d", c.id, meta.Importer, meta.FileName, sum, rep.Rows, rep.Rejected, emitted)
	return casestore.ImportResult{Record: rec, Report: rep}, nil
}

// isClosed reports whether the manifest carries a Closed stamp.
func (c *Case) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	// An archive in flight (the mark) or a finished one takes no more writes either:
	// the file being written must stay a copy of what the case holds.
	return c.man.Closed != nil || c.man.Mark == casestore.MarkArchiving || archived(c.man)
}

// archiveRefusal answers a write that must not land once an archive has started:
// ErrCaseClosed while Archiving, ErrArchived after. It reads the cached manifest,
// which syncManifest and every lifecycle move keep current.
func (c *Case) archiveRefusal() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.archiveRefusalLocked()
}

func (c *Case) archiveRefusalLocked() error {
	switch {
	case archived(c.man):
		return casestore.ErrArchived
	case c.man.Mark == casestore.MarkArchiving:
		return casestore.ErrCaseClosed
	}
	return nil
}

// archiveWriteGate is archiveRefusal for a write that takes no folder lock (the
// discovery marks and the read audit). It holds the case's state lock until done is
// called, so a lifecycle move (which needs that lock to stamp Archiving) waits for the
// write instead of overtaking it, and the archive's snapshot then includes the write.
func (c *Case) archiveWriteGate() (done func(), err error) {
	c.mu.Lock()
	if err := c.archiveRefusalLocked(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	return c.mu.Unlock, nil
}

// mirror appends a committed import to the sealed manifest. A failure is not an
// import failure (the database is the truth): the next import or the next open
// notices the manifest is behind and rebuilds it from the database.
func (c *Case) mirror(m manifestImport) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.man.Imports = append(c.man.Imports, m)
	if hook := c.s.opt.afterCommit; hook != nil && hook() != nil {
		return
	}
	_ = c.s.writeMan(c.dir, c.man)
}

// syncManifest runs under the folder lock before an import. It takes the
// on-disk manifest as the starting point (another Store on the same folder may
// have written it: another window, or a CloseCase), then rebuilds the import
// list from the database when the two disagree in count.
func (c *Case) syncManifest(ctx context.Context, db *sql.DB) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if disk, err := readManifest(c.dir, c.s.sealer(c.dir, "")); err == nil && disk.CaseID == string(c.id) {
		c.man = disk
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM imports").Scan(&n); err != nil {
		return err
	}
	if n == len(c.man.Imports) {
		return nil
	}
	imports, err := c.dbManifestImports(ctx)
	if err != nil {
		return err
	}
	c.man.Imports = imports
	return c.s.writeMan(c.dir, c.man)
}

func sameImport(a, b manifestImport) bool {
	at, bt := a.Imported, b.Imported
	a.Imported, b.Imported = time.Time{}, time.Time{}
	if a.Supplied == "" || b.Supplied == "" {
		// A manifest or database from before supplied settings existed has none:
		// absent on either side means unknown, not different.
		a.Supplied, b.Supplied = "", ""
	}
	return a == b && at.Equal(bt)
}

// mapDBErr maps a full database to ErrCapExceeded and leaves other errors alone.
// SQLite reports a full disk the same way as the page cap (max_page_count), so a
// volume with next to no free space stays the plain ErrCapExceeded instead of
// being called the case-size cap.
func (c *Case) mapDBErr(err error) error {
	if !errors.Is(err, sqlite3.FULL) {
		return c.noteDamage(err)
	}
	if free, ferr := freeBytes(c.s.root); ferr == nil && free < diskFullBytes {
		return capErr("database full")
	}
	return capErr("case size")
}

// diskFullBytes is the free space on the case volume under which a full database
// is taken for a full disk.
const diskFullBytes = 16 << 20

// duplicate answers an import whose hash is already in the case.
func (c *Case) duplicate(ctx context.Context, db queryer, sum string) (casestore.ImportResult, error) {
	recs, err := c.records(ctx, db, "WHERE sha256=?", sum)
	if err != nil || len(recs) == 0 {
		return casestore.ImportResult{}, casestore.ErrDuplicate
	}
	existing := recs[0]
	rec := existing
	rec.Status = casestore.StatusDuplicate
	return casestore.ImportResult{Record: rec}, &casestore.DuplicateError{Existing: existing}
}

// quarantine records a refused file after the import transaction rolled back.
// The body has been read to the end (so the hash covers all of it) and was
// within the byte cap. No raw bytes are kept, and the file does not count
// against the case.
func (c *Case) quarantine(ctx context.Context, db *sql.Conn, meta casestore.ImportMeta, cause error,
	rep importer.Report, cr *capReader, hash interface{ Sum([]byte) []byte }) (casestore.ImportResult, error) {
	var qe *importer.QuarantineError
	reason, column := importer.Reason(""), ""
	if errors.As(cause, &qe) {
		// SafeColumn is the backstop: only a canonical column name is kept, never
		// raw header text, whatever the importer put in the field.
		reason, column = qe.Reason, importer.SafeColumn(qe.Column)
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	now := c.s.now()
	rec := casestore.ImportRecord{
		Importer: meta.Importer, FileName: meta.FileName, SHA256: sum, Bytes: cr.n, Rows: rep.Rows, Rejected: rep.Rejected,
		HostLabel: meta.HostLabel, TZRule: meta.TZRule, Quality: rep.Quality, KnownGaps: rep.KnownGaps,
		Imported: now, Status: casestore.StatusQuarantined, Reason: reason,
	}
	_, err := db.ExecContext(ctx, `INSERT INTO quarantine(importer, file_name, sha256, reason, column_name, rows_seen, at_utc)
		VALUES(?,?,?,?,?,?,?)`, meta.Importer, meta.FileName, sum, string(reason), column, rep.Rows, now.UnixMilli())
	if err != nil {
		c.s.logf("case %s quarantine record not stored file=%q sha256=%s reason=%s", c.id, meta.FileName, sum, reason)
	} else {
		c.s.logf("case %s quarantined %s file=%q sha256=%s reason=%s", c.id, meta.Importer, meta.FileName, sum, reason)
	}
	return casestore.ImportResult{Record: rec, Report: rep}, cause
}

// Quarantines lists the refused files, oldest first (casestore.Quarantiner).
func (c *Case) Quarantines(ctx context.Context) ([]casestore.QuarantineRecord, error) {
	db, err := c.handle()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, importer, file_name, sha256, reason, column_name, rows_seen, at_utc
		FROM quarantine ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []casestore.QuarantineRecord{}
	for rows.Next() {
		var q casestore.QuarantineRecord
		var imp, name, sum, reason, col sql.NullString
		var seen, at sql.NullInt64
		if err := rows.Scan(&q.ID, &imp, &name, &sum, &reason, &col, &seen, &at); err != nil {
			return nil, err
		}
		q.Importer, q.FileName, q.SHA256, q.Reason, q.Column = imp.String, name.String, sum.String, importer.Reason(reason.String), col.String
		q.Rows = seen.Int64
		q.At = time.UnixMilli(at.Int64).UTC()
		out = append(out, q)
	}
	return out, rows.Err()
}

func nullFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func eventArgs(importID int64, e evidence.Event) ([]any, error) {
	if e.EvidenceID == "" || e.Start.IsZero() {
		return nil, fmt.Errorf("%w: event needs an evidence ID and a start time", ErrInvalid)
	}
	end := e.End
	if end.IsZero() || end.Before(e.Start) {
		end = e.Start
	}
	var attrs any
	if len(e.Attrs) > 0 {
		b, err := json.Marshal(e.Attrs)
		if err != nil {
			return nil, err
		}
		attrs = string(b)
	}
	return []any{e.EvidenceID, importID, e.Source, e.Kind, e.Host, e.Start.UnixMilli(), end.UnixMilli(),
		nullFloat(e.DurationMs), nullFloat(e.Value), e.Unit, e.Severity, e.Line, e.TZRule, attrs}, nil
}

// Imports lists the committed imports in order.
func (c *Case) Imports(ctx context.Context) ([]casestore.ImportRecord, error) {
	db, err := c.handle()
	if err != nil {
		return nil, err
	}
	return c.records(ctx, db, "")
}

// queryer is what *sql.DB and *sql.Conn share. Import's helpers run on the
// connection Import holds, so they see its own state, not another pooled one.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (c *Case) records(ctx context.Context, db queryer, where string, args ...any) ([]casestore.ImportRecord, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, importer, file_name, sha256, bytes, rows, rejected, host_label, tz_rule,
		quality_json, gaps_json, imported_utc, status, ack_text FROM imports `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []casestore.ImportRecord{}
	for rows.Next() {
		var r casestore.ImportRecord
		var bytes, nrows, rejected sql.NullInt64
		var host, tz, quality, gaps, ack sql.NullString
		var ms int64
		if err := rows.Scan(&r.ID, &r.Importer, &r.FileName, &r.SHA256, &bytes, &nrows, &rejected, &host, &tz,
			&quality, &gaps, &ms, &r.Status, &ack); err != nil {
			return nil, err
		}
		r.Bytes, r.Rows, r.Rejected = bytes.Int64, nrows.Int64, rejected.Int64
		r.HostLabel, r.TZRule, r.AckText = host.String, tz.String, ack.String
		r.Imported = time.UnixMilli(ms).UTC()
		if quality.Valid && quality.String != "" {
			if err := json.Unmarshal([]byte(quality.String), &r.Quality); err != nil {
				return nil, ErrDamaged
			}
		}
		if gaps.Valid && gaps.String != "" {
			if err := json.Unmarshal([]byte(gaps.String), &r.KnownGaps); err != nil {
				return nil, ErrDamaged
			}
			if len(r.KnownGaps) == 0 {
				r.KnownGaps = nil
			}
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	supplied, err := loadSupplied(ctx, db)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if s, ok := supplied[out[i].ID]; ok {
			if out[i].Supplied, err = parseSupplied(s); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Events returns events whose Start lies in the window (inclusive), filtered,
// ordered by start time then evidence ID. Limit defaults to and never exceeds
// 50 000.
func (c *Case) Events(ctx context.Context, q casestore.EventQuery) ([]evidence.Event, error) {
	db, err := c.handle()
	if err != nil {
		return nil, err
	}
	where, args, err := eventFilter(q)
	if err != nil {
		return nil, err
	}
	if wantsAttrIndex(q) {
		c.ensureAttrIndexes()
	}
	limit := q.Limit
	if limit <= 0 || limit > maxEvents {
		limit = maxEvents
	}
	query := selectEvents + where + " ORDER BY ts_ms, evidence_id LIMIT ?"
	args = append(args, limit)

	// A caller that sets q.MaxScanTime gets a time budget: when it passes, the
	// events read so far (the oldest ones, the order is by start time) come back
	// with casestore.ErrScanBudget. Without it there is no budget, only ctx.
	qctx := ctx
	var timedOut atomic.Bool
	if q.MaxScanTime > 0 {
		d := q.MaxScanTime
		if d > casestore.MaxScanTime {
			d = casestore.MaxScanTime
		}
		var cancel context.CancelFunc
		qctx, cancel = context.WithCancel(ctx)
		defer cancel()
		fireBudget := func() {
			timedOut.Store(true)
			cancel()
		}
		timer := time.AfterFunc(d, fireBudget)
		defer timer.Stop()
		if eventsBudgetTrigger != nil {
			eventsBudgetTrigger(fireBudget)
		}
	}
	// stopped maps a failure to ErrScanBudget when only the budget caused it.
	stopped := func(err error) error {
		if err != nil && timedOut.Load() && ctx.Err() == nil {
			return casestore.ErrScanBudget
		}
		return c.noteDamage(err)
	}
	if len(q.Sources) > 1 && len(q.Attrs) == 0 {
		// Several sources: per-source key queries on ev_src_ts, merged (see eventsBySource).
		out, err := c.eventsBySource(qctx, db, q, limit, stopped)
		if errors.Is(err, casestore.ErrScanBudget) {
			return out, err
		}
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	if queryHook != nil {
		queryHook(query, args)
	}
	rows, err := db.QueryContext(qctx, query, args...)
	if err != nil {
		return nil, stopped(err)
	}
	defer rows.Close()
	var out []evidence.Event
	for rows.Next() {
		if qerr := qctx.Err(); qerr != nil {
			if serr := stopped(qerr); serr != qerr {
				return out, serr
			}
			return nil, qerr
		}
		e, err := scanEvent(rows)
		if err != nil {
			return out, stopped(err)
		}
		out = append(out, e)
		if eventRowHook != nil {
			eventRowHook(len(out))
		}
	}
	if err := rows.Err(); err != nil {
		// A stopped request ends the scan with SQLite's "interrupted" or the context error, whichever the driver reports first: say the context error.
		if qerr := qctx.Err(); qerr != nil {
			err = qerr
		}
		if serr := stopped(err); serr != err {
			return out, serr
		}
		return nil, err
	}
	return out, nil
}

const selectEvents = `SELECT evidence_id, source, kind, host, ts_ms, te_ms, duration_ms, value, unit, severity, line, tz_rule,
	attrs_json FROM events`

// BucketCounts answers q with GROUP BY queries over events, one per chunk of the
// axis and each within the time budget, independent of the
// 50 000-row cap of Events (casestore.BucketCounter). The window is q's
// half-open [From, To): unlike Events, an event at exactly To is not counted.
func (c *Case) BucketCounts(ctx context.Context, q casestore.BucketQuery) (casestore.BucketResult, error) {
	if err := q.Check(); err != nil {
		return casestore.BucketResult{}, fmt.Errorf("%w: bucket query", ErrInvalid)
	}
	db, err := c.handle()
	if err != nil {
		return casestore.BucketResult{}, err
	}
	where := []string{"ts_ms >= ?", "ts_ms < ?"}
	selArgs := []any{q.AxisStart.UnixMilli(), q.WidthMs}
	args := []any{q.From.UnixMilli(), q.To.UnixMilli()}
	if len(q.Sources) > maxFilter {
		return casestore.BucketResult{}, fmt.Errorf("%w: too many source filters", ErrInvalid)
	}
	where = append(where, "source IN ("+strings.TrimSuffix(strings.Repeat("?,", len(q.Sources)), ",")+")")
	for _, v := range q.Sources {
		args = append(args, v)
	}
	if len(q.Kinds) > 0 {
		if len(q.Kinds) > maxFilter {
			return casestore.BucketResult{}, fmt.Errorf("%w: too many kind filters", ErrInvalid)
		}
		where = append(where, "kind IN ("+strings.TrimSuffix(strings.Repeat("?,", len(q.Kinds)), ",")+")")
		for _, v := range q.Kinds {
			args = append(args, v)
		}
	}
	// No LIMIT: at most MaxSeriesBuckets cells times the case's number of imports.
	// The count is one query (answered from ev_src_ts alone). Errors are a second,
	// separate query over the same cells: the rows whose status is stored as
	// exactly three digits starting with 5 (the same rule as
	// casestore.IsServerErrorStatus), written with the very expression of the
	// partial index ev_err_ts so SQLite reads that small index instead of parsing
	// attrs_json per row. The sources in ErrorExcludeSources never count. Cells
	// with no error keep Errors 0.
	query := "SELECT (ts_ms - ?) / ? AS b, source, import_id, COUNT(*), 0 FROM events WHERE " +
		strings.Join(where, " AND ") + " GROUP BY b, source, import_id ORDER BY b, source, import_id"
	var errQuery, clientQuery, timingQuery string
	var errTail []any // the ErrorExcludeSources arguments, after the where arguments
	if q.CountErrors || q.CountClientErrors {
		excl := ""
		if len(q.ErrorExcludeSources) > 0 {
			if len(q.ErrorExcludeSources) > maxFilter {
				return casestore.BucketResult{}, fmt.Errorf("%w: too many error-exclude filters", ErrInvalid)
			}
			excl = "source NOT IN (" + strings.TrimSuffix(strings.Repeat("?,", len(q.ErrorExcludeSources)), ",") + ")"
			for _, v := range q.ErrorExcludeSources {
				errTail = append(errTail, v)
			}
		}
		statusQuery := func(expr string) string {
			w := append(append([]string(nil), where...), expr)
			if excl != "" {
				w = append(w, excl)
			}
			return "SELECT (ts_ms - ?) / ? AS b, source, import_id, COUNT(*), COUNT(*) FROM events WHERE " +
				strings.Join(w, " AND ") + " GROUP BY b, source, import_id ORDER BY b, source, import_id"
		}
		if q.CountErrors {
			errQuery = statusQuery(statusIs5xxExpr)
		}
		if q.CountClientErrors {
			clientQuery = statusQuery(statusIs4xxExpr)
		}
	}
	if q.CountTimings {
		// The response times: counts per log bin with the fastest and slowest of
		// each, over the rows that have a duration.
		timingQuery = "SELECT (ts_ms - ?) / ? AS b, source, import_id, " + timingBinExpr + " AS bin, COUNT(*), MIN(duration_ms), MAX(duration_ms), SUM(duration_ms) FROM events WHERE " +
			strings.Join(append(append([]string(nil), where...), "duration_ms IS NOT NULL"), " AND ") +
			" GROUP BY b, source, import_id, bin ORDER BY b, source, import_id, bin"
	}

	// Time budget. A GROUP BY hands out no row before it has read its whole
	// range, so the window is read in chunks of whole cells, oldest first: when
	// the budget passes, the chunks already counted are a valid partial answer
	// (res.DoneTo marks where they stop) instead of a failed request. The caller's
	// own context ending (a dropped request) is not a timeout; it is returned.
	budget := casestore.MaxScanTime
	if q.MaxTime > 0 && q.MaxTime < budget {
		budget = q.MaxTime
	}
	qctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var timedOut atomic.Bool
	fireBudget := func() {
		timedOut.Store(true)
		cancel()
	}
	timer := time.AfterFunc(budget, fireBudget)
	defer timer.Stop()
	if bucketsBudgetTrigger != nil {
		bucketsBudgetTrigger(fireBudget)
	}
	if c.stop != nil {
		go func() {
			select {
			case <-c.stop:
				cancel()
			case <-qctx.Done():
			}
		}()
	}

	// One read transaction (one connection, one snapshot) for every chunk and both
	// queries of each, so an import that commits meanwhile is seen by none of them
	// and the error cell of a bucket always belongs to the same rows as its count.
	// ReadOnly is explicit: ncruces/go-sqlite3 0.37 began plain transactions with
	// BEGIN IMMEDIATE, which would take the write lock for the whole read and
	// make a writer between chunks wait out its busy timeout (docs/pipeline/SQLITE-0.37-IMMEDIATE-TX.md).
	tx, err := db.BeginTx(qctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return casestore.BucketResult{}, ctx.Err()
		case timedOut.Load():
			return casestore.BucketResult{Partial: true, TimedOut: true, DoneTo: q.From.UTC()}, nil
		}
		if _, herr := c.handle(); herr != nil {
			return casestore.BucketResult{}, herr
		}
		return casestore.BucketResult{}, c.noteDamage(err)
	}
	defer func() { _ = tx.Rollback() }()

	axisMs, fromMs, toMs := q.AxisStart.UnixMilli(), q.From.UnixMilli(), q.To.UnixMilli()
	first, last := (fromMs-axisMs)/q.WidthMs, (toMs-1-axisMs)/q.WidthMs
	if last < first {
		last = first
	}
	per := (last - first + bucketChunks) / bucketChunks // cells per chunk, so at most bucketChunks chunks
	if per < 1 {
		per = 1
	}
	all := append(selArgs, args...)
	errArgs := append(append([]any(nil), all...), errTail...)
	fromIdx := len(selArgs) // all[fromIdx], all[fromIdx+1] are the window bounds
	var res casestore.BucketResult
	for lo, n := first, 0; lo <= last; lo, n = lo+per, n+1 {
		hi := lo + per - 1
		if hi > last {
			hi = last
		}
		cFrom, cTo := axisMs+lo*q.WidthMs, axisMs+(hi+1)*q.WidthMs
		if cFrom < fromMs {
			cFrom = fromMs
		}
		if cTo > toMs {
			cTo = toMs
		}
		if bucketChunkHook != nil {
			bucketChunkHook(n)
		}
		all[fromIdx], all[fromIdx+1] = cFrom, cTo
		counts, err := c.bucketChunk(qctx, tx, query, all)
		if err == nil && errQuery != "" {
			errArgs[fromIdx], errArgs[fromIdx+1] = cFrom, cTo
			var errs []casestore.BucketCount
			if errs, err = c.bucketChunk(qctx, tx, errQuery, errArgs); err == nil {
				mergeBucketErrors(counts, errs)
			}
		}
		if err == nil && clientQuery != "" {
			errArgs[fromIdx], errArgs[fromIdx+1] = cFrom, cTo
			var cl []casestore.BucketCount
			if cl, err = c.bucketChunk(qctx, tx, clientQuery, errArgs); err == nil {
				mergeBucketClientErrors(counts, cl)
			}
		}
		var timings []casestore.BucketTiming
		if err == nil && timingQuery != "" {
			timings, err = c.timingChunk(qctx, tx, timingQuery, all)
		}
		if err != nil {
			switch {
			case ctx.Err() != nil:
				return casestore.BucketResult{}, ctx.Err()
			case timedOut.Load():
				res.Partial, res.TimedOut = true, true
				res.DoneTo = time.UnixMilli(cFrom).UTC()
				res.Scanned = res.Total
				return res, nil
			}
			if _, herr := c.handle(); herr != nil {
				return casestore.BucketResult{}, herr
			}
			return casestore.BucketResult{}, err
		}
		for _, bc := range counts {
			res.Counts = append(res.Counts, bc)
			res.Total += bc.Count
		}
		res.Timings = append(res.Timings, timings...)
	}
	res.Scanned = res.Total
	return res, nil
}

// timingChunk runs the response-time query for one chunk and reads all its rows.
func (c *Case) timingChunk(ctx context.Context, db queryer, query string, args []any) ([]casestore.BucketTiming, error) {
	if queryHook != nil {
		queryHook(query, args)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, c.noteDamage(err)
	}
	defer rows.Close()
	var out []casestore.BucketTiming
	for rows.Next() {
		var bt casestore.BucketTiming
		if err := rows.Scan(&bt.Index, &bt.Source, &bt.ImportID, &bt.Bin, &bt.Count, &bt.Min, &bt.Max, &bt.Sum); err != nil {
			return nil, c.noteDamage(err)
		}
		out = append(out, bt)
	}
	if err := rows.Err(); err != nil {
		return nil, c.noteDamage(err)
	}
	return out, nil
}

// bucketChunks is the most chunks one BucketCounts call splits its window into.
const bucketChunks = 24

// bucketChunkHook, when set (tests only), runs before each chunk of a
// BucketCounts call with the chunk number.
var bucketChunkHook func(chunk int)

// eventRowHook, when set (tests only), runs after each row Events reads, with
// the number of rows read so far.
var eventRowHook func(n int)

// queryHook, when set (tests only), sees the SQL and arguments of each Events
// and BucketCounts query before it runs, so a test can ask SQLite for its plan.
var queryHook func(query string, args []any)

// eachBudgetTrigger, when set (tests only), receives a function that fires the
// scan budget timer immediately.
var eachBudgetTrigger func(fire func())

// eventsBudgetTrigger, when set (tests only), receives a function that fires
// the Events scan budget timer immediately.
var eventsBudgetTrigger func(fire func())

// bucketsBudgetTrigger, when set (tests only), receives a function that fires
// the BucketCounts time budget immediately.
var bucketsBudgetTrigger func(fire func())

// bucketChunk runs the grouped query for one chunk and reads all its rows.
func (c *Case) bucketChunk(ctx context.Context, db queryer, query string, args []any) ([]casestore.BucketCount, error) {
	if queryHook != nil {
		queryHook(query, args)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, c.noteDamage(err)
	}
	defer rows.Close()
	var out []casestore.BucketCount
	for rows.Next() {
		var bc casestore.BucketCount
		if err := rows.Scan(&bc.Index, &bc.Source, &bc.ImportID, &bc.Count, &bc.Errors); err != nil {
			return nil, c.noteDamage(err)
		}
		out = append(out, bc)
	}
	if err := rows.Err(); err != nil {
		return nil, c.noteDamage(err)
	}
	return out, nil
}

// eventFilter builds the WHERE clause (with its leading space, or empty) and the
// arguments for q's window and Kinds, Sources and Hosts filters.
func eventFilter(q casestore.EventQuery) (string, []any, error) {
	return eventFilterAs(q, false)
}

// eventFilterAs is eventFilter. With scan set the plain columns carry a unary
// plus, which keeps SQLite from using an index for them, so the query reads the
// table in storage order (NOT INDEXED is not honoured for a WITHOUT ROWID table).
func eventFilterAs(q casestore.EventQuery, scan bool) (string, []any, error) {
	var where []string
	var args []any
	plus := ""
	if scan {
		plus = "+"
	}
	if !q.Window.From.IsZero() {
		where = append(where, plus+"ts_ms >= ?")
		args = append(args, q.Window.From.UnixMilli())
	}
	if !q.Window.To.IsZero() {
		where = append(where, plus+"ts_ms < ?")
		args = append(args, q.Window.To.UnixMilli())
	}
	for _, f := range []struct {
		col  string
		vals []string
	}{{"kind", q.Kinds}, {"source", q.Sources}, {"host", q.Hosts}} {
		if len(f.vals) == 0 {
			continue
		}
		if len(f.vals) > maxFilter {
			return "", nil, fmt.Errorf("%w: too many %s filters", ErrInvalid, f.col)
		}
		where = append(where, plus+f.col+" IN ("+strings.TrimSuffix(strings.Repeat("?,", len(f.vals)), ",")+")")
		for _, v := range f.vals {
			args = append(args, v)
		}
	}
	if err := q.CheckAttrs(); err != nil {
		return "", nil, fmt.Errorf("%w: attribute filter", ErrInvalid)
	}
	names := make([]string, 0, len(q.Attrs))
	for k := range q.Attrs {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		// The two indexed names are written as the literal path the index uses;
		// any other name goes through a bound path, quoted so a '.' or '-' in it
		// is part of the name. CheckAttrs has already limited the characters.
		if slices.Contains(attrIndexColumns, name) {
			where = append(where, "json_extract(attrs_json,'$."+name+"') = ?")
			args = append(args, q.Attrs[name])
		} else {
			where = append(where, "json_extract(attrs_json, ?) = ?")
			args = append(args, `$."`+name+`"`, q.Attrs[name])
		}
	}
	if len(where) == 0 {
		return "", args, nil
	}
	return " WHERE " + strings.Join(where, " AND "), args, nil
}

// wantsAttrIndex reports whether q filters on an attribute the series-key
// indexes serve.
func wantsAttrIndex(q casestore.EventQuery) bool {
	for _, n := range attrIndexNames {
		if _, ok := q.Attrs[n]; ok {
			return true
		}
	}
	return false
}

// attrIndexHint names the series-key index for a one-kind query on a series
// key, once the indexes are known to exist. Without it SQLite, which holds no
// statistics for a case, prefers the (kind, ts_ms) index whenever the selector
// leaves out a trailing key attribute (a Memory counter has no instance), and
// reads the whole kind again. The caller retries without the hint should
// SQLite find the index unusable.
func (c *Case) attrIndexHint(q casestore.EventQuery) string {
	if c.attrIdx.Load() != 1 || len(q.Kinds) != 1 {
		return ""
	}
	if _, ok := q.Attrs["counter"]; ok {
		return " INDEXED BY ev_kind_counter"
	}
	if _, ok := q.Attrs["metric"]; ok {
		return " INDEXED BY ev_kind_metric"
	}
	return ""
}

// ensureAttrIndexes makes sure the series-key indexes exist. A case imported
// by this build has them already; a case written before schema 3 gets them in the
// background when it is opened, or here at the first query that filters on a
// series key if that comes first. The build runs once per
// opened case (it reads every event of the case, so on a very large old case it
// takes seconds to tens of seconds; the scan budget does not count it). It holds
// the import lock, so an import or a shutdown waits, and shutdown cancels it.
// It never fails a query: when the build cannot finish (busy database, no space,
// the case is closing) the query runs without the indexes, as slowly as before,
// and a failed build is not tried again by this handle, nor by a later open of
// the same case file for attrFailedTTL (a busy database or a full disk can clear;
// after that a query builds them again).
//
// It returns true only when an import held the lock and nothing was built; the
// background build (startAttrBuild) then tries again, a query just goes on.
func (c *Case) ensureAttrIndexes() (busy bool) {
	if c.attrIdx.Load() != 0 {
		return false
	}
	c.attrIdxMu.Lock()
	defer c.attrIdxMu.Unlock()
	if c.attrIdx.Load() != 0 {
		return false
	}
	// A running import keeps the lock for as long as it takes and the caller's
	// context cannot interrupt the wait: run this query without the indexes
	// (attrIdx stays 0, so a later query builds them).
	if !c.importMu.TryLock() {
		return true
	}
	defer c.importMu.Unlock()
	// BL-667: a build that failed once in this process (no space, a full cap) is not tried again by a later open of the same case file;
	// each try holds the import lock for as long as it reads every event.
	if attrFailed.has(cacheKey(c.dir)) {
		c.attrIdx.Store(2)
		return false
	}
	c.mu.Lock()
	ab := c.attrBg
	c.mu.Unlock()
	var stop chan struct{} // nil blocks forever: no background build record, nothing to wait on
	if ab != nil {
		stop = ab.stop
	}
	// BL-667: the cancel goroutine below starts a moment later, so a shutdown that arrives while the hook runs is checked here
	// directly; a cancelled build must not go on to read every event of the case.
	cancelled := func() bool {
		select {
		case <-c.quit:
			return true
		case <-stop:
			return true
		default:
			return false
		}
	}
	if attrBuildHook != nil {
		attrBuildHook()
	}
	if cancelled() {
		return false
	}
	db, err := c.handle()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-c.quit:
			cancel()
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	var have int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='index' AND name IN ('ev_kind_counter','ev_kind_metric')`).Scan(&have); err != nil {
		return false
	}
	if have == len(attrIndexNames) {
		c.attrIdx.Store(1)
		return false
	}
	if cancelled() || ctx.Err() != nil {
		return false
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	if _, err := tx.ExecContext(ctx, attrIndexSQL); err != nil {
		_ = tx.Rollback()
		if ctx.Err() == nil {
			c.attrIdx.Store(2)
			attrFailed.add(cacheKey(c.dir))
			c.s.logf("case %s series-key index build failed: %v", c.id, err)
		}
		return false
	}
	if err := tx.Commit(); err != nil {
		if ctx.Err() == nil {
			c.attrIdx.Store(2)
			attrFailed.add(cacheKey(c.dir))
			c.s.logf("case %s series-key index build failed: %v", c.id, err)
		}
		return false
	}
	c.attrIdx.Store(1)
	_, _ = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return false
}

// scanEvent reads one row of selectEvents.
func scanEvent(rows *sql.Rows) (evidence.Event, error) {
	var e evidence.Event
	var source, kind, host, unit, severity, tz, attrs sql.NullString
	var ts, te int64
	var dur, val sql.NullFloat64
	var line sql.NullInt64
	if err := rows.Scan(&e.EvidenceID, &source, &kind, &host, &ts, &te, &dur, &val, &unit, &severity, &line, &tz, &attrs); err != nil {
		return e, err
	}
	e.Source, e.Kind, e.Host, e.Unit, e.Severity, e.TZRule = source.String, kind.String, host.String, unit.String, severity.String, tz.String
	e.Start, e.End = time.UnixMilli(ts).UTC(), time.UnixMilli(te).UTC()
	if dur.Valid {
		v := dur.Float64
		e.DurationMs = &v
	}
	if val.Valid {
		v := val.Float64
		e.Value = &v
	}
	e.Line = line.Int64
	if attrs.Valid && attrs.String != "" {
		if err := json.Unmarshal([]byte(attrs.String), &e.Attrs); err != nil {
			return e, ErrDamaged
		}
	}
	return e, nil
}

// Each streams the matching events to fn (casestore.Case.Each). It reads them in
// index order, kind then start time, one row at a time, so memory stays flat
// however many events match. The scan budget bounds it; an Erase or a closed
// handle stops it (the store's stop channel cancels the query at once, and the
// handle is also checked every few hundred rows).
func (c *Case) Each(ctx context.Context, q casestore.EventQuery, fn func(evidence.Event) error) error {
	db, err := c.handle()
	if err != nil {
		return err
	}
	if fn == nil {
		return fmt.Errorf("%w: missing callback", ErrInvalid)
	}
	where, args, err := eventFilter(q)
	if err != nil {
		return err
	}
	if wantsAttrIndex(q) {
		c.ensureAttrIndexes() // before the budget starts: building is not scanning
	}
	tableScan := c.preferScan(ctx, db, q) // counting is not scanning either
	if tableScan {
		where, args, _ = eventFilterAs(q, true)
	}
	budget := q.NewScanBudget()

	qctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var timedOut atomic.Bool
	fireBudget := func() {
		timedOut.Store(true)
		cancel()
	}
	timer := time.AfterFunc(budget.Duration(), fireBudget)
	defer timer.Stop()
	if eachBudgetTrigger != nil {
		eachBudgetTrigger(fireBudget)
	}
	if c.stop != nil {
		go func() {
			select {
			case <-c.stop:
				cancel()
			case <-qctx.Done():
			}
		}()
	}
	// why maps a failure of the query itself to what the caller should see.
	why := func(err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case timedOut.Load():
			return casestore.ErrScanBudget
		}
		if _, herr := c.handle(); herr != nil {
			return herr
		}
		if err != nil && strings.Contains(err.Error(), "malformed JSON") {
			return ErrDamaged // an attribute filter met a row whose attrs_json is not JSON
		}
		return c.noteDamage(err)
	}

	hint := c.attrIndexHint(q)
	var rows *sql.Rows
	if tableScan {
		rows, err = db.QueryContext(qctx, selectEvents+where, args...)
	} else {
		rows, err = db.QueryContext(qctx, selectEvents+hint+where+" ORDER BY kind, ts_ms", args...)
		if err != nil && hint != "" && strings.Contains(err.Error(), "no query solution") {
			rows, err = db.QueryContext(qctx, selectEvents+where+" ORDER BY kind, ts_ms", args...)
		}
	}
	if err != nil {
		return why(err)
	}
	defer rows.Close()
	for n := 0; rows.Next(); n++ {
		if n%casestoreHandleCheck == 0 {
			if _, herr := c.handle(); herr != nil {
				return herr
			}
			if qerr := qctx.Err(); qerr != nil {
				return why(qerr)
			}
		}
		e, err := scanEvent(rows)
		if err != nil {
			return why(err)
		}
		if err := budget.Admit(); err != nil {
			return err
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return why(err)
	}
	return nil
}

// casestoreHandleCheck is how often Each looks at its handle between rows.
const casestoreHandleCheck = 256
