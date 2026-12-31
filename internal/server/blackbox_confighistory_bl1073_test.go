package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

type bl1073PC struct {
	*simPC
	history blackbox.ConfigHistory
	calls   []bbRollbackBody
}

func (p *bl1073PC) ConfigHistory(context.Context) (blackbox.ConfigHistory, error) {
	return p.history, nil
}

func (p *bl1073PC) ConfigRollback(_ context.Context, seq int, confirm bool) (blackbox.RollbackOutcome, error) {
	p.calls = append(p.calls, bbRollbackBody{seq, confirm})
	if !confirm {
		return blackbox.RollbackOutcome{}, &blackbox.ThisPCError{Reason: string(blackbox.ReasonConfirmQueryText), Message: "Say yes to query text to go back."}
	}
	return blackbox.RollbackOutcome{Restarted: true}, nil
}

func TestBL1073ConfigHistoryAndRollbackRoutes(t *testing.T) {
	pc := &bl1073PC{history: blackbox.ConfigHistory{Verified: true, Undo: 1, Lines: []blackbox.AuditLine{
		{Seq: 1, Result: "applied", Detail: "one", Hash: "HASH-NOT-SENT"},
		{Seq: 2, Result: "refused", Detail: "two"},
	}}}
	b := newBBEnv(t, func(d *BlackboxDeps) { pc.simPC = d.ThisPC.(*simPC); d.ThisPC = pc })

	// Both routes raise a Windows prompt, so a GET (a link or a prefetch) must not reach them.
	for _, path := range []string{"/api/blackbox/this-pc/config-history", "/api/blackbox/this-pc/config-rollback"} {
		if res := b.e.json(http.MethodGet, path, ""); res.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s = %d", path, res.Code)
		}
	}
	res := b.e.json(http.MethodPost, "/api/blackbox/this-pc/config-history", "{}")
	var got bbChangesAnswer
	decodeBody(t, res, &got)
	if res.Code != http.StatusOK || got.Undo != 1 || len(got.Changes) != 2 || got.Changes[0].Seq != 2 || strings.Contains(res.Body.String(), "HASH-NOT-SENT") {
		t.Fatalf("history = %d %+v", res.Code, got)
	}
	if res := b.post("/api/blackbox/this-pc/config-rollback", `{"seq":0}`); res.Code != http.StatusUnprocessableEntity || len(pc.calls) != 0 {
		t.Fatalf("seq 0 = %d, calls %v", res.Code, pc.calls)
	}
	bbFail(t, b.post("/api/blackbox/this-pc/config-rollback", `{"seq":1}`), http.StatusUnprocessableEntity, string(blackbox.ReasonConfirmQueryText))
	if res := b.post("/api/blackbox/this-pc/config-rollback", `{"seq":1,"confirmQueryText":true}`); res.Code != http.StatusOK {
		t.Fatalf("confirmed = %d %s", res.Code, res.Body.String())
	}
}

func TestBL1073NothingToUndoWhenTheHistoryDoesNotVerify(t *testing.T) {
	lines := []blackbox.AuditLine{{Seq: 1, Result: "applied"}}
	for _, h := range []blackbox.ConfigHistory{{Lines: lines, Undo: 1, Problem: "line 1 was changed"}, {Lines: lines, Undo: 1, Verified: true, Pending: true}} {
		if got := bbChanges(h); got.Undo != 0 {
			t.Errorf("undo = %d for %+v", got.Undo, h)
		}
	}
}
