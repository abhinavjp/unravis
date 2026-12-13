package server

import (
	"bytes"
	"encoding/json"
	"net/http"

	"api-audit-explorer/internal/tracingview"
)

// GAP-09: POST /api/cases/{id}/suspects. The Suspects rail of the Investigation timeline is worked out from the tracing answer. The rules are in
// internal/tracingview (the screen still holds its own copy; testdata/suspects-golden.json holds them to the same verdicts). This route takes the same
// body as /tracing, builds the lanes with the same code, and answers the verdicts and the ranking, never the bars or the events.

// heldWriter keeps what a handler writes, so the lane builder can be run without sending its answer.
type heldWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newHeldWriter() *heldWriter { return &heldWriter{header: http.Header{}} }

func (w *heldWriter) Header() http.Header { return w.header }
func (w *heldWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}
func (w *heldWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(p)
}

// replay sends what was held to the real writer unchanged (a refusal of the lane builder is the answer of this route too).
func (w *heldWriter) replay(to http.ResponseWriter) {
	for k, v := range w.header {
		to.Header()[k] = v
	}
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	to.WriteHeader(status)
	_, _ = to.Write(w.body.Bytes())
}

// caseSuspects answers POST /api/cases/{id}/suspects.
func (h *handler) caseSuspects(w http.ResponseWriter, r *http.Request, raw string) {
	held := newHeldWriter()
	h.caseTracing(held, r, raw)
	if r.Context().Err() != nil {
		return // the client went away; nothing to write
	}
	if held.status != http.StatusOK {
		held.replay(w)
		return
	}
	var resp tracingview.Response
	if err := json.Unmarshal(held.body.Bytes(), &resp); err != nil {
		writeError(w, http.StatusInternalServerError, "The timeline answer could not be read.")
		return
	}
	writeJSON(w, http.StatusOK, tracingview.AnswerFor(resp), maxResponseBytes)
}
