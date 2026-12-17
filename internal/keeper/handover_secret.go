package keeper

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
)

// The typed-secret hand-over: the same one-time, in-memory, elevated-only, same-session hand-over as the SQL one (handover.go), for a
// secret the person types in Unravis (today a Redis user name and password) so it never travels on the helper's command line, in an
// environment variable, in a file or in a log. It has its own store: an id minted here cannot be taken through the SQL operation and the
// other way round, and a typed secret never evicts the person's SQL hand-over.
//
// The request arguments carry the password. The server never logs arguments, and the audit Record of these operations is the kind word
// alone; every refusal below is a fixed sentence that names no value.

// secretKinds is the fixed list of what may be held.
var secretKinds = map[string]bool{"redis": true, "mongo": true}

const (
	maxSecretPassword = 4096
	maxSecretUser     = 64
	maxMongoUser      = 128
	maxMongoPassword  = 256
	secretDocVersion  = 1
)

// secretUserCap is the longest user name a kind may carry.
func secretUserCap(kind string) int {
	if kind == "mongo" {
		return maxMongoUser
	}
	return maxSecretUser
}

// SecretHandoverArgs is secret.handover.
type SecretHandoverArgs struct {
	*MongoHandoverSettings
	Kind     string `json:"kind"`
	User     string `json:"user,omitempty"`
	Password string `json:"password"`
	Address  string `json:"address,omitempty"`
}

// MongoHandoverSettings binds a Mongo ticket to the helper's encryption and authentication settings.
type MongoHandoverSettings struct {
	TLSMode    string `json:"tlsMode"`
	CAFile     string `json:"caFile"`
	AuthSource string `json:"authSource"`
}

// secretDoc is what the helper reads.
type secretDoc struct {
	*MongoHandoverSettings
	V        int    `json:"v"`
	Kind     string `json:"kind"`
	User     string `json:"user"`
	Password string `json:"password"`
	Address  string `json:"address,omitempty"`
}

var errSecretInvalid = &WireError{Code: CodeInvalid, Message: "The sign-in details cannot be held for the Blackbox. Check the kind, the user name and the password."}

func (b *Backend) secretHandovers() *handoverStore {
	b.secretOnce.Do(func() {
		if b.secretHand == nil {
			b.secretHand = newHandoverStore(HandoverLife, nil)
		}
	})
	return b.secretHand
}

// okSecretUser accepts an empty user (the default user) or up to the kind's cap (64 bytes, 128 for mongo) without a control
// character, a space or DEL.
func okSecretUser(kind, u string) bool {
	if len(u) > secretUserCap(kind) || !utf8.ValidString(u) {
		return false
	}
	return !strings.ContainsFunc(u, func(r rune) bool { return r <= ' ' || r == 0x7f || (r >= 0x80 && r < 0xa0) })
}

func okSecretArgs(a SecretHandoverArgs) bool {
	if a.Kind == "mongo" && (!okMongoHandoverSettings(a.MongoHandoverSettings) || a.User == "" ||
		len(a.Password) > maxMongoPassword || !bbmongo.ValidPinnedAddress(a.Address)) {
		return false
	}
	if a.Kind == "redis" && a.Address != "" && !bbmongo.ValidPinnedAddress(a.Address) {
		return false
	}
	return secretKinds[a.Kind] && a.Password != "" && len(a.Password) <= maxSecretPassword && okSecretUser(a.Kind, a.User)
}

func okMongoHandoverSettings(s *MongoHandoverSettings) bool {
	if s == nil || !bbmongo.ValidTLSMode(s.TLSMode) || (s.AuthSource != "" && !bbmongo.ValidAuthDB(s.AuthSource)) {
		return false
	}
	if s.TLSMode == bbmongo.TLSModeCustom {
		return blackbox.MongoCAPathOK(s.CAFile)
	}
	return s.CAFile == ""
}

// secretHandover keeps a typed secret for the Blackbox helper and answers with the one-time id only.
func (b *Backend) secretHandover(_ context.Context, c *Call) (any, error) {
	var a SecretHandoverArgs
	err := c.Decode(&a)
	wipeBytes(c.Args) // the arguments hold the password; this is the keeper's copy of them
	if err != nil {
		return nil, err
	}
	session, ok := handoverSession(c)
	if !ok {
		return nil, &WireError{Code: CodeRefused, Message: "The key keeper could not tell which Windows session is asking."}
	}
	if !okSecretArgs(a) {
		return nil, errSecretInvalid
	}
	c.Record = a.Kind
	doc := secretDoc{V: secretDocVersion, Kind: a.Kind, User: a.User, Password: a.Password, Address: a.Address}
	if a.Kind == "mongo" {
		doc.V = bbmongo.HandoverDocVersion
		doc.MongoHandoverSettings = a.MongoHandoverSettings
	}
	raw, err := json.Marshal(doc) //nolint:gosec // the document is sealed before it is stored
	if err != nil {
		return nil, &WireError{Code: CodeInternal, Message: "The sign-in details could not be prepared for the Blackbox."}
	}
	id, err := b.secretHandovers().put(session, c.Caller.SID, a.Kind, raw)
	if err != nil {
		return nil, err
	}
	return HandoverTicket{ID: id}, nil
}

