package mcpsrv

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/mcpaudit"
)

// maxEnrollBody bounds the two routes below. A real body is under 1 KiB (an exe path is the longest field).
const maxEnrollBody = 8 << 10

var errBodyTooLarge = errors.New("mcpsrv: request body too large")

// claimReq is the body of POST /mcp/v1/enroll/claim.
type claimReq struct {
	Profile    string `json:"profile"`
	ClaimNonce string `json:"claimNonce"`
}

// EnrollRoutes registers the two routes of spec 03 section 3.3 that need no credential: enroll and enroll/claim. Handler adds the rest of
// the /mcp/v1/ mux (hello, call, cancel) and every other path stays a 404 there. Nothing is logged here: a request carries a nonce,
// and a claim answer carries the secret.
func (g *Grants) EnrollRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /mcp/v1/enroll", g.serveEnroll)
	mux.HandleFunc("POST /mcp/v1/enroll/claim", g.serveClaim)
}

// Handler is the whole backend endpoint of MCP on the ag pipe (spec 03 D6): hello, enroll, enroll/claim, call and cancel, and nothing
// else. Any other path, and any method the route does not take, is refused; there is no route to the dashboard's own API here, no
// generic proxy and no dashboard token on the wire. A request that carries an Origin header came from a page in a browser and is
// never a host: it is refused before anything is read.
func Handler(d Deps) (http.Handler, error) {
	disp, err := NewDispatcher(d)
	if err != nil {
		return nil, err
	}
	return disp.Handler(), nil
}

// Handler is the HTTP handler of the dispatcher's routes. The app builds the dispatcher itself when something else (the code-mode
// broker, through AdmitCodeCall) must share its budgets.
func (s *Dispatcher) Handler() http.Handler {
	disp, d := s, s.d
	mux := http.NewServeMux()
	d.Grants.EnrollRoutes(mux)
	mux.HandleFunc("GET /mcp/v1/hello", disp.serveHello)
	mux.HandleFunc("POST /mcp/v1/call", disp.serveCall)
	mux.HandleFunc("POST /mcp/v1/cancel", disp.serveCancel)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Dispatcher) serveHello(w http.ResponseWriter, _ *http.Request) {
	i := s.d.Info()
	writeJSON(w, http.StatusOK, map[string]any{"v": 1, "pid": i.PID, "gen": i.Gen, "appVersion": i.AppVersion})
}

func (s *Dispatcher) serveCall(w http.ResponseWriter, r *http.Request) {
	// Authenticated before the body is read, so a caller with no credential costs a digest compare and nothing more.
	pr, err := s.d.Grants.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		st, a := fromAuthError(err)
		writeJSON(w, st, a)
		return
	}
	body, ok := readRaw(w, r, MaxRequestBytes)
	if !ok {
		return
	}
	st, a := s.CallAs(r.Context(), pr, body)
	writeJSON(w, st, a)
}

func (s *Dispatcher) serveCancel(w http.ResponseWriter, r *http.Request) {
	pr, err := s.d.Grants.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		st, a := fromAuthError(err)
		writeJSON(w, st, a)
		return
	}
	body, ok := readRaw(w, r, 4096)
	if !ok {
		return
	}
	st, a := s.Cancel(pr, body)
	writeJSON(w, st, a)
}

// readRaw reads at most max bytes of the body. Over the limit is a 413 with fixed text.
func readRaw(w http.ResponseWriter, r *http.Request, max int64) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err == nil {
		return b, true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErr(w, errBodyTooLarge)
	} else {
		writeErr(w, ErrBadRequest)
	}
	return nil, false
}

func (g *Grants) serveEnroll(w http.ResponseWriter, r *http.Request) {
	if !g.enrollAllowed(w, r) {
		return
	}
	var req EnrollReq
	if !readBody(w, r, &req) {
		return
	}
	resp, err := g.Enroll(r.Context(), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (g *Grants) serveClaim(w http.ResponseWriter, r *http.Request) {
	// The source pays first, before the body is read. The shared bucket is paid after, and not at all for a claim that is proven to come from
	// the host that enrolled the pending profile (SWP-1125-3): a process that spawns children to get a fresh source each time drains the
	// shared bucket with guesses, and the real host's waiting claim must not be starved by it.
	if !g.enroll.allowSource(r) {
		writeErr(w, ErrEnrollRate)
		return
	}
	var req claimReq
	if err := decodeBody(w, r, &req); err != nil {
		if !g.enroll.allowGlobal() {
			err = ErrEnrollRate
		}
		writeErr(w, err)
		return
	}
	if !g.provenPendingClaim(r.Context(), req) && !g.enroll.allowGlobal() {
		writeErr(w, ErrEnrollRate)
		return
	}
	secret, rev, err := g.Claim(r.Context(), req.Profile, req.ClaimNonce)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Secret string `json:"secret"`
		Rev    int    `json:"profileRev"`
	}{secret, rev})
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := decodeBody(w, r, v); err != nil {
		writeErr(w, err)
		return false
	}
	return true
}

// decodeBody reads one JSON object of at most maxEnrollBody bytes into v and returns the error to answer with (nil when it is fine).
func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEnrollBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return errBodyTooLarge
		}
		return ErrBadRequest
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) { // trailing data
		return ErrBadRequest
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr answers with a fixed code and text per error: never the request's own text, a path or a driver message.
func writeErr(w http.ResponseWriter, err error) {
	status, code, msg := http.StatusInternalServerError, "internal", "The request could not be processed."
	switch {
	case errors.Is(err, ErrBadRequest):
		status, code, msg = http.StatusBadRequest, "invalid_arguments", "The request is not valid."
	case errors.Is(err, errBodyTooLarge):
		status, code, msg = http.StatusRequestEntityTooLarge, "invalid_arguments", "The request is too large."
	case errors.Is(err, ErrTooManyProfiles):
		status, code, msg = http.StatusTooManyRequests, "query_budget_exceeded", "Too many hosts are registered in Unravis."
	case errors.Is(err, ErrTooManyPending):
		status, code, msg = http.StatusTooManyRequests, "query_budget_exceeded", "Too many hosts are waiting for approval in Unravis. Open Unravis > AI access and approve or remove the ones you do not recognise, then try again."
	case errors.Is(err, ErrEnrollRate):
		status, code, msg = http.StatusTooManyRequests, mcp.WireBudgetExceeded, "This host is asking to connect too often, so Unravis paused it for a moment. Wait a minute, then try again. If it keeps happening, open Unravis > AI access to see which host it is."
	case errors.Is(err, ErrClaimPending):
		status, code, msg = http.StatusConflict, CodePermissionRequired, denied(ReasonPending).Message
	case errors.Is(err, ErrClaimGone):
		status, code, msg = http.StatusGone, CodePermissionRequired, "There is no credential to claim for this host."
	case errors.Is(err, ErrWrongNonce):
		status, code, msg = http.StatusForbidden, CodePermissionRequired, "This host cannot claim that credential."
	case errors.Is(err, mcpaudit.ErrNotFound):
		status, code, msg = http.StatusNotFound, CodePermissionRequired, "No such host."
	}
	writeJSON(w, status, map[string]any{"ok": false, "error": map[string]any{"code": code, "message": msg}})
}
