package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/sqlaccess"
)

// BBCK-8 and BBRS-3: four Blackbox tools that work with the connections the Unravis app has already saved, without ever taking, holding or
// returning a password:
//
//   - blackbox_check_connection runs the read-only check of one database (SQL Server, Redis or MongoDB) for a saved connection NAMED by the
//     caller, or for the recorder on this PC. The app's own store supplies the saved sign-in inside the dashboard; no password is in the
//     arguments, the request or the answer. The route it calls (check-saved) has no field a password could go in.
//   - connections_list lists the saved connections by kind, name, host, port and user. Nothing else of a saved connection is read.
//   - connections_forget PLANS the forgetting of one saved connection and removes nothing: the saved connections are the person's own
//     credentials, and forgetting one stays in the app window (BBM-1), the same as blackbox_set_record.
//   - connections_get_grant_script (BL-1070) returns the read-only grant script of the Connections drawer, from the same dbhealth functions
//     the screen's route (/api/grant-scripts) calls. It needs no network and takes no password.
//   - connections_check_access (BL-1070) runs the drawer's access check with a saved SQL Server login: only the saved id is sent, and the
//     app supplies the password it holds.
//   - blackbox_get_fix_script returns the step list and the script of a card's fix, from the Go source the window's help is checked against.
//     The script holds placeholders and prompts only. It needs no network.
//
// Saving a connection takes a password, so there is no tool for it: the command line says so and points to the window. All of them go through
// the Blackbox tools' own limits (one call at a time, six a minute, refused on a scoped bridge) and through an allow-list of five routes.

const (
	bbcMaxConnections = 100 // saved connections returned per kind
	bbcNameMax        = 120 // runes of a saved name the tools accept
	bbcScriptNameMax  = 256 // bytes of a login or database name of a grant script, the screen route's limit
)

// The kinds of connections_get_grant_script: the two the Connections drawer offers a grant script for.
var bbcGrantKinds = []string{statuscards.KindSQL, statuscards.KindMongo}

const (
	bbcMaxWritableNames = 10
	bbcMaxAccessChecks  = 20
	bbcScriptMax        = 16 << 10
)

type bbcOp int

const (
	bbcListSQL bbcOp = iota + 1
	bbcListRedis
	bbcListMongo
	bbcCheckSaved
	bbcAccessSQL
)

// bbcOps is the whole allow-list of these tools. The paths are written in two parts, like bbPath: internal/clicore/cmdtree scans this package
// for whole "/api/..." literals. The three list routes answer with no password (their structs hold only a flag that one is saved).
var bbcOps = map[bbcOp]struct{ method, path string }{
	bbcListSQL:    {http.MethodGet, "/api" + "/sql-connections"},
	bbcListRedis:  {http.MethodGet, "/api" + "/redis-connections"},
	bbcListMongo:  {http.MethodGet, "/api" + "/connections/recent"},
	bbcCheckSaved: {http.MethodPost, "/api" + "/blackbox/check-saved"},
	bbcAccessSQL:  {http.MethodPost, "/api" + "/sql-connections/access"},
}

var bbcListOf = map[string]bbcOp{statuscards.KindSQL: bbcListSQL, statuscards.KindRedis: bbcListRedis, statuscards.KindMongo: bbcListMongo}

// bbcUnreadable is the answer when a store of saved connections cannot be read (locked key keeper, damaged file). The text is ours and fixed.
var bbcUnreadable = coded(CodeBackendUnavailable, "The saved connections could not be read just now. If the Unravis key keeper is locked, unlock it in the app, then retry.")

// bbcFailure turns the failure of these routes into fixed errors. Nothing the server wrote is repeated.
func bbcFailure(status int, _ []byte) error {
	switch status {
	case http.StatusServiceUnavailable:
		return bbcUnreadable
	case http.StatusTooManyRequests:
		return coded(CodeBusy, "Too many connection checks in the last minute. Wait a moment and retry.")
	case http.StatusBadRequest:
		return coded(CodeInvalidArguments, "That connection cannot be checked. Use a saved connection name from connections_list.")
	}
	return nil
}

