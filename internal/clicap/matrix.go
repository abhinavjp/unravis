// Package clicap is the capability matrix of the command line (spec 05-cli D8): for each operation and each surface, whether it is
// allowed. It is data, and the answer for anything not listed is no (deny by default). The owner side of a CLI call asks Check before
// it runs an operation, and an operation that has no row with every column set does not register.
package clicap

import "strings"

// Surface is a place an operation can be called from.
type Surface string

const (
	GUI      Surface = "gui"       // the app window
	CLIHuman Surface = "cli_human" // the command line used by a person, with the locator token
	CLIAuto  Surface = "cli_auto"  // the command line with --profile (an automation grant)
	MCP      Surface = "mcp"       // an AI agent over MCP
	Sandbox  Surface = "sandbox"   // code mode (area 04)
)

// Surfaces lists every surface, in the column order of the matrix.
func Surfaces() []Surface { return []Surface{GUI, CLIHuman, CLIAuto, MCP, Sandbox} }

// Access is the value of one cell.
type Access string

const (
	Allow  Access = "allow"  // yes
	Scoped Access = "scoped" // yes, within a grant (area 03): the caller must also hold one
	Deny   Access = "deny"   // no
	NA     Access = "n/a"    // the operation does not go through this surface (it has no backend there), so there is no gate
)

// Row is one operation. Tool is the MCP tool the operation runs, when it runs one.
type Row struct {
	Op   string
	Tool string
	Gui  Access
	// Human, Auto, MCP and Sandbox are the other four columns, in the order of Surfaces.
	Human, Auto, MCP, Sandbox Access
}

// Cell returns the value of the row for a surface. An unknown surface is Deny.
func (r Row) Cell(s Surface) Access {
	switch s {
	case GUI:
		return r.Gui
	case CLIHuman:
		return r.Human
	case CLIAuto:
		return r.Auto
	case MCP:
		return r.MCP
	case Sandbox:
		return r.Sandbox
	}
	return Deny
}