// secretHandoverTake gives the secret once, to an elevated caller in the same session. Every refusal reads the same.
func (b *Backend) secretHandoverTake(_ context.Context, c *Call) (any, error) {
	var a HandoverArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	session, ok := handoverSession(c)
	if !ok || !c.Caller.Elevated {
		return nil, errHandoverGone
	}
	doc, kind, ok := b.secretHandovers().take(a.ID, session)
	if !ok {
		return nil, errHandoverGone
	}
	c.Record = kind
	return &handoverDoc{doc: doc}, nil
}

// secretHandoverRevoke forgets a typed secret that was not used. It always answers the same.
func (b *Backend) secretHandoverRevoke(_ context.Context, c *Call) (any, error) {
	var a HandoverArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if session, ok := handoverSession(c); ok {
		b.secretHandovers().revoke(a.ID, session, c.Caller.SID)
	}
	return map[string]bool{"ok": true}, nil
}

var errMongoHandoverAddress = &WireError{Code: CodeInvalid, Message: "The saved Mongo link needs one address on this PC or the exact address accepted for another server."}

type mongoHandoverArgs struct {
	ID             string `json:"id"`
	AcceptedRemote string `json:"acceptedRemote,omitempty"`
}

var errMongoHandoverNoLogin = &WireError{Code: CodeInvalid, Message: "This saved MongoDB link has no stored sign-in the Blackbox can use. Enter the sign-in details instead."}

var errMongoHandoverCustomCA = &WireError{Code: CodeInvalid, Message: "The saved Mongo link uses a custom CA. Enter the sign-in details with a CA file path instead. Nothing was saved."}

// mongoHandover keeps the stored sign-in of a saved MongoDB link for the Blackbox helper and answers with the one-time id only. The
// password is read here, inside the keeper, and never leaves it except through secret.handover.take. The audit Record is the kind word.
func (b *Backend) mongoHandover(_ context.Context, c *Call) (any, error) {
	var a mongoHandoverArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = "mongo:" + a.ID // the saved link's id only, never a name or a value
	session, ok := handoverSession(c)
	if !ok {
		return nil, &WireError{Code: CodeRefused, Message: "The key keeper could not tell which Windows session is asking."}
	}
	rec, err := describeMongo(b.Mongo, a.ID) // an unknown id answers as it does for mongo.describe
	if err != nil {
		return nil, err
	}
	if !rec.HasCredentials {
		return nil, errMongoHandoverNoLogin
	}
	mode := bbmongo.SavedTLSMode(rec.TLSMode, rec.URI)
	if mode == bbmongo.TLSModeCustom {
		return nil, errMongoHandoverCustomCA
	}
	// Compare against the same record from which the password is read. The keeper
	// brokers a one-time handover and never creates an acceptance or edits a login.
	address, err := bbmongo.SavedAddress(rec.URI)
	if err != nil || !bbmongo.ValidPinnedAddress(address) {
		return nil, errMongoHandoverAddress
	}
	host, _, _ := bbmongo.ParseAddress(address)
	if (a.AcceptedRemote == "" && !bbmongo.ThisMachineHost(host)) ||
		(a.AcceptedRemote != "" && a.AcceptedRemote != address) {
		return nil, errMongoHandoverAddress
	}
	in, err := b.mongoResolve(audit.ConnectionInput{
		URI: rec.URI, Username: rec.Username, AuthSource: rec.AuthSource, TLSMode: rec.TLSMode, CACertificate: rec.CACertificate,
		SavedConnectionID: rec.ID,
	})
	if err != nil {
		return nil, err
	}
	pw := in.Password
	if in.Username == "" || in.Username != rec.Username || pw == "" || len(pw) > maxMongoPassword || !okSecretUser("mongo", in.Username) {
		return nil, errMongoHandoverNoLogin
	}
	settings := &MongoHandoverSettings{TLSMode: mode, AuthSource: rec.AuthSource}
	//nolint:gosec // sealed before it is stored
	doc, err := json.Marshal(secretDoc{V: bbmongo.HandoverDocVersion, Kind: "mongo", User: in.Username, Password: pw,
		Address: address, MongoHandoverSettings: settings})
	if err != nil {
		return nil, &WireError{Code: CodeInternal, Message: "The sign-in details could not be prepared for the Blackbox."}
	}
	id, err := b.secretHandovers().put(session, c.Caller.SID, "mongo", doc)
	if err != nil {
		return nil, err
	}
	return HandoverTicket{ID: id}, nil
}
