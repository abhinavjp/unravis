package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

const (
	bbMongoCredentialMaxBody = 2 << 10
	bbMongoKeeperFailText    = "The key keeper did not take the Mongo login. Nothing was saved."
	bbMongoNext              = "Check the Mongo details, then try again."
	bbMongoDemoHandoverID    = "demo"
	bbMongoTooLargeText      = "The request is too large for a Mongo login."
)

// bbMongoCredentialReq is the typed Mongo login. Address is host:port on this PC (never with a user name or password); AuthDB empty means
// admin. User and Password are dropped as soon as the keeper has them.
type bbMongoCredentialReq struct {
	Address    string `json:"address"`
	User       string `json:"user"`
	Password   string `json:"password"`
	AuthDB     string `json:"authDb"`
	AcceptWide bool   `json:"acceptWide"`
}

// readMongoCredential reads and checks the body before anything else is done with it. The answers never hold a value of it.
func readMongoCredential(w http.ResponseWriter, r *http.Request, req *bbMongoCredentialReq) bool {
	if r.ContentLength > bbMongoCredentialMaxBody {
		writeError(w, http.StatusRequestEntityTooLarge, bbMongoTooLargeText)
		return false
	}
	// Read one byte more than the cap, so a body of unknown length that is over it gets this route's own refusal.
	body, err := io.ReadAll(io.LimitReader(r.Body, bbMongoCredentialMaxBody+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Request body is invalid JSON.")
		return false
	}
	defer clear(body) // the body holds the password; the decoder's own copy dies with the request
	if len(body) > bbMongoCredentialMaxBody {
		writeError(w, http.StatusRequestEntityTooLarge, bbMongoTooLargeText)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if !decodeJSON(w, r, req) {
		return false
	}
	return checkMongoCredential(w, req)
}

// checkMongoCredential refuses a login that could not be stored, with the fixed sentence of the reason.
func checkMongoCredential(w http.ResponseWriter, req *bbMongoCredentialReq) bool {
	reason := ""
	host, _, addrErr := bbmongo.ParseAddress(req.Address)
	switch {
	case addrErr != nil:
		reason = "mongo-address-invalid"
	case !mongoThisPC(host): // before the password goes to the keeper or a prompt
		reason = "mongo-address-not-local"
	case !bbmongo.ValidUser(req.User):
		reason = "mongo-user-invalid"
	case !bbmongo.ValidPassword(req.Password):
		reason = "mongo-credential-invalid"
	case req.AuthDB != "" && !bbmongo.ValidAuthDB(req.AuthDB):
		reason = "mongo-credential-invalid"
	}
	if reason == "" {
		return true
	}
	writeMongoFailure(w, http.StatusBadRequest, reason)
	return false
}

// mongoThisPC is the helper's rule: the login is only ever sent to a Mongo on this PC.
func mongoThisPC(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Is4() && a.IsLoopback() // IPv4 only: the connection and the listener-owner check are too
}

// writeMongoFailure answers with the fixed sentence of one of the Mongo reasons, or the generic words for any other reason.
func writeMongoFailure(w http.ResponseWriter, status int, reason string) {
	if s, ok := blackbox.MongoReasonWords(reason); ok {
		writeJSON(w, status, bbFailure{Error: s, Reason: reason, What: s, Next: bbMongoNext}, 4096)
		return
	}
	what, next := blackbox.FailureWords("other")
	writeJSON(w, status, bbFailure{Error: what, Reason: "other", What: what, Next: next}, 4096)
}

// bbMongoPCFailure answers a failed helper call. The words come from fixed tables only: whatever message the helper printed is dropped.
func bbMongoPCFailure(w http.ResponseWriter, err error) {
	var te *blackbox.ThisPCError
	if !errors.As(err, &te) {
		writeMongoFailure(w, http.StatusInternalServerError, "other")
		return
	}
	if _, ok := blackbox.MongoReasonWords(te.Reason); ok {
		writeMongoFailure(w, http.StatusUnprocessableEntity, te.Reason)
		return
	}
	switch te.Reason {
	case blackbox.ReasonDeclined, blackbox.ReasonHelperChanged, blackbox.ReasonNoProgram, blackbox.ReasonInvalid, blackbox.ReasonNotInstall, string(blackbox.ReasonNoAdmin):
		what, next := blackbox.FailureWords(te.Reason)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: te.Reason, What: what, Next: next}, 4096)
		return
	}
	writeMongoFailure(w, http.StatusUnprocessableEntity, "other")
}

// bbMongoCredential saves a typed Mongo login for the recorder on this PC. The user and password go to the key keeper and nowhere else:
// the helper gets a one-time id and the keeper's pipe name, fetches them itself, tests them against the Mongo on this PC and seals them.
func (h *handler) bbMongoCredential(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	k := h.redisKeeperFor() // the one keeper of every typed secret; the kind says which it is
	if k == nil && !h.demo {
		s, _ := blackbox.MongoReasonWords(blackbox.ReasonMongoNeedsKeeper)
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: s, Reason: blackbox.ReasonMongoNeedsKeeper, What: s, Next: "Use the Unravis installer that sets up the key keeper."}, 4096)
		return
	}
	var req bbMongoCredentialReq
	if !readMongoCredential(w, r, &req) {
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
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	address, authDB, wide := req.Address, req.AuthDB, req.AcceptWide
	ho := keeper.SecretHandover{ID: bbMongoDemoHandoverID}
	if !h.demo {
		var err error
		// A request that is cancelled after the keeper stored the secret must still learn its id, or it cannot revoke it.
		hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), bbActionTimeout)
		ho, err = k.HandoverSecret(hctx, "mongo", req.User, req.Password)
		hcancel()
		req = bbMongoCredentialReq{} // the helper runs long; it does not need these strings
		if err != nil {
			if !writeKeeperError(w, err) {
				writeJSON(w, http.StatusBadGateway, bbFailure{Error: bbMongoKeeperFailText, Reason: "keeper-failed", What: bbMongoKeeperFailText}, 4096)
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
	req = bbMongoCredentialReq{}
	n, err := pc.SetMongoCredentials(ctx, ho.ID, ho.Pipe, address, authDB, wide)
	if err != nil {
		bbMongoPCFailure(w, err)
		return
	}
	h.event(r, "blackbox_mongo_credential_saved", "hasUser", true, "acceptWide", wide)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "databases": n}, 1024)
}

// bbMongoClearCredential deletes the saved Mongo login on this PC (one prompt).
func (h *handler) bbMongoClearCredential(w http.ResponseWriter, r *http.Request) {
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
	if err := pc.ClearMongoCredentials(ctx); err != nil {
		bbMongoPCFailure(w, err)
		return
	}
	h.event(r, "blackbox_mongo_credential_cleared")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true}, 1024)
}
