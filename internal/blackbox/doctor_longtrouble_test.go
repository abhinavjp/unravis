package blackbox

import (
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

type fakeSQLReaderEnv struct {
	DoctorEnv
}

func (fakeSQLReaderEnv) SQLLatchAutoOff(string) (bool, error) {
	return false, nil
}

func TestEvalSQLReaderLongTrouble(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	c := evalSQLReader(
		fakeSQLReaderEnv{},
		true, true, false, "folder",
		SvcRunning, nil,
		SQLStatus{Enabled: true, State: "backing-off", Failures: 50, Reason: bbsql.ReasonConnect},
		SQLFacts{},
		time.Minute, true, now,
	)
	if c.ID != CheckSQLReader || c.State != DoctorWarn || c.Reason != DoctorReasonConnect {
		t.Fatalf("unexpected check: %+v", c)
	}
	if !strings.Contains(c.Say, "50 reads in a row") || !strings.Contains(c.Say, "every 15 minutes") {
		t.Errorf("unexpected say: %q", c.Say)
	}
	if !strings.Contains(c.Say, "Last reason: "+SQLReasonSay(bbsql.ReasonConnect)) {
		t.Errorf("missing last reason in say: %q", c.Say)
	}
	if c.Facts["failures"] != 50 {
		t.Errorf("expected failures=50 in facts, got %+v", c.Facts)
	}
	wantFix := lookupReason(CheckSQLReader, DoctorReasonConnect).Fix
	if !slices.Equal(c.Fix, wantFix) {
		t.Errorf("fix = %v, want %v", c.Fix, wantFix)
	}
	if strings.Contains(c.Say, "\\") || strings.Contains(c.Say, "Error") || strings.Contains(c.Say, "/") {
		t.Errorf("unexpected path/error text in %q", c.Say)
	}

	cNoReason := evalSQLReader(
		fakeSQLReaderEnv{},
		true, true, false, "folder",
		SvcRunning, nil,
		SQLStatus{Enabled: true, State: "backing-off", Failures: 50},
		SQLFacts{},
		time.Minute, true, now,
	)
	if cNoReason.State != DoctorWarn || cNoReason.Reason != DoctorReasonWaiting {
		t.Fatalf("unexpected check without reason: %+v", cNoReason)
	}
	if !strings.Contains(cNoReason.Say, "50 reads in a row") || !strings.Contains(cNoReason.Say, "every 15 minutes") {
		t.Errorf("unexpected say without reason: %q", cNoReason.Say)
	}
	if cNoReason.Facts["failures"] != 50 {
		t.Errorf("expected failures=50 in facts without reason, got %+v", cNoReason.Facts)
	}
	wantWaitingFix := lookupReason(CheckSQLReader, DoctorReasonWaiting).Fix
	if !slices.Equal(cNoReason.Fix, wantWaitingFix) {
		t.Errorf("fix without reason = %v, want %v", cNoReason.Fix, wantWaitingFix)
	}
	if strings.Contains(cNoReason.Say, "\\") || strings.Contains(cNoReason.Say, "Error") || strings.Contains(cNoReason.Say, "/") {
		t.Errorf("unexpected path/error text in %q", cNoReason.Say)
	}
}
