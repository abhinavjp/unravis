package bbsql

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// requiredIDs are the seven sampler statements plus the two C8 ceiling
// control queries (BBX-5-07). The lint below runs over every entry in
// Statements (so a later fixed addition, e.g. the bb:hadr guard from
// BBX-5-14, is linted too) while this list pins the nine.
var requiredIDs = []string{"bb:requests", "bb:waits", "bb:schedulers", "bb:semaphores", "bb:tempdb", "bb:filestats", "bb:ag", "bb:hadr", "bb:ceiling_role", "bb:ceiling_perms"}

// bannedColumns are exfiltration tokens: a case-insensitive substring match
// anywhere in the text (literals included) is forbidden.
var bannedColumns = []string{
	"sql_text", "dm_exec_sql_text", "query_plan", "input_buffer", "_handle",
	"statement_", "resource_description", "program_name", "host_name", "login",
	"physical_name", "master_files", "availability_replicas", "event_data",
}

// bannedKeywords are statement/execution tokens, matched as words after string
// literals are removed. This keeps the benign wait-filter data (N'WAITFOR',
// N'SP_SERVER_DIAGNOSTICS_SLEEP') from reading as the WAITFOR statement or an
// sp_ procedure, and keeps dm_exec_* / grantee_count from reading as EXEC/GRANT.
var bannedKeywords = regexp.MustCompile(`(?i)\bEXEC|\bsp_|\bxp_|\b(?:INSERT|UPDATE|DELETE|MERGE|ALTER|CREATE|DROP|GRANT|DBCC|KILL|OPENROWSET|WAITFOR)\b`)

var stringLit = regexp.MustCompile(`'(?:[^']|'')*'`)

// bannedToken returns the first forbidden token in text, or "" when clean.
func bannedToken(text string) string {
	lower := strings.ToLower(text)
	for _, tok := range bannedColumns {
		if strings.Contains(lower, tok) {
			return tok
		}
	}
	if m := bannedKeywords.FindString(stringLit.ReplaceAllString(text, "''")); m != "" {
		return m
	}
	return ""
}

// TestLintC2 proves every statement is the C3 SET prefix + exactly one SELECT +
// its tag, with none of the banned tokens.
func TestLintC2(t *testing.T) {
	for _, id := range requiredIDs {
		if _, ok := Statements[id]; !ok {
			t.Fatalf("required statement %q is missing", id)
		}
	}
	for id, text := range Statements {
		t.Run(id, func(t *testing.T) {
			if !strings.HasPrefix(text, setPrefix) {
				t.Error("does not start with the C3 SET prefix")
			}
			if n := strings.Count(strings.ToUpper(text), "SELECT"); n != 1 {
				t.Errorf("want exactly 1 SELECT, got %d", n)
			}
			if tag := "/* unravis:" + id + " */"; !strings.Contains(text, tag) {
				t.Errorf("missing tag %q", tag)
			}
			if tok := bannedToken(text); tok != "" {
				t.Errorf("contains banned token %q", tok)
			}
		})
	}
	// The lint must have teeth: injected danger is flagged.
	for _, bad := range []string{
		setPrefix + "SELECT 1; EXEC sp_who /* unravis:bb:x */",
		setPrefix + "SELECT sql_text FROM sys.dm_exec_sql_text(0x0) /* unravis:bb:x */",
		setPrefix + "SELECT program_name FROM sys.dm_exec_sessions /* unravis:bb:x */",
		setPrefix + "SELECT 1; WAITFOR DELAY '00:00:05' /* unravis:bb:x */",
		setPrefix + "SELECT login FROM sys.syslogins /* unravis:bb:x */",
	} {
		if bannedToken(bad) == "" {
			t.Errorf("lint failed to flag dangerous text: %q", bad)
		}
	}
	if n := strings.Count(strings.ToUpper(setPrefix+"SELECT 1; SELECT 2 /* unravis:bb:x */"), "SELECT"); n == 1 {
		t.Error("lint failed to flag a second SELECT")
	}
}

