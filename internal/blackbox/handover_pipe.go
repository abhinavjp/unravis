package blackbox

// handover_pipe.go: how a typed Mongo or Redis login reaches the elevated Blackbox helper on a PC with no key keeper (BL-998, option D).
//
// Unravis makes ONE private pipe with a random name, starts the helper (the Windows permission prompt), and serves the pipe to the one
// process it started. The helper connects, says a random one-time word (the nonce) first, and only then is the login written, once.
// The login is on no command line, in no environment variable, file or log. The nonce is NOT a secret: it only stops a replay and shows
// the program that connected is one this call started (the process id is the proof of who it is).
//
// This file is the part that does not touch Windows, so the rules can be tested anywhere. The pipe itself is handover_pipe_windows.go.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// ReasonHandoverFailed is the reason when the private channel to the Blackbox program could not be made or did not carry the login.
const ReasonHandoverFailed = "handover-failed"

// handoverFailedWhat and handoverFailedNext are the fixed words of ReasonHandoverFailed.
const (
	handoverFailedWhat = "The private channel to the Blackbox program failed."
	handoverFailedNext = "Nothing was saved. Type the login again and press Save. If it keeps happening, check that no other program is interfering with the Blackbox."
)

// The kinds of login the pipe can carry.
const (
	HandoverMongo = "mongo"
	HandoverRedis = "redis"
)

const (
	// HandoverPipePrefix is the start of every pipe name; the rest is 32 lower case hex digits (128 random bits).
	HandoverPipePrefix = `\\.\pipe\unravis-bb-`
	// HandoverMaxBytes is the most the one JSON message may be (the helper refuses more).
	HandoverMaxBytes = 4096
	// HandoverDeadline is how long the helper may take, from connecting, to say the nonce and receive the login.
	HandoverDeadline = 20 * time.Second
	handoverNonceLen = 32 // hex digits
)

// HandoverLogin is the typed login. Kind is HandoverMongo or HandoverRedis. User may be empty for Redis.
type HandoverLogin struct {
	Kind     string
	User     string
	Password string
	// Address is the other server a Redis password was typed for, empty for this machine. Mongo gives its address on the
	// command line.
	Address string
}

// HandoverPipe is one one-shot private pipe. Serve is called once.
type HandoverPipe interface {
	// Name is the pipe name to give the helper (--app-pipe).
	Name() string
	// Serve waits for the helper process helperPID (and nobody else), checks the nonce it says, writes the login once and closes. It
	// returns when that is done, when ctx ends, or when Close is called.
	Serve(ctx context.Context, helperPID uint32) error
	// Delivered says whether the login was written to the right helper (set by Serve; false before and after any failure).
	Delivered() bool
	// Close removes the pipe and wipes what it holds. It is safe to call more than once and while Serve runs.
	Close() error
}

// HandoverElevator is an Elevator that can serve a HandoverPipe between starting the helper and waiting for it (the pipe must be
// served as soon as the process id is known, and the answer is read after the helper ended).
type HandoverElevator interface {
	Elevator
	RunHandover(ctx context.Context, exe string, args []string, pipe HandoverPipe) ([]byte, error)
}

// ErrHandoverUnsupported is the private pipe on a system that has none.
var ErrHandoverUnsupported = errors.New("the private channel to the Blackbox program is not supported here")

// newNonce is 128 random bits as 32 lower case hex digits.
func newNonce() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// handoverDocument is the one JSON message: the keeper's own document shape (v, kind, user, password) plus the nonce. The helper decodes
// it strictly and refuses any other field.
func handoverDocument(nonce string, l HandoverLogin) ([]byte, error) {
	if l.Kind != HandoverMongo && l.Kind != HandoverRedis {
		return nil, ErrHandoverUnsupported
	}
	doc, err := json.Marshal(struct { //nolint:gosec // G117: the typed login, written to the helper over the private pipe only; never logged or saved
		Nonce    string `json:"nonce"`
		V        int    `json:"v"`
		Kind     string `json:"kind"`
		User     string `json:"user"`
		Password string `json:"password"`
		Address  string `json:"address,omitempty"`
	}{nonce, 1, l.Kind, l.User, l.Password, l.Address})
	if err != nil {
		return nil, err
	}
	if len(doc) > HandoverMaxBytes {
		wipeBytes(doc)
		return nil, errors.New("the login is too long to hand over")
	}
	return doc, nil
}

func wipeBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// handoverListener is the pipe as serveHandover sees it. One instance only: while a client is connected nobody else can connect.
type handoverListener interface {
	// Accept waits for a client and returns its process id.
	Accept(ctx context.Context) (pid uint32, err error)
	// Reject drops the connected client without reading or writing, and listens again.
	Reject()
	// Conn gives the connected client's connection (deadlines apply). The listener must not be used afterwards, and the name is gone
	// once the conn is closed.
	Conn() (handoverConn, error)
	// Close removes the pipe (used when no client was accepted).
	Close() error
}

type handoverConn interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

// errHandoverRetry marks an accept that failed for one client only (it connected and left, or its process id could not be read): that
// client is dropped and the wait goes on, so a same-user or administrator process cannot end the hand-over by connecting and leaving.
var errHandoverRetry = errors.New("a client came and went")

var (
	errHandoverNonce = errors.New("the program that connected did not say the right word")
	errHandoverTimed = errors.New("the Blackbox program did not take the login in time")
)

// serveHandover is the whole rule of the app's side. Peers that are not wantPID, or are in another session than ownSession, are dropped
// unread and the wait goes on until ctx ends. For the right peer: the nonce line is read first; only if it is exactly nonce is the doc
// written. The pipe is closed on every path, so it serves one client once.
func serveHandover(ctx context.Context, l handoverListener, wantPID uint32, sessionOf func(pid uint32) (uint32, error), ownSession uint32, nonce string, doc []byte, deadline time.Duration) error {
	defer func() { _ = l.Close() }()
	for {
		pid, err := l.Accept(ctx)
		if errors.Is(err, errHandoverRetry) {
			l.Reject()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
			continue
		}
		if err != nil {
			return err
		}
		if pid != wantPID {
			l.Reject()
			continue
		}
		if s, serr := sessionOf(pid); serr != nil || s != ownSession {
			l.Reject()
			continue
		}
		break
	}
	c, err := l.Conn()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(deadline)); err != nil {
		return err
	}
	// The helper speaks first: one line of exactly the nonce. Read byte by byte, so no more than the line is ever taken.
	line := make([]byte, 0, handoverNonceLen+1)
	one := make([]byte, 1)
	for len(line) <= handoverNonceLen {
		n, rerr := c.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				break
			}
			line = append(line, one[0])
		}
		if rerr != nil && n == 0 {
			return errHandoverTimed
		}
	}
	if len(line) != handoverNonceLen || subtle.ConstantTimeCompare(line, []byte(nonce)) != 1 {
		return errHandoverNonce
	}
	if _, err := c.Write(doc); err != nil {
		return err
	}
	return nil
}

// handoverNameOK is the shape of a pipe name this program makes: the prefix and 32 lower case hex digits.
func handoverNameOK(name string) bool {
	if len(name) != len(HandoverPipePrefix)+32 || !strings.HasPrefix(name, HandoverPipePrefix) {
		return false
	}
	for _, c := range name[len(HandoverPipePrefix):] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// handoverSDDL is the access list of the pipe: the person's account, Administrators and SYSTEM, nothing else. Administrators is needed
// because an administrator who types their own password at the permission prompt runs the helper as another account. No inherited
// entries. GRGW is read and write of the pipe; with one instance and the first-instance flag nobody can make a second one.
func handoverSDDL(userSID string) string {
	return "D:P(A;;GRGW;;;" + userSID + ")(A;;GRGW;;;BA)(A;;GRGW;;;SY)"
}
