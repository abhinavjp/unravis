package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/redisconn"
	"api-audit-explorer/internal/sqlconn"
	"api-audit-explorer/internal/store"
)

const redisTestSecret = "r3dis-typed-SECRET-9" //nolint:gosec // test value, not a real credential

// mongoValidator checks a MongoDB link the way the real app does (syntax and TLS only, no network), so a test can show what a saved link
// without a user name or password does in the real code.
type mongoValidator struct {
	*fakeRepository
	real *store.Store
}

func (m *mongoValidator) ValidateConnectionSettings(in audit.ConnectionInput) error {
	return m.real.ValidateConnectionSettings(in)
}

// savedListsEnv is the real saved SQL, MongoDB and Redis stores (sealed files in a temp folder) behind one handler.
func savedListsEnv(t *testing.T) *caseEnv {
	t.Helper()
	dir := t.TempDir()
	prot := storetest.RandomProtector()
	sql, err := sqlconn.New(filepath.Join(dir, "sqlconnections.dat"), prot)
	if err != nil {
		t.Fatal(err)
	}
	mongo, err := history.New(filepath.Join(dir, "connections.dat"), prot)
	if err != nil {
		t.Fatal(err)
	}
	redis, err := redisconn.New(filepath.Join(dir, "redisconnections.dat"), prot)
	if err != nil {
		t.Fatal(err)
	}
	repo := &mongoValidator{fakeRepository: &fakeRepository{}, real: store.New()}
	return &caseEnv{t: t, h: New(repo, testAssets(), testToken, false, WithSQLConnections(sql), WithHistory(mongo), WithRedisConnections(redis))}
}

const (
	sqlSaveBody   = `{"label":"Only SQL","server":"sql01.example.test,1433","auth":"sql","username":"u","password":"typed-secret","rememberPassword":true,"database":"AuditDb"}`
	mongoSaveBody = `{"label":"Only Mongo","connection":{"uri":"mongodb://mongo01.example.test:27017"},"collection":"auditLogs"}`
	redisSaveBody = `{"label":"Only Redis","host":"redis01.example.test","port":6380,"username":"auditor","password":"` + redisTestSecret + `","rememberPassword":true}`
)

func listLabels(t *testing.T, e *caseEnv, path string) string {
	t.Helper()
	res := e.get(path)
	if res.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, res.Code, res.Body)
	}
	return res.Body.String()
}

func idOf(t *testing.T, body string) string {
	t.Helper()
	var one struct {
		ID string `json:"id"`
	}
	decodeBody(t, &httptest.ResponseRecorder{Code: 200, Body: bytes.NewBufferString(body)}, &one)
	if one.ID == "" {
		t.Fatalf("no id in %s", body)
	}
	return one.ID
}

