package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

const bbDoctorFixVerifyTimeout = 10 * time.Second

type bbDoctorFixSpec struct {
	Action    blackbox.FixAction `json:"action"`
	Title     string             `json:"title"`
	Consent   string             `json:"consent"`
	NeedsPort bool               `json:"needsPort"`
	Manual    []string           `json:"manual"`
}

type bbDoctorFixBody struct {
	Action blackbox.FixAction `json:"action"`
	Port   int                `json:"port"`
}

type bbDoctorFixVerify struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

type bbDoctorFixAnswer struct {
	Result blackbox.FixResult  `json:"result"`
	Verify []bbDoctorFixVerify `json:"verify"`
}

// bbDoctorFixes handles GET /api/blackbox/this-pc/doctor/fixes.
func (h *handler) bbDoctorFixes(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	cat := blackbox.FixCatalogue()
	fixes := make([]bbDoctorFixSpec, 0, len(cat))
	for _, s := range cat {
		manual := s.Manual
		if manual == nil {
			manual = []string{}
		}
		fixes = append(fixes, bbDoctorFixSpec{
			Action:    s.Action,
			Title:     s.Title,
			Consent:   s.Consent,
			NeedsPort: s.NeedsPort,
			Manual:    manual,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Fixes []bbDoctorFixSpec `json:"fixes"`
	}{Fixes: fixes}, 16384)
}

// bbDoctorFix handles POST /api/blackbox/this-pc/doctor/fix.
func (h *handler) bbDoctorFix(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	var body bbDoctorFixBody
	if !decodeJSON(w, r, &body) {
		return
	}
	spec, foundSpec := findBBDoctorFixSpec(body.Action)
	if !foundSpec {
		writeJSON(w, http.StatusBadRequest, bbFailure{
			Error:  "That fix action is not known.",
			Reason: "unknown-action",
			Next:   "Choose one of the available fixes and try again.",
		}, 4096)
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()

	switch spec.Action {
	case blackbox.FixStartRecorder:
		ctx = h.bb.beginRestart(ctx, restartStart)
		defer h.bb.restart.End()
	case blackbox.FixSetSQLPort:
		ctx = h.bb.beginRestart(ctx, restartApply)
		defer h.bb.restart.End()
	}

	var settings *blackbox.Config
	if spec.Action == blackbox.FixSetSQLPort {
		if found, err := h.bb.scan(); err == nil && found != nil {
			settings = found.Settings
		}
	}
	sqlLoginSaved := false
	if spec.Action == blackbox.FixInstallSQL {
		sqlLoginSaved = h.bb.sqlLoginIsSaved(ctx)
	}

	res := blackbox.RunFix(ctx, pc, blackbox.FixInput{
		Action:        spec.Action,
		Port:          body.Port,
		Settings:      settings,
		SQLLoginSaved: sqlLoginSaved,
	})
	if res.Outcome == blackbox.FixDone && spec.Action == blackbox.FixStartRecorder {
		h.bb.restart.expectReading()
	}

	verify := []bbDoctorFixVerify{}
	if res.Outcome == blackbox.FixDone && h.bb.deps.Doctor != nil {
		verify = h.verifyDoctorFix(r.Context(), spec, &res)
	}

	if spec.Action == blackbox.FixSetSQLPort {
		h.event(r, "blackbox_doctor_fix", "action", string(spec.Action), "outcome", string(res.Outcome), "port", "set")
	} else {
		h.event(r, "blackbox_doctor_fix", "action", string(spec.Action), "outcome", string(res.Outcome))
	}

	writeJSON(w, http.StatusOK, bbDoctorFixAnswer{
		Result: res,
		Verify: verify,
	}, maxResponseBytes)
}

func findBBDoctorFixSpec(action blackbox.FixAction) (blackbox.FixSpec, bool) {
	for _, s := range blackbox.FixCatalogue() {
		if s.Action == action {
			return s, true
		}
	}
	return blackbox.FixSpec{}, false
}

// verifyDoctorFix re-runs the doctor once without consuming probe rate-limit tokens.
func (h *handler) verifyDoctorFix(parent context.Context, spec blackbox.FixSpec, res *blackbox.FixResult) []bbDoctorFixVerify {
	vctx, cancel := context.WithTimeout(parent, bbDoctorFixVerifyTimeout)
	defer cancel()
	raw, err := h.bb.deps.Doctor(vctx)
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return []bbDoctorFixVerify{}
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return []bbDoctorFixVerify{}
	}
	byID := make(map[string]bbDoctorCheck, len(ans.Checks))
	for _, c := range ans.Checks {
		byID[c.ID] = c
	}
	verify := make([]bbDoctorFixVerify, 0, len(spec.Checks))
	for _, id := range spec.Checks {
		c, exists := byID[id]
		if !exists {
			continue
		}
		verify = append(verify, bbDoctorFixVerify{ID: c.ID, State: c.State})
		// For start-recorder the recorder needs time to write a sample, so recording
		// is returned in verify but never makes the result partial.
		if spec.Action == blackbox.FixStartRecorder && id == blackbox.CheckRecording {
			continue
		}
		if c.State == string(blackbox.DoctorFail) && res.Outcome == blackbox.FixDone {
			res.Outcome = blackbox.FixPartial
			res.Say = "The change was made, but " + c.ID + " still needs attention: " + c.Say
			res.Manual = append([]string(nil), spec.Manual...)
		}
	}
	return verify
}

// sqlLoginIsSaved says whether the recorder reports a saved SQL login ("sql" sign-in). Install-sql sets up Windows sign-in, so it must never
// run over a saved SQL login: that would switch the sign-in without the person asking. A recorder that cannot be asked, or an older one that
// prints no sign-in method, is "not saved" (a PC with no SQL service yet has nothing saved); the helper's own refusal wording still applies.
func (b *blackboxHub) sqlLoginIsSaved(ctx context.Context) bool {
	if b.deps.SQLStatus == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, bbSQLStatusTimeout)
	defer cancel()
	raw, err := b.deps.SQLStatus(ctx)
	if err != nil || len(raw) == 0 || len(raw) > bbSQLStatusMaxIn {
		return false
	}
	var doc bbSQLStatusDoc
	if json.Unmarshal(raw, &doc) != nil || !doc.OK {
		return false
	}
	return doc.SQL.SignIn == "sql"
}
