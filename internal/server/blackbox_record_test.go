package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/items"
	"api-audit-explorer/internal/dbcheck"
)

// BBCK-7 and BBCK-3 (API half): the catalog of what can be recorded, and what the Blackbox on this PC records for one area.

const (
	recordPath = "/api/blackbox/this-pc/record"
	planPath   = recordPath + "/plan"
)

// recordEnv is a server with the Blackbox installed on this PC. newer says whether the installed recorder reports that it reads the
// per-item SQL settings.
func recordEnv(t *testing.T, newer bool, mod func(*BlackboxDeps)) *bbEnv {
	t.Helper()
	b := newBBEnv(t, mod)
	// The default folder is a Windows path, so the folder and the log folder are named here: the test then runs on any OS.
	body, err := json.Marshal(map[string]any{"name": "web-a", "folder": filepath.Join(t.TempDir(), "UnravisBlackbox"), "logPaths": []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if res := b.post("/api/blackbox/this-pc/install", string(body)); res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	if newer {
		b.world.get(b.pc.loopback()).status.Capabilities = blackbox.RecorderCapabilities()
	}
	return b
}

func recordCall(t *testing.T, b *bbEnv, path, body string) (int, map[string]any) {
	t.Helper()
	var res *httptest.ResponseRecorder
	if body == "" {
		res = b.e.get(path)
	} else {
		res = b.post(path, body)
	}
	var out map[string]any
	decodeBody(t, res, &out)
	return res.Code, out
}

func idsIn(t *testing.T, v any) []string {
	t.Helper()
	list, _ := v.([]any)
	out := []string{}
	for _, x := range list {
		out = append(out, x.(string))
	}
	return out
}

func TestBBCK7ItemsRouteServesTheCatalogBytes(t *testing.T) {
	b := newBBEnv(t, nil)
	res := b.e.get("/api/blackbox/items")
	if res.Code != http.StatusOK || res.Body.String() != string(items.JSON()) {
		t.Fatalf("items = %d, bytes differ from the catalog file", res.Code)
	}
	for _, area := range items.Areas() {
		res := b.e.get("/api/blackbox/items?area=" + area)
		want, _ := items.AreaJSON(area)
		if res.Code != http.StatusOK || res.Body.String() != string(want) {
			t.Fatalf("items?area=%s = %d %s", area, res.Code, res.Body)
		}
	}
	if res := b.e.get("/api/blackbox/items?area=oracle"); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "Area must be one of") {
		t.Fatalf("unknown area = %d %s", res.Code, res.Body)
	}
	if res := b.post("/api/blackbox/items", `{}`); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST items = %d", res.Code)
	}
}

func TestBBCK7RecordGetReadsTheSavedSettings(t *testing.T) {
	b := recordEnv(t, false, nil)
	code, got := recordCall(t, b, recordPath+"?area=sql", "")
	if code != http.StatusOK || got["area"] != "sql" || got["startingPoint"] != "standard" || got["custom"] != false {
		t.Fatalf("sql = %d %v", code, got)
	}
	if n := len(idsIn(t, got["selected"])); n != 13 {
		t.Fatalf("Standard has 13 ticks, got %d: %v", n, got["selected"])
	}
	if c, _ := got["counters"].(map[string]any); c["state"] != "all" || c["label"] != "13 of 13" {
		t.Fatalf("counters = %v", got["counters"])
	}
	if code, got = recordCall(t, b, recordPath+"?area=recorder", ""); code != http.StatusOK || got["startingPoint"] != "recommended" {
		t.Fatalf("recorder = %d %v", code, got)
	}
	if code, _ = recordCall(t, b, recordPath+"?area=oracle", ""); code != http.StatusBadRequest {
		t.Fatalf("unknown area = %d", code)
	}
	if code, _ = recordCall(t, b, recordPath, ""); code != http.StatusBadRequest {
		t.Fatalf("no area = %d", code)
	}
}

