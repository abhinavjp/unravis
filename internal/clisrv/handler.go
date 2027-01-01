// Package clisrv is the owner side of the command line (spec 05-cli, 3.5): the routes /cli/v1/* that the dashboard process serves on the
// ag pipe. A call names an operation; the capability matrix (internal/clicap) decides, by deny by default, whether the command line of a
// person may run it; the operation runs through a Backend (today the same tool code as the MCP bridge, in this process).
//
// Who is calling is decided by the connection and nothing else. The pipe admits only the same Windows user in the same session with an
// Unravis image (internal/pipesec), and internal/pipesrv lets the thin command line image through to this handler. There is no token
// and no proof exchange (BL-318, option B: the locator carries none). The principal of every call here is the human command line;
// nothing in a request can name another (a "principal" field is an unknown field and is refused).
package clisrv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/clicap"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/mcp"
)

// blackboxTools maps the Blackbox operations to the MCP tool each one runs on the owner's bridge: the three reads, and (BBCK-7) the catalog, what an
// area records and the plan of a change. They have no tool column in the capability matrix, so the handler dispatches them by name.
var blackboxTools = map[string]string{
	"blackbox.status": "blackbox_get_status",
	"blackbox.series": "blackbox_get_series",
	"blackbox.events": "blackbox_get_events",
	// blackbox.facts: the latest server facts of one Blackbox in a window and what changed between the readings (GAP-17).
	"blackbox.facts": "blackbox_get_facts",
	// blackbox.suspects: the recording lined up by time and key, each suspect named, ruled out or not tellable (BL-1178).
	"blackbox.suspects": "blackbox_get_suspects",
	// blackbox.iisroutes: the recorded per-route counts of the IIS request logs, ranked (BL-800).
	"blackbox.iisroutes": "blackbox_get_iis_routes",
	// blackbox.happened: the words of the What happened and Latest compared views (BL-1067).
	"blackbox.happened": "blackbox_get_happened",
	// blackbox.history: what saved Blackboxes recorded in a UTC range, with the closed status words (BL-1211).
	"blackbox.history": "blackbox_get_history",
	// blackbox.hostreading: what the screen's host card says for an incident and a reference window (BL-610).
	"blackbox.hostreading": "blackbox_get_host_reading",
	// blackbox.diagnostics: why one recorder runs late, in the words of the Diagnostics screen (GAP-23).
	"blackbox.diagnostics": "blackbox_get_diagnostics",
	// blackbox.coverage: what each Blackbox has recorded, by data type, with stale flags (RC R7).
	"blackbox.coverage": "blackbox_get_coverage",
	// blackbox.doctor: read-only check of every dependency of the Blackbox recorder on this PC.
	"blackbox.doctor": "blackbox_doctor",
	// blackbox.captures: the saved results of the on-demand captures on this PC (BL-823, BL-824). Reading only.
	"blackbox.captures": "blackbox_get_captures",
	// BBCK-7: the catalog, what an area records, and the plan of a change (blackbox_set_record writes nothing: BBM-1).
	"blackbox.items":       "blackbox_list_items",
	"blackbox.record.get":  "blackbox_get_record",
	"blackbox.record.plan": "blackbox_set_record",
	// FID-22: which drives the Disk space card watches, and the plan of a choice (blackbox_plan_disks writes nothing: BBM-1).
	"blackbox.disks.get":  "blackbox_get_disks",
	"blackbox.disks.plan": "blackbox_plan_disks",
	// BBCK-8: the fix script of a card (text only), the read-only check of a saved connection (no password is sent: the app holds it), the
	// saved connections by name, and the plan of forgetting one (the window keeps the delete). connections.save has no tool: it is a refusal.
	"blackbox.fixscript":      "blackbox_get_fix_script",
	"blackbox.check.saved":    "blackbox_check_connection",
	"connections.list":        "connections_list",
	"connections.forget.plan": "connections_forget",
	// BL-1070 (GAP-53): the grant panel's text (GET /api/grant-scripts) and the access check of a saved SQL Server connection
	// (POST /api/sql-connections/access with the saved id only: the app signs in with the login it saved). No password goes either way.
	"connections.grantscript": "connections_grant_script",
	"connections.access":      "connections_check_access",
}

