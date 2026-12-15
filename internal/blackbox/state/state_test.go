package state

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestConstructors(t *testing.T) {
	cases := []struct {
		name string
		make func() (Answer, error)
		ok   bool
	}{
		{"observed ok", func() (Answer, error) { return Observed(t0, 3) }, true},
		{"observed non-UTC input is converted", func() (Answer, error) {
			return Observed(t0.In(time.FixedZone("x", 3600)), 1)
		}, true},
		{"observed zero count", func() (Answer, error) { return Observed(t0, 0) }, false},
		{"observed negative count", func() (Answer, error) { return Observed(t0, -1) }, false},
		{"observed missing newest", func() (Answer, error) { return Observed(time.Time{}, 1) }, false},

		{"no_incident ok", func() (Answer, error) { return NoIncident(5, t0) }, true},
		{"no_incident no samples", func() (Answer, error) { return NoIncident(0, t0) }, false},
		{"no_incident missing lastOK", func() (Answer, error) { return NoIncident(5, time.Time{}) }, false},

		{"no_data ok without setting", func() (Answer, error) { return NoData("") }, true},
		{"no_data ok with setting", func() (Answer, error) { return NoData("sql.profile") }, true},
		{"no_data bad setting", func() (Answer, error) { return NoData("bad\nsetting") }, false},

		{"disabled ok", func() (Answer, error) { return Disabled("sql.queryText") }, true},
		{"disabled missing setting", func() (Answer, error) { return Disabled("") }, false},

		{"service_unavailable ok", func() (Answer, error) { return ServiceUnavailable("stopped") }, true},
		{"service_unavailable missing reason", func() (Answer, error) { return ServiceUnavailable("") }, false},
		{"service_unavailable bad reason", func() (Answer, error) { return ServiceUnavailable("broken") }, false},

		{"insufficient_permissions ok", func() (Answer, error) { return InsufficientPermissions("VIEW SERVER STATE") }, true},
		{"insufficient_permissions missing", func() (Answer, error) { return InsufficientPermissions("") }, false},
		{"insufficient_permissions too long", func() (Answer, error) {
			return InsufficientPermissions(strings.Repeat("a", maxNameLen+1))
		}, false},
		{"insufficient_permissions non-ASCII", func() (Answer, error) { return InsufficientPermissions("rechté") }, false},

		{"recorded_not_exposed ok", func() (Answer, error) { return RecordedNotExposed("mcp") }, true},
		{"recorded_not_exposed missing door", func() (Answer, error) { return RecordedNotExposed("") }, false},
		{"recorded_not_exposed bad door", func() (Answer, error) { return RecordedNotExposed("fax") }, false},

		{"stale_or_failed age only", func() (Answer, error) { return StaleOrFailed(600, "") }, true},
		{"stale_or_failed reason only", func() (Answer, error) { return StaleOrFailed(-1, "error") }, true},
		{"stale_or_failed neither", func() (Answer, error) { return StaleOrFailed(-1, "") }, false},
		{"stale_or_failed bad reason", func() (Answer, error) { return StaleOrFailed(-1, "sad") }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := c.make()
			if c.ok {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if a.Say == "" {
					t.Fatal("say is empty")
				}
				if err := Validate(a); err != nil {
					t.Fatalf("constructed answer fails Validate: %v", err)
				}
			} else if err == nil {
				t.Fatalf("expected an error, got %+v", a)
			}
		})
	}
}

func TestJSONRoundTrip(t *testing.T) {
	makers := []func() (Answer, error){
		func() (Answer, error) { return Observed(t0, 2) },
		func() (Answer, error) { return NoIncident(9, t0) },
		func() (Answer, error) { return NoData("sql.profile") },
		func() (Answer, error) { return Disabled("sql.profile") },
		func() (Answer, error) { return ServiceUnavailable("not_installed") },
		func() (Answer, error) { return InsufficientPermissions("VIEW SERVER STATE") },
		func() (Answer, error) { return RecordedNotExposed("ui") },
		func() (Answer, error) { return StaleOrFailed(120, "stale") },
	}
	if len(makers) != len(All) {
		t.Fatalf("%d makers for %d states", len(makers), len(All))
	}
	for i, mk := range makers {
		a, err := mk()
		if err != nil {
			t.Fatal(err)
		}
		if a.State != All[i] {
			t.Fatalf("maker %d built %s, want %s", i, a.State, All[i])
		}
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var back Answer
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatalf("%s: %v (%s)", a.State, err, b)
		}
		b2, _ := json.Marshal(back)
		if string(b) != string(b2) {
			t.Fatalf("%s: round trip changed %s -> %s", a.State, b, b2)
		}
	}
}

func TestJSONRejects(t *testing.T) {
	cases := []struct{ name, in string }{
		{"observed no evidence", `{"state":"observed","say":"x"}`},
		{"observed zero count", `{"state":"observed","newestAt":"2026-12-01T10:00:00Z","count":0}`},
		{"observed non-UTC", `{"state":"observed","newestAt":"2026-12-01T10:00:00+01:00","count":1}`},
		{"unknown state", `{"state":"fine"}`},
		{"empty state", `{}`},
		{"no_incident no samples", `{"state":"no_incident","lastOkAt":"2026-12-01T10:00:00Z"}`},
		{"disabled no setting", `{"state":"disabled"}`},
		{"service_unavailable no why", `{"state":"service_unavailable"}`},
		{"stale_or_failed nothing", `{"state":"stale_or_failed"}`},
		{"reason on observed", `{"state":"observed","newestAt":"2026-12-01T10:00:00Z","count":1,"reason":"stale"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var a Answer
			if err := json.Unmarshal([]byte(c.in), &a); err == nil {
				t.Fatalf("expected an error, got %+v", a)
			}
		})
	}
}

func TestZeroActivityNeverObserved(t *testing.T) {
	if _, err := Observed(t0, 0); err == nil {
		t.Fatal("Count 0 must not be observed")
	}
	if err := Validate(Answer{State: StateObserved, NewestAt: &t0, Count: 0}); err == nil {
		t.Fatal("hand-built observed with Count 0 must fail")
	}
}

func TestSayForEveryState(t *testing.T) {
	for _, s := range All {
		if SayFor(s) == "" {
			t.Errorf("no say text for %s", s)
		}
	}
	if SayFor("nope") != "" {
		t.Error("unknown state must have no say text")
	}
}
