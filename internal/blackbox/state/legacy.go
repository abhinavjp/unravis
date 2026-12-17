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

// FromDoctorCheck maps a doctor check's own state and reason (internal/blackbox/doctor.go: DoctorState and the closed
// doctorReasonRegistry) to a suggested data state. checkID and reason are repeated here as plain strings because this
// package must not import internal/blackbox. doctorState "ok" always answers ok=false: a healthy dependency carries
// no data state. A (checkID, reason) this table does not know also answers ok=false, so a reason added to the doctor
// registry later cannot slip through silently; the caller's table test over DoctorReasonRegistryEntries() catches it.
//
// The mapping, and why:
//
//	not-installed, stopped, stopped-by-person, start-pending, marked-for-delete (host-service, sql-service,
//	sql-reader), connect/tls (sql-reader, from bbsql), down/not-trusted/not-installed (mongo, redis)
//	    -> service_unavailable       the dependency itself is not there to ask
//	denied, login, rights (sql-reader), credential-needed/auth-refused/denied (mongo),
//	password-needed/password-refused/denied (redis)
//	    -> insufficient_permissions  the dependency answered, but the recorder may not read it
//	not-configured (sql-service, sql-reader, sql-port, sql-install-record, mongo, redis), turned-off (sql-reader)
//	    -> disabled                  switched off by a setting or a self-latch, not a failure
//	no-samples, gaps (recording), late (recording), status-stale (sql-reader), corrupt (recording)
//	    -> stale_or_failed           the recorder ran, but this evidence is old, partial or broken
//
// Every other reason (state-unreadable, timed-out, start-disabled, no-restart-on-failure, the bbsql reasons timeout/
// query/other, the program-folder-rights and leftovers reasons, and the two words that are warnings rather than
// denials, MongoWide and RedisWordTooOldForUser) is about the doctor's own ability to look, not about a data
// dependency, so it answers ok=false on purpose.
func FromDoctorCheck(checkID, doctorState, reason string) (s State, stateReason string, ok bool) {
	if doctorState == "ok" {
		return "", "", false
	}
	switch checkID {
	case "host-service":
		switch reason {
		case "not-installed":
			return StateServiceUnavailable, "not_installed", true
		case "stopped", "stopped-by-person":
			return StateServiceUnavailable, "stopped", true
		case "start-pending", "marked-for-delete":
			return StateServiceUnavailable, "unknown", true
		}
	case "sql-service":
		switch reason {
		case "not-configured":
			return StateDisabled, "", true
		case "not-installed":
			return StateServiceUnavailable, "not_installed", true
		case "stopped":
			return StateServiceUnavailable, "stopped", true
		case "start-pending", "marked-for-delete":
			return StateServiceUnavailable, "unknown", true
		}
	case "sql-reader":
		switch reason {
		case "not-configured", "turned-off":
			return StateDisabled, "", true
		case "not-installed":
			return StateServiceUnavailable, "not_installed", true
		case "stopped":
			return StateServiceUnavailable, "stopped", true
		case "start-pending":
			return StateServiceUnavailable, "unknown", true
		case "connect", "tls":
			return StateServiceUnavailable, "cannot_connect", true
		case "denied", "login", "rights":
			return StateInsufficientPermissions, "", true
		case "status-stale":
			return StateStaleOrFailed, "stale", true
		}
	case "sql-port":
		switch reason {
		case "not-configured":
			return StateDisabled, "", true
		case "port-not-set", "nothing-listening":
			return StateServiceUnavailable, "cannot_connect", true
		}
	case "sql-install-record":
		if reason == "not-configured" {
			return StateDisabled, "", true
		}
	case "recording":
		switch reason {
		case "no-samples", "gaps":
			return StateStaleOrFailed, "partial", true
		case "late":
			return StateStaleOrFailed, "stale", true
		case "corrupt":
			return StateStaleOrFailed, "error", true
		}
	case "mongo":
		switch reason {
		case "not-configured":
			return StateDisabled, "", true
		case "credential-needed", "auth-refused", "denied":
			return StateInsufficientPermissions, "", true
		case "down", "not-trusted":
			return StateServiceUnavailable, "cannot_connect", true
		case "not-installed":
			return StateServiceUnavailable, "not_installed", true
		}
	case "redis":
		switch reason {
		case "not-configured":
			return StateDisabled, "", true
		case "password-needed", "password-refused", "denied":
			return StateInsufficientPermissions, "", true
		case "down", "not-trusted":
			return StateServiceUnavailable, "cannot_connect", true
		case "not-installed":
			return StateServiceUnavailable, "not_installed", true
		}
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
