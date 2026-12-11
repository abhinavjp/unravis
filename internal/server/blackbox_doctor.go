package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

const (
	bbDoctorTimeout    = 15 * time.Second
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
	Truncated bool            `json:"truncated,omitempty"`
	Checks    []bbDoctorCheck `json:"checks,omitempty"`
	Say       string          `json:"say,omitempty"`
}

// bbDoctor handles GET /api/blackbox/this-pc/doctor.
// Note: b.probes.allow() is spent on every request even when DoctorAsker serves
// from its short cache, because the route only sees b.deps.Doctor and cannot
// tell whether the asker hit its cache.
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
	var guardErr *blackbox.ErrDoctorGuard
	if errors.As(err, &guardErr) {
		writeJSON(w, http.StatusBadGateway, bbFailure{
			Error:  "The Blackbox program on this PC could not be verified, so the doctor was not run.",
			Reason: "doctor-blocked",
			Next:   "Reinstall the Blackbox from the Blackbox screen.",
		}, 4096)
		return
	}
	if err != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || (len(raw) == 0 && ctx.Err() != nil)) {
		writeJSON(w, http.StatusGatewayTimeout, bbFailure{
			Error:  "The Blackbox doctor did not finish in time.",
			Reason: "doctor-timeout",
			Next:   "Wait a minute and try again. If it keeps happening, run unravis-blackbox doctor on this PC.",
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

func bbDoctorClean(s string, max int) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	return capRunes(cleaned, max)
}

func bbDoctorVerdictRank(v string) int {
	switch v {
	case blackbox.VerdictHealthy:
		return 0
	case blackbox.VerdictDegraded:
		return 1
	case blackbox.VerdictUnknown:
		return 2
	case blackbox.VerdictFailing:
		return 3
	default:
		return 0
	}
}

func parseBBDoctorAnswer(raw []byte) (bbDoctorAnswer, bool) {
	var in bbDoctorIn
	if json.Unmarshal(raw, &in) != nil {
		return bbDoctorAnswer{}, false
	}
	if !bbDoctorVerdicts[in.Verdict] {
		return bbDoctorAnswer{}, false
	}
	verdict := in.Verdict
	truncated := len(in.Checks) > bbDoctorMaxChecks
	capChecks := len(in.Checks)
	if capChecks > bbDoctorMaxChecks {
		capChecks = bbDoctorMaxChecks
	}
	checks := make([]bbDoctorCheck, 0, capChecks)
	for i, c := range in.Checks {
		id := bbDoctorClean(c.ID, bbDoctorMaxIDRunes)
		if id == "" || !bbDoctorStates[c.State] {
			return bbDoctorAnswer{}, false
		}
		var stateVerdict string
		switch c.State {
		case string(blackbox.DoctorFail):
			stateVerdict = blackbox.VerdictFailing
		case string(blackbox.DoctorUnknown):
			stateVerdict = blackbox.VerdictUnknown
		case string(blackbox.DoctorWarn):
			stateVerdict = blackbox.VerdictDegraded
		}
		if stateVerdict != "" && bbDoctorVerdictRank(stateVerdict) > bbDoctorVerdictRank(verdict) {
			verdict = stateVerdict
		}
		if i >= bbDoctorMaxChecks {
			continue
		}
		var fix []string
		if len(c.Fix) > 0 {
			limit := len(c.Fix)
			if limit > bbDoctorMaxFix {
				limit = bbDoctorMaxFix
			}
			fix = make([]string, 0, limit)
			for _, step := range c.Fix[:limit] {
				fix = append(fix, bbDoctorClean(step, bbDoctorMaxFixStep))
			}
		}
		checks = append(checks, bbDoctorCheck{
			ID:     id,
			State:  c.State,
			Reason: bbDoctorClean(c.Reason, bbDoctorMaxIDRunes),
			Say:    bbDoctorClean(c.Say, bbDoctorMaxSay),
			Fix:    fix,
		})
	}
	ans := bbDoctorAnswer{
		Supported: true,
		Version:   bbDoctorClean(in.Version, bbDoctorMaxIDRunes),
		Verdict:   verdict,
		Truncated: truncated,
		Checks:    checks,
	}
	if !in.At.IsZero() {
		at := in.At.UTC()
		ans.At = &at
	}
	return ans, true
}
