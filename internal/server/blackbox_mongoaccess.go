package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/history"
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
// admin. User and Password are dropped as soon as the keeper has them. SavedID names a saved connection instead: it comes alone (no
// address, user, password or login database), and the address and user are read from the saved record.
type bbMongoCredentialReq struct {
	SavedID    string `json:"savedId"`
	Address    string `json:"address"`
	User       string `json:"user"`
	Password   string `json:"password"`
	AuthDB     string `json:"authDb"`
	AcceptWide bool   `json:"acceptWide"`
	// TLSMode is off (also when empty), system, custom or insecure. CACertificatePath is the absolute path of a CA file on this PC and
	// comes only with custom; the helper reads the file itself, so the certificate text never passes through this route.
	TLSMode           string `json:"tlsMode"`
	CACertificatePath string `json:"caCertificatePath"`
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
	if req.SavedID != "" {
		// A saved id never rides with typed values: the saved record is the whole of what is used.
		if req.Address != "" || req.User != "" || req.Password != "" || req.AuthDB != "" || req.TLSMode != "" || req.CACertificatePath != "" {
			writeMongoFailure(w, http.StatusBadRequest, "mongo-credential-invalid")
			return false
		}
		return true
	}
	reason := mongoAddressReason(req.Address) // before the password goes to the keeper or a prompt
	switch {
	case reason != "":
	case !bbmongo.ValidTLSMode(req.TLSMode) || (req.CACertificatePath != "" && req.TLSMode != bbmongo.TLSModeCustom):
		reason = "mongo-tls-mode"
	case req.TLSMode == bbmongo.TLSModeCustom && !blackbox.MongoCAPathOK(req.CACertificatePath):
		reason = "mongo-ca-file"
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

// mongoThisPC is the helper's rule (bbmongo.ThisMachineHost): the login is only ever sent to a Mongo on this machine. A variable so tests can fake it.
var mongoThisPC = bbmongo.ThisMachineHost

// mongoAddressReason is the fixed reason an address is refused, or "" when it is a Mongo on this machine.
func mongoAddressReason(address string) string {
	host, _, err := bbmongo.ParseAddress(address)
	switch {
	case err != nil:
		return "mongo-address-invalid"
	case !mongoThisPC(host):
		return "mongo-address-not-local"
	}
	return ""
}

// mongoSavedTLS maps a saved connection's encryption setting (” | 'uri' | 'system' | 'custom' | 'insecure' | 'off') to the Blackbox's
// modes. ” and 'uri' follow the URI's tls (or ssl) option and are system when it names none. A saved CA certificate cannot be handed
// over yet (the key keeper's hand-over carries no CA text, and the route never carries certificate text), so 'custom' is refused with
// the CA file reason, before anything is handed over; the owner types the connection with the CA file path instead.
func mongoSavedTLS(mode, uri string) (blackbox.MongoTLS, string) {
	switch mode {
	case "off":
		return blackbox.MongoTLS{Mode: bbmongo.TLSModeOff}, ""
	case "system":
		return blackbox.MongoTLS{Mode: bbmongo.TLSModeSystem}, ""
	case "insecure":
		return blackbox.MongoTLS{Mode: bbmongo.TLSModeInsecure}, ""
	case "custom":
		return blackbox.MongoTLS{}, "mongo-ca-file"
	case "", "uri":
		on := false
		if i := strings.IndexByte(uri, '?'); i >= 0 {
			q := uri[i+1:]
			if j := strings.IndexByte(q, '#'); j >= 0 {
				q = q[:j]
			}
			for _, kv := range strings.Split(q, "&") {
				k, v, _ := strings.Cut(kv, "=")
				lk := strings.ToLower(k)
				if ((lk == "tls" || lk == "ssl") && strings.EqualFold(v, "true")) || (strings.HasPrefix(lk, "tls") && lk != "tls") {
					on = true // any tls option (tlsInsecure, tlsCAFile, ...) means TLS is wanted: it is never loosened to plain
				}
			}
		}
		if on { // the URI default (no tls option) is a plain connection, as the app's own connector treats it
			return blackbox.MongoTLS{Mode: bbmongo.TLSModeSystem}, ""
		}
		return blackbox.MongoTLS{Mode: bbmongo.TLSModeOff}, ""
	}
	return blackbox.MongoTLS{}, "mongo-tls-mode"
}

// bbMongoSavedStore is the saved Mongo list: the keeper's in the keeper layout, the per-user history otherwise.
type bbMongoSavedStore interface {
	Describe(id string) (history.Recent, error)
	Resolve(in audit.ConnectionInput) (audit.ConnectionInput, error)
}

// bbMongoSavedHolder is a saved list whose passwords stay in the keeper: it has the keeper keep the saved login for the helper.
type bbMongoSavedHolder interface {
	HandoverSaved(ctx context.Context, id string) (keeper.SecretHandover, error)
}

// mongoSavedAddress turns a saved URI into the one host:port it names, or the reason it is refused. It refuses mongodb+srv://, a seed
// list of more than one host, and any host that is not this PC, so a local first host cannot hide a remote second one.
func mongoSavedAddress(uri string) (string, string) {
	rest := strings.TrimSpace(uri)
	lower := strings.ToLower(rest)
	switch {
	case strings.HasPrefix(lower, "mongodb+srv://"):
		return "", "mongo-address-invalid"
	case strings.HasPrefix(lower, "mongodb://"):
		rest = rest[len("mongodb://"):]
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	if rest == "" || strings.Contains(rest, ",") {
		return "", "mongo-address-invalid"
	}
	if strings.LastIndex(rest, ":") <= strings.LastIndex(rest, "]") { // no port named: Mongo's own
		rest += ":27017"
	}
	host, _, err := bbmongo.ParseAddress(rest)
	if err != nil {
		return "", "mongo-address-invalid"
	}
	if !mongoThisPC(host) {
		return "", "mongo-address-not-local"
	}
	return rest, ""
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
	case blackbox.ReasonDeclined, blackbox.ReasonHelperChanged, blackbox.ReasonNoProgram, blackbox.ReasonInvalid, blackbox.ReasonNotInstall, blackbox.ReasonHandoverFailed, string(blackbox.ReasonNoAdmin):
		what, next := blackbox.FailureWords(te.Reason)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: te.Reason, What: what, Next: next}, 4096)
		return
	}
	writeMongoFailure(w, http.StatusUnprocessableEntity, "other")
}

