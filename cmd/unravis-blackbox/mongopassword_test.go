package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

const (
	mongoAddr  = "127.0.0.1:27017"
	mongoAddrF = "--mongo-address"
)

type mongoCall struct {
	n          int
	addr       string
	user, pass string
	authDB     string
	accept     bool
	tl         tlsChoice
	mech       string
	databases  int
	err        error
}

func (c *mongoCall) fn(addr, user, pw, authDb string, accept bool, tl tlsChoice) (int, string, error) {
	c.tl = tl
	c.n++
	c.addr, c.user, c.pass, c.authDB, c.accept = addr, user, pw, authDb, accept
	return c.databases, c.mech, c.err
}

func mongoDir(r *rig, path string) string {
	cfg, err := blackbox.LoadConfig(path)
	if err != nil {
		panic(err)
	}
	return blackbox.MongoDataDir(cfg.Folder)
}

func TestSetMongoFromHandover(t *testing.T) {
	r, path, _ := redisRig(t, "")
	dir := mongoDir(r, path)
	mc := &mongoCall{databases: 3, mech: mechSHA1}
	r.d.mongoCheck = mc.fn
	h := &handoverCall{answer: keeperDoc(1, "mongo", "bob", "bobs-pw")}
	r.d.secretHandover = h.fetch
	c, out, errs := r.do("set-mongo-credentials", "--config", path, mongoAddrF, "localhost:27018", "--auth-db", "ops", "--accept-wide", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
	if c != 0 || !strings.Contains(out, `"saved":true`) || !strings.Contains(out, `"databases":3`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if h.n != 1 || h.id != testHandoverID || h.pipe != testHandoverPipe {
		t.Errorf("fetch calls=%d", h.n)
	}
	if mc.addr != "localhost:27018" || mc.user != "bob" || mc.pass != "bobs-pw" || mc.authDB != "ops" || !mc.accept {
		t.Error("the check did not get the fetched login and the flags")
	}
	got, found, err := bbmongo.LoadCredential(dir, testSealer{})
	if err != nil || !found || got.User != "bob" || got.Password != "bobs-pw" || got.Host != "localhost" || got.Port != 27018 ||
		got.AuthDB != "ops" || got.Mech != mechSHA1 || !got.AcceptWide {
		t.Fatalf("load: %+v %v %v", got, found, err)
	}
}

func TestSetMongoFromStdinJSON(t *testing.T) {
	r, path, _ := redisRig(t, credJSON("alice", "s3cret pass"))
	mc := &mongoCall{databases: 123456, mech: mechSHA256}
	r.d.mongoCheck = mc.fn
	c, out, errs := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	if c != 0 || !strings.Contains(out, `"databases":9999`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if got, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{}); err != nil || !found || got.User != "alice" || got.AuthDB != "admin" {
		t.Fatalf("load: %+v %v %v", got, found, err)
	}
}

func TestSetMongoBothSourcesRefused(t *testing.T) {
	cases := map[string][]string{
		"credential-stdin plus handover": {"--credential-stdin", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe},
		"no source":                      {},
		"handover without pipe":          {secretHandoverFlags, testHandoverID},
		"pipe without handover":          {"--keeper-pipe", testHandoverPipe},
		"bad id":                         {secretHandoverFlags, "short", "--keeper-pipe", testHandoverPipe},
		"bad pipe":                       {secretHandoverFlags, testHandoverID, "--keeper-pipe", `\\other\pipe\x`},
	}
	for name, flags := range cases {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		mc := &mongoCall{}
		r.d.mongoCheck = mc.fn
		h := &handoverCall{answer: keeperDoc(1, "mongo", "bob", "pw")}
		r.d.secretHandover = h.fetch
		c, out, _ := r.do(append([]string{"set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--json"}, flags...)...)
		if c != exitFail || !strings.Contains(out, reasonMongoInvalid) {
			t.Errorf("%s: %d %s", name, c, out)
		}
		if h.n != 0 || mc.n != 0 || bbmongo.HasCredential(mongoDir(r, path)) {
			t.Errorf("%s: the keeper was asked, the check ran or something was saved", name)
		}
	}
}

func TestSetMongoWideRefusedUnlessAccepted(t *testing.T) {
	wide := func() *fakeMongo {
		f := okMongo(t)
		f.replies[bbmongo.CmdConnectionStatus] = statusReply(t, bson.A{"find", "insert"}, bson.D{{Key: "db", Value: "shop"}, {Key: "collection", Value: ""}})
		return f
	}
	real := func(f *fakeMongo) mongoCheckFunc {
		return func(addr, user, pw, authDb string, accept bool, tl tlsChoice) (int, string, error) {
			return mongoCheckTLS(dialer(f, nil), addr, user, pw, authDb, accept, tl)
		}
	}
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = real(wide())
	c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	if c != exitFail || !strings.Contains(out, reasonMongoTooWide) || bbmongo.HasCredential(mongoDir(r, path)) {
		t.Fatalf("wide without accept: %d %s", c, out)
	}
	r, path, _ = redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = real(wide())
	c, out, _ = r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--accept-wide", "--json")
	got, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
	if c != 0 || err != nil || !found || !got.AcceptWide {
		t.Fatalf("wide with accept: %d %s %v %v", c, out, found, err)
	}
}

func TestSetMongoNoSecretInAnyAnswer(t *testing.T) {
	leak := errors.New("failed for " + markUser + " " + markPass)
	reasons := []error{nil, errMongoInvalid, errMongoUnreachable, errMongoRefused, errMongoTooWide, errMongoCannotRead, bbmongo.ErrAddress, leak}
	for _, asJSON := range []bool{true, false} {
		for _, cerr := range reasons {
			for _, handover := range []bool{false, true} {
				r, path, _ := redisRig(t, credJSON(markUser, markPass))
				r.d.mongoCheck = (&mongoCall{err: cerr, databases: 1}).fn
				r.d.secretHandover = (&handoverCall{answer: keeperDoc(1, "mongo", markUser, markPass), answerFail: leakIf(handover, leak)}).fetch
				args := []string{"set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr}
				if handover {
					args = append(args, secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe)
				} else {
					args = append(args, "--credential-stdin")
				}
				if asJSON {
					args = append(args, "--json")
				}
				_, out, errs := r.do(args...)
				assertNoMongoSecret(t, out, errs)
				_, out, errs = r.do("clear-mongo-credentials", "--config", path)
				assertNoMongoSecret(t, out, errs)
			}
		}
	}
	// a bad document and a bad address, with the secret planted inside
	r, path, _ := redisRig(t, credJSON(markUser, strings.Repeat(markPass, 40)))
	_, out, errs := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	assertNoMongoSecret(t, out, errs)
	r, path, _ = redisRig(t, credJSON(markUser, markPass))
	_, out, errs = r.do("set-mongo-credentials", "--config", path, mongoAddrF, markUser+":"+markPass+"@127.0.0.1:27017", "--credential-stdin", "--json")
	assertNoMongoSecret(t, out, errs)
}

func leakIf(on bool, err error) error {
	if on {
		return err
	}
	return nil
}

func assertNoMongoSecret(t *testing.T, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(s, markUser) || strings.Contains(s, markPass) {
			t.Fatalf("a secret reached an answer: %q", s)
		}
	}
}

func TestSetMongoSavesNothingOnFailure(t *testing.T) {
	for _, cerr := range []error{errMongoInvalid, errMongoUnreachable, errMongoRefused, errMongoTooWide, errMongoCannotRead, errors.New("other")} {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		r.d.mongoCheck = (&mongoCall{err: cerr}).fn
		c, _, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
		if c != exitFail || bbmongo.HasCredential(mongoDir(r, path)) {
			t.Errorf("%v: exit %d, or a login was saved", cerr, c)
		}
	}
	// a sealer that fails saves nothing and says so
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = (&mongoCall{}).fn
	r.d.sealer = func() (sealedfile.Protector, error) { return nil, errors.New("no key") }
	c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	if c != exitFail || !strings.Contains(out, reasonMongoSave) || bbmongo.HasCredential(mongoDir(r, path)) {
		t.Errorf("sealer failure: %d %s", c, out)
	}
}

func TestSetMongoAddressWithUserinfoRefused(t *testing.T) {
	for name, addr := range map[string]string{ //nolint:gosec // planted refused addresses, not credentials
		"userinfo":     "alice:pw@127.0.0.1:27017",
		"user only":    "alice@127.0.0.1",
		"scheme":       "mongodb://alice:pw@127.0.0.1:27017", // trufflehog:ignore
		"srv":          "mongodb+srv://127.0.0.1",
		"query":        "127.0.0.1:27017?x=1",
		"list":         "127.0.0.1:1,127.0.0.1:2",
		"empty":        "",
		"no port":      "127.0.0.1",
		"remote name":  "db.example.test:27017",
		"remote ip":    "10.1.2.3:27017",
		"unspecified":  "0.0.0.0:27017",
		"loopbackname": "localhost.example.test:27017",
		"ipv6 loop":    "[::1]:27017",
		"ipv6 scheme":  "mongodb://[::1]:27017",
	} {
		r, path, _ := redisRig(t, credJSON("alice", "pw"))
		mc := &mongoCall{}
		r.d.mongoCheck = mc.fn
		c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, addr, "--credential-stdin", "--json")
		want := reasonMongoAddress
		if name == "remote name" || name == "remote ip" || name == "unspecified" || name == "loopbackname" || name == "ipv6 loop" || name == "ipv6 scheme" {
			want = reasonMongoNotLocal
		}
		if c != exitFail || !strings.Contains(out, want) {
			t.Errorf("%s: %d %s", name, c, out)
		}
		if mc.n != 0 || bbmongo.HasCredential(mongoDir(r, path)) {
			t.Errorf("%s: the check ran or something was saved", name)
		}
	}
}

func TestSetMongoNotAdminRefused(t *testing.T) {
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	r.env.admin = false
	mc := &mongoCall{}
	r.d.mongoCheck = mc.fn
	if c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json"); c != exitFail || mc.n != 0 || !strings.Contains(out, `"ok":false`) {
		t.Fatalf("%d %s", c, out)
	}
	if _, err := os.Stat(mongoDir(r, path)); err == nil {
		t.Error("a folder was made without administrator rights")
	}
}

func TestClearMongoRemovesFile(t *testing.T) {
	r, path, _ := redisRig(t, "")
	dir := mongoDir(r, path)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cred := bbmongo.Credential{User: "alice", Password: "pw", Host: "127.0.0.1", Port: 27017}
	if err := bbmongo.SaveCredential(dir, cred, testSealer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, bbmongo.CredentialFile)); err != nil {
		t.Fatal(err)
	}
	if c, out, _ := r.do("clear-mongo-credentials", "--config", path, "--json"); c != 0 || !strings.Contains(out, `"removed":true`) || bbmongo.HasCredential(dir) {
		t.Fatalf("clear: %d %s", c, out)
	}
	if c, _, _ := r.do("clear-mongo-credentials", "--config", path); c != 0 {
		t.Fatalf("clearing twice: %d", c)
	}
}
