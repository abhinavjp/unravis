package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/sqlconn"
)

// BL-1070 review: the grant route counts a login or database name in characters, the unit the MCP tool and its input schema (maxLength)
// count, so a name the tool sends is never refused by the route. A 256-character name of two-byte letters is 512 bytes.
func TestBL1070GrantRouteCountsNameCharacters(t *testing.T) {
	healthEnv(t, &fakeSavedSQL{}, func(t *testing.T, e *caseEnv, _ string) {
		for _, c := range []struct {
			name string
			code int
		}{
			{strings.Repeat("a", 256), http.StatusOK},
			{strings.Repeat("é", 256), http.StatusOK},
			{strings.Repeat("a", 257), http.StatusBadRequest},
			{strings.Repeat("é", 257), http.StatusBadRequest},
		} {
			for _, field := range []string{"login", "database"} {
				res := e.get("/api/grant-scripts?kind=mongo&" + field + "=" + url.QueryEscape(c.name))
				if res.Code != c.code {
					t.Errorf("%s of %d characters (%d bytes) = %d, want %d", field, len([]rune(c.name)), len(c.name), res.Code, c.code)
				}
			}
		}
		// An unknown kind is answered with every kind of the one list.
		res := e.get("/api/grant-scripts?kind=oracle")
		for _, k := range dbhealth.GrantKinds {
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), k) {
				t.Errorf("unknown kind = %d %s, want 400 naming %q", res.Code, res.Body, k)
			}
		}
	})
}

// heldNoAccess is a saved list whose password the keeper holds, in a build whose keeper client cannot run the access check.
type heldNoAccess struct{ fakeSavedSQL }

func (h *heldNoAccess) Held(string) (bool, error) { return true, nil }
func (h *heldNoAccess) TestSaved(context.Context, keeper.SQLRef) (dbhealth.TestResult, string, error) {
	return dbhealth.TestResult{}, "", nil
}
func (h *heldNoAccess) HealthSaved(context.Context, keeper.SQLRef, string) (dbhealth.Report, error) {
	return dbhealth.Report{}, nil
}
func (h *heldNoAccess) LaneSaved(context.Context, keeper.SQLRef, string, dbhealth.LaneRequest) (dbhealth.Report, error) {
	return dbhealth.Report{}, nil
}

// BL-1070 review: the access route's 503 for a build that cannot check a held login carries its own code, so the command line and the MCP
// tool can say that, not "the saved connections could not be read".
func TestBL1070AccessRouteNamesTheBuildThatCannotCheck(t *testing.T) {
	saved := &heldNoAccess{fakeSavedSQL{in: sqlconn.Input{Server: "db01", Auth: "sql", Username: "u", Encrypt: "mandatory"}}}
	for name, mk := range tagStores(t) {
		t.Run(name, func(t *testing.T) {
			store, _ := mk()
			e := tagEnv(t, store, &fakeRepository{}, WithSQLConnections(saved))
			res := e.json(http.MethodPost, "/api/sql-connections/access", `{"savedId":"saved1"}`)
			if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), `"code":"keeper-no-access"`) ||
				!strings.Contains(res.Body.String(), "This build cannot check a saved login that the key keeper holds.") {
				t.Fatalf("access = %d %s", res.Code, res.Body)
			}
		})
	}
}
