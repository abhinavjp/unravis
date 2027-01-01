package bbsql

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// cost_budget_test.go is the footprint gate for the allowlist. Blackbox is a
// performance tool and must not make a busy host slower, so every statement that
// may be sent states where its load on the server comes from. New or changed
// statements can also pin their reviewed caps here. The general row-cap
// contracts are enforced in allowlist_test.go and extras_test.go.
//
// LOAD, NOT DURATION (owner rule, 2026-11-29; docs/blackbox/LOAD-NOT-DURATION.md):
// how long a server takes to answer is not under our control, so this gate never
// asks for a reply time and never compares anything with a timeout. It asks what
// the statement costs the server in CPU, memory and network: a bounded row count,
// no big in-memory build (such as casting a large buffer to xml), one statement in
// flight at a time. bb:health was taken off the recording path for that reason:
// the cast of the system_health ring buffer to xml plus an XQuery over every event
// is heavy work on the SQL engine on every run, whatever the wait.

// costBudget is one statement's stated server-side load.
type costBudget struct {
	// Load says where the load comes from and why it is light. Never empty.
	Load string
	// RowCap pins the reviewed cap when a statement is added or changed here.
	RowCap int
}

const (
	loadDMV       = "one row-capped DMV read; no xml or text build, no sort over a large set"
	loadPlanCache = "reads plan-cache statistics, row-capped; heavier than a plain DMV, so opt-in only (Everything tier)"
	loadControl   = "one-row control read, run only to check the account's own rights or availability"
	// loadRequestsBlocker is bb:requests since BL-815: the same one self-join of
	// sys.dm_exec_requests, group-by wait type, TOP 257 (256 kept). The head blocker's
	// session number and query_hash are two more aggregates over those same rows:
	// no extra statement, no second DMV, no sql text, no sort beyond the one it had.
	// Per 15 s tick: one read, at most 257 rows back, no more than ~60 bytes a row of
	// extra output (the text is one varchar(18)). The recorder's own CPU stays under
	// 1% of a core (TestSQLBudgetAtCapPayload).
	loadRequestsBlocker = "one row-capped DMV self-join (TOP 257, 256 kept); the head-blocker identity is two more aggregates over the same rows: no extra statement, no sql text, no second DMV"
	// loadBlockingChain is bb:blocking (BL-1172): one row-capped read of
	// sys.dm_os_waiting_tasks (TOP 65, 64 kept) with two LEFT JOINs back onto
	// sys.dm_exec_requests for the blocked and blocker query hashes. The
	// resource class is a CASE match over those same rows, in SQL: no extra
	// statement, no sql text, no second DMV beyond the one self-join-shaped read.
	loadBlockingChain = "one row-capped DMV read (TOP 65, 64 kept) with two LEFT JOINs onto sys.dm_exec_requests for the blocked and blocker query hashes; the resource class is a CASE match over those same rows: no extra statement, no sql text, no second DMV"
)

