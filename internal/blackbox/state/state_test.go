package state

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/coverage"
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

// coverageStatuses is the explicit list of old words. The test below parses
// coverage/types.go so a new Status constant fails here until it is mapped.
var coverageStatuses = []coverage.Status{
	coverage.Recording, coverage.Behind, coverage.Quiet, coverage.Stopped,
	coverage.NotRecorded, coverage.NotAllowed, coverage.CannotTell,
}

func TestLegacyCoverageMapping(t *testing.T) {
	// Constants cannot be enumerated by reflection, so read the source.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../coverage/types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "Status" {
			return true
		}
		for _, v := range vs.Values {
			if lit, ok := v.(*ast.BasicLit); ok {
				w, _ := strconv.Unquote(lit.Value)
				found[w] = true
			}
		}
		return true
	})
	listed := map[string]bool{}
	for _, s := range coverageStatuses {
		listed[string(s)] = true
	}
	if len(listed) != 7 {
		t.Fatalf("expected seven listed statuses, got %d", len(listed))
	}
	for w := range found {
		if !listed[w] {
			t.Errorf("coverage.Status %q is new: add it to coverageStatuses and FromCoverage", w)
		}
	}
	for w := range listed {
		if !found[w] {
			t.Errorf("listed status %q no longer exists in coverage", w)
		}
	}

	want := map[string]struct {
		hasRecords bool
		state      State
		reason     string
	}{
		"recording":    {true, StateObserved, ""},
		"behind":       {true, StateStaleOrFailed, "partial"},
		"quiet":        {false, StateNoIncident, ""},
		"stopped":      {false, StateStaleOrFailed, "stale"},
		"not-recorded": {false, StateNoData, ""},
		"not-allowed":  {false, StateInsufficientPermissions, ""},
		"cannot-tell":  {false, StateStaleOrFailed, "partial"},
	}
	for w := range listed {
		exp, ok := want[w]
		if !ok {
			t.Errorf("%q has no expectation in this test", w)
			continue
		}
		s, r, ok := FromCoverage(w, exp.hasRecords, "")
		if !ok || s != exp.state || r != exp.reason {
			t.Errorf("FromCoverage(%q) = %s/%q/%v, want %s/%q", w, s, r, ok, exp.state, exp.reason)
		}
		checkAnswerable(t, s, r)
	}
	if s, _, _ := FromCoverage("recording", false, ""); s != StateNoIncident {
		t.Errorf("recording without records = %s, want no_incident", s)
	}
	if _, _, ok := FromCoverage("brand-new", false, ""); ok {
		t.Error("unknown status must not map")
	}
}

func TestLegacySQLVerdicts(t *testing.T) {
	want := map[string]struct {
		state  State
		reason string
	}{
		"too-many-rights": {StateInsufficientPermissions, ""},
		"needs-grant":     {StateInsufficientPermissions, ""},
		"denied":          {StateInsufficientPermissions, ""},
		"not-installed":   {StateServiceUnavailable, "not_installed"},
		"not-recording":   {StateDisabled, ""},
		"not-reported":    {StateServiceUnavailable, "unknown"},
	}
	for w, exp := range want {
		// The judge turns these words into a coverage status, so they must
		// also win over that status inside FromCoverage.
		s, r, ok := FromSQLVerdict(w)
		if !ok || s != exp.state || r != exp.reason {
			t.Errorf("FromSQLVerdict(%q) = %s/%q/%v", w, s, r, ok)
		}
		checkAnswerable(t, s, r)
		judged := string(coverage.SQLStatus(w))
		if judged == "" {
			t.Errorf("coverage no longer knows verdict %q", w)
			continue
		}
		s2, r2, ok := FromCoverage(judged, false, w)
		if !ok || s2 != exp.state || r2 != exp.reason {
			t.Errorf("FromCoverage(%q,_,%q) = %s/%q/%v", judged, w, s2, r2, ok)
		}
	}
	if _, _, ok := FromSQLVerdict("mystery"); ok {
		t.Error("unknown verdict must not map")
	}
}

// checkAnswerable proves a mapped state and reason can be a real Answer.
func checkAnswerable(t *testing.T, s State, reason string) {
	t.Helper()
	known := false
	for _, k := range All {
		known = known || k == s
	}
	if !known {
		t.Errorf("mapped to unknown state %q", s)
	}
	switch s {
	case StateServiceUnavailable:
		if _, err := ServiceUnavailable(reason); err != nil {
			t.Error(err)
		}
	case StateStaleOrFailed:
		if _, err := StaleOrFailed(-1, reason); err != nil {
			t.Error(err)
		}
	default:
		if reason != "" {
			t.Errorf("%s must not carry reason %q", s, reason)
		}
	}
}
