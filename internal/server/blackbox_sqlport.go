package server

import (
	"fmt"
	"net/http"

	"api-audit-explorer/internal/blackbox"
)

var detectSQLPortsFn = func() ([]blackbox.SQLPortCandidate, error) {
	return blackbox.DetectSQLPorts(blackbox.NewSQLPortSource(), (&blackbox.OSDoctorEnv{}).DialLocalTCP)
}

type bbSQLPortAnswer struct {
	Candidates []blackbox.SQLPortCandidate `json:"candidates"`
	Found      bool                        `json:"found"`
	Say        string                      `json:"say"`
}

// bbSQLPort handles GET /api/blackbox/this-pc/doctor/sql-port.
func (h *handler) bbSQLPort(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	b := h.bb
	if !b.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{
			Error:  "Too many tries in a minute.",
			Reason: "rate",
			Next:   "Wait a minute and try again.",
		}, 4096)
		return
	}

	candidates, _ := detectSQLPortsFn()
	if candidates == nil {
		candidates = []blackbox.SQLPortCandidate{}
	}

	var found bool
	var say string
	switch {
	case len(candidates) > 0 && candidates[0].Listening:
		found = true
		say = fmt.Sprintf("Found SQL Server listening on port %d (read from this PC).", candidates[0].Port)
	case len(candidates) > 0:
		found = true
		say = fmt.Sprintf("Found SQL Server set to port %d, but nothing answers on it right now. Start SQL Server, then use this port.", candidates[0].Port)
	default:
		found = false
		say = "Could not read the SQL Server port from this PC. Type the port number."
	}

	writeJSON(w, http.StatusOK, bbSQLPortAnswer{
		Candidates: candidates,
		Found:      found,
		Say:        say,
	}, maxResponseBytes)
}