// statementCostBudget has one row for every allowlisted statement (the private
// `statements` map after every init ran). ANY NEW STATEMENT MUST ADD A ROW HERE
// STATING ITS LOAD, and the statement must carry a row cap. A statement whose
// server work is not bounded (a large buffer cast, an unbounded scan) stays
// unregistered, however fast it looks on one host.
var statementCostBudget = map[string]costBudget{
	"bb:ag":            {Load: loadDMV},
	"bb:agdetail":      {Load: loadDMV},
	"bb:blocking":      {Load: loadBlockingChain, RowCap: CapBlocking},
	"bb:backups":       {Load: "hourly: one grouped read of msdb backup history limited to the last 35 days, TOP 65; the history table has no index on the finish date, so a server with a very long backup history pays one scan of it an hour", RowCap: CapBackups},
	"bb:checkdb":       {Load: "hourly: one database property per database from sys.databases, TOP 65", RowCap: CapCheckDB},
	"bb:cpusplit":      {Load: "once a minute: the newest two scheduler-monitor ring records as text, no xml cast and no xml query", RowCap: CapCPUSplit},
	"bb:jobfails":      {Load: "every 5 minutes: failed job outcomes of the last day from msdb job history, TOP 33; the history is capped by Agent's own retention", RowCap: CapJobFails},
	"bb:jobsrunning":   {Load: "every 30 s: running rows of msdb sysjobactivity joined to the one-row sys.dm_os_sys_info, TOP 33", RowCap: CapJobsRunning},
	"bb:suspect":       {Load: "every 5 minutes: msdb suspect_pages, which SQL Server itself limits to 1,000 rows, grouped, TOP 33", RowCap: CapSuspect},
	"bb:logreuse":      {Load: "once a minute: one row per database from sys.databases whose log is waiting, TOP 65", RowCap: CapLogReuse},
	"bb:connerrors":    {Load: "once a minute: the connectivity ring buffer held in memory (about a thousand records at most), each record cast to xml to read two values, TOP 201", RowCap: CapConnRecords},
	"bb:exceptions":    {Load: "once a minute: the exception ring buffer held in memory (a few hundred records at most), each record cast to xml to read one value, TOP 257", RowCap: CapExcRecords},
	"bb:vlf":           {Load: "once an hour: sys.dm_db_log_info for every online database, which reads each log's header list, grouped, TOP 65; cost grows with the number of databases and log files", RowCap: CapVLF},
	"bb:memnodes":      {Load: loadDMV, RowCap: CapMemNodes},
	"bb:versionstore":  {Load: "once a minute: the engine's own per-database version store totals, TOP 65 (the view exists so that tempdb is not scanned)", RowCap: CapVersionStore},
	"bb:replica":       {Load: loadDMV, RowCap: CapReplica},
	"bb:spinlocks":     {Load: loadDMV, RowCap: CapSpinRead},
	"bb:plancache":     {Load: "every 5 minutes: one grouped pass over the cached plans, no plan text or XML; cost grows with the number of cached plans", RowCap: CapPlanCache},
	"bb:quorum":        {Load: "once a minute: the cluster row joined to its members held in memory, TOP 65", RowCap: CapQuorum},
	"bb:clusternodes":  {Load: loadDMV, RowCap: CapClusterNodes},
	"bb:pvs":           {Load: "every 5 minutes: the engine's own per-database version store totals, TOP 65", RowCap: CapPVS},
	"bb:membrokers":    {Load: loadDMV, RowCap: CapMemBrokers},
	"bb:clockhands":    {Load: "once a minute: one grouped pass over the cache clock hands held in memory (a few hundred rows), TOP 257", RowCap: CapHandRead},
	"bb:mirroring":     {Load: "once a minute: one row per mirrored database from sys.database_mirroring, TOP 65", RowCap: CapMirroring},
	"bb:traceflags":    {Load: "once an hour: DBCC TRACESTATUS(-1), a read of the engine's global flag list in memory", RowCap: CapTraceFlags},
	"bb:ceiling_perms": {Load: loadControl},
	"bb:ceiling_role":  {Load: loadControl},
	"bb:conns":         {Load: loadDMV, RowCap: CapConns},
	"bb:deadlocks":     {Load: "one hourly system_health event-file scan; reads the matching rollover files and sorts timestamps; TOP 33 bounds only the reply", RowCap: 32},
	"bb:facts":         {Load: "once a day: one-row DMVs, plus the engine's list of its memory dump files, folded to one row, TOP 2", RowCap: CapFacts},
	"bb:factsdumps":    {Load: "once a day: as bb:facts without the service list", RowCap: CapFacts},
	"bb:factsos":       {Load: loadDMV},
	"bb:factsold":      {Load: loadDMV},
	"bb:factscfg":      {Load: loadDMV},
	"bb:factsdb":       {Load: "once a day: sys.databases and tempdb's own file list, folded to one row per database, TOP 513", RowCap: CapFactsDB},
	"bb:factsdbold":    {Load: "once a day: as bb:factsdb without the accelerated recovery option", RowCap: CapFactsDB},
	"bb:factsdbbase":   {Load: "once a day: sys.databases alone, one row per database, TOP 513", RowCap: CapFactsDB},
	"bb:filestats":     {Load: loadDMV},
	"bb:grants":        {Load: loadDMV, RowCap: CapGrants},
	"bb:hadr":          {Load: loadControl},
	"bb:latches":       {Load: loadDMV},
	"bb:locks":         {Load: loadDMV},
	"bb:mem":           {Load: loadDMV},
	"bb:memclerks":     {Load: loadDMV, RowCap: readMemClerks},
	"bb:pendingio":     {Load: loadDMV},
	"bb:perfctr":       {Load: loadDMV, RowCap: CapPerfctr},
	"bb:qhash":         {Load: "one five-minute plan-cache DMV read; grouping and sorting query/plan fingerprint pairs can increase groups; the longest-execution maxima (BL-1172) are three more MAX/DATEDIFF_BIG aggregates over the same grouped rows, no extra statement; the BL-1004 D-5 split order adds one RANK window (a sort of every group by cumulative CPU) and a per-row CPU-per-minute sum, cost not measured, measured in the UK-01 read-only checks before use; TOP 51 bounds only the reply", RowCap: 50},
	"bb:qobject":       {Load: "opt-in (sql.objectNames, Deep only), hourly: one pass of the plan-cache statement statistics joined to the procedure and function statistics on the plan handle, grouped, one processor (MAXDOP 1); cost grows with the plan cache and is not measured; TOP 51 bounds only the reply", RowCap: CapQObject},
	"bb:qtext":         {Load: loadPlanCache},
	"bb:querystore":    {Load: "opt-in (sql.queryStore): one database per tick, each at most once in 5 minutes: the last hour of its Query Store grouped by plan, one processor (MAXDOP 1), stopped after 3 s and then backed off; the views hold no index a reader can use, so a very large Query Store costs a scan of its runtime intervals; TOP 21 bounds only the reply (about 6 KB a line)", RowCap: CapQueryStorePlans},
	"bb:qsdbs":         {Load: "opt-in: once per round (5 minutes or more), one row per user database from sys.databases, TOP 65", RowCap: CapQueryStoreDBs},
	"bb:qsceiling":     {Load: "opt-in: before every bb:querystore, the login's own rights in that database", RowCap: CapSingleRow},
	"bb:qsstate":       {Load: "opt-in: before every bb:querystore, the one-row options view of that database", RowCap: CapSingleRow},
	"bb:requests":      {Load: loadRequestsBlocker},
	"bb:rg":            {Load: loadDMV},
	"bb:schedulers":    {Load: loadDMV},
	"bb:semaphores":    {Load: loadDMV},
	"bb:tempdb":        {Load: loadDMV},
	"bb:trans":         {Load: loadDMV, RowCap: CapTrans},
	"bb:waiting":       {Load: loadDMV},
	"bb:waits":         {Load: "once a minute: one read of the engine's wait statistics, about 1,400 fixed rows whatever the load; since BL-1591 two sums over them in the same pass, TOP 27", RowCap: readWaits},
	"bb:workers":       {Load: loadDMV},
}

