package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

const (
	checkUser = "planted-user"
	checkPass = "Pl4nted-Secret-pw"
	checkRole = "plantedRoleDB.plantedAction"
)

type fakeMongo struct {
	replies map[bbmongo.Cmd]bson.Raw
	errs    map[bbmongo.Cmd]error
	sent    []bbmongo.Cmd
	closed  bool
}

func (f *fakeMongo) Run(_ context.Context, c bbmongo.Cmd) (bson.Raw, error) {
	f.sent = append(f.sent, c)
	if err := f.errs[c]; err != nil {
		return nil, err
	}
	return f.replies[c], nil
}

func (f *fakeMongo) Close(context.Context) { f.closed = true }

func rawOf(t *testing.T, d bson.D) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func statusReply(t *testing.T, actions bson.A, res bson.D) bson.Raw {
	t.Helper()
	p := bson.D{{Key: "resource", Value: res}, {Key: "actions", Value: actions}}
	return rawOf(t, bson.D{{Key: "authInfo", Value: bson.D{{Key: "authenticatedUserPrivileges", Value: bson.A{p}}}}, {Key: "ok", Value: 1}})
}

func okMongo(t *testing.T) *fakeMongo {
	cluster := bson.D{{Key: "cluster", Value: true}}
	return &fakeMongo{
		replies: map[bbmongo.Cmd]bson.Raw{
			bbmongo.CmdConnectionStatus: statusReply(t, bson.A{"serverStatus", "replSetGetStatus", "inprog"}, cluster),
			bbmongo.CmdListDatabases:    rawOf(t, bson.D{{Key: "databases", Value: bson.A{bson.D{{Key: "name", Value: "a"}}, bson.D{{Key: "name", Value: "b"}}}}}),
		},
		errs: map[bbmongo.Cmd]error{},
	}
}

func dialer(f *fakeMongo, mechs *[]string) mongoDialer {
	return func(c bbmongo.Credential) (mongoSession, error) {
		if mechs != nil {
			*mechs = append(*mechs, c.Mech)
		}
		return f, nil
	}
}

func TestCheckUsesFakeRunner(t *testing.T) {
	f := okMongo(t)
	var mechs []string
	n, mech, _, err := mongoCheckWith(dialer(f, &mechs), "db.example.test:27017", checkUser, checkPass, "", false)
	if err != nil || n != 2 || mech != mechSHA256 {
		t.Fatalf("n=%d mech=%q err=%v", n, mech, err)
	}
	want := []bbmongo.Cmd{bbmongo.CmdHello, bbmongo.CmdConnectionStatus, bbmongo.CmdServerStatus, bbmongo.CmdListDatabases}
	if len(f.sent) != len(want) {
		t.Fatalf("sent %v", f.sent)
	}
	for i := range want {
		if f.sent[i] != want[i] {
			t.Fatalf("sent %v, want %v", f.sent, want)
		}
	}
	if !f.closed || len(mechs) != 1 {
		t.Errorf("closed=%v mechs=%v", f.closed, mechs)
	}
}