// TestLintTOPCaps pins the C6 defense-in-depth TOP n on the row-returning
// statements; the reader also stops at cap+1, so the cap holds at both ends.
func TestLintTOPCaps(t *testing.T) {
	for id, want := range map[string]string{
		"bb:requests":      "SELECT TOP 257 ",
		"bb:waits":         "SELECT TOP 27 ",
		"bb:semaphores":    "SELECT TOP 17 ",
		"bb:filestats":     "SELECT TOP 257 ",
		"bb:ag":            "SELECT TOP 65 ",
		"bb:ceiling_perms": "SELECT TOP 2 ",
	} {
		if !strings.Contains(Statements[id], want) {
			t.Errorf("%s: missing %q", id, want)
		}
	}
}

// TestSemaphoresCompositeIdentity pins W11-02: bb:semaphores must project the
// numeric pool_id and order by the composite (pool_id, resource_semaphore_id),
// because resource_semaphore_id is NONUNIQUE across resource pools. The pool id
// is numeric (an id, not a pool name — C9); no pool name column may appear.
func TestSemaphoresCompositeIdentity(t *testing.T) {
	text := Statements["bb:semaphores"]
	cols := outputColumns(t, text)
	hasPool := false
	for _, c := range cols {
		if strings.EqualFold(c, "pool_id") {
			hasPool = true
		}
		if strings.Contains(strings.ToLower(c), "name") {
			t.Errorf("bb:semaphores projects a name column %q (C9: ids only)", c)
		}
	}
	if !hasPool {
		t.Errorf("bb:semaphores must project pool_id for the composite identity; cols=%v", cols)
	}
	if !strings.Contains(text, "ORDER BY pool_id, resource_semaphore_id") {
		t.Errorf("bb:semaphores must order by the composite key so the TOP cap is deterministic: %q", text)
	}
	if err := lintStatement("bb:semaphores", text); err != nil {
		t.Errorf("bb:semaphores fails the C2 grammar: %v", err)
	}
}

// TestAGLocalRowPredicate pins W11-03: bb:ag must filter to the LOCAL replica
// row (is_local = 1). The DMV returns the local database row AND its remote
// secondary copies, so without the predicate a remote replica's state is
// indistinguishable from the local one. The predicate is numeric and carries no
// replica server name; the lint enforces it mechanically.
func TestAGLocalRowPredicate(t *testing.T) {
	text := Statements["bb:ag"]
	if !strings.Contains(text, "WHERE is_local = 1") {
		t.Errorf("bb:ag must carry the fixed local-row predicate: %q", text)
	}
	for _, banned := range []string{"availability_replicas", "replica_server_name", "server_name", "is_primary_replica"} {
		if strings.Contains(strings.ToLower(text), banned) {
			t.Errorf("bb:ag carries forbidden replica-identity token %q", banned)
		}
	}
	if err := lintStatement("bb:ag", text); err != nil {
		t.Errorf("bb:ag fails the C2 grammar: %v", err)
	}
	// The lint has teeth: dropping the local predicate is refused at init.
	noLocal := strings.Replace(text, "WHERE is_local = 1\n", "", 1)
	if err := lintStatement("bb:ag", noLocal); err == nil {
		t.Error("lint accepted bb:ag without the local-row predicate (remote rows would be sampled)")
	}
	// A renamed/NULL-tolerant predicate is not the fixed local filter.
	for _, mut := range []string{
		strings.Replace(text, "is_local = 1", "is_local = 0", 1),
		strings.Replace(text, "is_local = 1", "is_local IS NOT NULL", 1),
	} {
		if err := lintStatement("bb:ag", mut); err == nil {
			t.Errorf("lint accepted a non-local predicate mutant: %q", mut)
		}
	}
}

