package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// BL-AUD-061: audit_get_mongo_versions against a fake dashboard. The real route runs in internal/server/mongo_versions_test.go.

const mvAnswer = `{"servers":[{"key":"0123456789abcdef","label":"audit-old CNRY-label","current":{"wireVersion":5,"generation":"3.4","version":"3.4.24","driverPath":"mongo-3.4","readable":false,"note":"n","warning":"w"},
"seenAt":"2026-12-16T09:00:00Z","change":{"from":{"wireVersion":5,"generation":"3.4","driverPath":"mongo-3.4"},"to":{"wireVersion":9,"generation":"4.4","driverPath":"modern","readable":true},
"seenAt":"2026-12-16T09:00:00Z","needsAccept":true,"offer":"Accept it: unravis sources mongo-versions accept --key 0123456789abcdef"},"uri":"PLANTED-URI"}],"note":"memory","path":"PLANTED-PATH"}`

func TestMongoVersionsReadsTheMemoryAndNamesTheAcceptCommand(t *testing.T) {
	f := newClFake(t)
	f.answer = mvAnswer
	got, err := f.bridge().call(context.Background(), "audit_get_mongo_versions", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if len(f.hits) != 1 || f.hits[0] != "GET /api/mongo-versions" {
		t.Errorf("hits %v", f.hits)
	}
	if strings.Contains(s, "PLANTED") {
		t.Errorf("a field the tool does not know leaked: %s", s)
	}
	for _, want := range []string{`"waiting":1`, `"needsAccept":true`, `"driverPath":"mongo-3.4"`, `"generation":"4.4"`, `unravis sources mongo-versions accept --key 0123456789abcdef`, `"truncated":false`} {
		if !strings.Contains(s, want) {
			t.Errorf("answer lacks %s: %s", want, s)
		}
	}
}

func TestMongoVersionsRefusesArgumentsAndAScopedBridge(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{"accept":"0123456789abcdef"}`, `{"x":1}`} {
		if _, err := b.call(context.Background(), "audit_get_mongo_versions", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted: the tool takes no arguments and never accepts a change", a)
		}
	}
	b.scoped = true
	if _, err := b.call(context.Background(), "audit_get_mongo_versions", json.RawMessage(`{}`)); err == nil {
		t.Errorf("a scoped bridge was served")
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}
