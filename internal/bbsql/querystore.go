// querystore.go: kind "querystore", the heaviest plans of each user database's Query Store (BL-1172 item 9b, design and review in
// docs/blackbox/QUERY-STORE-DESIGN.md). Numbers only: a database is its database_id, a query its query_hash, a plan its plan_id.
//
// It is not a Sampler. Query Store views describe only the database a session is in, so each database needs its own connection, and
// the rules of a sampler (one connection, one statement, a failure that can reach State) would be wrong here:
//
//   - Off unless the owner sets sql.queryStore (Runner.QueryStore). No profile turns it on and it is not a selectable extra.
//   - A database name is read by the discovery statement and lives only in memory. It reaches the driver as the typed field
//     msdsn.Config.Database, never as part of a DSN or a statement, and it is in no record, log line, status or error. The session then
//     has to answer with the DB_ID() that discovery saw, or nothing is read.
//   - Every database proves its own rights ceiling (bb:qsceiling) before Query Store is touched. A login that holds more than the
//     listed read rights there is not used there; the other databases go on.
//   - A failure here never goes through Runner.fail: a database that refuses the login must not switch off SQL recording. Each
//     database backs off by itself.
//   - One database per tick, after every other sample, under its own deadline. The main connection stays open and idle meanwhile, so
//     there are at most two sessions and one running statement.
package bbsql

import (
	"context"
	"errors"
	"reflect"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	queryStoreKind = "querystore"

	// CapQueryStoreDBs is how many databases one round covers (TOP 65, keeps 64); CapQueryStorePlans how many plans one database gives.
	CapQueryStoreDBs   = 64
	CapQueryStorePlans = 20

	// queryStoreRound is how often a round over the databases may start; a round reads one database per tick.
	queryStoreRound = 5 * time.Minute
	// queryStoreBudget is the whole wall time of one database (connect, rights, state, data), apart from the tick's own budget.
	queryStoreBudget = 6 * time.Second

	queryStoreBackoffMax    = 6 * time.Hour
	queryStoreRightsBackoff = time.Hour

	// queryStoreMinDB is the first user database id; 1 to 4 are the system databases. database ids are smallint.
	queryStoreMinDB = 5
	queryStoreMaxDB = 32767

	queryStoreSource = "sys.query_store_runtime_stats AS rs JOIN sys.query_store_plan AS p ON p.plan_id = rs.plan_id JOIN sys.query_store_query AS q ON q.query_id = p.query_id"
)

// A database the login cannot open is listed last and only counted, so "no access" is told apart from "Query Store is on nowhere".
const stmtQueryStoreDBs = setPrefix + `SELECT TOP 65 database_id, name, HAS_DBACCESS(name) AS qs_access
FROM sys.databases
WHERE state = 0 AND database_id > 4 AND is_query_store_on = 1 AND is_auto_close_on = 0
ORDER BY HAS_DBACCESS(name) DESC, database_id /* unravis:bb:qsdbs */`

// The permission list is the effective one (roles, groups and public included, denials taken out). A name outside the list, a NULL
// name, an empty list or an unreadable flag all refuse the database.
const stmtQueryStoreCeiling = setPrefix + `SELECT DB_ID() AS qs_db, IS_ROLEMEMBER(N'db_owner') AS qs_owner,
  CASE WHEN COUNT(*) = 0 THEN 1 ELSE 0 END AS qs_perm_empty,
  SUM(CASE WHEN permission_name IN (N'CONNECT', N'VIEW DATABASE STATE', N'VIEW DATABASE PERFORMANCE STATE', N'VIEW ANY COLUMN ENCRYPTION KEY DEFINITION', N'VIEW ANY COLUMN MASTER KEY DEFINITION') THEN 0 ELSE 1 END) AS qs_perm_outside
FROM sys.fn_my_permissions(NULL, N'DATABASE') /* unravis:bb:qsceiling */`