// serversTools maps the three read-only Servers operations (BL-952) to the MCP tool each one runs on the owner's bridge, the same way.
// The tool asks the dashboard's own /api/servers routes, so the saved-folder and host-key checks and the audit record are the Servers
// screen's. Nothing is pulled, downloaded or written.
var serversTools = map[string]string{
	"servers.list":   "servers_list",
	"servers.browse": "servers_browse",
	"servers.plan":   "servers_plan",
	// BL-1073, read part: the recorder settings history of a saved server.
	"servers.config.history": "servers_config_history",
	// GAP-37 (BL-834): the Test button of a saved server and the check of the Servers audit log chain run one tool; the verb names the check.
	"servers.test":         "servers_check",
	"servers.audit.verify": "servers_check",
}

// updateTools maps the two update reads (GAP-56) to the one MCP tool they run on the owner's bridge. The tool asks the dashboard's own
// GET /api/update/status and POST /api/update-check. Nothing is downloaded, installed or changed.
var updateTools = map[string]string{"update.status": "update_status", "update.check": "update_status", "update.history": "update_status",
	// BL-AUD-061: the MongoDB version memory list (GET /api/mongo-versions, read only). Its accept is not a tool: see mongoVersionsAccept.
	"sources.mongoversions": "audit_get_mongo_versions"}

// sourcesTools maps the two source-detail operations (GAP-12, BL-951) to the one MCP tool they run on the owner's bridge. The tool asks the
// dashboard's own /api/sources/{id}/stats, /fields, /schema and /coverage routes, so the checks, the broad-scan refusal and the limits are the
// screen's. Nothing is changed.
var sourcesTools = map[string]string{
	"sources.show":     "audit_get_source_coverage",
	"sources.coverage": "audit_get_source_coverage",
}

// patternsTools maps the Patterns operation (GAP-03, BL-1075) to the MCP tool it runs on the owner's bridge. The tool asks the dashboard's own
// POST /api/patterns, so the rules are the screen's (audit.RunPatterns). Nothing is changed.
var patternsTools = map[string]string{
	"audit.patterns": "audit_get_patterns",
	// GAP-19, GAP-20, GAP-21 (BL-951, BL-1057, BL-1058): the day and hour views, the operation table and the stall minutes run the same way.
	"audit.daily":         "audit_get_daily",
	"audit.hourgrid":      "audit_get_hourgrid",
	"audit.endpointdaily": "audit_get_endpoint_daily",
	"audit.operations":    "audit_get_operations",
	"audit.stallminutes":  "audit_get_stall_minutes",
}

// rollupDeadlineOps are the reads that scan many rows (the daily, hour and endpoint views, the stall minutes): they get the five minutes the
// dashboard routes allow, not the 90 seconds of the other owner reads.
var rollupDeadlineOps = map[string]bool{"audit.daily": true, "audit.hourgrid": true, "audit.endpointdaily": true, "audit.stallminutes": true}

// caseReadTools maps the case-reading operations of the Investigation timeline (GAP-07 and GAP-11, BL-612, BL-953) to the MCP tool each one
// runs on the owner's bridge. The tool posts to the dashboard's own POST /api/cases/{id}/tracing (and its siblings), so the lanes and the
// reasons are the screen's, with the screen's checks (master key lock, a case with its own key locked, an unknown id). Nothing is changed.
var caseReadTools = map[string]string{
	"cases.lanes": "cases_lanes", "cases.tracing": "cases_timeline", "cases.suspects": "cases_timeline", "cases.timeline": "cases_timeline",
	// GAP-24 and GAP-13 (BL-610): the Resource panel of a case and the host map. Both read the dashboard's own GET routes (/api/cases/{id}/resource, /api/hosts).
	"cases.resource": "cases_resource", "hosts.list": "hosts_list", "sources.scan": "discover_scan",
	"cases.health": "cases_health", "cases.verify": "cases_health",
	// GAP-58 (BL-1071, read part): the shared findings ledger (the dashboard's own GET /api/ledger).
	"ledger.list": "ledger_list",
}

