package dbcheck

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// ErrBlocked is what a Dialer returns for an address this check must not connect to.
var ErrBlocked = errors.New("dbcheck: address not allowed")

// Dialer opens the TCP connection. The server gives one that refuses special addresses; a test gives one that
// reaches a fake.
type Dialer func(ctx context.Context, address string) (net.Conn, error)

// RedisTarget is the Redis to check. The password is used for this call only.
type RedisTarget struct {
	Host     string
	Port     int
	Username string
	Password string
}

// CheckRedis connects, signs in when a password was given, sends PING and INFO server, and says what happened. It sends
// no other command: bbredis refuses every command off its short allowlist before it is written, and AUTH goes through
// the client's own sign-in call. A password is sent to a Redis on this PC only after mayReceivePassword. Nothing from the server except a version number reaches the answer.
func CheckRedis(ctx context.Context, t RedisTarget, dial Dialer) Result {
	start := time.Now()
	res := checkRedis(ctx, t, dial)
	res.TookMs = time.Since(start).Milliseconds()
	return res
}

func checkRedis(ctx context.Context, t RedisTarget, dial Dialer) Result {
	if strings.TrimSpace(t.Host) == "" || t.Port < 1 || t.Port > 65535 {
		return Build(KindRedis, ReasonNotSetUp, "")
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	dialStart := time.Now() // the owner of the port must have started before this
	conn, err := dial(ctx, net.JoinHostPort(t.Host, strconv.Itoa(t.Port)))
	if err != nil {
		return Build(KindRedis, reasonOfNetError(ctx, err), "")
	}
	// Whatever happens next, the connection is closed and closing it also stops a read that is waiting.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	defer func() { _ = conn.Close() }()

	deadline := time.Now().Add(budget)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	c := bbredis.NewClient(conn, 5*time.Second)
	c.SetOverall(deadline)

	if t.Password != "" {
		if !mayReceivePassword(conn, t.Port, dialStart) {
			res := Build(KindRedis, ReasonFailed, "")
			res.Plain, res.NextStep = ownerNotProvedPlain, NextStep{"Try again", ActionRetry}
			return res
		}
		var authErr error
		if t.Username != "" {
			authErr = c.AuthUser(t.Username, t.Password)
		} else {
			authErr = c.Auth(t.Password)
		}
		if authErr != nil {
			var re *bbredis.RedisError
			// "ERR ... without any password configured": the server needs no password, so the check goes on without one.
			if !errors.As(authErr, &re) || re.Word != "ERR" {
				return Build(KindRedis, reasonOfRedisError(ctx, authErr), "")
			}
		}
	}
	rep, err := c.Do("PING")
	if err != nil {
		return Build(KindRedis, reasonOfRedisError(ctx, err), "")
	}
	if rep.Kind != '+' && rep.Kind != '$' {
		return Build(KindRedis, ReasonNotRedis, "")
	}
	info, err := c.Do("INFO", "server")
	if err != nil {
		return Build(KindRedis, reasonOfRedisError(ctx, err), "")
	}
	version := bbredis.ParseInfo(info.Str)["redis_version"]
	return Build(KindRedis, ReasonOK, cleanVersion(version))
}

// cleanVersion keeps a version number and nothing else (digits, dots, a few letters for "7.0.0-rc1").
func cleanVersion(v string) string {
	if len(v) > 24 {
		return ""
	}
	for _, r := range v {
		ok := r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '.' || r == '-'
		if !ok {
			return ""
		}
	}
	return v
}

func reasonOfRedisError(ctx context.Context, err error) string {
	switch {
	case bbredis.IsNoAuth(err):
		return ReasonLoginRefused
	case bbredis.IsNoPerm(err):
		return ReasonPermissionMissing
	case errors.Is(err, bbredis.ErrProtocol), errors.Is(err, bbredis.ErrTooLarge):
		return ReasonNotRedis
	}
	var re *bbredis.RedisError
	if errors.As(err, &re) {
		return ReasonFailed
	}
	return reasonOfNetError(ctx, err)
}

func reasonOfNetError(ctx context.Context, err error) string {
	var dns *net.DNSError
	var ne net.Error
	switch {
	case errors.Is(err, ErrBlocked):
		return ReasonBlockedAddress
	case errors.As(err, &dns) && dns.IsNotFound:
		return ReasonHostNotFound
	case ctx.Err() != nil, errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &ne) && ne.Timeout():
		return ReasonTimeout
	}
	// A server that closes the line on a plain-text greeting speaks something else on this port (often TLS).
	if strings.Contains(err.Error(), "EOF") {
		return ReasonNotRedis
	}
	return ReasonCannotReach
}
