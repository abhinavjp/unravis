package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/dbcheck"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/redisconn"
	"api-audit-explorer/internal/sqlaccess"
)

// "Check connection" for a saved database source (SQL Server, Redis, MongoDB): one read-only call that answers
// works or does not work, the plain reason from a closed list, and one next step. It is for the first Blackbox screen,
// so it needs no recorder and no this-PC install.
//
// SQL Server and MongoDB reuse the wizard's own handlers (testSQLConnection, accessSQLConnection, testConnection),
// so the saved password, the key keeper, the demo and every driver rule stay in one place; this file only calls them
// and turns their answers into dbcheck words. Redis is checked by dbcheck.CheckRedis, with typed details or with a saved connection (the saved-check route):
// PING and INFO server, nothing else, over a dial that refuses special addresses. The password of a Redis check is
// used for the call and dropped; it is never saved, logged or put in an answer.

const (
	checkKindSQL   = dbcheck.KindSQL
	checkKindRedis = dbcheck.KindRedis
	checkKindMongo = dbcheck.KindMongo
)

type checkRequest struct {
	Kind    string `json:"kind"`
	SavedID string `json:"savedId"`
	// SQL Server and MongoDB: true asks about the recorder installed on this PC (SQL: its own Windows login; MongoDB: its own saved read-only user). No saved
	// connection is involved, so SavedID stays empty.
	ThisPC bool `json:"thisPc"`
	// Redis only: where it is, and the sign-in typed for this one check.
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox/check-connection", bbExact("/api/blackbox/check-connection"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbCheckConnection(w, r) })),
		bbRoute("/api/blackbox/check-saved", bbExact("/api/blackbox/check-saved"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbCheckSaved(w, r) })),
	)
}

// checkBudget is dbcheck.Budget; a test shortens it.
var checkBudget = dbcheck.Budget

// noTestLimitKey marks a call made by the check endpoint on behalf of the wizard handlers: the check takes one place in
// the connection-test window itself, so the handlers it calls must not take another.
type noTestLimitKey struct{}

// testsAllow takes one place in the connection-test window unless an outer check already did.
func (h *handler) testsAllow(r *http.Request) bool {
	if r != nil && r.Context().Value(noTestLimitKey{}) != nil {
		return true
	}
	return h.tests.allow()
}

func (h *handler) bbCheckConnection(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	h.serveCheck(w, r, req)
}

// savedCheckRequest is the body of the password-free check (BBCK-8): a saved connection by its id, or this PC's recorder. It has no field
// for a host, a user or a password, and decodeJSON refuses a body with any other field, so a typed secret cannot reach the check this way.
type savedCheckRequest struct {
	Kind    string `json:"kind"`
	SavedID string `json:"savedId"`
	ThisPC  bool   `json:"thisPc"`
}

// bbCheckSaved runs the same check as bbCheckConnection for a connection that is already saved. The command line, the AI tools and Code
// Mode use it: it never takes a password, and a saved Redis password is read here, used for the one check and dropped.
func (h *handler) bbCheckSaved(w http.ResponseWriter, r *http.Request) {
	var req savedCheckRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	h.serveCheck(w, r, checkRequest{Kind: req.Kind, SavedID: req.SavedID, ThisPC: req.ThisPC})
}

func (h *handler) serveCheck(w http.ResponseWriter, r *http.Request, req checkRequest) {
	switch req.Kind {
	case checkKindSQL, checkKindRedis, checkKindMongo:
	default:
		writeError(w, http.StatusBadRequest, "Kind must be sql, redis or mongo.")
		return
	}
	if !h.tests.allow() {
		writeJSON(w, http.StatusTooManyRequests, dbcheck.Build(req.Kind, dbcheck.ReasonTooMany, ""), 4096)
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), checkBudget)
	defer cancel()
	ctx = context.WithValue(ctx, noTestLimitKey{}, true)
	res := runChecked(ctx, req.Kind, func(ctx context.Context) dbcheck.Result {
		switch req.Kind {
		case checkKindSQL:
			return h.checkSQL(ctx, r, req)
		case checkKindMongo:
			return h.checkMongo(ctx, r, req)
		}
		return h.checkRedis(ctx, req)
	})
	res.TookMs = time.Since(start).Milliseconds()
	// The log line carries the kind and the reason code only: no host, no user, no password.
	if res.OK {
		h.event(r, "blackbox_connection_check", "kind", res.Kind, "reason", res.ReasonCode, "ms", res.TookMs)
	} else {
		h.eventWarn(r, "blackbox_connection_check", "kind", res.Kind, "reason", res.ReasonCode, "ms", res.TookMs)
	}
	writeJSON(w, http.StatusOK, res, 4096)
}

