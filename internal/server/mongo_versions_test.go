package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
)

type flipSealer struct{}

func (flipSealer) Protect(v []byte) ([]byte, error) {
	out := make([]byte, len(v))
	for i, c := range v {
		out[i] = ^c
	}
	return out, nil
}
func (f flipSealer) Unprotect(v []byte) ([]byte, error) { return f.Protect(v) }

// BL-AUD-061: the version memory routes list what the store remembered and take the person's accept of a waiting driver change.
func TestMongoVersionsRoutesListAndAcceptAWaitingDriverChange(t *testing.T) {
	book, err := mongoversion.Open(filepath.Join(t.TempDir(), "mongoversions.dat"), flipSealer{})
	if err != nil {
		t.Fatal(err)
	}
	key, err := book.KeyOf("old-mongo:27017")
	if err != nil {
		t.Fatal(err)
	}
	read34 := mongoversion.FromVersion("3.4.24", 5)
	read34.Readable, read34.Warning = true, "" // as a build whose 3.4 path reads it would see it
	if _, err := book.Observe(key, "payroll-old", read34, true); err != nil {
		t.Fatal(err)
	}
	if d, _ := book.Observe(key, "payroll-old", mongoversion.FromVersion("4.4.29", 9), true); d.Open {
		t.Fatal("a driver path change opened")
	}
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithMongoVersions(book))

	res := request(h, http.MethodGet, "/api/mongo-versions", "", true)
	if res.Code != http.StatusOK {
		t.Fatalf("list status %d %s", res.Code, res.Body)
	}
	var list struct {
		Servers []mongoversion.Entry `json:"servers"`
		Note    string               `json:"note"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Servers) != 1 || list.Servers[0].Change == nil || !list.Servers[0].Change.NeedsAccept {
		t.Fatalf("list = %s (%v)", res.Body, err)
	}
	if strings.Contains(res.Body.String(), "27017") {
		t.Fatalf("the list carries the address: %s", res.Body)
	}

	for _, bad := range []string{`{"key":"../x"}`, `{"key":""}`, `{}`} {
		if res := request(h, http.MethodPost, "/api/mongo-versions/accept", bad, true); res.Code != http.StatusBadRequest {
			t.Errorf("accept %s = %d", bad, res.Code)
		}
	}
	if res := request(h, http.MethodPost, "/api/mongo-versions/accept", `{"key":"0123456789abcdef"}`, true); res.Code != http.StatusNotFound {
		t.Errorf("accept of an unknown key = %d", res.Code)
	}
	// Review of BL-AUD-061, SHOULD 7: the MCP bridge and the MCP agent hold the session token, but accepting is the person's decision.
	for _, ua := range []string{"unravis-mcp", "unravis-mcp-agent", "unravis-mcp/1.2"} {
		req := httptest.NewRequest(http.MethodPost, "/api/mongo-versions/accept", strings.NewReader(`{"key":"`+key+`"}`))
		req.Host = "127.0.0.1:8765"
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", ua)
		got := httptest.NewRecorder()
		h.ServeHTTP(got, req)
		if got.Code != http.StatusForbidden {
			t.Fatalf("accept from User-Agent %q = %d %s; want 403", ua, got.Code, got.Body)
		}
	}
	if list, _ := book.List(); list[0].Change == nil {
		t.Fatal("a refused accept took the change")
	}
	res = request(h, http.MethodPost, "/api/mongo-versions/accept", `{"key":"`+key+`"}`, true)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"driverPath":"modern"`) {
		t.Fatalf("accept = %d %s", res.Code, res.Body)
	}
	if res := request(h, http.MethodPost, "/api/mongo-versions/accept", `{"key":"`+key+`"}`, false); res.Code != http.StatusUnauthorized {
		t.Errorf("accept without the session token = %d", res.Code)
	}
}

func TestMongoVersionsListWithoutAMemoryIsEmptyNotAnError(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	res := request(h, http.MethodGet, "/api/mongo-versions", "", true)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"servers":[]`) {
		t.Fatalf("list = %d %s", res.Code, res.Body)
	}
	if res := request(h, http.MethodPost, "/api/mongo-versions/accept", `{"key":"0123456789abcdef"}`, true); res.Code != http.StatusServiceUnavailable {
		t.Errorf("accept with no memory = %d", res.Code)
	}
}
