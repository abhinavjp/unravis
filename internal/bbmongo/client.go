package bbmongo

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"syscall"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/auth"
)

// The errors carry fixed sentences only: the driver's own text can name the user or the host, so it is never passed on.
var (
	ErrUnreachable   = errors.New("bbmongo: the Mongo server could not be reached")
	ErrAuthRefused   = errors.New("bbmongo: the Mongo server refused the login")
	ErrNoAccess      = errors.New("bbmongo: the Mongo account may not run this command")
	ErrReplyTooLarge = errors.New("bbmongo: the Mongo reply is larger than the limit")
	ErrNotAllowed    = errors.New("bbmongo: the command is not on the allow list")
	ErrBadArgument   = errors.New("bbmongo: the database name or time is not valid")
	ErrTimeLimit     = errors.New("bbmongo: the Mongo command was stopped at its time limit")
	ErrCommandFailed = errors.New("bbmongo: the Mongo server answered the command with an error")

	// The TLS stages. Each is its own fixed sentence; the driver's text (which can name the host or the certificate) is never passed on.
	ErrTLSNeeded    = errors.New("bbmongo: the Mongo server closed a plain connection; it may require TLS")
	ErrTLSName      = errors.New("bbmongo: the certificate does not match the name that was typed")
	ErrTLSUntrusted = errors.New("bbmongo: the certificate's issuer is not trusted")
	ErrTLSInvalid   = errors.New("bbmongo: the certificate is expired or not valid yet")
	ErrTLSRefused   = errors.New("bbmongo: the Mongo server did not accept an encrypted connection")
)

const (
	appName          = "Unravis-Blackbox"
	connectTimeout   = 5 * time.Second
	selectionTimeout = 5 * time.Second

	// DefaultReplyCeiling bounds what one reply may hold; serverStatus with wiredTiger is tens of KB.
	DefaultReplyCeiling = 4 << 20

	codeUnauthorized = 13
	codeAuthFailed   = 18
	codeMaxTimeMS    = 50
)

// Runner is the test seam: the collector and the check helper see only this.
type Runner interface {
	Run(ctx context.Context, c Cmd) (bson.Raw, error)
}

type execFunc func(ctx context.Context, db string, doc bson.D) (bson.Raw, error)

// Client is one direct, single-connection, read-only session to the one server in the sealed credential.
type Client struct {
	mc      *mongo.Client
	exec    execFunc
	ceiling int
	dialer  *ctxDialer // nil in tests that bring their own exec
	tlsOn   bool
	probe   func(ctx context.Context) error // names the TLS stage that failed; nil when there is nothing to ask
}

// NewClient connects lazily (the driver dials on the first command). TLS follows the credential's mode (see tlsConfigFor). The
// password goes in an options.Credential, never in a URI.
func NewClient(c Credential) (*Client, error) {
	if !c.validRemotePin() {
		return nil, ErrUntrustedListener
	}
	d := newDialer()
	mc, err := mongo.Connect(clientOptionsWith(c, d))
	if err != nil {
		return nil, ErrUnreachable
	}
	cfg := tlsConfigFor(c)
	cl := &Client{mc: mc, ceiling: DefaultReplyCeiling, dialer: d, tlsOn: cfg != nil}
	cl.probe = func(ctx context.Context) error { return probeTLS(ctx, d, c.Host, c.Port, cfg) }
	cl.exec = cl.runCommand
	return cl, nil
}

// authMech is always explicit, so the driver never negotiates.
func authMech(c Credential) string {
	if c.Mech == "SCRAM-SHA-1" {
		return "SCRAM-SHA-1"
	}
	return "SCRAM-SHA-256"
}

func clientOptions(c Credential) *options.ClientOptions { return clientOptionsWith(c, newDialer()) }

