package server

// The screen "Let the AI agent read this" (BL-1007). The routes read what the key keeper holds and, for a change, start this program's own
// elevated helper (internal/aireadable), which shows the person what will be stored and asks the keeper. Nothing here writes a mark itself,
// and no password, address or record text is in any answer. The ag pipe (the command line, MCP and Code mode) does not serve these routes.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/aireadable"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

// aiReadableMarkLimit is the keeper's limit of marked connections.
const aiReadableMarkLimit = 64

// AIReadableDeps is what the screen needs. Call asks the key keeper; Elevate runs this program again with administrator rights and returns
// what the helper wrote.
type AIReadableDeps struct {
	Call    aireadable.Call
	Elevate func(ctx context.Context, args []string) ([]byte, error)
}

type aiReadableHub struct {
	deps AIReadableDeps
	// one Windows prompt at a time
	busy sync.Mutex

	mu     sync.Mutex
	last   []aiReadableRow // what the key keeper last answered, shown while it is too busy to answer
	lastGn uint64
	lastAt time.Time
}

// aiReadableKept is how long a list read before counts as "read a moment ago".
const aiReadableKept = time.Minute

// remember keeps a good answer, and puts it in place of one the busy key keeper could not give. Nothing can be changed from a busy answer.
func (a *aiReadableHub) remember(answer *aiReadableAnswer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case answer.State == "ok":
		a.last, a.lastGn, a.lastAt = answer.Connections, answer.Generation, time.Now()
	case answer.State == "busy" && a.last != nil && time.Since(a.lastAt) < aiReadableKept:
		answer.Connections, answer.Generation = a.last, a.lastGn
	}
}

// WithAITurnOn offers "Turn on for this PC" on a just-for-me install: do installs the key keeper and moves Unravis to a protected folder,
// after a yes in Windows, and returns one of the update.TurnOn words. Without it the page only says what is missing.
func WithAITurnOn(do func(context.Context) string) Option {
	return func(h *handler) { h.aiTurnOn = &aiTurnOnHub{do: do} }
}

type aiTurnOnHub struct {
	do   func(context.Context) string
	busy sync.Mutex
}

// aiReadableTurnOn waits for the whole run. When it works, setup closes this program first, so the page then sees the connection end.
func (h *handler) aiReadableTurnOn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.demo || h.aiTurnOn == nil {
		writeError(w, http.StatusConflict, "This copy cannot be turned on from here. Run setup and choose everyone on this PC.")
		return
	}
	if !h.aiTurnOn.busy.TryLock() {
		writeError(w, http.StatusConflict, "Windows is already asking. Answer that box first.")
		return
	}
	defer h.aiTurnOn.busy.Unlock()
	if !h.aiPromptAllowed(w) {
		return
	}
	result := h.aiTurnOn.do(r.Context())
	h.event(r, "ai_readable_turn_on", "outcome", result)
	writeJSON(w, http.StatusOK, aireadable.Answer{Result: result}, 4096)
}

// aiPromptAllowed bounds how often a Windows box can be put in front of the person: whoever holds the token can ask, a shell agent too.
func (h *handler) aiPromptAllowed(w http.ResponseWriter) bool {
	if h.aiPrompts.allow() {
		return true
	}
	writeError(w, http.StatusTooManyRequests, "Windows was asked too many times just now. Wait a minute, then try again.")
	return false
}

// WithAIReadable turns the screen on (the shared layout only: without the key keeper there is nothing to mark).
func WithAIReadable(d AIReadableDeps) Option {
	return func(h *handler) { h.aiReadable = &aiReadableHub{deps: d} }
}

type aiReadableRow struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	User        string     `json:"user,omitempty"`
	Fingerprint string     `json:"fingerprint,omitempty"`
	Status      string     `json:"status"` // on, off, stale, orphan or unk
	Databases   []string   `json:"databases,omitempty"`
	Collection  string     `json:"collection,omitempty"`
	Reads       []string   `json:"reads,omitempty"`
	MarkedAt    *time.Time `json:"markedAt,omitempty"`
	Change      uint64     `json:"change,omitempty"`
}

