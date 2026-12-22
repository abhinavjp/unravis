package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/sqlaccess"
)

// BL-1070 (GAP-53): two tools for the audit-source side of a database's rights, the twins of the Connections drawer's grant script and
// access check:
//
//   - connections_grant_script returns the text of GET /api/grant-scripts (the route the window's grant panel reads): the SQL Server grant
//     script for 2019 or 2022 with its per-check fixes, the MongoDB roles script, or the MongoDB profiler guide. A login or database name only
//     fills a placeholder; nothing is run and no server is read.
//   - connections_check_access runs POST /api/sql-connections/access (the window's "Check access") for a SAVED SQL Server connection named by
//     the caller, so the app signs in with the login it saved, inside the dashboard or the key keeper. The body sent has one field, the saved
//     id; there is no field a password could go in, and the answer is the route's fixed sentences.
//
// Neither tool takes, holds or returns a password. Both are refused on a scoped bridge and count against the Blackbox tools' limits, like the
// other saved-connection tools (blackbox_saved.go).

const (
	grantNameMax = dbhealth.GrantNameMax // the route's own cap on a login or database name, in characters
	grantPath    = "/api" + "/grant-scripts"
	accessPath   = "/api" + "/sql-connections/access"
)

// grantKindsText is the list a refused kind is answered with.
var grantKindsText = strings.Join(dbhealth.GrantKinds, ", ")

// grantFailure turns a refusal of the grant route into a fixed error. The arguments were checked before the call, so this is a guard.
func grantFailure(status int, _ []byte) error {
	if status == http.StatusBadRequest {
		return coded(CodeInvalidArguments, "kind must be one of: "+grantKindsText+"; version (sql only) 2019 or 2022; login and database at most 256 characters")
	}
	return nil
}

// accessFailure turns a refusal of the access route into a fixed error. Only the route's code word is read; nothing the server wrote is
// repeated. The route's statuses: 404 no such saved connection; 400 not checkable as saved; 403 the key keeper refused this login
// (keeper-refused); 409 a check with this connection is already running in the keeper (keeper-busy); 429 the minute's limit; 503 with a
// code for a keeper that is stopped, not verified, busy with other reads, or a build that cannot check a held login, and without one when
// the saved list could not be read.
func accessFailure(status int, body []byte) error {
	var reply struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &reply) // no code word is the plain case of each status
	switch status {
	case http.StatusNotFound:
		return coded(CodeNotFound, "No saved SQL Server connection has that name. Use connections_list with kind sql to see the saved names.")
	case http.StatusBadRequest:
		return coded(CodeInvalidArguments, "That saved connection cannot be checked as it is saved (it has no server name, or it skips the certificate check for another computer). Change it in the Unravis app.")
	case http.StatusForbidden:
		return coded(CodeBackendUnavailable, "The Unravis key keeper refused this saved login, so nothing was checked: check it in the Unravis app (Connections), then retry.")
	case http.StatusConflict:
		return coded(CodeBusy, "A check with this saved connection is already running in the Unravis key keeper. Wait for it to finish, then retry.")
	case http.StatusServiceUnavailable:
		switch reply.Code {
		case "keeper-no-access":
			return coded(CodeBackendUnavailable, "This Unravis build cannot check a saved login that the key keeper holds, so nothing was checked.")
		case "keeper-audit-busy":
			return coded(CodeBusy, "The Unravis key keeper is busy with other reads. Wait a few seconds, then retry.")
		case "keeper-stopped":
			return coded(CodeBackendUnavailable, "The Unravis Key Keeper service is not running, so the saved login cannot be used. Start the service, or ask the person who looks after this PC.")
		case "keeper-impostor":
			return coded(CodeBackendUnavailable, "The Unravis key keeper on this PC could not be verified, so the saved login was not used. Ask the person who looks after this PC.")
		}
	}
	return bbcFailure(status, nil)
}

// grantName checks a login or database name: it fills a placeholder of the script, so it is a name and never a password. It counts
// characters, as the route (internal/server/lanes.go grantScripts) and the input schema's maxLength do.
func grantName(field, s string) error {
	if utf8.RuneCountInString(s) > grantNameMax || !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return coded(CodeInvalidArguments, field+" must be a name of at most 256 characters with no control characters")
	}
	return nil
}

