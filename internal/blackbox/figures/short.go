package figures

import (
	"regexp"
	"strings"
)

// shortNames are the plain names of the machine's own figures, for a sentence that names one (a chart line has a longer label with the
// counter's name and what a value means). A figure that is not here is named by its key.
var shortNames = map[string]string{
	"cpu": "Processor busy", "memAvail": "Memory available", "memCommit": "Memory committed", "memCommitLimit": "Commit limit",
	"memCommitPct": "Memory committed, share of the limit", "diskQueue": "Disk queue length", "diskMs": "Disk response time",
	"diskFreePct": "Free disk space", "netInBps": "Network received", "netOutBps": "Network sent",
	"sysHandles": "Open handles, whole machine", "sysProcesses": "Processes running", "sysThreads": "Threads, whole machine",
	"procStarts": "Processes started", "procExits": "Processes ended",
	"diskCpu.total.readMs": "Disk read time, all disks", "diskCpu.total.writeMs": "Disk write time, all disks",
	"diskCpu.cpu.maxCorePct": "Busiest single processor", "diskCpu.cpu.queueLength": "Threads waiting for the processor",
	"diskCpu.cpu.privilegedPct": "Processor time in Windows itself", "diskCpu.cpu.contextSwitchesPerSec": "Context switches",
	"diskCpu.cpu.dpcPct": "Processor time in drivers", "diskCpu.cpu.interruptPct": "Processor time in hardware interrupts",
	"memPressure.pagesPerSec": "Memory pages moved to or from disk", "memPressure.hardFaultsPerSec": "Memory reads from disk",
	"memPressure.pageFileUsagePct": "Page file used", "memPressure.standbyBytes": "Standby memory", "memPressure.freeBytes": "Free memory",
	"http.applicationQueueRequests": "Requests waiting in ASP.NET queues", "http.blockedAsyncIORequests": "Requests held by bandwidth limits",
	"aspnet.requestsQueued": "ASP.NET requests queued", "aspnet.requestsCurrent": "ASP.NET requests running",
	"aspnet.requestWaitTimeMs": "ASP.NET request wait time", "aspnet.requestsRejected": "ASP.NET requests rejected",
	"httpErr.lines": "Requests in the HTTP error log", "httpErr.status503": "Requests refused with 503 in the HTTP error log",
	"tcp.states.established": "Open TCP connections", "tcp.states.time-wait": "TCP connections in time-wait",
	"tcp.retransmitsPerSec": "TCP segments sent again", "tcp.resetsPerSec": "TCP connections reset", "tcp.outboundQueue": "Network send queue",
	"vm.stealPct": "Processor time taken by the virtual machine host", "vm.balloonBytes": "Memory taken back by the virtual machine host",
	"redis.numbers.instantaneous_ops_per_sec": "Redis commands", "redis.clients.blocked": "Redis clients blocked",
	"redis.numbers.blocked_clients": "Redis clients blocked (server count)", "redis.numbers.connected_clients": "Redis clients connected",
	"redis.numbers.used_memory": "Redis memory used",
	"mongoOps.longestMs":        "Longest running MongoDB operation", "mongoOps.slowCount": "Slow MongoDB operations",
	"mongoOps.slowMaxMs": "Slowest MongoDB operation", "mongoOps.ops": "MongoDB operations running", "mongo.status.queueReaders": "MongoDB readers waiting",
	"mongo.status.queueWriters": "MongoDB writers waiting", "mongo.status.connCurrent": "MongoDB connections open",
	"mongo.status.readLatencyMs": "Average MongoDB read time", "mongo.status.writeLatencyMs": "Average MongoDB write time",
	"mongo.status.commandLatencyMs": "Average MongoDB command time",
}

// poolQueueNames are the short names of the queue counters of an app pool (http.<pool>.<field>).
var poolQueueNames = map[string]string{
	"currentQueueSize": "Requests waiting in the queue", "maxQueueItemAge": "Oldest waiting request",
	"rejectedRequests": "Requests turned away", "arrivalRate": "New requests arriving",
}

