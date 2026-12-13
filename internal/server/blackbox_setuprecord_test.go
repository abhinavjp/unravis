package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/sealedfile"
	"api-audit-explorer/internal/sqlaccess"
)

// W2: the app's own record of what the person set up, and the rule that decides when its names are shown.

var setupT0 = time.Date(2026, 12, 6, 10, 15, 30, 0, time.UTC)

const (
	setupLogin    = "svc_reader_login"
	setupServer   = "db01.example.test"
	setupPassword = "PASSWORD-SENTINEL-9f3c71"
)

// savedAtPC is the pretend PC that also says when the recorder sealed the SQL login, as the new helper does.
type savedAtPC struct {
	*simPC
	at time.Time
}

func (p savedAtPC) SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	out, err := p.simPC.SetupSQL(ctx, loginFile, loginSHA, windows, enable)
	if out.LoginSaved {
		out.LoginSavedAt = p.at
	}
	return out, err
}

type signInEnv struct {
	*bbEnv
	path string
	prot sealedfile.Protector
	rec  *bbSetupRecord // a second handle on the same file, for the test to write and read
	doc  string         // what the pretend `sql-status --json` prints now
}

// newSignInEnv is a server with the Blackbox installed on this PC. newer says whether the recorder reports the sign-in capability.
func newSignInEnv(t *testing.T, newer bool) *signInEnv {
	t.Helper()
	e := &signInEnv{path: filepath.Join(t.TempDir(), "cfg", bbSetupFileName), prot: storetest.RandomProtector()}
	e.rec = newBBSetupRecord(e.path, e.prot)
	e.bbEnv = recordEnv(t, newer, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed = true
			return f, err
		}
		if sp, ok := d.ThisPC.(*simPC); ok {
			d.ThisPC = savedAtPC{simPC: sp, at: setupT0}
		}
		d.SQLStatus = func(context.Context) ([]byte, error) { return []byte(e.doc), nil }
		d.SetupRecordPath, d.SetupProtector = e.path, e.prot
	})
	return e
}

func sqlSignInDoc(signIn, savedAt string) string {
	sql := map[string]any{"state": "ok"}
	if signIn != "" {
		sql["signIn"] = signIn
	}
	if savedAt != "" {
		sql["loginSavedAt"] = savedAt
	}
	raw, _ := json.Marshal(map[string]any{"ok": true, "sql": sql})
	return string(raw)
}