// GrantScriptAnswer is what connections_grant_script returns: the route's answer, every field always present.
type GrantScriptAnswer struct {
	Kind    string                       `json:"kind"`
	Version string                       `json:"version"`
	Script  string                       `json:"script"`
	Checks  map[string]dbhealth.GrantFix `json:"checks"`
	Guide   *dbhealth.ProfilerGuide      `json:"guide"`
	Note    string                       `json:"note"`
}

func (b *Bridge) connectionsGrantScript(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind     string `json:"kind"`
		Version  string `json:"version"`
		Login    string `json:"login"`
		Database string `json:"database"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if !slices.Contains(dbhealth.GrantKinds, args.Kind) {
		return nil, coded(CodeInvalidArguments, "kind must be one of: "+grantKindsText)
	}
	q := url.Values{"kind": {args.Kind}}
	switch {
	case args.Kind == dbhealth.GrantKindSQL:
		era := dbhealth.Era2022 // the window's own default
		if args.Version != "" {
			var ok bool
			if era, ok = dbhealth.ParseEra(args.Version); !ok {
				return nil, coded(CodeInvalidArguments, "version must be 2019 or 2022")
			}
		}
		q.Set("version", string(era))
	case args.Version != "":
		return nil, coded(CodeInvalidArguments, "version is for kind sql only")
	}
	if args.Kind == dbhealth.GrantKindMongoProfiler && args.Login != "" {
		return nil, coded(CodeInvalidArguments, "login is not used by kind mongo-profiler: give database only")
	}
	for _, f := range [...]struct{ field, value string }{{"login", args.Login}, {"database", args.Database}} {
		if err := grantName(f.field, f.value); err != nil {
			return nil, err
		}
		if f.value != "" {
			q.Set(f.field, f.value)
		}
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	var in struct {
		Kind    string                       `json:"kind"`
		Version string                       `json:"version"`
		Script  string                       `json:"script"`
		Checks  map[string]dbhealth.GrantFix `json:"checks"`
		Guide   *dbhealth.ProfilerGuide      `json:"guide"`
	}
	if err := b.sendWith(ctx, http.MethodGet, grantPath+"?"+q.Encode(), nil, &in, grantFailure); err != nil {
		return nil, err
	}
	if in.Checks == nil {
		in.Checks = map[string]dbhealth.GrantFix{}
	}
	return GrantScriptAnswer{
		Kind: in.Kind, Version: in.Version, Script: in.Script, Checks: in.Checks, Guide: in.Guide,
		Note: "Text for a database owner to run, exactly as the Unravis window's grant panel shows it: nothing was run and no server was read. " +
			"For sql, script is the whole grant for the version (2022 unless version says 2019) and checks names the one grant each SQL check needs; for mongo, script is the roles script for mongosh; " +
			"for mongo-profiler, guide says how to switch the profiler on and off. A login or database name only fills a placeholder (a name that is not safe stays a visible placeholder). No password is ever in a script.",
	}, nil
}

// AccessCheckAnswer is what connections_check_access returns: the route's report with the database names left out (the count stays).
type AccessCheckAnswer struct {
	Reached           bool              `json:"reached"`
	Ready             bool              `json:"ready"`
	Verdict           string            `json:"verdict"`
	Version           string            `json:"version"`
	Checks            []sqlaccess.Check `json:"checks"`
	Script            string            `json:"script"`
	WritableDatabases int               `json:"writableDatabases"`
	Note              string            `json:"note"`
}

// accessBody is the whole body sent to the access route: the saved id. There is no field for a password, a server or a login.
type accessBody struct {
	SavedID string `json:"savedId"`
}

func (b *Bridge) connectionsCheckAccess(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Connection string `json:"connection"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Connection)
	if err := bbcName(name); err != nil {
		return nil, err
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	e, err := b.bbcResolve(ctx, statuscards.KindSQL, name)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, coded(CodeNotFound, "No saved SQL Server connection has that name. Use connections_list with kind sql to see the saved names.")
	}
	payload, err := json.Marshal(accessBody{SavedID: e.id})
	if err != nil {
		return nil, coded(CodeInternal, "invalid access check request")
	}
	var rep sqlaccess.Report
	if err := b.sendWith(ctx, http.MethodPost, accessPath, payload, &rep, accessFailure); err != nil {
		return nil, err
	}
	if rep.Checks == nil {
		rep.Checks = []sqlaccess.Check{}
	}
	return AccessCheckAnswer{
		Reached: rep.Reached, Ready: rep.Ready, Verdict: rep.Verdict, Version: cleanText(rep.Version), Checks: rep.Checks, Script: rep.Script, WritableDatabases: rep.WritableDatabases,
		Note: "One read-only access check of a saved SQL Server connection, the same as Check access in the Unravis window: the app signed in with the login it saved (no password was sent here and none is returned), read its rights, and changed nothing. " +
			"verdict is ready, needs-grant, too-many-rights or unreadable. Each check says in fixed words whether a right is there (passed), missing (failed), more than needed or not readable (warning) or not tried (skipped). " +
			"script is set only when a right is missing: the grant a SQL administrator runs; Unravis never runs it. writableDatabases counts the databases the login could change data in (their names are left out).",
	}, nil
}

