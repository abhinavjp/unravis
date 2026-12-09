package server

import (
	"context"
	"net/http"
)

// OldCaseLine is the outcome for one case in the person's earlier (per-person) case folder.
type OldCaseLine struct {
	Title  string `json:"title"`
	Status string `json:"status"` // "copied", "already" (an earlier run copied it) or "skipped"
	Reason string `json:"reason,omitempty"`
}

// OldCasesCopy is what a copy of the earlier cases did. Nothing in the earlier folder is changed or deleted.
type OldCasesCopy struct {
	Copied  int           `json:"copied"`
	Already int           `json:"already"`
	Skipped int           `json:"skipped"`
	Cases   []OldCaseLine `json:"cases"`
}

// OldCases wires the earlier-cases note on the start screen of a PC set up for everyone: how many earlier cases are still to copy, and the
// copy itself. Nil means this PC has no earlier folder to offer.
type OldCases struct {
	// Left counts the earlier cases not copied yet.
	Left func() int
	// Copy copies the earlier cases into the shared case list for the signed-in person.
	Copy func(ctx context.Context) (OldCasesCopy, error)
}

// WithOldCases turns on the earlier-cases copy.
func WithOldCases(o *OldCases) Option { return func(h *handler) { h.oldCases = o } }

const oldCasesFailedText = "The earlier cases could not be copied. They are still in your own Windows folder, unchanged. Try again, or ask the person who looks after this PC."

func (h *handler) copyOldCases(w http.ResponseWriter, r *http.Request) {
	if !h.casesAvailable(w) {
		return
	}
	if h.oldCases == nil || h.oldCases.Copy == nil {
		writeCaseFailure(w, http.StatusNotFound, "no-old-cases", "There are no earlier cases to copy on this PC.")
		return
	}
	if h.mk != nil {
		switch h.mk.State() {
		case MasterKeyLocked, MasterKeyDamaged:
			writeLocked(w)
			return
		}
	}
	res, err := h.oldCases.Copy(r.Context())
	if err != nil {
		writeCaseFailure(w, http.StatusInternalServerError, "copy-old-failed", oldCasesFailedText)
		return
	}
	if res.Cases == nil {
		res.Cases = []OldCaseLine{}
	}
	h.event(r, "old_cases_copied", "copied", res.Copied)
	writeJSON(w, http.StatusOK, res, maxResponseBytes)
}
