package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbhistory"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/stall"
)

// POST /api/blackbox/history (BL-1211 H5): the history.v1 read over one or several saved Blackboxes, for an absolute UTC range [from, to).
// The contract, the closed status words and every bound are in internal/bbhistory and docs/blackbox/HISTORY-CONTRACT.md; this file is only
// the door: the session token, the host and origin checks and the body limit are the route table's, as for every Blackbox route; it adds a
// per-minute budget, one history read at a time, the saved-list boundary (only a listed Blackbox is read, and the read key never leaves
// the list), and an audit line with counts and no names, paths or keys.

const (
	// bbHistoryPerMinute is the budget of history reads in a minute, the same as the MCP Blackbox tools.
	bbHistoryPerMinute = 6
	// bbHistoryMaxServers is the most Blackboxes one request may name.
	bbHistoryMaxServers = bbhistory.MaxServers
)

// bbHistoryBody is the history.v1 request plus the saved Blackbox ids to read.
type bbHistoryBody struct {
	bbhistory.Request
	// Servers are the ids of saved Blackboxes ("bb-..."), one to sixteen.
	Servers []string `json:"servers"`
	// TextDoor names the interface behind this call ("cli", "mcp", "codemode"; empty is the app itself). It only ever narrows: statement text
	// needs the app door and, when a door is named, that door too.
	TextDoor bbtextgate.Door `json:"textDoor,omitempty"`
}

// bbHistoryGuard is one hub's budget and its one-at-a-time slot.
type bbHistoryGuard struct {
	limit connectionTestLimiter
	slot  chan struct{}
}

var bbHistoryGuards sync.Map // *blackboxHub -> *bbHistoryGuard

func (b *blackboxHub) historyGuard() *bbHistoryGuard {
	if g, ok := bbHistoryGuards.Load(b); ok {
		return g.(*bbHistoryGuard)
	}
	g := &bbHistoryGuard{limit: connectionTestLimiter{limit: bbHistoryPerMinute, now: b.deps.Now}, slot: make(chan struct{}, 1)}
	actual, _ := bbHistoryGuards.LoadOrStore(b, g)
	return actual.(*bbHistoryGuard)
}

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox/history", bbExact("/api/blackbox/history"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbHistory(w, r) })),
	)
}

func (h *handler) bbHistory(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	var body bbHistoryBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if n := len(body.Servers); n < 1 || n > bbHistoryMaxServers {
		writeError(w, http.StatusBadRequest, "Name one to 16 saved Blackboxes in \"servers\".")
		return
	}
	for _, id := range body.Servers {
		if !strings.HasPrefix(id, "bb-") || len(id) > 64 || strings.Contains(id, "/") {
			writeError(w, http.StatusBadRequest, "A server is the id of a saved Blackbox (\"bb-...\").")
			return
		}
	}
	// Refuse a malformed request before it spends the budget or a read slot.
	if perr := bbhistory.Plan(body.Request, b.now()); perr != nil {
		writeError(w, http.StatusBadRequest, perr.Message)
		return
	}
	g := b.historyGuard()
	if !g.limit.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many history reads in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	select {
	case g.slot <- struct{}{}:
		defer func() { <-g.slot }()
	default:
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "A history read is already running.", Reason: "busy", Next: "Wait for it to finish and try again."}, 4096)
		return
	}

	servers := make([]bbhistory.Server, 0, len(body.Servers))
	for _, id := range body.Servers {
		srv, fatal := h.bbHistoryServer(r.Context(), id)
		if fatal != nil {
			bbStoreFailure(w, fatal)
			return
		}
		servers = append(servers, srv)
	}
	doors := []bbtextgate.Door{bbtextgate.App}
	if body.TextDoor != "" && body.TextDoor != bbtextgate.App {
		doors = append(doors, body.TextDoor)
	}
	resp, herr := bbhistory.RunMany(r.Context(), servers, body.Request, bbhistory.Options{Now: b.now, TextDoors: doors,
		TextAudit: func(ctx context.Context, a bbhistory.TextAudit) error { return h.auditStatementText(ctx, r, a) }})
	if herr != nil {
		h.eventWarn(r, "blackbox history refused", "code", herr.Code)
		status := http.StatusBadRequest
		if herr.Code == bbhistory.CodeBusy {
			status = http.StatusTooManyRequests
		}
		writeError(w, status, herr.Message)
		return
	}
	ok, stopped := 0, ""
	for _, s := range resp.Servers {
		if s.Status == bbhistory.StatusData {
			ok++
		}
		if s.Read.Stopped != "" && stopped == "" {
			stopped = s.Read.Stopped
		}
	}
	// The audit line: counts, the range and how the read ended. No host name, path, id or key.
	h.event(r, "blackbox history read", "servers", len(servers), "read", ok, "collectors", len(body.Collectors), "rows", resp.Page.Rows,
		"from", resp.Range.From.Format("2006-01-02T15:04:05Z"), "to", resp.Range.To.Format("2006-01-02T15:04:05Z"), "paged", body.Page.Cursor != "", "stopped", stopped)
	writeJSON(w, http.StatusOK, resp, maxResponseBytes)
}

// auditStatementText writes the audit line of one retrieval of SQL statement text (BL-1211 H10): the doors, counts and the range, never
// text, a hash, a host name, a path or a key. Unlike h.event it reports whether the line was written: with no log, or a write that fails,
// the text is withheld.
func (h *handler) auditStatementText(ctx context.Context, r *http.Request, a bbhistory.TextAudit) error {
	sink := h.textAudit
	if sink == nil || !sink.Enabled(ctx, slog.LevelInfo) {
		return errors.New("no audit log")
	}
	doors := make([]string, 0, len(a.Doors))
	for _, d := range a.Doors {
		doors = append(doors, string(d))
	}
	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "blackbox statement text read", 0)
	rec.Add("req_id", requestID(r), "doors", strings.Join(doors, "+"), "servers", a.Servers, "statements", a.Items, "truncated", a.Truncated,
		"from", a.From.Format("2006-01-02T15:04:05Z"), "to", a.To.Format("2006-01-02T15:04:05Z"))
	return sink.Handle(context.WithoutCancel(ctx), rec)
}

// bbHistoryServer opens one saved Blackbox for the engine. A Blackbox that is not listed or cannot be reached is answered as a failed server
// (never as an error of the whole request); a store failure that touches every entry (the key keeper is stopped) is returned as fatal.
func (h *handler) bbHistoryServer(ctx context.Context, id string) (bbhistory.Server, error) {
	b := h.bb
	e, err := b.deps.Store.Get(id)
	if err != nil {
		if errors.Is(err, bbsaved.ErrNotFound) {
			return bbhistory.Server{ID: id, Err: &bbhistory.Error{Code: "not-listed", Message: "That Blackbox is not in the saved list."}}, nil
		}
		return bbhistory.Server{}, err
	}
	ctx, cancel := stall.With(ctx, bbProbeTimeout)
	defer cancel()
	src, err := b.source(e)
	var rd blackbox.Reading
	if err == nil {
		rd, err = blackbox.ProbeSource(ctx, src, b.now)
	}
	if err != nil {
		return bbhistory.Server{ID: id, Err: &bbhistory.Error{Code: "unreachable", Message: "That Blackbox could not be read."}}, nil
	}
	return bbhistory.Server{Host: rd.Manifest.Host, ID: id, Source: src, Manifest: rd.Manifest}, nil
}