// Save a Redis connection and it shows in the Redis list only; the SQL and MongoDB lists never show it, and theirs never show in Redis.
func TestSavedConnectionKindsStayApart(t *testing.T) {
	for name, build := range map[string]func(*testing.T) *caseEnv{
		"real sealed stores": savedListsEnv,
		"demo stores": func(t *testing.T) *caseEnv {
			return &caseEnv{t: t, h: New(&mongoValidator{fakeRepository: &fakeRepository{}, real: store.New()}, testAssets(), testToken, true)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := build(t)
			var sqlRes, mongoRes, redisRes *httptest.ResponseRecorder
			sqlRes = e.json(http.MethodPost, "/api/sql-connections", sqlSaveBody)
			mongoRes = e.json(http.MethodPost, "/api/connections/remember", mongoSaveBody)
			redisRes = e.json(http.MethodPost, "/api/redis-connections", redisSaveBody)
			for what, res := range map[string]*httptest.ResponseRecorder{"sql": sqlRes, "mongo": mongoRes, "redis": redisRes} {
				if res.Code != http.StatusOK {
					t.Fatalf("save %s = %d %s", what, res.Code, res.Body)
				}
			}
			sqlID, mongoID, redisID := idOf(t, sqlRes.Body.String()), idOf(t, mongoRes.Body.String()), idOf(t, redisRes.Body.String())

			redisList := listLabels(t, e, "/api/redis-connections")
			sqlList := listLabels(t, e, "/api/sql-connections")
			mongoList := listLabels(t, e, "/api/connections/recent")
			if !strings.Contains(redisList, "Only Redis") || strings.Contains(redisList, "Only SQL") || strings.Contains(redisList, "Only Mongo") {
				t.Fatalf("redis list = %s", redisList)
			}
			if !strings.Contains(sqlList, "Only SQL") || strings.Contains(sqlList, "Only Redis") || strings.Contains(sqlList, "Only Mongo") {
				t.Fatalf("sql list = %s", sqlList)
			}
			if !strings.Contains(mongoList, "Only Mongo") || strings.Contains(mongoList, "Only Redis") || strings.Contains(mongoList, "Only SQL") {
				t.Fatalf("mongo list = %s", mongoList)
			}
			// A password is never returned, only that one is held.
			for _, body := range []string{redisSaveBodyAnswer(redisRes), redisList} {
				if strings.Contains(body, redisTestSecret) || strings.Contains(body, `"password"`) || !strings.Contains(body, `"hasPassword":true`) {
					t.Fatalf("redis answer leaks or hides the password flag: %s", body)
				}
			}

			// One kind's id is not found in another kind's forget route, and nothing is removed by the mistake.
			if res := e.json(http.MethodDelete, "/api/redis-connections/"+sqlID, ""); res.Code != http.StatusNotFound {
				t.Fatalf("sql id on the redis route = %d", res.Code)
			}
			if res := e.json(http.MethodDelete, "/api/redis-connections/"+mongoID, ""); res.Code != http.StatusNotFound {
				t.Fatalf("mongo id on the redis route = %d", res.Code)
			}
			if res := e.json(http.MethodDelete, "/api/sql-connections/"+redisID, ""); res.Code != http.StatusNotFound {
				t.Fatalf("redis id on the sql route = %d", res.Code)
			}
			if res := e.json(http.MethodDelete, "/api/connections/recent/"+redisID, ""); res.Code != http.StatusNotFound {
				t.Fatalf("redis id on the mongo route = %d", res.Code)
			}
			for path, want := range map[string]string{"/api/redis-connections": "Only Redis", "/api/sql-connections": "Only SQL", "/api/connections/recent": "Only Mongo"} {
				if !strings.Contains(listLabels(t, e, path), want) {
					t.Fatalf("%s lost %q after a wrong-kind delete", path, want)
				}
			}

			// Forgetting works, and only its own kind goes.
			if res := e.json(http.MethodDelete, "/api/redis-connections/"+redisID, ""); res.Code != http.StatusNoContent {
				t.Fatalf("forget = %d %s", res.Code, res.Body)
			}
			if strings.Contains(listLabels(t, e, "/api/redis-connections"), "Only Redis") {
				t.Fatal("the forgotten connection is still listed")
			}
			if !strings.Contains(listLabels(t, e, "/api/sql-connections"), "Only SQL") || !strings.Contains(listLabels(t, e, "/api/connections/recent"), "Only Mongo") {
				t.Fatal("forgetting a Redis connection removed another kind")
			}
			if res := e.json(http.MethodDelete, "/api/redis-connections/"+redisID, ""); res.Code != http.StatusNotFound {
				t.Fatalf("second forget = %d", res.Code)
			}
		})
	}
}

func redisSaveBodyAnswer(res *httptest.ResponseRecorder) string { return res.Body.String() }

