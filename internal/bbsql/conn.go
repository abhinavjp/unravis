// conn.go opens the single local SQL connection (C4 timeouts, C5 one
// connection, C12 local-only) and gates every send through the allowlist (C1).
// Integrated auth by default; a stored SQL login is optional (login.go). Errors carry fixed
// codes and sentences, never driver text.
//
// W8-01: OpenContext threads the caller's context through the WHOLE connect
// lifecycle (certificate parse, dial, prelogin/TLS, auth) and the query path;
// the dialer clamps every driver SetDeadline to the absolute connect deadline
// so per-I/O timeouts cannot extend it, and a cancelled query closes the
// physical connection so the driver's cancel-drain cannot outlive the budget.
// W8-02: every physical connection is admitted through CheckCeiling on that
// exact connection BEFORE database/sql can use it (ceilingConnector), so pool
// expiry and ErrBadConn retries can never run a sampler on an unproved
// generation. W8-06: there is no driver Ping — the driver's own `select 1;`
// never reaches the wire; the first statements on a new connection are the
// approved, tagged ceiling controls.
package bbsql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// Fixed error codes; messages are fixed sentences, never driver text.
const (
	CodeRemoteTarget = "remote-target"
	CodeConnect      = "connect-failed"
	CodeNotAllowed   = "not-allowlisted"
	CodeTimeout      = "query-timeout"
	CodeQuery        = "query-failed"
)

// CodeTrustNotThisPC: skipping the certificate check was asked for a server that is not this PC.
const CodeTrustNotThisPC = "trust-not-this-pc"

// TrustNotThisPCText is the plain sentence for CodeTrustNotThisPC.
const TrustNotThisPCText = "Skipping the certificate check is only allowed for SQL Server on this PC."

var errTrustNotThisPC = &Error{CodeTrustNotThisPC, TrustNotThisPCText}

const (
	appName        = "Unravis Blackbox SQL"
	connectTimeout = 5 * time.Second // C4 connect budget
)

// Error is a fixed-code error; driver messages (host/login/DSN parts) are
// never wrapped or surfaced.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

var errNotAllowed = &Error{CodeNotAllowed, "The statement is not on the allowlist."}

// splitTarget trims the optional lpc: prefix and splits host\instance. ok is
// false when an instance part is present but empty or carries unsafe chars.
func splitTarget(server string) (host, instance string, lpc, ok bool) {
	s := strings.TrimSpace(server)
	if len(s) >= 4 && strings.EqualFold(s[:4], "lpc:") {
		s, lpc = s[4:], true
	}
	host = s
	if i := strings.IndexByte(s, '\\'); i >= 0 {
		host, instance = s[:i], s[i+1:]
		if instance == "" || strings.ContainsAny(instance, "/\\;=@'\":,?#%& \t\r\n") {
			return "", "", lpc, false
		}
	}
	return host, instance, lpc, true
}

// CheckLocalTarget enforces C12: only the local machine, optionally with an
// instance, is valid; anything else fails "remote-target" before connecting.
func CheckLocalTarget(server string) error {
	host, instance, lpc, ok := splitTarget(server)
	if !ok {
		return &Error{CodeRemoteTarget, "Only the local SQL Server can be monitored."}
	}
	if host == "" && instance == "" && lpc {
		return nil // bare "lpc:" is the local default instance
	}
	if ipv6Loopback(host) {
		return errIPv6ThisPC // lpc: too: connDSN drops the hint and dials TCP
	}
	switch strings.ToLower(host) {
	case ".", "(local)", "localhost", "127.0.0.1":
		return nil
	}
	if ownName(host) {
		return nil
	}
	return &Error{CodeRemoteTarget, "Only the local SQL Server can be monitored."}
}

// errIPv6ThisPC refuses a typed "::1" before any connection. It was added (SWP-1129-3) while the listener check read the IPv4 table
// only. Since SWP-1126-2 the check reads the IPv4 and IPv6 tables, so a connection over [::1] can be checked, but a typed "::1"
// stays refused here (no change of behaviour): "." and "localhost" reach the same SQL Server. Only "localhost" (or "."), when it
// resolves to ::1, reaches the listener check over IPv6, and is judged there by the same trust rule as an IPv4 connection.
var errIPv6ThisPC = &Error{CodeRemoteTarget, "The recorder reaches SQL Server on this PC over IPv4 only. Use . or localhost in place of ::1."}

// ipv6Loopback says whether host is the IPv6 loopback in any spelling (::1, 0:0:0:0:0:0:0:1, ::0001). A bracketed "[::1]" is not a
// SQL Server name, and the shared this-PC table (testdata/this-pc-table.json, which the page follows too) says it is not this PC.
// An IPv4-mapped address such as ::ffff:127.0.0.1 is IPv4 and is not counted here.
func ipv6Loopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.To4() == nil && ip.IsLoopback()
}