// callTools maps the call trace operation (GAP-08, BL-610) to the MCP tool it runs on the owner's bridge. The tool asks the dashboard's own
// POST /api/call-trace and POST /api/cases/{id}/call-trace, so the merge and the checks are the Slow call screen's. Nothing is changed.
var callTools = map[string]string{
	"call.trace": "audit_get_call_trace",
}

// Limits of the wire (spec 3.5).
const (
	MaxRequestBytes  = 1 << 20
	MaxResponseBytes = 16 << 20
	MaxInFlight      = 4
	DefaultDeadline  = 30 * time.Second
	RollupDeadline   = 5 * time.Minute  // the day and hour views read many rows: the dashboard routes allow five minutes
	ServersDeadline  = 90 * time.Second // the default of servers.browse and servers.plan when the request names no deadline (BL-952)
	MaxDeadline      = time.Hour
)

// Backend runs one MCP tool for the human command line and returns its structured result. An error is already a command line error.
type Backend interface {
	Call(ctx context.Context, tool string, args json.RawMessage) (any, *clicore.Error)
}

// Info is what the owner says about itself in hello.
type Info struct {
	PID        int
	Gen        string // creation time of the process, RFC 3339 with nanoseconds in UTC: the locator's startTime
	AppVersion string
	Owner      string // "app" until a headless owner exists
}

// Deps are the owner's parts. Backend, Info and Now are needed; State may be nil (always "ready").
type Deps struct {
	Backend Backend
	Info    func() Info
	State   func() string // "ready", "locked" or "updating"
	// Internal runs the allow-listed reads of the case routes (NewInternalGET). nil: the case operations answer ENDPOINT_UNAVAILABLE.
	Internal InternalGET
	// InternalPost runs the one allow-listed write of sources.import (NewInternalPOST). nil: sources.import answers ENDPOINT_UNAVAILABLE.
	InternalPost InternalPOST
	// InternalCall runs the allow-listed Servers pull routes with the actor "cli" (NewInternalCall). nil: the servers.pull* operations answer
	// ENDPOINT_UNAVAILABLE.
	InternalCall InternalCall
	// InternalCase runs the allow-listed case writes (NewInternalCase), and CaseAudit is their log. Without either one nothing about a case
	// is changed (BL-954).
	InternalCase InternalCase
	CaseAudit    CaseAudit
	// Code is the code-mode broker (BL-371). nil: code.types and code.run answer ENDPOINT_UNAVAILABLE.
	Code Code
	// Stop starts the normal quit of the owner (the one --quit and Ctrl+C run). nil: app.stop answers ENDPOINT_UNAVAILABLE. Only an owner
	// that says "headless" is ever stopped from here (D20).
	Stop func()
	Now  func() time.Time
	Logf func(format string, args ...any)
}