const stmtQueryStoreState = setPrefix + `SELECT DB_ID() AS database_id, actual_state, readonly_reason, current_storage_size_mb, max_storage_size_mb
FROM sys.database_query_store_options /* unravis:bb:qsstate */`

// Durations are microseconds. The averages are weighted by executions over the intervals that had one in the last hour. qs_plans counts
// the plans of the same query that ran in that time (a window over the grouped rows, so there is no second SELECT).
const stmtQueryStore = setPrefix + `SELECT TOP 21 DB_ID() AS database_id, CONVERT(varchar(18), q.query_hash, 1) AS qhash, p.plan_id AS qs_plan_id,
  CAST(p.is_forced_plan AS int) AS qs_forced, ISNULL(p.last_force_failure_reason, 0) AS qs_force_fail,
  COUNT(*) OVER (PARTITION BY q.query_id) AS qs_plans,
  SUM(rs.count_executions) AS qs_execs,
  CAST(SUM(rs.avg_duration * rs.count_executions) / NULLIF(SUM(rs.count_executions), 0) AS bigint) AS qs_avg_us,
  MAX(rs.max_duration) AS qs_max_us,
  CAST(SUM(rs.avg_cpu_time * rs.count_executions) / NULLIF(SUM(rs.count_executions), 0) AS bigint) AS qs_cpu_avg_us,
  MAX(rs.max_cpu_time) AS qs_cpu_max_us,
  DATEDIFF_BIG(second, CAST(N'1970-01-01T00:00:00+00:00' AS datetimeoffset), MAX(rs.last_execution_time)) AS qs_last_exec
FROM ` + queryStoreSource + `
WHERE rs.last_execution_time > DATEADD(hour, -1, SYSDATETIMEOFFSET()) AND q.is_internal_query = 0
GROUP BY q.query_id, q.query_hash, p.plan_id, p.is_forced_plan, p.last_force_failure_reason
ORDER BY MAX(rs.max_duration) DESC, p.plan_id
OPTION (MAXDOP 1) /* unravis:bb:querystore */`

// The outcomes of one visit to one database: a closed set, so a reader can say why a database has no plans.
const (
	QueryStoreRead         = "read"
	QueryStoreOff          = "off"   // Query Store is off in that database
	QueryStoreError        = "error" // Query Store reports itself in an error state
	QueryStoreTooMany      = "too-many-rights"
	QueryStoreNoPermission = "no-permission"
	QueryStoreCannotOpen   = "cannot-open"   // the login was refused there, the name is not usable, or another database answered
	QueryStoreNotSupported = "not-supported" // the server lacks a view or column
	QueryStoreTimeout      = "timeout"
	QueryStoreFailed       = "failed"
)

// The values of sys.database_query_store_options.actual_state.
const (
	queryStoreStateOff      = 0
	queryStoreStateReadOnly = 1
	queryStoreStateOn       = 2
	queryStoreStateError    = 3
	queryStoreStateCapture  = 4 // a readable copy that sends its captures to the primary (SQL Server 2022)
)

// QueryStore is one line of kind "querystore": one visit to one database. The key of a plan is (DatabaseID, PlanID).
type QueryStore struct {
	DatabaseID uint32 `json:"databaseId"`
	Outcome    string `json:"qsOutcome"`
	// State and what follows are set once the options were read. ReadOnlyReason is the server's own bit mask.
	State          *uint8           `json:"qsState,omitempty"`
	ReadOnlyReason *int64           `json:"qsReadOnlyReason,omitempty"`
	UsedMB         *int64           `json:"qsUsedMb,omitempty"`
	MaxMB          *int64           `json:"qsMaxMb,omitempty"`
	Plans          []QueryStorePlan `json:"qsPlans,omitempty"`
}