type aiReadableAnswer struct {
	// State is ok, demo, nokeeper, down, unreadable, old or busy.
	State       string          `json:"state"`
	Generation  uint64          `json:"generation"`
	Limit       int             `json:"limit"`
	Connections []aiReadableRow `json:"connections"`
	// TurnOn says this is a just-for-me copy that "Turn on for this PC" can replace.
	TurnOn bool `json:"turnOn,omitempty"`
	// NotForAI names the saved SQL connections, which the AI reader cannot read.
	NotForAI []string `json:"notForAi,omitempty"`
}

func aiReadableState(err error) string {
	var we *keeper.WireError
	if errors.As(err, &we) {
		switch we.Code {
		case keeper.CodeUnknownOp, keeper.CodeVersion:
			return "old"
		case keeper.CodeRateLimited, keeper.CodeBusy:
			return "busy"
		case keeper.CodeUnavailable:
			return "unreadable"
		}
	}
	return "down"
}

func (h *handler) aiReadableList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	answer := aiReadableAnswer{State: "ok", Limit: aiReadableMarkLimit, Connections: []aiReadableRow{}, TurnOn: !h.demo && h.aiTurnOn != nil}
	if h.sqlConns != nil {
		if saved, err := h.sqlConns.List(); err == nil {
			for _, s := range saved {
				answer.NotForAI = append(answer.NotForAI, s.Label)
			}
		}
	}
	var marks keeper.OpsMarksReply
	var links []history.Recent
	switch {
	case h.demo:
		answer.State = "demo"
	case h.aiReadable == nil:
		answer.State = "nokeeper"
	default:
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		if err := h.aiReadable.deps.Call(ctx, keeper.OpOpsMarks, nil, &marks); err != nil {
			answer.State = aiReadableState(err)
		}
		if err := h.aiReadable.deps.Call(ctx, keeper.OpMongoList, nil, &links); err != nil && answer.State == "ok" {
			answer.State = aiReadableState(err)
		}
	}
	// Without a key keeper (or in the demo) the saved list is this program's own: the names are still shown, their state is not known.
	if links == nil && (answer.State == "demo" || answer.State == "nokeeper") && h.history != nil {
		links, _ = h.history.List()
	}
	answer.Generation = marks.Generation
	answer.Connections = aiReadableRows(links, marks.Marks, answer.State == "ok")
	if h.aiReadable != nil && !h.demo {
		h.aiReadable.remember(&answer)
	}
	writeJSON(w, http.StatusOK, answer, maxResponseBytes)
}

func aiReadableRows(links []history.Recent, marks []keeper.OpsMarkInfo, known bool) []aiReadableRow {
	byID := map[string]keeper.OpsMarkInfo{}
	for _, m := range marks {
		byID[m.ID] = m
	}
	fill := func(row *aiReadableRow, m keeper.OpsMarkInfo) {
		row.Status = "on"
		if !m.Current {
			row.Status = "stale"
		}
		row.Databases = m.Databases
		if len(row.Databases) == 0 {
			row.Databases = []string{m.Database}
		}
		row.Collection, row.Reads, row.Change = m.Collection, m.Ops, m.Change
		if !m.MarkedAt.IsZero() {
			at := m.MarkedAt.UTC()
			row.MarkedAt = &at
		}
	}
	rows := []aiReadableRow{}
	seen := map[string]bool{}
	for _, l := range links {
		row := aiReadableRow{ID: l.ID, Label: l.Label, User: l.Username, Status: "unk"}
		if known {
			row.Status, row.Fingerprint = "off", keeper.LinkFingerprint(l)
			if m, ok := byID[l.ID]; ok {
				fill(&row, m)
			}
		}
		seen[l.ID] = true
		rows = append(rows, row)
	}
	if known {
		for _, m := range marks {
			if !seen[m.ID] {
				row := aiReadableRow{ID: m.ID}
				fill(&row, m)
				row.Status = "orphan"
				rows = append(rows, row)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].Label) < strings.ToLower(rows[j].Label) })
	return rows
}

