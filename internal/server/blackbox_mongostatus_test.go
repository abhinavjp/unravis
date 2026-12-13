package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore/storetest"
)

func fakeMongoStatus(doc string, err error) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) { return []byte(doc), err }
}

func fillMongoWith(doc string) *bbThisPC {
	pc := &bbThisPC{Available: true, Installed: true}
	(&blackboxHub{deps: BlackboxDeps{MongoStatus: fakeMongoStatus(doc, nil)}}).fillMongo(context.Background(), pc)
	return pc
}

func mongoDoc(state string, show bool, version int, script string) string {
	raw, _ := json.Marshal(map[string]any{
		"ok":        true,
		"mongo":     map[string]any{"state": state, "say": "MARKER-SAY", "showScript": show, "version": version, "replicaSet": true, "hasCredential": false},
		"aclScript": script,
	})
	return string(raw)
}

func assertMongoNotReported(t *testing.T, name string, pc *bbThisPC) {
	t.Helper()
	want := bbThisPC{Available: true, Installed: true, MongoState: "unknown", MongoSay: bbMongoNotReported}
	if !reflect.DeepEqual(*pc, want) {
		t.Errorf("%s: block = %+v, want only the unknown state", name, *pc)
	}
}

func TestFillMongoIgnoresUnknownState(t *testing.T) {
	assertMongoNotReported(t, "weird", fillMongoWith(mongoDoc("weird", false, 7, "")))
	assertMongoNotReported(t, "empty", fillMongoWith(mongoDoc("", false, 7, "")))
	if pc := fillMongoWith(mongoDoc("ok", false, 7, "")); pc.MongoState != "ok" {
		t.Errorf("a known word was not taken: %+v", pc)
	}
}

// BL-1040: status exposes the accepted host and port, with an explicit false for an old/local or invalid report.
func TestBL1040MongoStatusRemoteMark(t *testing.T) {
	for _, tc := range []struct {
		mark string
		want string
	}{
		{`,"acceptedRemote":true,"acceptedRemoteAddress":"db.example.test:27017"`, "db.example.test:27017"},
		{`,"acceptedRemote":false`, ""},
		{"", ""},
		{`,"acceptedRemote":true,"acceptedRemoteAddress":"mongodb://` + plantedUser + ":" + plantedSecret + `@db.example.test:27017"`, ""},
	} {
		pc := fillMongoWith(`{"ok":true,"mongo":{"state":"ok","hasCredential":true` + tc.mark + `}}`)
		if (pc.MongoAcceptedRemote != nil) != (tc.want != "") || (pc.MongoAcceptedRemote != nil && pc.MongoAcceptedRemote.Address != tc.want) {
			t.Fatal("wrong remote mark")
		}
		raw, err := json.Marshal(pc)
		if err != nil {
			t.Fatal(err)
		}
		if has := strings.Contains(string(raw), `"mongoAcceptedRemote":{"address":"`+tc.want+`"`); has != (tc.want != "") ||
			(tc.want == "" && strings.Contains(string(raw), "mongoAcceptedRemote")) {
			t.Fatalf("remote mark in JSON is wrong: %s", raw)
		}
		assertNoSecret(t, map[string]string{"status": string(raw)})
	}
}

func TestFillMongoCapsScript(t *testing.T) {
	script := blackbox.MongoAclScript()
	if len(script) > bbMongoScriptMax {
		t.Fatalf("the real script is %d bytes, over the %d cap", len(script), bbMongoScriptMax)
	}
	big := script + strings.Repeat("x", 4*bbMongoScriptMax)
	pc := fillMongoWith(mongoDoc("credential-needed", true, 7, big))
	if pc.MongoShowScript || pc.MongoAclScript != "" {
		t.Errorf("an oversize script was passed through: %d bytes", len(pc.MongoAclScript))
	}
	if pc := fillMongoWith(mongoDoc("credential-needed", true, 7, script)); len(pc.MongoAclScript) > bbMongoScriptMax || !pc.MongoShowScript {
		t.Errorf("the real script was not shown within the cap: %+v", pc)
	}
}

func TestFillMongoOversizeInput(t *testing.T) {
	pc := &bbThisPC{Available: true, Installed: true}
	big := mongoDoc("ok", false, 7, strings.Repeat("y", bbMongoStatusMaxIn))
	(&blackboxHub{deps: BlackboxDeps{MongoStatus: fakeMongoStatus(big, nil)}}).fillMongo(context.Background(), pc)
	assertMongoNotReported(t, "oversize", pc)
}

