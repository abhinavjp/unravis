package blackbox

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/state"
)

// healthyOrInfoOnly lists every doctorReasonRegistry entry for which state.FromDoctorCheck
// intentionally answers ok=false: the reason is about the doctor's own ability to look (a timeout, an
// unreadable file, a skip) or is itself a warning rather than a denial (MongoWide,
// RedisWordTooOldForUser), not about a data dependency being unavailable, denied or disabled. See
// FromDoctorCheck's doc comment in internal/blackbox/state/legacy.go for the mapping and the reasoning.
// TestDoctorReasonsMapOrAreListed fails for any registry entry that is on neither this list nor mapped,
// so a reason added to doctorReasonRegistry later cannot be silently forgotten by either side.
var healthyOrInfoOnly = map[string]bool{
	CheckElevation + ":" + DoctorReasonNotElevated: true,

	CheckHostService + ":" + DoctorReasonStartDisabled:      true,
	CheckHostService + ":" + DoctorReasonNoRestartOnFailure: true,
	CheckHostService + ":" + DoctorReasonStateUnreadable:    true,
	CheckHostService + ":" + DoctorReasonTimedOut:           true,

	CheckRecording + ":" + DoctorReasonFolderMissing:    true,
	CheckRecording + ":" + DoctorReasonUnreadable:       true,
	CheckRecording + ":" + DoctorReasonNewerFormat:      true,
	CheckRecording + ":" + DoctorReasonStateUnreadable:  true,
	CheckRecording + ":" + DoctorReasonTimedOut:         true,
	CheckRecording + ":" + DoctorReasonDiskLow:          true,
	CheckRecording + ":" + DoctorReasonSettingsFallback: true,

	CheckSettings + ":" + DoctorReasonUnreadable:  true,
	CheckSettings + ":" + DoctorReasonTimedOut:    true,
	CheckSettings + ":" + DoctorReasonInvalid:     true,
	CheckSettings + ":" + DoctorReasonNewerFormat: true,
	CheckSettings + ":" + DoctorReasonMissing:     true,

	CheckSQLService + ":" + DoctorReasonStartDisabled:      true,
	CheckSQLService + ":" + DoctorReasonNoRestartOnFailure: true,
	CheckSQLService + ":" + DoctorReasonStateUnreadable:    true,
	CheckSQLService + ":" + DoctorReasonTimedOut:           true,

	CheckSQLReader + ":" + DoctorReasonSettingsFallback: true,
	CheckSQLReader + ":" + DoctorReasonStateUnreadable:  true,
	CheckSQLReader + ":" + DoctorReasonUnreadable:       true,
	CheckSQLReader + ":" + DoctorReasonTimedOut:         true,
	CheckSQLReader + ":" + DoctorReasonWaiting:          true,
	CheckSQLReader + ":" + DoctorReasonTimeout:          true,
	CheckSQLReader + ":" + DoctorReasonQuery:            true,
	CheckSQLReader + ":" + DoctorReasonDiskLow:          true,
	CheckSQLReader + ":" + DoctorReasonOther:            true,

	CheckSQLPort + ":" + DoctorReasonTimedOut:      true,
	CheckSQLPort + ":" + DoctorReasonInstanceNamed: true,

	CheckSQLInstallRecord + ":" + DoctorReasonStateUnreadable:   true,
	CheckSQLInstallRecord + ":" + DoctorReasonTimedOut:          true,
	CheckSQLInstallRecord + ":" + DoctorReasonUnreadable:        true,
	CheckSQLInstallRecord + ":" + DoctorReasonRecordMissing:     true,
	CheckSQLInstallRecord + ":" + DoctorReasonSettingsMismatch:  true,
	CheckSQLInstallRecord + ":" + DoctorReasonSettingsNotLocked: true,

	CheckMongo + ":" + DoctorReasonTimedOut:        true,
	CheckMongo + ":" + DoctorReasonStateUnreadable: true,
	CheckMongo + ":" + MongoWide:                   true,
	CheckMongo + ":" + MongoWordUnknown:            true,

	CheckRedis + ":" + DoctorReasonTimedOut:        true,
	CheckRedis + ":" + DoctorReasonStateUnreadable: true,
	CheckRedis + ":" + RedisWordTooOldForUser:      true,
	CheckRedis + ":" + RedisWordUnknown:            true,
	CheckRedis + ":" + DoctorReasonRedisNotSecured: true, // recording works: a security warning, not missing data

	CheckProgramFolderRights + ":" + DoctorReasonNamedAccountCanWrite: true,
	CheckProgramFolderRights + ":" + DoctorReasonUnclassifiedACE:      true,
	CheckProgramFolderRights + ":" + DoctorReasonUnreadable:           true,
	CheckProgramFolderRights + ":" + DoctorReasonTimedOut:             true,

	CheckLeftovers + ":" + DoctorReasonStateUnreadable:  true,
	CheckLeftovers + ":" + DoctorReasonTimedOut:         true,
	CheckLeftovers + ":" + DoctorReasonOrphanSQLService: true,
	CheckLeftovers + ":" + DoctorReasonOrphanFiles:      true,
}