func (h *handler) aiReadableReady(w http.ResponseWriter) (*aiReadableHub, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if h.demo || h.aiReadable == nil {
		writeError(w, http.StatusConflict, "Allowing needs the install for everyone, and is off in the demo.")
		return nil, false
	}
	return h.aiReadable, true
}

// aiReadableDatabases lists the databases of one saved connection and the collections in each: names only.
func (h *handler) aiReadableDatabases(w http.ResponseWriter, r *http.Request, id string) {
	hub, ok := h.aiReadableReady(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	var reply keeper.CatalogReply
	if err := hub.deps.Call(ctx, keeper.OpMongoCatalog, keeper.IDArgs{ID: id}, &reply); err != nil {
		var we *keeper.WireError
		if errors.As(err, &we) && (we.Code == keeper.CodeUnknownOp || we.Code == keeper.CodeVersion) {
			writeJSON(w, http.StatusConflict, struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}{"The key keeper here is older than this window. Nothing changed.", "old"}, 4096)
			return
		}
		// The server's own words are not passed on: they can name things the person was not shown.
		writeError(w, http.StatusBadGateway, "Could not list the databases. Nothing changed.")
		return
	}
	writeJSON(w, http.StatusOK, reply, maxResponseBytes)
}

// aiReadableSet asks for the administrator's approval and lets the helper write the mark.
func (h *handler) aiReadableSet(w http.ResponseWriter, r *http.Request, id string) {
	var body struct {
		Databases   []string `json:"databases"`
		Collection  string   `json:"collection"`
		Reads       []string `json:"reads"`
		Fingerprint string   `json:"fingerprint"`
		Generation  uint64   `json:"generation"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	databases := slices.Clone(body.Databases)
	sort.Strings(databases)
	h.aiReadableChange(w, r, aireadable.Request{Action: aireadable.ActionMark, ID: id, Databases: databases, Collection: body.Collection,
		Ops: body.Reads, Fingerprint: body.Fingerprint, Generation: body.Generation})
}

func (h *handler) aiReadableOff(w http.ResponseWriter, r *http.Request, id string) {
	h.aiReadableChange(w, r, aireadable.Request{Action: aireadable.ActionUnmark, ID: id})
}

func (h *handler) aiReadableChange(w http.ResponseWriter, r *http.Request, req aireadable.Request) {
	hub, ok := h.aiReadableReady(w)
	if !ok {
		return
	}
	if !aireadable.Valid(req) {
		writeError(w, http.StatusBadRequest, "Tick at least one database and one question, with names the key keeper accepts.")
		return
	}
	arg, err := aireadable.Encode(req)
	if err != nil || len(arg) > 30000 {
		writeError(w, http.StatusBadRequest, "These names are too long to allow together. Tick fewer databases.")
		return
	}
	if !hub.busy.TryLock() {
		writeError(w, http.StatusConflict, "Windows is already asking about another change. Answer that box first.")
		return
	}
	defer hub.busy.Unlock()
	if !h.aiPromptAllowed(w) {
		return
	}
	out, err := hub.deps.Elevate(r.Context(), []string{aireadable.Flag, arg})
	answer := aireadable.Answer{Result: aireadable.Unknown}
	switch {
	case errors.Is(err, blackbox.ErrDeclined):
		answer.Result = aireadable.Cancelled
	case errors.Is(err, blackbox.ErrUnsafeProgram):
		answer.Result = aireadable.Unsafe
	case err == nil:
		var got aireadable.Answer
		if json.Unmarshal(out, &got) == nil && got.Result != "" {
			answer = got
		}
	}
	h.event(r, "ai_readable_change", "action", req.Action, "outcome", answer.Result)
	writeJSON(w, http.StatusOK, answer, 4096)
}