// QueryStorePlan is one plan of one query. Durations are microseconds, LastExec is seconds since 1970 (UTC).
type QueryStorePlan struct {
	QHash     string `json:"qHash"`
	PlanID    int64  `json:"qsPlanId"`
	Forced    uint8  `json:"qsForced"`
	ForceFail int64  `json:"qsForceFail"` // last_force_failure_reason, 0 when forcing never failed
	PlanCount int64  `json:"qsPlanCount"` // plans of the same query that ran in the last hour, this one included
	Execs     int64  `json:"qsExecs"`
	AvgUs     int64  `json:"qsAvgUs"`
	MaxUs     int64  `json:"qsMaxUs"`
	CPUAvgUs  int64  `json:"qsCpuAvgUs"`
	CPUMaxUs  int64  `json:"qsCpuMaxUs"`
	LastExec  int64  `json:"qsLastExec"`
}

type queryStoreRow struct {
	DatabaseID uint32 `json:"databaseId"`
	QueryStorePlan
}

type queryStoreOptions struct {
	DatabaseID     uint32 `json:"databaseId"`
	State          *uint8 `json:"qsState"`
	ReadOnlyReason *int64 `json:"qsReadOnlyReason"`
	UsedMB         *int64 `json:"qsUsedMb"`
	MaxMB          *int64 `json:"qsMaxMb"`
}

var errQueryStoreRow = errors.New("bbsql: invalid Query Store row")

// queryStoreMaxEpoch is 2100-01-01: a later execution time is not a reading.
const queryStoreMaxEpoch = 4102444800

func validQueryStorePlan(p QueryStorePlan) bool {
	return qHashRe.MatchString(p.QHash) && p.PlanID > 0 && p.Forced <= 1 && p.ForceFail >= 0 && p.PlanCount >= 1 && p.Execs >= 1 &&
		p.AvgUs >= 0 && p.MaxUs >= 0 && p.CPUAvgUs >= 0 && p.CPUMaxUs >= 0 && p.LastExec > 0 && p.LastExec < queryStoreMaxEpoch
}

// ValidQueryStore says whether q is a line the writer could have stored: a user database id, an outcome of the closed set, options
// that fit the outcome, and plans (only beside "read") that are each in bounds and named once. The writer checks its own line with it.
func ValidQueryStore(q QueryStore) bool {
	if q.DatabaseID < queryStoreMinDB || q.DatabaseID > queryStoreMaxDB || len(q.Plans) > CapQueryStorePlans {
		return false
	}
	if q.State != nil && *q.State > queryStoreStateCapture {
		return false
	}
	for _, n := range []*int64{q.ReadOnlyReason, q.UsedMB, q.MaxMB} {
		if n != nil && (*n < 0 || q.State == nil) {
			return false
		}
	}
	switch q.Outcome {
	case QueryStoreRead:
		if q.State == nil || *q.State == queryStoreStateOff || *q.State == queryStoreStateError {
			return false
		}
	case QueryStoreOff:
		if q.State == nil || *q.State != queryStoreStateOff {
			return false
		}
	case QueryStoreError:
		if q.State == nil || *q.State != queryStoreStateError {
			return false
		}
	case QueryStoreTooMany, QueryStoreNoPermission, QueryStoreCannotOpen, QueryStoreNotSupported, QueryStoreTimeout, QueryStoreFailed:
	default:
		return false
	}
	if q.Outcome != QueryStoreRead && len(q.Plans) > 0 {
		return false
	}
	seen := make(map[int64]bool, len(q.Plans))
	for _, p := range q.Plans {
		if !validQueryStorePlan(p) || seen[p.PlanID] {
			return false
		}
		seen[p.PlanID] = true
	}
	return true
}

// ConnectDatabaseFunc opens a second connection whose database is the given name. The seam lets a test see which name was asked for.
type ConnectDatabaseFunc func(ctx context.Context, cfg ConnConfig, database string) (Queryer, func() error, error)

// queryStoreDB is one discovered database. name stays in memory: it is handed to the connect seam and to nothing else.
type queryStoreDB struct {
	id   uint32
	name string
}

type queryStoreBackoff struct {
	fails int
	until time.Time
}

