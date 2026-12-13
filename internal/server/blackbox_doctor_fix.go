package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

const (
	bbDoctorFixVerifyTimeout = 10 * time.Second
	bbDoctorFixCooldown      = 30 * time.Second
)

func (b *blackboxHub) doctorFixNow() time.Time {
	if b.fixNow != nil {
		return b.fixNow()
	}
	return time.Now()
}

func (b *blackboxHub) doctorFixCooldownActive() bool {
	b.fixMu.Lock()
	defer b.fixMu.Unlock()
	return !b.fixCancelledAt.IsZero() && b.doctorFixNow().Sub(b.fixCancelledAt) < bbDoctorFixCooldown
}

func (b *blackboxHub) recordDoctorFixCancelled() {
	b.fixMu.Lock()
	b.fixCancelledAt = b.doctorFixNow()
	b.fixMu.Unlock()
}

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
	if h.bb.doctorFixCooldownActive() {
		writeJSON(w, http.StatusOK, bbDoctorFixAnswer{
			Result: blackbox.FixResult{
				Action:  spec.Action,
				Outcome: blackbox.FixRefused,
				Reason:  "cooldown",
				Say:     "The Windows approval box was closed a moment ago. Wait about 30 seconds, then press the button again.",
				Next:    "Wait about 30 seconds, then try again.",
				Manual:  spec.Manual,
			},
			Verify: []bbDoctorFixVerify{},
		}, maxResponseBytes)
		return
	}

	timeout := bbActionTimeout
	if spec.Action == blackbox.FixInstallSQL || spec.Action == blackbox.FixEnableSQL {
		timeout = bbSQLSetupTimeout // install/enable, a stop of up to 30 s and a start: the same bound as the SQL setup route
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	switch spec.Action {
	case blackbox.FixStartRecorder:
		ctx = h.bb.beginRestart(ctx, restartStart)
		defer h.bb.restart.End()
	case blackbox.FixSetSQLPort, blackbox.FixUpdateRecorder, blackbox.FixApplySettings:
		ctx = h.bb.beginRestart(ctx, restartApply)
		defer h.bb.restart.End()
	}

	var settings *blackbox.Config
	if spec.Action == blackbox.FixSetSQLPort || spec.Action == blackbox.FixApplySettings {
		if found, err := h.bb.scan(); err == nil && found != nil {
			settings = found.Settings
		}
	}
	sqlBlock := ""
	switch spec.Action {
	case blackbox.FixInstallSQL:
		sqlBlock = h.bb.sqlInstallBlock(ctx)
	case blackbox.FixEnableSQL:
		sqlBlock = h.bb.enableSQLBlock(ctx)
	}
	block := ""
	switch spec.Action {
	case blackbox.FixUpdateRecorder:
		block = h.bb.installedBlock(ctx)
	case blackbox.FixApplySettings:
		block = h.bb.applyBlock(ctx)
	case blackbox.FixRepairService:
		block = h.bb.repairBlock(ctx, blackbox.CheckHostService)
	case blackbox.FixRepairSQLService:
		block = h.bb.repairBlock(ctx, blackbox.CheckSQLService)
	}

	res := blackbox.RunFix(ctx, pc, blackbox.FixInput{
		Action:   spec.Action,
		Port:     body.Port,
		Settings: settings,
		SQLBlock: sqlBlock,
		Block:    block,
	})
	if res.Outcome == blackbox.FixCancelled {
		h.bb.recordDoctorFixCancelled()
	}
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
	raw, err := h.bb.deps.Doctor(blackbox.FreshSQLStatus(vctx))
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

// sqlInstallBlock decides, from fresh reads, whether the install-sql fix may run: "" only when the recorder's doctor can be read and says
// the SQL reader service is not installed (or not configured) and no SQL login is reported saved. Anything unreadable is "sql-state-unknown";
// the helper stops a running SQL service and removes a saved login when it switches to Windows sign-in, so it never runs over something that exists.
func (b *blackboxHub) sqlInstallBlock(ctx context.Context) string {
	if b.deps.Doctor == nil {
		return "sql-state-unknown"
	}
	dctx, cancel := context.WithTimeout(blackbox.FreshSQLStatus(ctx), bbDoctorFixVerifyTimeout)
	raw, err := b.deps.Doctor(dctx)
	cancel()
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return "sql-state-unknown"
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return "sql-state-unknown"
	}
	found := false
	for _, c := range ans.Checks {
		if c.ID != blackbox.CheckSQLService {
			continue
		}
		found = true
		if c.Reason == blackbox.DoctorReasonMarkedForDelete {
			return "marked-for-delete"
		}
		if c.Reason != blackbox.DoctorReasonNotInstalled && c.Reason != blackbox.DoctorReasonNotConfigured {
			return "sql-already-installed"
		}
	}
	if !found {
		return "sql-state-unknown"
	}
	if b.deps.SQLStatus != nil {
		sctx, scancel := context.WithTimeout(ctx, bbSQLStatusTimeout)
		defer scancel()
		if sraw, serr := b.deps.SQLStatus(sctx); serr == nil && len(sraw) > 0 && len(sraw) <= bbSQLStatusMaxIn {
			var doc bbSQLStatusDoc
			if json.Unmarshal(sraw, &doc) == nil && doc.OK && doc.SQL.SignIn == "sql" {
				return "sql-login-saved"
			}
		}
	}
	return ""
}

