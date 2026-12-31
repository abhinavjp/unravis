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

// CapSQLSignInFacts is the capability a recorder reports when it writes the public sql-status.json (how the SQL service signs in, and
// when a saved login was written). A recorder without it gives no sign-in facts, so the caller shows nothing it cannot confirm.
const CapSQLSignInFacts = "sql.signInFacts"

// CapSQLTextAnyBase is the capability a recorder reports when query text can be kept on any base, not only Deep (it needs the
// Heaviest queries check). A recorder without it keeps text for the Deep base only.
const CapSQLTextAnyBase = "sql.textAnyBase"

// CapSQLTextPurge is the capability a recorder reports when it deletes the kept query text at start once query text is off.
const CapSQLTextPurge = "sql.textPurge"

// CapSQLAutoStart is the capability a recorder reports when it understands sql.auto (BL-692). LoadConfig refuses unknown keys, so
// sql.auto must never be written for a recorder without it.
const CapSQLAutoStart = "sql.autoStart"

// SupportsSQLAutoStart says whether a recorder that reported these capabilities reads sql.auto.
func SupportsSQLAutoStart(capabilities []string) bool {
	return slices.Contains(capabilities, CapSQLAutoStart)
}

// RecorderCapabilities is what this build can do beyond the base recorder. It is carried in /status as "capabilities", so a caller
// can tell a recorder that reads the new settings from an older one that would refuse them.
func RecorderCapabilities() []string {
	return []string{CapSQLPerItemChecks, CapSQLSignInFacts, CapSQLTextAnyBase, CapSQLTextPurge, CapDiskDrives, CapProcessScope, CapAutoSnapshot, CapMinuteSummaries, CapPrivacyShowNames, CapSQLAutoStart}
}

// KnownCapabilityWords returns the reported capability words that this build knows, in the order they were reported. A word this build
// does not know (a newer recorder, a hand-edited answer, another spelling of a known word) says nothing it can act on, so it is dropped
// rather than shown as if it did. The reported list is not changed.
func KnownCapabilityWords(reported []string) []string {
	known := RecorderCapabilities()
	out := make([]string, 0, len(reported))
	for _, word := range reported {
		if slices.Contains(known, word) {
			out = append(out, word)
		}
	}
	return out
}

// SupportsSignInFacts says whether a recorder that reported these capabilities writes the public SQL sign-in facts.
func SupportsSignInFacts(capabilities []string) bool {
	return slices.Contains(capabilities, CapSQLSignInFacts)
}

// SupportsTextAnyBase says whether a recorder that reported these capabilities keeps query text on a base other than Deep.
func SupportsTextAnyBase(capabilities []string) bool {
	return slices.Contains(capabilities, CapSQLTextAnyBase)
}

// SupportsTextPurge says whether a recorder that reported these capabilities deletes kept query text once it is turned off.
func SupportsTextPurge(capabilities []string) bool {
	return slices.Contains(capabilities, CapSQLTextPurge)
}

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