func (e *signInEnv) thisPC() bbThisPC {
	e.t.Helper()
	res := e.e.get("/api/blackbox/this-pc")
	if res.Code != http.StatusOK {
		e.t.Fatalf("this-pc = %d %s", res.Code, res.Body)
	}
	var pc bbThisPC
	decodeBody(e.t, res, &pc)
	return pc
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func TestSignInNameIsServedOnlyWhenTheTimesMatch(t *testing.T) {
	e := newSignInEnv(t, true)
	if err := e.rec.saveSQL("sql", setupServer, setupLogin, "saved-1", setupT0); err != nil {
		t.Fatal(err)
	}

	e.doc = sqlSignInDoc("sql", stamp(setupT0))
	pc := e.thisPC()
	if !pc.SQLSignInFacts || pc.SQLSignIn != "sql" || pc.SQLLogin != setupLogin || pc.SQLServer != setupServer || pc.SQLSignInFrom != "app" {
		t.Fatalf("matching times must give the name and server: %+v", pc)
	}

	// The same second, written another way (a fraction, an offset), is the same moment.
	e.doc = sqlSignInDoc("sql", setupT0.Add(900*time.Millisecond).In(time.FixedZone("x", 3600)).Format(time.RFC3339Nano))
	if pc = e.thisPC(); pc.SQLLogin != setupLogin || pc.SQLSignInFrom != "app" {
		t.Fatalf("same second, other spelling: %+v", pc)
	}

	for name, doc := range map[string]string{
		"changed time":      sqlSignInDoc("sql", stamp(setupT0.Add(time.Second))),
		"no time":           sqlSignInDoc("sql", ""),
		"time not a time":   sqlSignInDoc("sql", "yesterday"),
		"login saved again": sqlSignInDoc("sql", stamp(setupT0.Add(48*time.Hour))),
	} {
		e.doc = doc
		pc = e.thisPC()
		if pc.SQLSignIn != "sql" || !pc.SQLSignInFacts || pc.SQLSignInFrom != "recorder" || pc.SQLLogin != "" || pc.SQLServer != "" {
			t.Errorf("%s: the method may show, never a name or server: %+v", name, pc)
		}
	}

	// A record that says Windows sign-in never serves a name for a SQL login.
	if err := e.rec.saveSQL("windows", "", "", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	e.doc = sqlSignInDoc("sql", stamp(setupT0))
	if pc = e.thisPC(); pc.SQLLogin != "" || pc.SQLServer != "" {
		t.Errorf("a Windows record named a SQL login: %+v", pc)
	}

	// No record at all.
	if err := e.rec.clearSQL(); err != nil {
		t.Fatal(err)
	}
	if pc = e.thisPC(); pc.SQLSignIn != "sql" || pc.SQLLogin != "" || pc.SQLServer != "" {
		t.Errorf("no record: %+v", pc)
	}
}

func TestSignInWindowsGivesTheConstantNameAndIgnoresTheRecord(t *testing.T) {
	e := newSignInEnv(t, true)
	if err := e.rec.saveSQL("sql", setupServer, setupLogin, "", setupT0); err != nil {
		t.Fatal(err)
	}
	e.doc = sqlSignInDoc("windows", "")
	pc := e.thisPC()
	if pc.SQLSignIn != "windows" || pc.SQLLogin != `NT SERVICE\UnravisBlackboxSql` || pc.SQLServer != "" || pc.SQLSignInFrom != "recorder" {
		t.Fatalf("windows: %+v", pc)
	}
	if raw, _ := json.Marshal(pc); strings.Contains(string(raw), setupLogin) || strings.Contains(string(raw), setupServer) {
		t.Errorf("the record leaked into a Windows answer: %s", raw)
	}
	e.doc = sqlSignInDoc("none", "")
	if pc = e.thisPC(); pc.SQLSignIn != "none" || pc.SQLLogin != "" || pc.SQLServer != "" || !pc.SQLSignInFacts {
		t.Errorf("none: %+v", pc)
	}
}

func TestSignInFromAnOldRecorderGivesNoMethodAndNoNameEvenWithARecord(t *testing.T) {
	e := newSignInEnv(t, false) // the recorder reports no capability
	if err := e.rec.saveSQL("sql", setupServer, setupLogin, "", setupT0); err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{sqlSignInDoc("sql", stamp(setupT0)), sqlSignInDoc("windows", ""), sqlSignInDoc("", "")} {
		e.doc = doc
		pc := e.thisPC()
		if pc.SQLState != "ok" {
			t.Fatalf("the state must still show: %+v", pc)
		}
		if pc.SQLSignInFacts || pc.SQLSignIn != "" || pc.SQLLogin != "" || pc.SQLServer != "" || pc.SQLSignInFrom != "" {
			t.Errorf("an old recorder gave sign-in words: %+v", pc)
		}
	}
}

func TestSignInOutsideTheClosedListIsDropped(t *testing.T) {
	e := newSignInEnv(t, true)
	if err := e.rec.saveSQL("sql", setupServer, setupLogin, "", setupT0); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"admin", "SQL", "Windows", "sa", " sql", `NT SERVICE\x`} {
		e.doc = sqlSignInDoc(word, stamp(setupT0))
		pc := e.thisPC()
		if pc.SQLState != "ok" || pc.SQLSignIn != "" || pc.SQLLogin != "" || pc.SQLServer != "" || pc.SQLSignInFrom != "" {
			t.Errorf("%q was not dropped: %+v", word, pc)
		}
	}
}

// A hub with no store (as the neighbouring tests build one) cannot ask the recorder anything, so it claims nothing.
func TestSignInWithoutAWayToAskTheRecorderClaimsNothing(t *testing.T) {
	hub := &blackboxHub{deps: BlackboxDeps{SQLStatus: fakeSQLStatus(sqlSignInDoc("sql", stamp(setupT0)), nil)}}
	pc := &bbThisPC{Available: true, Installed: true}
	hub.fillSQL(context.Background(), pc)
	if pc.SQLState != "ok" || pc.SQLSignIn != "" || pc.SQLSignInFacts {
		t.Fatalf("%+v", pc)
	}
}

func TestSetupRecordMissingDamagedOrTooLargeIsNoRecord(t *testing.T) {
	e := newSignInEnv(t, true)
	e.doc = sqlSignInDoc("sql", stamp(setupT0))
	damaged := map[string][]byte{
		"garbage":    []byte("not sealed at all"),
		"too large":  bytes.Repeat([]byte("x"), bbSetupMaxFile+10),
		"empty file": {},
	}
	// Sealed by someone else, and sealed but not JSON, and JSON of another version.
	other, _ := storetest.RandomProtector().Protect([]byte(`{"v":1,"sqlSignIn":"sql","sqlLogin":"` + setupLogin + `","sqlLoginSavedAt":"` + stamp(setupT0) + `"}`))
	damaged["other account"] = other
	notJSON, _ := e.prot.Protect([]byte("{{{"))
	damaged["not json"] = notJSON
	wrongVersion, _ := e.prot.Protect([]byte(`{"v":9,"sqlSignIn":"sql","sqlLogin":"` + setupLogin + `","sqlLoginSavedAt":"` + stamp(setupT0) + `"}`))
	damaged["wrong version"] = wrongVersion

	if got := e.rec.read(); got != (bbSetupDoc{}) {
		t.Fatalf("a missing file gave %+v", got)
	}
	if pc := e.thisPC(); pc.SQLSignIn != "sql" || pc.SQLLogin != "" {
		t.Fatalf("a missing file: %+v", pc)
	}
	if err := os.MkdirAll(filepath.Dir(e.path), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range damaged {
		if err := os.WriteFile(e.path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := e.rec.read(); got != (bbSetupDoc{}) {
			t.Errorf("%s: read gave %+v", name, got)
		}
		res := e.e.get("/api/blackbox/this-pc")
		if res.Code != http.StatusOK {
			t.Errorf("%s: the page failed: %d %s", name, res.Code, res.Body)
		}
		if pc := e.thisPC(); pc.SQLLogin != "" || pc.SQLServer != "" {
			t.Errorf("%s: a name came from a damaged file: %+v", name, pc)
		}
	}
	// A damaged file does not stop the next save: it is replaced.
	if err := e.rec.saveSQL("sql", setupServer, setupLogin, "", setupT0); err != nil {
		t.Fatal(err)
	}
	if got := e.rec.read(); got.SQLLogin != setupLogin {
		t.Errorf("save over a damaged file: %+v", got)
	}
}

func TestSetupRecordPartsAreIndependentAndMergeAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), bbSetupFileName)
	rec := newBBSetupRecord(path, storetest.RandomProtector())
	if err := rec.saveSQL("sql", "s", "l", "id", setupT0); err != nil {
		t.Fatal(err)
	}
	if err := rec.saveMongo("mu", "", "", setupT0); err != nil {
		t.Fatal(err)
	}
	got := rec.read()
	if got.SQLLogin != "l" || got.SQLSavedID != "id" || got.MongoUser != "mu" || got.MongoAuthDB != "" || got.MongoSavedAt != stamp(setupT0) {
		t.Fatalf("merge: %+v", got)
	}
	if err := rec.clearSQL(); err != nil {
		t.Fatal(err)
	}
	if got = rec.read(); got.SQLSignIn != "" || got.SQLLogin != "" || got.SQLLoginSavedAt != "" || got.MongoUser != "mu" {
		t.Fatalf("clear SQL touched Mongo or left SQL: %+v", got)
	}
	if err := rec.clearMongo(); err != nil {
		t.Fatal(err)
	}
	if got = rec.read(); got != (bbSetupDoc{Version: bbSetupVersion}) && got != (bbSetupDoc{}) {
		t.Fatalf("clear Mongo: %+v", got)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".blackbox-setup-*.tmp"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	// A nil record keeps nothing and never fails.
	var none *bbSetupRecord
	if none.saveSQL("sql", "s", "l", "", setupT0) != nil || none.clearMongo() != nil || none.read() != (bbSetupDoc{}) {
		t.Error("a nil record must be a quiet no-op")
	}
}

func TestDemoWritesNoSetupRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), bbSetupFileName)
	hub := newBlackboxHub(BlackboxDeps{SetupRecordPath: path, SetupProtector: storetest.RandomProtector()})
	out := blackbox.SQLSetupOutcome{LoginSaved: true, LoginSavedAt: setupT0}
	req := bbSQLSetupReq{Mode: "login"}

	(&handler{demo: true, bb: hub}).rememberSQLSetup(req, out, setupServer, setupLogin)
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the demo wrote a record")
	}
	// The same call outside the demo does write it, so the check above proves something.
	(&handler{bb: hub}).rememberSQLSetup(req, out, setupServer, setupLogin)
	if got := hub.setup.read(); got.SQLLogin != setupLogin || got.SQLServer != setupServer || got.SQLLoginSavedAt != stamp(setupT0) {
		t.Fatalf("outside the demo: %+v", got)
	}
}

