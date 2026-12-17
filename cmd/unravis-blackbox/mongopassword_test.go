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
	pin        string
	pinIP      string
	mech       string
	databases  int
	err        error
}

func (c *mongoCall) fn(cred bbmongo.Credential) (int, string, string, error) {
	c.tl = tlsChoice{Mode: cred.TLSMode, CA: cred.CACert}
	c.pin, c.pinIP = cred.AcceptedRemote, cred.AcceptedRemoteIP
	c.n++
	c.addr, c.user, c.pass, c.authDB, c.accept = bbmongo.Address(cred.Host, cred.Port), cred.User, cred.Password, cred.AuthDB, cred.AcceptWide
	return c.databases, c.mech, "", c.err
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
	h := &handoverCall{answer: boundMongoDoc(t, "localhost:27018", "bob", "bobs-pw", "", "", "ops")}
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

// BL-1040: only an explicit acceptance reaches the check and saves a pin with one secret-free audit entry.
func TestBL1040MongoCLIWarnsChecksAndAuditsAcceptance(t *testing.T) {
	const host = "203.0.113.9"
	const endpoint = host + ":27018"
	const user = "bl1040-audit-user"
	const pass = "bl1040-audit-secret" //nolint:gosec // planted test password
	r, path, _ := redisRig(t, credJSON(user, pass))
	if err := os.MkdirAll(r.env.prog, 0o700); err != nil {
		t.Fatal(err)
	}
	check := &mongoCall{databases: 3, mech: mechSHA256}
	r.d.mongoCheck = check.fn
	dir := mongoDir(r, path)
	args := []string{"set-mongo-credentials", "--config", path, mongoAddrF, "mongodb://" + endpoint, "--credential-stdin", "--json"}
	code, out, _ := r.do(args...)
	if code != exitFail || !strings.Contains(out, `"reason":"mongo-address-not-local"`) || check.n != 0 || bbmongo.HasCredential(dir) {
		t.Fatalf("without acceptance: %d %s, checks %d", code, out, check.n)
	}
	code, out, stderr := r.do(append(args, "--accept-remote", "--test-only", "--mongo-tls", "off")...)
	if code != exitOK || check.pin != endpoint || check.pinIP != host || !strings.Contains(stderr, bbmongo.RemotePlainWarning) || bbmongo.HasCredential(dir) {
		t.Fatalf("test only: %d %s %s, pin %q", code, out, stderr, check.pin)
	}
	prog, err := r.d.mgr.Env.ProgramDir()
	if err != nil {
		t.Fatal(err)
	}
	auditDir := filepath.Join(prog, blackbox.ConfigChangeDir)
	entries, problem, err := blackbox.ReadAudit(auditDir)
	if err != nil || problem != "" || len(entries) != 0 {
		t.Fatalf("Test only wrote audit history: entries=%d problem=%q err=%v", len(entries), problem, err)
	}
	r.d.stdin = strings.NewReader(credJSON(user, pass))
	code, out, stderr = r.do(append(args, "--accept-remote", "--mongo-tls", "off")...)
	if code != exitOK || !strings.Contains(out, `"remoteAuditRecorded":true`) || !strings.Contains(out, `"remotePinSaved":true`) ||
		!strings.Contains(stderr, bbmongo.RemoteWarning) || !strings.Contains(stderr, bbmongo.RemotePlainWarning) {
		t.Fatalf("accepted save: %d %s %s", code, out, stderr)
	}
	cred, found, err := bbmongo.LoadCredential(dir, testSealer{})
	if err != nil || !found || cred.AcceptedRemote != endpoint || cred.AcceptedRemoteIP != host {
		t.Fatal("the accepted endpoint and IP were not sealed")
	}
	entries, problem, err = blackbox.ReadAudit(auditDir)
	if err != nil || problem != "" || len(entries) != 1 {
		t.Fatalf("save audit: entries=%d problem=%q err=%v", len(entries), problem, err)
	}
	if entries[0].Verb != "other-server warning accepted" || entries[0].Detail != "source=mongo host="+host+" encryption=off" {
		t.Error("the audit entry does not contain the event, host and Encryption mode")
	}
	auditBytes, err := os.ReadFile(filepath.Join(auditDir, blackbox.ConfigAuditFile)) //nolint:gosec // the test recorder's own history
	if err != nil || strings.Contains(string(auditBytes)+out+stderr, pass) || strings.Contains(string(auditBytes)+out+stderr, user) {
		t.Fatal("could not read the audit file or a secret escaped")
	}
	r.d.stdin = strings.NewReader(credJSON(user, pass))
	code, _, _ = r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin")
	cred, found, err = bbmongo.LoadCredential(dir, testSealer{})
	if code != exitOK || err != nil || !found || cred.AcceptedRemote != "" {
		t.Fatal("saving a local credential did not clear the pin")
	}
}

// BL-1040: the acceptance switch is scoped to set-mongo-credentials (and, since BL-1195, set-redis-password).
func TestBL1040MongoAcceptRemoteFlagScope(t *testing.T) {
	r, _, _ := redisRig(t, "")
	for _, verb := range []string{"clear-mongo-credentials", "mongo-status", "set-redis-tls", "setup-sql", "start", "help", "version", "vm-probe", "diag-probe"} {
		if code, _, _ := r.do(verb, "--accept-remote=false"); code != exitUsage {
			t.Errorf("%s returned %d, want usage exit", verb, code)
		}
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

func TestSetMongoWideSavesWithWarning(t *testing.T) {
	wide := func() *fakeMongo {
		f := okMongo(t)
		f.replies[bbmongo.CmdConnectionStatus] = statusReply(t, bson.A{"find", "insert"}, bson.D{{Key: "db", Value: "shop"}, {Key: "collection", Value: ""}})
		return f
	}
	real := func(f *fakeMongo) mongoCheckFunc {
		return func(cred bbmongo.Credential) (int, string, string, error) {
			return mongoCheckTLS(dialer(f, nil), cred)
		}
	}
	// No flag: saved, with the warning code and a sentence naming what the user can do.
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = real(wide())
	c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	if c != 0 || !bbmongo.HasCredential(mongoDir(r, path)) || !strings.Contains(out, `"saved":true`) || !strings.Contains(out, `"wideWarned":true`) ||
		!strings.Contains(out, `"wide-rights"`) || !strings.Contains(out, "writing database documents") {
		t.Fatalf("wide without the flag: %d %s", c, out)
	}
	// The old flag still works and is harmless.
	r, path, _ = redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = real(wide())
	c, out, _ = r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--accept-wide", "--json")
	_, found, err := bbmongo.LoadCredential(mongoDir(r, path), testSealer{})
	if c != 0 || err != nil || !found || !strings.Contains(out, `"wide-rights"`) {
		t.Fatalf("wide with the old flag: %d %s %v %v", c, out, found, err)
	}
}

func TestSetMongoNoSecretInAnyAnswer(t *testing.T) {
	leak := errors.New("failed for " + markUser + " " + markPass)
	reasons := []error{nil, errMongoInvalid, errMongoUnreachable, errMongoRefused, errMongoCannotRead, bbmongo.ErrAddress, leak}
	for _, asJSON := range []bool{true, false} {
		for _, cerr := range reasons {
			for _, handover := range []bool{false, true} {
				r, path, _ := redisRig(t, credJSON(markUser, markPass))
				r.d.mongoCheck = (&mongoCall{err: cerr, databases: 1}).fn
				r.d.secretHandover = (&handoverCall{answer: boundMongoDoc(t, mongoAddr, markUser, markPass, "", "", ""), answerFail: leakIf(handover, leak)}).fetch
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
	for _, cerr := range []error{errMongoInvalid, errMongoUnreachable, errMongoRefused, errMongoCannotRead, errors.New("other")} {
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