// enableSQLBlock decides, from a fresh doctor read, whether the enable-sql fix may run: "" only when the recorder's doctor can be read,
// the sql-service check says the SQL reader service is installed (its reason is not not-installed or not-configured), and it is not already
// running and healthy. Anything unreadable is "sql-state-unknown"; not installed is "sql-not-installed"; already running fine is
// "sql-already-running".
func (b *blackboxHub) enableSQLBlock(ctx context.Context) string {
	if b.deps.Doctor == nil {
		return "sql-state-unknown"
	}
	dctx, cancel := context.WithTimeout(blackbox.FreshSQLStatus(ctx), bbDoctorFixVerifyTimeout)
	raw, err := b.deps.Doctor(dctx)
	cancel()
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return "sql-state-unknown"
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return "sql-state-unknown"
	}
	var svc *bbDoctorCheck
	var reader *bbDoctorCheck
	for i := range ans.Checks {
		switch ans.Checks[i].ID {
		case blackbox.CheckSQLService:
			svc = &ans.Checks[i]
		case blackbox.CheckSQLReader:
			reader = &ans.Checks[i]
		}
	}
	if svc == nil || svc.Reason == blackbox.DoctorReasonStateUnreadable || svc.Reason == blackbox.DoctorReasonTimedOut {
		return "sql-state-unknown"
	}
	if svc.Reason == blackbox.DoctorReasonNotInstalled || svc.Reason == blackbox.DoctorReasonNotConfigured {
		return "sql-not-installed"
	}
	if svc.Reason == blackbox.DoctorReasonMarkedForDelete {
		return "marked-for-delete"
	}
	if svc.State == string(blackbox.DoctorOK) && (reader == nil || reader.State == string(blackbox.DoctorOK)) {
		return "sql-already-running"
	}
	return ""
}

// installedBlock decides, from a fresh doctor read, whether update-recorder may run:
// "" only when the recorder's doctor can be read and host-service is installed and readable.
// Anything unreadable or timed out is "state-unknown"; not installed is "not-installed".
func (b *blackboxHub) installedBlock(ctx context.Context) string {
	if b.deps.Doctor == nil {
		return "state-unknown"
	}
	dctx, cancel := context.WithTimeout(blackbox.FreshSQLStatus(ctx), bbDoctorFixVerifyTimeout)
	raw, err := b.deps.Doctor(dctx)
	cancel()
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return "state-unknown"
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return "state-unknown"
	}
	for _, c := range ans.Checks {
		if c.ID != blackbox.CheckHostService {
			continue
		}
		if c.Reason == blackbox.DoctorReasonNotInstalled {
			return "not-installed"
		}
		if c.Reason == blackbox.DoctorReasonStateUnreadable || c.Reason == blackbox.DoctorReasonTimedOut {
			return "state-unknown"
		}
		if c.Reason == blackbox.DoctorReasonMarkedForDelete {
			return "marked-for-delete"
		}
		return ""
	}
	return "state-unknown"
}

// applyBlock decides, from a fresh doctor read, whether apply-settings may run:
// like installedBlock, plus it refuses with "settings-unreadable" when the
// settings check reports the installed file is missing, invalid, unreadable, or
// from a newer version, and with "state-unknown" when reading it timed out.
func (b *blackboxHub) applyBlock(ctx context.Context) string {
	if b.deps.Doctor == nil {
		return "state-unknown"
	}
	dctx, cancel := context.WithTimeout(blackbox.FreshSQLStatus(ctx), bbDoctorFixVerifyTimeout)
	raw, err := b.deps.Doctor(dctx)
	cancel()
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return "state-unknown"
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return "state-unknown"
	}
	var host, settings *bbDoctorCheck
	for i := range ans.Checks {
		switch ans.Checks[i].ID {
		case blackbox.CheckHostService:
			host = &ans.Checks[i]
		case blackbox.CheckSettings:
			settings = &ans.Checks[i]
		}
	}
	if host == nil {
		return "state-unknown"
	}
	if host.Reason == blackbox.DoctorReasonNotInstalled {
		return "not-installed"
	}
	if host.Reason == blackbox.DoctorReasonStateUnreadable || host.Reason == blackbox.DoctorReasonTimedOut {
		return "state-unknown"
	}
	if host.Reason == blackbox.DoctorReasonMarkedForDelete {
		return "marked-for-delete"
	}
	if settings != nil {
		switch settings.Reason {
		case blackbox.DoctorReasonMissing, blackbox.DoctorReasonInvalid, blackbox.DoctorReasonUnreadable, blackbox.DoctorReasonNewerFormat:
			return "settings-unreadable"
		case blackbox.DoctorReasonTimedOut:
			return "state-unknown"
		}
	}
	return ""
}

// repairBlock decides, from a fresh doctor read, whether repair-service or repair-sql-service may run:
// "" only when the named check's reason is start-disabled or no-restart-on-failure.
// A missing service is "not-installed", an unreadable/timed-out/missing check is "state-unknown",
// and any other reason (healthy or something else) is "already-fine".
func (b *blackboxHub) repairBlock(ctx context.Context, checkID string) string {
	if b.deps.Doctor == nil {
		return "state-unknown"
	}
	dctx, cancel := context.WithTimeout(blackbox.FreshSQLStatus(ctx), bbDoctorFixVerifyTimeout)
	raw, err := b.deps.Doctor(dctx)
	cancel()
	if err != nil || len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		return "state-unknown"
	}
	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		return "state-unknown"
	}
	for _, c := range ans.Checks {
		if c.ID != checkID {
			continue
		}
		switch c.Reason {
		case blackbox.DoctorReasonStartDisabled, blackbox.DoctorReasonNoRestartOnFailure:
			return ""
		case blackbox.DoctorReasonNotInstalled:
			return "not-installed"
		case blackbox.DoctorReasonMarkedForDelete:
			return "marked-for-delete"
		case blackbox.DoctorReasonStateUnreadable, blackbox.DoctorReasonTimedOut:
			return "state-unknown"
		default:
			return "already-fine"
		}
	}
	return "state-unknown"
}