func TestFillMongoBadJSONIsUnknown(t *testing.T) {
	hub := func(f func(context.Context) ([]byte, error)) *blackboxHub {
		return &blackboxHub{deps: BlackboxDeps{MongoStatus: f}}
	}
	for name, h := range map[string]*blackboxHub{
		"error":    hub(fakeMongoStatus("", errors.New("exec failed"))),
		"empty":    hub(fakeMongoStatus("", nil)),
		"not json": hub(fakeMongoStatus("nope", nil)),
		"not ok":   hub(fakeMongoStatus(`{"ok":false,"mongo":{"state":"ok"}}`, nil)),
		"no ok":    hub(fakeMongoStatus(`{"mongo":{"state":"ok"}}`, nil)),
	} {
		pc := &bbThisPC{Available: true, Installed: true}
		h.fillMongo(context.Background(), pc)
		assertMongoNotReported(t, name, pc)
	}
	// No asker, or no recorder installed: nothing is claimed at all.
	pc := &bbThisPC{Available: true}
	hub(fakeMongoStatus(mongoDoc("ok", false, 7, ""), nil)).fillMongo(context.Background(), pc)
	none := &bbThisPC{Available: true, Installed: true}
	(&blackboxHub{}).fillMongo(context.Background(), none)
	if !reflect.DeepEqual(*pc, bbThisPC{Available: true}) || !reflect.DeepEqual(*none, bbThisPC{Available: true, Installed: true}) {
		t.Errorf("a PC without a recorder or asker got Mongo words: %+v %+v", *pc, *none)
	}
}

func TestFillMongoWordMustMatchDescribe(t *testing.T) {
	for _, state := range []string{"ok", "credential-needed", "auth-refused", "wide", "down", "not-trusted", "denied", "not-installed", "no-credential-needed", "unknown"} {
		pc := fillMongoWith(mongoDoc(state, true, 7, blackbox.MongoAclScript()))
		raw, _ := json.Marshal(pc)
		if strings.Contains(string(raw), "MARKER") {
			t.Errorf("%s: the program's own text reached the block: %s", state, raw)
		}
		src, _ := bbMongoSource(state, 7)
		if want := blackbox.DescribeMongo(src, time.Time{}); pc.MongoState != state || pc.MongoSay != want.Say || pc.MongoSay == "" {
			t.Errorf("%s: state=%q say=%q, want %q", state, pc.MongoState, pc.MongoSay, want.Say)
		}
	}
	// A word that cannot be described the same way is not taken, even when it is a real collector word.
	if _, known := bbMongoSource("ok-ish", 7); known {
		t.Error("an unknown word was accepted")
	}
}

func TestFillMongoScriptOnlyWhenAllowed(t *testing.T) {
	script := blackbox.MongoAclScript()
	cases := []struct {
		name, doc string
		want      bool
	}{
		{"needs a user, exact script", mongoDoc("credential-needed", true, 7, script), true},
		{"denied, exact script", mongoDoc("denied", true, 7, script), true},
		{"wide, exact script", mongoDoc("wide", true, 7, script), true},
		{"program did not ask for it", mongoDoc("credential-needed", false, 7, script), false},
		{"its own script", mongoDoc("credential-needed", true, 7, `db.grantRolesToUser("x", ["root"])`), false},
		{"state that never shows it", mongoDoc("ok", true, 7, script), false},
	}
	for _, c := range cases {
		pc := fillMongoWith(c.doc)
		if pc.MongoShowScript != c.want || (pc.MongoAclScript != "") != c.want {
			t.Errorf("%s: show=%v script=%q, want show=%v", c.name, pc.MongoShowScript, pc.MongoAclScript, c.want)
		}
	}
}

func TestFillMongoClampsVersion(t *testing.T) {
	if pc := fillMongoWith(mongoDoc("down", false, 123456, "")); pc.MongoVersion != 999 {
		t.Errorf("version = %d", pc.MongoVersion)
	}
	if pc := fillMongoWith(mongoDoc("down", false, -4, "")); pc.MongoVersion != 0 {
		t.Errorf("version = %d", pc.MongoVersion)
	}
}

func TestMongoCheckRoute(t *testing.T) {
	asks := 0
	b := newBBEnv(t, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed = true
			return f, err
		}
		d.RedisStatus = fakeRedisStatus(redisDoc("down", false, 7, ""), nil)
		d.MongoStatus = func(ctx context.Context) ([]byte, error) {
			asks++
			return []byte(mongoDoc("down", false, 7, "")), nil
		}
	})
	path := "/api/blackbox/this-pc/mongo/check"
	res := b.post(path, "")
	var pc bbThisPC
	decodeBody(t, res, &pc)
	if res.Code != http.StatusOK || pc.MongoState != "down" || asks != 1 {
		t.Fatalf("check = %d %s asks=%d", res.Code, res.Body, asks)
	}
	if pc.RedisState != "down" {
		t.Errorf("the answer lost its Redis words: %+v", pc)
	}
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		if res := b.e.json(m, path, ""); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d, want 405", m, res.Code)
		}
	}
	for name, mod := range map[string]func(*http.Request){
		"foreign origin": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		"foreign host":   func(r *http.Request) { r.Host = "evil.example" },
		"no token":       func(r *http.Request) { r.Header.Del("X-Audit-Token") },
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(""))
		req.Header.Set("X-Audit-Token", testToken)
		req.Host = "127.0.0.1:8765"
		mod(req)
		rec := httptest.NewRecorder()
		b.e.h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("%s: answered %d", name, rec.Code)
		}
	}
	if asks != 1 {
		t.Errorf("a refused request still asked the recorder: asks=%d", asks)
	}
}