// TestAllowlistExact proves IsAllowed accepts each constant and refuses any
// mutation (added space, token, newline, case change, or a second SELECT).
func TestAllowlistExact(t *testing.T) {
	for id, text := range Statements {
		if !IsAllowed(text) {
			t.Fatalf("IsAllowed false for allowlisted %q", id)
		}
		for _, m := range []string{text + " ", " " + text, text + "\n", text + "; SELECT 1", text + " EXEC xp_cmdshell", strings.ToUpper(text)} {
			if IsAllowed(m) {
				t.Fatalf("IsAllowed true for a mutation of %q: %q", id, m)
			}
		}
	}
	if IsAllowed("") || IsAllowed(setPrefix) {
		t.Fatal("IsAllowed true for empty text or the bare prefix")
	}
}

// TestUnknownStatementRefused proves Statement never builds or returns a query
// for an id outside the allowlist.
func TestUnknownStatementRefused(t *testing.T) {
	for _, id := range []string{"bb:evil", "", "bb:requests ", "BB:REQUESTS", "requests", "bb:requests; DROP TABLE x", "'; --"} {
		if text, ok := Statement(id); ok || text != "" {
			t.Fatalf("Statement(%q) = (%q, %v); want (\"\", false)", id, text, ok)
		}
	}
}

// fakeQueryer records every text sent to it.
type fakeQueryer struct{ sent []string }

func (f *fakeQueryer) Query(_ context.Context, text string) error {
	f.sent = append(f.sent, text)
	return nil
}

// sendByID models the runner's only send path: look up the fixed statement,
// refuse unknown ids, and re-check the allowlist before sending.
func sendByID(ctx context.Context, q *fakeQueryer, id string) bool {
	text, ok := Statement(id)
	if !ok || !IsAllowed(text) {
		return false
	}
	return q.Query(ctx, text) == nil
}

// TestFakeQueryerOnlyAllowlisted proves nothing outside the allowlist is ever
// sent, and that Statement never yields a non-allowlisted text.
func TestFakeQueryerOnlyAllowlisted(t *testing.T) {
	ctx := context.Background()
	q := &fakeQueryer{}
	for id := range Statements {
		if !sendByID(ctx, q, id) {
			t.Fatalf("sendByID refused allowlisted id %q", id)
		}
	}
	for _, text := range q.sent {
		if !IsAllowed(text) {
			t.Fatalf("non-allowlisted text sent: %q", text)
		}
	}
	before := len(q.sent)
	if sendByID(ctx, q, "bb:evil") || len(q.sent) != before {
		t.Fatal("an unknown id caused a send")
	}
	for id := range Statements {
		if text, ok := Statement(id); !ok || !IsAllowed(text) {
			t.Fatalf("Statement(%q) returned a non-allowlisted text", id)
		}
	}
}

