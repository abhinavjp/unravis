package bbmongo

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/sealedfile"
)

// CredentialFile is the sealed Mongo credential inside the Blackbox's locked mongo folder. The folder's access list is
// what keeps other accounts away from it; the seal keeps it unreadable off this PC. The user name, password and the
// server address live only inside the sealed document, so a hand-edited blackbox.json can never send the password to
// another host.
const CredentialFile = "credential.sealed" //nolint:gosec // a file name, not a credential

// maxCredentialFile bounds the sealed file: the CA text (up to MaxCACertBytes, longer once JSON-escaped and sealed) rides inside it.
const maxCredentialFile = 256 << 10

// The TLS modes of a Mongo login. The empty mode means "by the old tls flag": true is system, false is off.
const (
	TLSModeOff      = "off"      // a plain connection
	TLSModeSystem   = "system"   // TLS, the machine's own trust store (the recorder is LocalSystem: the MACHINE store)
	TLSModeCustom   = "custom"   // TLS, only the CA certificate(s) kept in the credential; the system roots are not added
	TLSModeInsecure = "insecure" // TLS without checking the certificate (advanced; a network you trust only)

	// MaxCACertBytes is the largest CA text a credential holds.
	MaxCACertBytes = 64 << 10
)

// DefaultAuthDB is the authentication database used when none is given.
const DefaultAuthDB = "admin"

// HandoverDocVersion is the keeper's Mongo ticket version. Version 3 binds the TLS and authentication settings.
const HandoverDocVersion = 3

// SavedTLSMode resolves a saved link's URI-based TLS setting to the mode used by the Blackbox.
// TLS options request certificate verification even if the URI itself would allow weaker checks.
func SavedTLSMode(mode, uri string) string {
	if mode != "" && mode != "uri" {
		return mode
	}
	_, query, _ := strings.Cut(uri, "?")
	query, _, _ = strings.Cut(query, "#")
	for _, option := range strings.Split(query, "&") {
		key, value, _ := strings.Cut(option, "=")
		key = strings.ToLower(key)
		if ((key == "tls" || key == "ssl") && strings.EqualFold(value, "true")) || (strings.HasPrefix(key, "tls") && key != "tls") {
			return TLSModeSystem
		}
	}
	return TLSModeOff
}

// ErrCredential is the one error of the store. It never carries a secret, a path or the cause.
var ErrCredential = errors.New("bbmongo: the Mongo credential could not be saved or read")

// Credential is what the sealed file holds: who to log in as and the one server to send it to.
type Credential struct {
	User             string
	Password         string
	Host             string
	Port             int
	AuthDB           string // empty is stored as "admin"
	TLS              bool   // the old flag: true with an empty TLSMode means TLSModeSystem
	TLSMode          string // "" (by TLS), off, system, custom or insecure
	CACert           string // PEM text of the CA certificate(s); only with TLSModeCustom; never logged or returned
	Mech             string // "" lets the driver choose
	AcceptWide       bool   // the owner accepted a user with more rights than read-only
	AcceptedRemote   string // the exact accepted address, empty unless the owner accepted a remote endpoint
	AcceptedRemoteIP string // IPv4 address accepted with Off or Insecure
}

// RemotePin returns the acceptance only while it matches this credential's endpoint.
func (c Credential) RemotePin() string {
	if c.AcceptedRemote == Address(c.Host, c.Port) && ValidPinnedAddress(c.AcceptedRemote) {
		return c.AcceptedRemote
	}
	return ""
}

// RemoteNeedsIP says whether a certificate is unavailable to bind a remote endpoint to its name.
func RemoteNeedsIP(mode string) bool {
	return mode == "" || mode == TLSModeOff || mode == TLSModeInsecure
}

