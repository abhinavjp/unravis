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

func TestSQLKindStatesUnknownSettingsReturnsNil(t *testing.T) {
	out := SQLKindStates(SQLKindInput{Known: false, Recorded: StandardSQLKinds(), Service: ServiceWorking, Readable: true})
	if out != nil {
		t.Fatalf("out = %v, want nil when settings are not known", out)
	}
}

func TestSQLKindStatesObservedNoDataAndDisabled(t *testing.T) {
	out := SQLKindStates(SQLKindInput{
		Known:    true,
		Recorded: append(append([]string{}, StandardSQLKinds()...), "qhash"),
		Rows:     map[string]int{"requests": 5},
		Service:  ServiceWorking,
		Readable: true,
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
		Rows:     map[string]int{"requests": 9}, // rows must not override a down service: no evidence beats a clean signal here
		Service:  ServiceStopped,
		Readable: false,
		Profile:  "standard",
	})
	requests, ok := findKind(out, "requests")
	if !ok {
		t.Fatal("requests missing")
	}
	if requests.State != string(state.StateObserved) {
		t.Errorf("requests with rows = %+v, want observed even though the service is stopped (rows are direct evidence)", requests)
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
	out := SQLKindStates(SQLKindInput{Known: true, Recorded: StandardSQLKinds(), Service: ServiceWorking, Readable: true, Profile: "standard"})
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
	out := SQLKindStates(SQLKindInput{Known: true, Recorded: nil, Service: ServiceWorking, Readable: true, Profile: "standard"})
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
