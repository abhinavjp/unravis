package keeper

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"unicode/utf8"

	"api-audit-explorer/internal/audit"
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
	Kind     string `json:"kind"`
	User     string `json:"user,omitempty"`
	Password string `json:"password"`
}

// secretDoc is what the helper reads.
type secretDoc struct {
	V        int    `json:"v"`
	Kind     string `json:"kind"`
	User     string `json:"user"`
	Password string `json:"password"`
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
	if a.Kind == "mongo" && (a.User == "" || len(a.Password) > maxMongoPassword) { // the helper's own caps
		return false
	}
	return secretKinds[a.Kind] && a.Password != "" && len(a.Password) <= maxSecretPassword && okSecretUser(a.Kind, a.User)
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
	doc, err := json.Marshal(secretDoc{V: secretDocVersion, Kind: a.Kind, User: a.User, Password: a.Password}) //nolint:gosec // the document is sealed before it is stored
	if err != nil {
		return nil, &WireError{Code: CodeInternal, Message: "The sign-in details could not be prepared for the Blackbox."}
	}
	id, err := b.secretHandovers().put(session, c.Caller.SID, a.Kind, doc)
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

var errMongoHandoverNotLocal = &WireError{Code: CodeInvalid, Message: "The Blackbox reads MongoDB on this PC only, and this saved link names another server."}

// mongoHandoverLocal is true when uri names exactly one host:port, not mongodb+srv://, and that host is this PC (localhost or an IPv4
// loopback address). The same rule the app applies before it asks for the hand-over.
func mongoHandoverLocal(uri string) bool {
	rest := strings.TrimSpace(uri)
	lower := strings.ToLower(rest)
	switch {
	case strings.HasPrefix(lower, "mongodb+srv://"):
		return false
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
		return false
	}
	host := rest
	if i := strings.LastIndex(rest, ":"); i > strings.LastIndex(rest, "]") {
		host = rest[:i]
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Is4() && a.IsLoopback()
}

var errMongoHandoverNoLogin = &WireError{Code: CodeInvalid, Message: "This saved MongoDB link has no stored sign-in the Blackbox can use. Enter the sign-in details instead."}

// mongoHandover keeps the stored sign-in of a saved MongoDB link for the Blackbox helper and answers with the one-time id only. The
// password is read here, inside the keeper, and never leaves it except through secret.handover.take. The audit Record is the kind word.
func (b *Backend) mongoHandover(_ context.Context, c *Call) (any, error) {
	var a IDArgs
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
	// The recorder reads MongoDB on this PC only, so the keeper checks the address itself, on the same record the password comes from:
	// a link edited after the app looked at it cannot send its password to another host.
	if !mongoHandoverLocal(rec.URI) {
		return nil, errMongoHandoverNotLocal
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
	doc, err := json.Marshal(secretDoc{V: secretDocVersion, Kind: "mongo", User: in.Username, Password: pw}) //nolint:gosec // sealed before it is stored
	if err != nil {
		return nil, &WireError{Code: CodeInternal, Message: "The sign-in details could not be prepared for the Blackbox."}
	}
	id, err := b.secretHandovers().put(session, c.Caller.SID, "mongo", doc)
	if err != nil {
		return nil, err
	}
	return HandoverTicket{ID: id}, nil
}