// bbcAccessFailure is the failure of the access check route. Nothing the server wrote is repeated.
func bbcAccessFailure(status int, body []byte) error {
	switch status {
	case http.StatusNotFound:
		return coded(CodeNotFound, "That saved connection is no longer there. Use connections_list to see the saved names.")
	case http.StatusBadRequest:
		var refused struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(body, &refused) == nil && refused.Code == bbsql.CodeTrustNotThisPC {
			return coded(CodeInvalidArguments, "That saved connection has \"Trust server certificate\" on for a server that is not this PC, so it is not checked. In the Unravis app, edit the connection, turn that off, and install the server's certificate (or the authority that issued it) on this PC.")
		}
		return coded(CodeInvalidArguments, "That saved connection cannot be checked as it is saved (for example it trusts the certificate of a server on another PC). Open it in the Unravis app and test it there.")
	}
	return bbcFailure(status, body)
}

// bbcSend is the one way these tools reach the dashboard. The caller holds the limiter slot and has passed the scope check.
func (b *Bridge) bbcSend(ctx context.Context, op bbcOp, input, out any) error {
	spec, ok := bbcOps[op]
	if !ok {
		return coded(CodeInternal, "Blackbox operation is not allowed")
	}
	var payload []byte
	if input != nil {
		var err error
		if payload, err = json.Marshal(input); err != nil {
			return coded(CodeInternal, "invalid Blackbox request")
		}
	}
	failure := bbcFailure
	if op == bbcAccessSQL {
		failure = bbcAccessFailure
	}
	return b.sendWith(ctx, spec.method, spec.path, payload, out, failure)
}

// ---- what the tools return: MCP-owned structs, the allow-list ----

// BlackboxConnection is one saved connection, by name. It has no id, no password, no flag about one and no connection string.
type BlackboxConnection struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"`
}

