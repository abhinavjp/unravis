package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

const (
	bbDoctorTimeout    = 5 * time.Second
	bbDoctorMaxIn      = 128 << 10
	bbDoctorMaxChecks  = 24
	bbDoctorMaxFix     = 8
	bbDoctorMaxIDRunes = 64
	bbDoctorMaxSay     = 400
	bbDoctorMaxFixStep = 300
)

var bbDoctorVerdicts = map[string]bool{
	blackbox.VerdictHealthy:  true,
	blackbox.VerdictDegraded: true,
	blackbox.VerdictFailing:  true,
	blackbox.VerdictUnknown:  true,
}

var bbDoctorStates = map[string]bool{
	string(blackbox.DoctorOK):      true,
	string(blackbox.DoctorWarn):    true,
	string(blackbox.DoctorFail):    true,
	string(blackbox.DoctorUnknown): true,
	string(blackbox.DoctorSkipped): true,
}

type bbDoctorIn struct {
	Version string            `json:"version"`
	At      time.Time         `json:"at"`
	Verdict string            `json:"verdict"`
	Checks  []bbDoctorCheckIn `json:"checks"`
}

type bbDoctorCheckIn struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason"`
	Say    string   `json:"say"`
	Fix    []string `json:"fix"`
}

type bbDoctorCheck struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Say    string   `json:"say"`
	Fix    []string `json:"fix,omitempty"`
}

type bbDoctorAnswer struct {
	Supported bool            `json:"supported"`
	Version   string          `json:"version,omitempty"`
	At        *time.Time      `json:"at,omitempty"`
	Verdict   string          `json:"verdict,omitempty"`
	Checks    []bbDoctorCheck `json:"checks,omitempty"`
	Say       string          `json:"say,omitempty"`
}

func (h *handler) bbDoctor(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	b := h.bb
	if b.deps.Doctor == nil {
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{
			Error:  "The Blackbox doctor is not available in this build.",
			Reason: "unavailable",
			Next:   "Make sure unravis-blackbox is installed next to this program and try again.",
		}, 4096)
		return
	}
	if !b.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{
			Error:  "Too many tries in a minute.",
			Reason: "rate",
			Next:   "Wait a minute and try again.",
		}, 4096)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), bbDoctorTimeout)
	defer cancel()
	raw, err := b.deps.Doctor(ctx)
	if errors.Is(err, blackbox.ErrDoctorUnsupported) {
		writeJSON(w, http.StatusOK, bbDoctorAnswer{
			Supported: false,
			Say:       "The Blackbox on this PC is too old to run the doctor. Update it from the Blackbox screen.",
		}, 4096)
		return
	}
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		writeJSON(w, http.StatusBadGateway, bbFailure{
			Error:  "The Blackbox doctor did not answer in a form this app understands.",
			Reason: "doctor-unreadable",
			Next:   "Update the Blackbox on this PC from the Blackbox screen and try again.",
		}, 4096)
		return
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		writeJSON(w, http.StatusBadGateway, bbFailure{
			Error:  "The Blackbox doctor did not answer in a form this app understands.",
			Reason: "doctor-unreadable",
			Next:   "Update the Blackbox on this PC from the Blackbox screen and try again.",
		}, 4096)
		return
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

func parseBBDoctorAnswer(raw []byte) (bbDoctorAnswer, bool) {
	var in bbDoctorIn
	if json.Unmarshal(raw, &in) != nil {
		return bbDoctorAnswer{}, false
	}
	if !bbDoctorVerdicts[in.Verdict] {
		return bbDoctorAnswer{}, false
	}
	checksIn := in.Checks
	if len(checksIn) > bbDoctorMaxChecks {
		checksIn = checksIn[:bbDoctorMaxChecks]
	}
	checks := make([]bbDoctorCheck, 0, len(checksIn))
	for _, c := range checksIn {
		if c.ID == "" || !bbDoctorStates[c.State] {
			return bbDoctorAnswer{}, false
		}
		var fix []string
		if len(c.Fix) > 0 {
			limit := len(c.Fix)
			if limit > bbDoctorMaxFix {
				limit = bbDoctorMaxFix
			}
			fix = make([]string, 0, limit)
			for _, step := range c.Fix[:limit] {
				fix = append(fix, capRunes(step, bbDoctorMaxFixStep))
			}
		}
		checks = append(checks, bbDoctorCheck{
			ID:     capRunes(c.ID, bbDoctorMaxIDRunes),
			State:  c.State,
			Reason: capRunes(c.Reason, bbDoctorMaxIDRunes),
			Say:    capRunes(c.Say, bbDoctorMaxSay),
			Fix:    fix,
		})
	}
	ans := bbDoctorAnswer{
		Supported: true,
		Version:   capRunes(in.Version, bbDoctorMaxIDRunes),
		Verdict:   in.Verdict,
		Checks:    checks,
	}
	if !in.At.IsZero() {
		at := in.At.UTC()
		ans.At = &at
	}
	return ans, true
}
