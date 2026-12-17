package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// W1: the SQL group's small public status file, the twin of mongostatus.go. <folder>\sql is locked to SYSTEM, Administrators and
// the SQL service, so an unelevated `sql-status` cannot read <folder>\sql\status.json. The main recorder service (LocalSystem)
// therefore writes this file NEXT TO that folder. It holds closed-set words, flags and times only. It never holds the server
// name, the login name, the password, a path or an error text: the writer is not even given them (it only looks at the size,
// the type and the modification time of the sealed login file, and never opens it).

// SQLPublicFile is the name of the public SQL status file, inside the Blackbox folder (not inside the locked sql folder).
const SQLPublicFile = "sql-status.json"

// The sign-in words the file may carry. "windows" is the service account, "sql" is a saved SQL login, "none" is no SQL service.
const (
	SQLSignInWindows = "windows"
	SQLSignInSQL     = "sql"
	SQLSignInNone    = "none"
)

const (
	sqlPublicVersion   = 1
	sqlPublicMaxBytes  = 4096
	sqlPublicMaxAge    = 30 * time.Minute // older than this the file is not trusted (the writer rewrites at least every sqlPublicRewrite)
	sqlPublicRewrite   = 10 * time.Minute // rewritten at least this often while the recorder runs, so lastOK and the age stay honest
	sqlPublicEvery     = time.Minute      // how often the SQL state and the saved login are looked at
	sqlPublicSkew      = 5 * time.Minute  // a time this far ahead of the clock is not trusted
	sqlPublicMaxFails  = 1_000_000_000
	sqlPublicTimeRound = time.Second // loginSavedAt is whole seconds in UTC, so two readers always compare equal
)

// SQLPublic is the public status of the SQL group.
type SQLPublic struct {
	V            int        `json:"v"`
	State        string     `json:"state"`
	LastOK       *time.Time `json:"lastOK,omitempty"`
	Failures     int        `json:"failures"`
	Reason       string     `json:"reason,omitempty"`
	Code         string     `json:"code,omitempty"`
	FailedAt     *time.Time `json:"failedAt,omitempty"`
	SignIn       string     `json:"signIn"`
	LoginSavedAt *time.Time `json:"loginSavedAt,omitempty"` // only with signIn "sql": when the sealed login file was last written
	// Note is the fixed rights warning sentence while the login is wider than needed (additive, a closed set of sentences).
	Note        string             `json:"note,omitempty"`
	WrittenAt   time.Time          `json:"writtenAt"`
	CrashReport *bbsql.CrashReport `json:"crashReport,omitempty"`
}

// SQLFacts are the sign-in facts a reader gets from the sidecar. SignIn "" means the sidecar was missing, stale or doubtful.
type SQLFacts struct {
	SignIn       string     `json:"signIn,omitempty"`
	LoginSavedAt *time.Time `json:"loginSavedAt,omitempty"`
}

func validSQLPublicState(s string) bool {
	switch s {
	case "on", "backing-off", "auto-off", "denied", "off":
		return true
	}
	return false
}

func validSQLSignIn(s string) bool {
	return s == SQLSignInWindows || s == SQLSignInSQL || s == SQLSignInNone
}

func sqlFailing(state string) bool {
	return state == "backing-off" || state == "auto-off" || state == "denied"
}

// sqlLoginPath is the sealed login file inside the locked folder. It is only ever Lstat'd by this file, never opened.
func sqlLoginPath(folder string) string { return filepath.Join(SQLDataDir(folder), bbsql.LoginFile) }

// SQLLoginSavedAt says when the sealed SQL login was last written: the modification time of its file, in UTC, in whole seconds.
// It looks at the file's type and time only and never opens it. A missing file, a link or anything but a plain file gives false.
func SQLLoginSavedAt(folder string) (time.Time, bool) {
	return loginSavedAtVia(os.Lstat, folder)
}

func loginSavedAtVia(lstat func(string) (os.FileInfo, error), folder string) (time.Time, bool) {
	fi, err := lstat(sqlLoginPath(folder))
	if err != nil || !fi.Mode().IsRegular() {
		return time.Time{}, false
	}
	return fi.ModTime().UTC().Truncate(sqlPublicTimeRound), true
}

