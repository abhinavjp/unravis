package bbredis

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/sealedfile"
)

// BL-1040 part 3: TLS for the Redis path. The setting lives in its own sealed file next to password.sealed, so a Redis with
// TLS and no password works, and an install that never sets it has no such file (absent file = off, nothing changes).
//
// The dial stays 127.0.0.1 only (Dial, DialTLS). A certificate is for a NAME, so the name it is checked against is stored
// with the setting (ServerName); it is never used to choose where to connect.

// TLSFile is the sealed TLS setting inside the Blackbox's locked redis folder.
const TLSFile = "tls.sealed"

// maxTLSFile bounds the sealed file: the CA text (up to MaxCACertBytes, longer once JSON-escaped and sealed) rides inside it.
const maxTLSFile = 256 << 10

// The TLS modes. The empty mode means off.
const (
	TLSModeOff      = "off"      // a plain connection
	TLSModeSystem   = "system"   // TLS, the machine's own trust store (the recorder is LocalSystem: the MACHINE store)
	TLSModeCustom   = "custom"   // TLS, only the CA certificate(s) kept in the setting; the system roots are not added
	TLSModeInsecure = "insecure" // TLS without checking the certificate (advanced; a network you trust only)

	// MaxCACertBytes is the largest CA text a setting holds.
	MaxCACertBytes = 64 << 10
)

// ErrTLSFile is the one error of the TLS store. It never carries the CA text, a path or the cause.
var ErrTLSFile = errors.New("bbredis: the Redis TLS setting could not be saved or read")

// The TLS stages. Each is its own fixed sentence; the library's text (which can name the certificate) is never passed on.
var (
	ErrTLSSettings  = errors.New("bbredis: the TLS setting is not valid")
	ErrTLSNeeded    = errors.New("bbredis: Redis closed a plain connection; it may require TLS")
	ErrTLSName      = errors.New("bbredis: the certificate does not match the name that was typed")
	ErrTLSUntrusted = errors.New("bbredis: the certificate's issuer is not trusted")
	ErrTLSInvalid   = errors.New("bbredis: the certificate is expired or not valid yet")
	ErrTLSRefused   = errors.New("bbredis: Redis did not accept an encrypted connection")

	errNoPeerCertificate = errors.New("bbredis: the server sent no certificate")
)

// TLSSettings is what the sealed file holds. The zero value is off.
type TLSSettings struct {
	Mode       string // "" or off, system, custom, insecure
	CACert     string // PEM text of the CA certificate(s); only with custom; never logged or returned
	ServerName string // the name the certificate is checked against; required with system and custom
}

// Enabled says whether the setting asks for TLS.
func (t TLSSettings) Enabled() bool { return t.Mode != "" && t.Mode != TLSModeOff }

// ValidTLSMode says whether m is a mode a setting can hold (the empty mode is off).
func ValidTLSMode(m string) bool {
	switch m {
	case "", TLSModeOff, TLSModeSystem, TLSModeCustom, TLSModeInsecure:
		return true
	}
	return false
}

// ValidServerName says whether s can be the name a certificate is checked against: an IP address (no zone, no brackets) or a DNS
// name of 1 to 253 bytes made of letters, digits and hyphens in labels of 1 to 63 bytes that neither start nor end with a hyphen. A name whose
// last label is only digits is refused unless it is an IP address (it would read as a malformed address).
func ValidServerName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Zone() == ""
	}
	labels := strings.Split(s, ".")
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	last := labels[len(labels)-1]
	for i := 0; i < len(last); i++ {
		if last[i] < '0' || last[i] > '9' {
			return true
		}
	}
	return false
}

// CAHasPrivateKey says whether s holds a private key block of any kind (a server key file given by mistake).
// (The same rule as bbmongo.CAHasPrivateKey. Copied, not imported: bbmongo pulls in the Mongo driver, which the Redis path does not need.)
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