func TestSQLSetupWritesTheRecordFromTheRequestAndClearLoginRemovesIt(t *testing.T) {
	stubAccess(t, readyReport())
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMP", tmp)
	e := newSignInEnv(t, true)

	body := `{"mode":"login","enable":true,"server":"` + setupServer + `","auth":"sql","username":"` + setupLogin + `","password":"` + setupPassword + `","encrypt":"mandatory"}`
	setupRes := e.post(sqlSetupPath, body)
	if setupRes.Code != http.StatusOK {
		t.Fatalf("setup = %d %s", setupRes.Code, setupRes.Body)
	}
	got := e.rec.read()
	if got.SQLSignIn != "sql" || got.SQLServer != setupServer || got.SQLLogin != setupLogin || got.SQLLoginSavedAt != stamp(setupT0) {
		t.Fatalf("record after a SQL login: %+v", got)
	}

	// The page now shows the name, and nothing of the password is in the answer, the record or the file.
	e.doc = sqlSignInDoc("sql", stamp(setupT0))
	thisPC := e.e.get("/api/blackbox/this-pc")
	var pc bbThisPC
	decodeBody(t, thisPC, &pc)
	if pc.SQLLogin != setupLogin || pc.SQLServer != setupServer || pc.SQLSignInFrom != "app" {
		t.Fatalf("this-pc after set-up: %+v", pc)
	}
	plain, _ := json.Marshal(got)
	file, err := os.ReadFile(e.path)
	if err != nil {
		t.Fatal(err)
	}
	unsealed, err := e.prot.Unprotect(file)
	if err != nil {
		t.Fatal(err)
	}
	listed := e.list()
	listAnswer, _ := json.Marshal(listed.ThisPC)
	for place, text := range map[string]string{
		"this-pc answer": thisPC.Body.String(), "list answer": string(listAnswer), "setup answer": setupRes.Body.String(),
		"record": string(plain), "unsealed file": string(unsealed), "sealed file": string(file),
	} {
		if strings.Contains(text, setupPassword) {
			t.Errorf("the password is in the %s", place)
		}
	}
	if strings.Contains(string(unsealed), `"password"`) {
		t.Errorf("the record has a password field: %s", unsealed)
	}
	if raw, _ := json.Marshal(pc); strings.Contains(string(raw), setupPassword) || strings.Contains(strings.ToLower(string(raw)), `"password"`) {
		t.Errorf("the this-PC answer holds a password: %s", raw)
	}

	// Windows sign-in replaces it with the method alone.
	if res := e.post(sqlSetupPath, `{"mode":"windows"}`); res.Code != http.StatusOK {
		t.Fatalf("windows setup = %d %s", res.Code, res.Body)
	}
	if got = e.rec.read(); got.SQLSignIn != "windows" || got.SQLLogin != "" || got.SQLServer != "" || got.SQLLoginSavedAt != "" {
		t.Fatalf("record after Windows sign-in: %+v", got)
	}

	// A login, then "clear login" empties the SQL part.
	if res := e.post(sqlSetupPath, body); res.Code != http.StatusOK {
		t.Fatalf("setup = %d %s", res.Code, res.Body)
	}
	if err := e.rec.saveMongo("mu", "admin", "", setupT0); err != nil {
		t.Fatal(err)
	}
	if res := e.post("/api/blackbox/this-pc/sql/login/clear", ""); res.Code != http.StatusOK {
		t.Fatalf("clear = %d %s", res.Code, res.Body)
	}
	if got = e.rec.read(); got.SQLSignIn != "" || got.SQLLogin != "" || got.SQLServer != "" || got.MongoUser != "mu" {
		t.Fatalf("record after clear: %+v", got)
	}
}