// TestDoctorReasonsMapOrAreListed is the BL-1173 closed-mapping guard: every reason in
// doctorReasonRegistry must either be mapped by state.FromDoctorCheck to a valid state.Answer, or be
// named in healthyOrInfoOnly above (never both), so a new reason cannot fall through unnoticed.
func TestDoctorReasonsMapOrAreListed(t *testing.T) {
	for _, e := range DoctorReasonRegistryEntries() {
		key := e.CheckID + ":" + e.Reason
		// needs-admin means the check did not run, so it carries no state on any check.
		listed := healthyOrInfoOnly[key] || e.Reason == DoctorReasonNeedsAdmin
		s, _, ok := state.FromDoctorCheck(e.CheckID, string(DoctorFail), e.Reason)
		switch {
		case !ok && !listed:
			t.Errorf("%s: state.FromDoctorCheck has no mapping and it is not on healthyOrInfoOnly; add one or the other", key)
		case ok && listed:
			t.Errorf("%s: mapped to %s but also listed in healthyOrInfoOnly; remove it from the allow-list", key, s)
		}
		if !ok {
			continue
		}
		ans := answerForCheck(DoctorCheck{ID: e.CheckID, State: DoctorFail, Reason: e.Reason})
		if ans == nil {
			t.Fatalf("%s: answerForCheck returned nil for a reason state.FromDoctorCheck maps", key)
		}
		if err := state.Validate(*ans); err != nil {
			t.Errorf("%s: answer %+v fails state.Validate: %v", key, ans, err)
		}
	}
}

// TestDoctorAnswerNilForHealthyCheck: an "ok" check never carries an answer, whatever its reason field
// happens to hold (ok checks never set one in practice, but the guard is on doctorState, not on reason).
func TestDoctorAnswerNilForHealthyCheck(t *testing.T) {
	if ans := answerForCheck(DoctorCheck{ID: CheckHostService, State: DoctorOK}); ans != nil {
		t.Fatalf("answer = %+v, want nil for an ok check", ans)
	}
}

// TestDoctorAnswerUnknownReason: a reason RunDoctor itself would never produce still answers nil rather
// than guessing, so a caller cannot be handed a fabricated state.
func TestDoctorAnswerUnknownReason(t *testing.T) {
	if ans := answerForCheck(DoctorCheck{ID: CheckHostService, State: DoctorFail, Reason: "not-a-real-reason"}); ans != nil {
		t.Fatalf("answer = %+v, want nil for an unmapped reason", ans)
	}
}

// TestDoctorFailingSQLReaderShowsAnswerState: BL-1173's concrete example. A failing sql-reader check
// (the SQL reader could not connect) carries an answer whose state an investigator can act on without
// reading the old doctor-only words.
func TestDoctorFailingSQLReaderShowsAnswerState(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.sqlStatus = SQLStatus{State: "backing-off", Reason: "connect"}
	env.sqlFound = true

	rep := RunDoctor(env, now)
	c := findCheck(t, rep, CheckSQLReader)
	if c.State != DoctorWarn && c.State != DoctorFail {
		t.Fatalf("sql-reader state = %s, want a failing state for this fixture", c.State)
	}
	if c.Answer == nil {
		t.Fatalf("sql-reader check %+v has no answer", c)
	}
	if c.Answer.State != state.StateServiceUnavailable && c.Answer.State != state.StateStaleOrFailed {
		t.Fatalf("answer.state = %q, want service_unavailable or stale_or_failed for reason %q", c.Answer.State, c.Reason)
	}
}

// A refused permission must stay insufficient_permissions with a closed grant word, never fall back to stale_or_failed/error for lack of a
// name (the review round caught exactly that).
func TestDoctorDeniedStaysInsufficientPermissions(t *testing.T) {
	for _, c := range []DoctorCheck{
		{ID: CheckSQLReader, State: DoctorFail, Reason: DoctorReasonDenied},
		{ID: CheckSQLReader, State: DoctorFail, Reason: DoctorReasonRights},
		{ID: CheckMongo, State: DoctorFail, Reason: MongoDenied},
		{ID: CheckRedis, State: DoctorFail, Reason: RedisDenied},
	} {
		a := answerForCheck(c)
		if a == nil || a.State != state.StateInsufficientPermissions {
			t.Errorf("%s/%s answer = %+v, want insufficient_permissions", c.ID, c.Reason, a)
		}
	}
}
