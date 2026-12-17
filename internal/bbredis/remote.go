package bbredis

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"api-audit-explorer/internal/sealedfile"
)

// BL-1195: a Redis on another server. The owner's decision (2026-12-17): the server is never locked to this PC; a remote
// one gets a security warning instead.
//
// Everything about a remote connection (address, pinned IP, encryption, user and password) is ONE sealed document in the
// locked redis folder, written only by the administrator's helper. blackbox.json holds no host, so nothing that may edit
// the settings can point the recorder, or a stored password, anywhere else: a different address is a new document, which
// is only written together with the password typed for it. A version 1 or 2 file names no host and is for this machine only.

// Endpoint is a Redis on another server, as sealed together with its password.
type Endpoint struct {
	Host string
	Port int
	// IP is the IPv4 address pinned at setup, set when no checked certificate binds the name (off and insecure). The dial
	// then goes to it, never to a fresh lookup of Host.
	IP  string
	TLS TLSSettings
}

// Address is the canonical host:port.
func (e Endpoint) Address() string {
	return net.JoinHostPort(strings.ToLower(e.Host), strconv.Itoa(e.Port))
}

// NeedsIP says whether the mode has no checked certificate to bind the server's name.
func NeedsIP(mode string) bool {
	return mode == "" || mode == TLSModeOff || mode == TLSModeInsecure
}

// ValidRemoteHost says whether host can name another server: a DNS name, or a global unicast IPv4 address. IPv6 literals
// and special addresses (loopback, link local such as 169.254.x, multicast, unspecified) are refused.
func ValidRemoteHost(host string) bool {
	if !ValidServerName(host) {
		return false
	}
	a, err := netip.ParseAddr(host)
	return err != nil || (a.Is4() && a.IsGlobalUnicast())
}

// Valid says whether e can be sealed and dialled.
func (e Endpoint) Valid() bool {
	if !ValidRemoteHost(e.Host) || e.Port < 1 || e.Port > 65535 || !ValidTLS(e.TLS) {
		return false
	}
	if !NeedsIP(e.TLS.Mode) {
		return e.IP == ""
	}
	a, err := netip.ParseAddr(e.IP)
	return err == nil && a.Is4() && a.IsGlobalUnicast()
}

// RemoteAddrAllowed is checked on the address a remote dial actually reaches, after any name lookup: IPv4 global unicast
// only, and never one of this machine's own, so a name cannot lead the recorder to loopback, a link-local address or a
// local port that the listener-owner check would have to guard. A variable so tests can use a fake server.
var RemoteAddrAllowed = func(a netip.Addr) bool {
	if !a.Is4() || !a.IsGlobalUnicast() {
		return false
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, o := range own {
		if n, ok := o.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok && ip.Unmap() == a {
				return false
			}
		}
	}
	return true
}

// DialRemote connects to another server with the sealed endpoint's address and encryption. The listener-owner check does
// not apply (it can only read owners of this machine's ports); the certificate check is what proves the other end, and
// with off or insecure only the pinned address does. The same command allowlist applies to the returned client.
func DialRemote(e Endpoint, timeout time.Duration) (*Client, error) {
	if !e.Valid() {
		return nil, ErrNotLocal
	}
	target := e.Host
	if e.IP != "" {
		target = e.IP
	}
	start := time.Now()
	d := net.Dialer{Timeout: timeout, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !RemoteAddrAllowed(ap.Addr().Unmap()) {
			return errors.New("bbredis: that address is not allowed")
		}
		return nil
	}}
	conn, err := d.Dial("tcp4", net.JoinHostPort(target, strconv.Itoa(e.Port)))
	if err != nil {
		return nil, err
	}
	if !e.TLS.Enabled() {
		return NewClient(conn, timeout), nil
	}
	_ = conn.SetDeadline(start.Add(timeout))
	tc := tls.Client(conn, e.TLS.ClientConfig())
	if err := tc.Handshake(); err != nil {
		_ = conn.Close()
		return nil, ClassifyHandshake(err)
	}
	_ = conn.SetDeadline(time.Time{})
	return NewClient(tc, timeout), nil
}

// Saved is what the sealed password file holds. Remote is nil for a Redis on this machine.
type Saved struct {
	User, Password string // Password is empty only for a remote Redis that asks for none
	Remote         *Endpoint
}

// remoteDoc is version 3 of the sealed document.
type remoteDoc struct {
	V          int    `json:"v"`
	User       string `json:"user,omitempty"`
	Pass       string `json:"password,omitempty"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	IP         string `json:"ip,omitempty"`
	TLSMode    string `json:"tlsMode,omitempty"`
	CACert     string `json:"caCert,omitempty"`
	ServerName string `json:"serverName,omitempty"`
}

const maxSavedFile = maxTLSFile // the CA text rides inside a remote document

// SaveRemote seals a remote endpoint with the credential typed for it. An empty password (and user) is a Redis that asks
// for none. The folder must already exist, as for SaveCredential.
func SaveRemote(dir, user, pw string, e Endpoint, p sealedfile.Protector) error {
	if p == nil || !e.Valid() || (pw != "" && !ValidPassword(pw)) || (user != "" && (pw == "" || !ValidUser(user))) {
		return ErrPassword
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return ErrPassword
	}
	raw, err := json.Marshal(remoteDoc{V: 3, User: user, Pass: pw, Host: e.Host, Port: e.Port, IP: e.IP, //nolint:gosec // sealed before it is stored
		TLSMode: e.TLS.Mode, CACert: e.TLS.CACert, ServerName: e.TLS.ServerName})
	if err != nil {
		return ErrPassword
	}
	sealed, err := p.Protect(raw)
	wipe(raw)
	if err != nil || len(sealed) > maxSavedFile {
		return ErrPassword
	}
	if err := sealedfile.WriteAtomic(passwordPath(dir), "password-*.tmp", sealed); err != nil {
		return ErrPassword
	}
	return nil
}

// LoadSaved reads the sealed file of any version, with the found and error rules of LoadPassword.
func LoadSaved(dir string, p sealedfile.Protector) (s Saved, found bool, err error) {
	path := passwordPath(dir)
	fi, serr := os.Lstat(path)
	if errors.Is(serr, os.ErrNotExist) {
		return Saved{}, false, nil
	}
	if serr != nil || !fi.Mode().IsRegular() || fi.Size() > maxSavedFile || p == nil {
		return Saved{}, true, ErrPassword
	}
	sealed, rerr := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked redis folder
	if rerr != nil {
		return Saved{}, true, ErrPassword
	}
	raw, uerr := p.Unprotect(sealed)
	if uerr != nil {
		return Saved{}, true, ErrPassword
	}
	defer wipe(raw)
	var d remoteDoc
	if json.Unmarshal(raw, &d) != nil {
		return Saved{}, true, ErrPassword
	}
	if d.V != 3 {
		user, pw, _, lerr := loadCredential(dir, p)
		return Saved{User: user, Password: pw}, true, lerr
	}
	e := Endpoint{Host: d.Host, Port: d.Port, IP: d.IP, TLS: TLSSettings{Mode: d.TLSMode, CACert: d.CACert, ServerName: d.ServerName}}
	if !e.Valid() || (d.Pass != "" && !ValidPassword(d.Pass)) || (d.User != "" && !ValidUser(d.User)) {
		return Saved{}, true, ErrPassword
	}
	return Saved{User: d.User, Password: d.Pass, Remote: &e}, true, nil
}
