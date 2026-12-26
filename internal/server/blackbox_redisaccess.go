package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/redisconn"
)

// secretHandover is the keeper side of "save this Redis password": the keeper keeps the typed user and password in memory under a
// one-time id, the elevated helper fetches them over the keeper's pipe, and RevokeSecretHandover forgets what is left. *keeper.Client is
// the real one; tests give a fake that records what it was handed.
type secretHandover interface {
	HandoverSecret(ctx context.Context, kind, user, password string) (keeper.SecretHandover, error)
	HandoverRedisSecret(ctx context.Context, address, user, password string) (keeper.SecretHandover, error)
	HandoverMongoSecret(ctx context.Context, address, user, password string, settings keeper.MongoHandoverSettings) (keeper.SecretHandover, error)
	RevokeSecretHandover(ctx context.Context, id string) error
}

const (
	bbRedisCredentialMaxBody = 2 << 10
	bbRedisNeedsKeeperText   = "Saving a Redis password needs the Unravis Key Keeper service, which is not set up on this machine. Nothing was saved."
	bbRedisKeeperFailText    = "The key keeper did not take the password. Nothing was saved."
	bbRedisNext              = "Check the Redis details, then try again."
	bbRedisDemoHandoverID    = "demo"
)

// bbRedisCredentialReq is the typed Redis credential. User is optional (empty: the default user). It is dropped as soon as the keeper has it.
type bbRedisCredentialReq struct {
	SavedID  string `json:"savedId"`
	User     string `json:"user"`
	Password string `json:"password"`
	// TLSMode is off, system, custom or insecure (empty: send no setting, so one saved before stays). CACertificatePath is the absolute path
	// of a CA file on this PC and comes only with custom; the helper reads the file itself, so the certificate text never passes through
	// this route. ServerName is the name on Redis's certificate (required with system and custom; for another server it defaults to its host).
	TLSMode           string `json:"tlsMode"`
	CACertificatePath string `json:"caCertificatePath"`
	ServerName        string `json:"serverName"`
	// Address is host:port of a Redis on another server, empty for this PC's. With a saved id the address is the saved
	// record's and may not be sent. AcceptRemote is the person's yes to the security warning for that server.
	Address      string `json:"address"`
	AcceptRemote bool   `json:"acceptRemote"`
	savedPort    int
	thisPC       bool // this PC's Redis was named on purpose: a local address, or a saved connection of this PC
}

// tls is the setting handed to the helper. A saved Redis connection carries no encryption setting (its record has host, port, user and
// password only), so a saved id gives the empty setting: the helper sends no flag and the setting already saved stays.
func (r *bbRedisCredentialReq) tls() blackbox.RedisTLS {
	return blackbox.RedisTLS{Mode: r.TLSMode, CAFile: r.CACertificatePath, ServerName: r.ServerName, Address: r.Address, AcceptRemote: r.AcceptRemote}
}

// redisTLSReason is the fixed reason a typed encryption setting is refused, or "" when the helper would take it.
func redisTLSReason(tl blackbox.RedisTLS) string {
	switch {
	case !bbredis.ValidTLSMode(tl.Mode):
		return "redis-tls-mode"
	case tl.Mode == bbredis.TLSModeCustom && !blackbox.MongoCAPathOK(tl.CAFile):
		return "redis-ca-file"
	case !blackbox.RedisTLSValid(tl):
		return "redis-tls-mode"
	}
	return ""
}

// redisThisPC is the shared "this PC" rule (bbmongo.ThisMachineHost). A variable so tests can fake it.
var redisThisPC = bbmongo.ThisMachineHost

// redisHostIsThisPC says whether a saved Redis host is this PC: localhost or a loopback address, or this PC's own name, FQDN or own
// address. The host is kept as given; the recorder's own dial is always 127.0.0.1 (bbredis).
func redisHostIsThisPC(host string) bool {
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if a, err := netip.ParseAddr(host); err == nil && a.IsLoopback() {
		return true
	}
	return redisThisPC(host)
}

