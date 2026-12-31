package mcp

import "time"

// Thin exported doors onto the Blackbox record rules, for the one-shot ops reader (internal/clicore/cmdtree: `unravis ops blackbox`,
// `unravis ops coverage`). They add no rule of their own: the id of a record, the data type of a group and the stale limit are the ones the
// MCP tools use, so a record cited by the ops reader has the same id as the same record from blackbox_get_series.

// The data types of a coverage answer.
const (
	BlackboxTypeHost          = bbTypeHost
	BlackboxTypeProcesses     = bbTypeProcesses
	BlackboxTypeEvents        = bbTypeEvents
	BlackboxTypeSQL           = bbTypeSQL
	BlackboxTypeRedis         = bbTypeRedis
	BlackboxTypeMongo         = bbTypeMongo
	BlackboxTypeIISLog        = bbTypeIISLog
	BlackboxTypeHostConfig    = bbTypeHostConfig
	BlackboxTypePaths         = bbTypePaths
	BlackboxTypeExtraCounters = bbTypeExtraCounters
)

// BlackboxStaleAfter is how old the newest record of a data type may be before the type is stale.
const BlackboxStaleAfter = bbStaleAfter

// BlackboxTypeStale reports whether one coverage data type is stale at now.
// host_metrics, processes and the config-like types (host_config, paths, extra_counters) are stale when their newest record is older than BlackboxStaleAfter (or missing).
// events, sql, redis, mongo and iis_log are sparse, so they are stale only when the host heartbeat (hostLast) is stale.
func BlackboxTypeStale(kind string, last, hostLast *time.Time, now time.Time) bool {
	ref := last
	// A queue or service reading that was never there is not stale by itself (a server with no IIS): only the host's age says so.
	if (kind == bbTypeQueue || kind == bbTypeServices || kind == bbTypeExtraCounters) && last == nil {
		ref = hostLast
	}
	if kind == BlackboxTypeEvents || kind == BlackboxTypeSQL || kind == BlackboxTypeRedis || kind == BlackboxTypeMongo || kind == BlackboxTypeIISLog || kind == bbTypeHostConfig || kind == bbTypePaths {
		ref = hostLast
	}
	return ref == nil || now.Sub(*ref) > bbStaleAfter
}

// BlackboxRecordID is bbRecID: the Blackbox id, a kind and the record's UTC time, plus a short hash of text that tells two records of the
// same kind and time apart.
func BlackboxRecordID(id, kind string, t time.Time, disc string) string {
	return bbRecID(id, kind, t, disc)
}

// BlackboxTypeOfGroup is bbTypeOfGroup: which data type a group of a sample belongs to.
func BlackboxTypeOfGroup(group string) string { return bbTypeOfGroup(group) }