// buildSQLPublic puts the sidecar together from the SQL runner's own status, the sign-in word and the login time. The words
// are checked again here, so nothing but a closed-set word is ever written. A "none" sign-in is always the off record.
func buildSQLPublic(run SQLStatus, signIn string, saved *time.Time, now time.Time) SQLPublic {
	p := SQLPublic{V: sqlPublicVersion, State: run.State, Failures: run.Failures, SignIn: signIn, WrittenAt: now.UTC()}
	if bbsql.ValidCrashReport(run.CrashReport, now) {
		p.CrashReport = run.CrashReport
	}
	if !validSQLPublicState(p.State) {
		p.State, p.Failures = "off", 0
	}
	if p.Failures < 0 || p.Failures > sqlPublicMaxFails {
		p.Failures = 0
	}
	if run.LastOK != nil && !run.LastOK.IsZero() {
		t := run.LastOK.UTC()
		p.LastOK = &t
	}
	if sqlFailing(p.State) {
		if bbsql.ValidReason(run.Reason) {
			p.Reason = run.Reason
		}
		if bbsql.ValidCode(run.Code) {
			p.Code = run.Code
		}
		if run.FailedAt != nil && !run.FailedAt.IsZero() {
			t := run.FailedAt.UTC()
			p.FailedAt = &t
		}
	}
	if (p.State == "on" || p.State == "backing-off") && bbsql.ValidRightsNote(run.Note) {
		p.Note = run.Note
	}
	if signIn == SQLSignInNone {
		p.State, p.Failures, p.LastOK, p.Reason, p.Code, p.FailedAt, p.Note = "off", 0, nil, "", "", nil, ""
	}
	if signIn == SQLSignInSQL && saved != nil {
		t := saved.UTC().Truncate(sqlPublicTimeRound)
		p.LoginSavedAt = &t
	}
	return p
}

// writeSQLPublic writes the file atomically (temp file in the same folder, then rename), like writeMongoStatus.
func writeSQLPublic(folder string, p SQLPublic) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, "sql-status-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, filepath.Join(folder, SQLPublicFile)); err != nil {
		return err
	}
	done = true
	return nil
}

// ErrNoSQLLogin says the sign-in "sql" cannot be published because no saved login file is there.
var ErrNoSQLLogin = errors.New("no saved SQL login to publish")

// PublishSQLSignIn is what the elevated verbs (setup-sql, set-sql-login, clear-sql-login, remove-sql) call so the app does not wait
// for the next minute. For "sql" it returns the login time it published, the same value `setup-sql` prints; for the other words
// the time is nil. The time is returned whenever it is known, even when the write failed: the caller treats a failed write as
// non-fatal, because the running recorder repairs the file within a minute.
func PublishSQLSignIn(folder, signIn string, now time.Time) (*time.Time, error) {
	if !validSQLSignIn(signIn) {
		return nil, errors.New("unknown sign-in word")
	}
	var saved *time.Time
	if signIn == SQLSignInSQL {
		t, ok := SQLLoginSavedAt(folder)
		if !ok {
			return nil, ErrNoSQLLogin
		}
		saved = &t
	}
	p := buildSQLPublic(readSQLStatus(folder, now), signIn, saved, now)
	return saved, writeSQLPublic(folder, p)
}