// A Redis with no password is saved as it is, in the real store and in the demo; a password with a control character is still refused,
// and so is a wrong shape.
func TestSavedRedisPasswordIsOptionalButTheShapeIsChecked(t *testing.T) {
	demo := &caseEnv{t: t, h: New(&fakeRepository{}, testAssets(), testToken, true)}
	for name, e := range map[string]*caseEnv{"real": savedListsEnv(t), "demo": demo} {
		t.Run(name, func(t *testing.T) {
			res := e.json(http.MethodPost, "/api/redis-connections", `{"host":"redis-open.example.test"}`)
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"hasPassword":false`) || !strings.Contains(res.Body.String(), `"port":6379`) {
				t.Fatalf("no password = %d %s", res.Code, res.Body)
			}
			for _, body := range []string{
				`{"host":""}`,
				`{"host":"redis://x"}`,
				`{"host":"x","port":70000}`,
				`{"host":"x","username":"two words"}`,
				`{"host":"x","password":"a\nb"}`,
			} {
				if res := e.json(http.MethodPost, "/api/redis-connections", body); res.Code != http.StatusBadRequest {
					t.Errorf("%s = %d %s", body, res.Code, res.Body)
				}
			}
			if res := e.json(http.MethodPost, "/api/redis-connections", `{"host":`); res.Code != http.StatusBadRequest {
				t.Errorf("broken JSON = %d", res.Code)
			}
			if res := e.json(http.MethodDelete, "/api/redis-connections/a%2Fb", ""); res.Code != http.StatusBadRequest {
				t.Errorf("odd id = %d", res.Code)
			}
		})
	}
}

// The demo starts with one sample so the Redis dropdown is not empty, and it keeps no password.
func TestDemoServesASavedRedisConnection(t *testing.T) {
	e := &caseEnv{t: t, h: New(&fakeRepository{}, testAssets(), testToken, true)}
	var list []redisconn.Recent
	decodeBody(t, e.get("/api/redis-connections"), &list)
	if len(list) != 1 || list[0].Label != "Demo Redis" || !list[0].HasPassword {
		t.Fatalf("demo list = %+v", list)
	}
	for i := 0; i < redisconn.MaxRecords; i++ {
		res := e.json(http.MethodPost, "/api/redis-connections", `{"host":"r`+string(rune('a'+i))+`.example.test"}`)
		if i < redisconn.MaxRecords-1 && res.Code != http.StatusOK {
			t.Fatalf("save %d = %d %s", i, res.Code, res.Body)
		}
		if i == redisconn.MaxRecords-1 && res.Code != http.StatusConflict {
			t.Fatalf("21st = %d %s", res.Code, res.Body)
		}
	}
}

// Without a store (no keeper, or an unsupported platform) the routes answer 503 in plain words, never an empty list.
func TestSavedRedisWithoutAStoreIsUnavailable(t *testing.T) {
	e := &caseEnv{t: t, h: New(&fakeRepository{}, testAssets(), testToken, false)}
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/redis-connections", ""},
		{http.MethodPost, "/api/redis-connections", `{"host":"x"}`},
		{http.MethodDelete, "/api/redis-connections/x", ""},
	} {
		if res := e.json(c.method, c.path, c.body); res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "unavailable") {
			t.Errorf("%s %s = %d %s", c.method, c.path, res.Code, res.Body)
		}
	}
}

func TestSavedRedisRoutesNeedTheSessionToken(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, true)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/redis-connections", ""},
		{http.MethodPost, "/api/redis-connections", `{"host":"x"}`},
		{http.MethodDelete, "/api/redis-connections/demo-redis-1", ""},
	} {
		if res := request(h, c.method, c.path, c.body, false); res.Code != http.StatusUnauthorized && res.Code != http.StatusForbidden {
			t.Errorf("%s %s without a token = %d", c.method, c.path, res.Code)
		}
	}
}

// A MongoDB link saved with no user name and no password (an open MongoDB) is accepted by the real settings check and saved.
func TestMongoLinkWithoutAuthIsSaved(t *testing.T) {
	e := savedListsEnv(t)
	res := e.json(http.MethodPost, "/api/connections/remember", mongoSaveBody)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"hasCredentials":false`) {
		t.Fatalf("remember = %d %s", res.Code, res.Body)
	}
	if err := store.New().ValidateConnectionSettings(audit.ConnectionInput{URI: "mongodb://mongo01.example.test:27017"}); err != nil {
		t.Fatalf("the real check refuses a link with no login: %v", err)
	}
}
