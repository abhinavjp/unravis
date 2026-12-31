package coverage

import (
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox/state"
)

func findKind(states []SQLKindState, kind string) (SQLKindState, bool) {
	for _, s := range states {
		if s.Kind == kind {
			return s, true
		}
	}
	return SQLKindState{}, false
}

// validateKindState rebuilds a minimal state.Answer from (State, StateReason) with safe placeholder evidence for
// whatever fields that state needs but SQLKindState does not carry, then checks it against state.Validate. This
// proves the (state, stateReason) pair SQLKindStates hands out is always one of the closed, well-formed
// combinations the shared state package recognizes, never a mismatched one (for example disabled with a reason).
func validateKindState(t *testing.T, ks SQLKindState) {
	t.Helper()
	a := state.Answer{State: state.State(ks.State), Reason: ks.StateReason}
	now := time.Now().UTC()
	switch a.State {
	case state.StateObserved:
		a.NewestAt, a.Count = &now, 1
	case state.StateNoIncident:
		a.Samples, a.LastOKAt = 1, &now
	case state.StateDisabled:
		a.Setting = "sql.extras:x"
	case state.StateInsufficientPermissions:
		a.Missing = "x"
	case state.StateRecordedNotExposed:
		a.Door = "cli"
	case state.StateStaleOrFailed:
		if a.Reason == "" {
			age := int64(0)
			a.AgeSeconds = &age
		}
	}
	if err := state.Validate(a); err != nil {
		t.Errorf("kind %s state %s/%s fails state.Validate: %v", ks.Kind, ks.State, ks.StateReason, err)
	}
}

// BL-1177: settings that cannot be seen never hide a kind, and never make one "disabled".
func TestSQLKindStatesUnknownSettingsListEveryKindAndGuessNothing(t *testing.T) {
	out := SQLKindStates(SQLKindInput{Recorded: StandardSQLKinds(), Service: ServiceWorking, Rows: map[string]int{"qhash": 3}})
	if want := len(bbsql.SampleKinds) - len(legacySQLKinds); len(out) != want {
		t.Fatalf("%d kinds, want %d", len(out), want)
	}
	for _, k := range out {
		validateKindState(t, k)
		want := "no_data"
		if k.Kind == "qhash" {
			want = "observed"
		}
		if k.State != want || k.Rows == nil || k.Setting != "" {
			t.Errorf("%+v, want %s with a row count and no setting", k, want)
		}
		if hint := strings.Contains(k.Say, "may be switched off"); hint != (want == "no_data" && !slices.Contains(StandardSQLKinds(), k.Kind)) {
			t.Errorf("%s: say %q", k.Kind, k.Say)
		}
	}
}

// BL-1177: every state of the SQL service, over every kind of the registry: none is dropped, each has its row count and its evidence.
func TestSQLKindStatesPerServiceStateListEveryKind(t *testing.T) {
	for _, c := range []struct {
		name, service, grant, state, reason, setting, missing, say string
		locked, cut, uncounted                                     bool
	}{
		{name: "not installed", service: ServiceNotInstalled, state: "service_unavailable", reason: "not_installed"},
		{name: "stopped", service: ServiceStopped, state: "service_unavailable", reason: "stopped"},
		{name: "cannot say", service: ServiceUnknown, state: "service_unavailable", reason: "unknown"},
		{name: "turned off", service: ServiceTurnedOff, state: "disabled", setting: "sql", say: "setting sql"},
		{name: "right missing", service: ServiceNeedsGrant, grant: "permission", state: "insufficient_permissions", missing: "permission", say: "VIEW SERVER STATE"},
		{name: "too many rights", service: ServiceNeedsGrant, grant: bbsql.CodeTooManyRights, state: "insufficient_permissions", missing: bbsql.CodeTooManyRights, say: "more rights"},
		{name: "sign-in refused", service: ServiceNeedsGrant, grant: bbsql.CodeLoginFailed, state: "insufficient_permissions", missing: bbsql.CodeLoginFailed, say: "sign-in"},
		{name: "files locked", service: ServiceWorking, locked: true, state: "insufficient_permissions", missing: sqlSampleFiles, say: "administrator"},
		{name: "read cut", service: ServiceWorking, cut: true, state: "stale_or_failed", reason: "partial"},
		{name: "not counted", service: ServiceWorking, uncounted: true, state: "stale_or_failed", reason: "partial"},
		{name: "never recorded", service: ServiceWorking, state: "no_data"},
	} {
		in := SQLKindInput{Recorded: allSQLKinds(), Known: true, Profile: ProfileDeep, Service: c.service, MissingGrant: c.grant, Locked: c.locked, Cut: c.cut, Rows: map[string]int{}}
		if c.uncounted {
			in.Rows = nil
		}
		out := SQLKindStates(in)
		if len(out) != len(allSQLKinds()) {
			t.Fatalf("%s: %d kinds, want all %d", c.name, len(out), len(allSQLKinds()))
		}
		for _, k := range out {
			validateKindState(t, k)
			if k.State != c.state || k.StateReason != c.reason || k.Setting != c.setting || k.Missing != c.missing || !strings.Contains(k.Say, c.say) {
				t.Errorf("%s: %+v", c.name, k)
			}
			if (k.Rows == nil) != c.uncounted || k.Rows != nil && *k.Rows != 0 {
				t.Errorf("%s: %s rows %v", c.name, k.Kind, k.Rows)
			}
		}
	}
}