func TestSQLSetupThatIsNotReadyWritesNoRecord(t *testing.T) {
	stubAccess(t, sqlaccess.Report{Reached: true, Verdict: sqlaccess.VerdictNeedsGrant, Checks: []sqlaccess.Check{{ID: "read", State: "failed", Label: "x", Detail: "y"}}})
	e := newSignInEnv(t, true)
	res := e.post(sqlSetupPath, `{"mode":"login","enable":true,"server":"db01","auth":"sql","username":"u","password":"pw","encrypt":"mandatory"}`)
	if res.Code != http.StatusConflict {
		t.Fatalf("setup = %d %s", res.Code, res.Body)
	}
	if _, err := os.Stat(e.path); err == nil {
		t.Error("a refused set-up wrote a record")
	}
}

/* ------------------------------------------------------------------ Mongo */

func mongoCredDoc(hasCredential bool, savedAt string) string {
	m := map[string]any{"state": "ok", "version": 7, "hasCredential": hasCredential}
	if savedAt != "" {
		m["credentialSavedAt"] = savedAt
	}
	raw, _ := json.Marshal(map[string]any{"ok": true, "mongo": m})
	return string(raw)
}

func TestMongoUserIsServedOnlyWhenTheTimesMatchAndALoginIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), bbSetupFileName)
	prot := storetest.RandomProtector()
	rec := newBBSetupRecord(path, prot)
	fill := func(doc string) *bbThisPC {
		pc := &bbThisPC{Available: true, Installed: true}
		hub := newBlackboxHub(BlackboxDeps{MongoStatus: fakeMongoStatus(doc, nil), SetupRecordPath: path, SetupProtector: prot})
		hub.fillMongo(context.Background(), pc)
		return pc
	}
	if pc := fill(mongoCredDoc(true, stamp(setupT0))); pc.MongoUser != "" || pc.MongoState != "ok" {
		t.Fatalf("no record: %+v", pc)
	}
	if err := rec.saveMongo("mongo_reader", "admin", "", setupT0); err != nil {
		t.Fatal(err)
	}
	if pc := fill(mongoCredDoc(true, stamp(setupT0))); pc.MongoUser != "mongo_reader" {
		t.Errorf("matching times: %+v", pc)
	}
	for name, doc := range map[string]string{
		"changed time":   mongoCredDoc(true, stamp(setupT0.Add(time.Second))),
		"no time":        mongoCredDoc(true, ""),
		"time not time":  mongoCredDoc(true, "soon"),
		"no login saved": mongoCredDoc(false, stamp(setupT0)),
	} {
		if pc := fill(doc); pc.MongoUser != "" {
			t.Errorf("%s: a user was served: %+v", name, pc)
		}
	}
	// An older recorder prints no time at all.
	if pc := fill(mongoDoc("ok", false, 7, "")); pc.MongoUser != "" {
		t.Errorf("old recorder: %+v", pc)
	}
}

