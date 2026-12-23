package cmdtree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// BL-1119: two recorder notes of one kind at one instant, differing only by detail, get different ids on the CLI too.
func TestOpsBlackboxEventIDsDifferByDetail(t *testing.T) {
	fx := opsRecord3h(t)
	path := filepath.Join(fx.dir, "manifest.json")
	raw, err := os.ReadFile(path) //nolint:gosec // the test's own temporary recording
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	events, _ := m["events"].([]any)
	for _, d := range []string{"facts:3600", "paths:3600"} {
		events = append(events, map[string]any{"t": "2026-12-01T10:45:00Z", "kind": "scheduled", "detail": d})
	}
	m["events"] = events
	if raw, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	seen := map[any]int{}
	n := 0
	for _, ev := range bbData(t, e.blackbox("--events"))["events"].([]any) {
		if row := ev.(map[string]any); row["t"] == "2026-12-01T10:45:00Z" && row["source"] == "recorder" {
			n++
			seen[row["recordId"]]++
		}
	}
	if n != 2 || len(seen) != 2 {
		t.Errorf("%d notes with %d ids, want 2 and 2: %v", n, len(seen), seen)
	}
}