// thisMachineHost is the one shared "this PC" rule (bbmongo.ThisMachineHost: host name, FQDN, own addresses, localhost; a name is
// resolved at call time and every IPv4 answer must be loopback or an own interface; IPv6 never). A variable so tests can fake it.
var thisMachineHost = bbmongo.ThisMachineHost

// ownName says whether host (a plain name or an IPv4 literal, no port) is this PC's own host name, FQDN or own address. A loopback
// literal other than 127.0.0.1 stays refused here (the fixed list above is the whole loopback rule), and anything that is not a
// plain host name never reaches the resolver.
func ownName(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.To4() == nil {
			return false
		}
	} else if !anchorHostRe.MatchString(host) {
		return false
	}
	return thisMachineHost(host)
}

// ThisPCServer says whether server (as typed: optional lpc:, host\instance, or host,port / host:port) names SQL Server on this PC.
// ::1 is this PC too: only the recorder's own connection refuses it (errIPv6ThisPC), the health check's driver can still use it.
func ThisPCServer(server string) bool {
	if err := CheckLocalTarget(server); err == nil || err == errIPv6ThisPC {
		return true
	}
	s := strings.TrimSpace(server)
	if i := strings.LastIndexAny(s, ",:"); i > 0 && !strings.Contains(s[:i], ":") && !strings.ContainsRune(s, '\\') {
		if p, err := strconv.Atoi(s[i+1:]); err == nil && p >= 1 && p <= 65535 {
			return CheckLocalTarget(s[:i]) == nil
		}
	}
	return false
}

// ConnConfig: the local target plus the owner's trust anchors, which let
// encrypt=true verify the local instance's certificate; with no anchor the
// default self-signed cert still fails closed (connect-failed). The per-query
// C4 budgets (3 s / 5 s) are NOT configurable: the runner derives them from
// each sampler's cadence, so a config file cannot widen a timeout.
type ConnConfig struct {
	Server string
	// Port is the TCP port of the LOCAL instance (BL-811), 1..65535, or 0 for
	// the driver default. It applies only to a local server, never with an
	// instance in Server (a named instance finds its own port through SQL
	// Browser), and a remote server keeps the port in its own name.
	Port int
	// ServerCertificate is the absolute path to the instance certificate PEM.
	// The driver byte-pins it (serverCertificate=<path>): the handshake only
	// succeeds when the server presents exactly this certificate. Mutually
	// exclusive with Certificate.
	ServerCertificate string
	// Certificate is the absolute path to the CA PEM that issued the instance
	// certificate (chain validation). Must be paired with HostNameInCertificate.
	Certificate string
	// HostNameInCertificate is the name the CA-issued certificate must carry
	// (certificate=<CA PEM> + hostnameincertificate=<name>).
	HostNameInCertificate string
	// Login, when set, replaces integrated auth with a stored SQL login (see
	// login.go) and allows a server on another machine. TLS stays on.
	Login *Login
	// TrustServerCertificate accepts an unverified certificate. It is honoured
	// ONLY with a Login and no trust anchor, and is the owner's explicit choice.
	// It encrypts the link but does not prove who answers: on a remote server
	// anyone on the network path could read the login, so it is for a server
	// the owner knows and a network the owner trusts.
	TrustServerCertificate bool
}

// anchorHostRe is the certificate host-name shape: letters, digits, dots and
// dashes only — no scheme, port, path or credential characters can ride along.
var anchorHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

// validAnchorPath reports whether p is an owner-supplied certificate path:
// absolute, a PEM/DER file the driver can read, and carrying no credentials or
// DSN metacharacters.
func validAnchorPath(p string) bool {
	if p == "" || !filepath.IsAbs(p) {
		return false
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".pem", ".der":
	default:
		return false
	}
	if strings.ContainsAny(p, ";=@'\"\t\r\n") {
		return false
	}
	lower := strings.ToLower(p)
	for _, tok := range []string{"password", "user id", "pwd"} {
		if strings.Contains(lower, tok) {
			return false
		}
	}
	return true
}

// validateAnchors enforces the trust-anchor shape: absolute credential-free
// paths, the CA pair set together, and the two anchor modes never mixed (the
// driver rejects the mix too).
func validateAnchors(cfg ConnConfig) error {
	bad := &Error{CodeConnect, "The local SQL connection settings are invalid."}
	if cfg.ServerCertificate != "" && cfg.Certificate != "" {
		return bad
	}
	if cfg.ServerCertificate != "" {
		if !validAnchorPath(cfg.ServerCertificate) || cfg.HostNameInCertificate != "" {
			return bad
		}
		return nil
	}
	if cfg.Certificate == "" && cfg.HostNameInCertificate == "" {
		return nil // no anchor: encrypt=true still fails closed on self-signed
	}
	if cfg.Certificate == "" || cfg.HostNameInCertificate == "" {
		return bad // the CA pair must be set together
	}
	if !validAnchorPath(cfg.Certificate) || !anchorHostRe.MatchString(cfg.HostNameInCertificate) {
		return bad
	}
	return nil
}

