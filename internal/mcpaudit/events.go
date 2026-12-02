package mcpaudit

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// The call ledger rows of BL-344 (spec 03 section 3.4). A row says who called what and how it ended; it never holds the arguments, a
// result, a path or a credential: the arguments are kept only as a keyed digest (Fingerprint), so two equal calls can be recognised and
// nothing can be read back. BL-351 adds the screen, the query and the 90-day prune; here only the writes and a hard row cap.

// Kinds of an audit row. The first three are written by the dispatcher for a call.
const (
	KindAdmit  = "admit"  // the call passed the gate and is about to run
	KindEnd    = "end"    // the call ended (Outcome says how)
	KindDenied = "denied" // the call was refused before it ran, or its answer was withheld

	// The lifecycle rows of a profile (BL-351), written by the grants: who was enrolled, approved, given a different scope, and revoked or
	// reissued. They carry the profile id, its revision and a short non-secret fact in Code, never a credential, digest, nonce or path.
	KindEnroll      = "enroll"       // a host was added or seen for the first time, or a second process contested it
	KindApprove     = "approve"      // the person approved a pending host
	KindScopeChange = "scope_change" // an approval gave a host a different scope than it had before
	KindRevoke      = "revoke"       // the host's credential ended (revoke or reissue)
	KindExpire      = "expire"       // the first call after a host's access ran out was refused (written once per expiry; a renewal starts a new one)

	// The global rows: the stop switch and its release affect every host, so they belong to no profile and carry GlobalProfile instead of
	// a profile id. Only these two kinds may use it. The ledger is append-only and keyed by row number, so a global row sits in the same
	// order as the rest and is told apart from a host row by that marker alone.
	KindStop   = "stop"   // the person pressed "Stop all AI access"
	KindResume = "resume" // the person lifted the stop
)

// GlobalProfile is the profile marker of a global row (KindStop, KindResume). It is not a valid profile id (those are random hex).
const GlobalProfile = "*"

// Outcomes of an audit row.
const (
	OutcomeOK        = "ok"
	OutcomeDenied    = "denied"
	OutcomeError     = "error"
	OutcomeCancelled = "cancelled"
	OutcomeTimeout   = "timeout"
)

// MaxEvents is the most rows kept; older rows are deleted as new ones come in (spec 03 D10: 100,000 events). RetainFor is how long a row
// is kept: the ledger screen says "kept 90 days".
const MaxEvents = 100_000

// MaxEventsPerProfile is the most rows one host keeps (SWP-1125-1 (c)): a host that floods the ledger pushes out only its own older rows, never
// another host's. The cap is checked with the global one, every thousand rows.
const MaxEventsPerProfile = 20_000

// maxRepeat bounds the repeat count of one row, so a count can never overflow.
const maxRepeat = 1_000_000_000

const RetainFor = 90 * 24 * time.Hour

// capGlobal and capProfile are the caps Prune applies. They are the constants above; a test lowers them (export_test.go) so that it does not
// have to write a hundred thousand rows.
var (
	capGlobal  = MaxEvents
	capProfile = MaxEventsPerProfile
)

const (
	pruneEvery    = 1000 // rows between two cap checks
	maxEventField = 64   // strings are cut here (spec 03 section 3.4)
)

// Event is one ledger row. Every string is cut at 64 bytes on write.
type Event struct {
	Time        time.Time
	ProfileID   string
	ProfileRev  int
	Kind        string
	Tool        string
	OpClass     string
	CorrID      string // the call id the bridge made up, random: it correlates admit and end
	DurMs       int64
	Outcome     string
	Code        string
	Bytes       int
	Fingerprint []byte // HMAC of the arguments (Fingerprint), never the arguments
	// Repeat is how many identical calls this row stands for. Zero (a row written before the field existed, or a caller that does not set it)
	// means once. Only a "denied" row can stand for more than one: Record folds an identical denied row into the profile's latest row, and the
	// row's Time is then the time of the latest of them. Additive: a reader that ignores it sees the same rows as before.
	Repeat int
}