// bbHandoverOutcome is the one word of the audit line of a private-pipe hand-over: saved, the helper's or Unravis's fixed reason, or other.
// It never holds a value of the login.
func bbHandoverOutcome(err error) string {
	if err == nil {
		return "saved"
	}
	var te *blackbox.ThisPCError
	if errors.As(err, &te) && te.Reason != "" {
		return te.Reason
	}
	return "other"
}

// bbMongoCredential saves a typed Mongo login for the recorder on this PC. The user and password go to the key keeper and nowhere else:
// the helper gets a one-time id and the keeper's pipe name, fetches them itself, tests them against the Mongo on this PC and seals them.
// With no key keeper, the login goes to the helper over a one-time private pipe Unravis serves (blackbox.SetMongoCredentialsPipe) and
// nowhere else.
func (h *handler) bbMongoCredential(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	k := h.redisKeeperFor()        // the one keeper of every typed secret; the kind says which it is
	viaPipe := k == nil && !h.demo // no keeper: the login goes to the helper over a one-time private pipe (BL-998)
	var req bbMongoCredentialReq
	if !readMongoCredential(w, r, &req) {
		return
	}
	var saved *bbMongoSaved
	if req.SavedID != "" {
		// Everything that can be refused is refused here, before the keeper or the helper is reached.
		if saved = h.bbMongoResolveSaved(w, req.SavedID); saved == nil {
			return
		}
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
	// Both routes (keeper and private pipe) show the Windows prompt, so both are marked (BL-1049).
	ctx = h.bb.beginRestart(ctx, restartHandover)
	defer h.bb.restart.End()
	tl := blackbox.MongoTLS{Mode: req.TLSMode, CAFile: req.CACertificatePath}
	user, password := req.User, req.Password
	if saved != nil {
		address, authDB, user, password = saved.address, saved.authDB, saved.user, saved.password
		saved.password = ""
		tl = saved.tls
	}
	// The user and login database are kept for this app's own record (never the password); the strings below are blanked before the helper runs.
	recUser, recAuthDB := user, authDB
	if recAuthDB == "" {
		recAuthDB = "admin"
	}
	ho := keeper.SecretHandover{ID: bbMongoDemoHandoverID}
	if !h.demo && !viaPipe {
		var err error
		// A request that is cancelled after the keeper stored the secret must still learn its id, or it cannot revoke it.
		hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), bbActionTimeout)
		if saved != nil && saved.holder != nil {
			ho, err = saved.holder.HandoverSaved(hctx, req.SavedID) // the password never leaves the keeper
		} else {
			ho, err = k.HandoverSecret(hctx, "mongo", user, password)
		}
		hcancel()
		user, password = "", ""
		req = bbMongoCredentialReq{SavedID: req.SavedID} // the helper runs long; it does not need these strings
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
	var n int
	var err error
	if viaPipe {
		var delivered bool
		n, delivered, err = pc.SetMongoCredentialsPipe(ctx, user, password, address, authDB, wide, tl)
		h.event(r, "blackbox_login_handover", "kind", blackbox.HandoverMongo, "via", "private-pipe", "delivered", delivered, "outcome", bbHandoverOutcome(err))
		user, password = "", ""
		req = bbMongoCredentialReq{}
	} else {
		user, password = "", ""
		req = bbMongoCredentialReq{}
		n, err = pc.SetMongoCredentials(ctx, ho.ID, ho.Pipe, address, authDB, wide, tl)
	}
	if err != nil {
		bbMongoPCFailure(w, err)
		return
	}
	if !h.demo && h.bb.setup != nil {
		// The recorder's own saved-at time is read back so the record can be matched to this very login later.
		_ = h.bb.setup.saveMongo(recUser, recAuthDB, h.bb.mongoCredentialSavedAt(blackbox.FreshMongoStatus(r.Context())))
	}
	h.event(r, "blackbox_mongo_credential_saved", "hasUser", true, "acceptWide", wide, "tlsMode", tl.Mode)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "databases": n}, 1024)
}