// redisKeeperFor is the keeper that takes the typed secret, or nil when this PC has none (the per-user layout).
func (h *handler) redisKeeperFor() secretHandover {
	if h.redisKeeper != nil {
		return h.redisKeeper
	}
	if h.keeper != nil && h.keeper.Client != nil {
		return h.keeper.Client
	}
	return nil
}

// readRedisCredential reads and checks the body before anything else is done with it. The answers never hold the value.
func (h *handler) readRedisCredential(w http.ResponseWriter, r *http.Request, req *bbRedisCredentialReq) bool {
	if r.ContentLength > bbRedisCredentialMaxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "The request is too large for a Redis password.")
		return false
	}
	// Read one byte more than the cap, so a body of unknown length that is over it gets this route's own refusal.
	body, err := io.ReadAll(io.LimitReader(r.Body, bbRedisCredentialMaxBody+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Request body is invalid JSON.")
		return false
	}
	defer clear(body) // the body holds the password; the decoder's own copy dies with the request
	if len(body) > bbRedisCredentialMaxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "The request is too large for a Redis password.")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if !decodeJSON(w, r, req) {
		return false
	}
	if req.SavedID != "" {
		if req.Address != "" {
			writeRedisFailure(w, http.StatusBadRequest, "redis-address-invalid") // a saved password goes to its own saved address only
			return false
		}
		// Only another server takes an encryption choice with a saved id, and that comes with the accepted warning.
		if !req.AcceptRemote && (req.TLSMode != "" || req.CACertificatePath != "" || req.ServerName != "") {
			writeRedisFailure(w, http.StatusBadRequest, "redis-tls-mode")
			return false
		}
		if req.User != "" || req.Password != "" {
			writeError(w, http.StatusBadRequest, "Choose a saved Redis connection or enter its sign-in.")
			return false
		}
		if h.redisConns == nil {
			writeError(w, http.StatusServiceUnavailable, redisUnavailable)
			return false
		}
		saved, err := h.redisConns.Resolve(req.SavedID)
		if err != nil {
			if errors.Is(err, redisconn.ErrNotFound) {
				writeError(w, http.StatusNotFound, "Saved connection was not found.")
			} else if !writeKeeperError(w, err) {
				writeError(w, http.StatusServiceUnavailable, redisUnavailable)
			}
			return false
		}
		if redisHostIsThisPC(saved.Host) {
			if req.TLSMode != "" || req.CACertificatePath != "" || req.ServerName != "" || req.AcceptRemote {
				writeRedisFailure(w, http.StatusBadRequest, "redis-tls-mode") // a saved id of this PC comes alone
				return false
			}
			req.savedPort, req.thisPC = saved.Port, true
		} else {
			req.Address = net.JoinHostPort(strings.Trim(saved.Host, "[]"), strconv.Itoa(saved.Port))
		}
		req.User, req.Password = saved.Username, saved.Password
	}
	if req.Address != "" {
		if !req.remoteTarget(w) {
			return false
		}
	} else if req.AcceptRemote {
		writeRedisFailure(w, http.StatusBadRequest, "redis-address-invalid")
		return false
	}
	if reason := redisTLSReason(req.tls()); reason != "" {
		writeRedisFailure(w, http.StatusBadRequest, reason) // before the password goes to the keeper or a prompt
		return false
	}
	if req.User != "" && !bbredis.ValidUser(req.User) {
		writeRedisFailure(w, http.StatusBadRequest, "redis-user-invalid")
		return false
	}
	if !bbredis.ValidPassword(req.Password) {
		writeRedisFailure(w, http.StatusBadRequest, "redis-password-invalid")
		return false
	}
	return true
}