func clientOptionsWith(c Credential, d *ctxDialer) *options.ClientOptions {
	d.pin = c.AcceptedRemote
	d.pinIP, _ = netip.ParseAddr(c.AcceptedRemoteIP)
	address := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	if d.pin != "" {
		address = d.pin
	}
	authSource := c.AuthDB
	if authSource == "" {
		authSource = DefaultAuthDB
	}
	o := options.Client().
		SetHosts([]string{address}).
		SetDirect(true).
		SetAuth(options.Credential{
			AuthMechanism: authMech(c),
			AuthSource:    authSource,
			Username:      c.User,
			Password:      c.Password,
		}).
		SetDialer(d).
		SetMaxPoolSize(1).
		SetAppName(appName).
		SetConnectTimeout(connectTimeout).
		SetServerSelectionTimeout(selectionTimeout).
		SetDisableOCSPEndpointCheck(true) // the recorder runs as SYSTEM: no outbound revocation lookups from it
	if cfg := tlsConfigFor(c); cfg != nil {
		o.SetTLSConfig(cfg)
	}
	return o
}

var errNoPeerCertificate = errors.New("bbmongo: the server sent no certificate")

// tlsConfigFor is the TLS setting of a credential, or nil for a plain connection. The name check is always against the TYPED host name
// (ServerName), while the dialer dials the checked literal IP.
//
//   - off (or empty with TLS false): nil.
//   - system: the machine's system roots.
//   - custom: only the CA text of the credential; the system roots are not added. A CA text that does not parse gives an EMPTY pool, so
//     every certificate fails as untrusted (never a fall back to the system roots).
//   - insecure: no certificate check, but a certificate must still be sent.
//
// Any other mode is treated as system: stricter, never plainer.
func tlsConfigFor(c Credential) *tls.Config {
	switch c.EffectiveTLSMode() {
	case TLSModeOff:
		return nil
	case TLSModeCustom:
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(c.CACert))
		return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: c.Host, RootCAs: pool}
	case TLSModeInsecure:
		return &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ServerName:         c.Host,
			InsecureSkipVerify: true, //nolint:gosec // the owner chose "skip verification" on purpose; a certificate must still be presented
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 {
					return errNoPeerCertificate
				}
				return nil
			},
		}
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: c.Host}
}

// Close ends the session.
func (c *Client) Close(ctx context.Context) {
	if c.mc != nil {
		_ = c.mc.Disconnect(ctx)
	}
}

// Run sends one allow-listed command and returns the reply. CmdProfileCount needs a database and a window start and
// goes through ProfileCount, so Run refuses it.
func (c *Client) Run(ctx context.Context, cmd Cmd) (bson.Raw, error) {
	db, doc, ok := cmd.build()
	if !ok {
		return nil, ErrNotAllowed
	}
	return c.send(ctx, db, doc)
}

// ProfileCount counts the profiler entries of database since the given time (counts only, no entry body).
func (c *Client) ProfileCount(ctx context.Context, database string, since time.Time) (bson.Raw, error) {
	if !ValidAuthDB(database) || since.IsZero() {
		return nil, ErrBadArgument
	}
	ctx, cancel := context.WithTimeout(ctx, profileMaxTimeMS*time.Millisecond)
	defer cancel()
	return c.send(ctx, database, profileCount(since))
}

func (c *Client) send(ctx context.Context, db string, doc bson.D) (bson.Raw, error) {
	raw, err := c.exec(ctx, db, doc)
	if err != nil {
		if c.dialer != nil && c.dialer.untrusted.Load() && !serverAnswered(err) {
			return nil, ErrUntrustedListener // server selection hides the dial error, so the dialer's flag is asked too
		}
		return nil, c.classifyFailure(ctx, err)
	}
	if len(raw) > c.ceiling {
		return nil, ErrReplyTooLarge
	}
	return raw, nil
}

func (c *Client) runCommand(ctx context.Context, db string, doc bson.D) (bson.Raw, error) {
	return c.mc.Database(db).RunCommand(ctx, doc).Raw()
}

// classifyFailure is classify plus the TLS stage. The driver reports a connection that failed only as a server selection timeout, so
// when the error carries no stage of its own the client asks the server once more, on a short connection that sends no login.
func (c *Client) classifyFailure(ctx context.Context, err error) error {
	out := classifyMode(err, c.tlsOn)
	if out == ErrUnreachable && c.probe != nil && !serverAnswered(err) {
		pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
		defer cancel()
		if p := c.probe(pctx); p != nil {
			return p
		}
	}
	return out
}

// classifyMode is classify knowing whether TLS was on: a connection that closes on a plain client is the TLS-needed stage.
func classifyMode(err error, tlsOn bool) error {
	out := classify(err)
	if out == ErrUnreachable && !tlsOn && isClosed(err) {
		return ErrTLSNeeded
	}
	return out
}

