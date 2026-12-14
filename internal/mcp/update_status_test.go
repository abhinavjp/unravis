package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// GAP-56 (BL-610 OPS-04): update_status against a fake dashboard. The real routes run in internal/clisrv/update_status_test.go.

const upAnswer = `{"status":"available","current":"1.2.0","latest":"1.3.0","url":"https://github.com/abhinavjp/unravis/releases/tag/v1.3.0","channel":"stable","checkedAt":"2026-12-13T08:00:00Z",
"auto":true,"intervalMinutes":30,"canInstall":true,"applyAuto":false,"inUse":true,"held":"A staged rollout.",
"install":{"state":"downloading","version":"1.3.0","done":42,"total":100,"error":"PLANTED-INSTALL-ERROR"},
"result":{"outcome":"done","from":"1.1.0","to":"1.2.0","message":"Updated."},"feedUrl":"PLANTED-FEED","dir":"PLANTED-DIR"}`

func TestUpdateStatusReadsTheLastAnswerWithoutAnyNetworkCall(t *testing.T) {
	f := newClFake(t)
	f.answer = upAnswer
	got, err := f.bridge().call(context.Background(), "update_status", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if len(f.hits) != 1 || f.hits[0] != "GET /api/update/status" {
		t.Errorf("hits %v", f.hits)
	}
	for _, bad := range []string{"PLANTED"} {
		if strings.Contains(s, bad) {
			t.Errorf("%s leaked: %s", bad, s)
		}
	}
	for _, want := range []string{`"behind":true`, `"checked":false`, `"latest":"1.3.0"`, `"current":"1.2.0"`, `"state":"downloading"`, `"doneBytes":42`, `"held":"A staged rollout."`, `"outcome":"done"`} {
		if !strings.Contains(s, want) {
			t.Errorf("answer lacks %s: %s", want, s)
		}
	}
}

func TestUpdateStatusCheckAsksTheFeedThroughTheButtonRoute(t *testing.T) {
	f := newClFake(t)
	f.answer = `{"status":"latest","current":"1.3.0","latest":"1.3.0","channel":"stable","checkedAt":"2026-12-13T09:00:00Z"}`
	got, err := f.bridge().call(context.Background(), "update_status", json.RawMessage(`{"check":true}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if len(f.hits) != 1 || f.hits[0] != "POST /api/update-check" || !strings.Contains(string(raw), `"behind":false`) || !strings.Contains(string(raw), `"checked":true`) {
		t.Errorf("hits %v answer %s", f.hits, raw)
	}
}

func TestUpdateStatusRefusesBadArgumentsAndAScopedBridge(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{"check":"yes"}`, `{"extra":1}`, `{"download":true}`} {
		if _, err := b.call(context.Background(), "update_status", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	b.scoped = true
	if _, err := b.call(context.Background(), "update_status", json.RawMessage(`{}`)); err == nil {
		t.Errorf("a scoped bridge was served")
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}
