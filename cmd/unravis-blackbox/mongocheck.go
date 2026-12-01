package main

// mongocheck.go: the connect test of set-mongo-credentials. It logs in, reads the account's own privileges with
// connectionStatus (never by trying a write), refuses an account wider than the allow-list unless the owner accepted
// it, and proves serverStatus is allowed. Every failure is one of the fixed errors below; none carries the user name,
// the password, a role or an action.

import (
	"context"
	"errors"
	"time"

	"api-audit-explorer/internal/bbmongo"
)

var (
	errMongoInvalid     = errors.New("mongo credential not valid")
	errMongoUnreachable = errors.New("mongo unreachable")
	errMongoRefused     = errors.New("mongo refused the login")
	errMongoTooWide     = errors.New("mongo account too wide")
	errMongoCannotRead  = errors.New("mongo account may not read")
	errMongoNotTrusted  = errors.New("mongo port not trusted")
)

const (
	mongoCheckTimeout = 15 * time.Second
	mechSHA256        = "SCRAM-SHA-256"
	mechSHA1          = "SCRAM-SHA-1"

	// databasesUnknown is the count when listDatabases is not allowed or not readable; it is optional (Q1).
	databasesUnknown = -1
)

// mongoSession is what the check needs of a connection: the closed command set and a way to end it.
type mongoSession interface {
	bbmongo.Runner
	Close(ctx context.Context)
}

type mongoDialer func(c bbmongo.Credential) (mongoSession, error)

func dialMongo(c bbmongo.Credential) (mongoSession, error) { return bbmongo.NewClient(c) }

// mongoCheck tests a login against the Mongo at addr and returns the number of databases the account can list, or
// -1 when that is not allowed. The password goes only into the driver's credential, never into an argument or a URI.
func mongoCheck(addr, user, pw, authDb string, accept bool) (databases int, err error) {
	databases, _, err = mongoCheckWith(dialMongo, addr, user, pw, authDb, accept)
	return databases, err
}

// mongoCheckWith also returns the mechanism that worked, for the credential that is saved. SCRAM-SHA-256 is tried
// first; SCRAM-SHA-1 only when the server refuses it (a server older than 4.0 has no 256). A wrong password fails both.
func mongoCheckWith(dial mongoDialer, addr, user, pw, authDb string, accept bool) (databases int, mech string, err error) {
	host, port, aerr := bbmongo.ParseAddress(addr)
	if aerr != nil {
		return 0, "", aerr
	}
	if authDb == "" {
		authDb = bbmongo.DefaultAuthDB
	}
	if !bbmongo.ValidUser(user) || !bbmongo.ValidPassword(pw) || !bbmongo.ValidAuthDB(authDb) {
		return 0, "", errMongoInvalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), mongoCheckTimeout)
	defer cancel()
	cred := bbmongo.Credential{User: user, Password: pw, Host: host, Port: port, AuthDB: authDb, AcceptWide: accept}
	for _, m := range []string{mechSHA256, mechSHA1} {
		cred.Mech = m
		n, cerr := checkOnce(ctx, dial, cred, accept)
		if errors.Is(cerr, errMongoRefused) && m == mechSHA256 {
			continue
		}
		return n, m, cerr
	}
	return 0, "", errMongoRefused
}

func checkOnce(ctx context.Context, dial mongoDialer, cred bbmongo.Credential, accept bool) (int, error) {
	s, err := dial(cred)
	if err != nil {
		return 0, errMongoUnreachable
	}
	defer s.Close(ctx)
	if _, err := s.Run(ctx, bbmongo.CmdHello); err != nil {
		return 0, mapMongoErr(err)
	}
	status, err := s.Run(ctx, bbmongo.CmdConnectionStatus)
	if err != nil {
		return 0, mapMongoErr(err)
	}
	privs, ok := bbmongo.Privileges(status)
	if (!ok || bbmongo.TooWide(privs)) && !accept {
		return 0, errMongoTooWide
	}
	if _, err := s.Run(ctx, bbmongo.CmdServerStatus); err != nil {
		if errors.Is(err, bbmongo.ErrNoAccess) {
			return 0, errMongoCannotRead
		}
		return 0, mapMongoErr(err)
	}
	return countDatabases(ctx, s), nil
}

func countDatabases(ctx context.Context, s mongoSession) int {
	reply, err := s.Run(ctx, bbmongo.CmdListDatabases)
	if err != nil {
		return databasesUnknown
	}
	if n, ok := bbmongo.CountDatabases(reply); ok {
		return n
	}
	return databasesUnknown
}

func mapMongoErr(err error) error {
	switch {
	case bbmongo.IsUntrusted(err):
		return errMongoNotTrusted
	case errors.Is(err, bbmongo.ErrAuthRefused):
		return errMongoRefused
	case errors.Is(err, bbmongo.ErrNoAccess):
		return errMongoCannotRead
	}
	return errMongoUnreachable
}
