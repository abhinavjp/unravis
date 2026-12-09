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

func TestProcessScopeRoundTripsThroughSelectionAndPatch(t *testing.T) {
	a, _ := ForArea(AreaRecorder)
	cfg := blackbox.Default()
	sel, err := SelectionFromConfig(AreaRecorder, cfg)
	if err != nil || sel.ProcessScope != blackbox.ProcessScopeTop {
		t.Fatalf("default: %v %q", err, sel.ProcessScope)
	}
	sel.ProcessScope = blackbox.ProcessScopeAll
	patch, err := ConfigPatchFromSelection(AreaRecorder, sel)
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := patch.Settings()["record"].(map[string]any); rec["processScope"] != "all" {
		t.Fatalf("settings = %v", patch.Settings())
	}
	patch.Apply(&cfg)
	if cfg.Record.ProcessScope != blackbox.ProcessScopeAll {
		t.Fatalf("applied = %q", cfg.Record.ProcessScope)
	}
	back, _ := SelectionFromConfig(AreaRecorder, cfg)
	if back.ProcessScope != blackbox.ProcessScopeAll || back.Pick(a) != "recommended" {
		t.Fatalf("read back: %q, pick %q (the ticks are unchanged, so the starting point is)", back.ProcessScope, back.Pick(a))
	}
	// The default writes no key.
	sel.ProcessScope = blackbox.ProcessScopeTop
	patch, _ = ConfigPatchFromSelection(AreaRecorder, sel)
	if rec, _ := patch.Settings()["record"].(map[string]any); rec["processScope"] != nil {
		t.Fatalf("top wrote a key: %v", rec)
	}
	patch.Apply(&cfg)
	if cfg.Record.ProcessScope != "" {
		t.Fatalf("top left %q", cfg.Record.ProcessScope)
	}
}
