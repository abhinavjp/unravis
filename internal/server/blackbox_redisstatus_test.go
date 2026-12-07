package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func fakeRedisStatus(doc string, err error) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) { return []byte(doc), err }
}

func fillRedisWith(doc string) *bbThisPC {
	pc := &bbThisPC{Available: true, Installed: true}
	(&blackboxHub{deps: BlackboxDeps{RedisStatus: fakeRedisStatus(doc, nil)}}).fillRedis(context.Background(), pc)
	return pc
}

func redisDoc(state string, show bool, version int, script string) string {
	raw, _ := json.Marshal(map[string]any{
		"ok":        true,
		"redis":     map[string]any{"state": state, "say": "MARKER-SAY", "showScript": show, "version": version, "aclPossible": true, "hasCredential": false},
		"aclScript": script,
	})
	return string(raw)
}

func assertNotReported(t *testing.T, name string, pc *bbThisPC) {
	t.Helper()
	want := bbThisPC{Available: true, Installed: true, RedisState: "unknown", RedisSay: bbRedisNotReported}
	if !reflect.DeepEqual(*pc, want) {
		t.Errorf("%s: block = %+v, want only the unknown state", name, *pc)
	}
}

func TestFillRedisIgnoresUnknownState(t *testing.T) {
	assertNotReported(t, "weird", fillRedisWith(redisDoc("weird", false, 7, "")))
	assertNotReported(t, "empty", fillRedisWith(redisDoc("", false, 7, "")))
	if pc := fillRedisWith(redisDoc("ok", false, 7, "")); pc.RedisState != "ok" {
		t.Errorf("a known word was not taken: %+v", pc)
	}
}

func TestFillRedisCapsScript(t *testing.T) {
	script := blackbox.RedisAclScript()
	if len(script) > bbRedisScriptMax {
		t.Fatalf("the real script is %d bytes, over the %d cap", len(script), bbRedisScriptMax)
	}
	big := script + strings.Repeat("x", 4*bbRedisScriptMax)
	pc := fillRedisWith(redisDoc("password-needed", true, 7, big))
	if pc.RedisShowScript || pc.RedisAclScript != "" {
		t.Errorf("an oversize script was passed through: %d bytes", len(pc.RedisAclScript))
	}
	if pc := fillRedisWith(redisDoc("password-needed", true, 7, script)); len(pc.RedisAclScript) > bbRedisScriptMax || !pc.RedisShowScript {
		t.Errorf("the real script was not shown within the cap: %+v", pc)
	}
}

func TestFillRedisOversizeInput(t *testing.T) {
	pc := &bbThisPC{Available: true, Installed: true}
	big := redisDoc("ok", false, 7, strings.Repeat("y", bbRedisStatusMaxIn))
	(&blackboxHub{deps: BlackboxDeps{RedisStatus: fakeRedisStatus(big, nil)}}).fillRedis(context.Background(), pc)
	assertNotReported(t, "oversize", pc)
}

func TestFillRedisBadJSONIsUnknown(t *testing.T) {
	hub := func(f func(context.Context) ([]byte, error)) *blackboxHub {
		return &blackboxHub{deps: BlackboxDeps{RedisStatus: f}}
	}
	for name, h := range map[string]*blackboxHub{
		"error":    hub(fakeRedisStatus("", errors.New("exec failed"))),
		"empty":    hub(fakeRedisStatus("", nil)),
		"not json": hub(fakeRedisStatus("nope", nil)),
		"not ok":   hub(fakeRedisStatus(`{"ok":false,"redis":{"state":"ok"}}`, nil)),
		"no ok":    hub(fakeRedisStatus(`{"redis":{"state":"ok"}}`, nil)),
	} {
		pc := &bbThisPC{Available: true, Installed: true}
		h.fillRedis(context.Background(), pc)
		assertNotReported(t, name, pc)
	}
	// No asker, or no recorder installed: nothing is claimed at all.
	pc := &bbThisPC{Available: true}
	hub(fakeRedisStatus(redisDoc("ok", false, 7, ""), nil)).fillRedis(context.Background(), pc)
	(&blackboxHub{}).fillRedis(context.Background(), &bbThisPC{Available: true, Installed: true})
	if !reflect.DeepEqual(*pc, bbThisPC{Available: true}) {
		t.Errorf("a PC without a recorder got Redis words: %+v", *pc)
	}
}

