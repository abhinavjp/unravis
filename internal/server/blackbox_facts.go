package server

import (
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// bbFactsAnswer is what POST /api/blackbox/{id}/facts says: the newest server facts reading inside a window and what changed between the
// readings of that window (GAP-17, BL-1055). The facts are recorded once an hour by the recorder, so a window of less than an hour may hold
// none. Nothing is collected for it: the reading is the one the series read already does, and every value passes the fixed shapes of
// blackbox.BuildFactsView (no certificate subject, only allow-listed services, closed state words).
type bbFactsAnswer struct {
	Start   time.Time          `json:"start"`
	End     time.Time          `json:"end"`
	State   blackbox.StateInfo `json:"state"`
	Read    bbReadSummary      `json:"read"`
	Facts   blackbox.FactsView `json:"facts"`
	Missing bool               `json:"missing"` // the recorder wrote no facts reading in the window
	Notice  string             `json:"notice,omitempty"`
	// Paths is the newest watched-paths reading of the window (hourly, like the facts) and PathsAt its time.
	Paths   []blackbox.PathView `json:"paths,omitempty"`
	PathsAt *time.Time          `json:"pathsAt,omitempty"`
}

func (h *handler) bbFacts(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	var body bbWindow
	if !decodeJSON(w, r, &body) {
		return
	}
	win := bbWindow{Start: body.Start.UTC(), End: body.End.UTC()}
	if !win.valid() {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	// Only the hourly facts and paths lines are decoded: a 7-day window holds about 168 of them among about 40,000 samples (SWP-1213-3).
	rd, samples, rep, err := b.readSamplesWith(r.Context(), e, blackbox.ReadOptions{Groups: blackbox.FactsReadGroups()}, win.engine())
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	rp := rep
	state := blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rp})
	view := blackbox.BuildFactsView(samples)
	ans := bbFactsAnswer{Start: win.Start, End: win.End, State: state, Read: summarize(rep), Facts: view, Missing: view.Latest == nil}
	ans.Paths, ans.PathsAt = blackbox.BuildPathsView(samples)
	if ans.Missing {
		ans.Notice = "No server facts were recorded in this window. The recorder reads them once an hour, so ask for at least two hours, or this recorder may not record them."
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}
