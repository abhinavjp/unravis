package server

import (
	"context"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1073: the Settings changes tab of the Blackbox on this PC. Both routes are POST because each raises a Windows
// permission prompt (the change history is readable by administrators only). The roll-back is screen only: no
// command, tool or Code mode function reaches it.

// bbRollbackPC is the part of BlackboxPC that reads and undoes settings changes.
type bbRollbackPC interface {
	ConfigHistory(ctx context.Context) (blackbox.ConfigHistory, error)
	ConfigRollback(ctx context.Context, seq int, confirmQueryText bool) (blackbox.RollbackOutcome, error)
}

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox/this-pc/config-history", bbExact("/api/blackbox/this-pc/config-history"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbConfigHistory(w, r) })),
		bbRoute("/api/blackbox/this-pc/config-rollback", bbExact("/api/blackbox/this-pc/config-rollback"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbConfigRollback(w, r) })),
	)
}

func (h *handler) bbRollbacker(w http.ResponseWriter) (bbRollbackPC, bool) {
	pc, ok := h.bbPC(w)
	if !ok {
		return nil, false
	}
	p, ok := pc.(bbRollbackPC)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: "This build cannot read the settings changes.", Reason: "no-helper"}, 4096)
		return nil, false
	}
	return p, true
}

// bbChangeRow is one line of the list. The hashes of the audit file stay behind.
type bbChangeRow struct {
	Seq    int    `json:"seq"`
	At     string `json:"at"`
	Who    string `json:"who"`
	Detail string `json:"detail"`
	Result string `json:"result"`
}

type bbChangesAnswer struct {
	Changes  []bbChangeRow `json:"changes"` // newest first
	Verified bool          `json:"verified"`
	Problem  string        `json:"problem,omitempty"`
	Pending  bool          `json:"pending"`
	// Undo is the change that can be undone, 0 when none. The helper checks it again before it changes anything.
	Undo int `json:"undo"`
}

func bbChanges(h blackbox.ConfigHistory) bbChangesAnswer {
	out := bbChangesAnswer{Changes: []bbChangeRow{}, Verified: h.Verified, Problem: h.Problem, Pending: h.Pending}
	for i := len(h.Lines) - 1; i >= 0; i-- {
		l := h.Lines[i]
		out.Changes = append(out.Changes, bbChangeRow{Seq: l.Seq, At: l.At.UTC().Format("2006-01-02T15:04:05Z"), Who: l.Who, Detail: l.Detail, Result: l.Result})
		if l.Seq == h.Undo && h.Verified && !h.Pending {
			out.Undo = l.Seq
		}
	}
	return out
}

func (h *handler) bbConfigHistory(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbRollbacker(w)
	if !ok || !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	history, err := pc.ConfigHistory(ctx)
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bbChanges(history), 64<<10)
}

type bbRollbackBody struct {
	Seq              int  `json:"seq"`
	ConfirmQueryText bool `json:"confirmQueryText,omitempty"`
}

func (h *handler) bbConfigRollback(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbRollbacker(w)
	if !ok {
		return
	}
	var body bbRollbackBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Seq < 1 {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: "Say which change to undo.", Reason: blackbox.ReasonInvalid}, 4096)
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	before := h.bbQueryTextOn()
	// A reload or a slow Windows prompt must not release the lock while the helper is still changing settings.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	ctx = h.bb.beginRestart(ctx, restartApply)
	defer h.bb.restart.End()
	out, err := pc.ConfigRollback(ctx, body.Seq, body.ConfirmQueryText)
	// Logged whatever the answer: a helper that failed late may still have changed it.
	if now := h.bbQueryTextOn(); now != before {
		value := "off"
		if now {
			value = "on"
		}
		h.event(r, "blackbox_query_text", "value", value, "route", "config-rollback")
	}
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	if out.Restarted {
		h.bb.restart.expectReading()
	}
	h.event(r, "blackbox_config_rollback", "change", body.Seq)
	writeJSON(w, http.StatusOK, struct {
		OK        bool   `json:"ok"`
		Restarted bool   `json:"restarted"`
		SQLNote   string `json:"sqlNote,omitempty"`
	}{true, out.Restarted, out.SQLNote}, 4096)
}

// bbQueryTextOn reads the installed settings for the log line. It decides nothing.
func (h *handler) bbQueryTextOn() bool {
	found, _ := h.bb.scan()
	if found == nil || found.Settings == nil {
		return false
	}
	on, _ := found.Settings.SQLQueryText()
	return on
}