// runChecked gives back fn's answer, or the timeout answer when the budget is spent first. A driver that ignores its
// context is left to finish on its own; the person is not kept waiting for it.
func runChecked(ctx context.Context, kind string, fn func(context.Context) dbcheck.Result) dbcheck.Result {
	done := make(chan dbcheck.Result, 1)
	go func() { done <- fn(ctx) }()
	select {
	case res := <-done:
		return res
	case <-ctx.Done():
		return dbcheck.Build(kind, dbcheck.ReasonTimeout, "")
	}
}

/* ------------------------------------------------------------ the wizard's handlers, called from here */

// callWizard runs one of the wizard's handlers with a JSON body and returns its status and body.
func callWizard(ctx context.Context, r *http.Request, fn func(http.ResponseWriter, *http.Request), body any) (int, []byte) {
	raw, err := json.Marshal(body)
	if err != nil {
		return http.StatusInternalServerError, nil
	}
	req := r.Clone(ctx)
	req.Body = io.NopCloser(bytes.NewReader(raw))
	req.ContentLength = int64(len(raw))
	req.Header = r.Header.Clone()
	req.Header.Set("Content-Type", "application/json")
	cw := &captureWriter{}
	fn(cw, req)
	if cw.status == 0 {
		cw.status = http.StatusOK
	}
	return cw.status, cw.buf.Bytes()
}

// wizardFailure is the part of a failed wizard answer this file reads: the fixed code. The text is never used.
type wizardFailure struct {
	Code string `json:"code"`
}

func isKeeperCode(code string) bool { return len(code) > 7 && code[:7] == "keeper-" }

func (h *handler) checkSQL(ctx context.Context, r *http.Request, req checkRequest) dbcheck.Result {
	if req.SavedID == "" {
		if req.ThisPC {
			return h.checkSQLThisPC(ctx)
		}
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonNotSetUp, "")
	}
	body := sqlRequest{SavedID: req.SavedID}
	status, raw := callWizard(ctx, r, h.testSQLConnection, body)
	if status != http.StatusOK {
		var f wizardFailure
		_ = json.Unmarshal(raw, &f)
		switch {
		case isKeeperCode(f.Code) || f.Code == "":
			if status == http.StatusBadRequest && f.Code == "" { // "Enter the server name": the saved entry has none
				return dbcheck.Build(checkKindSQL, dbcheck.ReasonNotSetUp, "")
			}
			return dbcheck.Build(checkKindSQL, dbcheck.FromStatus(status, f.Code), "")
		}
		return dbcheck.Build(checkKindSQL, dbcheck.FromSQLCode(f.Code), "")
	}
	var ok struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(raw, &ok)
	// The login connects. Now the permission probe the Blackbox setup already uses: can this login read what the
	// Blackbox reads, and no more? If the probe cannot run, the connection result stands.
	status, raw = callWizard(ctx, r, h.accessSQLConnection, body)
	if status == http.StatusOK {
		var rep sqlaccess.Report
		if json.Unmarshal(raw, &rep) == nil {
			if reason := dbcheck.FromSQLAccess(rep); reason != dbcheck.ReasonOK {
				return dbcheck.Build(checkKindSQL, reason, ok.Version)
			}
		}
	}
	return dbcheck.Build(checkKindSQL, dbcheck.ReasonOK, ok.Version)
}

// checkSQLThisPC checks the recorder's own Windows login the way the wizard's SQL step does: it asks the recorder for its sql-status
// (a fresh read, never a cached one) and turns that state into the same closed list of reasons. No SQL login or password is
// involved, and nothing is typed. A PC without a recorder, a SQL service or a way to ask is "not set up", never an error.
func (h *handler) checkSQLThisPC(ctx context.Context) dbcheck.Result {
	if h.demo {
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonOK, "")
	}
	if h.bb == nil || h.bb.deps.Store == nil || h.bb.deps.SQLStatus == nil {
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonNotSetUp, "")
	}
	entries, err := h.bb.deps.Store.List()
	if err != nil {
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonUnavailable, "")
	}
	found, scanErr := h.bb.scan()
	pc := h.bb.thisPCBlock(entries, found, scanErr)
	if !pc.SQLInstalled {
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonNotSetUp, "")
	}
	h.bb.fillSQL(blackbox.FreshSQLStatus(ctx), &pc)
	if !pc.SQLRunning {
		return dbcheck.Build(checkKindSQL, dbcheck.ReasonNotSetUp, "")
	}
	return dbcheck.Build(checkKindSQL, dbcheck.FromRecorderSQL(pc.SQLState, pc.SQLReason), "")
}