func TestMongoCredentialRouteKeepsTheUserInTheRecordAndClearRemovesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", bbSetupFileName)
	prot := storetest.RandomProtector()
	rec := newBBSetupRecord(path, prot)
	doc := mongoCredDoc(true, stamp(setupT0))

	r := &redisEnv{keeper: &fakeSecretKeeper{}, elev: &recElev{answer: mongoOKAnswer}, log: &bytes.Buffer{}}
	pc := &blackbox.ThisPC{Elev: r.elev, Program: filepath.Join(os.TempDir(), "unravis-blackbox.exe")}
	withKeeper := func(h *handler) { h.redisKeeper = r.keeper }
	r.bbEnv = newBBEnvWith(t, func(d *BlackboxDeps) {
		d.ThisPC = pc
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed = true
			return f, err
		}
		d.MongoStatus = fakeMongoStatus(doc, nil)
		d.SetupRecordPath, d.SetupProtector = path, prot
	}, WithLogger(bufLogger(r.log)), withKeeper)

	res := r.post(mongoCredPath, mongoBody) // no auth database given: admin
	if res.Code != http.StatusOK {
		t.Fatalf("save = %d %s", res.Code, res.Body)
	}
	got := rec.read()
	if got.MongoUser != plantedUser || got.MongoAuthDB != "admin" || got.MongoSavedAt != stamp(setupT0) {
		t.Fatalf("record: %+v", got)
	}
	file, _ := os.ReadFile(path) //nolint:gosec // the test's own temp file
	unsealed, _ := prot.Unprotect(file)
	thisPC := r.e.get("/api/blackbox/this-pc")
	var block bbThisPC
	decodeBody(t, thisPC, &block)
	if block.MongoUser != plantedUser {
		t.Errorf("the saved user was not served: %+v", block)
	}
	for place, text := range map[string]string{"record": string(unsealed), "this-pc": thisPC.Body.String(), "log": r.log.String(), "answer": res.Body.String()} {
		if strings.Contains(text, plantedSecret) {
			t.Errorf("the Mongo password is in the %s", place)
		}
	}

	if res := r.post(mongoClearPath, ""); res.Code != http.StatusOK {
		t.Fatalf("clear = %d %s", res.Code, res.Body)
	}
	if got = rec.read(); got.MongoUser != "" || got.MongoAuthDB != "" || got.MongoSavedAt != "" {
		t.Errorf("record after clear: %+v", got)
	}
}