// Handler serves /cli/v1/hello, /cli/v1/op and /cli/v1/cancel.
func Handler(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logf == nil {
		d.Logf = log.Printf
	}
	s := &server{d: d, inflight: map[string]context.CancelFunc{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/cli/v1/hello", s.hello)
	mux.HandleFunc("/cli/v1/op", s.op)
	mux.HandleFunc("/cli/v1/cancel", s.cancel)
	mux.HandleFunc(clicore.BlackboxRestartPath, s.blackboxRestart)
	return mux
}

func (s *server) blackboxRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.d.Internal == nil {
		http.NotFound(w, r)
		return
	}
	status, body, err := s.d.Internal(r.Context(), blackboxRestartView)
	if err != nil || status != http.StatusOK {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

type server struct {
	d        Deps
	mu       sync.Mutex
	inflight map[string]context.CancelFunc // callId -> cancel
	running  int
}

// helloBody is the answer of hello.
type helloBody struct {
	V          int       `json:"v"`
	PID        int       `json:"pid"`
	Gen        string    `json:"gen"`
	Proto      protoBody `json:"proto"`
	AppVersion string    `json:"appVersion"`
	Owner      string    `json:"owner"`
	State      string    `json:"state"`
}

type protoBody struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
}

func (s *server) hello(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	state := "ready"
	if s.d.State != nil {
		state = s.d.State()
	}
	switch state {
	case "ready", "locked", "updating":
	default:
		state = "ready"
	}
	i := s.d.Info()
	writeJSON(w, http.StatusOK, helloBody{V: 1, PID: i.PID, Gen: i.Gen, Proto: protoBody{clicore.ProtoMajor, clicore.ProtoMinor}, AppVersion: i.AppVersion, Owner: i.Owner, State: state})
}

// request is the body of POST /cli/v1/op.
type request struct {
	Op         string          `json:"op"`
	Args       json.RawMessage `json:"args"`
	RequestID  string          `json:"requestId"`
	CallID     string          `json:"callId"`
	DeadlineMs int64           `json:"deadlineMs"`
}

var (
	requestIDRE = regexp.MustCompile(`^req_[0-9a-f]{16}$`)
	callIDRE    = regexp.MustCompile(`^[0-9a-f-]{8,64}$`)
	opRE        = regexp.MustCompile(`^[a-z][a-z0-9.]{0,63}$`)
)

// Answer is the body of an op answer.
type answer struct {
	OK    bool           `json:"ok"`
	Data  any            `json:"data,omitempty"`
	Meta  *clicore.Meta  `json:"meta,omitempty"`
	Error *clicore.Error `json:"error,omitempty"`
}

func fail(e *clicore.Error) answer { return answer{OK: false, Error: e} }

func (s *server) op(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	// A request that came from a page in a browser is never ours.
	if r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, e := readBody(w, r, MaxRequestBytes)
	if e != nil {
		writeJSON(w, http.StatusOK, fail(e))
		return
	}
	var req request
	if e := decodeStrict(body, &req); e != nil {
		writeJSON(w, http.StatusOK, fail(e))
		return
	}
	if !requestIDRE.MatchString(req.RequestID) {
		writeJSON(w, http.StatusOK, fail(clicore.NewError(clicore.CodeInvalidArgument, "The request id is not valid.", "")))
		return
	}
	if req.CallID != "" && !callIDRE.MatchString(req.CallID) {
		writeJSON(w, http.StatusOK, fail(clicore.NewError(clicore.CodeInvalidArgument, "The call id is not valid.", "")))
		return
	}
	if !opRE.MatchString(req.Op) {
		writeJSON(w, http.StatusOK, fail(clicore.NewError(clicore.CodeUnknownOperation, "That is not an operation.", "")))
		return
	}
	a, status := s.run(r.Context(), req)
	if !a.OK && a.Error != nil {
		s.d.Logf("cli op=%s request=%s code=%s", req.Op, req.RequestID, a.Error.Code)
	}
	if status == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, a)
}

// run is the gate and the call. The gate comes first: an operation the matrix does not allow never reaches a handler.
func (s *server) run(parent context.Context, req request) (answer, int) {
	row, ok := clicap.Lookup(req.Op)
	if !ok {
		return fail(clicore.NewError(clicore.CodeUnknownOperation, "That is not an operation.", "Run 'unravis schema' to list the operations.")), 0
	}
	// Only an Allow cell runs. A Scoped cell needs a grant (area 03, BL-389b), which this owner does not hold yet, so it is refused too.
	if allowed, needsGrant := clicap.Gate(req.Op, clicap.CLIHuman); !allowed || needsGrant {
		return fail(clicore.NewError(clicore.CodePermissionDenied, "That operation is not available to the command line.", "")), 0
	}
	if req.Op == "doctor" || req.Op == "app.start" {
		// doctor and app.start are the command line's own work (hello; starting a process): the owner has nothing to answer.
		return fail(clicore.NewError(clicore.CodePermissionDenied, "That operation runs in the command line, not in the app.", "")), 0
	}
	if len(req.Args) > 0 {
		if t := bytes.TrimSpace(req.Args); len(t) == 0 || t[0] != '{' {
			return fail(clicore.NewError(clicore.CodeInvalidArgument, "The arguments must be an object.", "")), 0
		}
	}
	args := req.Args
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	deadline := DefaultDeadline
	if req.Op == "servers.browse" || req.Op == "servers.plan" || req.Op == "servers.test" || req.Op == "servers.config.history" || req.Op == "update.check" || req.Op == "servers.pull" || sourcesTools[req.Op] != "" || patternsTools[req.Op] != "" || caseReadTools[req.Op] != "" || callTools[req.Op] != "" {
		deadline = ServersDeadline // a read that asks a server itself: the dashboard route allows it 90 seconds
	}
	if req.Op == "import.check" || req.Op == "import.run" {
		deadline = ImportDeadline // the files are read, checked and stored
	}
	if rollupDeadlineOps[req.Op] {
		deadline = RollupDeadline
	}
	if req.DeadlineMs > 0 {
		if req.DeadlineMs >= MaxDeadline.Milliseconds() {
			deadline = MaxDeadline // clamped before the multiplication, so a huge number cannot overflow into a negative time
		} else {
			deadline = time.Duration(req.DeadlineMs) * time.Millisecond
		}
	}
	ctx, cancel := context.WithTimeout(parent, deadline)
	defer cancel()
	switch s.begin(req.CallID, cancel) {
	case beginBusy:
		return fail(clicore.NewError(clicore.CodeOwnerBusy, "Too many commands are running. Wait for one to finish.", "")), 0
	case beginDuplicate:
		return fail(clicore.NewError(clicore.CodeInvalidArgument, "That call id is already running.", "")), 0
	}
	defer s.end(req.CallID)

	var data any
	var cerr *clicore.Error
	ran := "" // the MCP tool that answered, when one did
	call := func(ctx context.Context, tool string, args json.RawMessage) (any, *clicore.Error) {
		ran = tool
		return s.d.Backend.Call(ctx, tool, args)
	}
	switch {
	case row.Tool != "":
		data, cerr = call(ctx, row.Tool, args)
	case blackboxTools[req.Op] != "":
		// The four read-only Blackbox verbs run the very tool code of the MCP bridge (blackbox_get_*), with its limits (a 24 hour window,
		// 1 to 120 points, 1 to 4 groups, 6 calls a minute, one at a time) and its allow-list of fields: the count is
		// shared among the command line and Code Mode in this process, and counted separately from an AI tool's own stdio server.
		data, cerr = call(ctx, blackboxTools[req.Op], args)
	case serversTools[req.Op] != "":
		// The three read-only Servers verbs run the tool code of the MCP bridge (servers_*), with its limits (6 calls a minute, one at a
		// time, the saved folders and folders inside them) and its allow-list of fields; the count is separate from an AI tool's own stdio server.
		data, cerr = call(ctx, serversTools[req.Op], args)
	case sourcesTools[req.Op] != "":
		// The two source-detail verbs run the tool code of the MCP bridge (audit_get_source_coverage), with its limits (30 calls a minute, one
		// at a time, 100 field paths, 100 schema fields, 200 coverage rows) and its allow-list of fields. coverage needs a window; show has none.
		if cerr = sourcesDetailArgs(req.Op, args); cerr == nil {
			data, cerr = call(ctx, sourcesTools[req.Op], args)
		}
	case patternsTools[req.Op] != "":
		// The Patterns verb runs the tool code of the MCP bridge (audit_get_patterns), with its caps (200 stalls, 100 episodes) and its allow-list
		// of fields: no record id, and user ids hidden until the app allows identifiers.
		data, cerr = call(ctx, patternsTools[req.Op], args)
	case caseReadTools[req.Op] != "":
		// The lanes of the Tracing paper run the tool code of the MCP bridge (cases_lanes), with its limits (30 Cases calls a minute, one at a time,
		// at most 8 sources, a window of at most 186 days) and its allow-list of fields.
		data, cerr = call(ctx, caseReadTools[req.Op], args)
	case updateTools[req.Op] != "":
		data, cerr = call(ctx, updateTools[req.Op], args)
	case callTools[req.Op] != "":
		// The call trace verb runs the tool code of the MCP bridge (audit_get_call_trace), with its limits (30 calls a minute, one at a time) and
		// its allow-list of fields: no payload, URL, user or IP address.
		data, cerr = call(ctx, callTools[req.Op], args)
	case req.Op == "app.status":
		data, cerr = s.appStatus(args)
	case req.Op == "app.stop":
		data, cerr = s.appStop(args)
	case req.Op == "cases.list":
		data, cerr = s.casesList(ctx, args)
	case req.Op == "cases.show":
		data, cerr = s.casesShow(ctx, args)
	case req.Op == "cases.create":
		data, cerr = s.casesCreate(ctx, args)
	case req.Op == "cases.close":
		data, cerr = s.casesMove(ctx, "close", args)
	case req.Op == "cases.reopen":
		data, cerr = s.casesMove(ctx, "reopen", args)
	case parityFields[req.Op] != "":
		data, cerr = s.parity(ctx, req.Op, args)
	case req.Op == "import.check" || req.Op == "import.run":
		data, cerr = s.importCase(ctx, req.Op, args)
	case req.Op == "sources.import":
		data, cerr = s.sourcesImport(ctx, args)
	case req.Op == "servers.pull" || req.Op == "servers.pulls" || req.Op == "servers.pull.status" || req.Op == "servers.pull.discard":
		// The four pull operations (BL-955) run on the dashboard handler in this process through InternalCall, with the actor "cli" on the
		// request's context. They never go through Backend.Call: no MCP tool can start or stop a pull.
		data, cerr = s.serversWrite(ctx, req.Op, args)
	case req.Op == "sources.mongoversions.accept":
		// The person's own decision (BL-1028: a prompt only, never a silent switch): it runs on the dashboard handler in this process through
		// InternalCall, never through Backend.Call, so no MCP tool or Code Mode function can accept a MongoDB version change.
		data, cerr = mongoVersionsAccept(ctx, s.d.InternalCall, args)
	case req.Op == "code.types":
		data, cerr = s.codeTypes(ctx, args)
	case req.Op == "code.run":
		data, cerr = s.codeRun(ctx, args)
	case req.Op == "code.replay":
		data, cerr = s.codeReplay(ctx, args)
	case req.Op == "code.verify":
		data, cerr = s.codeVerify(ctx, args)
	default:
		return fail(clicore.NewError(clicore.CodeUnknownOperation, "This operation is not built in this version of Unravis.", "Update Unravis.")), 0
	}
	if cerr != nil {
		return fail(cerr), 0
	}
	// The data is encoded once, here: the size is checked on the bytes that are sent (with the newline), and meta is read from them.
	raw, err := json.Marshal(data)
	if err != nil {
		return fail(clicore.NewError(clicore.CodeInternal, "The result could not be encoded.", "")), 0
	}
	meta := metaOf(raw)
	meta.UntrustedText = mcp.HasUntrustedText(ran)
	if req.Op == "code.run" {
		meta = codeMeta(raw, meta)
	}
	out := answer{OK: true, Data: json.RawMessage(raw), Meta: &meta}
	if len(raw)+1024 > MaxResponseBytes {
		return fail(clicore.NewError(clicore.CodeResultTooLarge, "The result is larger than 16 MiB. Narrow the request.", "")), 0
	}
	return out, 0
}

type beginResult int

const (
	beginOK beginResult = iota
	beginBusy
	beginDuplicate
)

// begin counts a call and, with an id, makes it cancellable. An id that is already running is refused, so one call can never hide
// another from cancel.
func (s *server) begin(callID string, cancel context.CancelFunc) beginResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if callID != "" {
		if _, dup := s.inflight[callID]; dup {
			return beginDuplicate
		}
	}
	if s.running >= MaxInFlight {
		return beginBusy
	}
	s.running++
	if callID != "" {
		s.inflight[callID] = cancel
	}
	return beginOK
}

