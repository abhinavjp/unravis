package items

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1018: the process scope rides on the Recorder selection and patch as a field of its own, not as a catalog item.
func TestProcessScopeIsNotACatalogItem(t *testing.T) {
	a, _ := ForArea(AreaRecorder)
	for _, i := range a.Items {
		if i.ID == "processScope" || i.ID == "allProcesses" {
			t.Fatalf("the process scope is listed as item %q: a picker would show it", i.ID)
		}
	}
}

// BL-1018: table test for each level round-tripping through selection and patch.
func TestProcessScopeRoundTripsThroughSelectionAndPatch(t *testing.T) {
	tests := []struct {
		scope       string
		wantWritten string // "" means the key is cleared
	}{
		{"", ""},
		{"top", ""},
		{"top5", "top5"},
		{"top10", ""},
		{"top20", "top20"},
		{"top50", "top50"},
		{"top100", "top100"},
		{"all", "all"},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			cfg := blackbox.Default()
			cfg.Record.ProcessScope = tt.scope
			sel, err := SelectionFromConfig(AreaRecorder, cfg)
			if err != nil {
				t.Fatal(err)
			}
			// ProcessScopeName returns canonical name
			lvl, _ := blackbox.ParseProcessScope(tt.scope)
			if sel.ProcessScope != lvl.Value {
				t.Errorf("selection = %q, want %q", sel.ProcessScope, lvl.Value)
			}
			patch, err := ConfigPatchFromSelection(AreaRecorder, sel)
			if err != nil {
				t.Fatal(err)
			}
			rec, ok := patch.Settings()["record"].(map[string]any)
			if !ok {
				t.Fatalf("settings has no record: %v", patch.Settings())
			}
			gotScope, haveKey := rec["processScope"]
			if tt.wantWritten == "" {
				if haveKey {
					t.Errorf("scope %q: key should be cleared, got %v", tt.scope, gotScope)
				}
			} else {
				if !haveKey || gotScope != tt.wantWritten {
					t.Errorf("scope %q: key = %v, want %q", tt.scope, gotScope, tt.wantWritten)
				}
			}
			patch.Apply(&cfg)
			back, _ := SelectionFromConfig(AreaRecorder, cfg)
			if back.ProcessScope != lvl.Value {
				t.Errorf("read back = %q, want %q", back.ProcessScope, lvl.Value)
			}
		})
	}
}