func TestSQLKindStatesObservedNoDataAndDisabled(t *testing.T) {
	out := SQLKindStates(SQLKindInput{
		Known:    true,
		Recorded: append(append([]string{}, StandardSQLKinds()...), "qhash"),
		Rows:     map[string]int{"requests": 5},
		Service:  ServiceWorking,
		Profile:  "standard",
	})
	if out == nil {
		t.Fatal("out is nil, want entries")
	}

	requests, ok := findKind(out, "requests")
	if !ok || requests.State != string(state.StateObserved) {
		t.Errorf("requests = %+v, want observed", requests)
	}
	waits, ok := findKind(out, "waits")
	if !ok || waits.State != string(state.StateNoData) {
		t.Errorf("waits = %+v, want no_data (recorded, no rows, service working and readable)", waits)
	}
	blocking, ok := findKind(out, "blocking")
	if !ok || blocking.State != string(state.StateDisabled) {
		t.Errorf("blocking = %+v, want disabled (not in Recorded)", blocking)
	}
	if blocking.StateReason != "" {
		t.Errorf("disabled must carry no stateReason, got %q", blocking.StateReason)
	}
	if !strings.Contains(blocking.Say, "standard") || !strings.Contains(blocking.Say, "Full blocking chain") {
		t.Errorf("disabled say must name the profile and the plain kind name: %q", blocking.Say)
	}

	for _, ks := range out {
		validateKindState(t, ks)
	}
}

func TestSQLKindStatesServiceDownInheritsForEveryRecordedKind(t *testing.T) {
	out := SQLKindStates(SQLKindInput{
		Known:    true,
		Recorded: StandardSQLKinds(),
		Rows:     map[string]int{"requests": 9}, // in a live window rows must not override a down service, as for the sql entry
		Service:  ServiceStopped,
		Profile:  "standard",
	})
	requests, ok := findKind(out, "requests")
	if !ok {
		t.Fatal("requests missing")
	}
	if requests.State != string(state.StateServiceUnavailable) {
		t.Errorf("requests with rows in a LIVE window = %+v, want the service-down answer (as the sql entry gives): rows that may be old do not stand against a stopped service", requests)
	}
	waits, ok := findKind(out, "waits")
	if !ok || waits.State != string(state.StateServiceUnavailable) || waits.StateReason != "stopped" {
		t.Errorf("waits = %+v, want service_unavailable/stopped, the same the sql entry itself carries for a stopped service", waits)
	}
	for _, ks := range out {
		validateKindState(t, ks)
	}
}

func TestSQLKindStatesNotServedKindIsAbsent(t *testing.T) {
	out := SQLKindStates(SQLKindInput{Known: true, Recorded: StandardSQLKinds(), Service: ServiceWorking, Profile: "standard"})
	for kind := range bbsql.NotServedKinds {
		if _, ok := findKind(out, kind); ok {
			t.Errorf("a not-served kind %q must never appear in SQLKindStates output", kind)
		}
	}
	// qtext in particular must be absent: it is scrubbed statement text, never served to any reader.
	if _, ok := findKind(out, "qtext"); ok {
		t.Error("qtext must be absent")
	}
}