// bbMongoSavedStore is the handler's saved Mongo list (nil when none is wired).
func (h *handler) bbMongoSavedStore() bbMongoSavedStore {
	if h.mongoSaved != nil {
		return h.mongoSaved
	}
	if s, ok := h.history.(bbMongoSavedStore); ok { // the keeper's list answers Describe itself
		return s
	}
	if h.history == nil {
		return nil
	}
	return describeByList{h.history}
}

// describeByList gives the per-user list (no keeper) a Describe: the public fields of one record, found in List.
type describeByList struct{ savedHistory }

func (d describeByList) Describe(id string) (history.Recent, error) {
	items, err := d.List()
	if err != nil {
		return history.Recent{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return history.Recent{}, history.ErrNotFound
}

// bbMongoSaved is a saved connection that passed every refusal. password is set only when it can be read here (one typed for this session
// only); a password the keeper holds stays there and holder hands it over.
type bbMongoSaved struct {
	address, authDB, user, password string
	holder                          bbMongoSavedHolder
	tls                             blackbox.MongoTLS
}

// bbMongoResolveSaved reads a saved connection and refuses, before any hand-over, a record that is not one local host and port
// (mongodb+srv://, a seed list, a host that is not this PC) or that holds no login. It answers nil after writing the refusal.
func (h *handler) bbMongoResolveSaved(w http.ResponseWriter, id string) *bbMongoSaved {
	store := h.bbMongoSavedStore()
	if store == nil {
		s, _ := blackbox.MongoReasonWords(blackbox.ReasonMongoNeedsKeeper)
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: s, Reason: blackbox.ReasonMongoNeedsKeeper, What: s, Next: "Use the Unravis installer that sets up the key keeper."}, 4096)
		return nil
	}
	rec, err := store.Describe(id)
	if err != nil {
		if !writeKeeperError(w, err) {
			writeError(w, http.StatusNotFound, "That saved connection is not on the list any more.")
		}
		return nil
	}
	address, reason := mongoSavedAddress(rec.URI)
	if reason == "" && (!rec.HasCredentials || !bbmongo.ValidUser(rec.Username) || (rec.AuthSource != "" && !bbmongo.ValidAuthDB(rec.AuthSource))) {
		reason = "mongo-credential-invalid"
	}
	var tl blackbox.MongoTLS
	if reason == "" {
		tl, reason = mongoSavedTLS(string(rec.TLSMode), rec.URI)
	}
	if reason != "" {
		writeMongoFailure(w, http.StatusBadRequest, reason)
		return nil
	}
	in, err := store.Resolve(audit.ConnectionInput{SavedConnectionID: id, URI: rec.URI, Username: rec.Username, AuthSource: rec.AuthSource, TLSMode: rec.TLSMode, CACertificate: rec.CACertificate})
	out := &bbMongoSaved{address: address, authDB: rec.AuthSource, user: rec.Username, tls: tl}
	switch {
	case err == nil:
		out.password = in.Password
		if !bbmongo.ValidPassword(out.password) {
			writeMongoFailure(w, http.StatusBadRequest, "mongo-credential-invalid")
			return nil
		}
	case errors.Is(err, keeper.ErrKeeperHeld):
		holder, ok := store.(bbMongoSavedHolder)
		if !ok {
			writeJSON(w, http.StatusBadGateway, bbFailure{Error: bbMongoKeeperFailText, Reason: "keeper-failed", What: bbMongoKeeperFailText}, 4096)
			return nil
		}
		out.holder = holder
	default:
		if !writeKeeperError(w, err) {
			writeJSON(w, http.StatusBadGateway, bbFailure{Error: bbMongoKeeperFailText, Reason: "keeper-failed", What: bbMongoKeeperFailText}, 4096)
		}
		return nil
	}
	return out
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
	if !h.demo {
		_ = h.bb.setup.clearMongo()
	}
	h.event(r, "blackbox_mongo_credential_cleared")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true}, 1024)
}
