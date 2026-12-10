package blackbox

import (
	"slices"
	"strings"
	"testing"
)

const (
	mongoTestID   = "0123456789abcdef0123456789abcdef"
	mongoTestPipe = `\.\pipe\UnravisKeeper`
)

func TestSetMongoArgvHasNoSecretOrUser(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"databases":3}`}
	n, err := sqlPC(f).SetMongoCredentials(t.Context(), mongoTestID, mongoTestPipe, "mongodb://localhost:27018", "ops", true, MongoTLS{})
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if len(f.calls) != 1 || !f.calls[0].elevated {
		t.Fatalf("calls %+v", f.calls)
	}
	want := []string{"set-mongo-credentials", "--json", "--secret-handover", mongoTestID, "--keeper-pipe", mongoTestPipe,
		"--mongo-address", "localhost:27018", "--auth-db", "ops", "--accept-wide"}
	if !slices.Equal(f.calls[0].args, want) {
		t.Errorf("args %q, want %q", f.calls[0].args, want)
	}

	f.calls = nil
	if _, err := sqlPC(f).SetMongoCredentials(t.Context(), mongoTestID, mongoTestPipe, "[::1]:27017", "", false, MongoTLS{}); err != nil {
		t.Fatal(err)
	}
	args := f.calls[0].args
	if slices.Contains(args, "--accept-wide") || !slices.Contains(args, "[::1]:27017") {
		t.Errorf("args %q", args)
	}
	for _, a := range args {
		if strings.Contains(a, "@") || strings.Contains(strings.ToLower(a), "password") {
			t.Errorf("argument %q looks like it carries a login", a)
		}
	}
}

func TestSetMongoRefusesBadInputBeforeAnyRun(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true}`}
	cases := []struct{ id, addr, authDB string }{
		{"", "localhost:27017", ""},
		{mongoTestID, "user:pw@localhost:27017", ""},
		{mongoTestID, "mongodb+srv://localhost", ""},
		{mongoTestID, "localhost:27017", "bad db name"},
	}
	for _, c := range cases {
		_, err := sqlPC(f).SetMongoCredentials(t.Context(), c.id, mongoTestPipe, c.addr, c.authDB, false, MongoTLS{})
		te, ok := err.(*ThisPCError)
		if !ok || te.Reason != ReasonInvalid || strings.Contains(te.Message, "pw") {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("%d calls ran", len(f.calls))
	}
}

func TestSetMongoReadsOnlyDatabasesFromTheAnswer(t *testing.T) {
	for answer, want := range map[string]int{
		`{"ok":true,"databases":12,"user":"alice","password":"hunter2","saved":true}`: 12,
		`{"ok":true,"databases":99999}`:                                               maxMongoDatabases,
		`{"ok":true,"databases":-4}`:                                                  0,
		`{"ok":true,"saved":true}`:                                                    0,
	} {
		f := &fakeElev{answer: answer}
		n, err := sqlPC(f).SetMongoCredentials(t.Context(), mongoTestID, mongoTestPipe, "localhost:27017", "", false, MongoTLS{})
		if err != nil || n != want {
			t.Errorf("%s: n=%d err=%v, want %d", answer, n, err, want)
		}
	}
	a, err := ParseHelperAnswer([]byte(`{"ok":true,"databases":2,"user":"alice","password":"hunter2"}`))
	if err != nil || a.Databases != 2 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestSetMongoFailureKeepsHelperSentence(t *testing.T) {
	f := &fakeElev{answer: `{"ok":false,"reason":"mongo-auth-refused","message":"Mongo did not accept that user name and password. Nothing was saved."}`}
	_, err := sqlPC(f).SetMongoCredentials(t.Context(), mongoTestID, mongoTestPipe, "localhost:27017", "", false, MongoTLS{})
	te, ok := err.(*ThisPCError)
	if !ok || te.Reason != "mongo-auth-refused" || !strings.Contains(te.Message, "Nothing was saved") {
		t.Errorf("%v", err)
	}
}

func TestClearMongoAndOpFlags(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true}`}
	if err := sqlPC(f).ClearMongoCredentials(t.Context()); err != nil || len(f.calls) != 1 ||
		!slices.Equal(f.calls[0].args, []string{"clear-mongo-credentials", "--json"}) || !f.calls[0].elevated {
		t.Errorf("clear: %v %+v", err, f.calls)
	}
	if !OpSetMongoCredentials.NeedsAdmin() || !OpClearMongoCredentials.NeedsAdmin() {
		t.Error("both Mongo credential operations need administrator rights")
	}
	if !OpSetMongoCredentials.NeedsGuard() || OpClearMongoCredentials.NeedsGuard() {
		t.Error("set carries a keeper id, so it is guarded; clear carries nothing")
	}
}