// bbcRow is the union of what the three list routes answer, cut to what the tools read. The Mongo uri is read for its host and port only.
type bbcRow struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Server   string `json:"server"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	URI      string `json:"uri"`
}

// bbcEntry is a saved connection with the id the dashboard knows it by. The id is used for one check and never returned.
type bbcEntry struct {
	BlackboxConnection
	id string
}

// bbcCheckBody is what is sent to the check-saved route: a kind and a saved id, or this PC. There is no field for anything else.
type bbcCheckBody struct {
	Kind    string `json:"kind"`
	SavedID string `json:"savedId,omitempty"`
	ThisPC  bool   `json:"thisPc,omitempty"`
}

// bbcAccessBody is what is sent to the access check route: the id of a saved connection and nothing else.
type bbcAccessBody struct {
	SavedID string `json:"savedId"`
}

// BlackboxAccessCheck is one line of the access check. state is passed, failed, warning or skipped; label and detail are fixed sentences.
type BlackboxAccessCheck struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type bbcNextStep struct {
	Label  string `json:"label"`
	Action string `json:"action"`
}

// bbcCheckIn is the answer of the check: fixed sentences and a closed list of reason codes (internal/dbcheck).
type bbcCheckIn struct {
	OK         bool        `json:"ok"`
	Kind       string      `json:"kind"`
	ReasonCode string      `json:"reasonCode"`
	Plain      string      `json:"plain"`
	NextStep   bbcNextStep `json:"nextStep"`
	Version    string      `json:"version"`
	TookMs     int64       `json:"tookMs"`
}

// bbcMongoHost reads the host and port of a MongoDB connection string and nothing else: the user, the password, the options and the
// database are dropped. It parses by hand because a seed list (host1:27017,host2:27017) is not a URL; the first host is the one named.
func bbcMongoHost(uri string) (string, int) {
	s := uri
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, ","); i >= 0 {
		s = s[:i]
	}
	host, port := s, 0
	if h, p, err := net.SplitHostPort(s); err == nil {
		host = h
		port, _ = strconv.Atoi(p)
	}
	return host, port
}

// bbcEntryOf builds the entry of one row. A saved connection with no name is called by its host, so it can still be named in a call.
func bbcEntryOf(kind string, r bbcRow) bbcEntry {
	c := BlackboxConnection{Kind: kind, Port: r.Port, User: cleanText(r.Username)}
	switch kind {
	case statuscards.KindMongo:
		var host string
		host, c.Port = bbcMongoHost(r.URI)
		c.Host = cleanText(host)
	case statuscards.KindSQL:
		c.Host = cleanText(r.Host)
		if c.Host == "" {
			c.Host = cleanText(r.Server)
		}
	default:
		c.Host = cleanText(r.Host)
	}
	if c.Port < 0 || c.Port > 65535 {
		c.Port = 0
	}
	c.Name = cleanText(r.Label)
	if c.Name == "" {
		c.Name = c.Host
	}
	return bbcEntry{BlackboxConnection: c, id: r.ID}
}

// bbcLoad reads the saved connections of the kinds asked for. A store that cannot be read is reported in unreadable (and the others still
// answer); an error that is not about the store (the app is not running, locked) stops the call.
func (b *Bridge) bbcLoad(ctx context.Context, kinds []string) (entries []bbcEntry, unreadable []string, err error) {
	for _, kind := range kinds {
		var rows []bbcRow
		if err := b.bbcSend(ctx, bbcListOf[kind], nil, &rows); err != nil {
			if err == bbcUnreadable {
				unreadable = append(unreadable, kind)
				continue
			}
			return nil, nil, err
		}
		for _, r := range capSlice(rows, bbcMaxConnections) {
			entries = append(entries, bbcEntryOf(kind, r))
		}
	}
	return entries, unreadable, nil
}

// bbcResolve finds the one saved connection of a kind that has the name. The error texts are fixed: the name is never repeated.
func (b *Bridge) bbcResolve(ctx context.Context, kind, name string) (*bbcEntry, error) {
	entries, unreadable, err := b.bbcLoad(ctx, []string{kind})
	if err != nil {
		return nil, err
	}
	if len(unreadable) > 0 {
		return nil, bbcUnreadable
	}
	var found *bbcEntry
	for i := range entries {
		if !strings.EqualFold(entries[i].Name, name) {
			continue
		}
		if found != nil {
			return nil, coded(CodeInvalidArguments, "More than one saved connection of that kind has that name. Rename one of them in the Unravis app, then retry.")
		}
		found = &entries[i]
	}
	return found, nil
}

// ---- tool input ----

func bbcKind(kind string) error {
	if !slices.Contains(statuscards.Kinds, kind) {
		return coded(CodeInvalidArguments, "kind must be one of: "+strings.Join(statuscards.Kinds, ", "))
	}
	return nil
}

// bbcName checks a saved name before anything is sent. The text of the error never repeats it.
func bbcName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > bbcNameMax || !utf8.ValidString(name) || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return coded(CodeInvalidArguments, "connection must be the name of a saved connection from connections_list: 1 to 120 characters, no control characters. Never a password.")
	}
	return nil
}

// ---- the tools ----

func (b *Bridge) blackboxCheckConnection(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind       string  `json:"kind"`
		Connection *string `json:"connection"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if err := bbcKind(args.Kind); err != nil {
		return nil, err
	}
	var name string
	switch {
	case args.Connection != nil:
		name = strings.TrimSpace(*args.Connection)
		if err := bbcName(name); err != nil {
			return nil, err
		}
	case args.Kind == statuscards.KindRedis:
		return nil, coded(CodeInvalidArguments, "Redis is checked with a saved connection: give connection, a saved Redis name from connections_list. The recorder's own Redis sign-in is checked in the Unravis app.")
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	body, target := bbcCheckBody{Kind: args.Kind, ThisPC: true}, "this-pc"
	if name != "" {
		e, err := b.bbcResolve(ctx, args.Kind, name)
		if err != nil {
			return nil, err
		}
		if e == nil {
			return nil, coded(CodeNotFound, "No saved connection of that kind has that name. Use connections_list to see the saved names.")
		}
		body, target = bbcCheckBody{Kind: args.Kind, SavedID: e.id}, "saved"
	}
	var in bbcCheckIn
	if err := b.bbcSend(ctx, bbcCheckSaved, body, &in); err != nil {
		return nil, err
	}
	return map[string]any{
		"kind": args.Kind, "target": target, "ok": in.OK, "reasonCode": cleanText(in.ReasonCode), "plain": cleanText(in.Plain),
		"nextStep": bbcNextStep{Label: cleanText(in.NextStep.Label), Action: cleanText(in.NextStep.Action)}, "version": cleanText(in.Version), "tookMs": in.TookMs,
		"note": "One read-only check: it signs in and asks for the version and, for SQL Server and MongoDB, the databases the sign-in can see. Nothing is written. target is this-pc (the recorder on this PC, with its own login) or saved (a saved connection, signed in with the password the Unravis app holds for it: no password was sent here and none is returned). plain and nextStep are fixed sentences; reasonCode is one of a closed list.",
	}, nil
}