// queryStoreRun is the state of the rounds. It is not part of State.
type queryStoreRun struct {
	queue     []queryStoreDB
	nextRound time.Time
	fails     int // discovery failures in a row
	off       bool
	// none: the last discovery found no database to read. shut: it found some with Query Store on, but the login can open none.
	none, shut bool
	back       map[uint32]queryStoreBackoff
}

// waiting says whether t is still ahead of now. A time further ahead than any delay in use was left by a clock that moved back.
func waiting(t, now time.Time) bool { return t.After(now) && t.Sub(now) <= queryStoreBackoffMax }

func queryStoreDelay(fails int) time.Duration {
	return min(queryStoreRound<<uint(min(fails, 8)), queryStoreBackoffMax)
}

// usableDatabaseName says whether the driver can carry name in its login packet exactly as the server gave it. The driver counts
// runes where the protocol counts UTF-16 units, so a rune above U+FFFF would make it send a wrong length.
func usableDatabaseName(name string) bool {
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 128 || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if r > 0xFFFF || r == utf8.RuneError || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// tickQueryStore reads at most one database. The only error it returns is a failed write of the sample file.
func (r *Runner) tickQueryStore(parent context.Context, now time.Time) error {
	if !r.QueryStore || r.queryStore.off || !r.connected || parent.Err() != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, queryStoreBudget)
	defer cancel()
	run := &r.queryStore
	if len(run.queue) == 0 {
		if waiting(run.nextRound, now) {
			return nil
		}
		started := time.Now()
		r.discoverQueryStore(ctx, parent, now)
		if time.Since(started) > queryStoreBudget/3 {
			return nil // a slow list leaves too little time: the first database waits for the next tick, with a whole budget of its own
		}
	}
	for len(run.queue) > 0 {
		db := run.queue[0]
		run.queue = run.queue[1:]
		if waiting(run.back[db.id].until, now) {
			continue
		}
		return r.visitQueryStore(ctx, parent, db, now)
	}
	return nil
}

func (r *Runner) discoverQueryStore(ctx, parent context.Context, now time.Time) {
	run := &r.queryStore
	dbs, shut, more, err := queryStoreDatabases(ctx, r.q)
	if err != nil {
		if parent.Err() != nil {
			return
		}
		code := Classify(err).Code
		if code == CodeTimeout { // the timeout closed the main connection: reconnect the normal way on the next tick
			r.dropConn()
			r.breakContinuity()
		}
		r.logf("querystore: databases: %s", code)
		if code == CodeNotSupported { // before SQL Server 2016 there is no Query Store
			run.off = true
			return
		}
		run.fails++
		run.nextRound = now.Add(queryStoreDelay(run.fails))
		return
	}
	run.fails = 0
	run.nextRound = now.Add(queryStoreRound)
	run.queue = dbs
	run.none, run.shut = len(dbs) == 0, len(dbs) == 0 && shut > 0
	back := make(map[uint32]queryStoreBackoff, len(dbs)) // a database that is gone is forgotten
	for _, db := range dbs {
		if b, ok := run.back[db.id]; ok {
			back[db.id] = b
		}
	}
	run.back = back
	if more {
		r.logf("querystore: only the first %d databases are read", CapQueryStoreDBs)
	}
}

// queryStoreDatabases runs the discovery statement on the main connection. The rows are read by hand, not through decodeRows, so no
// output struct or column table ever has a place for a name.
func queryStoreDatabases(ctx context.Context, q Queryer) (dbs []queryStoreDB, shut int, more bool, err error) {
	rows, err := Query(ctx, q, stmtQueryStoreDBs, quickLimit)
	if err != nil {
		return nil, 0, false, err
	}
	if len(rows) > CapQueryStoreDBs {
		rows, more = rows[:CapQueryStoreDBs], true
	}
	for _, row := range rows {
		id, ok := ceilingFlag(row["database_id"])
		name, okName := ceilingName(row["name"])
		if !ok || !okName || id < queryStoreMinDB || id > queryStoreMaxDB {
			return nil, 0, false, errQueryStoreRow
		}
		if access, known := ceilingFlag(row["qs_access"]); !known || access != 1 {
			shut++ // the name is not kept
			continue
		}
		dbs = append(dbs, queryStoreDB{id: uint32(id), name: name})
	}
	return dbs, shut, more, nil
}

