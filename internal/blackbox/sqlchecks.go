package blackbox

import (
	"slices"
	"sort"

	"api-audit-explorer/internal/bbsql"
)

// sqlchecks.go: the per-item SQL settings (BBCK-3). "sql.checks" and "sql.hostCounters" let the owner tick single checks and single
// Windows counters instead of one of the three profiles. Absent keys behave exactly as before; nothing here adds a check or a counter.

// CapSQLPerItemChecks is the capability a recorder reports when it understands sql.checks and sql.hostCounters. LoadConfig refuses
// unknown keys, so a recorder without this capability would reject a settings file that holds them.
const CapSQLPerItemChecks = "sql.perItemChecks"

// RecorderCapabilities is what this build can do beyond the base recorder. It is carried in /status as "capabilities", so a caller
// can tell a recorder that reads the new settings from an older one that would refuse them.
func RecorderCapabilities() []string { return []string{CapSQLPerItemChecks} }

// SupportsPerItemChecks says whether a recorder that reported these capabilities reads sql.checks and sql.hostCounters. An older
// recorder reports none, so the answer is false and the caller must offer an update instead of writing the keys.
func SupportsPerItemChecks(capabilities []string) bool {
	return slices.Contains(capabilities, CapSQLPerItemChecks)
}

// SQLEffectiveExtras is the extra check ids the SQL service runs on top of the seven Standard ones, sorted and without repeats.
// With sql.checks present the list is exactly sql.checks; otherwise it is the profile's extras plus sql.extras, as before.
// bbsql ignores an id no check knows, so a typo or a stale list cannot change what is sent.
func (c Config) SQLEffectiveExtras() []string {
	var kinds []string
	if c.SQL != nil && c.SQL.Checks != nil {
		kinds = slices.Clone(c.SQL.Checks)
	} else {
		kinds = bbsql.ExtrasForProfile(c.SQLProfileName())
		if c.SQL != nil {
			kinds = append(kinds, c.SQL.Extras...)
		}
	}
	sort.Strings(kinds)
	return slices.Compact(kinds)
}

// SQLHostCounterFields is the sqlHost field names to read. restricted is false when sql.hostCounters is absent (all thirteen are read).
// When it is true the list is what the owner chose, possibly empty (none).
func (c Config) SQLHostCounterFields() (fields []string, restricted bool) {
	if c.SQL == nil || c.SQL.HostCounters == nil {
		return nil, false
	}
	return c.SQL.HostCounters, true
}

// SQLHostCounterNames is every sqlHost field name sql.hostCounters may list, in the order the recorder reads them (the thirteen counters).
func SQLHostCounterNames() []string {
	names := make([]string, 0, len(sqlHostCounters))
	for _, c := range sqlHostCounters {
		names = append(names, c.field)
	}
	return names
}