func TestSQLKindStatesCoverEverySampleKind(t *testing.T) {
	out := SQLKindStates(SQLKindInput{Known: true, Recorded: nil, Service: ServiceWorking, Profile: "standard"})
	// Every served kind except the legacy ones (a kind nobody can tick any more is not listed).
	if want := len(bbsql.SampleKinds) - len(legacySQLKinds); len(out) != want {
		t.Fatalf("len(out) = %d, want %d (every kind bbsql can serve, without the legacy ones)", len(out), want)
	}
	if _, ok := findKind(out, "health"); ok {
		t.Error("the legacy health kind must not be listed: it cannot be ticked")
	}
	for kind := range bbsql.SampleKinds {
		if legacySQLKinds[kind] {
			continue
		}
		if !slices.ContainsFunc(out, func(ks SQLKindState) bool { return ks.Kind == kind }) {
			t.Errorf("kind %q from bbsql.SampleKinds is missing from the output", kind)
		}
	}
}

// A window that ended long ago is history: a service that is down NOW says nothing about the rows inside it, so the kind with rows is
// observed (the same rule SQLState applies to the sql entry).
func TestSQLKindStatesRowsInAPastWindowAreObservedWhateverTheServiceDoesNow(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	out := SQLKindStates(SQLKindInput{
		Known: true, Recorded: StandardSQLKinds(), Rows: map[string]int{"requests": 9},
		Service: ServiceStopped, Profile: "standard", Now: now, WindowEnd: now.Add(-3 * time.Hour),
	})
	if r, ok := findKind(out, "requests"); !ok || r.State != string(state.StateObserved) {
		t.Errorf("requests = %+v, want observed for a past window", r)
	}
	if w, ok := findKind(out, "waits"); !ok || w.State == string(state.StateObserved) {
		t.Errorf("waits = %+v, a kind with no rows is never observed", w)
	}
}

// An explicit sql.checks list decides what is recorded: a kind left out is disabled by sql.checks, and the Say does not blame the profile.
func TestSQLKindStatesNameSqlChecksWhenTheListIsExplicit(t *testing.T) {
	out := SQLKindStates(SQLKindInput{Known: true, Recorded: StandardSQLKinds(), Service: ServiceWorking, Profile: "everything", ChecksExplicit: true})
	b, ok := findKind(out, "blocking")
	if !ok || b.State != string(state.StateDisabled) {
		t.Fatalf("blocking = %+v, want disabled", b)
	}
	if strings.Contains(b.Say, "profile") {
		t.Errorf("an explicit checks list is not the profile, but the Say blames it: %q", b.Say)
	}
}

// BL-1172: a kind with a setting of its own is neither Standard nor blamed on the profile.
func TestSQLKindStatesQueryStoreNamesItsSetting(t *testing.T) {
	if slices.Contains(StandardSQLKinds(), "querystore") {
		t.Fatal("querystore is opt-in, not Standard")
	}
	find := func(in SQLKindInput) SQLKindState {
		for _, k := range SQLKindStates(in) {
			if k.Kind == "querystore" {
				return k
			}
		}
		t.Fatal("querystore is not listed")
		return SQLKindState{}
	}
	in := SQLKindInput{Recorded: StandardSQLKinds(), Service: ServiceWorking, Known: true, Profile: "deep"}
	for _, explicit := range []bool{false, true} {
		in.ChecksExplicit = explicit
		if k := find(in); k.State != "disabled" || !strings.Contains(k.Say, "config set sql.queryStore on") || strings.Contains(k.Say, "profile") || strings.Contains(k.Say, "Tick") {
			t.Errorf("off: %+v", k)
		}
	}
	in.Recorded = append(in.Recorded, "querystore")
	in.Rows = map[string]int{"querystore": 2}
	if k := find(in); k.State != "observed" {
		t.Errorf("on with rows: %+v", k)
	}
}
