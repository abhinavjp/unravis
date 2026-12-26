// Package figures holds what every door says about one recorded figure: its unit and its plain names. A figure is named by its key, as
// blackbox.Rollup and the series route name it (for example diskCpu.total.readMs or http.<pool>.currentQueueSize).
package figures

import "strings"

// Unit is the unit of a figure, read from its key: "pct", "bytes", "bytesPerSec", "us", "ms", "sec", "perSec" or "count".
func Unit(key string) string {
	last := key[strings.LastIndex(key, ".")+1:]
	if strings.HasPrefix(key, "volumes.") {
		switch last {
		case "p":
			return "pct"
		case "f":
			return "bytes"
		}
	}
	l := strings.ToLower(last)
	// Fields whose name does not say their unit (BL-146).
	switch last {
	case "arrivalRate": // a PDH per-second rate whose name does not say so
		return "perSec"
	case "pctTimeInGC":
		return "pct"
	case "maxQueueItemAge":
		return "ms"
	case "qCpuUs", "qElapsedUs", "qCpuUsCum", "qElapsedUsCum", "qMaxElapsedUs", "qMaxCpuUs", "offsetUs", "roundtripUs":
		return "us"
	case "pageLifeExpectancy", "elapsedSec", "lagSec", "uptimeSec", "coverSec", "oldestSec", "idleInTransactionSec", "longestTransactionSec",
		"rdb_last_save_age_sec", "rdb_last_bgsave_time_sec", "aof_last_rewrite_time_sec", "uptime_in_seconds":
		return "sec"
	case "total_system_memory", "used_memory_lua", "used_memory_dataset", "mem_not_counted_for_evict", "rdb_last_cow_size", "aof_current_size", "aof_base_size",
		"used_memory", "used_memory_rss", "used_memory_peak", "maxmemory": // the Redis INFO memory figures are bytes; their names do not say so
		return "bytes"
	case "instantaneous_ops_per_sec": // a Redis INFO rate, spelled with underscores
		return "perSec"
	}
	// qPlanCreated is a unix-seconds timestamp, not a duration, and qNewRecord is a flag: both fall through to "count" below.
	switch {
	case strings.HasSuffix(l, "bytespersec"):
		return "bytesPerSec"
	case strings.HasSuffix(l, "persec"):
		return "perSec"
	case strings.HasSuffix(l, "pct") || l == "cpu" || l == "diskfreepct":
		return "pct"
	// A Windows counter such as "Available MBytes" counts megabytes: its number is not a number of bytes.
	case strings.HasSuffix(l, " kbytes") || strings.HasSuffix(l, " mbytes"):
		return "count"
	case strings.HasSuffix(l, "bytes") || l == "memavail" || l == "memcommit" || l == "memcommitlimit" || l == "workingset":
		return "bytes"
	case strings.HasSuffix(last, "Ms"): // case-sensitive: "items" is a count, "diskMs" is time
		return "ms"
	case strings.HasSuffix(last, "Sec"): // a duration in seconds (runningSec, lastRunAgeSec, siteUptimeSec); the rates ("...PerSec") are taken above
		return "sec"
	case l == "netinbps" || l == "netoutbps":
		return "bytesPerSec"
	}
	return "count"
}
