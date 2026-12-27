package bbmongo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/auth"
)

const plantedPass = "Pl4nted-Secret-pw"
const plantedUser = "planted-user"

// fakeRunner is the Runner seam for collector tests.
type fakeRunner struct {
	reply bson.Raw
	err   error
	got   []Cmd
}

func (f *fakeRunner) Run(_ context.Context, c Cmd) (bson.Raw, error) {
	f.got = append(f.got, c)
	return f.reply, f.err
}

var _ Runner = (*Client)(nil)
var _ Runner = (*fakeRunner)(nil)

func fakeClient(raw bson.Raw, err error) (*Client, *[]bson.D) {
	var sent []bson.D
	c := &Client{ceiling: 64}
	c.exec = func(_ context.Context, _ string, d bson.D) (bson.Raw, error) {
		sent = append(sent, d)
		return raw, err
	}
	return c, &sent
}

func TestReplyOverCeilingRefused(t *testing.T) {
	big, _ := bson.Marshal(bson.D{{Key: "x", Value: strings.Repeat("a", 200)}})
	c, _ := fakeClient(big, nil)
	if _, err := c.Run(context.Background(), CmdPing); !errors.Is(err, ErrReplyTooLarge) {
		t.Fatalf("err = %v", err)
	}
	small, _ := bson.Marshal(bson.D{{Key: "ok", Value: 1}})
	c, sent := fakeClient(small, nil)
	if _, err := c.Run(context.Background(), CmdPing); err != nil || len(*sent) != 1 {
		t.Fatalf("err = %v sent=%d", err, len(*sent))
	}
}

func TestRunRefusesUnknownCmd(t *testing.T) {
	c, sent := fakeClient(nil, nil)
	if _, err := c.Run(context.Background(), Cmd(99)); !errors.Is(err, ErrNotAllowed) || len(*sent) != 0 {
		t.Fatalf("err = %v sent=%d", err, len(*sent))
	}
}

func TestProfileCountArguments(t *testing.T) {
	c, sent := fakeClient(nil, nil)
	for _, db := range []string{"", "a.b", "a b", "$x"} {
		if _, err := c.ProfileCount(context.Background(), db, time.Now()); !errors.Is(err, ErrBadArgument) {
			t.Errorf("db %q: %v", db, err)
		}
	}
	if _, err := c.ProfileCount(context.Background(), "shop", time.Time{}); !errors.Is(err, ErrBadArgument) {
		t.Errorf("zero time: %v", err)
	}
	if _, err := c.ProfileCount(context.Background(), "shop", time.Now()); err != nil || len(*sent) != 1 {
		t.Errorf("err=%v sent=%d", err, len(*sent))
	}
}

func TestCredentialNeverInURIOrError(t *testing.T) {
	cred := Credential{User: plantedUser, Password: plantedPass, Host: "db.example.test", Port: 27017}
	o := clientOptions(cred)
	if uri := o.GetURI(); strings.Contains(uri, plantedPass) || strings.Contains(uri, plantedUser) {
		t.Errorf("URI carries a secret: %q", uri)
	}
	if len(o.Hosts) != 1 || o.Hosts[0] != "db.example.test:27017" {
		t.Errorf("hosts = %v", o.Hosts)
	}
	// driver errors that quote the secrets come out as fixed sentences
	for _, in := range []error{
		errors.New("auth error: user " + plantedUser + " password " + plantedPass),
		errors.New("dial tcp " + plantedPass + ": refused"),
		mongo.CommandError{Code: 13, Message: plantedUser + plantedPass},
		mongo.CommandError{Code: 18, Message: plantedUser + plantedPass},
	} {
		c, _ := fakeClient(nil, in)
		_, err := c.Run(context.Background(), CmdServerStatus)
		if err == nil || strings.Contains(err.Error(), plantedPass) || strings.Contains(err.Error(), plantedUser) {
			t.Errorf("error leaks or is nil: %v", err)
		}
	}
}

func TestErrorClasses(t *testing.T) {
	cases := []struct {
		in   error
		want error
	}{
		{mongo.CommandError{Code: 13}, ErrNoAccess},
		{mongo.CommandError{Code: 18}, ErrAuthRefused},
		{mongo.CommandError{Code: 50}, ErrTimeLimit},
		{mongo.CommandError{Wrapped: context.DeadlineExceeded}, ErrTimeLimit},
		{mongo.CommandError{Code: 40413}, ErrCommandFailed},
		{mongo.CommandError{Wrapped: net.ErrClosed}, ErrUnreachable},
		{fmt.Errorf("server selection: %w", context.DeadlineExceeded), ErrUnreachable},
		{errors.New("connection refused"), ErrUnreachable},
		{&auth.Error{}, ErrAuthRefused},
		{fmt.Errorf("server selection: %w", &auth.Error{}), ErrAuthRefused},
		{errors.New("x509: certificate signed by unknown authority"), ErrUnreachable},
		{errors.New("author unavailable"), ErrUnreachable},
		{fmt.Errorf("auth: %w", &net.OpError{Op: "read", Err: errors.New("reset")}), ErrUnreachable},
		{errors.Join(&auth.Error{}, &net.OpError{Op: "read", Err: errors.New("reset")}), ErrUnreachable},
	}
	for _, c := range cases {
		if got := classify(c.in); !errors.Is(got, c.want) {
			t.Errorf("classify(%v) = %v", c.in, got)
		}
	}
}

func TestMechanismIsExplicit(t *testing.T) {
	for mech, want := range map[string]string{"": "SCRAM-SHA-256", "SCRAM-SHA-256": "SCRAM-SHA-256", "SCRAM-SHA-1": "SCRAM-SHA-1"} {
		o := clientOptions(Credential{User: "u", Password: "p", Host: "h", Port: 1, Mech: mech})
		if o.Auth == nil || o.Auth.AuthMechanism != want {
			t.Errorf("mech %q: %+v", mech, o.Auth)
		}
		if o.Auth.AuthSource != DefaultAuthDB {
			t.Errorf("auth source %q", o.Auth.AuthSource)
		}
	}
}

func TestClientOptionsAreDirectSingleConnection(t *testing.T) {
	o := clientOptions(Credential{User: "u", Password: "p", Host: "::1", Port: 27017, TLS: true})
	if o.Direct == nil || !*o.Direct || o.MaxPoolSize == nil || *o.MaxPoolSize != 1 || o.AppName == nil || *o.AppName != "Unravis-Blackbox" {
		t.Errorf("options: direct=%v pool=%v app=%v", o.Direct, o.MaxPoolSize, o.AppName)
	}
	if o.Hosts[0] != "[::1]:27017" || o.TLSConfig == nil || o.ConnectTimeout == nil || o.ServerSelectionTimeout == nil {
		t.Errorf("options: hosts=%v", o.Hosts)
	}
}
