package figures

import "strings"

// Kind says what sort of number a figure is, beside its Unit. Only a Gauge can be compared with an earlier level of itself.
type Kind int

const (
	// Gauge is a level, a rate, or a count of one reading: it goes up and down with the load.
	Gauge Kind = iota
	// Total only grows from the moment something started (a program, the recorder, the last save) or is the highest since then. It rises
	// on a quiet server as well, so a higher value says nothing by itself.
	Total
	// Setting is a state code, a setting, a limit or a running time.
	Setting
	// Reading describes the recording itself: what was not read, or how long a read took.
	Reading
)

// kinds is the kind of every figure that is not a Gauge, by "<group>.<last part of the key>" (redis.numbers.evicted_keys is
// redis.evicted_keys, http.<pool>.poolRecycles is http.poolRecycles). The collector named beside a block says so. A new field that only
// grows belongs here. A figure that is not here is a Gauge; the Redis fields that are one are named as well, so a new field is never left
// unsaid (TestBL1012RedisKinds).
var kinds = map[string]Kind{
	// Redis INFO (bbredis.InfoNumbers): totals and highest marks since the server started, then what runs since the last save.
	"redis.total_connections_received": Total, "redis.total_commands_processed": Total, "redis.total_net_input_bytes": Total,
	"redis.total_net_output_bytes": Total, "redis.rejected_connections": Total, "redis.expired_keys": Total, "redis.evicted_keys": Total,
	"redis.keyspace_hits": Total, "redis.keyspace_misses": Total, "redis.master_repl_offset": Total, "redis.used_cpu_sys": Total,
	"redis.used_cpu_user": Total, "redis.rdb_saves": Total, "redis.aof_delayed_fsync": Total, "redis.total_error_replies": Total,
	"redis.total_forks": Total, "redis.sync_full": Total, "redis.sync_partial_err": Total, "redis.used_memory_peak": Total,
	"redis.rdb_changes_since_last_save": Total, "redis.rdb_last_save_age_sec": Total,
	"redis.uptime_in_seconds": Setting, "redis.maxclients": Setting, "redis.maxmemory": Setting, "redis.total_system_memory": Setting,
	"redis.aof_enabled": Setting, "redis.cluster_enabled": Setting,
	"redis.connected_clients": Gauge, "redis.blocked_clients": Gauge, "redis.used_memory": Gauge, "redis.used_memory_rss": Gauge,
	"redis.mem_fragmentation_ratio": Gauge, "redis.instantaneous_ops_per_sec": Gauge, "redis.latest_fork_usec": Gauge,
	"redis.rdb_bgsave_in_progress": Gauge, "redis.aof_rewrite_in_progress": Gauge, "redis.loading": Gauge,
	"redis.connected_slaves": Gauge, "redis.master_link_down_since_seconds": Gauge, "redis.used_memory_lua": Gauge,
	"redis.used_memory_dataset": Gauge, "redis.mem_not_counted_for_evict": Gauge, "redis.rdb_last_bgsave_time_sec": Gauge,
	"redis.rdb_last_cow_size": Gauge, "redis.aof_current_size": Gauge, "redis.aof_base_size": Gauge,
	"redis.aof_last_rewrite_time_sec": Gauge,
	// Redis command statistics (redis.<command>.<field>).
	"redis.calls": Total, "redis.usec": Total,
	// App pool counters of the pool manager (http.go, appPoolWASCounters): totals since it started.
	"http.workerFailures": Total, "http.workerStartupFailures": Total, "http.workerPingFailures": Total, "http.poolRecycles": Total,
	"http.poolState": Setting,
	// netcore.go: total since the program started.
	"netCore.requestsFailedTotal": Total,
	// aspnet.go: read as Windows gives it, a total since the server started.
	"aspnet.applicationRestarts": Total,
	// bbmongo: elections and asserts are totals since the server started.
	"mongo.electionCount": Total, "mongo.asserts": Total,
	"mongo.uptimeSec": Setting, "mongo.myState": Setting, "mongo.state": Setting, "mongo.health": Setting, "mongo.cacheMaxBytes": Setting,
	"mongoOps.profileLevel": Setting, "mongo.serverStatusMs": Reading,
	// services_model.go: restarts are counted since the recorder started; the exit code is a code.
	"services.restarts": Total, "services.state": Setting, "services.exitCode": Setting,
	// The highest since the machine started (memPressure), a clock adjustment, the port range and running times.
	"memPressure.pageFileUsagePeakPct": Total, "memPressure.freqAdjustPpb": Setting,
	"tcp.rangeStart": Setting, "tcp.rangePorts": Setting, "iisSites.siteUptimeSec": Setting, "procIO.elapsedSec": Setting,
	// What the recorder could not read, had not read yet, or left out.
	"iisLog.skipped": Reading, "iisLog.behindBytes": Reading, "iisLog.omitted": Reading, "iisLog.coverSec": Reading,
	"sqlLog.lost": Reading, "sqlLog.unreadable": Reading, "events.lost": Reading, "events.unreadable": Reading, "procsMore": Reading,
}

// KindOf is the kind of a figure, read from its key.
func KindOf(key string) Kind {
	group, _, ok := strings.Cut(key, ".")
	if !ok {
		return kinds[key]
	}
	if group == "facts" { // versions and set sizes, read once an hour
		return Setting
	}
	return kinds[group+key[strings.LastIndexByte(key, '.'):]]
}
