package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/sqlaccess"
)

// keeperHandover is the keeper side of "turn SQL collection on with this saved login": the keeper keeps the login in memory under a
// one-time id, the elevated helper fetches it over the keeper's pipe, and RevokeHandover forgets what is left. The saved password never
// reaches this process and is written to no file.
type keeperHandover interface {
	HandoverSaved(ctx context.Context, ref keeper.SQLRef) (keeper.SQLHandover, error)
	RevokeHandover(ctx context.Context, id string) error
}

// bbSQLSetupReq is "turn SQL collection on". Mode "login" uses the SQL login of the connection given (typed, or a saved one); mode "windows"
// uses the SQL service's own Windows account and needs no connection. Enable starts the service: with Windows sign-in only after the owner
// ran the grant, so the first call leaves it stopped and prints the grant.
type bbSQLSetupReq struct {
	sqlRequest
	Mode   string `json:"mode"`
	Enable bool   `json:"enable"`
}

// bbSQLSetupAnswer is what a finished setup says. GrantScript is set only for Windows sign-in.
//
// Warnings rule: this web answer omits "warnings" when there are none (omitempty); the CLI JSON answer always carries an array. Both cut the
// list with blackbox.CapSetupWarnings so a setup that already succeeded is never turned into an oversized answer.
type bbSQLSetupAnswer struct {
	Warnings    []blackbox.SetupWarning `json:"warnings,omitempty"`
	OK          bool                    `json:"ok"`
	Installed   bool                    `json:"installed"`
	LoginSaved  bool                    `json:"loginSaved"`
	Started     bool                    `json:"started"`
	GrantScript string                  `json:"grantScript,omitempty"`
	// AuditRecorded is present only when the certificate check was skipped (this PC only): whether the administrator history line was
	// written. AuditWarning says so in words when it was not (the app-side log has the line then).
	AuditRecorded *bool  `json:"auditRecorded,omitempty"`
	AuditWarning  string `json:"auditWarning,omitempty"`
}

// bbSQLNotReady is the answer when the access check says the login is not ready: nothing was changed, and the report (with the script
// for what is missing) is what the person needs.
type bbSQLNotReady struct {
	OK     bool             `json:"ok"`
	Reason string           `json:"reason"`
	Error  string           `json:"error"`
	Report sqlaccess.Report `json:"report"`
}

// bbSQLSetup turns SQL collection on, on this PC. With a SQL login it checks access first (the same check as "Check Blackbox access") and
// changes nothing unless the login is ready; then ONE permission prompt installs the SQL service if needed, saves the login sealed in the
// service's locked folder and starts the service.
func (h *handler) bbSQLSetup(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	var req bbSQLSetupReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Mode != "login" && req.Mode != "windows" {
		writeError(w, http.StatusBadRequest, "Pick how the SQL service signs in: a SQL login or Windows sign-in.")
		return
	}
	var file blackbox.SQLLoginFile
	var handover keeperHandover // set when the login is a saved one the key keeper holds
	var handoverRef keeper.SQLRef
	// skipCertServer is set when the typed or saved login skips the certificate check (this PC only: resolveSQL refuses the rest).
	var skipCertServer string
	var typedServer, typedLogin string // what the person gave (typed, or from the saved connection they picked): never from the recorder
	if req.Mode == "login" {
		if !h.tests.allow() {
			writeError(w, http.StatusTooManyRequests, "Too many connection tests in the last minute. Wait a minute, then try again.")
			return
		}
		target, _, ok := h.resolveSQL(w, req.sqlRequest)
		if !ok {
			return
		}
		k, ref, ok := h.heldSQL(w, req.sqlRequest)
		if !ok {
			return
		}
		shape := target
		if k != nil && shape.Password == "" {
			shape.Password = "x" // the keeper holds the real one; only the rest of the shape is checked here
		}
		typedServer, typedLogin = target.Server, target.Username
		if target.TrustServerCertificate {
			skipCertServer = target.Server
		}
		stored, err := sqlaccess.StoredLoginFor(shape)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		var rep sqlaccess.Report
		switch {
		case h.demo:
			rep = sqlaccess.Report{Reached: true, Ready: true, Verdict: sqlaccess.VerdictReady, Checks: []sqlaccess.Check{}}
		case k != nil:
			ka, isAccess := k.(keeperAccess)
			if !isAccess {
				writeError(w, http.StatusServiceUnavailable, "This build cannot check a saved login that the key keeper holds.")
				return
			}
			var err error
			if rep, err = ka.AccessSaved(ctx, *ref); writeKeeperError(w, err) {
				return
			}
		default:
			rep = accessSQLFn(ctx, target)
		}
		if !rep.Ready {
			if rep.Checks == nil {
				rep.Checks = []sqlaccess.Check{}
			}
			writeJSON(w, http.StatusConflict, bbSQLNotReady{Reason: "access", Error: "This login is not ready for the Blackbox, so nothing was changed.", Report: rep}, maxResponseBytes)
			return
		}
		if k != nil {
			// A saved login stays in the keeper. It is handed over after the PC is locked (below), so the keeper's few minutes start when
			// the helper does, and never goes through a file.
			var held bool
			if handover, held = k.(keeperHandover); !held {
				writeError(w, http.StatusServiceUnavailable, "This build cannot hand a saved login to the Blackbox.")
				return
			}
			handoverRef = *ref
		} else {
			f, err := blackbox.WriteSQLLoginFile("", stored)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "The login could not be prepared for the Blackbox.")
				return
			}
			file = f
			defer blackbox.RemoveSQLLoginFile(f) // a typed login never outlives this call
		}
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbSQLSetupTimeout)
	defer cancel()
	reason := restartService
	if handover != nil {
		reason = restartHandover
	}
	ctx = h.bb.beginRestart(ctx, reason)
	defer h.bb.restart.End()
	var out blackbox.SQLSetupOutcome
	var err error
	if handover != nil {
		var ho keeper.SQLHandover
		if ho, err = handover.HandoverSaved(ctx, handoverRef); writeKeeperError(w, err) {
			return
		}
		// Whatever the helper did not take is forgotten by the keeper when this ends, however it ends.
		defer func() {
			rctx, rcancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer rcancel()
			_ = handover.RevokeHandover(rctx, ho.ID)
		}()
		out, err = pc.SetupSQLHandover(ctx, ho.ID, ho.Pipe, req.Enable)
	} else {
		out, err = pc.SetupSQL(ctx, file.Path, file.SHA, req.Mode == "windows", req.Enable)
	}
	if err != nil {
		bbSQLSetupFailure(w, err)
		return
	}
	h.rememberSQLSetup(req, out, typedServer, typedLogin)
	h.event(r, "blackbox_sql_setup", "mode", req.Mode, "enable", req.Enable, "started", out.Started)
	answer := bbSQLSetupAnswer{OK: true, Installed: out.Installed, LoginSaved: out.LoginSaved, Started: out.Started, GrantScript: out.GrantScript, Warnings: blackbox.CapSetupWarningsDefault(out.Warnings)}
	if skipCertServer != "" && out.LoginSaved && !h.demo {
		recorded := h.auditLocalCertSkip(r, pc, "sql", skipCertServer, "trust")
		answer.AuditRecorded = &recorded
		if !recorded {
			answer.AuditWarning = blackbox.LocalCertSkipAuditWarning
		}
	}
	writeJSON(w, http.StatusOK, answer, 16<<10)
}