func validRemoteIP(pin, host, ip string) bool {
	if ip == "" {
		return true
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil || pin == "" || !pinnableIPv4(addr) {
		return false
	}
	literal, err := netip.ParseAddr(host)
	return err != nil || literal == addr
}

func (c Credential) validRemotePin() bool {
	needsIP := c.AcceptedRemote != "" && RemoteNeedsIP(c.EffectiveTLSMode())
	return (c.AcceptedRemote == "" || c.RemotePin() != "") &&
		needsIP == (c.AcceptedRemoteIP != "") && validRemoteIP(c.AcceptedRemote, c.Host, c.AcceptedRemoteIP)
}

// EffectiveTLSMode is the mode the client uses: TLSMode, or the old tls flag when TLSMode is empty.
func (c Credential) EffectiveTLSMode() string {
	if c.TLSMode != "" {
		return c.TLSMode
	}
	if c.TLS {
		return TLSModeSystem
	}
	return TLSModeOff
}

// ValidTLSMode says whether m is a mode a credential can hold (the empty mode follows the old tls flag).
func ValidTLSMode(m string) bool {
	switch m {
	case "", TLSModeOff, TLSModeSystem, TLSModeCustom, TLSModeInsecure:
		return true
	}
	return false
}

// NormalizeCAPEM returns s re-encoded as its CERTIFICATE blocks only (any other text or block is dropped), or false when s holds a
// private key, no certificate, or more than MaxCACertBytes. What is stored is therefore small and has a known size.
func NormalizeCAPEM(s string) (string, bool) {
	if CAHasPrivateKey(s) || len(s) > MaxCACertBytes || !utf8.ValidString(s) {
		return "", false
	}
	var out []byte
	rest := []byte(s)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if b.Type != "CERTIFICATE" {
			continue
		}
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b.Bytes})...)
	}
	if len(out) == 0 || !ValidCAPEM(string(out)) {
		return "", false
	}
	return string(out), true
}

// CAHasPrivateKey says whether s holds a private key block of any kind (a server key file given by mistake).
func CAHasPrivateKey(s string) bool {
	rest := []byte(s)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			return false
		}
		if strings.Contains(strings.ToUpper(b.Type), "PRIVATE KEY") {
			return true
		}
	}
}

// ValidCAPEM says whether s is certificate text a credential can hold: at most MaxCACertBytes, at least one certificate that
// x509.CertPool.AppendCertsFromPEM takes, and no private key block of any kind.
func ValidCAPEM(s string) bool {
	if s == "" || len(s) > MaxCACertBytes || !utf8.ValidString(s) {
		return false
	}
	rest := []byte(s)
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if strings.Contains(strings.ToUpper(b.Type), "PRIVATE KEY") {
			return false
		}
	}
	return x509.NewCertPool().AppendCertsFromPEM([]byte(s))
}

