package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"api-audit-explorer/internal/server"
)

// The dashboard's Coverage screen route answers with the coverage tool's own answer, windows included, and never for a person with no token.
func TestBL1005CoverageScreenRouteIsTheToolAnswer(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	const token = "screen-token"
	mount := server.NewCoverageScreenMount()
	served := server.New(nil, fstest.MapFS{}, token, true, server.WithBlackboxDemo(now), server.WithCoverageScreen(mount))
	do := func(method, path, body, tok string) (int, []byte) {
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		r.Header.Set("X-Audit-Token", tok)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		served.ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}
	var list struct{ Items []struct{ ID string } }
	if _, body := do(http.MethodGet, "/api/blackbox", "", token); json.Unmarshal(body, &list) != nil || len(list.Items) == 0 {
		t.Fatalf("list %s", body)
	}
	path := "/api/blackbox/" + list.Items[0].ID + "/coverage"
	body := `{"from":"` + now.Add(-time.Hour).Format(time.RFC3339) + `","to":"` + now.Format(time.RFC3339) + `"}`
	if code, out := do(http.MethodPost, path, body, token); code != http.StatusServiceUnavailable {
		t.Fatalf("before the mount: %d %s", code, out)
	}
	mountCoverageScreen(served, token, mount)
	code, out := do(http.MethodPost, path, body, token)
	var answer struct {
		Items []struct {
			DataTypes []struct{ Type, Status string }
			Windows   struct {
				Investigation struct {
					Kinds []struct{ Type, State string }
				}
			}
		}
	}
	if code != http.StatusOK || json.Unmarshal(out, &answer) != nil || len(answer.Items) != 1 || len(answer.Items[0].DataTypes) != 12 || len(answer.Items[0].Windows.Investigation.Kinds) != 13 {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := do(http.MethodPost, path, body, "wrong"); code != http.StatusUnauthorized {
		t.Errorf("no token: %d", code)
	}
}