// ValidCAPEM says whether s is certificate text a setting can hold: at most MaxCACertBytes, at least one certificate that
// x509.CertPool.AppendCertsFromPEM takes, and no private key block of any kind. (Same rule as bbmongo.ValidCAPEM; see CAHasPrivateKey.)
func ValidCAPEM(s string) bool {
	if s == "" || len(s) > MaxCACertBytes || !utf8.ValidString(s) || CAHasPrivateKey(s) {
		return false
	}
	return x509.NewCertPool().AppendCertsFromPEM([]byte(s))
}

// ValidTLS says whether t is a setting that can be stored and used. off carries nothing else; system needs a name and no CA; custom
// needs a name and a CA that parses; insecure takes no CA and an optional name.
func ValidTLS(t TLSSettings) bool {
	switch t.Mode {
	case "", TLSModeOff:
		return t.CACert == "" && t.ServerName == ""
	case TLSModeSystem:
		return t.CACert == "" && ValidServerName(t.ServerName)
	case TLSModeCustom:
		return ValidCAPEM(t.CACert) && ValidServerName(t.ServerName)
	case TLSModeInsecure:
		return t.CACert == "" && (t.ServerName == "" || ValidServerName(t.ServerName))
	}
	return false
}

// ClientConfig is the TLS configuration of a setting, or nil for a plain connection. The certificate is always checked against
// ServerName (the dial is the fixed 127.0.0.1).
//
//   - off: nil.
//   - system: the machine's system roots.
//   - custom: only the CA text; the system roots are not added. A CA text that does not parse gives an EMPTY pool, so every
//     certificate fails as untrusted (never a fall back to the system roots).
//   - insecure: no certificate check, but a certificate must still be sent.
//
// Any other mode is treated as system: stricter, never plainer.
func (t TLSSettings) ClientConfig() *tls.Config {
	switch t.Mode {
	case "", TLSModeOff:
		return nil
	case TLSModeCustom:
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(t.CACert))
		return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: t.ServerName, RootCAs: pool}
	case TLSModeInsecure:
		return &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ServerName:         t.ServerName,
			InsecureSkipVerify: true, //nolint:gosec // the owner chose "skip verification" on purpose; a certificate must still be presented
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 {
					return errNoPeerCertificate
				}
				return nil
			},
		}
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: t.ServerName}
}

// ---- the sealed file ----

// tlsDoc is version 1 of the sealed document.
type tlsDoc struct {
	V          int    `json:"v"`
	Mode       string `json:"mode"`
	CACert     string `json:"caCert,omitempty"`
	ServerName string `json:"serverName,omitempty"`
}

func tlsPath(dir string) string { return filepath.Join(dir, TLSFile) }

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// SaveTLS seals t into dir. Only a setting that asks for TLS is stored: off is "no file" (use RemoveTLS). The folder must already
// exist (the caller creates and locks it); this never creates one.
func SaveTLS(dir string, t TLSSettings, p sealedfile.Protector) error {
	if p == nil || !t.Enabled() || !ValidTLS(t) {
		return ErrTLSFile
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return ErrTLSFile
	}
	raw, err := json.Marshal(tlsDoc{V: 1, Mode: t.Mode, CACert: t.CACert, ServerName: t.ServerName})
	if err != nil {
		return ErrTLSFile
	}
	sealed, err := p.Protect(raw)
	wipe(raw)
	if err != nil || len(sealed) > maxTLSFile { // a file the loader would refuse is never written
		return ErrTLSFile
	}
	if err := sealedfile.WriteAtomic(tlsPath(dir), "tls-*.tmp", sealed); err != nil {
		return ErrTLSFile
	}
	return nil
}

