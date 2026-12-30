package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The probe tool runs only the named checks, asks no app, and never runs the one check that changes a setting.
func TestProbeToolTakesChecksAndRefusesAzureEvents(t *testing.T) {
	old := bbProbeRun
	t.Cleanup(func() { bbProbeRun = old })
	var got []blackbox.ProbeRequest
	bbProbeRun = func(_ context.Context, r blackbox.ProbeRequest) (blackbox.ProbeAnswer, error) {
		got = append(got, r)
		return blackbox.ProbeAnswer{Checks: r.Checks, Targets: []blackbox.ProbeTarget{}, Notices: []string{}}, nil
	}
	b := newBridge(fixed("http://127.0.0.1:1"), nil)
	if _, err := b.Call(t.Context(), probeToolName, json.RawMessage(`{"checks":["dns"],"showNames":true}`)); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"checks":["azure-scheduled-events"]}`, `{"checks":["dns"],"host":"x"}`} {
		if _, err := b.Call(t.Context(), probeToolName, json.RawMessage(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
	if len(got) != 1 || !got[0].ShowNames {
		t.Fatalf("ran %+v", got)
	}
}
