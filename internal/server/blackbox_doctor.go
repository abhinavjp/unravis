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
	Partial bool              `json:"partial,omitempty"`
	Checks  []bbDoctorCheckIn `json:"checks"`
	// Collections is read as (group, reason) only; the rest is rebuilt from the closed sets.
	Collections []struct {
		Group  string `json:"group"`
		Reason string `json:"reason"`
	} `json:"collections"`
	// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
	AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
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
	Partial   bool            `json:"partial,omitempty"`
	Only      []string        `json:"only,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Checks    []bbDoctorCheck `json:"checks,omitempty"`
	Say       string          `json:"say,omitempty"`
	// Collections is the per-collection recovery list of a full run (BL-1174).
	Collections []blackbox.DoctorCollection `json:"collections,omitempty"`
	// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
	AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
}

// bbDoctor handles GET /api/blackbox/this-pc/doctor.
// Optional query params:
//   - only=id1,id2: closed set of check IDs (max 12, duplicates collapsed)
//   - quiet=1: uses the separate quietProbes limiter (12/min) instead of probes (30/min)
func (h *handler) bbDoctor(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	b := h.bb

	q := r.URL.Query()
	only, onlyOK := parseBBDoctorOnly(q.Get("only"))
	if !onlyOK {
		writeJSON(w, http.StatusBadRequest, bbFailure{
			Error:  "Unknown doctor check requested.",
			Reason: "bad-only",
			Next:   "Ask only for supported doctor checks.",
		}, 4096)
		return
	}
	quiet := q.Get("quiet") == "1"

	if b.deps.Doctor == nil && (len(only) == 0 || b.deps.DoctorOnly == nil) {
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{
			Error:  "The Blackbox doctor is not available in this build.",
			Reason: "unavailable",
			Next:   "Make sure unravis-blackbox is installed next to this program and try again.",
		}, 4096)
		return
	}

	limiter := &b.probes
	if quiet {
		limiter = &b.quietProbes
	}
	if !limiter.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{
			Error:  "Too many tries in a minute.",
			Reason: "rate",
			Next:   "Wait a minute and try again.",
		}, 4096)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), bbDoctorTimeout)
	defer cancel()

	var (
		raw            []byte
		err            error
		serverFiltered bool
	)
	if len(only) > 0 && b.deps.DoctorOnly != nil {
		raw, err = b.deps.DoctorOnly(ctx, only)
		if errors.Is(err, blackbox.ErrDoctorOnlyUnsupported) && b.deps.Doctor != nil {
			serverFiltered = true
			raw, err = b.deps.Doctor(ctx)
		}
	} else {
		if len(only) > 0 {
			serverFiltered = true
		}
		raw, err = b.deps.Doctor(ctx)
	}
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
	if serverFiltered {
		ans = filterBBDoctorAnswer(ans, only)
	} else if len(only) > 0 {
		ans.Partial = true
		ans.Only = append([]string(nil), only...)
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

func parseBBDoctorOnly(raw string) ([]string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, true
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) > len(blackbox.DoctorCheckIDs()) {
		return nil, false
	}
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		if !blackbox.IsValidDoctorCheckID(id) {
			return nil, false
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, true
}

func filterBBDoctorAnswer(ans bbDoctorAnswer, only []string) bbDoctorAnswer {
	want := make(map[string]bool, len(only))
	for _, id := range only {
		want[id] = true
	}
	filtered := make([]bbDoctorCheck, 0, len(only))
	for _, c := range ans.Checks {
		if want[c.ID] {
			filtered = append(filtered, c)
		}
	}
	ans.Checks = filtered
	ans.AutoSnapshots = nil
	ans.Collections = nil // a re-check of named checks has no collections, as the recorder itself answers
	ans.Partial = true
	ans.Only = append([]string(nil), only...)
	ans.Truncated = false
	ans.Verdict = computeBBDoctorVerdict(filtered)
	return ans
}

func computeBBDoctorVerdict(checks []bbDoctorCheck) string {
	hasFail := false
	hasWarn := false
	hasUnknown := false
	for _, c := range checks {
		switch c.State {
		case string(blackbox.DoctorFail):
			hasFail = true
		case string(blackbox.DoctorWarn):
			hasWarn = true
		case string(blackbox.DoctorUnknown):
			hasUnknown = true
		case string(blackbox.DoctorSkipped):
			if c.Reason != blackbox.DoctorReasonNotConfigured && c.Reason != blackbox.DoctorReasonNeedsAdmin {
				hasUnknown = true
			}
		}
	}
	if hasFail {
		return blackbox.VerdictFailing
	}
	if hasUnknown {
		return blackbox.VerdictUnknown
	}
	if hasWarn {
		return blackbox.VerdictDegraded
	}
	return blackbox.VerdictHealthy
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
		Partial:   in.Partial,
		Truncated: truncated,
		Checks:    checks,

		AutoSnapshots: blackbox.RebuildAutoDoctor(in.AutoSnapshots),
	}
	for _, c := range in.Collections[:min(len(in.Collections), blackbox.MaxDoctorCollections)] {
		if col, ok := blackbox.RebuildCollection(c.Group, c.Reason); ok {
			ans.Collections = append(ans.Collections, col)
		}
	}
	if !in.At.IsZero() {
		at := in.At.UTC()
		ans.At = &at
	}
	return ans, true
}
