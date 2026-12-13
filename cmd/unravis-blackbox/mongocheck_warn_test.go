package main

import (
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

func wideThenServerStatusFails(t *testing.T, serr error) *fakeMongo {
	t.Helper()
	f := okMongo(t)
	f.replies[bbmongo.CmdConnectionStatus] = statusReply(t, bson.A{"find", "insert"}, bson.D{{Key: "db", Value: "shop"}, {Key: "collection", Value: ""}})
	f.errs[bbmongo.CmdServerStatus] = serr
	return f
}

// The warning computed from connectionStatus is not discarded when a later step fails with something other than "no access":
// it comes back beside the failure.
func TestMongoCheckKeepsWarningWhenServerStatusFails(t *testing.T) {
	f := wideThenServerStatusFails(t, errors.New("socket closed"))
	_, _, warning, err := mongoCheckTLS(dialer(f, nil), bbmongo.Credential{Host: "127.0.0.1", Port: 27017, User: checkUser, Password: checkPass})
	if !errors.Is(err, errMongoUnreachable) {
		t.Fatalf("err = %v, want the unreachable answer", err)
	}
	if !strings.Contains(warning, "writing database documents") || !strings.Contains(warning, "Unravis still only reads") {
		t.Fatalf("warning = %q, want the wide-rights sentence", warning)
	}
	// A refusal of serverStatus itself keeps its own answer.
	f = wideThenServerStatusFails(t, bbmongo.ErrNoAccess)
	if _, _, _, err := mongoCheckTLS(dialer(f, nil), bbmongo.Credential{Host: "127.0.0.1", Port: 27017, User: checkUser, Password: checkPass}); !errors.Is(err, errMongoCannotRead) {
		t.Fatalf("err = %v, want cannot-read", err)
	}
}

// The command's failed answer carries its own sentence and the warning, in JSON and as text.
func TestSetMongoFailureAnswerCarriesTheWarning(t *testing.T) {
	check := func(cred bbmongo.Credential) (int, string, string, error) {
		return mongoCheckTLS(dialer(wideThenServerStatusFails(t, errors.New("socket closed")), nil), cred)
	}
	r, path, _ := redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = check
	c, out, _ := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	ans := jsonAnswer(t, out)
	warnings, _ := ans["warnings"].([]any)
	if c != exitFail || ans["ok"] != false || ans["message"] == "" || ans["message"] == nil || len(warnings) != 1 ||
		!strings.Contains(out, `"wide-rights"`) || !strings.Contains(out, "writing database documents") {
		t.Fatalf("json: %d %s", c, out)
	}
	if bbmongo.HasCredential(mongoDir(r, path)) {
		t.Fatal("a failed check saved a login")
	}
	r, path, _ = redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = check
	c, _, errs := r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin")
	if c != exitFail || !strings.Contains(errs, "Warning:") || !strings.Contains(errs, "writing database documents") {
		t.Fatalf("text: %d %s", c, errs)
	}
	// A failure without a warning is the old answer: no "warnings" key.
	r, path, _ = redisRig(t, credJSON("alice", "pw"))
	r.d.mongoCheck = (&mongoCall{err: errMongoRefused}).fn
	_, out, _ = r.do("set-mongo-credentials", "--config", path, mongoAddrF, mongoAddr, "--credential-stdin", "--json")
	if strings.Contains(out, "warnings") {
		t.Fatalf("a failure with no warning grew a warnings key: %s", out)
	}
}