func TestBBCK7RecordNeedsAnInstalledBlackbox(t *testing.T) {
	b := newBBEnv(t, nil)
	bbFail(t, b.e.get(recordPath+"?area=sql"), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	bbFail(t, b.post(recordPath, `{"area":"sql","startingPoint":"deep"}`), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	bbFail(t, b.post(planPath, `{"area":"sql","startingPoint":"deep"}`), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
}

func TestBBCK7RecordPlanStartingPointsAndTicks(t *testing.T) {
	b := recordEnv(t, true, nil)
	code, plan := recordCall(t, b, planPath, `{"area":"sql","startingPoint":"everything"}`)
	if code != http.StatusOK || plan["changed"] != true || plan["customTicks"] != false {
		t.Fatalf("everything = %d %v", code, plan)
	}
	if got := len(idsIn(t, plan["added"])); got != 14 || len(idsIn(t, plan["removed"])) != 0 {
		t.Fatalf("Everything adds 14 ticks to Standard, got %v / %v", plan["added"], plan["removed"])
	}
	if s, _ := plan["settings"].(map[string]any); s["profile"] != "everything" {
		t.Fatalf("settings = %v", plan["settings"])
	}
	// A plan writes nothing.
	if b.pc.cfg.SQL != nil && b.pc.cfg.SQL.Profile != "" && b.pc.cfg.SQL.Profile != "standard" {
		t.Fatal("a plan changed the saved settings")
	}
	// The same as saved is no change.
	if code, plan = recordCall(t, b, planPath, `{"area":"sql","startingPoint":"standard"}`); code != http.StatusOK || plan["changed"] != false {
		t.Fatalf("standard on standard = %d %v", code, plan)
	}
	// One tick on top of Standard is a custom set.
	code, plan = recordCall(t, b, planPath, `{"area":"sql","tick":["locks"]}`)
	if code != http.StatusOK || plan["changed"] != true || plan["customTicks"] != true {
		t.Fatalf("tick = %d %v", code, plan)
	}
	if after, _ := plan["after"].(map[string]any); after["startingPoint"] != items.Custom || after["custom"] != true {
		t.Fatalf("after = %v", plan["after"])
	}
	// Redis: untick one row.
	code, plan = recordCall(t, b, planPath, `{"area":"redis","untick":["slowlog"]}`)
	if code != http.StatusOK || plan["customTicks"] != false || len(idsIn(t, plan["removed"])) != 1 {
		t.Fatalf("redis untick = %d %v", code, plan)
	}
}

func TestBBCK7RecordPlanRefusesWhatCannotBeFollowed(t *testing.T) {
	b := recordEnv(t, true, nil)
	cases := map[string]struct{ body, words string }{
		"linked tick":            {`{"area":"redis","tick":["slowArgs"],"untick":["slowlog"]}`, "needs"},
		"nothing asked":          {`{"area":"sql"}`, "Say what to record"},
		"unknown id":             {`{"area":"sql","tick":["nosuch"]}`, "not something this area can record"},
		"always on":              {`{"area":"sql","untick":["requests"]}`, "always recorded"},
		"both lists":             {`{"area":"sql","tick":["locks"],"untick":["locks"]}`, "both the ticked and the unticked"},
		"unknown starting":       {`{"area":"sql","startingPoint":"nosuch"}`, "Choose one of"},
		"unknown area":           {`{"area":"oracle","startingPoint":"standard"}`, "Area must be one of"},
		"query text, no confirm": {`{"area":"sql","tick":["qtext"]}`, "needs your confirmation"},
	}
	for name, c := range cases {
		res := b.post(planPath, c.body)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), c.words) {
			t.Errorf("%s: %d %s, want 400 with %q", name, res.Code, res.Body, c.words)
		}
		// The save route refuses the same way and writes nothing.
		if res := b.post(recordPath, c.body); res.Code != http.StatusBadRequest {
			t.Errorf("%s (save): %d %s", name, res.Code, res.Body)
		}
	}
	if code, _ := recordCall(t, b, planPath, `{"area":"sql","tick":`); code != http.StatusBadRequest {
		t.Errorf("bad json = %d", code)
	}
}

// BBCK-3 (API half): custom ticks are only written to a recorder that reports it can read them.
func TestBBCK3CustomTicksNeedANewerRecorder(t *testing.T) {
	const body = `{"area":"sql","tick":["locks"]}`
	// An installed recorder that does not report the capability.
	b := recordEnv(t, false, nil)
	for _, path := range []string{planPath, recordPath} {
		res := b.post(path, body)
		f := bbFail(t, res, http.StatusConflict, bbReasonTooOld)
		if f.Error != recordTooOld || f.What != recordTooOld {
			t.Fatalf("%s: words = %q", path, f.Error)
		}
	}
	if b.pc.cfg.SQL != nil && b.pc.cfg.SQL.Checks != nil {
		t.Fatal("a refused request wrote custom checks")
	}
	// Standard, Everything and Deep write the profile only, so an older recorder takes them.
	if code, got := recordCall(t, b, recordPath, `{"area":"sql","startingPoint":"deep"}`); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("deep on an older recorder = %d %v", code, got)
	}
	if b.pc.cfg.SQL == nil || b.pc.cfg.SQL.Profile != "deep" || b.pc.cfg.SQL.Checks != nil {
		t.Fatalf("saved sql = %+v", b.pc.cfg.SQL)
	}
	// A stopped recorder cannot be asked, so it counts as too old.
	b = recordEnv(t, true, nil)
	b.post("/api/blackbox/this-pc/stop", "")
	bbFail(t, b.post(recordPath, body), http.StatusConflict, bbReasonTooOld)
	// A recorder read from a folder has no status to ask.
	b = recordEnv(t, true, nil)
	b.world.get(b.pc.loopback()).status = nil
	bbFail(t, b.post(recordPath, body), http.StatusConflict, bbReasonTooOld)
}