func (b *Bridge) connectionsList(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind string `json:"kind"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	kinds := statuscards.Kinds
	if args.Kind != "" {
		if err := bbcKind(args.Kind); err != nil {
			return nil, err
		}
		kinds = []string{args.Kind}
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	entries, unreadable, err := b.bbcLoad(ctx, kinds)
	if err != nil {
		return nil, err
	}
	list := make([]BlackboxConnection, 0, len(entries))
	for _, e := range entries {
		list = append(list, e.BlackboxConnection)
	}
	if unreadable == nil {
		unreadable = []string{}
	}
	return map[string]any{
		"connections": list, "unreadable": unreadable,
		"note": "The connections the Unravis app has saved, by kind, name, host, port and user. Passwords, connection strings and ids are never returned. Use a name with blackbox_check_connection. Saving or changing a connection takes a password, so it is done in the Unravis app, never by a tool. unreadable lists the kinds whose saved file could not be read (a locked key keeper, for one).",
	}, nil
}

func (b *Bridge) connectionsForget(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind       string `json:"kind"`
		Connection string `json:"connection"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Connection)
	err := bbcKind(args.Kind)
	if err == nil {
		err = bbcName(name)
	}
	if err != nil {
		return nil, err
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	e, err := b.bbcResolve(ctx, args.Kind, name)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"kind": args.Kind, "found": e != nil, "applied": false,
		"note": "Nothing was removed: this only says whether a saved connection of that kind has that name. Forgetting a saved connection is done in the Unravis app (the saved connections list of the Blackbox page), not by a tool, because it removes a stored sign-in.",
	}, nil
}

func (b *Bridge) blackboxGetFixScript(_ context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind  string `json:"kind"`
		Why   string `json:"why"`
		Login string `json:"login"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if err := bbcKind(args.Kind); err != nil {
		return nil, err
	}
	fix, err := statuscards.FixForLogin(args.Kind, args.Why, args.Login)
	if errors.Is(err, statuscards.ErrBadLogin) {
		return nil, coded(CodeInvalidArguments, "login is for the SQL Server grant only, and must be 1 to 128 printable characters with no semicolon and no -- , /* or */")
	}
	if err != nil {
		return nil, coded(CodeInvalidArguments, "why is for SQL Server only, and is grant or stopped")
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	release()
	return map[string]any{
		"kind": fix.Kind, "why": fix.Why, "steps": fix.Steps, "script": fix.Script,
		"note": "Text for a person to run, and only that: nothing was run and nothing was read from any server. The script is safe to run twice. It holds a placeholder or a prompt where a password goes, never a password: replace the placeholder with a password of your own, or type it when the tool asks.",
	}, nil
}

func (b *Bridge) connectionsGetGrantScript(_ context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Kind       string  `json:"kind"`
		SQLVersion *string `json:"sqlVersion"`
		Login      string  `json:"login"`
		Database   string  `json:"database"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if !slices.Contains(bbcGrantKinds, args.Kind) {
		return nil, coded(CodeInvalidArguments, "kind must be one of: "+strings.Join(bbcGrantKinds, ", "))
	}
	if len(args.Login) > bbcScriptNameMax || len(args.Database) > bbcScriptNameMax {
		return nil, coded(CodeInvalidArguments, "login and database may each be at most 256 bytes")
	}
	version, script := "", ""
	if args.Kind == statuscards.KindSQL {
		era, ok := dbhealth.Era2022, true // the screen's default
		if args.SQLVersion != nil {
			era, ok = dbhealth.ParseEra(*args.SQLVersion)
		}
		if !ok {
			return nil, coded(CodeInvalidArguments, "sqlVersion must be 2019 or 2022")
		}
		version, script = string(era), dbhealth.SQLGrantScript(era, args.Login, args.Database)
	} else {
		if args.SQLVersion != nil {
			return nil, coded(CodeInvalidArguments, "sqlVersion is for SQL Server only")
		}
		script = dbhealth.MongoGrantScript(args.Login, args.Database)
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	release()
	return map[string]any{
		"kind": args.Kind, "sqlVersion": version, "script": script,
		"note": "The text the Connections drawer of the Unravis app shows, for a database administrator to run: nothing was run and no server was read. It holds no password. A login or database name that is left out, or cannot be written safely, is a placeholder to replace in the script.",
	}, nil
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
		return nil, coded(CodeNotFound, "No saved SQL Server connection has that name. Use connections_list to see the saved names.")
	}
	var in sqlaccess.Report
	if err := b.bbcSend(ctx, bbcAccessSQL, bbcAccessBody{SavedID: e.id}, &in); err != nil {
		return nil, err
	}
	checks := []BlackboxAccessCheck{}
	for _, c := range capSlice(in.Checks, bbcMaxAccessChecks) {
		checks = append(checks, BlackboxAccessCheck{ID: cleanText(c.ID), State: cleanText(c.State), Label: cleanText(c.Label), Detail: cleanText(c.Detail)})
	}
	writable := []string{}
	for _, n := range capSlice(in.WritableNames, bbcMaxWritableNames) {
		writable = append(writable, cleanText(n))
	}
	// The script keeps its line breaks: cleanText would fold it into its first comment line.
	script := in.Script
	if len(script) > bbcScriptMax {
		return nil, coded(CodeInternal, "The access check answered with a script that is too long to return.")
	}
	return map[string]any{
		"ready": in.Ready, "verdict": cleanText(in.Verdict), "reached": in.Reached, "version": cleanText(in.Version), "checks": checks,
		"writableDatabases": in.WritableDatabases, "writableNames": writable, "script": script,
		"note": "The access check of the Unravis app with a saved SQL Server connection: it signs in with the login the app holds for it (no password was sent here and none is returned), reads the login's rights and the activity views, and changes nothing. verdict is ready, needs-grant, too-many-rights or unreadable. script is empty unless a right is missing; it grants what the Blackbox needs and a person runs it.",
	}, nil
}