func (r *Runner) visitQueryStore(ctx, parent context.Context, db queryStoreDB, now time.Time) error {
	line, truncated, err := r.readQueryStore(ctx, db)
	if parent.Err() != nil {
		return nil //nolint:nilerr // a service stop is nobody's fault
	}
	if err != nil {
		line.Outcome = queryStoreOutcome(err)
		line.Plans = nil
	}
	line.DatabaseID = db.id
	if !ValidQueryStore(line) { // never write what the reader would refuse
		line, truncated = QueryStore{DatabaseID: db.id, Outcome: QueryStoreFailed}, false
	}
	run := &r.queryStore
	switch line.Outcome {
	case QueryStoreRead:
		delete(run.back, db.id)
	default:
		b := run.back[db.id]
		b.fails++
		b.until = now.Add(queryStoreDelay(b.fails))
		if line.Outcome == QueryStoreTooMany || line.Outcome == QueryStoreNoPermission {
			b.until = now.Add(max(queryStoreRightsBackoff, queryStoreDelay(b.fails)))
		}
		run.back[db.id] = b
		r.logf("querystore: database %d: %s", db.id, line.Outcome)
	}
	if err := r.appendSample(SamplePath(r.Dir, now), SampleDoc{
		V: 1, T: now.UTC(), Kind: queryStoreKind, Truncated: truncated, Rows: line,
	}); err != nil {
		r.fsWriteFailures++
		r.logf("tick: %s", CodeWriteFailed)
		return err
	}
	return nil
}

// queryStoreOutcome turns a failure into one word of the closed set. The error itself is dropped here.
func queryStoreOutcome(err error) string {
	switch Classify(err).Code {
	case CodeTooManyRights:
		return QueryStoreTooMany
	case CodePermission:
		return QueryStoreNoPermission
	case CodeLoginFailed, CodeDatabase:
		return QueryStoreCannotOpen
	case CodeNotSupported:
		return QueryStoreNotSupported
	case CodeTimeout, CodeConnectTimeout:
		return QueryStoreTimeout
	}
	return QueryStoreFailed
}

// readQueryStore opens the second connection, proves which database answered and what the login may do there, and only then reads.
// What was learned before a failure is in the returned line.
func (r *Runner) readQueryStore(ctx context.Context, db queryStoreDB) (line QueryStore, truncated bool, err error) {
	if !usableDatabaseName(db.name) {
		return line, false, classified(CodeDatabase)
	}
	connect := r.ConnectDatabase
	if connect == nil {
		connect = DefaultConnectDatabase
	}
	q, closeConn, err := connect(ctx, r.Conn, db.name)
	if err != nil {
		return line, false, err
	}
	defer func() { _ = closeConn() }()
	if err := checkQueryStoreCeiling(ctx, q, db.id); err != nil {
		return line, false, err
	}
	rows, err := Query(ctx, q, stmtQueryStoreState, quickLimit)
	if err != nil {
		return line, false, err
	}
	var opts []queryStoreOptions
	if _, err := decodeRows(rows, &opts, CapSingleRow); err != nil {
		return line, false, err
	}
	if len(opts) != 1 || opts[0].DatabaseID != db.id || opts[0].State == nil {
		return line, false, errQueryStoreRow
	}
	o := opts[0]
	line.State, line.ReadOnlyReason, line.UsedMB, line.MaxMB = o.State, o.ReadOnlyReason, o.UsedMB, o.MaxMB
	switch *o.State {
	case queryStoreStateOff:
		line.Outcome = QueryStoreOff
		return line, false, nil
	case queryStoreStateError:
		line.Outcome = QueryStoreError
		return line, false, nil
	}
	if rows, err = Query(ctx, q, stmtQueryStore, quickLimit); err != nil {
		return line, false, err
	}
	var raw []queryStoreRow
	if truncated, err = decodeRows(rows, &raw, CapQueryStorePlans); err != nil {
		return line, false, err
	}
	for _, p := range raw {
		if p.DatabaseID != db.id {
			return line, false, errQueryStoreRow
		}
		line.Plans = append(line.Plans, p.QueryStorePlan)
	}
	line.Outcome = QueryStoreRead
	return line, truncated, nil
}

