package server

import (
	"api-audit-explorer/internal/bbsaved"
	"net/http"
	"slices"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// bbIISRoutesMax is the most routes one answer lists.
const bbIISRoutesMax = 100

type bbIISRoutesBody struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	// Sort is one of blackbox.IISRouteSorts; empty is the first of them.
	Sort string `json:"sort"`
	// Site is empty for every site, or a folder name such as W3SVC2.
	Site  string `json:"site"`
	Limit int    `json:"limit"`
}

// bbIISRoutesAnswer is what POST /api/blackbox/{id}/iis-routes says (BL-800): the recorded per-route counts of the IIS request logs,
// added up over the window and ranked.
type bbIISRoutesAnswer struct {
	Start time.Time          `json:"start"`
	End   time.Time          `json:"end"`
	State blackbox.StateInfo `json:"state"`
	Read  bbReadSummary      `json:"read"`
	// Partial says part of the window could not be read, so the counts are lower than what was recorded.
	Partial bool `json:"partial"`
	blackbox.IISRouteRanking
}

func (h *handler) bbIISRoutes(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	var body bbIISRoutesBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Sort == "" {
		body.Sort = blackbox.IISRouteSorts()[0]
	}
	if body.Limit == 0 {
		body.Limit = bbIISRoutesMax
	}
	win := investigate.Window{Start: body.Start.UTC(), End: body.End.UTC()}
	_, siteOK := blackbox.IISLogSiteNumber(body.Site)
	if !win.Valid() || win.End.Sub(win.Start) > blackbox.IISRoutesWindow || !slices.Contains(blackbox.IISRouteSorts(), body.Sort) ||
		body.Limit < 1 || body.Limit > bbIISRoutesMax || (body.Site != "" && !siteOK) {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	e, err := h.bb.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	rd, samples, rep, err := h.bb.readSamplesWith(r.Context(), e, blackbox.ReadOptions{Groups: []string{"iisLog"}}, win)
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	ranker := blackbox.NewIISRouteRanker(h.bb.iisRouteNames(e)...)
	for i := range samples {
		ranker.Add(samples[i].IISLog, body.Site)
	}
	state := h.bb.savedState(e, blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rep}), rd.Manifest.LastSample)
	writeJSON(w, http.StatusOK, bbIISRoutesAnswer{Start: win.Start, End: win.End, State: state, Read: summarize(rep), Partial: rep.CoverageIncomplete(),
		IISRouteRanking: ranker.Rank(body.Sort, body.Limit)}, maxResponseBytes)
}

// iisRouteNames are the route templates the administrator named in the blackbox.json of this PC's own recorder, when e is that
// recorder. Only those are repeated as written. A recording of another machine is read without them: its named routes are held to
// the program's own word list like any other, so what that list does not know is shown as {id}.
func (b *blackboxHub) iisRouteNames(e bbsaved.Entry) []string {
	found, err := b.scan()
	if err != nil || found == nil || !found.Installed || found.Settings == nil {
		return nil
	}
	if !e.ThisPC {
		loc, err := blackbox.ParseLocation(e.Location)
		if err != nil || !found.IsEntry(loc, e.RecorderHost, e.RecorderName, b.localNames()) {
			return nil
		}
	}
	return found.Settings.IISRouteNames()
}
