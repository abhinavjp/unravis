package state

// The old words are plain strings here on purpose: this package must not
// import coverage (coverage may import state later). The table in the package
// doc says why each word maps where it does.
//
// A mapping only SUGGESTS a state. The caller must still build the Answer with
// the constructor of that state and give it its evidence; when the constructor
// refuses (for example no_incident without a sample count), the caller must
// fall back to no_data or stale_or_failed, never to observed or no_incident.

// FromSQLVerdict maps a SQL verdict word from the coverage judge. ok is false
// for a word it does not know, so a new verdict cannot slip through silently.
func FromSQLVerdict(verdict string) (s State, reason string, ok bool) {
	switch verdict {
	case "too-many-rights", "needs-grant", "denied":
		return StateInsufficientPermissions, "", true
	case "not-installed":
		return StateServiceUnavailable, "not_installed", true
	case "not-recording":
		return StateDisabled, "", true
	case "not-reported":
		return StateServiceUnavailable, "unknown", true
	}
	return "", "", false
}

// FromCoverage maps an old coverage status word to a state and closed reason.
// hasRecords tells "recording" apart: records seen is observed, none is
// no_incident. A known sqlVerdict overrides the three words the judge itself
// derives from it (not-allowed, not-recorded, cannot-tell). ok is false for an
// unknown status; callers must treat that as a bug, not as "no data".
func FromCoverage(status string, hasRecords bool, sqlVerdict string) (s State, reason string, ok bool) {
	switch status {
	case "not-allowed", "not-recorded", "cannot-tell":
		if vs, vr, vok := FromSQLVerdict(sqlVerdict); vok {
			return vs, vr, true
		}
	}
	switch status {
	case "recording":
		if hasRecords {
			return StateObserved, "", true
		}
		return StateNoIncident, "", true
	case "behind":
		return StateStaleOrFailed, "partial", true
	case "quiet":
		return StateNoIncident, "", true
	case "stopped":
		return StateStaleOrFailed, "stale", true
	case "not-recorded":
		return StateNoData, "", true
	case "not-allowed":
		return StateInsufficientPermissions, "", true
	case "cannot-tell":
		return StateStaleOrFailed, "partial", true
	}
	return "", "", false
}