// checkQueryStoreCeiling is the positive proof for one database: the session is in the database discovery saw, the login is not its
// owner, and every right it holds there is one of the listed read rights. Anything missing, NULL or empty refuses.
func checkQueryStoreCeiling(ctx context.Context, q Queryer, id uint32) error {
	rows, err := Query(ctx, q, stmtQueryStoreCeiling, ceilingTimeout)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return ErrTooManyRights
	}
	got, ok := ceilingFlag(rows[0]["qs_db"])
	if !ok || got != int64(id) {
		return classified(CodeDatabase)
	}
	for _, flag := range []string{"qs_owner", "qs_perm_empty", "qs_perm_outside"} {
		if n, ok := ceilingFlag(rows[0][flag]); !ok || n != 0 {
			return ErrTooManyRights
		}
	}
	return nil
}

// queryStoreStatement says whether text is one of the statements an older SQL Server answers with error 207 (a missing column).
func queryStoreStatement(text string) bool {
	switch text {
	case stmtQueryStoreDBs, stmtQueryStoreState, stmtQueryStore:
		return true
	}
	return false
}

func init() {
	// completeness: api-only recorded for a SQL service when sql.queryStore is on; read back through blackbox series --group sqlDmv.queryStore (CLI, MCP, Code mode)
	registerExtraStatement("bb:querystore", stmtQueryStore, CapQueryStorePlans, queryStoreSource)
	// completeness: api-only the three controls of bb:querystore; they record nothing of their own
	registerExtraStatement("bb:qsdbs", stmtQueryStoreDBs, CapQueryStoreDBs, "sys.databases")
	// completeness: api-only rights proof of bb:querystore
	registerExtraStatement("bb:qsceiling", stmtQueryStoreCeiling, CapSingleRow, "sys.fn_my_permissions(NULL, N'DATABASE')")
	// completeness: api-only the state half of the bb:querystore line
	registerExtraStatement("bb:qsstate", stmtQueryStoreState, CapSingleRow, "sys.database_query_store_options")
	registerExtraColumns(map[string]string{
		"actual_state": "qsState", "readonly_reason": "qsReadOnlyReason", "current_storage_size_mb": "qsUsedMb", "max_storage_size_mb": "qsMaxMb",
		"qhash": "qHash", "qs_plan_id": "qsPlanId", "qs_forced": "qsForced", "qs_force_fail": "qsForceFail", "qs_plans": "qsPlanCount",
		"qs_execs": "qsExecs", "qs_avg_us": "qsAvgUs", "qs_max_us": "qsMaxUs", "qs_cpu_avg_us": "qsCpuAvgUs", "qs_cpu_max_us": "qsCpuMaxUs",
		"qs_last_exec": "qsLastExec",
	})
	registerExtraRowSpec(reflect.TypeOf(queryStoreOptions{}), rowSpec{cols: map[string]colRule{
		"databaseId": req(), "qsState": req(), "qsReadOnlyReason": reqNull(), "qsUsedMb": reqNull(), "qsMaxMb": reqNull(),
	}})
	registerExtraRowSpec(reflect.TypeOf(queryStoreRow{}), specAll("databaseId", "qHash", "qsPlanId", "qsForced", "qsForceFail", "qsPlanCount",
		"qsExecs", "qsAvgUs", "qsMaxUs", "qsCpuAvgUs", "qsCpuMaxUs", "qsLastExec"))
}