// isClosed says the peer ended the connection (EOF, reset, closed) rather than not answering.
func isClosed(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)
}

// classify maps any driver error to a fixed one.
func classify(err error) error {
	if IsUntrusted(err) {
		return ErrUntrustedListener
	}
	var ce mongo.CommandError
	if errors.As(err, &ce) {
		switch ce.Code {
		case codeUnauthorized:
			return ErrNoAccess
		case codeAuthFailed:
			return ErrAuthRefused
		}
	}
	if isAuthError(err) {
		return ErrAuthRefused
	}
	if t := classifyTLS(err); t != nil {
		return t
	}
	return classifyCommand(err)
}

// classifyCommand tells a command cut at its time limit (by the server, or by the deadline while the answer was awaited) and one the
// server answered with an error from a server that was not reached. The driver also wraps a broken connection in a CommandError, with
// code 0: that one stays unreachable. A deadline that ran out before a connection was found is no CommandError, so it does too.
func classifyCommand(err error) error {
	var ce mongo.CommandError
	switch {
	case !errors.As(err, &ce):
		return ErrUnreachable
	case ce.Code == codeMaxTimeMS, errors.Is(err, context.DeadlineExceeded):
		return ErrTimeLimit
	case ce.Code != 0:
		return ErrCommandFailed
	}
	return ErrUnreachable
}

// classifyTLS names the TLS stage of an error from a handshake or the driver, or nil when it is not one.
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

// isAuthError matches the driver's own login failure (a failed SCRAM exchange), not the word "auth" in other text. A
// network error inside it is a broken connection, not a refusal.
func isAuthError(err error) bool {
	var ae *auth.Error
	var ne net.Error
	return errors.As(err, &ae) && !errors.As(err, &ne)
}

// serverAnswered says the server replied (or the login ran), so a stale dial flag cannot explain err.
func serverAnswered(err error) bool {
	var ce mongo.CommandError
	return errors.As(err, &ce) || isAuthError(err)
}

const probeTimeout = 3 * time.Second

// probeTLS opens one connection to the Mongo port the same way the client does (the checked literal IP, then the listener-owner
// check) and says which stage fails: with TLS on, the handshake; with TLS off, whether a plain hello is answered or the connection
// is closed. It sends no login. It answers nil when it cannot tell (nothing listens, a timeout, or the stage is fine).
func probeTLS(ctx context.Context, d *ctxDialer, host string, port int, cfg *tls.Config) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	if d.pin != "" {
		addr = Address(host, port)
	}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if cfg != nil {
		return ClassifyHandshake(tls.Client(conn, cfg.Clone()).HandshakeContext(ctx))
	}
	return probePlain(conn)
}

// ClassifyHandshake names the stage of a failed client handshake. A handshake that did not fail, or that timed out, gives nil
// (the caller keeps its own answer). Any other failure that is not a certificate problem is the server not taking TLS.
func ClassifyHandshake(err error) error {
	if err == nil {
		return nil
	}
	if t := classifyTLS(err); t != nil {
		return t
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return nil
	}
	return ErrTLSRefused
}

// probePlain sends one hello (no login) on a plain connection. A server that answers speaks plain; one that closes the connection on it
// is the TLS-needed stage.
func probePlain(conn net.Conn) error {
	doc, err := bson.Marshal(bson.D{{Key: "hello", Value: 1}, {Key: "$db", Value: "admin"}})
	if err != nil {
		return nil //nolint:nilerr // a document that cannot be built is not a server answer: the probe says nothing
	}
	const opMsg = 2013
	total := 16 + 4 + 1 + len(doc)
	msg := make([]byte, 0, total)
	for _, v := range []uint32{uint32(total), 1, 0, opMsg, 0} { //nolint:gosec // a few dozen bytes
		msg = append(msg, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) //nolint:gosec // little-endian bytes of a small number
	}
	msg = append(msg, 0) // section kind 0: one document
	msg = append(msg, doc...)
	if _, err := conn.Write(msg); err != nil {
		if isClosed(err) {
			return ErrTLSNeeded
		}
		return nil
	}
	var b [1]byte
	n, err := conn.Read(b[:])
	if n == 0 && err != nil && isClosed(err) {
		return ErrTLSNeeded
	}
	return nil
}