// remoteTarget checks and completes a request for a Redis on another server: the canonical address, the person's yes to
// the warning, an encryption choice (off only when chosen), and the server name, which defaults to the host.
func (r *bbRedisCredentialReq) remoteTarget(w http.ResponseWriter) bool {
	host, port, err := bbmongo.ParseAddress(r.Address)
	if err == nil && !strings.Contains(r.Address, "://") && redisHostIsThisPC(host) {
		// The helper's rule: this machine's own name or address is this PC's Redis, read on 127.0.0.1 on the recorder's port.
		r.Address, r.AcceptRemote, r.savedPort, r.thisPC = "", false, port, true
		if (r.TLSMode == bbredis.TLSModeSystem || r.TLSMode == bbredis.TLSModeCustom) && r.ServerName == "" {
			r.ServerName = strings.ToLower(host)
		}
		return true
	}
	if err != nil || !bbredis.ValidRemoteHost(host) || strings.Contains(r.Address, "://") {
		writeRedisFailure(w, http.StatusBadRequest, "redis-address-invalid")
		return false
	}
	r.Address = bbmongo.Address(host, port)
	if !r.AcceptRemote {
		writeRedisFailure(w, http.StatusConflict, "redis-remote-warning")
		return false
	}
	if r.TLSMode == "" {
		writeRedisFailure(w, http.StatusBadRequest, "redis-remote-encryption-needed")
		return false
	}
	if (r.TLSMode == bbredis.TLSModeSystem || r.TLSMode == bbredis.TLSModeCustom) && r.ServerName == "" {
		r.ServerName = strings.ToLower(host)
	}
	return true
}

// writeRedisFailure answers with the fixed sentence of one of the Redis reasons, or the generic words for any other reason.
func writeRedisFailure(w http.ResponseWriter, status int, reason string) {
	if s, ok := blackbox.RedisReasonWords(reason); ok {
		writeJSON(w, status, bbFailure{Error: s, Reason: reason, What: s, Next: bbRedisNext}, 4096)
		return
	}
	what, next := blackbox.FailureWords("other")
	writeJSON(w, status, bbFailure{Error: what, Reason: "other", What: what, Next: next}, 4096)
}

// bbRedisPCFailure answers a failed helper call. The words come from fixed tables only: whatever message the helper printed is dropped.
func bbRedisPCFailure(w http.ResponseWriter, err error) {
	var te *blackbox.ThisPCError
	if !errors.As(err, &te) {
		writeRedisFailure(w, http.StatusInternalServerError, "other")
		return
	}
	if _, ok := blackbox.RedisReasonWords(te.Reason); ok {
		writeRedisFailure(w, http.StatusUnprocessableEntity, te.Reason)
		return
	}
	switch te.Reason {
	case blackbox.ReasonDeclined, blackbox.ReasonHelperChanged, blackbox.ReasonNoProgram, blackbox.ReasonInvalid, blackbox.ReasonNotInstall, blackbox.ReasonHandoverFailed, string(blackbox.ReasonNoAdmin):
		what, next := blackbox.FailureWords(te.Reason)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: te.Reason, What: what, Next: next}, 4096)
		return
	}
	writeRedisFailure(w, http.StatusUnprocessableEntity, "other")
}

