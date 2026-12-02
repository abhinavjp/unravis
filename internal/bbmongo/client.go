package bbmongo

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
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
)

const (
	appName          = "Unravis-Blackbox"
	connectTimeout   = 5 * time.Second
	selectionTimeout = 5 * time.Second

	// DefaultReplyCeiling bounds what one reply may hold; serverStatus with wiredTiger is tens of KB.
	DefaultReplyCeiling = 4 << 20

	codeUnauthorized = 13
	codeAuthFailed   = 18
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
}

// NewClient connects lazily (the driver dials on the first command). TLS is off or system roots only. The password goes
// in an options.Credential, never in a URI.
func NewClient(c Credential) (*Client, error) {
	d := newDialer()
	mc, err := mongo.Connect(clientOptionsWith(c, d))
	if err != nil {
		return nil, ErrUnreachable
	}
	cl := &Client{mc: mc, ceiling: DefaultReplyCeiling, dialer: d}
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
	authSource := c.AuthDB
	if authSource == "" {
		authSource = DefaultAuthDB
	}
	o := options.Client().
		SetHosts([]string{net.JoinHostPort(c.Host, strconv.Itoa(c.Port))}).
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
		SetServerSelectionTimeout(selectionTimeout)
	if c.TLS {
		o.SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: c.Host})
	}
	return o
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
	return c.send(ctx, database, profileCount(since))
}

func (c *Client) send(ctx context.Context, db string, doc bson.D) (bson.Raw, error) {
	raw, err := c.exec(ctx, db, doc)
	if err != nil {
		if c.dialer != nil && c.dialer.untrusted.Load() && !serverAnswered(err) {
			return nil, ErrUntrustedListener // server selection hides the dial error, so the dialer's flag is asked too
		}
		return nil, classify(err)
	}
	if len(raw) > c.ceiling {
		return nil, ErrReplyTooLarge
	}
	return raw, nil
}

func (c *Client) runCommand(ctx context.Context, db string, doc bson.D) (bson.Raw, error) {
	return c.mc.Database(db).RunCommand(ctx, doc).Raw()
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
	return ErrUnreachable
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