// ErrBadEvent is a row with an unknown kind or no profile.
var ErrBadEvent = errors.New("mcpaudit: not a ledger row")

var inserted atomic.Uint64

// Fingerprint is the keyed digest of the arguments of a call. It is a one-way function under the server key, so a copy of the file
// cannot be used to test a guess of the arguments.
func (d *DB) Fingerprint(args []byte) []byte { return d.MAC("args", args) }

// Record writes one ledger row. It is one statement; the row is on disk when it returns (synchronous=FULL).
func (d *DB) Record(ctx context.Context, e Event) error {
	switch e.Kind {
	case KindAdmit, KindEnd, KindDenied, KindEnroll, KindApprove, KindScopeChange, KindRevoke, KindExpire, KindStop, KindResume:
	default:
		return ErrBadEvent
	}
	global := e.Kind == KindStop || e.Kind == KindResume
	if e.ProfileID == "" || (e.ProfileID == GlobalProfile) != global {
		return ErrBadEvent // a host row names its profile; a global row names GlobalProfile and nothing else may
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Repeat = min(max(e.Repeat, 1), maxRepeat)
	if e.Kind == KindDenied {
		// SWP-1125-1 (b): a denied row identical to the profile's latest row is that row once more, not a new row.
		if merged, err := d.foldDenied(ctx, e); err == nil && merged {
			return nil
		}
	}
	if _, err := d.sql.ExecContext(ctx,
		`INSERT INTO audit_events(ts,profile_id,profile_rev,kind,tool,op_class,corr_id,dur_ms,outcome,code,bytes,fingerprint,repeats) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		ms(e.Time), cut(e.ProfileID), e.ProfileRev, e.Kind, cut(e.Tool), cut(e.OpClass), cut(e.CorrID), e.DurMs, cut(e.Outcome), cut(e.Code), e.Bytes, e.Fingerprint, e.Repeat); err != nil {
		return errors.New("mcpaudit: the ledger row was not written")
	}
	if inserted.Add(1)%pruneEvery == 0 {
		// A failed prune is not a failed call: the cap is checked again after the next thousand rows.
		_, _ = d.Prune(ctx, e.Time)
	}
	return nil
}

// foldDenied adds the denied row e to the profile's latest row (the highest id of that profile, whatever its kind) when that row is a denied
// row that says the same thing (same revision, tool, class, outcome, code and fingerprint). It is ONE statement, so it is atomic: an admit or
// end row of the same profile written meanwhile is a newer row, the condition then fails and e is written as a new row, and only truly
// consecutive identical rows fold. The row takes the newest id, so the ledger (newest first, by id) shows the latest denial where it
// happened, with the time of the latest of them and the count of all. (The time of the first of them is not kept.) It reports whether it
// folded. A failure is not an error of the call: the caller writes e as a new row.
//
// The digest is compared inside SQLite, which is not a constant-time compare: it is the keyed digest of the caller's own arguments against
// the digest it stored for the same profile, not a secret the caller is guessing.
func (d *DB) foldDenied(ctx context.Context, e Event) (bool, error) {
	r, err := d.sql.ExecContext(ctx,
		`UPDATE audit_events SET id=(SELECT max(id)+1 FROM audit_events), ts=max(ts,?), repeats=min(repeats+?,?)
		 WHERE id=(SELECT id FROM audit_events WHERE profile_id=? ORDER BY id DESC LIMIT 1)
		   AND kind=? AND profile_rev=? AND tool=? AND op_class=? AND outcome=? AND code=? AND fingerprint IS ?`,
		ms(e.Time), e.Repeat, maxRepeat, cut(e.ProfileID), KindDenied, e.ProfileRev, cut(e.Tool), cut(e.OpClass), cut(e.Outcome), cut(e.Code), e.Fingerprint)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return err == nil && n == 1, err
}

// Prune deletes the rows older than RetainFor (at now), the rows of a host beyond its newest MaxEventsPerProfile and the rows beyond the newest MaxEvents, and returns how many it deleted. The
// owner calls it when the store is opened; Record calls it every thousand rows.
func (d *DB) Prune(ctx context.Context, now time.Time) (int64, error) {
	var total int64
	exec := func(q string, args ...any) error {
		r, err := d.sql.ExecContext(ctx, q, args...)
		if err != nil {
			return errors.New("mcpaudit: the ledger could not be pruned")
		}
		n, _ := r.RowsAffected()
		total += n
		return nil
	}
	if err := exec(`DELETE FROM audit_events WHERE ts < ?`, ms(now.Add(-RetainFor))); err != nil {
		return total, err
	}
	// Each host keeps its newest MaxEventsPerProfile rows (SWP-1125-1 (c)), before the global cap looks at the rest: a host that floods the
	// ledger pushes out its own older rows, not another host's.
	hosts, err := d.profilesOverCap(ctx)
	if err != nil {
		return total, err
	}
	for _, id := range hosts {
		if err := exec(`DELETE FROM audit_events WHERE profile_id=? AND id <= (SELECT id FROM audit_events WHERE profile_id=? ORDER BY id DESC LIMIT 1 OFFSET ?)`, id, id, capProfile); err != nil {
			return total, err
		}
	}
	// The global cap counts rows, not ids: ids only grow, and a host that writes and loses rows pushes the highest id up without adding rows,
	// so "highest id minus the cap" would delete the other hosts' older rows. The row at position MaxEvents (newest first) and every older
	// row go; with fewer rows the subquery is NULL and nothing goes.
	if err := exec(`DELETE FROM audit_events WHERE id <= (SELECT id FROM audit_events ORDER BY id DESC LIMIT 1 OFFSET ?)`, capGlobal); err != nil {
		return total, err
	}
	// The evidence aliases that ended or whose profile is gone or changed (BL-349) go with the ledger rows.
	n, err := d.pruneAliases(ctx, now)
	total += n
	if err != nil {
		return total, err
	}
	return total, nil
}

// profilesOverCap lists the profiles that hold more than MaxEventsPerProfile rows.
func (d *DB) profilesOverCap(ctx context.Context) ([]string, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT profile_id FROM audit_events GROUP BY profile_id HAVING count(*) > ?`, capProfile)
	if err != nil {
		return nil, errors.New("mcpaudit: the ledger could not be pruned")
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errors.New("mcpaudit: the ledger could not be pruned")
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("mcpaudit: the ledger could not be pruned")
	}
	return out, nil
}

// CountEvents returns how many ledger rows there are.
func (d *DB) CountEvents(ctx context.Context) (n int, err error) {
	err = d.sql.QueryRowContext(ctx, `SELECT count(*) FROM audit_events`).Scan(&n)
	return n, err
}

// cut shortens s to maxEventField bytes without cutting a character.
func cut(s string) string {
	if len(s) <= maxEventField {
		return s
	}
	s = s[:maxEventField]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// RecentEvents returns up to limit ledger rows, newest first. BL-351 builds the paged query of the screen on top of this; the rows have
// no free text, so there is nothing to scrub.
func (d *DB) RecentEvents(ctx context.Context, limit int) ([]Event, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT ts,profile_id,profile_rev,kind,tool,op_class,corr_id,dur_ms,outcome,code,bytes,fingerprint,repeats FROM audit_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, errors.New("mcpaudit: the ledger could not be read")
	}
	defer func() { _ = rows.Close() }()
	var out []Event
	for rows.Next() {
		var e Event
		var t int64
		if err := rows.Scan(&t, &e.ProfileID, &e.ProfileRev, &e.Kind, &e.Tool, &e.OpClass, &e.CorrID, &e.DurMs, &e.Outcome, &e.Code, &e.Bytes, &e.Fingerprint, &e.Repeat); err != nil {
			return nil, errors.New("mcpaudit: the ledger could not be read")
		}
		e.Time = tm(t)
		out = append(out, e)
	}
	return out, rows.Err()
}