func TestMongoCheckRouteRateLimited(t *testing.T) {
	asks := 0
	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.MongoStatus = func(context.Context) ([]byte, error) {
			asks++
			return []byte(mongoDoc("down", false, 7, "")), nil
		}
	})
	path := "/api/blackbox/this-pc/mongo/check"
	for i := 0; i < connectionTestsPerWindow; i++ {
		if res := b.post(path, ""); res.Code != http.StatusOK {
			t.Fatalf("call %d: %d %s", i, res.Code, res.Body)
		}
	}
	res := b.post(path, "")
	if res.Code != http.StatusTooManyRequests || !strings.Contains(res.Body.String(), "Too many checks in the last minute. Wait a minute, then try again.") {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	if asks > connectionTestsPerWindow {
		t.Errorf("a limited request still asked the recorder: asks=%d", asks)
	}
}

func TestThisPCHasMongoFields(t *testing.T) {
	raw, err := json.Marshal(bbThisPC{})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, k := range []string{"mongoState", "mongoSay", "mongoShowScript", "mongoVersion", "mongoReplicaSet", "mongoHasCredential", "mongoWide"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing %q in %s", k, raw)
		}
	}
	for _, k := range []string{"mongoAclScript", "mongoLastOK"} {
		if _, ok := m[k]; ok {
			t.Errorf("%q must be omitted when empty: %s", k, raw)
		}
	}
	pc := fillMongoWith(`{"ok":true,"mongo":{"state":"ok","version":7,"replicaSet":true,"hasCredential":true,"lastOK":"2020-01-02T03:04:05Z"}}`)
	raw, _ = json.Marshal(pc)
	for _, want := range []string{`"mongoState":"ok"`, `"mongoVersion":7`, `"mongoHasCredential":true`, `"mongoReplicaSet":true`, `"mongoLastOK":"2020-01-02T03:04:05Z"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}
}

// BL-1040: the field is {address, tlsMode, acceptedAt}: the date is the recorder's saved-at time, the mode comes from this app's own record
// and only while its saved-at time equals the recorder's, and neither the pinned IP nor a login can appear.
func TestBL1040MongoAcceptedRemoteFieldDateAndMode(t *testing.T) {
	savedAt := setupT0.Format(time.RFC3339)
	doc := `{"ok":true,"mongo":{"state":"ok","hasCredential":true,"acceptedRemote":true,"acceptedRemoteAddress":"db.example.test:27017","credentialSavedAt":"` + savedAt + `"}}`
	rec := newBBSetupRecord(filepath.Join(t.TempDir(), bbSetupFileName), storetest.RandomProtector())
	hub := func() *blackboxHub {
		return &blackboxHub{setup: rec, deps: BlackboxDeps{MongoStatus: fakeMongoStatus(doc, nil), Now: func() time.Time { return setupT0.Add(time.Hour) }}}
	}
	read := func() *bbThisPC {
		pc := &bbThisPC{Available: true, Installed: true}
		hub().fillMongo(context.Background(), pc)
		return pc
	}
	got := read().MongoAcceptedRemote
	if got == nil || got.Address != "db.example.test:27017" || got.AcceptedAt == nil || !got.AcceptedAt.Equal(setupT0) || got.TLSMode != "" {
		t.Fatalf("without this app's record: %+v", got)
	}
	if err := rec.saveMongo("mu", "", "system", setupT0); err != nil {
		t.Fatal(err)
	}
	if got = read().MongoAcceptedRemote; got == nil || got.TLSMode != "system" {
		t.Fatalf("with a matching record: %+v", got)
	}
	if err := rec.saveMongo("mu", "", "system", setupT0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got = read().MongoAcceptedRemote; got == nil || got.TLSMode != "" {
		t.Fatalf("a record for another login must not give the mode: %+v", got)
	}
	// no date from the recorder: the field stays, the date is left out
	doc = `{"ok":true,"mongo":{"state":"ok","hasCredential":true,"acceptedRemote":true,"acceptedRemoteAddress":"db.example.test:27017"}}`
	if got = read().MongoAcceptedRemote; got == nil || got.AcceptedAt != nil || got.TLSMode != "" {
		t.Fatalf("no saved-at time: %+v", got)
	}
	// a local connection has no field at all
	doc = `{"ok":true,"mongo":{"state":"ok","hasCredential":true,"credentialSavedAt":"` + savedAt + `"}}`
	raw, _ := json.Marshal(read())
	if strings.Contains(string(raw), "mongoAcceptedRemote") {
		t.Fatalf("local connection carries the field: %s", raw)
	}
}