var aliasRe = regexp.MustCompile(`(?i)\bAS\s+([A-Za-z_][A-Za-z0-9_]*)\s*$`)
var identRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*$`)

// outputColumns extracts the result column names of the single SELECT (the
// alias when present, else the trailing identifier), splitting only on commas
// at paren depth 0 so expressions like COUNT(DISTINCT CASE ...) stay intact.
func outputColumns(t *testing.T, text string) []string {
	t.Helper()
	up := strings.ToUpper(text)
	si := strings.Index(up, "SELECT")
	if si < 0 {
		t.Fatal("no SELECT found")
	}
	rest := up[si+len("SELECT"):]
	fi := strings.Index(rest, "FROM")
	if fi < 0 {
		// FROM-less control SELECT (bb:ceiling_role): the column list runs
		// to the tag comment instead of a FROM clause.
		fi = strings.Index(rest, "/*")
		if fi < 0 {
			fi = len(rest)
		}
	}
	list := text[si+len("SELECT") : si+len("SELECT")+fi]
	var cols []string
	depth, start := 0, 0
	flush := func(end int) {
		part := strings.TrimSpace(list[start:end])
		start = end + 1
		if part == "" {
			return
		}
		if m := aliasRe.FindStringSubmatch(part); m != nil {
			cols = append(cols, m[1])
		} else if m := identRe.FindStringSubmatch(part); m != nil {
			cols = append(cols, m[1])
		} else {
			t.Fatalf("cannot parse an output column from %q", part)
		}
	}
	for i, r := range list {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				flush(i)
			}
		}
	}
	flush(len(list))
	return cols
}

// TestNoBannedTokenInOutput proves the OUTPUT column names carry no session,
// login, host, program, resource, path, handle, offset or replica-server data.
func TestNoBannedTokenInOutput(t *testing.T) {
	banned := []string{
		"session_id", "login", "program_name", "host_name", "resource_description",
		"physical_name", "sql_text", "query_plan", "sql_handle", "plan_handle",
		"statement_start_offset", "statement_end_offset", "replica_server_name", "server_name",
	}
	for id, text := range Statements {
		cols := outputColumns(t, text)
		if len(cols) == 0 {
			t.Fatalf("%q: no output columns parsed", id)
		}
		for _, c := range cols {
			lc := strings.ToLower(c)
			for _, b := range banned {
				if strings.Contains(lc, b) {
					t.Errorf("%q: output column %q contains banned %q", id, c, b)
				}
			}
		}
	}
}

// sentinelRow lists the sample statements that must fetch cap+1 rows so an
// over-cap result is observable as truncated.
var sentinelRow = map[string]bool{
	"bb:requests": true, "bb:waits": true, "bb:semaphores": true,
	"bb:filestats": true, "bb:ag": true,
}

// topRe finds the C6 row cap written into the SQL text itself.
var topRe = regexp.MustCompile(`(?i)\bTOP ([0-9]+)\b`)

// TestEveryStatementHasItsOwnRowCap proves L9 of the wave-10 review: the C6 cap
// a reader stops at comes from statementCap, and the SQL carries its own TOP n,
// so the two must agree for every allowlisted statement. An entry missing from
// statementCap silently falls to the default of 1 - which for a row-returning
// sampler means the sample is truncated to one row and nobody notices - so this
// test fails on that, and fails on a TOP n that disagrees with the Go cap.
func TestEveryStatementHasItsOwnRowCap(t *testing.T) {
	if len(Statements) != len(requiredIDs) {
		t.Fatalf("allowlist has %d entries but requiredIDs pins %d", len(Statements), len(requiredIDs))
	}
	for id, text := range Statements {
		m := topRe.FindStringSubmatch(text)
		rowCap := statementCap(text)
		if m == nil {
			// No TOP is only honest when the statement answers with exactly one
			// row by construction: a SUM with no GROUP BY (so the aggregate is
			// the whole reply) or a scalar select that reads no table at all.
			// Anything else with a FROM and no TOP could return any number of
			// rows, and the reader would silently keep one.
			if strings.Contains(text, " FROM ") && !strings.Contains(text, "SUM(") {
				t.Errorf("%q: no TOP n, so its row count is not bounded in SQL", id)
			}
			if strings.Contains(text, "GROUP BY") {
				t.Errorf("%q: grouped select without TOP n can return any number of rows", id)
			}
			if rowCap != CapSingleRow {
				t.Errorf("%q: cap-less statement gets %d, want %d", id, rowCap, CapSingleRow)
			}
			continue
		}
		top, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("%q: unreadable TOP %q", id, m[1])
		}
		// A sample statement must fetch one row MORE than it keeps, or the
		// n+1 witness can never arrive and an over-cap result looks complete
		// (W8-05/W11-06). Control statements are refusal checks, not samples,
		// and keep TOP == cap.
		want := rowCap
		if sentinelRow[id] {
			want = rowCap + 1
		}
		if top != want {
			t.Errorf("%q: TOP %d in SQL but the reader keeps %d (want TOP %d) - the query and the reader disagree", id, top, rowCap, want)
		}
		if strings.Count(text, "TOP ") != 1 {
			t.Errorf("%q: more than one TOP n, so the reader cap cannot be proven", id)
		}
	}
}

// TestPlanHashLintException pins both the allowed fragments and the original
// query-plan ban, including modifiers next to the approved identifier.
func TestPlanHashLintException(t *testing.T) {
	if err := lintStatement("bb:qhash", stmtQHash); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{
		"query_plan_hash", "query_plan", "query_plan_text", "dm_exec_query_plan",
		"dm_exec_text_query_plan", "dm_exec_query_plan_stats", "QUERY_PLAN", "QuErY_PlAn_TeXt",
		"query_plan_hash_x", "Query_Plan_Hash_X", "dm_exec_query_plan_hash", "query_plan_hash$ext",
	} {
		t.Run(col, func(t *testing.T) {
			other := setPrefix + "SELECT TOP 1 " + col + " FROM sys.dm_exec_query_stats /* unravis:bb:other */"
			withExtra := strings.Replace(stmtQHash, "SUM(execution_count)", col+", SUM(execution_count)", 1)
			for id, sql := range map[string]string{"bb:other": other, "bb:qhash": withExtra} {
				if err := lintStatement(id, sql); err == nil || !strings.Contains(err.Error(), "banned column token") {
					t.Errorf("%s accepted an extra %s reference or failed for the wrong reason: %v", id, col, err)
				}
			}
		})
	}
	for _, sql := range []string{
		strings.Replace(stmtQHash, "query_plan_hash, 1", "query_plan_hash_x, 1", 1),
		strings.Replace(stmtQHash, "query_plan_hash\n", "query_plan_hash_x\n", 1),
		strings.Replace(stmtQHash, "unravis:bb:qhash", "unravis:bb:other", 1),
	} {
		if lintStatement("bb:qhash", sql) == nil || lintStatement("bb:other", sql) == nil || IsAllowed(sql) {
			t.Error("a changed hash fragment or tag passed the send policy")
		}
	}
}

func TestDeadlockFileSourceIsPinned(t *testing.T) {
	if err := lintStatement("bb:deadlocks", stmtDeadlocks); err != nil || !IsAllowed(stmtDeadlocks) {
		t.Fatalf("reviewed deadlock statement refused: %v", err)
	}
	if got := outputColumns(t, stmtDeadlocks); strings.Join(got, ",") != "timestamp_utc,deadlock_count" {
		t.Fatalf("unexpected projection: %v", got)
	}
	for _, tc := range []struct{ name, id, old, replacement string }{
		{"retagged", "bb:other", "unravis:bb:deadlocks", "unravis:bb:other"},
		{"event body", "bb:deadlocks", "TOP 33 timestamp_utc", "TOP 33 event_data"},
		{"wildcard projection", "bb:deadlocks", "timestamp_utc, CAST(1 AS int) AS deadlock_count", "*"},
		{"wrong file", "bb:deadlocks", "system_health*.xel", "other*.xel"},
		{"different event", "bb:deadlocks", "xml_deadlock_report", "sql_statement_completed"},
		{"larger cap", "bb:deadlocks", "TOP 33", "TOP 34"},
		{"changed sort", "bb:deadlocks", "DESC", "ASC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql := strings.Replace(stmtDeadlocks, tc.old, tc.replacement, 1)
			if lintStatement(tc.id, sql) == nil || IsAllowed(sql) {
				t.Error("a mutation passed the file source pin")
			}
		})
	}
}

// TestLintFragmentsBelongToTwoReviewedStatements keeps the substring ban exact:
// only the text statement and the plan fingerprint of bb:qhash name a carve-out,
// and bb:qhash may carve out nothing but its two reviewed fragments.
func TestLintFragmentsBelongToTheReviewedStatements(t *testing.T) {
	for id, frags := range extraLintFrags {
		if len(frags) == 0 {
			continue
		}
		if id != "bb:qtext" && id != "bb:qhash" && id != "bb:qobject" {
			t.Errorf("%s carries a lint carve-out", id)
		}
	}
	if got := extraLintFrags["bb:qhash"]; !slices.Equal(got, []string{qPlanProjection, qPlanGroup}) {
		t.Errorf("bb:qhash fragments are %q", got)
	}
	// The plan fingerprint fragments do not travel to the text statement, and
	// the text fragments do not travel to bb:qhash.
	withPlan := strings.Replace(stmtQText, "SELECT TOP 41", "SELECT TOP 41 query_plan_hash,", 1)
	if err := lintStatement("bb:qtext", withPlan); err == nil {
		t.Error("the text statement accepted query_plan_hash")
	}
	// Repeating an approved fragment is refused: each one is removed once.
	for name, sql := range map[string]string{
		"projection twice": strings.Replace(stmtQHash, "SUM(execution_count)", qPlanProjection+"\n  SUM(execution_count)", 1),
		"group twice":      strings.Replace(stmtQHash, qPlanGroup, qPlanGroup+qPlanGroup, 1),
		"in the order by":  strings.Replace(stmtQHash, "ORDER BY SUM", "ORDER BY query_plan_hash, SUM", 1),
		"in a where":       strings.Replace(stmtQHash, "WHERE query_hash IS NOT NULL", "WHERE query_hash IS NOT NULL AND query_plan_hash IS NOT NULL", 1),
	} {
		if sql == stmtQHash {
			t.Fatalf("%s: mutation did not apply", name)
		}
		if err := lintStatement("bb:qhash", sql); err == nil {
			t.Errorf("%s passed the lint", name)
		}
	}
}

// TestLintNeverAllowsEventBodies makes "never select event_data" a mechanical
// rule, apart from the exact-text pin of bb:deadlocks.
func TestLintNeverAllowsEventBodies(t *testing.T) {
	for id, text := range statements {
		if strings.Contains(strings.ToLower(text), "event_data") {
			t.Errorf("%s names event_data", id)
		}
	}
	for _, col := range []string{"event_data", "EVENT_DATA", "CAST(event_data AS xml)", "Event_Data"} {
		sql := strings.Replace(stmtDeadlocks, "timestamp_utc, CAST", col+", CAST", 1)
		sql = strings.Replace(sql, "unravis:bb:deadlocks", "unravis:bb:other", 1)
		// Under another id the pin is not what refuses it: the banned token is.
		if err := lintStatementFrags("bb:other", sql, nil); err == nil || !strings.Contains(err.Error(), "banned column token") {
			t.Errorf("%s under another id: %v", col, err)
		}
		if lintStatement("bb:deadlocks", strings.Replace(sql, "unravis:bb:other", "unravis:bb:deadlocks", 1)) == nil || IsAllowed(sql) {
			t.Errorf("%s passed for bb:deadlocks", col)
		}
	}
}

// TestDeadlockFileSourceBelongsToOneStatement: the file function can read any
// path, so it is refused for every other id and in every other shape.
func TestDeadlockFileSourceBelongsToOneStatement(t *testing.T) {
	for _, id := range []string{"bb:other", "bb:qhash", "bb:health", "bb:waits", ""} {
		sql := strings.Replace(stmtDeadlocks, "unravis:bb:deadlocks", "unravis:"+id, 1)
		if err := lintStatementFrags(id, sql, nil); err == nil {
			t.Errorf("id %q may read the event file", id)
		}
	}
	for name, src := range map[string]string{
		"other path":     "sys.fn_xe_file_target_read_file(N'C:/secret/*.xel', NULL, NULL, NULL)",
		"other wildcard": "sys.fn_xe_file_target_read_file(N'*.xel', NULL, NULL, NULL)",
		"metadata file":  "sys.fn_xe_file_target_read_file(N'system_health*.xel', N'system_health*.xem', NULL, NULL)",
		"offset":         "sys.fn_xe_file_target_read_file(N'system_health*.xel', NULL, N'x', 1)",
		"upper case":     "SYS.FN_XE_FILE_TARGET_READ_FILE(N'system_health*.xel', NULL, NULL, NULL)",
		"a dmv":          "sys.dm_xe_sessions",
		"two sources":    deadlockSource + ", sys.dm_os_wait_stats",
	} {
		sql := strings.Replace(stmtDeadlocks, deadlockSource, src, 1)
		if lintStatement("bb:deadlocks", sql) == nil || IsAllowed(sql) {
			t.Errorf("%s passed", name)
		}
	}
}

// TestEventFileFunctionsNeverReachAnotherStatement: a second extra could
// register a source that differs from the pinned one by a byte (another
// wildcard or path, an alias, a different case, extra whitespace) and select
// event_data or file_name from it. The lint refuses the file, trace, audit and
// log functions and the file tokens in every statement but the pinned
// bb:deadlocks text, whatever the id, source or select list.
func TestEventFileFunctionsNeverReachAnotherStatement(t *testing.T) {
	sources := map[string]string{
		"same source":    deadlockSource,
		"wildcard":       "sys.fn_xe_file_target_read_file(N'*.xel', NULL, NULL, NULL)",
		"other path":     "sys.fn_xe_file_target_read_file(N'C:/secret/x.xel', NULL, NULL, NULL)",
		"upper case":     "SYS.FN_XE_FILE_TARGET_READ_FILE(N'system_health*.xel', NULL, NULL, NULL)",
		"mixed case":     "sys.Fn_Xe_File_Target_Read_File(N'system_health*.xel', NULL, NULL, NULL)",
		"alias":          deadlockSource + " AS f",
		"alias keyword":  deadlockSource + " f",
		"no schema":      "fn_xe_file_target_read_file(N'*.xel', NULL, NULL, NULL)",
		"spaced":         "sys.fn_xe_file_target_read_file (N'system_health*.xel', NULL, NULL, NULL)",
		"xem metadata":   "sys.fn_xe_file_target_read_file(N'system_health*.xel', N'system_health*.xem', NULL, NULL)",
		"audit file":     "sys.fn_get_audit_file(N'*.sqlaudit', NULL, NULL)",
		"trace":          "sys.fn_trace_gettable(N'x.trc', DEFAULT)",
		"log":            "sys.fn_dblog(NULL, NULL)",
		"dump log":       "sys.fn_dump_dblog(NULL, NULL, N'DISK', 1, N'x.bak')",
		"other xe fn":    "sys.fn_xe_file_target_read_file_x(N'x', NULL, NULL, NULL)",
		"other xe fn 2":  "sys.fn_xe_telemetry_blob_target_read_file(N'x', NULL, NULL, NULL)",
		"other id again": deadlockSource,
	}
	lists := map[string]string{
		"TOP star":        "TOP 5 *",
		"star":            "*",
		"timestamp only":  "TOP 5 timestamp_utc",
		"file_name":       "TOP 5 file_name",
		"upper file_name": "TOP 5 FILE_NAME",
		"event_data":      "TOP 5 event_data",
		"alias star":      "TOP 5 f.*",
	}
	for sname, src := range sources {
		for lname, list := range lists {
			for _, id := range []string{"bb:other", "bb:deadlocks2", "bb:qhash", ""} {
				sql := setPrefix + "SELECT " + list + "\nFROM " + src + "\nORDER BY 1 /* unravis:" + id + " */"
				if err := lintStatementFrags(id, sql, nil); err == nil {
					t.Errorf("%s / %s / id %q passed the lint", sname, lname, id)
				}
			}
			// The same text under bb:deadlocks is not the pinned statement.
			sql := setPrefix + "SELECT " + list + "\nFROM " + src + "\nORDER BY 1 /* unravis:bb:deadlocks */"
			if err := lintStatement("bb:deadlocks", sql); err == nil {
				t.Errorf("%s / %s passed under bb:deadlocks", sname, lname)
			}
		}
	}
}

// TestEventFileFunctionFailsEvenWithAnApprovedSource: registering the source in
// the approved list, as an extra does, must not let another statement use it.
func TestEventFileFunctionFailsEvenWithAnApprovedSource(t *testing.T) {
	src := "sys.fn_xe_file_target_read_file(N'x', NULL, NULL, NULL)"
	had := lintApprovedFrom[src]
	lintApprovedFrom[src] = true
	defer func() {
		if !had {
			delete(lintApprovedFrom, src)
		}
	}()
	sql := setPrefix + "SELECT TOP 5 * FROM " + src + " /* unravis:bb:other */"
	err := lintStatementFrags("bb:other", sql, nil)
	if err == nil || !strings.Contains(err.Error(), "banned file or log function") {
		t.Fatalf("approved wildcard source accepted or refused for the wrong reason: %v", err)
	}
}

// TestFileTokensAndPinExemption: file_name and .xel are banned substrings; only
// the pinned bb:deadlocks text may carry ".xel" and nothing carries file_name.
func TestFileTokensAndPinExemption(t *testing.T) {
	for _, tok := range []string{"file_name", ".xel"} {
		if !slices.Contains(lintBannedColumns, tok) {
			t.Errorf("%q is not a banned substring", tok)
		}
	}
	for id, text := range statements {
		low := strings.ToLower(text)
		if strings.Contains(low, "file_name") {
			t.Errorf("%s names file_name", id)
		}
		if id != lintDeadlocksID && (strings.Contains(low, ".xel") || strings.Contains(low, "fn_xe_")) {
			t.Errorf("%s names an event file", id)
		}
	}
	if err := lintStatement(lintDeadlocksID, stmtDeadlocks); err != nil {
		t.Fatalf("pinned statement refused: %v", err)
	}
	// The exemption is the exact pinned text, not the id: any edit is refused.
	for _, edit := range []struct{ old, repl string }{
		{"timestamp_utc, CAST", "file_name, CAST"},
		{"TOP 33 timestamp_utc", "TOP 33 file_name"},
		{"ORDER BY timestamp_utc", "ORDER BY file_name"},
	} {
		sql := strings.Replace(stmtDeadlocks, edit.old, edit.repl, 1)
		if sql == stmtDeadlocks || lintStatement(lintDeadlocksID, sql) == nil || IsAllowed(sql) {
			t.Errorf("edited pinned statement %q passed", edit.repl)
		}
	}
	// A harmless statement mentioning .xel as a literal is refused elsewhere.
	other := setPrefix + "SELECT TOP 1 wait_type FROM sys.dm_os_wait_stats WHERE wait_type = N'a.xel' /* unravis:bb:other */"
	if err := lintStatementFrags("bb:other", other, nil); err == nil || !strings.Contains(err.Error(), "banned column token") {
		t.Errorf(".xel literal in another statement: %v", err)
	}
	fn := setPrefix + "SELECT TOP 1 wait_type FROM sys.dm_os_wait_stats WHERE wait_type = N'FN_DBLOG' /* unravis:bb:other */"
	if err := lintStatementFrags("bb:other", fn, nil); err == nil {
		t.Error("fn_dblog literal in another statement passed")
	}
}

// TestBareStarSelectListIsRefused: SELECT * variants are refused, while
// COUNT(*) and multiplication still pass the lexer-based check.
func TestBareStarSelectListIsRefused(t *testing.T) {
	mk := func(list string) string {
		return setPrefix + "SELECT " + list + " FROM sys.dm_os_wait_stats /* unravis:bb:other */"
	}
	for _, list := range []string{
		"*", "TOP 5 *", "top 5 *", "DISTINCT *", "TOP 5 PERCENT *", "wait_type, *", "w.*", "TOP 5 w.*",
		"ALL *", "TOP 5 WITH TIES *",
	} {
		err := lintStatementFrags("bb:other", mk(list), nil)
		if err == nil || !strings.Contains(err.Error(), "bare *") {
			t.Errorf("%q: %v", list, err)
		}
	}
	for _, list := range []string{"COUNT(*) AS n", "wait_type, COUNT(*) AS n", "waiting_tasks_count * 2 AS d", "(waiting_tasks_count + 1) * 2 AS d", "2 * waiting_tasks_count AS d"} {
		if err := lintStatementFrags("bb:other", mk(list), nil); err != nil {
			t.Errorf("%q refused: %v", list, err)
		}
	}
}
