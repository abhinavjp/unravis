package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLedgerListMasksSecretsAndCountsRecords(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`[{"id":"h1","text":"db slow, password=hunter2secret","state":"open","guards":["needs a second record"],` +
			`"evidenceIds":["rec-secret-1","rec-secret-2"],"updatedAt":"2026-12-23T01:00:00Z","history":[{"note":"PLANTED-HISTORY"}],"facts":{"note":"PLANTED-FACT"}}]`))
	}))
	defer srv.Close()
	b := newBridge(fixed(srv.URL), srv.Client())
	got, err := b.call(context.Background(), "ledger_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	text := string(raw)
	for _, bad := range []string{"hunter2secret", "rec-secret", "PLANTED"} {
		if strings.Contains(text, bad) {
			t.Errorf("answer contains %q: %s", bad, text)
		}
	}
	for _, want := range []string{`"recordId":"theory:h1"`, `"records":2`, `"state":"open"`, "needs a second record"} {
		if !strings.Contains(text, want) {
			t.Errorf("answer lacks %s: %s", want, text)
		}
	}
	if len(hits) != 1 || hits[0] != "GET /api/ledger" {
		t.Errorf("hits: %v", hits)
	}
	if _, err := b.call(context.Background(), "ledger_list", json.RawMessage(`{"delete":true}`)); err == nil {
		t.Error("an unknown argument was accepted")
	}
}