// validatePort enforces the local-port shape (BL-811): 0 is unset, otherwise
// 1..65535, never together with an instance (the instance already names its
// port through SQL Browser) and never on a remote server, which carries its
// own port in its name.
func validatePort(cfg ConnConfig) error {
	if cfg.Port == 0 {
		return nil
	}
	bad := &Error{CodeConnect, "The local SQL connection settings are invalid."}
	if cfg.Port < 1 || cfg.Port > 65535 || remoteWithLogin(cfg) {
		return bad
	}
	if _, instance, _, _ := splitTarget(cfg.Server); instance != "" {
		return bad
	}
	return nil
}

// connDSN builds the driver URL: integrated auth (no user/password), encrypt
// on, fixed app name, 5 s connect/dial timeouts. The lpc: hint is dropped: the
// shared-memory dialer is Windows-only and cannot be imported here, so the
// same local host is reached over TCP. An owner-supplied trust anchor is added
// as serverCertificate (byte-pin) or certificate+hostnameincertificate (CA
// chain); trustservercertificate is set only for a stored login the owner chose to trust. Test seam.
func connDSN(cfg ConnConfig) (string, error) {
	if err := CheckTarget(cfg); err != nil {
		return "", err
	}
	if err := validateAnchors(cfg); err != nil {
		return "", err
	}
	if err := validatePort(cfg); err != nil {
		return "", err
	}
	if cfg.Login != nil {
		if err := cfg.Login.Validate(); err != nil {
			return "", err
		}
	}
	var u url.URL
	if remoteWithLogin(cfg) {
		t, _ := splitRemote(cfg.Server) // CheckTarget proved it parses
		u = url.URL{Scheme: "sqlserver", Host: t.host}
		if t.port != 0 {
			u.Host = net.JoinHostPort(t.host, strconv.Itoa(t.port))
		} else if strings.Contains(t.host, ":") {
			// An IPv6 literal must carry a port for the driver to read it as an address.
			u.Host = net.JoinHostPort(t.host, "1433")
		}
		if t.instance != "" {
			u.Path = "/" + t.instance
		}
	} else {
		host, instance, _, _ := splitTarget(cfg.Server)
		if host == "" {
			host = "."
		}
		u = url.URL{Scheme: "sqlserver", Host: host}
		if cfg.Port != 0 {
			u.Host = net.JoinHostPort(host, strconv.Itoa(cfg.Port))
		}
		if instance != "" {
			u.Path = "/" + instance
		}
	}
	if cfg.Login != nil {
		u.User = url.UserPassword(cfg.Login.User, cfg.Login.Password)
	}
	q := url.Values{}
	q.Set("app name", appName)
	q.Set("encrypt", "true")
	q.Set("connection timeout", "5")
	q.Set("dial timeout", "5")
	if cfg.ServerCertificate != "" {
		q.Set("servercertificate", cfg.ServerCertificate)
	} else if cfg.Certificate != "" {
		q.Set("certificate", cfg.Certificate)
		q.Set("hostnameincertificate", cfg.HostNameInCertificate)
	} else if cfg.Login != nil && cfg.TrustServerCertificate {
		q.Set("trustservercertificate", "true")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ConnMaxLifetime is the C5 connection lifetime. It is exported because the
// runner has to know when database/sql is allowed to have re-created the
// physical connection on its own: a silent recycle is a new connect, and the
// rights ceiling must be re-proven at a new connect.
const ConnMaxLifetime = time.Hour

// C5: exactly one connection, one idle kept, recycled after one hour.
type poolSettings struct {
	maxOpen, maxIdle int
	maxLifetime      time.Duration
}

var pool = poolSettings{maxOpen: 1, maxIdle: 1, maxLifetime: ConnMaxLifetime}

func applyPool(db *sql.DB, p poolSettings) {
	db.SetMaxOpenConns(p.maxOpen)
	db.SetMaxIdleConns(p.maxIdle)
	db.SetConnMaxLifetime(p.maxLifetime)
}

// openDB is the constructor seam tests use to observe Open's *sql.DB.
var openDB = sql.OpenDB

// connectInner is the driver-connector factory seam OpenContext admits through
// (W8-01/W8-02/W8-06). nil means the real go-mssqldb connector built from the
// parsed config and the per-connect clamped loopback dialer; production never
// sets it. A test sets it to a fake database/sql/driver connector so the WHOLE
// OpenContext path — no-Ping acquisition, per-physical-connection ceiling
// admission and the cancellable connect watchdog — can be proven without a
// live server. It receives the same config and clamped dialer production uses, so
// a test can prove which database a connection asked for.
var connectInner func(cfg msdsn.Config, d mssql.Dialer) driver.Connector

// lookupIP is the resolver seam for the loopback dial assert (hosts-file
// aware, like the driver's own pre-dial resolution).
var lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// errNotLoopback refuses any dial whose resolved address is not loopback. It
// closes the hosts-file / lpc-to-TCP downgrade gap: CheckLocalTarget gates the
// NAME, this gates the ADDRESS actually dialed after resolution.
var errNotLoopback = errors.New("bbsql: refusing a non-loopback SQL address")

// loopbackDialer is the post-resolution C12 assert in the dial path. The
// driver resolves the host and hands the address here; every resolved IP must
// be loopback or the dial is refused before any TLS handshake or auth. The
// dial is pinned to the resolved loopback IP (no second resolution).
//
// W8-01: when deadline is set, the dialed socket's deadlines are CLAMPED to
// that absolute instant until released is set (the connect finished). The
// driver resets the socket deadline to now+ConnTimeout on every I/O
// (go-mssqldb/net.go); without the clamp a peer supplying partial prelogin or
// TLS bytes could stretch the 5 s connect budget without bound. After the
// connect is released, query I/O uses the driver's normal per-query deadlines.
type loopbackDialer struct {
	deadline time.Time    // absolute connect deadline; zero means no clamp
	released *atomic.Bool // set once the connect lifecycle finished
	remote   bool         // a stored login reaches another machine: no loopback assert
}

func (d loopbackDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		addrs, err := lookupIP(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, errNotLoopback
	}
	for _, ip := range ips {
		if d.remote {
			// A remote target is the owner's choice; only addresses that can
			// never be a SQL server are refused.
			if ip.IsUnspecified() || ip.IsMulticast() {
				return nil, errNotLoopback
			}
		} else if !ip.IsLoopback() && !thisMachineHost(ip.String()) {
			// Loopback, or an address of one of this PC's own interfaces (its own name or FQDN resolves to one). Anything else is refused.
			return nil, errNotLoopback
		}
	}
	var dl net.Dialer
	start := time.Now()
	c, err := dl.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
	if err != nil {
		return nil, err
	}
	// SWP-1129-3: a connection to this PC is checked BEFORE the driver writes its first byte (PRELOGIN, then TLS, then the login).
	// Any local user may open a port above 1023 while SQL Server is stopped, so a loopback address alone does not say who answers.
	// Only a TCP connection carries PRELOGIN, TLS and the login. The driver's SQL Browser lookup for a named instance is a UDP
	// datagram on 1434 that only names a port; the TCP dial to that port is checked here like any other, so the browser query is
	// left alone (checking it would refuse every named instance: the listener table holds TCP rows only).
	if isTCP(network) && (!d.remote || thisPCAddress(ips[0])) {
		if err := checkListener(c, port, start); err != nil {
			_ = c.Close()
			return nil, err
		}
	}
	if !d.deadline.IsZero() && d.released != nil {
		return clampedConn{Conn: c, dialer: d}, nil
	}
	return c, nil
}

// CodeListenerNotTrusted (SWP-1129-3): the program that accepted the connection to SQL Server on this PC could not be confirmed as a
// Windows service or a service account (or the table, process or service list could not be read), so nothing was sent to it (no PRELOGIN, no TLS, no login, no password).
const CodeListenerNotTrusted = "listener-not-trusted"

// ListenerNotTrustedText is the plain sentence for CodeListenerNotTrusted.
const ListenerNotTrustedText = "The recorder could not confirm that the program on the local SQL Server port is a Windows service or runs under a service account, so it sent it nothing."

// isTCP says whether network is a TCP network name as net.Dial takes it.
func isTCP(network string) bool { return network == "tcp" || network == "tcp4" || network == "tcp6" }

var errListenerNotTrusted = &Error{CodeListenerNotTrusted, ListenerNotTrustedText}

// listenerCheck says whether the program that accepted conn (a TCP connection to port on this PC) may be sent anything. It is the
// one listener-owner check the Redis and Mongo collectors use (bbredis.ConnTrustedSince: the owner of the server end of THIS
// connection must run under a service account or be an active Windows service, and be older than its socket and than dialStart;
// the IPv4 and IPv6 tables are read, and no row or any lookup failure is refused; off Windows nothing is refused). A variable so
// tests run without Windows.
var listenerCheck func(conn net.Conn, port int, dialStart time.Time) error = bbredis.ConnTrustedSince

// checkListener runs listenerCheck and turns any refusal into the one fixed error.
func checkListener(c net.Conn, port string, dialStart time.Time) error {
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 || listenerCheck(c, p, dialStart) != nil {
		return errListenerNotTrusted
	}
	return nil
}

// ownAddrs lists this PC's interface addresses (both families). A variable so tests can fake it.
var ownAddrs = func() ([]net.Addr, error) { return net.InterfaceAddrs() }

// thisPCAddress says whether ip is this PC: loopback or one of its own interface addresses, IPv4 or IPv6. A remote target (a stored
// login with a server name) that resolves to this PC is checked like a local one. If the addresses cannot be listed the answer is
// "this PC", so the check runs (and refuses what it cannot prove) rather than being skipped.
//
// It is deliberately not thisMachineHost: that rule decides whether a typed target is ALLOWED, so it fails closed (an unlistable or
// IPv6 address is "not this PC" and the target is refused). Here the answer decides whether the listener check is SKIPPED, so the
// safe side is the opposite: an own IPv6 address or a failed listing must count as this PC, or the check would be skipped.
func thisPCAddress(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	addrs, err := ownAddrs()
	if err != nil {
		return true
	}
	for _, a := range addrs {
		var own net.IP
		switch v := a.(type) {
		case *net.IPNet:
			own = v.IP
		case *net.IPAddr:
			own = v.IP
		}
		if own != nil && own.Equal(ip) {
			return true
		}
	}
	return false
}

// clampedConn refuses any deadline later than the absolute connect deadline
// while the connect is still in flight. The driver's per-I/O SetDeadline calls
// go through here, so prelogin, the TLS handshake and auth all share ONE
// absolute budget that cannot be extended by partial progress.
type clampedConn struct {
	net.Conn
	dialer loopbackDialer
}

func (c clampedConn) clamp(t time.Time) time.Time {
	if !c.dialer.released.Load() && t.After(c.dialer.deadline) {
		return c.dialer.deadline
	}
	return t
}

func (c clampedConn) SetDeadline(t time.Time) error {
	return c.Conn.SetDeadline(c.clamp(t))
}

func (c clampedConn) SetReadDeadline(t time.Time) error {
	return c.Conn.SetReadDeadline(c.clamp(t))
}

func (c clampedConn) SetWriteDeadline(t time.Time) error {
	return c.Conn.SetWriteDeadline(c.clamp(t))
}

// ceilingConnector admits EVERY physical connection through the C8 ceiling on
// that exact connection before database/sql may use it (W8-02/W9-02). A pool
// expiry, a bad-connection retry or a reconnect therefore can never run a
// sampler on a generation that has not passed: database/sql calls Connect for
// each new physical connection, and a failed admission closes it and surfaces
// the fixed ceiling error. The connect itself is bounded by the caller's
// context (W8-01): a watchdog returns within budget even though the driver's
// prelogin/TLS handshake ignores contexts, and the clamped dialer guarantees
// the orphaned attempt dies at the absolute deadline and is closed.
type ceilingConnector struct {
	cfg msdsn.Config
	// inner builds the driver connector with the per-connect dialer. Test seam;
	// nil means the real go-mssqldb connector.
	inner func(cfg msdsn.Config, d mssql.Dialer) driver.Connector
	// remote replaces the loopback assert with the remote dial rules (a stored
	// login and a server on another machine).
	remote bool
}

func (c ceilingConnector) Driver() driver.Driver { return &mssql.Driver{} }

func (c ceilingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(connectTimeout)
	}
	d := loopbackDialer{deadline: deadline, released: &atomic.Bool{}, remote: c.remote}
	inner := c.inner
	if inner == nil {
		inner = func(cfg msdsn.Config, dl mssql.Dialer) driver.Connector {
			mc := mssql.NewConnectorConfig(cfg)
			mc.Dialer = dl
			return mc
		}
	}
	conn, err := connectGuarded(ctx, inner(c.cfg, d))
	if err != nil {
		// The clamp stays on: when the watchdog gave up, the driver's attempt is
		// still running on the dialed socket, and only the clamp makes it die at
		// the absolute deadline instead of resetting its deadline on every I/O.
		return nil, err
	}
	d.released.Store(true) // the connect lifecycle is over; query I/O is unclamped
	// C8 admission on THIS physical connection, before it is exposed. The
	// guarded wrapper closes the connection if the budget expires mid-proof,
	// so the driver's cancel-drain cannot stretch the connect either.
	g := guardedConn{Conn: conn, dead: &atomic.Bool{}}
	if err := CheckCeiling(ctx, pinnedQueryer{conn: g}); err != nil && RightsWarning(err) == "" {
		_ = conn.Close()
		return nil, err
	}
	return g, nil
}

// connectGuarded runs the driver's Connect under a hard watchdog: the caller
// returns within the context budget even when the driver is stuck in a
// context-less prelogin read or TLS handshake. An orphaned attempt is closed
// when it finally answers (its socket is already clamped to the deadline, so
// it cannot linger past it by more than one I/O step).
func connectGuarded(ctx context.Context, inner driver.Connector) (driver.Conn, error) {
	type result struct {
		conn driver.Conn
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		conn, err := inner.Connect(ctx)
		// go-mssqldb returns a typed-nil *mssql.Conn inside the driver.Conn interface together with an error, and a non-nil
		// connection together with an error on its ResetSession path. Neither may reach a caller or the orphan closer below:
		// Close on the typed nil dereferences nil and kills the recorder process; the other would leak a socket.
		if err != nil {
			if !isNilConn(conn) {
				_ = conn.Close()
			}
			conn = nil
		} else if isNilConn(conn) {
			conn, err = nil, errors.New("sql driver returned no connection")
		}
		ch <- result{conn, err}
	}()
	if ctx.Done() == nil {
		r := <-ch
		return r.conn, r.err
	}
	select {
	case r := <-ch:
		return r.conn, r.err
	case <-ctx.Done():
		go func() {
			defer orphanDone()
			r := <-ch
			if r.conn != nil {
				_ = r.conn.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// orphanDone runs when an abandoned connect attempt has finished and been cleaned up. A test seam; production does nothing.
var orphanDone = func() {}

// isNilConn says whether c is nil or an interface holding a nil pointer (the driver's typed nil).
func isNilConn(c driver.Conn) bool {
	if c == nil {
		return true
	}
	v := reflect.ValueOf(c)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// guardedConn forwards the driver connection but watches every statement's
// context: when the budget expires it CLOSES the physical connection, which
// aborts the driver's attention/cancel-drain (go-mssqldb drains with fresh
// background timeouts otherwise) and invalidates the session. database/sql
// discards the closed connection (IsValid) and the next use goes through
// ceilingConnector.Connect again — a new generation, a new proof. It does NOT
// forward driver.Pinger: a Ping would send the driver's untagged `select 1;`
// outside the allowlist (W8-06).
//
// The closed mark is kept here, not left to the driver: go-mssqldb's Close
// does not clear its own IsValid, so a statement that finished just as its
// budget ran out would otherwise put a closed connection back in the pool.
type guardedConn struct {
	driver.Conn
	dead *atomic.Bool // set when a budget closed the physical connection
}

// budgetCloser is what a statement watch closes: the physical connection,
// marked dead on its guardedConn first so database/sql discards it.
type budgetCloser struct {
	driver.Conn
	dead *atomic.Bool
}

func (b budgetCloser) Close() error {
	if b.dead != nil {
		b.dead.Store(true)
	}
	return b.Conn.Close()
}

func (g guardedConn) isDead() bool { return g.dead != nil && g.dead.Load() }

func (g guardedConn) Prepare(query string) (driver.Stmt, error) {
	s, err := g.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return guardedStmt{Stmt: s, conn: budgetCloser(g)}, nil
}

func (g guardedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	var s driver.Stmt
	var err error
	if pc, ok := g.Conn.(driver.ConnPrepareContext); ok {
		s, err = pc.PrepareContext(ctx, query)
	} else {
		s, err = g.Conn.Prepare(query)
	}
	if err != nil {
		return nil, err
	}
	return guardedStmt{Stmt: s, conn: budgetCloser(g)}, nil
}

func (g guardedConn) ResetSession(ctx context.Context) error {
	if g.isDead() {
		return driver.ErrBadConn
	}
	if sr, ok := g.Conn.(driver.SessionResetter); ok {
		return sr.ResetSession(ctx)
	}
	return nil
}

func (g guardedConn) IsValid() bool {
	if g.isDead() {
		return false
	}
	if v, ok := g.Conn.(driver.Validator); ok {
		return v.IsValid()
	}
	return true
}

// guardedStmt closes the physical connection when the statement's context is
// cancelled, so cancellation is a hard return bound, not a cooperative one.
type guardedStmt struct {
	driver.Stmt
	conn driver.Conn
}

func (s guardedStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	qc, ok := s.Stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, &Error{CodeQuery, "The query could not be run."}
	}
	stop := watchBudget(ctx, s.conn)
	rows, err := qc.QueryContext(ctx, args)
	stop()
	if ctx.Err() != nil {
		// Deterministic invalidation within budget: a cancelled query never
		// leaves a reusable physical connection behind (W8-01/W8-02).
		_ = s.conn.Close()
	}
	return rows, err
}

func (s guardedStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	ec, ok := s.Stmt.(driver.StmtExecContext)
	if !ok {
		return nil, &Error{CodeQuery, "The query could not be run."}
	}
	stop := watchBudget(ctx, s.conn)
	res, err := ec.ExecContext(ctx, args)
	stop()
	if ctx.Err() != nil {
		_ = s.conn.Close()
	}
	return res, err
}

// watchBudget closes conn when ctx is done while the statement is still running. The returned stop ends the watch. A context
// that is cancelled only AFTER stop (the caller's deferred cancel) must never close the connection: the goroutine may be
// scheduled late and then see both channels ready, so the done channel wins. A context that was already cancelled when the
// statement ended is handled by the callers, which check ctx.Err() right after stop and close the connection themselves
// (W8-01), so cancellation stays a hard guarantee without this goroutine racing a finished, healthy statement.
func watchBudget(ctx context.Context, conn driver.Conn) func() {
	if ctx.Done() == nil {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			select {
			case <-done:
				// The statement had already finished; the caller decides about a cancelled context.
			default:
				_ = conn.Close()
			}
		case <-done:
		}
	}()
	return func() { close(done) }
}

// pinnedQueryer sends the ceiling controls on ONE physical driver connection,
// so the proof and every later sample refer to the same established session
// (W8-02). go-mssqldb's Prepare is a thin wrapper: a parameterless statement
// is sent as the exact SQLBatch text, so nothing outside the allowlist reaches
// the wire.
type pinnedQueryer struct{ conn driver.Conn }

func (p pinnedQueryer) Query(ctx context.Context, text string) ([]Row, error) {
	if !isAllowedCtx(ctx, text) {
		return nil, errNotAllowed
	}
	var stmt driver.Stmt
	var err error
	if pc, ok := p.conn.(driver.ConnPrepareContext); ok {
		stmt, err = pc.PrepareContext(ctx, text)
	} else {
		stmt, err = p.conn.Prepare(text)
	}
	if err != nil {
		return nil, fixedStatementQueryError(ctx, text, err)
	}
	defer stmt.Close()
	qc, ok := stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, &Error{CodeQuery, "The query result could not be read."}
	}
	rows, err := qc.QueryContext(ctx, nil)
	if err != nil {
		return nil, fixedStatementQueryError(ctx, text, err)
	}
	defer rows.Close()
	cols := rows.Columns()
	limit := statementCap(text) + 1
	var out []Row
	dest := make([]driver.Value, len(cols))
	for len(out) < limit {
		if err := rows.Next(dest); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fixedStatementQueryError(ctx, text, err)
		}
		r := Row{}
		for i, c := range cols {
			v := dest[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			r[c] = v
		}
		out = append(out, r)
	}
	return out, nil
}

// Open checks C12 first and opens one integrated-auth connection under the
// default connect budget. It is the context-free compatibility form; the
// runner's context-aware seam is OpenContext / DefaultConnectContext.
func Open(cfg ConnConfig) (*sql.DB, error) {
	return OpenContext(context.Background(), cfg)
}

// OpenContext opens the single local SQL connection under the caller's
// context, bounded by the C4 5 s connect budget. Certificate loading, dial,
// prelogin/TLS and auth all share that one absolute budget, and the first
// physical connection is admitted through the C8 ceiling before OpenContext
// returns. There is NO driver Ping (W8-06): db.Conn acquires the connection
// without sending any SQL of its own, so the startup transcript contains only
// the approved, tagged ceiling controls. Failures are fixed-code errors; a
// failed ceiling proof keeps its C8 origin (W9-03).
func OpenContext(ctx context.Context, cfg ConnConfig) (*sql.DB, error) {
	return openDatabase(ctx, cfg, "")
}

// openDatabase is OpenContext with the session's database chosen ("" keeps the login's default). The name is set as a typed field on
// a copy of the parsed config: it is never put in a DSN, where it could carry a setting of its own. The config was parsed for this
// connection alone, so its maps and TLS settings are shared with no other connection.
func openDatabase(ctx context.Context, cfg ConnConfig, database string) (*sql.DB, error) {
	if err := CheckTarget(cfg); err != nil {
		return nil, err
	}
	dsn, err := connDSN(cfg)
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	// msdsn.Parse reads the owner's trust-anchor files; bound that loading too
	// (a stalled certificate read must not outlive the connect budget). The
	// abandoned parse goroutine finishes on its own; it holds no connection.
	type parsed struct {
		cfg msdsn.Config
		err error
	}
	ch := make(chan parsed, 1)
	go func() {
		mc, perr := msdsn.Parse(dsn)
		ch <- parsed{mc, perr}
	}()
	var mcfg msdsn.Config
	select {
	case p := <-ch:
		if p.err != nil {
			return nil, &Error{CodeConnect, "The local SQL connection settings are invalid."}
		}
		mcfg = p.cfg
	case <-cctx.Done():
		return nil, classified(CodeConnectTimeout)
	}
	dbcfg := mcfg
	if database != "" {
		dbcfg.Database = database
	}
	db := openDB(ceilingConnector{cfg: dbcfg, inner: connectInner, remote: remoteWithLogin(cfg)})
	applyPool(db, pool)
	// Acquire the physical connection WITHOUT a Ping: Connect runs the ceiling
	// admission on it, and closing the handle returns it to the idle pool for
	// the runner's first query (C5: one connection).
	conn, err := db.Conn(cctx)
	if err != nil {
		db.Close()
		// C7 needs this distinction: a refused login or a missing grant is
		// terminal for the service (auto-off, owner-only re-enable), while an
		// instance that is simply down or slow must only back off. A failed C8
		// proof keeps its origin so the runner latches at once (W9-03).
		if IsCeilingFailure(err) {
			return nil, err
		}
		if e := Classify(err); e.Code != CodeFailed {
			return nil, e
		}
		return nil, &Error{CodeConnect, "Could not connect to the local SQL Server."}
	}
	_ = conn.Close()
	return db, nil
}

// ConnectFuncContext is the context-aware connect seam (W8-01): the runner
// threads its tick/service context through connect so service Stop reaches an
// in-progress connect. DefaultConnectContext is the production implementation;
// tests inject a fake. The runner-side wiring (Runner.Connect / reconnect)
// belongs to the runner owner.
type ConnectFuncContext func(ctx context.Context, cfg ConnConfig) (Queryer, func() error, error)

// DefaultConnectContext opens the ceiling-admitted connection under ctx and
// hands back the send seam with its closer.
func DefaultConnectContext(ctx context.Context, cfg ConnConfig) (Queryer, func() error, error) {
	db, err := OpenContext(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	return DBQueryer{DB: db}, db.Close, nil
}

// DefaultConnectDatabase is DefaultConnectContext for a session in the named database (querystore.go): the same dialer, TLS, login and
// server-level ceiling admission, on a connection of its own that the caller closes.
func DefaultConnectDatabase(ctx context.Context, cfg ConnConfig, database string) (Queryer, func() error, error) {
	if !usableDatabaseName(database) {
		return nil, nil, classified(CodeDatabase)
	}
	db, err := openDatabase(ctx, cfg, database)
	if err != nil {
		return nil, nil, err
	}
	return DBQueryer{DB: db}, db.Close, nil
}

// Row is one result row: column name to driver value ([]byte becomes string).
type Row map[string]any

// Queryer is the send seam: samplers and the runner test against a fake.
type Queryer interface {
	Query(ctx context.Context, text string) ([]Row, error)
}

// DBQueryer is the real Queryer over the single *sql.DB; it re-checks the
// allowlist so no path can send unlisted text. It reads at most the C6 cap+1
// rows for the statement (MaxRows overrides when > 0) and closes the result
// early: the reader stops at the boundary instead of materializing every row.
type DBQueryer struct {
	DB      *sql.DB
	MaxRows int
}

func (d DBQueryer) Query(ctx context.Context, text string) ([]Row, error) {
	if !isAllowedCtx(ctx, text) {
		return nil, errNotAllowed
	}
	limit := d.MaxRows
	if limit <= 0 {
		limit = statementCap(text) + 1 // C6: stop at cap+1, mark truncated later
	}
	rows, err := d.DB.QueryContext(ctx, text)
	if err != nil {
		return nil, fixedStatementQueryError(ctx, text, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, fixedStatementQueryError(ctx, text, err)
	}
	var out []Row
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, &Error{CodeQuery, "The query result could not be read."}
		}
		r := Row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			r[c] = vals[i]
		}
		out = append(out, r)
		if len(out) >= limit {
			break // C6 boundary: never read past cap+1
		}
	}
	rows.Close() // early close: the rest of the result set is not fetched
	if err := rows.Err(); err != nil {
		return nil, fixedStatementQueryError(ctx, text, err)
	}
	return out, nil
}

// fixedQueryError maps a driver failure to a fixed code, never driver text.
// The classification runs HERE, at the seam, because C7 needs the difference
// between "the login lacks a grant" and "the server is down": a permission or
// login failure goes straight to auto-off, while an ordinary query failure
// backs off and retries. Classify returns only fixed sentences, so C10 holds.
// An unclassifiable driver error keeps the generic query code.
func fixedQueryError(ctx context.Context, err error) error {
	// A failed C8 proof keeps its origin and its fixed code/sentence; the
	// runner latches on it (W9-03). Never flatten it into a generic query code.
	if IsCeilingFailure(err) {
		return err
	}
	if ctx.Err() != nil {
		return &Error{CodeTimeout, "The query did not finish within its time limit."}
	}
	if e := Classify(err); e.Code != CodeFailed {
		return e
	}
	return &Error{CodeQuery, "The query could not be run."}
}

// Query is the only send path: refuse non-allowlisted text (C1), apply the
// per-query C4 timeout. The runner owns the whole-tick budget and
// skip-if-running; no goroutines or tickers here.
func Query(ctx context.Context, q Queryer, text string, timeout time.Duration) ([]Row, error) {
	if !isAllowedCtx(ctx, text) {
		return nil, errNotAllowed
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rows, err := q.Query(qctx, text)
	if err != nil {
		// Keep a failed C8 proof's origin intact (W9-03); errors.As below would
		// otherwise unwrap it to the bare fixed error and lose the latch signal.
		if IsCeilingFailure(err) {
			return nil, err
		}
		var e *Error
		if errors.As(err, &e) {
			return nil, e
		}
		return nil, fixedStatementQueryError(qctx, text, err)
	}
	// C6 defense in depth: even a Queryer that over-returns is capped at
	// cap+1 here; DBQueryer already stops at the boundary itself.
	if limit := statementCap(text) + 1; len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