// checkMongoThisPC checks the recorder's own MongoDB the way the Blackbox status does: it asks the recorder for its mongo-status (a
// fresh read) and turns that state into the same closed list of reasons. Nothing is typed and no saved connection is needed. A PC
// without a recorder, without MongoDB or without a way to ask is "not set up", never an error.
func (h *handler) checkMongoThisPC(ctx context.Context) dbcheck.Result {
	if h.demo {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonOK, "")
	}
	if h.bb == nil || h.bb.deps.Store == nil || h.bb.deps.MongoStatus == nil {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonNotSetUp, "")
	}
	entries, err := h.bb.deps.Store.List()
	if err != nil {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonUnavailable, "")
	}
	found, scanErr := h.bb.scan()
	pc := h.bb.thisPCBlock(entries, found, scanErr)
	h.bb.fillMongo(blackbox.FreshMongoStatus(ctx), &pc)
	return dbcheck.Build(checkKindMongo, dbcheck.FromRecorderMongo(pc.MongoState), "")
}

func (h *handler) checkMongo(ctx context.Context, r *http.Request, req checkRequest) dbcheck.Result {
	if req.SavedID == "" {
		if req.ThisPC {
			return h.checkMongoThisPC(ctx)
		}
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonNotSetUp, "")
	}
	if h.history == nil {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonUnavailable, "")
	}
	items, err := h.history.List()
	if err != nil {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonUnavailable, "")
	}
	var input audit.ConnectionInput
	found := false
	for _, it := range items {
		if it.ID == req.SavedID {
			input = audit.ConnectionInput{URI: it.URI, Username: it.Username, AuthSource: it.AuthSource, TLSMode: it.TLSMode, CACertificate: it.CACertificate, SavedConnectionID: it.ID}
			found = true
			break
		}
	}
	if !found {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonNotSetUp, "")
	}
	status, raw := callWizard(ctx, r, h.testConnection, input)
	if status == http.StatusOK {
		return dbcheck.Build(checkKindMongo, dbcheck.ReasonOK, "")
	}
	var f wizardFailure
	_ = json.Unmarshal(raw, &f)
	if f.Code != "" && !isKeeperCode(f.Code) {
		return dbcheck.Build(checkKindMongo, dbcheck.FromMongoCode(f.Code), "")
	}
	return dbcheck.Build(checkKindMongo, dbcheck.FromStatus(status, f.Code), "")
}

func (h *handler) checkRedis(ctx context.Context, req checkRequest) dbcheck.Result {
	if req.SavedID != "" {
		// A saved connection: its host, port, user and sealed password come from the saved list, never from the request. The password is
		// held in the target for this one check and is not returned, logged or stored anywhere else.
		if h.redisConns == nil {
			return dbcheck.Build(checkKindRedis, dbcheck.ReasonUnavailable, "")
		}
		saved, err := h.redisConns.Resolve(req.SavedID)
		switch {
		case errors.Is(err, redisconn.ErrNotFound):
			return dbcheck.Build(checkKindRedis, dbcheck.ReasonNotSetUp, "")
		case errors.Is(err, keeper.ErrNotRunning), errors.Is(err, keeper.ErrImpostor):
			return dbcheck.Build(checkKindRedis, dbcheck.ReasonKeeperDown, "")
		case err != nil:
			return dbcheck.Build(checkKindRedis, dbcheck.ReasonUnavailable, "")
		}
		req.Host, req.Port, req.Username, req.Password = saved.Host, saved.Port, saved.Username, saved.Password
	}
	host, _, ok := normalizeProbeHost(req.Host)
	if !ok || req.Port < 1 || req.Port > 65535 {
		return dbcheck.Build(checkKindRedis, dbcheck.ReasonNotSetUp, "")
	}
	if h.demo {
		return dbcheck.Build(checkKindRedis, dbcheck.ReasonOK, "7.2.4")
	}
	return dbcheck.CheckRedis(ctx, dbcheck.RedisTarget{Host: host, Port: req.Port, Username: req.Username, Password: req.Password}, checkDial)
}

// checkDial opens the connection for a Redis check with the reachability probe's rules: a name is resolved first, any
// address the probe refuses (metadata services, link-local, unspecified) ends the check, and the address that passed is
// the address that is dialled. Loopback and private ranges are allowed: this PC's own Redis and a LAN server are the point.
func checkDial(ctx context.Context, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, dbcheck.ErrBlocked
	}
	name, literal, ok := normalizeProbeHost(host)
	if !ok {
		return nil, dbcheck.ErrBlocked
	}
	addrs := []netip.Addr{literal}
	if !literal.IsValid() {
		resolved, err := probeLookup(ctx, name)
		if err != nil || len(resolved) == 0 {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
		}
		addrs = resolved
	}
	for _, a := range addrs {
		if probeBlockedAddr(a) {
			return nil, dbcheck.ErrBlocked
		}
	}
	var last error
	for _, a := range addrs {
		conn, err := probeDial(ctx, net.JoinHostPort(a.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, last
}
