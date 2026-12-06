package server

import (
	"context"
	"encoding/json"
	"time"

	"api-audit-explorer/internal/bbsql"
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
		Code      string `json:"code"`
		FailedAt  string `json:"failedAt"`
	} `json:"sql"`
	GrantScript string `json:"grantScript"`
}

var (
	bbSQLStates  = map[string]bool{"ok": true, "needs-grant": true, "waiting": true, "turned-off": true, "starting": true, "unknown": true}
	bbSQLReasons = map[string]bool{"connect": true, "tls": true, "login": true, "timeout": true, "query": true, "rights": true, "other": true}
)

const (
	bbSQLStatusTimeout = 5 * time.Second
	bbSQLStatusMaxIn   = 64 << 10
	bbSQLScriptMax     = 8 << 10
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
	// The public code of the last failure (R5: too-many-rights is a verdict the coverage tool shows). Only a code on the fixed list passes;
	// anything else, and a time without a code, is dropped.
	if bbsql.ValidCode(doc.SQL.Code) {
		t.SQLCode = doc.SQL.Code
		if ts, err := time.Parse(time.RFC3339, doc.SQL.FailedAt); err == nil {
			ts = ts.UTC()
			t.SQLFailedAt = &ts
		}
	}
	t.SQLSay = capRunes(doc.SQL.Say, 300)
	if doc.SQL.LastOK != "" {
		if ts, err := time.Parse(time.RFC3339, doc.SQL.LastOK); err == nil {
			t.SQLLastOK = &ts
		}
	}
	// The script is only worth showing when the recorder says so, and only for a refusal.
	if doc.SQL.State == "needs-grant" && doc.SQL.ShowGrant && doc.GrantScript != "" {
		t.SQLShowGrant = true
		t.SQLGrantScript = capRunes(doc.GrantScript, bbSQLScriptMax)
	}
}
