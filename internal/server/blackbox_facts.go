package server

import (
	"context"
	"net/http"
	"time"

	"api-audit-explorer/internal/bbsaved"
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
	// The answer is kept for a minute per Blackbox and exact window (SWP-1213-3); every door (the page, CLI, MCP and Code mode) calls
	// this route, so all of them share it.
	key := bbFactsKey{id: e.ID, kind: string(e.Kind), canon: e.Canon, hasKey: e.HasKey, start: win.Start.UnixNano(), end: win.End.UnixNano()}
	ans, err := b.factsCache.get(r.Context(), key, func(ctx context.Context) (bbFactsAnswer, bool, error) {
		return b.factsAnswer(ctx, e, win)
	})
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

// factsAnswer reads the window and builds the facts answer, and says whether it may be kept (bbFactsKeepable).
func (b *blackboxHub) factsAnswer(ctx context.Context, e bbsaved.Entry, win bbWindow) (bbFactsAnswer, bool, error) {
	rd, samples, rep, err := b.readSamplesWith(ctx, e, bbFactsReadOptions(), win.engine())
	if err != nil {
		return bbFactsAnswer{}, false, err
	}
	rp := rep
	state := b.savedState(e, blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rp}), rd.Manifest.LastSample)
	view := blackbox.BuildFactsView(samples)
	ans := bbFactsAnswer{Start: win.Start, End: win.End, State: state, Read: summarize(rep), Facts: view, Missing: view.Latest == nil}
	ans.Paths, ans.PathsAt = blackbox.BuildPathsView(samples)
	if ans.Missing {
		ans.Notice = "No server facts were recorded in this window. The recorder reads them once an hour, so ask for at least two hours, or this recorder may not record them."
	}
	return ans, bbFactsKeepable(rep), nil
}

// bbFactsStopBefore is how long before the read timeout (bbReadTimeout, 40 s) the facts read stops: the 32 s left are what the
// reader's check byte budget is sized for, and the 8 s cover building the answer and the longest single wait on a share.
const bbFactsStopBefore = 8 * time.Second

// bbFactsReadOptions is how the facts route reads. Only the hourly facts and paths lines are decoded: a 7-day window holds about 168
// of them among about 40,000 samples (SWP-1213-3). On a slow share the read stops before the read timeout and answers with the newest
// hours it read (Limited, so the answer is not kept) instead of failing as a whole.
func bbFactsReadOptions() blackbox.ReadOptions {
	return blackbox.ReadOptions{Groups: blackbox.FactsReadGroups(), StopBefore: bbFactsStopBefore}
}
