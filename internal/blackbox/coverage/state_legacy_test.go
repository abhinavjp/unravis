package coverage

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"

	"api-audit-explorer/internal/blackbox/state"
)

// coverageStatuses is the explicit list of old words. The test below parses
// coverage/types.go so a new Status constant fails here until it is mapped.
var coverageStatuses = []Status{
	Recording, Behind, Quiet, Stopped,
	NotRecorded, NotAllowed, CannotTell,
}

func TestLegacyCoverageMapping(t *testing.T) {
	// Constants cannot be enumerated by reflection, so read the source.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "types.go", nil, 0)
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
			t.Errorf("Status %q is new: add it to coverageStatuses and FromCoverage", w)
		}
	}
	for w := range listed {
		if !found[w] {
			t.Errorf("listed status %q no longer exists in coverage", w)
		}
	}

	want := map[string]struct {
		hasRecords bool
		state      state.State
		reason     string
	}{
		"recording":    {true, state.StateObserved, ""},
		"behind":       {true, state.StateStaleOrFailed, "partial"},
		"quiet":        {false, state.StateNoIncident, ""},
		"stopped":      {false, state.StateStaleOrFailed, "stale"},
		"not-recorded": {false, state.StateNoData, ""},
		"not-allowed":  {false, state.StateInsufficientPermissions, ""},
		"cannot-tell":  {false, state.StateStaleOrFailed, "partial"},
	}
	for w := range listed {
		exp, ok := want[w]
		if !ok {
			t.Errorf("%q has no expectation in this test", w)
			continue
		}
		s, r, ok := state.FromCoverage(w, exp.hasRecords, "")
		if !ok || s != exp.state || r != exp.reason {
			t.Errorf("state.FromCoverage(%q) = %s/%q/%v, want %s/%q", w, s, r, ok, exp.state, exp.reason)
		}
		checkAnswerable(t, s, r)
	}
	if s, _, _ := state.FromCoverage("recording", false, ""); s != state.StateNoIncident {
		t.Errorf("recording without records = %s, want no_incident", s)
	}
	if _, _, ok := state.FromCoverage("brand-new", false, ""); ok {
		t.Error("unknown status must not map")
	}
}

func TestLegacySQLVerdicts(t *testing.T) {
	want := map[string]struct {
		state  state.State
		reason string
	}{
		"too-many-rights": {state.StateInsufficientPermissions, ""},
		"needs-grant":     {state.StateInsufficientPermissions, ""},
		"denied":          {state.StateInsufficientPermissions, ""},
		"not-installed":   {state.StateServiceUnavailable, "not_installed"},
		"not-recording":   {state.StateDisabled, ""},
		"not-reported":    {state.StateServiceUnavailable, "unknown"},
	}
	for w, exp := range want {
		// The judge turns these words into a coverage status, so they must
		// also win over that status inside FromCoverage.
		s, r, ok := state.FromSQLVerdict(w)
		if !ok || s != exp.state || r != exp.reason {
			t.Errorf("state.FromSQLVerdict(%q) = %s/%q/%v", w, s, r, ok)
		}
		checkAnswerable(t, s, r)
		judged := string(SQLStatus(w))
		if judged == "" {
			t.Errorf("coverage no longer knows verdict %q", w)
			continue
		}
		s2, r2, ok := state.FromCoverage(judged, false, w)
		if !ok || s2 != exp.state || r2 != exp.reason {
			t.Errorf("state.FromCoverage(%q,_,%q) = %s/%q/%v", judged, w, s2, r2, ok)
		}
	}
	if _, _, ok := state.FromSQLVerdict("mystery"); ok {
		t.Error("unknown verdict must not map")
	}
}

// checkAnswerable proves a mapped state and reason can be a real Answer.
func checkAnswerable(t *testing.T, s state.State, reason string) {
	t.Helper()
	known := false
	for _, k := range state.All {
		known = known || k == s
	}
	if !known {
		t.Errorf("mapped to unknown state %q", s)
	}
	switch s {
	case state.StateServiceUnavailable:
		if _, err := state.ServiceUnavailable(reason); err != nil {
			t.Error(err)
		}
	case state.StateStaleOrFailed:
		if _, err := state.StaleOrFailed(-1, reason); err != nil {
			t.Error(err)
		}
	default:
		if reason != "" {
			t.Errorf("%s must not carry reason %q", s, reason)
		}
	}
}