// LoadTLS reads the sealed setting. found is false (and err nil, and the setting off) when none is saved. A file that is there but
// cannot be read is an error, never a silent fall back to "off": the caller must not send a password in plain text then.
func LoadTLS(dir string, p sealedfile.Protector) (t TLSSettings, found bool, err error) {
	path := tlsPath(dir)
	fi, serr := os.Lstat(path)
	if errors.Is(serr, os.ErrNotExist) {
		return TLSSettings{}, false, nil
	}
	if serr != nil || !fi.Mode().IsRegular() || fi.Size() > maxTLSFile || p == nil {
		return TLSSettings{}, true, ErrTLSFile
	}
	sealed, rerr := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked redis folder
	if rerr != nil {
		return TLSSettings{}, true, ErrTLSFile
	}
	raw, uerr := p.Unprotect(sealed)
	if uerr != nil {
		return TLSSettings{}, true, ErrTLSFile
	}
	defer wipe(raw)
	var d tlsDoc
	if json.Unmarshal(raw, &d) != nil || d.V != 1 {
		return TLSSettings{}, true, ErrTLSFile
	}
	t = TLSSettings{Mode: d.Mode, CACert: d.CACert, ServerName: d.ServerName}
	if !t.Enabled() || !ValidTLS(t) { // a stored "off" is not a thing this code writes: treat it as damaged
		return TLSSettings{}, true, ErrTLSFile
	}
	return t, true, nil
}

// HasTLS reports whether a TLS setting file may exist in dir (nothing is read). Only a clean "not there" is false: any other failure
// (access denied while the file is being replaced, a sharing error) counts as present, so the caller goes on to LoadTLS and refuses
// rather than dialling plain.
func HasTLS(dir string) bool {
	_, err := os.Lstat(tlsPath(dir))
	return !errors.Is(err, os.ErrNotExist)
}

// RemoveTLS deletes the sealed setting. Missing is fine.
func RemoveTLS(dir string) error {
	err := os.Remove(tlsPath(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrTLSFile
	}
	return nil
}

// TLSSnapshot returns the sealed bytes of the file as they are now, or nil when there is none (or it is not a plain file of a sane
// size). A caller that changes the setting and may have to put it back keeps this and gives it to RestoreTLS; no key is needed for that.
func TLSSnapshot(dir string) []byte {
	path := tlsPath(dir)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxTLSFile {
		return nil
	}
	raw, err := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked redis folder
	if err != nil {
		return nil
	}
	return raw
}

// RestoreTLS puts back what TLSSnapshot returned: the same sealed bytes, or no file when the snapshot is nil.
func RestoreTLS(dir string, snapshot []byte) error {
	if snapshot == nil {
		return RemoveTLS(dir)
	}
	if err := sealedfile.WriteAtomic(tlsPath(dir), "tls-*.tmp", snapshot); err != nil {
		return ErrTLSFile
	}
	return nil
}

// TLSModTime is the time of the sealed file, or the zero time when there is none. The collector uses it to see that the owner
// saved or removed the setting.
func TLSModTime(dir string) time.Time {
	fi, err := os.Stat(tlsPath(dir))
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// ---- error stages ----

// classifyTLS names the TLS stage of an error from a handshake, or nil when it is not one.
func classifyTLS(err error) error {
	var he x509.HostnameError
	var ua x509.UnknownAuthorityError
	var ci x509.CertificateInvalidError
	var rh tls.RecordHeaderError
	var ae tls.AlertError
	switch {
	case errors.As(err, &he):
		return ErrTLSName
	case errors.As(err, &ua):
		return ErrTLSUntrusted
	case errors.As(err, &ci):
		if ci.Reason == x509.Expired { // x509 uses one reason for expired and not yet valid
			return ErrTLSInvalid
		}
		return ErrTLSUntrusted
	case errors.As(err, &rh), errors.As(err, &ae):
		return ErrTLSRefused
	}
	return nil
}

// ClassifyHandshake names the stage of a failed client handshake. A handshake that did not fail gives nil. A timeout is returned as it
// is (the caller reports "no answer"). Any other failure that is not a certificate problem is the server not taking TLS.
func ClassifyHandshake(err error) error {
	if err == nil {
		return nil
	}
	if t := classifyTLS(err); t != nil {
		return t
	}
	if errors.Is(err, errNoPeerCertificate) {
		return ErrTLSRefused
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return err
	}
	return ErrTLSRefused
}

// IsClosed says the peer ended the connection (end of stream, reset, closed) rather than not answering. A plain client talking to
// a TLS-only Redis sees this on its first command. 10053 and 10054 are the Windows socket errors for an aborted and a reset connection.
func IsClosed(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return true
	}
	var en syscall.Errno
	return errors.As(err, &en) && (en == 10053 || en == 10054)
}