// ReadSQLPublic reads the public SQL status at folder. A missing, oversize (over 4 KB), non-regular or linked file, bad JSON,
// an unknown field, a second JSON value, a missing required field, an unknown state or sign-in word, a number out of range, a
// time in the future or a writtenAt over 30 minutes old gives false: a word the file holds is never passed through unless it is
// one of the fixed ones. A reason or code outside its closed set is dropped and the rest is kept, as readSQLStatus does; so is an
// optional crashReport that fails bbsql.ValidCrashReport (BL-630), which is local-only and never part of the HTTP /status shape.
func ReadSQLPublic(folder string, now time.Time) (SQLPublic, bool) {
	path := filepath.Join(folder, SQLPublicFile)
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return SQLPublic{}, false
	}
	f, err := os.Open(path) //nolint:gosec // a fixed name inside the recorder's own folder
	if err != nil {
		return SQLPublic{}, false
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > sqlPublicMaxBytes {
		return SQLPublic{}, false
	}
	data, err := io.ReadAll(io.LimitReader(f, sqlPublicMaxBytes+1))
	if err != nil || len(data) > sqlPublicMaxBytes {
		return SQLPublic{}, false
	}
	var p struct {
		V            *int               `json:"v"`
		State        *string            `json:"state"`
		LastOK       *time.Time         `json:"lastOK"`
		Failures     *int               `json:"failures"`
		Reason       *string            `json:"reason"`
		Code         *string            `json:"code"`
		FailedAt     *time.Time         `json:"failedAt"`
		SignIn       *string            `json:"signIn"`
		LoginSavedAt *time.Time         `json:"loginSavedAt"`
		Note         *string            `json:"note"`
		WrittenAt    *time.Time         `json:"writtenAt"`
		CrashReport  *bbsql.CrashReport `json:"crashReport"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		return SQLPublic{}, false
	}
	if p.V == nil || p.State == nil || p.Failures == nil || p.SignIn == nil || p.WrittenAt == nil {
		return SQLPublic{}, false
	}
	if *p.V != sqlPublicVersion || !validSQLPublicState(*p.State) || !validSQLSignIn(*p.SignIn) {
		return SQLPublic{}, false
	}
	if *p.Failures < 0 || *p.Failures > sqlPublicMaxFails {
		return SQLPublic{}, false
	}
	if age := now.Sub(*p.WrittenAt); age > sqlPublicMaxAge || age < -sqlPublicSkew {
		return SQLPublic{}, false
	}
	if p.LastOK != nil && (p.LastOK.IsZero() || p.LastOK.After(now.Add(sqlPublicSkew))) {
		return SQLPublic{}, false
	}
	// "none" is the off record, and the saved-login time goes with the "sql" word only.
	if *p.SignIn == SQLSignInNone && *p.State != "off" {
		return SQLPublic{}, false
	}
	if (*p.SignIn == SQLSignInSQL) != (p.LoginSavedAt != nil) {
		return SQLPublic{}, false
	}
	if p.LoginSavedAt != nil && (p.LoginSavedAt.IsZero() || p.LoginSavedAt.After(now.Add(sqlPublicSkew))) {
		return SQLPublic{}, false
	}
	// The crash report is optional and local: one that fails its own validation is dropped (exactly as buildSQLPublic
	// drops one before writing), never a reason to refuse the whole public file and so hide the sign-in facts.
	var crash *bbsql.CrashReport
	if bbsql.ValidCrashReport(p.CrashReport, now) {
		crash = p.CrashReport
	}
	out := SQLPublic{V: *p.V, State: *p.State, LastOK: p.LastOK, Failures: *p.Failures, SignIn: *p.SignIn, LoginSavedAt: p.LoginSavedAt, WrittenAt: *p.WrittenAt, CrashReport: crash}
	if (out.State == "on" || out.State == "backing-off") && p.Note != nil && bbsql.ValidRightsNote(*p.Note) {
		out.Note = *p.Note
	}
	if sqlFailing(out.State) {
		if p.Reason != nil && bbsql.ValidReason(*p.Reason) {
			out.Reason = *p.Reason
		}
		if p.Code != nil && bbsql.ValidCode(*p.Code) {
			out.Code = *p.Code
		}
		if p.FailedAt != nil && !p.FailedAt.IsZero() && !p.FailedAt.After(now.Add(time.Minute)) {
			t := p.FailedAt.UTC()
			out.FailedAt = &t
		}
	}
	return out, true
}

// ReadSQLStatusFacts is what `sql-status` and `status` read: the public file first, and when it is not there (an older recorder, a
// recorder not running, a stale or doubtful file) the SQL runner's own file through ReadSQLStatus, with no facts.
func ReadSQLStatusFacts(folder string, now time.Time) (SQLStatus, SQLFacts) {
	p, ok := ReadSQLPublic(folder, now)
	if !ok {
		return ReadSQLStatus(folder, now), SQLFacts{}
	}
	st := SQLStatus{Enabled: p.State == "on" || p.State == "backing-off", State: p.State, LastOK: p.LastOK, Failures: p.Failures, Reason: p.Reason, Code: p.Code, FailedAt: p.FailedAt, Note: p.Note}
	st.CrashReport = p.CrashReport
	// An elevated local reader can see a new report even while the sidecar is
	// older. Do not wire the dormant SQLPublisher or change sign-in behavior.
	if local := ReadSQLStatus(folder, now); local.CrashReport != nil {
		st.CrashReport = local.CrashReport
	}
	return st, SQLFacts{SignIn: p.SignIn, LoginSavedAt: p.LoginSavedAt}
}

// sqlPublished is what the last write said, small enough to compare without allocating. lastOK and failures are left out on
// purpose: they move on nearly every sample, and the rewrite every sqlPublicRewrite keeps them fresh enough.
type sqlPublished struct {
	state, reason, code, signIn, note string
	saved                             time.Time
	crashes                           int
	newest                            time.Time
}

// SQLPublisher keeps the public file true while the main recorder service runs. Call Tick from the same loop that publishes the
// Mongo status. Tick costs nothing between its minutes. Once a minute it does one Lstat of the sealed login (never opens it) and
// one read of the SQL runner's small status file, and it writes only when the words changed or sqlPublicRewrite has passed.
type SQLPublisher struct {
	Folder string

	// test seams; the zero value uses the real files
	lstat   func(string) (os.FileInfo, error)
	readRun func(string, time.Time) SQLStatus
	readPub func(string, time.Time) (SQLPublic, bool)
	write   func(string, SQLPublic) error

	checkedAt time.Time
	pub       sqlPublished
	pubAt     time.Time
	havePub   bool
}

// NewSQLPublisher is a publisher for the recorder folder.
func NewSQLPublisher(folder string) *SQLPublisher { return &SQLPublisher{Folder: folder} }

func (s *SQLPublisher) seams() (func(string) (os.FileInfo, error), func(string, time.Time) SQLStatus, func(string, time.Time) (SQLPublic, bool), func(string, SQLPublic) error) {
	lstat, readRun, readPub, write := s.lstat, s.readRun, s.readPub, s.write
	if lstat == nil {
		lstat = os.Lstat
	}
	if readRun == nil {
		readRun = readSQLStatus
	}
	if readPub == nil {
		readPub = ReadSQLPublic
	}
	if write == nil {
		write = writeSQLPublic
	}
	return lstat, readRun, readPub, write
}

// Tick looks at the SQL state and the saved login at most once a minute and rewrites the file only on a change or every
// sqlPublicRewrite. A failed write is silent and is tried again on the next minute.
func (s *SQLPublisher) Tick(now time.Time) {
	if !s.checkedAt.IsZero() && now.Sub(s.checkedAt) < sqlPublicEvery && !now.Before(s.checkedAt) {
		return
	}
	s.checkedAt = now
	lstat, readRun, readPub, write := s.seams()
	run := readRun(s.Folder, now)
	var saved *time.Time
	signIn := SQLSignInWindows
	if t, ok := loginSavedAtVia(lstat, s.Folder); ok {
		signIn, saved = SQLSignInSQL, &t
	} else if run.State == "off" {
		// Nothing is running and no login is saved: either the service was removed ("none") or it is set up for Windows sign-in.
		// The elevated verb that did it wrote the word; keep it, and with no word on disk fall back to whether the folder exists.
		signIn = SQLSignInNone
		if prev, ok := readPub(s.Folder, now); ok {
			if prev.SignIn != SQLSignInNone {
				signIn = SQLSignInWindows
			}
		} else if fi, err := lstat(SQLDataDir(s.Folder)); err == nil && fi.IsDir() {
			signIn = SQLSignInWindows
		}
	}
	cur := sqlPublished{state: run.State, signIn: signIn}
	if saved != nil {
		cur.saved = *saved
	}
	p := buildSQLPublic(run, signIn, saved, now)
	cur.state, cur.reason, cur.code, cur.note = p.State, p.Reason, p.Code, p.Note
	if p.CrashReport != nil {
		cur.crashes, cur.newest = p.CrashReport.Count, p.CrashReport.NewestUTC
	}
	if s.havePub && cur.same(s.pub) && now.Sub(s.pubAt) < sqlPublicRewrite && !now.Before(s.pubAt) {
		return
	}
	if write(s.Folder, p) == nil {
		s.pub, s.pubAt, s.havePub = cur, now, true
	}
}

func (a sqlPublished) same(b sqlPublished) bool {
	return a.state == b.state && a.reason == b.reason && a.code == b.code && a.signIn == b.signIn && a.note == b.note && a.saved.Equal(b.saved) && a.crashes == b.crashes && a.newest.Equal(b.newest)
}
