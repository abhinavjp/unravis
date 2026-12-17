package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"time"
)

// The coverage screen shows the answer of blackbox_get_coverage itself, so the screen, the command line, MCP and code mode can never
// say different things. The tool code lives above this package, so the owner hangs it here once the server is built (as MCPMount does).

// CoverageReadFunc runs blackbox_get_coverage with these JSON arguments.
type CoverageReadFunc func(ctx context.Context, args json.RawMessage) (any, error)

// CoverageRefusal is a refusal the screen can put in words: Status is the HTTP status, Reason a fixed code word.
type CoverageRefusal struct {
	Status  int
	Reason  string
	Message string
}

func (r *CoverageRefusal) Error() string { return r.Message }

// CoverageScreenMount is where the owner hangs the tool.
type CoverageScreenMount struct {
	read atomic.Pointer[CoverageReadFunc]
}

// NewCoverageScreenMount returns a mount with nothing on it: the route answers 503.
func NewCoverageScreenMount() *CoverageScreenMount { return &CoverageScreenMount{} }

// Set turns the screen's read on.
func (m *CoverageScreenMount) Set(f CoverageReadFunc) { m.read.Store(&f) }

// WithCoverageScreen wires POST /api/blackbox/{id}/coverage to m.
func WithCoverageScreen(m *CoverageScreenMount) Option {
	return func(h *handler) { h.coverageScreen = m }
}

func (h *handler) bbCoverageScreen(w http.ResponseWriter, r *http.Request, id string) {
	var read *CoverageReadFunc
	if h.coverageScreen != nil {
		read = h.coverageScreen.read.Load()
	}
	if read == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Coverage is not available in this run of Unravis.", "reason": "off"}, 4096)
		return
	}
	var body struct {
		From        *time.Time `json:"from,omitempty"`
		To          *time.Time `json:"to,omitempty"`
		CompareFrom *time.Time `json:"compareFrom,omitempty"`
		CompareTo   *time.Time `json:"compareTo,omitempty"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "That window could not be read.", "reason": "bad_window"}, 4096)
		return
	}
	args := map[string]any{"id": id}
	for key, value := range map[string]*time.Time{"from": body.From, "to": body.To, "compareFrom": body.CompareFrom, "compareTo": body.CompareTo} {
		if value != nil {
			args[key] = value.UTC().Format(time.RFC3339)
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "That window could not be read.")
		return
	}
	answer, err := (*read)(r.Context(), raw)
	if err != nil {
		var refused *CoverageRefusal
		if !errors.As(err, &refused) {
			refused = &CoverageRefusal{Status: http.StatusBadGateway, Reason: "unreadable", Message: "Unravis could not read the recording from that computer."}
		}
		writeJSON(w, refused.Status, map[string]string{"error": refused.Message, "reason": refused.Reason}, 4096)
		return
	}
	writeJSON(w, http.StatusOK, answer, maxResponseBytes)
}