func grantTools() []map[string]any {
	kinds := make([]any, len(dbhealth.GrantKinds))
	for i, k := range dbhealth.GrantKinds {
		kinds[i] = k
	}
	eras := make([]any, len(dbhealth.SQLEras))
	for i, e := range dbhealth.SQLEras {
		eras[i] = string(e)
	}
	name := func(description string) map[string]any {
		return map[string]any{"type": "string", "maxLength": grantNameMax, "description": description}
	}
	common := "Never takes, holds or returns a password. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time."
	ro := map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	return []map[string]any{
		{"name": "connections_grant_script",
			"description": "Live query. Builds a script only: it asks the running Unravis app for the text and reads nothing from any database server. The grant script the Unravis window's grant panel shows for an audit source: kind sql gives the SQL Server grant (version 2022 by default, or 2019) and the one grant each SQL check needs, kind mongo the MongoDB roles script, kind mongo-profiler the guide to switch the MongoDB profiler on and off. " +
				"Text for a database owner to run: nothing is run. A login or database name only fills a placeholder. Answer: kind, version (sql), script, checks {checkId: {permission, script}} (sql), guide {title, why, cost, steps[], check, switchOn, switchOff} (mongo-profiler, else null), note. " +
				`Example: {"kind":"sql","version":"2022","login":"unravis_ro","database":"AuditDb"}. ` + common,
			"inputSchema": object(map[string]any{
				"kind":     map[string]any{"type": "string", "enum": kinds, "description": "Which script: sql (SQL Server grant), mongo (MongoDB roles) or mongo-profiler (MongoDB profiler guide)"},
				"version":  map[string]any{"type": "string", "enum": eras, "description": "sql only: the SQL Server version the grant is written for, 2019 (or earlier) or 2022 (or later); default 2022, as the window"},
				"login":    name("sql and mongo: the login or user name the script grants to; leave out for a visible placeholder. A name, never a password"),
				"database": name("The audit database the script names; leave out for a visible placeholder"),
			}, "kind"),
			"annotations": ro},
		{"name": "connections_check_access",
			"description": "Live query. The access check of a SAVED SQL Server connection, the same as Check access in the Unravis window: the app signs in with the login it saved for that connection, reads which rights the login has and which it is missing, and changes nothing. " +
				"Name the connection (from connections_list with kind sql); do not send a password, server or login. Answer: reached, ready, verdict (ready, needs-grant, too-many-rights, unreadable), version, checks[] {id, state (passed, failed, warning, skipped), label, detail} in fixed words, script (the grant to run, only when a right is missing), writableDatabases, note. " +
				`Example: {"connection":"Prod SQL"}. ` + common,
			"inputSchema": object(map[string]any{
				"connection": map[string]any{"type": "string", "minLength": 1, "maxLength": bbcNameMax, "description": "The name of a saved SQL Server connection, from connections_list with kind sql. Never a password"},
			}, "connection"),
			"annotations": ro},
	}
}
