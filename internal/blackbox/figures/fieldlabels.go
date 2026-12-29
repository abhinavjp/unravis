package figures

import "strings"

// FieldLabels name per-pool and per-instance lines whose key holds a name (http.<pool>.<field>, iis.<pool>.<field>,
// sqlHost.<instance>.<field>), so they are not charted under the raw key (review R-06). The line's label is the short text,
// the pool or instance in brackets, then the detail: a chart that cuts a long title keeps the name. An http label holds
// "(pool ", which is what the charts screen already takes as the server's own title for an http line.
var FieldLabels = map[string]struct {
	Who    string // "pool" or "instance"
	Fields map[string][2]string
}{
	// APP_POOL_WAS (PK-COUNTERS C18, BL-1153). The four totals count since the pool manager (WAS) started, so a flat 37 is
	// 37 since then, not 37 now; a step up is a new event. The state is a code, not a count. The code table is commonly
	// published but not documented by Microsoft: UNVERIFIED on a live server.
	"http": {Who: "pool", Fields: map[string][2]string{
		"poolState":             {"App pool state code", "a code, not a count: 1 uninitialized, 2 initialized, 3 running, 4 disabling, 5 disabled (stopped), 6 shutdown pending, 7 delete pending; the table is unverified (Current Application Pool State)"},
		"workerProcesses":       {"Worker processes running", "how many worker processes the pool has now (Current Worker Processes)"},
		"workerFailures":        {"Worker process failures", "total since the pool manager started, so a step up is a new failure (Total Worker Process Failures)"},
		"workerStartupFailures": {"Worker process start failures", "total since the pool manager started, so a step up is a new failure (Total Worker Process Startup Failures)"},
		"poolRecycles":          {"Pool recycles", "total since the pool manager started, so a step up is a recycle (Total Application Pool Recycles)"},
		"workerPingFailures":    {"Worker health ping failures", "total since the pool manager started, so a step up is a worker that did not answer (Total Worker Process Ping Failures)"},
	}},
	// The runtime counters of each watched .NET Core program (BL-799).
	"netCore": {Who: "program", Fields: map[string][2]string{
		"cpuPct":              {"Processor busy", "(cpu-usage)"},
		"workingSet":          {"Memory in use", "(working-set)"},
		"gcHeapBytes":         {"Managed heap size", "(gc-heap-size)"},
		"gen0Bytes":           {"Gen 0 heap size", "(gen-0-size); 0 until the first collection"},
		"gen1Bytes":           {"Gen 1 heap size", "(gen-1-size)"},
		"gen2Bytes":           {"Gen 2 heap size", "(gen-2-size)"},
		"lohBytes":            {"Large object heap size", "(loh-size)"},
		"pctTimeInGC":         {"Time in garbage collection", "(time-in-gc)"},
		"allocBytesPerSec":    {"Memory allocated", "(alloc-rate)"},
		"exceptionsPerSec":    {"Exceptions thrown", "(exception-count)"},
		"contentionPerSec":    {"Lock contention", "(monitor-lock-contention-count)"},
		"threads":             {"Thread pool threads", "(threadpool-thread-count)"},
		"threadQueueLength":   {"Thread pool queue", "(threadpool-queue-length)"},
		"requestsPerSec":      {"Requests", "(ASP.NET Core requests-per-second)"},
		"requestsCurrent":     {"Requests running", "(ASP.NET Core current-requests)"},
		"requestsFailedTotal": {"Failed requests", "total since the program started (ASP.NET Core failed-requests)"},
		"currentConnections":  {"Connections open", "(Kestrel current-connections)"},
		"requestsQueued":      {"Requests queued", "(Kestrel request-queue-length)"},
	}},
	// The Web Service counters of each IIS site (row 71).
	"iisSites": {Who: "site", Fields: map[string][2]string{
		"currentConnections":  {"Connections open", "(Current Connections)"},
		"requestsPerSec":      {"Requests", "(Total Method Requests/sec)"},
		"receivedBytesPerSec": {"Data received", "(Bytes Received/sec)"},
		"sentBytesPerSec":     {"Data sent", "(Bytes Sent/sec)"},
		"notFoundPerSec":      {"Not found errors", "(Not Found Errors/sec)"},
		"uptimeSec":           {"Site running time", "(Service Uptime); a drop means the site was restarted"},
	}},
	// IIS worker processes of a pool; with several workers requests and threads are summed and the ping is the slowest.
	"iis": {Who: "pool", Fields: map[string][2]string{
		"activeRequests": {"Requests running", "(Active Requests)"},
		"activeThreads":  {"Threads busy", "(Active Threads Count)"},
		"pingLatencyMs":  {"Health ping time", "(Health Ping Reply Latency)"},
	}},
	// SQL Server counters read with no SQL login (PK-COUNTERS C22, BL-1154).
	"sqlHost": {Who: "instance", Fields: map[string][2]string{
		"batchRequestsPerSec":     {"Batches", "(Batch Requests/sec)"},
		"userConnections":         {"Connections", "(User Connections)"},
		"lockWaitsPerSec":         {"Lock waits", "(Lock Waits/sec)"},
		"processesBlocked":        {"Blocked sessions", "(Processes blocked)"},
		"memoryGrantsPending":     {"Waiting for query memory", "(Memory Grants Pending)"},
		"pageLifeExpectancy":      {"Page life expectancy", "(Buffer Manager: Page life expectancy)"},
		"freeListStallsPerSec":    {"Free list stalls", "(Free list stalls/sec)"},
		"compilationsPerSec":      {"Compilations", "(SQL Compilations/sec)"},
		"reCompilationsPerSec":    {"Recompilations", "(SQL Re-Compilations/sec)"},
		"deadlocksPerSec":         {"Deadlocks", "(Number of Deadlocks/sec)"},
		"lockWaitTimeMs":          {"Lock wait time", "(Lock Wait Time (ms))"},
		"logFlushWaitTimeMs":      {"Log flush wait time", "(Log Flush Wait Time)"},
		"forwardedRecordsPerSec":  {"Forwarded records", "(Forwarded Records/sec)"},
		"attentionsPerSec":        {"SQL attentions per second", "requests the client cancelled or that timed out (SQL Statistics: SQL Attention rate)"},
		"loginsPerSec":            {"SQL logins per second", "new connections logging in (General Statistics: Logins/sec)"},
		"logoutsPerSec":           {"SQL logouts per second", "(General Statistics: Logouts/sec)"},
		"planCachePages":          {"Plan cache pages", "8 KB pages holding saved query plans (Plan Cache: Cache Pages, _Total)"},
		"logUsedBytes":            {"Transaction log used", "all databases together (Databases: Log File(s) Used Size, _Total)"},
		"logSizeBytes":            {"Transaction log size", "all databases together (Databases: Log File(s) Size, _Total)"},
		"versionStoreBytes":       {"Version store size in tempdb", "row versions kept for snapshot reads (Transactions: Version Store Size)"},
		"tempdbFreeBytes":         {"Free space in tempdb", "(Transactions: Free Space in tempdb)"},
		"targetServerMemoryBytes": {"SQL Server memory it wants", "(Memory Manager: Target Server Memory)"},
		"totalServerMemoryBytes":  {"SQL Server memory it holds", "(Memory Manager: Total Server Memory)"},
		"lazyWritesPerSec":        {"Lazy writes per second", "pages written out to free memory; often high under memory pressure (Buffer Manager: Lazy writes/sec)"},
	}},
}

// FieldLabel is the label of a <group>.<name>.<field> line from FieldLabels, or of a Redis error count; ok is false for any other key.
func FieldLabel(key string) (string, bool) {
	if kind, ok := strings.CutPrefix(key, redisErrorKey); ok {
		name, known := redisErrorNames[kind]
		return name, known
	}
	group, rest, ok := strings.Cut(key, ".")
	if !ok {
		return "", false
	}
	i := strings.LastIndex(rest, ".")
	if i <= 0 {
		return "", false
	}
	name, field := rest[:i], rest[i+1:]
	g, ok := FieldLabels[group]
	if !ok {
		return "", false
	}
	l, ok := g.Fields[field]
	if !ok {
		return "", false
	}
	return l[0] + " (" + g.Who + " " + name + "): " + l[1], true
}