func (s *server) end(callID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running--
	if callID != "" {
		delete(s.inflight, callID)
	}
}

// cancel stops a running call by its id. Another process of the same user could cancel it too: the id is random and only the
// caller knows it, and the call is read-only.
func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, rerr := readBody(w, r, 4096)
	var req struct {
		CallID string `json:"callId"`
	}
	if rerr != nil || decodeStrict(body, &req) != nil || !callIDRE.MatchString(req.CallID) {
		writeJSON(w, http.StatusBadRequest, fail(clicore.NewError(clicore.CodeInvalidArgument, "The call id is not valid.", "")))
		return
	}
	s.mu.Lock()
	c := s.inflight[req.CallID]
	s.mu.Unlock()
	if c == nil {
		writeJSON(w, http.StatusOK, map[string]string{"state": "none"})
		return
	}
	c()
	writeJSON(w, http.StatusOK, map[string]string{"state": "cancelling"})
}

// appStatus answers app.status: what hello says, as data.
func (s *server) appStatus(args json.RawMessage) (any, *clicore.Error) {
	var none struct{}
	if e := decodeStrict(args, &none); e != nil {
		return nil, e
	}
	i := s.d.Info()
	state := "ready"
	if s.d.State != nil {
		state = s.d.State()
	}
	return map[string]any{"running": true, "owner": i.Owner, "pid": i.PID, "version": i.AppVersion, "state": state,
		"proto": protoBody{clicore.ProtoMajor, clicore.ProtoMinor}}, nil
}