// ---- catalog ----

func connectionTools() []map[string]any {
	kindEnum := make([]any, len(statuscards.Kinds))
	for i, k := range statuscards.Kinds {
		kindEnum[i] = k
	}
	kind := func(description string) map[string]any {
		return map[string]any{"type": "string", "enum": kindEnum, "description": description}
	}
	name := func(description string) map[string]any {
		return map[string]any{"type": "string", "minLength": 1, "maxLength": bbcNameMax, "description": description}
	}
	doctorIDs := blackbox.DoctorCheckIDs()
	doctorIDEnum := make([]any, len(doctorIDs))
	for i, id := range doctorIDs {
		doctorIDEnum[i] = id
	}
	common := "Never takes, holds or returns a password. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time."
	defs := []struct {
		name, description string
		schema            map[string]any
	}{
		{"blackbox_check_connection", "Live query. One read-only check of a database for the Blackbox: can Unravis sign in and read it, and if not, the plain reason and the next step. Name a saved connection (connection, from connections_list), or leave it out for SQL Server and MongoDB to check the recorder on this PC with its own login. Redis needs a saved connection. The saved sign-in stays inside the Unravis app: do not send a password, address or connection string. Sends read commands only. " + common,
			object(map[string]any{"kind": kind("Which database"), "connection": name("The name of a saved connection of that kind, from connections_list; leave out to check the recorder on this PC (not for Redis)")}, "kind")},
		{"blackbox_get_fix_script", "Live query. The step list and the script that fix a database card of the Blackbox Open status (blackbox_get_status names the command that prints it). Text for a person to run: it is safe to run twice and holds placeholders only, never a password. Nothing is run and no server is read. " + common,
			object(map[string]any{"kind": kind("Which database"), "why": map[string]any{"type": "string", "enum": []any{statuscards.WhyGrant, statuscards.WhyStopped}, "description": "SQL Server only: grant (default) lets the recorder's login read; stopped starts the recorder's SQL service"},
				"login": map[string]any{"type": "string", "minLength": 1, "maxLength": 128, "description": "SQL Server grant only: the SQL login the recorder signs in with (the sqlLogin of the this-PC block when sqlSignIn is sql). The script then grants the read rights to that login, written as a bracketed identifier, and creates nothing. Leave out for the recorder's own Windows login. 1 to 128 UTF-16 units (SQL Server's sysname; a character outside the Basic Multilingual Plane counts twice, so a name under maxLength, which counts characters, can still be refused), every character printable, no leading space, no semicolon and no -- , /* or */"}}, "kind")},
		{"blackbox_doctor", "Live query. Checks every dependency of the Blackbox recorder on the machine the app runs on (the service, its settings, the recording folder, disk space, SQL, MongoDB and Redis) and names the reason and the fix steps for each problem. Optionally pass only (list of up to 12 check ids) to re-check a subset (sets partial true and echoes only). When a plan item has needsPort, an uncounted read fetches sqlPort {found, candidates[] {port, source, listening, dynamic}} with no instance names and no server say text. A full run (no only) also returns collections[]: one entry per recorded collection (class, group, state, reason, say, fix) with the commands a person copies to recover it, and action when the app's own approval fix does the same. Read-only: it fixes nothing and changes nothing, and nothing in this tool can run a fix. Account names and other machine details are not included; run unravis-blackbox doctor on the PC for them. Answer: supported, verdict (healthy, degraded, failing or unknown), partial and only (when re-checking a subset), checks[] {id, state, reason, say, fix[], answer}, plan[] {action, title, consent, checks[], needsPort, manual[]} (the fixes the Unravis app could run for you after you approve the Windows prompt, read-only here), sqlPort (optional, only when a plan item needs a port), text. answer carries the one shared internal/blackbox/state word (observed, no_incident, no_data, disabled, service_unavailable, insufficient_permissions, recorded_not_exposed or stale_or_failed) and its evidence when this check's own state and reason map to a data state; it is left out for a healthy check and for a reason the mapping does not know. supported false means the recorder on this PC is too old to run the doctor. Example: {}. " + common,
			object(map[string]any{"only": map[string]any{"type": "array", "description": "Optional subset of doctor check ids to re-check (at most 12, unique).", "items": map[string]any{"type": "string", "enum": doctorIDEnum}, "maxItems": 12, "uniqueItems": true}})},
		{"connections_list", "Live query. The connections the Unravis app has saved, by kind, name, host, port and user. Passwords, connection strings and ids are never returned. " + common,
			object(map[string]any{"kind": kind("One kind; leave out for all three")})},
		{"connections_forget", "Live query. PLAN ONLY: says whether a saved connection of that kind has that name, and removes nothing. Forgetting a saved connection is done in the Unravis app. " + common,
			object(map[string]any{"kind": kind("Which database"), "connection": name("The name of a saved connection, from connections_list")}, "kind", "connection")},
		{"connections_get_grant_script", "Live query. The read-only grant script the Connections drawer of the Unravis app shows for SQL Server (kind sql) or MongoDB (kind mongo): text for a database administrator to run, never run by Unravis. This is the sign-in Unravis itself reads with; blackbox_get_fix_script is the different script for the Blackbox recorder's login. No server is read. " + common,
			object(map[string]any{
				"kind":       map[string]any{"type": "string", "enum": []any{statuscards.KindSQL, statuscards.KindMongo}, "description": "sql (SQL Server) or mongo (MongoDB)"},
				"sqlVersion": map[string]any{"type": "string", "enum": []any{string(dbhealth.Era2019), string(dbhealth.Era2022)}, "description": "SQL Server only: 2022 (default, 2022 or later) or 2019 (2019 or earlier)"},
				"login":      map[string]any{"type": "string", "maxLength": bbcScriptNameMax, "description": "The login name the script grants to; a placeholder when left out"},
				"database":   map[string]any{"type": "string", "maxLength": bbcScriptNameMax, "description": "The application (SQL Server) or audit (MongoDB) database; a placeholder or default when left out"},
			}, "kind")},
		{"connections_check_access", "Live query. The access check of the Connections drawer for a saved SQL Server connection (by name, from connections_list): can this login be used to read the server, does it hold no more rights than needed, which databases can it change, and the grant to run for a missing right. It signs in with the password the Unravis app holds: do not send a password. Sends read statements only and changes nothing. " + common,
			object(map[string]any{"connection": name("The name of a saved SQL Server connection, from connections_list")}, "connection")},
	}
	out := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]any{"name": d.name, "description": d.description, "inputSchema": d.schema, "annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}})
	}
	return out
}
