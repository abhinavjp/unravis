package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-1049: blackbox_get_status (and so `unravis blackbox status` and Code Mode, which run the same tool code) carries the restart state of
// the Blackbox on this PC with the same words as the app window, and leaves the field out when nothing is restarting.

func bl1049Status(t *testing.T, f *bbFake) map[string]any {
	t.Helper()
	body, isErr := f.bridge().CallEnvelope(context.Background(), "blackbox_get_status", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("blackbox_get_status: %s", body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBL1049StatusToolCarriesRestartingWithTheSameWords(t *testing.T) {
	f := newBBFake(t)
	f.restarting = map[string]any{"since": "2026-12-10T09:00:00Z", "reason": "apply", "waitingForWindows": true, "elapsedSeconds": 12, "graceSeconds": 90}
	out := bl1049Status(t, f)
	r, _ := out["restarting"].(map[string]any)
	if r["reason"] != "apply" || r["since"] != "2026-12-10T09:00:00Z" || r["waitingForWindows"] != true || r["graceSeconds"] != float64(90) {
		t.Fatalf("top level restarting = %v", out["restarting"])
	}
	items, _ := out["items"].([]any)
	item, _ := items[0].(map[string]any)
	if ir, _ := item["restarting"].(map[string]any); ir["reason"] != "apply" || ir["waitingForWindows"] != true {
		t.Fatalf("item restarting = %v", item["restarting"])
	}
	head, _ := item["headline"].(map[string]any)
	if head["text"] != statuscards.RestartHeadline || head["sub"] != statuscards.RestartWindows || head["tone"] != statuscards.ToneIdle {
		t.Fatalf("headline = %v", head)
	}
	cards, _ := item["cards"].([]any)
	if len(cards) == 0 {
		t.Fatal("no cards")
	}
	for _, c := range cards {
		card := c.(map[string]any)
		if card["tone"] == statuscards.ToneBad || card["tone"] == statuscards.ToneWarn || card["needsYou"] == true {
			t.Errorf("a restart shows an error card: %v", card)
		}
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "Unreachable") || strings.Contains(string(raw), "Recording is stopped") || strings.Contains(string(raw), "Not read") {
		t.Errorf("the tool shows the old false alarm: %s", raw)
	}
}

func TestBL1049StatusToolLeavesRestartingOutWhenNothingRestarts(t *testing.T) {
	out := bl1049Status(t, newBBFake(t))
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "restarting") || strings.Contains(string(raw), "restartNote") {
		t.Fatalf("an answer without a restart has a restart field: %s", raw)
	}
}