func TestFillRedisTakesSentenceFromServerNotProgram(t *testing.T) {
	for _, state := range []string{"ok", "password-needed", "password-refused", "down", "not-trusted", "denied", "too-old-for-user", "not-installed", "no-password-needed", "unknown"} {
		pc := fillRedisWith(redisDoc(state, true, 7, blackbox.RedisAclScript()))
		raw, _ := json.Marshal(pc)
		if strings.Contains(string(raw), "MARKER") {
			t.Errorf("%s: the program's own text reached the block: %s", state, raw)
		}
		if pc.RedisState != state || pc.RedisSay == "" {
			t.Errorf("%s: state=%q say=%q", state, pc.RedisState, pc.RedisSay)
		}
	}
	if pc := fillRedisWith(redisDoc("down", false, 7, "")); !strings.Contains(pc.RedisSay, "not answering") {
		t.Errorf("sentence = %q", pc.RedisSay)
	}
}

func TestFillRedisScriptOnlyWhenAllowed(t *testing.T) {
	script := blackbox.RedisAclScript()
	cases := []struct {
		name, doc string
		want      bool
	}{
		{"needs a user, exact script", redisDoc("password-needed", true, 7, script), true},
		{"denied, exact script", redisDoc("denied", true, 0, script), true},
		{"program did not ask for it", redisDoc("password-needed", false, 7, script), false},
		{"its own script", redisDoc("password-needed", true, 7, "ACL SETUSER default on nopass +@all"), false},
		{"state that never shows it", redisDoc("ok", true, 7, script), false},
		{"too old for users", redisDoc("too-old-for-user", true, 5, script), false},
	}
	for _, c := range cases {
		pc := fillRedisWith(c.doc)
		if pc.RedisShowScript != c.want || (pc.RedisAclScript != "") != c.want {
			t.Errorf("%s: show=%v script=%q, want show=%v", c.name, pc.RedisShowScript, pc.RedisAclScript, c.want)
		}
	}
}

func TestFillRedisClampsVersion(t *testing.T) {
	if pc := fillRedisWith(redisDoc("down", false, 123456, "")); pc.RedisVersion != 999 {
		t.Errorf("version = %d", pc.RedisVersion)
	}
	if pc := fillRedisWith(redisDoc("down", false, -4, "")); pc.RedisVersion != 0 {
		t.Errorf("version = %d", pc.RedisVersion)
	}
}

func TestRedisCheckRouteIsPostOnlyAndSameOrigin(t *testing.T) {
	asks := 0
	b := newBBEnv(t, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed = true
			return f, err
		}
		d.RedisStatus = func(ctx context.Context) ([]byte, error) {
			asks++
			return []byte(redisDoc("down", false, 7, "")), nil
		}
	})
	path := "/api/blackbox/this-pc/redis/check"
	res := b.post(path, "")
	var pc bbThisPC
	decodeBody(t, res, &pc)
	if res.Code != http.StatusOK || pc.RedisState != "down" || asks != 1 {
		t.Fatalf("check = %d %s asks=%d", res.Code, res.Body, asks)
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

func TestThisPCHasRedisFields(t *testing.T) {
	raw, err := json.Marshal(bbThisPC{})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, k := range []string{"redisState", "redisSay", "redisShowScript", "redisVersion", "redisAclPossible", "redisHasCredential"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing %q in %s", k, raw)
		}
	}
	for _, k := range []string{"redisAclScript", "redisLastOK"} {
		if _, ok := m[k]; ok {
			t.Errorf("%q must be omitted when empty: %s", k, raw)
		}
	}
	pc := fillRedisWith(`{"ok":true,"redis":{"state":"ok","version":7,"aclPossible":true,"hasCredential":true,"lastOK":"2020-01-02T03:04:05Z"}}`)
	raw, _ = json.Marshal(pc)
	for _, want := range []string{`"redisState":"ok"`, `"redisVersion":7`, `"redisHasCredential":true`, `"redisLastOK":"2020-01-02T03:04:05Z"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}
}