// The v1 matrix (spec 05-cli, section 3.6). Add a row before the operation exists. The code.* rows of area 04 stay deny except the cells that
// area has flipped: code.run, code.types (BL-371), code.replay and code.verify (BL-370) are open to the person at the command line
// and to nobody else.
var matrix = []Row{
	{Op: "version", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "schema", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "capabilities", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// GAP-50 (BL-1068): the built-in glossary, printed by the command line itself; an AI tool you run yourself reads it with glossary_get.
	{Op: "glossary", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "sources.list", Tool: "audit_list_sources", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.guide", Tool: "audit_get_guide", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.compare", Tool: "audit_compare", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.groups", Tool: "audit_get_groups", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.timeline", Tool: "audit_get_timeline", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.timelines.compare", Tool: "audit_compare_timelines", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.requests", Tool: "audit_get_requests", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.slowest", Tool: "audit_get_slowest", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.breakdown", Tool: "audit_get_breakdown", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	{Op: "audit.activity", Tool: "audit_get_activity", Gui: Allow, Human: Allow, Auto: Scoped, MCP: Scoped, Sandbox: Deny},
	// GAP-03 (BL-1075): 'unravis audit patterns' runs the MCP tool audit_get_patterns on the owner's bridge (the dashboard's own POST /api/patterns:
	// stalls, episodes, volleys, onset minutes, quiet-gap bands, step change). Like sources.show it has no tool column: it is outside the ten tools
	// a host grant reaches, and the person's own command line only. A host grant and an automation profile never reach it.
	{Op: "audit.patterns", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-19, GAP-20, GAP-21 (BL-951, BL-1057, BL-1058): the day and hour views (the dashboard's own GET /api/daily, /api/hourgrid and
	// /api/endpoint-daily), the operation table (the rollups of the cached comparison) and the stall minutes (the activity route, counted in Go) run
	// the MCP tools audit_get_daily, audit_get_hourgrid, audit_get_endpoint_daily, audit_get_operations and audit_get_stall_minutes on the owner's
	// bridge. Like patterns they have no tool column: outside the ten tools a host grant reaches, the person's own command line only.
	{Op: "audit.daily", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "audit.hourgrid", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "audit.endpointdaily", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "audit.operations", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "audit.stallminutes", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-08 (BL-610): 'unravis call trace' runs the MCP tool audit_get_call_trace on the owner's bridge (the dashboard's own POST /api/call-trace and
	// POST /api/cases/{id}/call-trace). Read only, and the person's own command line only: it opens a case, so a host grant and an automation profile
	// never reach it.
	{Op: "call.trace", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-12 (BL-951): 'unravis sources show' and 'unravis sources coverage' run the MCP tool audit_get_source_coverage on the owner's bridge (the
	// dashboard's own source routes). Read only, and the person's own command line only: a host grant and an automation profile never reach them.
	{Op: "sources.show", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "sources.coverage", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// R6 (bulk source onboarding): saves audit sources as links to already-saved connections and opens nothing. A write, so it is the
	// person at the command line only (dry run by default, --yes applies); an automation profile, the MCP and the sandbox never reach it.
	{Op: "sources.import", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// OPS-R4b-5B: the AI-readable mark of a saved MongoDB link (sources ai-readable mark, unmark, list). Marking changes a security policy: which saved
	// logins the AI reader may use. It is the person at the command line only (the key keeper also needs an administrator in a signed-in session);
	// an automation profile, the MCP and the sandbox never reach it, and there is no MCP tool or Code mode function for it on purpose. The window
	// has no toggle yet (OPS-UI, prototype first), so the GUI cell is closed too.
	{Op: "sources.aireadable.mark", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "sources.aireadable.unmark", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// Installs the key keeper for a just-for-me install (BL-1007): Windows asks a person for an administrator, and no AI door may start it.
	{Op: "sources.aireadable.turnon", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "sources.aireadable.list", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.show", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-954 (parity wave 4, GAP-26 and GAP-43): the case writes of the command line ('unravis cases create | close | reopen' and 'unravis import check | run').
	// They change cases, so they are the command line only (anything that can run it as the person, a shell agent included, can use it; an AI
	// host reached through MCP or Code Mode cannot): dry run by default, --yes to act, one audit line for the start and one for the finish of each
	// write, actor "cli". They run on the dashboard handler in this process (clisrv.InternalCase), never on the MCP bridge. The plan-only twin for an
	// AI tool is cases_plan. No key is ever taken: a case locked with its own key is refused.
	{Op: "cases.create", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.close", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.reopen", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-1069 (GAP-52) and BL-1071 (GAP-58): the sampler, environments, checklist and ledger verbs of the command line. Writes are a dry run unless --yes,
	// with a start and a finish audit line; AI tools and Code Mode only plan or draft (cases_plan, ledger_draft). The command line only, like the case writes.
	{Op: "cases.sampler.get", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.sampler.set", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.sampler.clear", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.environments.get", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.environments.set", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.checklist.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.checklist.add", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.checklist.set", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.checklist.remove", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.theories.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "ledger.add", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "ledger.set", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "ledger.remove", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "import.check", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "import.run", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-07 (BL-612, BL-953): 'unravis cases lanes' runs the MCP tool cases_lanes on the owner's bridge (the dashboard's own POST /api/cases/{id}/tracing: the lanes of the
	// Tracing paper with the plain reason a lane is empty). Read only, and the person's own command line only, like cases.list and cases.show.
	{Op: "cases.lanes", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-11 (BL-953): the bars of the Tracing paper, the verdicts of the Suspects rail and the cross-source timeline run the MCP tool cases_timeline on the owner's bridge
	// (the dashboard's own /tracing, /suspects and /timeline routes). Read only, the person's own command line only, like cases.lanes.
	{Op: "cases.tracing", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.suspects", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.timeline", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-24 and GAP-13 (BL-610): the Resource panel of a case (cases_resource) and the host map (hosts_list), read only, the person's own command line only.
	{Op: "cases.resource", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "hosts.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-25 (BL-611): the Find on this PC scan (discover_scan), read only, the person's own command line only.
	{Op: "sources.scan", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-33 (BL-1063): the saved health runs of a case and the state of its file check run the MCP tool cases_health on the owner's bridge (the dashboard's own GET
	// /api/cases/{id}/health and /verify). Read only, the person's own command line only, like cases.lanes.
	// GAP-58 (BL-1071, read part): the shared findings ledger runs the MCP tool ledger_list on the owner's bridge. Read only, the person's own command line only.
	{Op: "ledger.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.health", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "cases.verify", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-56 (BL-610 OPS-04): the last known update answer and a fresh look at the signed release feed run the tool update_status. Read only: no download, no install.
	{Op: "update.status", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "update.check", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-1046 (GAP-61): the Update history list, the release notes bundled in the program. Read only.
	{Op: "update.history", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-AUD-061 (BL-1027, BL-1028): the MongoDB version memory. The list runs the tool audit_get_mongo_versions (GET /api/mongo-versions, read only).
	// The accept is the person's own decision (the owner: a prompt only, never a silent switch), so it is never an MCP tool or a Code Mode
	// function: the command line posts it through the internal door (POST /api/mongo-versions/accept).
	{Op: "sources.mongoversions", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "sources.mongoversions.accept", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "doctor", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "app.status", Gui: NA, Human: Allow, Auto: Allow, MCP: Deny, Sandbox: Deny},
	{Op: "app.start", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "app.stop", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "grant.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "grant.approve", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "grant.revoke", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.inspect", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// 'unravis blackbox probe' tests connections to the saved dependencies when a person asks; the MCP tool blackbox_probe_connections runs
	// the same code on the unscoped bridge only.
	{Op: "blackbox.probe", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// OPS-R1: the one-shot reader of one server ("unravis ops", run by Salt as SYSTEM). It reads and prints; it changes nothing. Every ops verb is a
	// read verb and no other surface is open to it (see TestOpsRowsAreReadVerbsAndClosedToOtherSurfaces). OPS-R5 added the four MCP tools
	// ops_blackbox, ops_coverage, ops_case and ops_audit (and their Code Mode functions). Like the Blackbox, Servers and Cases tools they run on
	// the unscoped bridge of the person's own AI tool and are in no tier: the MCP and Sandbox cells stay closed because a host grant and a
	// code grant never reach them. The tools start the same command line that these rows describe, so they have no row of their own.
	{Op: "ops.version", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// OPS-R2: the two Blackbox verbs of the reader read the recording files of this server and print them; they change nothing.
	{Op: "ops.blackbox", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.coverage", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.history", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.suspects", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// OPS-R3: the two case verbs of the reader read the case FILES of the account that runs it (no database, no key, no write) and print them.
	{Op: "ops.case.list", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.case.show", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.case.series", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.case.events", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.audit", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// OPS-R4b-5: the typed live read of one MongoDB source an administrator marked AI-readable, asked of the key keeper. It reads; the MCP tool
	// ops_live and its Code Mode function run the same command line and are in no tier, like the other ops tools.
	{Op: "ops.live", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	// BL-1022: the logs and diagnostics reads of the reader. They read Unravis's own logs (scrubbed, marked untrusted, capped) and change nothing.
	// The MCP tools logs_list, logs_tail, logs_search, diag_status and diag_bundle (and their Code Mode functions) run the same command line and are in
	// no tier, like the other ops tools; the administrator-only logs are served by the ops rows only.
	{Op: "ops.logs.list", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.logs.tail", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.logs.search", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.diag.status", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.diag.bundle", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "ops.doctor", Gui: NA, Human: Allow, Auto: NA, MCP: NA, Sandbox: NA},
	{Op: "logs.list", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "logs.tail", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "logs.search", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "diag.status", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "diag.bundle", Gui: NA, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BBM-1: the four read-only Blackbox tools (blackbox_get_status, blackbox_get_series, blackbox_get_events, blackbox_get_coverage) run on the unscoped MCP
	// bridge: the stdio server of the person's own AI tool, Code Mode on that bridge, and (parity gap rows 33 to 35) the person's own
	// command line ('unravis blackbox status | series | events | coverage'), which calls that same tool code on the owner's bridge. They are in no
	// tier, so a host grant (the MCP column here) and an automation profile never reach them, and they have no tool row (they are not in
	// the ten-tool catalog), so the owner runs them as native operations.
	{Op: "blackbox.status", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.series", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.events", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.hostreading", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny}, // blackbox_get_host_reading (BL-610): the same
	{Op: "blackbox.diagnostics", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny}, // blackbox_get_diagnostics (GAP-23): the same
	{Op: "blackbox.facts", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},       // blackbox_get_facts: the same
	{Op: "blackbox.history", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},     // blackbox_get_history (BL-1211): the same
	{Op: "blackbox.suspects", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},    // blackbox_get_suspects (BL-1178): the same
	{Op: "blackbox.iisroutes", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},   // blackbox_get_iis_routes (BL-800): the same
	{Op: "blackbox.happened", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},    // blackbox_get_happened (BL-1067): the same
	{Op: "blackbox.coverage", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},    // blackbox_get_coverage (RC R7): the same
	{Op: "blackbox.doctor", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},      // blackbox_doctor: read-only this-PC dependency check
	// BBCK-7: what the recorder can record (blackbox_list_items), what the Blackbox on this PC records for one area (blackbox_get_record) and
	// what a change would do (blackbox_set_record, which only plans). The same way: the person's own command line runs the tool code on the
	// owner's bridge; a host grant and an automation profile never reach them. Saving the change is blackbox.record.set, a window-only write
	// until the audit log (OPS-09) and the security review exist.
	{Op: "blackbox.items", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.record.get", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.record.plan", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-823, BL-824: 'unravis blackbox captures' reads the saved results of the on-demand captures. Nothing in the app starts one.
	{Op: "blackbox.captures", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// FID-22: 'unravis blackbox disks get' and 'unravis blackbox disks plan' run the corresponding MCP tools on the owner's bridge.
	// Saving the choice is blackbox.disks.set, a window-only write.
	{Op: "blackbox.disks.get", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.disks.plan", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BBCK-8: the Open status cards (blackbox_get_status with the headline and the eight cards), the fix script of a card
	// (blackbox_get_fix_script, text only, placeholders only), the read-only check of a SAVED connection (blackbox_check_connection, which
	// sends no password: the app's own store supplies the saved one) and the saved connections by name (connections_list, host, port and
	// user only). Forgetting a saved connection is only planned from here (connections_forget): the window keeps the delete. Saving one
	// takes a password, so connections.save is a documented refusal that points to the window (BBRS-3). The same way as the rows above:
	// the person's own command line runs the tool code on the owner's bridge, and a host grant and an automation profile never reach them.
	{Op: "blackbox.fixscript", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.check.saved", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "connections.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "connections.forget.plan", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-1070 (GAP-53): the grant script of an audit source (text only) and the access check of a saved SQL Server connection, the same way.
	{Op: "connections.grantscript", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "connections.access", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "connections.save", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-952: the three read-only Servers tools (servers_list, servers_browse, servers_plan), the same way. The person's own command line
	// ('unravis servers list | browse | plan') runs that tool code on the owner's bridge; a host grant and an automation profile never
	// reach them. They read a folder listing and plan a pull: nothing is pulled, downloaded or written. Every Servers write, secret, host
	// key and pull route stays a window-only route (internal/server/testdata/parity-routes.txt).
	{Op: "servers.list", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.browse", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.plan", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// GAP-37 (BL-834): the Test of one saved server and the check of the Servers audit chain run the tool servers_check, the same way.
	{Op: "servers.test", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.config.history", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.audit.verify", Gui: Allow, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// BL-955 (GAP-28): the pull of a saved folder from a server, and the three steps around it (list the pulls, read one, stop one). A pull
	// copies files onto this PC, so these are the command line only (anything that can run it as the person, a shell agent included, can use it; an AI host reached through MCP or Code Mode cannot): dry run by default, --yes to act, and the dashboard route
	// writes one audit line for each write with the actor "cli". A host grant, an automation profile, the MCP and Code Mode never reach them;
	// they have no tool and no Code Mode function. The plan-only twin for an AI tool is servers_plan (it says what a pull would take and the
	// limits, and starts nothing). The four run on the dashboard handler in this process (clisrv.InternalCall), never on the MCP bridge.
	{Op: "servers.pull", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.pulls", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.pull.status", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "servers.pull.discard", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	// Every Blackbox write, secret and wizard route of the web app, each its own row, closed to everything but the app window.
	{Op: "blackbox.add", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.test", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.pack", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.remove", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.key.set", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.key.reveal", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.install", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.start", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.stop", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.apply", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.remove", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.update", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.thispc.snapshot", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.sql.setup", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.sql.login.clear", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.redis.check", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.redis.credential", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.redis.credential.clear", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.mongo.check", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.mongo.credential", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.mongo.credential.clear", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.record.set", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "blackbox.disks.set", Gui: Allow, Human: Deny, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "code.run", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "code.types", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "code.replay", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
	{Op: "code.verify", Gui: Deny, Human: Allow, Auto: Deny, MCP: Deny, Sandbox: Deny},
}

var byOp = func() map[string]Row {
	m := make(map[string]Row, len(matrix))
	for _, r := range matrix {
		if _, dup := m[r.Op]; dup {
			panic("clicap: operation listed twice: " + r.Op)
		}
		m[r.Op] = r
	}
	return m
}()

// Rows returns a copy of the matrix, in its order.
func Rows() []Row { return append([]Row(nil), matrix...) }

// Lookup returns the row of an operation.
func Lookup(op string) (Row, bool) { r, ok := byOp[op]; return r, ok }

// Complete says whether every column of the row holds a known value.
func (r Row) Complete() bool {
	if r.Op == "" || strings.TrimSpace(r.Op) != r.Op {
		return false
	}
	for _, s := range Surfaces() {
		switch r.Cell(s) {
		case Allow, Scoped, Deny, NA:
		default:
			return false
		}
	}
	return true
}

// Check says what a surface may do with an operation. An operation that is not listed, a surface that is not known, or a row that is
// not complete, is Deny.
func Check(op string, s Surface) Access {
	r, ok := byOp[op]
	if !ok || !r.Complete() {
		return Deny
	}
	switch v := r.Cell(s); v {
	case Allow, Scoped, Deny, NA:
		return v
	}
	return Deny
}

// Gate says whether a call may go on at the gate, and whether it needs a grant first. An Allow goes on with no grant. A Scoped call goes
// on only with a grant (area 03), so the caller must check it: needsGrant is true then. Deny stops the call. NA means the surface has
// no gate for this operation (an offline operation), the owner never sees such a call, and a call that does arrive for it is refused.
func Gate(op string, s Surface) (ok, needsGrant bool) {
	switch Check(op, s) {
	case Allow:
		return true, false
	case Scoped:
		return true, true
	}
	return false, false
}

// Register is for an operation handler: it panics if the operation has no complete row. Call it at start-up, so an operation
// without a row never runs.
func Register(op string) {
	if r, ok := byOp[op]; !ok || !r.Complete() {
		panic("clicap: operation has no complete matrix row: " + op)
	}
}