func TestBBCK3SaveWritesAndKeepsTheRestOfTheFile(t *testing.T) {
	b := recordEnv(t, true, nil)
	before := b.pc.cfg
	res := b.post(recordPath, `{"area":"sql","tick":["locks"],"untick":["forwardedRecordsPerSec"]}`)
	var got bbRecordSaved
	decodeBody(t, res, &got)
	if res.Code != http.StatusOK || !got.Wrote || !got.OK || !got.Changed || !got.CustomTicks {
		t.Fatalf("save = %d %s", res.Code, res.Body)
	}
	cfg := b.pc.cfg
	if cfg.SQL == nil || cfg.SQL.Checks == nil {
		t.Fatalf("saved sql = %+v", cfg.SQL)
	}
	// The whole file is kept: only the SQL block moved.
	if cfg.Name != before.Name || cfg.Port != before.Port || cfg.Folder != before.Folder || cfg.IntervalSeconds != before.IntervalSeconds {
		t.Fatalf("the save changed more than the SQL block: %+v -> %+v", before, cfg)
	}
	// Reading it back gives the same ticks the plan promised.
	code, state := recordCall(t, b, recordPath+"?area=sql", "")
	if code != http.StatusOK || state["custom"] != true {
		t.Fatalf("get after save = %d %v", code, state)
	}
	selected := idsIn(t, state["selected"])
	if !slices.Contains(selected, "locks") || slices.Contains(selected, "forwardedRecordsPerSec") {
		t.Fatalf("selected after save = %v", selected)
	}
	// Saving the same again changes nothing and says so.
	res = b.post(recordPath, `{"area":"sql","tick":["locks"],"untick":["forwardedRecordsPerSec"]}`)
	decodeBody(t, res, &got)
	if res.Code != http.StatusOK || got.Wrote || got.Changed {
		t.Fatalf("repeat save = %d %s", res.Code, res.Body)
	}
	// The Recorder area never has a connection to check.
	got = bbRecordSaved{}
	res = b.post(recordPath, `{"area":"recorder","untick":["processes"]}`)
	decodeBody(t, res, &got)
	if res.Code != http.StatusOK || !got.Wrote || got.Check != nil || b.pc.cfg.Record.Processes {
		t.Fatalf("recorder save = %d %s", res.Code, res.Body)
	}
}

func TestBBCK3SaveNeverWritesQueryText(t *testing.T) {
	b := recordEnv(t, true, nil)
	b.post(recordPath, `{"area":"sql","startingPoint":"deep"}`)
	if b.pc.cfg.SQL == nil || b.pc.cfg.SQL.QueryText || b.pc.cfg.SQL.QueryTextMaxChars != 0 {
		t.Fatalf("query text settings moved: %+v", b.pc.cfg.SQL)
	}
}