// bbSQLClearLogin deletes the saved SQL login on this PC (one prompt) and stops the SQL service.
func (h *handler) bbSQLClearLogin(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	ctx = h.bb.beginRestart(ctx, restartStop)
	defer h.bb.restart.End()
	if err := pc.ClearSQLLogin(ctx); err != nil {
		bbPCFailure(w, err)
		return
	}
	if !h.demo {
		_ = h.bb.setup.clearSQL() // best effort: the recorder's own words stay true without it
	}
	h.event(r, "blackbox_sql_login_cleared")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true}, 4096)
}

// rememberSQLSetup keeps this app's own record of a finished set-up, so the page can show the server and login name later (the recorder
// holds the secret and tells only the method and a time). It is best effort and never changes the answer. Nothing is written in the demo.
// Only the method, the server and login the person gave, the saved-connection id and the recorder's time are kept: never a password.
func (h *handler) rememberSQLSetup(req bbSQLSetupReq, out blackbox.SQLSetupOutcome, server, login string) {
	if h.demo {
		return
	}
	if req.Mode == "login" && out.LoginSaved {
		_ = h.bb.setup.saveSQL("sql", server, login, req.SavedID, out.LoginSavedAt)
		return
	}
	_ = h.bb.setup.saveSQL("windows", "", "", "", time.Time{})
}

// bbCapture holds what bbPCFailure wrote, so the stage can be added to the same answer.
type bbCapture struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (c *bbCapture) Header() http.Header         { return c.header }
func (c *bbCapture) Write(b []byte) (int, error) { return c.body.Write(b) }
func (c *bbCapture) WriteHeader(code int)        { c.code = code }

// bbSQLSetupFailure answers a failed SQL setup. The JSON contract is the one bbPCFailure always had: "error" keeps the helper's own message,
// "reason" and "what" are unchanged, and only the stage sentence is added: it goes in "next" (and the stage name in "stage"). A failure with
// no stage of its own, and a reason that has no stage sentence (a plain "other" included), is answered exactly as bbPCFailure answers it.
func bbSQLSetupFailure(w http.ResponseWriter, err error) {
	var failure *blackbox.ThisPCError
	if errors.As(err, &failure) {
		stage := failure.Stage
		if stage == "" {
			switch failure.Reason {
			case "not-admin", "not-installed", "login-invalid", "login-save", "login-handover", "sample-wait":
				stage = failure.Reason
			case "invalid-config":
				stage = "config-invalid"
			}
		}
		if text, ok := blackbox.SQLStageWords(stage); ok {
			// Build the generic answer with the one shared function, then add the stage.
			rec := &bbCapture{header: http.Header{}, code: http.StatusOK}
			bbPCFailure(rec, err)
			var body bbFailure
			if json.Unmarshal(rec.body.Bytes(), &body) == nil {
				body.Stage = stage
				body.Next = text
				writeJSON(w, rec.code, body, 4096)
				return
			}
		}
	}
	bbPCFailure(w, err)
}