func TestEveryAllowlistedStatementStatesItsLoad(t *testing.T) {
	ids := make([]string, 0, len(statements))
	for id := range statements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		b, ok := statementCostBudget[id]
		if !ok {
			t.Errorf("%s is allowlisted but has no row in statementCostBudget: add one stating its server load", id)
			continue
		}
		if b.Load == "" {
			t.Errorf("%s: Load must say where the server-side load comes from", id)
		}
		if b.RowCap > 0 && statementCap(statements[id]) != b.RowCap {
			t.Errorf("%s: reply cap %d, want %d", id, statementCap(statements[id]), b.RowCap)
		}
		if (b.Load == loadDMV || b.Load == loadRequestsBlocker) && strings.Contains(strings.ToLower(statements[id]), "xml") {
			t.Errorf("%s builds xml but claims the plain DMV-read load: give it its own Load text", id)
		}
	}
}

func TestCostBudgetTableHasNoStaleRows(t *testing.T) {
	for id := range statementCostBudget {
		if _, ok := statements[id]; !ok {
			t.Errorf("statementCostBudget names %s, which is not allowlisted (stale row)", id)
		}
	}
}

// TestRequestsBlockerIdentityCost is the BL-815 footprint gate for bb:requests: the head
// blocker's identity is two more columns on the SAME single read, never a second statement
// or a text source. It extends TestEveryAllowlistedStatementStatesItsLoad; it does not
// replace or relax it (the row cap, the load note and the xml check all still apply).
func TestRequestsBlockerIdentityCost(t *testing.T) {
	// The fixed session prefix (SET NOCOUNT ... ) is not part of the read; judge the read.
	text := strings.TrimPrefix(statements["bb:requests"], setPrefix)
	up := strings.ToUpper(text)

	// Row cap: 256 kept, 257 fetched, in SQL and in Go, unchanged by BL-815.
	if CapRequests != 256 || statementCap(statements["bb:requests"]) != 256 || !strings.HasPrefix(up, "SELECT TOP 257 ") {
		t.Errorf("bb:requests row cap changed: CapRequests=%d statementCap=%d, want 256 with TOP 257", CapRequests, statementCap(statements["bb:requests"]))
	}
	// One statement, one SELECT: no second statement, no subquery or CTE for the identity.
	if strings.Contains(text, ";") || strings.Count(up, "SELECT") != 1 || strings.Contains(up, "WITH ") {
		t.Error("bb:requests must stay one single SELECT: the identity is aggregates, not a second query")
	}
	// The only source is the DMV self-join it always had: no text, plan or handle source.
	sources := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?i)\bsys\.[a-z_]+`).FindAllString(text, -1) {
		sources[strings.ToLower(m)] = true
	}
	if len(sources) != 1 || !sources["sys.dm_exec_requests"] {
		t.Errorf("bb:requests sources = %v, want only sys.dm_exec_requests", sources)
	}
	for _, banned := range []string{"SQL_TEXT", "SQL_HANDLE", "PLAN_HANDLE", "DM_EXEC_SQL_TEXT", "DM_EXEC_QUERY_STATS", "XML", "OUTER APPLY", "CROSS APPLY"} {
		if strings.Contains(up, banned) {
			t.Errorf("bb:requests contains %s: the identity must not add a text, plan or per-row function source", banned)
		}
	}
	// Exactly the six original columns plus the two identity ones, in a fixed order.
	want := []string{"wait_type", "tasks", "max_wait_ms", "blocked", "head_blockers", "max_block_ms", "head_spid", "head_qhash", "maint_ops", "maint_pct", "rollback_ops", "rollback_pct"}
	if got := outputColumns(t, text); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("bb:requests columns = %v, want %v", got, want)
	}
	// The one new text output is an 18-character hash, converted, never a free string.
	if !strings.Contains(text, "CONVERT(varchar(18), SUBSTRING(MAX(") || strings.Contains(up, "NVARCHAR(") {
		t.Error("the head query hash must be the one converted varchar(18) output, no nvarchar column")
	}
	// Pairing: the session number and the hash are unpacked from the SAME MAX(...) key,
	// so they always describe one blocker. Two different keys could pair a session with
	// another session's hash.
	keys := regexp.MustCompile(`SUBSTRING\(MAX\((CASE .*? END)\), (\d), (\d)\)`).FindAllStringSubmatch(text, -1)
	if len(keys) != 2 || keys[0][1] != keys[1][1] {
		t.Fatalf("bb:requests must unpack the session and the hash from one identical MAX key, got %d keys", len(keys))
	}
	if keys[0][2] != "5" || keys[0][3] != "4" || keys[1][2] != "9" || keys[1][3] != "8" {
		t.Errorf("key offsets = (%s,%s) and (%s,%s), want session at 5 for 4 bytes and hash at 9 for 8 bytes",
			keys[0][2], keys[0][3], keys[1][2], keys[1][3])
	}
	// Check byte order in each SELECT expression, and bind each offset to its alias.
	selectList := strings.SplitN(text, "\nFROM ", 2)[0]
	for i, key := range keys {
		packed := strings.SplitN(key[1], " THEN ", 2)
		if len(packed) != 2 {
			t.Fatalf("key %d has no THEN", i)
		}
		wait := strings.Index(packed[1], "CAST(r.wait_time AS binary(4))")
		session := strings.Index(packed[1], "CAST(r.blocking_session_id AS binary(4))")
		hash := strings.Index(packed[1], "ISNULL(b.query_hash, CAST(0 AS binary(8)))")
		if wait != 0 || session <= wait || hash <= session {
			t.Errorf("key %d must start with wait time, session, then query hash", i)
		}
	}
	sessionExpr := "SUBSTRING(MAX(" + keys[0][1] + "), 5, 4) AS int) AS head_spid"
	hashExpr := "SUBSTRING(MAX(" + keys[1][1] + "), 9, 8), 1) AS head_qhash"
	if !strings.Contains(selectList, sessionExpr) || !strings.Contains(selectList, hashExpr) {
		t.Error("SELECT must map bytes 5/4 to head_spid and 9/8 to head_qhash")
	}
	// Load note: the table row says what the load is, and it is the BL-815 one.
	if statementCostBudget["bb:requests"].Load != loadRequestsBlocker {
		t.Error("bb:requests must state its BL-815 load note in statementCostBudget")
	}
	// Worst-case output bound per row: a 60-character wait type, the widest numbers and
	// the widest identity, marshalled. The per-line and per-tick caps live in
	// TestSQLBudgetAtCapPayload; this pins the single-row figure the doc quotes.
	hash := "0xFFFFFFFFFFFFFFFF"
	spid := uint32(maxSessionID)
	row := Requests{WaitType: maxWaitName, Tasks: 1<<32 - 1, MaxWaitMs: 1<<63 - 1, Blocked: 1<<32 - 1,
		HeadBlockers: 1<<32 - 1, MaxBlockMs: 1<<63 - 1, HeadSessionID: &spid, HeadQueryHash: &hash}
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	withoutID := row
	withoutID.HeadSessionID, withoutID.HeadQueryHash = nil, nil
	base, _ := json.Marshal(withoutID)
	if extra := len(data) - len(base); extra > budgetBlockerIdentityRowBytes {
		t.Errorf("the identity adds %d bytes to a row, budget is %d", extra, budgetBlockerIdentityRowBytes)
	}
	if len(data)*CapRequests > 80<<10 {
		t.Errorf("256 widest rows = %d bytes, want <= 80 KiB", len(data)*CapRequests)
	}
}