// siteNames are the short names of the request log numbers of one IIS site (iisLog.W3SVC<n>.<field>).
var siteNames = map[string]string{
	"requests": "Requests logged", "status2xx": "Requests that succeeded (2xx)", "status3xx": "Requests redirected (3xx)",
	"status4xx": "Client errors (4xx)", "status5xx": "Server errors (5xx)", "status500": "Server errors (500)", "status502": "Bad gateway errors (502)",
	"status503": "Service unavailable errors (503)", "status504": "Gateway timeouts (504)", "p50Ms": "Median time taken", "p95Ms": "95th percentile time taken",
	"p99Ms": "99th percentile time taken", "maxMs": "Slowest request", "over1s": "Requests slower than 1 second", "over5s": "Requests slower than 5 seconds",
	"over30s": "Requests slower than 30 seconds", "timed": "Requests with a recorded duration", "skipped": "Log lines that could not be read",
	"behindBytes": "Log bytes not read yet",
}

// serviceNames are the short names of the figures of one watched Windows service (services.<name>.<field>). The charts have their own.
var serviceNames = map[string]string{"restarts": "Restarts", "exitCode": "Exit code of the last stop", "state": "State code"}

// SafeName matches a name that may be printed as it is. It is the rule of the ops doors: letters, digits, dot, underscore and dash, so
// no path, address or free text passes.
var SafeName = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}$`)

// ofItem adds the item a figure belongs to: "(app pool ShopPool)", or "(one app pool)" for a name that is not a safe one.
func ofItem(what, name string) string {
	if !SafeName.MatchString(name) {
		return " (one " + what + ")"
	}
	return " (" + what + " " + name + ")"
}

// Short is the plain name of a figure for a sentence. It names an app pool, a SQL Server instance, a drive or an IIS site number when
// that name is safe, and never a program, a service, a path or a counter an owner typed in: those read "one watched
// program", "one named item" and so on.
// named says that the figure belongs to a named item (blackbox.RollupFigure.Entity).
func Short(key string, named bool) string {
	if s, ok := shortNames[key]; ok {
		return s
	}
	group, rest, _ := strings.Cut(key, ".")
	if group == "sqlDmv" {
		return sqlShort(rest)
	}
	name, field := "", rest
	if i := strings.LastIndexByte(rest, '.'); i > 0 {
		name, field = rest[:i], rest[i+1:]
	}
	fieldName := func(other string) string {
		if l, ok := FieldLabels[group].Fields[field]; ok {
			return l[0]
		}
		if other != "" {
			return other
		}
		if named && name == "" || !SafeName.MatchString(field) {
			return "A figure of the group " + safeOr(group, "this server") // the last part may be the item's own name
		}
		return group + " " + field
	}
	switch {
	case strings.HasPrefix(key, "extraCounters."):
		return "A Windows counter the owner added"
	case strings.HasPrefix(key, "httpErr.pools."):
		return "Requests in the HTTP error log" + ofItem("app pool", strings.TrimPrefix(key, "httpErr.pools."))
	case strings.HasPrefix(key, "volumes.") && len(name) == 1:
		return "Free space" + ofItem("drive", name)
	case strings.HasPrefix(key, "iisLog.") && name != "":
		if l, ok := siteNames[field]; ok {
			return l + ofItem("IIS site", name)
		}
	case !named:
	case group == "diskCpu":
		return "Disk " + field + ofItem("drive", strings.TrimSuffix(name, ":"))
	case group == "services":
		if l, ok := serviceNames[field]; ok {
			return l + " (one Windows service)"
		}
		return "A figure of the group services (one Windows service)"
	default:
		switch FieldLabels[group].Who {
		case "pool":
			return fieldName(poolQueueNames[field]) + ofItem("app pool", name)
		case "instance":
			return fieldName("") + ofItem("SQL Server instance", name)
		case "site":
			return fieldName("") + " (one IIS site)"
		case "program":
			return fieldName("") + " (one watched program)"
		}
		return fieldName("") + " (one named item)"
	}
	if !SafeName.MatchString(key) {
		return "A figure of the group " + safeOr(group, "this server")
	}
	return key
}

func safeOr(s, other string) string {
	if SafeName.MatchString(s) {
		return s
	}
	return other
}