func TestCheckListDatabasesIsOptional(t *testing.T) {
	f := okMongo(t)
	f.errs[bbmongo.CmdListDatabases] = bbmongo.ErrNoAccess
	n, _, _, err := mongoCheckWith(dialer(f, nil), "db.example.test:27017", checkUser, checkPass, "admin", false)
	if err != nil || n != databasesUnknown {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestCheckRefusesWideUnlessAccepted(t *testing.T) {
	wide := func() *fakeMongo {
		f := okMongo(t)
		f.replies[bbmongo.CmdConnectionStatus] = statusReply(t, bson.A{"find", "insert"}, bson.D{{Key: "db", Value: "shop"}, {Key: "collection", Value: ""}})
		return f
	}
	f := wide()
	if _, _, _, err := mongoCheckWith(dialer(f, nil), "db.example.test:27017", checkUser, checkPass, "", false); !errors.Is(err, errMongoTooWide) {
		t.Fatalf("err = %v", err)
	}
	for _, c := range f.sent {
		if c == bbmongo.CmdServerStatus {
			t.Error("serverStatus sent after a too-wide verdict")
		}
	}
	if _, _, _, err := mongoCheckWith(dialer(wide(), nil), "db.example.test:27017", checkUser, checkPass, "", true); err != nil {
		t.Errorf("accepted account refused: %v", err)
	}
	// a reply with no privilege list cannot be proved small
	f = okMongo(t)
	f.replies[bbmongo.CmdConnectionStatus] = rawOf(t, bson.D{{Key: "ok", Value: 1}})
	if _, _, _, err := mongoCheckWith(dialer(f, nil), "db.example.test:27017", checkUser, checkPass, "", false); !errors.Is(err, errMongoTooWide) {
		t.Errorf("no list: %v", err)
	}
}

func TestCheckCannotReadAndRefused(t *testing.T) {
	f := okMongo(t)
	f.errs[bbmongo.CmdServerStatus] = bbmongo.ErrNoAccess
	if _, _, _, err := mongoCheckWith(dialer(f, nil), "db.example.test:27017", checkUser, checkPass, "", false); !errors.Is(err, errMongoCannotRead) {
		t.Errorf("cannot read: %v", err)
	}
	f = okMongo(t)
	f.errs[bbmongo.CmdHello] = bbmongo.ErrAuthRefused
	var mechs []string
	if _, _, _, err := mongoCheckWith(dialer(f, &mechs), "db.example.test:27017", checkUser, checkPass, "", false); !errors.Is(err, errMongoRefused) {
		t.Errorf("refused: %v", err)
	}
	if len(mechs) != 2 || mechs[0] != mechSHA256 || mechs[1] != mechSHA1 {
		t.Errorf("mechs = %v", mechs)
	}
	f = okMongo(t)
	f.errs[bbmongo.CmdHello] = bbmongo.ErrUnreachable
	mechs = nil
	if _, _, _, err := mongoCheckWith(dialer(f, &mechs), "db.example.test:27017", checkUser, checkPass, "", false); !errors.Is(err, errMongoUnreachable) || len(mechs) != 1 {
		t.Errorf("unreachable: %v mechs=%v", err, mechs)
	}
}

// An untrusted listener ends the check at once: no SHA-1 retry, and the reason is the fixed not-trusted one.
func TestCheckUntrustedListenerDoesNotRetryWithSHA1(t *testing.T) {
	f := okMongo(t)
	f.errs[bbmongo.CmdHello] = bbmongo.ErrUntrustedListener
	var mechs []string
	_, _, _, err := mongoCheckWith(dialer(f, &mechs), "localhost:27017", checkUser, checkPass, "", false)
	if !errors.Is(err, errMongoNotTrusted) {
		t.Fatalf("err = %v, want errMongoNotTrusted", err)
	}
	if len(mechs) != 1 || mechs[0] != mechSHA256 {
		t.Fatalf("mechs = %v, want one SCRAM-SHA-256 try", mechs)
	}
	if got := mongoCheckReason(err); got != "mongo-not-trusted" {
		t.Fatalf("reason = %q", got)
	}
}

func TestCheckFallsBackToSHA1(t *testing.T) {
	var mechs []string
	dial := func(c bbmongo.Credential) (mongoSession, error) {
		mechs = append(mechs, c.Mech)
		g := okMongo(t)
		if c.Mech == mechSHA256 {
			g.errs[bbmongo.CmdHello] = bbmongo.ErrAuthRefused
		}
		return g, nil
	}
	_, mech, _, err := mongoCheckWith(dial, "db.example.test:27017", checkUser, checkPass, "", false)
	if err != nil || mech != mechSHA1 || len(mechs) != 2 {
		t.Fatalf("mech=%q err=%v mechs=%v", mech, err, mechs)
	}
}

func TestCheckRefusesBadInputBeforeDialling(t *testing.T) {
	dialled := false
	dial := func(bbmongo.Credential) (mongoSession, error) { dialled = true; return okMongo(t), nil }
	if _, _, _, err := mongoCheckWith(dial, "user:pw@host:27017", checkUser, checkPass, "", false); !errors.Is(err, bbmongo.ErrAddress) {
		t.Errorf("address: %v", err)
	}
	if _, _, _, err := mongoCheckWith(dial, "h:27017", "", checkPass, "", false); !errors.Is(err, errMongoInvalid) {
		t.Errorf("user: %v", err)
	}
	if _, _, _, err := mongoCheckWith(dial, "h:27017", checkUser, checkPass, "a.b", false); !errors.Is(err, errMongoInvalid) {
		t.Errorf("authDb: %v", err)
	}
	if dialled {
		t.Error("dialled with bad input")
	}
}

func TestMongoCheckNeverLeaksSecretsOrRoles(t *testing.T) {
	leaky := errors.New("auth failed for " + checkUser + " " + checkPass + " " + checkRole)
	f := okMongo(t)
	f.replies[bbmongo.CmdConnectionStatus] = statusReply(t, bson.A{checkRole}, bson.D{{Key: "db", Value: "plantedRoleDB"}, {Key: "collection", Value: ""}})
	cases := []mongoDialer{
		dialer(f, nil),
		func(bbmongo.Credential) (mongoSession, error) { return nil, leaky },
		func(bbmongo.Credential) (mongoSession, error) {
			g := okMongo(t)
			g.errs[bbmongo.CmdHello] = leaky
			return g, nil
		},
	}
	for i, dial := range cases {
		_, _, _, err := mongoCheckWith(dial, "db.example.test:27017", checkUser, checkPass, "", false)
		if err == nil {
			t.Fatalf("case %d: no error", i)
		}
		for _, bad := range []string{checkUser, checkPass, "planted", "Action"} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("case %d: error %q carries %q", i, err, bad)
			}
		}
	}
}