// credentialDoc is version 1 of the sealed document.
type credentialDoc struct {
	V                int    `json:"v"`
	User             string `json:"user"`
	Pass             string `json:"password"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	AuthDB           string `json:"authDb"`
	TLS              bool   `json:"tls"`
	TLSMode          string `json:"tlsMode,omitempty"`
	CACert           string `json:"caCert,omitempty"`
	Mech             string `json:"mech"`
	AcceptWide       bool   `json:"acceptWide"`
	AcceptedRemote   string `json:"acceptedRemote,omitempty"`
	AcceptedRemoteIP string `json:"acceptedRemoteIP,omitempty"`
}

func credentialPath(dir string) string { return filepath.Join(dir, CredentialFile) }

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// ValidUser says whether user can be stored: 1 to 128 bytes of valid UTF-8, no control character (C0 or C1), no space, no DEL.
func ValidUser(user string) bool {
	if user == "" || len(user) > 128 {
		return false
	}
	return utf8.ValidString(user) && !strings.ContainsFunc(user, func(r rune) bool { return r <= 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) })
}

// ValidPassword says whether pw can be stored: 1 to 256 bytes and no control character.
func ValidPassword(pw string) bool {
	return pw != "" && len(pw) <= 256 && !hasControl(pw)
}

// ValidAuthDB says whether name can be an authentication database: 1 to 64 bytes, none of / \ . $ NUL or space.
// An empty name means the default (admin) and is handled by the caller, not here.
func ValidAuthDB(name string) bool {
	if name == "" || len(name) > 64 || !utf8.ValidString(name) {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r <= 0x20 || r == 0x7f || strings.ContainsRune(`/\.$`, r) })
}

func validMech(m string) bool {
	return m == "" || m == "SCRAM-SHA-1" || m == "SCRAM-SHA-256"
}

func validCredential(d credentialDoc) bool {
	if !ValidUser(d.User) || !ValidPassword(d.Pass) || !ValidAuthDB(d.AuthDB) || !validMech(d.Mech) || !ValidTLSMode(d.TLSMode) {
		return false
	}
	// the CA text belongs to custom and only to it, and custom needs one that parses
	if d.TLSMode == TLSModeCustom {
		if !ValidCAPEM(d.CACert) {
			return false
		}
	} else if d.CACert != "" {
		return false
	}
	// the address must pass the parser too, so a damaged or planted document cannot name an odd host
	addr := d.Host
	if strings.Contains(addr, ":") {
		addr = "[" + addr + "]"
	}
	h, p, err := ParseAddress(addr + ":" + strconv.Itoa(d.Port))
	return err == nil && h == d.Host && p == d.Port &&
		(d.AcceptedRemote == "" || (d.AcceptedRemote == Address(h, p) && ValidPinnedAddress(d.AcceptedRemote))) &&
		validRemoteIP(d.AcceptedRemote, h, d.AcceptedRemoteIP) // old unverified pins load, but cannot connect
}

// SaveCredential seals c into dir. The folder must already exist (the caller creates and locks it); this never creates
// one, so a password is never written into a folder that was not locked first.
func SaveCredential(dir string, c Credential, p sealedfile.Protector) error {
	if c.AuthDB == "" {
		c.AuthDB = DefaultAuthDB
	}
	doc := credentialDoc{V: 1, User: c.User, Pass: c.Password, Host: c.Host, Port: c.Port, AuthDB: c.AuthDB, TLS: c.TLS, TLSMode: c.TLSMode, CACert: c.CACert, Mech: c.Mech, AcceptWide: c.AcceptWide,
		AcceptedRemote: c.AcceptedRemote, AcceptedRemoteIP: c.AcceptedRemoteIP}
	if c.TLSMode != "" {
		// An older program that reads only the tls flag must never fall back to a plain connection: it gets true for every mode but off,
		// and then checks the certificate against the system roots (so it fails closed on custom and insecure).
		doc.TLS = c.TLSMode != TLSModeOff
	}
	if p == nil || !c.validRemotePin() || !validCredential(doc) {
		return ErrCredential
	}
	fi, err := os.Lstat(dir)
	// A Windows junction shows as ModeIrregular, not ModeSymlink (SWP-1206-5).
	if err != nil || !fi.IsDir() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return ErrCredential
	}
	raw, err := json.Marshal(doc) //nolint:gosec // the document is sealed before it is stored
	if err != nil {
		return ErrCredential
	}
	sealed, err := p.Protect(raw)
	wipe(raw)
	if err != nil || len(sealed) > maxCredentialFile { // a file the loader would refuse is never written
		return ErrCredential
	}
	if err := sealedfile.WriteAtomic(credentialPath(dir), "credential-*.tmp", sealed); err != nil {
		return ErrCredential
	}
	return nil
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// LoadCredential reads the sealed credential. found is false (and err nil) when none is saved. A file that is there but
// cannot be read is an error, never a silent fall back to "no credential".
func LoadCredential(dir string, p sealedfile.Protector) (c Credential, found bool, err error) {
	path := credentialPath(dir)
	fi, serr := os.Lstat(path)
	if errors.Is(serr, os.ErrNotExist) {
		return Credential{}, false, nil
	}
	if serr != nil || !fi.Mode().IsRegular() || fi.Size() > maxCredentialFile || p == nil {
		return Credential{}, true, ErrCredential
	}
	sealed, rerr := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked mongo folder
	if rerr != nil {
		return Credential{}, true, ErrCredential
	}
	raw, uerr := p.Unprotect(sealed)
	if uerr != nil {
		return Credential{}, true, ErrCredential
	}
	defer wipe(raw)
	var d credentialDoc
	if json.Unmarshal(raw, &d) != nil || d.V != 1 || !validCredential(d) {
		return Credential{}, true, ErrCredential
	}
	return Credential{User: d.User, Password: d.Pass, Host: d.Host, Port: d.Port, AuthDB: d.AuthDB, TLS: d.TLS, TLSMode: d.TLSMode, CACert: d.CACert, Mech: d.Mech, AcceptWide: d.AcceptWide,
		AcceptedRemote: d.AcceptedRemote, AcceptedRemoteIP: d.AcceptedRemoteIP}, true, nil
}

// HasCredential reports whether a credential file exists in dir (no secret is read).
func HasCredential(dir string) bool {
	_, err := os.Lstat(credentialPath(dir))
	return err == nil
}

// RemoveCredential deletes the sealed credential. Missing is fine.
func RemoveCredential(dir string) error {
	err := os.Remove(credentialPath(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrCredential
	}
	return nil
}

// CredentialModTime is the time of the sealed file, or the zero time when there is none. The collector uses it to see
// that the owner saved or removed a credential, and only then tries a refused one again.
func CredentialModTime(dir string) time.Time {
	fi, err := os.Stat(credentialPath(dir))
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}