// stopDelay is how long app.stop waits before it starts the quit, so the answer is on the wire first.
var stopDelay = 100 * time.Millisecond

// appStop answers app.stop (spec 05 D20): only an owner that is headless is stopped from the command line. The desktop shell supervises
// its owner and would start it again, so the answer for that owner is PERMISSION_DENIED.
func (s *server) appStop(args json.RawMessage) (any, *clicore.Error) {
	var none struct{}
	if e := decodeStrict(args, &none); e != nil {
		return nil, e
	}
	i := s.d.Info()
	if i.Owner != "headless" {
		return nil, clicore.NewError(clicore.CodePermissionDenied, "Unravis is owned by the desktop app. Quit it from the tray.", "")
	}
	if s.d.Stop == nil {
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "This Unravis cannot be stopped from the command line.", "")
	}
	time.AfterFunc(stopDelay, s.d.Stop)
	return map[string]any{"stopping": true, "pid": i.PID}, nil
}

// metaOf builds the meta of a success from the encoded data. A source that did not answer, or a page the owner says it cut, makes the
// coverage partial. The identifiers of the human command line are shown (the operator policy of the app). Warnings are never null.
func metaOf(raw []byte) clicore.Meta {
	m := clicore.Meta{Coverage: "complete", Identifiers: "shown", Warnings: []string{}}
	var probe struct {
		Sources []struct {
			OK *bool `json:"ok"`
		} `json:"sources"`
		Truncated *bool `json:"truncated"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return m
	}
	for _, s := range probe.Sources {
		if s.OK != nil && !*s.OK {
			m.Coverage = "partial"
			m.Warnings = append(m.Warnings, "At least one source did not answer, so the result is partial.")
			break
		}
	}
	if probe.Truncated != nil && *probe.Truncated {
		m.Coverage = "partial"
		m.Truncated = "page"
		m.Warnings = append(m.Warnings, "The result was cut at its limit; page on to see the rest.")
	}
	return m
}

// decodeStrict decodes one JSON object and refuses unknown fields and trailing data.
func decodeStrict(b []byte, v any) *clicore.Error {
	bad := func() *clicore.Error {
		return clicore.NewError(clicore.CodeInvalidArgument, "The request is not valid JSON of the expected shape.", "")
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return bad()
	}
	// A name given twice is refused, also when the two differ only in case: the decoders here and in internal/mcp match names without
	// regard to case, and the last one wins, so "op" and "OP" would say two things at once.
	if dup, invalid := duplicateKeys(b); dup || invalid {
		return clicore.NewError(clicore.CodeInvalidArgument, "The request is not valid JSON, or gives a name twice.", "")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil {
		return bad()
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return bad()
	}
	return nil
}

// duplicateKeys reports whether any object in raw repeats a key (a request that says one thing twice is refused, spec 3.2). bad is true
// when raw is not valid JSON.
func duplicateKeys(raw []byte) (dup, bad bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	type frame struct {
		keys map[string]bool
		obj  bool
		key  bool // the next string of an object is a key
	}
	var stack []frame
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return dup, len(stack) != 0
		}
		if err != nil {
			return false, true
		}
		top := func() *frame {
			if len(stack) == 0 {
				return nil
			}
			return &stack[len(stack)-1]
		}
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{':
				stack = append(stack, frame{keys: map[string]bool{}, obj: true, key: true})
			case '[':
				stack = append(stack, frame{})
			default:
				stack = stack[:len(stack)-1]
				if t := top(); t != nil && t.obj {
					t.key = true
				}
			}
		case string:
			if t := top(); t != nil && t.obj && t.key {
				k := foldKey(v)
				if t.keys[k] {
					dup = true
				}
				t.keys[k] = true
				t.key = false
				continue
			}
			if t := top(); t != nil && t.obj {
				t.key = true
			}
		default:
			if t := top(); t != nil && t.obj {
				t.key = true
			}
		}
	}
}

// foldKey folds a name the way encoding/json matches names: without regard to case, with the Kelvin sign (U+212A) equal to k and the
// long s (U+017F) equal to s.
func foldKey(k string) string { return strings.ToLower(strings.ToUpper(k)) }

// readBody reads at most max bytes. Only a body over the limit is REQUEST_TOO_LARGE; any other failure (a dropped peer) is an internal
// error.
func readBody(w http.ResponseWriter, r *http.Request, max int64) ([]byte, *clicore.Error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err == nil {
		return b, nil
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, clicore.NewError(clicore.CodeRequestTooLarge, "The request is larger than 1 MiB.", "")
	}
	return nil, clicore.NewError(clicore.CodeInternal, "The request could not be read.", "")
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

// sourcesDetailArgs checks what the operation name promises before the tool runs: sources.coverage names a window, sources.show does not and
// reads no coverage. (The tool decides everything else.)
func sourcesDetailArgs(op string, args json.RawMessage) *clicore.Error {
	var in struct {
		Start    *string  `json:"start"`
		End      *string  `json:"end"`
		Sections []string `json:"sections"`
	}
	if json.Unmarshal(args, &in) != nil {
		return nil //nolint:nilerr // the tool refuses an argument it does not know, in its own words
	}
	hasCoverage := false
	for _, sec := range in.Sections {
		hasCoverage = hasCoverage || sec == "coverage"
	}
	if op == "sources.coverage" && (in.Start == nil || in.End == nil) {
		return clicore.NewError(clicore.CodeInvalidArgument, "sources coverage needs start and end.", "Give --start and --end, for example 2026-12-01T00:00:00Z.")
	}
	if op == "sources.show" && (in.Start != nil || in.End != nil || hasCoverage) {
		return clicore.NewError(clicore.CodeInvalidArgument, "sources show reads no coverage window.", "Use 'unravis sources coverage SOURCE --start T --end T' for the coverage.")
	}
	return nil
}