// bbRedisCredential saves a typed Redis user and password for the recorder on this PC. The password goes to the key keeper and nowhere
// else: the helper gets a one-time id and the keeper's pipe name, fetches the credential itself, tests it against Redis and seals it.
func (h *handler) bbRedisCredential(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	k := h.redisKeeperFor()
	viaPipe := k == nil && !h.demo // no keeper: the login goes to the helper over a one-time private pipe (BL-998)
	var req bbRedisCredentialReq
	if !h.readRedisCredential(w, r, &req) {
		return
	}
	if !h.tests.allow() {
		writeError(w, http.StatusTooManyRequests, "Too many connection tests in the last minute. Wait a minute, then try again.")
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	if req.savedPort != 0 && req.Address == "" && !h.demo {
		found, err := h.bb.scan()
		if err != nil || found == nil || found.Settings == nil || found.Settings.RedisPort() != req.savedPort {
			writeError(w, http.StatusConflict, "The recorder uses a different Redis port. Save the port first and try again.")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	thisPCPort := 0
	if req.Address == "" && !h.demo {
		if port, remote := h.bb.redisRemoteRead(ctx); remote {
			// BL-1205: the recorder reads another server. A bare password (no address, no Encryption choice, as the small pop-up sends it)
			// may be that server's, so it is not handed on. The whole form always sends the Encryption choice of the server it names.
			if !req.thisPC && req.TLSMode == "" {
				writeRedisFailure(w, http.StatusConflict, "redis-saved-remote")
				return
			}
			thisPCPort = port
		}
	}
	// Both routes (keeper and private pipe) show the Windows prompt, so both are marked (BL-1049).
	ctx = h.bb.beginRestart(ctx, restartHandover)
	defer h.bb.restart.End()
	hasUser := req.User != ""
	tl := req.tls() // the keeper hand-over below blanks req; a mode, a path and a name are not secrets
	tl.ThisPCPort = thisPCPort
	ho := keeper.SecretHandover{ID: bbRedisDemoHandoverID}
	if !h.demo && !viaPipe {
		var err error
		// A request that is cancelled after the keeper stored the secret must still learn its id, or it cannot revoke it.
		hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), bbActionTimeout)
		if req.Address != "" {
			ho, err = k.HandoverRedisSecret(hctx, req.Address, req.User, req.Password)
		} else {
			ho, err = k.HandoverSecret(hctx, "redis", req.User, req.Password)
		}
		hcancel()
		req = bbRedisCredentialReq{} // the helper runs long; it does not need these strings
		if err != nil {
			if !writeKeeperError(w, err) {
				writeJSON(w, http.StatusBadGateway, bbFailure{Error: bbRedisKeeperFailText, Reason: "keeper-failed", What: bbRedisKeeperFailText}, 4096)
			}
			return
		}
		// Whatever the helper did not take is forgotten by the keeper when this ends, however it ends.
		defer func() {
			rctx, rcancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer rcancel()
			_ = k.RevokeSecretHandover(rctx, ho.ID)
		}()
	}
	var err error
	if viaPipe {
		var delivered bool
		delivered, err = pc.SetRedisPasswordPipe(ctx, req.User, req.Password, tl)
		h.event(r, "blackbox_login_handover", "kind", blackbox.HandoverRedis, "via", "private-pipe", "delivered", delivered, "outcome", bbHandoverOutcome(err))
		req = bbRedisCredentialReq{}
	} else {
		req = bbRedisCredentialReq{}
		err = pc.SetRedisPassword(ctx, ho.ID, ho.Pipe, tl)
	}
	if err != nil {
		bbRedisPCFailure(w, err)
		return
	}
	h.event(r, "blackbox_redis_credential_saved", "hasUser", hasUser, "tlsMode", tl.Mode)
	response := map[string]any{"ok": true}
	if tl.Address != "" {
		// The helper wrote the administrator history line; the answer carries the warning for the screen to show.
		response["remoteAddress"] = tl.Address
		response["warning"] = blackbox.RedisRemoteWarning(tl.Mode)
	} else if tl.Mode == bbredis.TLSModeInsecure && !h.demo {
		// The skip is used for this PC's Redis (the dial is 127.0.0.1).
		recorded := h.auditLocalCertSkip(r, pc, "redis", "127.0.0.1", "insecure")
		response["auditRecorded"] = recorded
		if !recorded {
			response["auditWarning"] = blackbox.LocalCertSkipAuditWarning
		}
	}
	writeJSON(w, http.StatusOK, response, 1024)
}

// redisRemoteRead says whether the recorder on this PC reads a Redis on another server now, and the port its settings give for this PC's.
func (b *blackboxHub) redisRemoteRead(ctx context.Context) (thisPCPort int, remote bool) {
	if b.deps.RedisStatus == nil {
		return 0, false
	}
	found, err := b.scan()
	if err != nil || found == nil {
		return 0, false
	}
	pc := bbThisPC{Available: true, Installed: found.Installed}
	b.fillRedis(blackbox.FreshRedisStatus(ctx), &pc)
	if pc.RedisRemoteAddress == "" {
		return 0, false
	}
	if found.Settings != nil {
		thisPCPort = found.Settings.RedisPort()
	}
	return thisPCPort, true
}

// bbRedisClearCredential deletes the saved Redis password on this PC (one prompt).
func (h *handler) bbRedisClearCredential(w http.ResponseWriter, r *http.Request) {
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
	if err := pc.ClearRedisPassword(ctx); err != nil {
		bbRedisPCFailure(w, err)
		return
	}
	h.event(r, "blackbox_redis_credential_cleared")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true}, 1024)
}