// BBST-4: check first, then save. A refused sign-in blocks; a server that cannot be reached offers Save anyway.
func TestBBCK3SaveChecksTheConnectionFirst(t *testing.T) {
	const body = `{"area":"sql","startingPoint":"everything"}`
	withDoc := func(doc string) *bbEnv {
		return recordEnv(t, true, func(d *BlackboxDeps) {
			scan := d.Scan
			d.Scan = func() (blackbox.LocalFound, error) {
				f, err := scan()
				f.SQLInstalled, f.SQLRunning = true, true
				return f, err
			}
			d.SQLStatus = fakeSQLStatus(doc, nil)
		})
	}
	// Refused: blocked, no way around it.
	b := withDoc(bbRefusedDoc)
	res := b.post(recordPath, body)
	var refused bbRecordRefused
	decodeBody(t, res, &refused)
	if res.Code != http.StatusConflict || refused.Reason != bbReasonCheckBlock || refused.CanSaveAnyway || refused.Check == nil || refused.Check.ReasonCode != dbcheck.ReasonPermissionMissing {
		t.Fatalf("refused = %d %s", res.Code, res.Body)
	}
	res = b.post(recordPath, `{"area":"sql","startingPoint":"everything","saveAnyway":true}`)
	if res.Code != http.StatusConflict {
		t.Fatalf("saveAnyway went over a refused sign-in: %d %s", res.Code, res.Body)
	}
	if b.pc.cfg.SQL != nil && b.pc.cfg.SQL.Profile == "everything" {
		t.Fatal("a refused save wrote")
	}
	// Cannot be reached: offered, then saved untested.
	b = withDoc(`{"ok":true,"sql":{"state":"waiting","reason":"connect"}}`)
	res = b.post(recordPath, body)
	decodeBody(t, res, &refused)
	if res.Code != http.StatusConflict || refused.Reason != bbReasonUnreached || !refused.CanSaveAnyway {
		t.Fatalf("unreachable = %d %s", res.Code, res.Body)
	}
	var saved bbRecordSaved
	res = b.post(recordPath, `{"area":"sql","startingPoint":"everything","saveAnyway":true}`)
	decodeBody(t, res, &saved)
	if res.Code != http.StatusOK || !saved.Wrote || !saved.SavedUntested || b.pc.cfg.SQL.Profile != "everything" {
		t.Fatalf("save anyway = %d %s", res.Code, res.Body)
	}
	// Works: saved, with the check shown.
	b = withDoc(`{"ok":true,"sql":{"state":"ok","lastOK":"2026-11-30T09:15:00Z"}}`)
	res = b.post(recordPath, body)
	saved = bbRecordSaved{}
	decodeBody(t, res, &saved)
	if res.Code != http.StatusOK || !saved.Wrote || saved.SavedUntested || saved.Check == nil || !saved.Check.OK {
		t.Fatalf("works = %d %s", res.Code, res.Body)
	}
}

func TestBBCK3RedisSaveIsCheckedThroughTheRecordersOwnStatus(t *testing.T) {
	withRedis := func(state string) *bbEnv {
		return recordEnv(t, true, func(d *BlackboxDeps) {
			scan := d.Scan
			d.Scan = func() (blackbox.LocalFound, error) {
				f, err := scan()
				f.Installed = true
				return f, err
			}
			d.RedisStatus = fakeRedisStatus(redisDoc(state, false, 7, ""), nil)
		})
	}
	const body = `{"area":"redis","startingPoint":"everything"}`
	b := withRedis("password-refused")
	bbFail(t, b.post(recordPath, body), http.StatusConflict, bbReasonCheckBlock)
	b = withRedis("down")
	bbFail(t, b.post(recordPath, body), http.StatusConflict, bbReasonUnreached)
	b = withRedis("ok")
	if res := b.post(recordPath, body); res.Code != http.StatusOK || b.pc.cfg.Redis == nil || b.pc.cfg.Redis.Profile != "everything" {
		t.Fatalf("redis ok = %d %s", res.Code, res.Body)
	}
}

func TestBBCK7RecordRoutesAreGuarded(t *testing.T) {
	b := recordEnv(t, true, nil)
	for method, path := range map[string]string{http.MethodPut: recordPath, http.MethodGet: planPath, http.MethodDelete: recordPath} {
		if res := b.e.json(method, path, `{}`); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", method, path, res.Code)
		}
	}
	for _, path := range []string{recordPath, planPath} {
		for name, mod := range map[string]func(*http.Request){
			"foreign origin": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
			"foreign host":   func(r *http.Request) { r.Host = "evil.example" },
			"no token":       func(r *http.Request) { r.Header.Del("X-Audit-Token") },
		} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"area":"recorder","untick":["processes"]}`))
			req.Header.Set("X-Audit-Token", testToken)
			req.Host = "127.0.0.1:8765"
			mod(req)
			rec := httptest.NewRecorder()
			b.e.h.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				t.Errorf("%s %s: answered %d", name, path, rec.Code)
			}
		}
	}
	if !b.pc.cfg.Record.Processes {
		t.Fatal("a refused request changed the settings")
	}
	// Without Blackbox support the routes answer plainly.
	plain := New(&fakeRepository{}, nil, testToken, false)
	req := httptest.NewRequest(http.MethodGet, recordPath+"?area=sql", nil)
	req.Header.Set("X-Audit-Token", testToken)
	req.Host = "127.0.0.1:8765"
	rec := httptest.NewRecorder()
	plain.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("no blackbox answered %d", rec.Code)
	}
}
