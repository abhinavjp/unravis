package coverage

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/state"
)

func TestSQLStateTable(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-30 * time.Second)
	old := now.Add(-10 * time.Minute)

	cases := []struct {
		name      string
		in        SQLStateInput
		wantState state.State
		wantReas  string
		wantSvc   string
		wantProf  string
		wantRead  bool
	}{
		{
			name:      "not installed",
			in:        SQLStateInput{ServiceState: ServiceNotInstalled, Profile: "standard", AgeSeconds: -1, Now: now},
			wantState: state.StateServiceUnavailable, wantReas: "not_installed", wantSvc: ServiceNotInstalled, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "needs grant",
			in:        SQLStateInput{ServiceState: ServiceNeedsGrant, MissingGrant: "permission", Profile: "everything", AgeSeconds: -1, Now: now},
			wantState: state.StateInsufficientPermissions, wantReas: "", wantSvc: ServiceNeedsGrant, wantProf: ProfileEverything, wantRead: false,
		},
		{
			name:      "working with rows",
			in:        SQLStateInput{ServiceState: ServiceWorking, Profile: "deep", Recorded: true, Readable: true, RowCount: 12, NewestAt: &recent, AgeSeconds: 30, Now: now},
			wantState: state.StateObserved, wantReas: "", wantSvc: ServiceWorking, wantProf: ProfileDeep, wantRead: true,
		},
		{
			name:      "working no rows is no_data, never no_incident (host ticks are not SQL evidence)",
			in:        SQLStateInput{ServiceState: ServiceWorking, Profile: "standard", Readable: false, AgeSeconds: -1, Now: now},
			wantState: state.StateNoData, wantReas: "", wantSvc: ServiceWorking, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "working no rows without samples -> falls back to no_data",
			in:        SQLStateInput{ServiceState: ServiceWorking, Profile: "standard", Readable: false, AgeSeconds: -1, Now: now},
			wantState: state.StateNoData, wantReas: "", wantSvc: ServiceWorking, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "turned off",
			in:        SQLStateInput{ServiceState: ServiceTurnedOff, Profile: "standard", AgeSeconds: -1, Now: now},
			wantState: state.StateDisabled, wantReas: "", wantSvc: ServiceTurnedOff, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "stopped and stale",
			in:        SQLStateInput{ServiceState: ServiceStopped, Profile: "standard", SQLStale: true, NewestAt: &old, AgeSeconds: 600, Now: now},
			wantState: state.StateStaleOrFailed, wantReas: "stale", wantSvc: ServiceStopped, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "status file unreadable -> unknown",
			in:        SQLStateInput{ServiceState: ServiceUnknown, Profile: "", AgeSeconds: -1, Now: now},
			wantState: state.StateServiceUnavailable, wantReas: "unknown", wantSvc: ServiceUnknown, wantProf: ProfileUnknown, wantRead: false,
		},
		{
			name:      "recorded true via sqlHost only, never observed",
			in:        SQLStateInput{ServiceState: ServiceWorking, Profile: "standard", Recorded: true, Readable: false, HostCountersOnly: true, RowCount: 0, NewestAt: &recent, AgeSeconds: 30, Now: now},
			wantState: state.StateNoData, wantReas: "", wantSvc: ServiceWorking, wantProf: ProfileStandard, wantRead: false,
		},
		{
			name:      "invalid grant name falls back safely",
			in:        SQLStateInput{ServiceState: ServiceNeedsGrant, MissingGrant: "bad\nname", Profile: "weird", AgeSeconds: -1, Now: now},
			wantState: state.StateNoData, wantReas: "", wantSvc: ServiceNeedsGrant, wantProf: ProfileUnknown, wantRead: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SQLState(tc.in)
			if got.State != tc.wantState || got.StateReason != tc.wantReas || got.ServiceState != tc.wantSvc || got.Profile != tc.wantProf || got.Readable != tc.wantRead {
				t.Fatalf("got %+v, want state=%q reason=%q svc=%q prof=%q readable=%v", got, tc.wantState, tc.wantReas, tc.wantSvc, tc.wantProf, tc.wantRead)
			}
			if got.Say == "" {
				t.Fatal("empty say")
			}
			if tc.in.HostCountersOnly && !strings.Contains(got.Say, "sqlHost") {
				t.Errorf("expected sqlHost note in say: %q", got.Say)
			}
		})
	}
}

// A window that ended long before now is history: the recording being old now must not turn rows inside it into stale_or_failed.
func TestSQLStateAPastWindowIsNotStaleBecauseTheRecordingIsOld(t *testing.T) {
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	newest := now.Add(-3 * time.Hour)
	in := SQLStateInput{ServiceState: ServiceWorking, Recorded: true, Readable: true, RowCount: 5, NewestAt: &newest, SQLStale: true, HostStale: true, AgeSeconds: 10800, Now: now}

	in.WindowEnd = now.Add(-2 * time.Hour)
	if got := SQLState(in); got.State != "observed" {
		t.Errorf("past window with rows: state = %s, want observed", got.State)
	}
	in.WindowEnd = now // a live window with an old newest row is the stale case
	if got := SQLState(in); got.State != "stale_or_failed" {
		t.Errorf("live window with old rows: state = %s, want stale_or_failed", got.State)
	}
	in.WindowEnd = time.Time{} // unknown window end counts as live
	if got := SQLState(in); got.State != "stale_or_failed" {
		t.Errorf("unknown window end: state = %s, want stale_or_failed", got.State)
	}
}
