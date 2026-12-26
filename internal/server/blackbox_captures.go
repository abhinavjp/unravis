package server

import (
	"net/http"

	"api-audit-explorer/internal/blackbox"
)

// bbCaptures handles GET /api/blackbox/this-pc/captures: the saved results of the on-demand captures on this PC (BL-823 Defender scan
// cost, BL-824 network bytes per program). It reads small files from the Blackbox's public folder and starts nothing: a capture is
// started only by a person at an administrator console on the server, and no route, tool or command of the app can start one.
func (h *handler) bbCaptures(w http.ResponseWriter, _ *http.Request) {
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !h.bb.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many tries in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	writeJSON(w, http.StatusOK, bbCaptureStore().Overview(), 1<<20)
}

// bbCaptureStore is the folder of results; a variable so a test can point it at a temporary folder.
var bbCaptureStore = blackbox.CaptureStore
