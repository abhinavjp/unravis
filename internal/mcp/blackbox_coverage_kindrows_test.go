package mcp

import (
	"encoding/json"
	"testing"

	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/blackbox/state"
)

// BL-1177: with row counts from the app the coverage tool names each SQL kind of a working service, and lists an
// optional kind it saw no row of without calling it disabled (it cannot see the profile, so that would be a guess).
func TestBBSQLKindsFromRows(t *testing.T) {
	long := &bbSeriesIn{}
	if err := json.Unmarshal([]byte(`{"sql":{"rowsByKind":{"qhash":3,"waiting":2}}}`), long); err != nil {
		t.Fatal(err)
	}
	read := func(truncated bool) map[string]string {
		ct := BlackboxCoverageType{Type: bbTypeSQL, ServiceState: coverage.ServiceWorking, Readable: true}
		ct.Kinds = bbSQLKinds(&ct, nil, long, truncated, false)
		out := map[string]string{}
		for _, k := range ct.Kinds {
			out[k.Kind] = k.State
		}
		return out
	}
	got := read(false)
	if got["waiting"] != string(state.StateObserved) || got["qhash"] != string(state.StateObserved) {
		t.Fatalf("kinds with rows are not observed: %v", got)
	}
	if got["locks"] != string(state.StateNoData) {
		t.Fatalf("an optional kind with no row must be listed, never as disabled: %v", got)
	}
	var quiet string
	for _, k := range coverage.StandardSQLKinds() {
		if k != "qhash" {
			quiet = k
			break
		}
	}
	if got[quiet] != string(state.StateNoData) {
		t.Fatalf("%s with no row = %q, want no_data", quiet, got[quiet])
	}
	if cut := read(true); cut[quiet] == string(state.StateNoData) {
		t.Fatalf("a cut read claims no data for %s", quiet)
	}
}
