package server

import (
	"context"
	"encoding/json"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/stall"
)

// The recorder's own SQL state, as `unravis-blackbox sql-status --json` prints it. The SQL service signs in with its own Windows login,
// so this is the state of that login and nothing else: no saved SQL connection is involved. The words below are capped and the
// states and reasons are checked against fixed lists, because the answer comes from a program outside this one.
type bbSQLStatusDoc struct {
	OK  bool `json:"ok"`
	SQL struct {
		State     string `json:"state"`
		Say       string `json:"say"`
		ShowGrant bool   `json:"showGrant"`
		Service   string `json:"service"`
		LastOK    string `json:"lastOK"`
		Reason    string `json:"reason"`
		// Code and FailedAt are the last failure's fixed public code and its UTC time (recorder 637 and later). The code is checked
		// against bbsql's closed list and the time as a time inside a sane window; nothing else from the recorder is copied.
		Code     string `json:"code"`
		FailedAt string `json:"failedAt"`
		// SignIn and LoginSavedAt come from a recorder that reports the capability blackbox.CapSQLSignInFacts. Both are checked
		// below: the method against a fixed list, the time as a time. Neither ever holds a name.
		SignIn       string `json:"signIn"`
		LoginSavedAt string `json:"loginSavedAt"`
	} `json:"sql"`
	GrantScript string `json:"grantScript"`
}

var (
	bbSQLStates  = map[string]bool{"ok": true, "needs-grant": true, "waiting": true, "turned-off": true, "starting": true, "unknown": true}
	bbSQLSignIns = map[string]bool{"windows": true, "sql": true, "none": true}
	bbSQLReasons = map[string]bool{"connect": true, "tls": true, "login": true, "timeout": true, "query": true, "rights": true, "other": true}
)

const (
	// bbSQLFailedAtMaxAge is how old a failure time may be and still be passed on; bbSQLFailedAtSkew how far ahead of this PC's clock.
	bbSQLFailedAtMaxAge = 30 * 24 * time.Hour
	bbSQLFailedAtSkew   = time.Minute
	bbSQLStatusTimeout  = 5 * time.Second
	bbSQLStatusMaxIn    = 64 << 10
	bbSQLScriptMax      = 8 << 10
)

// fillSQL adds the recorder's SQL state to the this-PC block. It only reads. A recorder that cannot be asked, prints something that is not
// the expected shape, or names a state this build does not know leaves the fields out, so the page says nothing rather than something wrong.
func (b *blackboxHub) fillSQL(ctx context.Context, t *bbThisPC) {
	if b.deps.SQLStatus == nil || !t.Available || !t.Installed {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, bbSQLStatusTimeout)
	defer cancel()
	raw, err := b.deps.SQLStatus(ctx)
	if err != nil || len(raw) == 0 || len(raw) > bbSQLStatusMaxIn {
		return
	}
	var doc bbSQLStatusDoc
	if json.Unmarshal(raw, &doc) != nil || !doc.OK || !bbSQLStates[doc.SQL.State] {
		return
	}
	t.SQLState = doc.SQL.State
	if bbSQLReasons[doc.SQL.Reason] {
		t.SQLReason = doc.SQL.Reason
	}
	if doc.SQL.State != "ok" {
		fillSQLFailure(t, doc.SQL.Code, doc.SQL.FailedAt, time.Now())
	}
	t.SQLSay = capRunes(doc.SQL.Say, 300)
	if doc.SQL.LastOK != "" {
		if ts, err := time.Parse(time.RFC3339, doc.SQL.LastOK); err == nil {
			t.SQLLastOK = &ts
		}
	}
	b.fillSignIn(ctx, t, doc.SQL.SignIn, doc.SQL.LoginSavedAt)
	// The script is only worth showing when the recorder says so, and only for a refusal.
	if doc.SQL.State == "needs-grant" && doc.SQL.ShowGrant && doc.GrantScript != "" {
		t.SQLShowGrant = true
		t.SQLGrantScript = capRunes(doc.GrantScript, bbSQLScriptMax)
	}
}

// fillSQLFailure adds the last failure's fixed public code and its time. An unknown code is dropped, never echoed, and takes its time with it; a time that is not a
// time, is empty, is more than a minute ahead of now or is older than 30 days is dropped. Nothing is shown from these fields yet.
func fillSQLFailure(t *bbThisPC, code, failedAt string, now time.Time) {
	if !bbsql.ValidCode(code) {
		return // a time with no valid code is dropped too (R5: the coverage tool reads the pair)
	}
	t.SQLCode = code
	if failedAt == "" {
		return
	}
	ts, err := time.Parse(time.RFC3339, failedAt)
	if err != nil || ts.IsZero() || ts.After(now.Add(bbSQLFailedAtSkew)) || ts.Before(now.Add(-bbSQLFailedAtMaxAge)) {
		return
	}
	ts = ts.UTC()
	t.SQLFailedAt = &ts
}

// fillSignIn adds how the SQL service signs in. The method always comes from the recorder, and only from one that reports the capability:
// an older recorder prints no method, and its absence is not "none". A word outside the closed list is dropped. A name and a server are
// shown only for a SQL login, and only when this app's own record was written for the very login the recorder holds now (the recorder's
// loginSavedAt equals the record's, at whole seconds, in UTC); otherwise someone changed it outside this app and no name is claimed.
func (b *blackboxHub) fillSignIn(ctx context.Context, t *bbThisPC, signIn, loginSavedAt string) {
	caps := b.recorderCapabilityWords(ctx)
	t.RecorderCapabilities = caps
	t.SQLSignInFacts = blackbox.SupportsSignInFacts(caps)
	if !bbSQLSignIns[signIn] || !t.SQLSignInFacts {
		return
	}
	t.SQLSignIn = signIn
	t.SQLSignInFrom = "recorder"
	switch signIn {
	case "windows":
		t.SQLLogin = bbSQLWindowsLogin // the same for everyone; nothing is read from the record
	case "sql":
		rec := b.setup.read()
		if rec.SQLSignIn == "sql" && rec.SQLLogin != "" && sameSecond(rec.SQLLoginSavedAt, loginSavedAt) {
			t.SQLLogin, t.SQLServer, t.SQLSignInFrom = rec.SQLLogin, rec.SQLServer, "app"
		}
	}
}

// recorderCapabilityWords is what the recorder installed on this PC says it can do (its capability words), kept only where this build
// knows the word. A recorder that is stopped, cannot be reached, is read from a folder (which has no status) or reports nothing gives
// none, which the page reads as "an older recorder"; so does one that prints more than 32 words, and one whose words are all unknown.
func (b *blackboxHub) recorderCapabilityWords(ctx context.Context) []string {
	if b.deps.Store == nil {
		return nil
	}
	entry, listed := b.thisPCEntry()
	if !listed {
		return nil
	}
	src, err := b.source(entry)
	if err != nil {
		return nil
	}
	ctx, cancel := stall.With(ctx, bbProbeTimeout)
	defer cancel()
	rd, err := blackbox.ProbeSource(ctx, src, b.now)
	if err != nil || rd.Status == nil || len(rd.Status.Capabilities) > 32 {
		return nil
	}
	return blackbox.KnownCapabilityWords(rd.Status.Capabilities)
}
