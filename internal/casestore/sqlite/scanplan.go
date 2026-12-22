package sqlite

import (
	"context"
	"database/sql"

	"api-audit-explorer/internal/casestore"
)

// scanShare is the share of a case's events (1 in scanShare) at which an
// unordered query is read in storage order instead of through the kind and time
// index. The events table is WITHOUT ROWID with a random hash as its key, so each
// event reached through an index costs a random page read and a decrypt (about
// 8 us on the benchmark machine), while reading the table end to end costs about
// 1 us per event of the whole case plus the decoding of the events it keeps.
// The two meet near one event in seven; one in five leaves margin for a cold
// cache.
const scanShare = 5

// evStats is the event count of the case and per kind. It is valid for one value
// of the newest import id: events only arrive with an import, in one transaction
// with its imports row. The struct is never changed once stored: a newer count is
// a new struct, so a caller may read the one it was given without the lock.
type evStats struct {
	gen   int64
	total int64
	kinds map[string]int64
}

// eventStats returns the counts. An import adds its own counts to them when it
// commits (addImportStats), so a full recount runs only when nothing is cached or
// the cache is older than the newest import: on the first call after the case is
// opened, and when an import found no matching cache. The recount reads the
// (kind, ts_ms) index alone, and reads the newest import id in the same read
// transaction, so the counts always belong to the generation they are stored
// under. A failure returns nil: the caller then reads by index, as it always did.
func (c *Case) eventStats(ctx context.Context, db *sql.DB) *evStats {
	var gen int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&gen); err != nil {
		return nil
	}
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	// A cache newer than gen is newer counts, not wrong ones: gen only grows (nothing
	// deletes an import) and the cache only moves by a recount or an exact delta.
	if c.stats != nil && c.stats.gen >= gen {
		return c.stats
	}
	c.statsRecounts++
	st, err := recountEvents(ctx, db)
	if err != nil {
		return nil
	}
	c.stats = st
	return st
}

// recountHook, when set (tests only), runs in recountEvents between the read of
// the newest import id and the count, so a test can commit an import there.
// It is a package global: tests that set it must not run in parallel.
var recountHook func()

// recountEvents is the full GROUP BY, with the newest import id read from the same
// snapshot. ReadOnly keeps the transaction from taking the write lock (see Buckets).
func recountEvents(ctx context.Context, db *sql.DB) (*evStats, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	st := &evStats{kinds: map[string]int64{}}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM imports`).Scan(&st.gen); err != nil {
		return nil, err
	}
	if recountHook != nil {
		recountHook()
	}
	rows, err := tx.QueryContext(ctx, `SELECT kind, count(*) FROM events GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind sql.NullString
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			return nil, err
		}
		st.kinds[kind.String] += n
		st.total += n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return st, nil
}

// addImportStats moves the cached counts on by one committed import: prev is the
// newest import id the import saw before its own row (read in its transaction),
// id its own, and kinds the events it wrote per kind. The counts change only when
// the cache is exactly that of prev, so they stay equal to a full recount; any
// other cache is left for eventStats, whose generation check recounts it. prev
// was read under the import lock and folder lock, so the import id is the only
// one between prev and id, and the delta is exact whenever it is applied. Import
// calls it after it has released those locks: by then a later import may have
// committed, or even applied its own delta first (it then found no cache at its
// prev and skipped), and this one moves the cache only to id, which the
// generation check in eventStats recounts if a newer import exists. A late call
// never moves the cache backwards: a cache past prev is not prev.
func (c *Case) addImportStats(prev, id int64, kinds map[string]int64) {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	old := c.stats
	if old == nil || old.gen != prev || id <= prev {
		return
	}
	st := &evStats{gen: id, total: old.total, kinds: make(map[string]int64, len(old.kinds)+len(kinds))}
	for k, n := range old.kinds {
		st.kinds[k] = n
	}
	for k, n := range kinds {
		st.kinds[k] += n
		st.total += n
	}
	c.stats = st
}

// preferScan reports whether an unordered query should read the table in storage
// order. It does for a query on kinds and time alone that matches at least
// 1 in scanShare of the case's events; a query with a source, host or attribute
// filter keeps the index path, which the filters narrow.
func (c *Case) preferScan(ctx context.Context, db *sql.DB, q casestore.EventQuery) bool {
	if !q.Unordered || len(q.Kinds) == 0 || len(q.Sources) > 0 || len(q.Hosts) > 0 || len(q.Attrs) > 0 {
		return false
	}
	st := c.eventStats(ctx, db)
	if st == nil || st.total == 0 {
		return false
	}
	var kinds int64
	for _, k := range q.Kinds {
		kinds += st.kinds[k]
	}
	if kinds*scanShare < st.total {
		return false
	}
	matched := kinds
	if !q.Window.From.IsZero() || !q.Window.To.IsZero() {
		where, args, err := eventFilter(casestore.EventQuery{Window: q.Window, Kinds: q.Kinds})
		if err != nil {
			return false
		}
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM events`+where, args...).Scan(&matched); err != nil {
			return false
		}
	}
	return matched*scanShare >= st.total
}
