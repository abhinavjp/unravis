package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/sessionproof"
)

// routeCase is one row of the route table: a concrete path for a route pattern
// and the exact set of methods that route allows (as the Allow header lists
// them, sorted).
type routeCase struct {
	pattern string
	path    string
	allow   string
}

var routeCases = []routeCase{
	{"/", "/", "GET, HEAD"},
	{launchPath, launchPath, "GET"},
	{launchStylePath, launchStylePath, "GET, HEAD"},
	{sessionproof.Path, sessionproof.Path, "GET"},
	{"/api/client-log", "/api/client-log", "POST"},
	{"/api/logs/info", "/api/logs/info", "GET"},
	{"/api/connections/recent", "/api/connections/recent", "GET"},
	{"/api/connections/recent/set-aside", "/api/connections/recent/set-aside", "POST"},
	{"/api/connections/recent/{id}", "/api/connections/recent/c1", "DELETE"},
	{"/api/sql-connections", "/api/sql-connections", "GET, POST"},
	{"/api/redis-connections", "/api/redis-connections", "GET, POST"},
	{"/api/sql-connections/test", "/api/sql-connections/test", "POST"},
	{"/api/sql-connections/access", "/api/sql-connections/access", "POST"},
	{"/api/ai-readable", "/api/ai-readable", "GET"},
	{"/api/ai-readable/turn-on", "/api/ai-readable/turn-on", "POST"},
	{"/api/ai-readable/{id}", "/api/ai-readable/c1", "DELETE, PUT"},
	{"/api/ai-readable/{id}/databases", "/api/ai-readable/c1/databases", "GET"},
	{"/api/keeper/status", "/api/keeper/status", "GET"},
	{"/api/keeper/migrate", "/api/keeper/migrate", "POST"},
	{"/api/keeper/remove-old", "/api/keeper/remove-old", "POST"},
	{"/api/sql-connections/{id}", "/api/sql-connections/c1", "DELETE"},
	{"/api/redis-connections/{id}", "/api/redis-connections/c1", "DELETE"},
	{"/api/cases/{id}/health", "/api/cases/c1/health", "GET"},
	{"/api/cases/{id}/health/run", "/api/cases/c1/health/run", "POST"},
	{"/api/cases/{id}/lanes", "/api/cases/c1/lanes", "GET"},
	{"/api/cases/{id}/lanes/sql", "/api/cases/c1/lanes/sql", "POST"},
	{"/api/cases/{id}/lanes/mongo", "/api/cases/c1/lanes/mongo", "POST"},
	{"/api/grant-scripts", "/api/grant-scripts", "GET"},
	{"/api/cases/{id}/ledger", "/api/cases/c1/ledger", "GET, POST"},
	{"/api/cases/{id}/ledger/copy-shared", "/api/cases/c1/ledger/copy-shared", "POST"},
	{"/api/cases/{id}/ledger/{hid}", "/api/cases/c1/ledger/h1", "DELETE, PUT"},
	{"/api/cases/{id}/ledger/{hid}/reuse", "/api/cases/c1/ledger/h1/reuse", "POST"},
	{"/api/cases/{id}/views", "/api/cases/c1/views", "GET, POST"},
	{"/api/cases/{id}/views/{vid}", "/api/cases/c1/views/v1", "DELETE"},
	{"/api/cases/{id}/checklist", "/api/cases/c1/checklist", "GET, POST"},
	{"/api/cases/{id}/checklist/{iid}", "/api/cases/c1/checklist/i1", "DELETE, PUT"},
	{"/api/cases/{id}/report", "/api/cases/c1/report", "POST"},
	{"/api/cases/{id}/workspace", "/api/cases/c1/workspace", "GET, PUT"},
	{"/api/connections/remember", "/api/connections/remember", "POST"},
	{"/api/connections/test", "/api/connections/test", "POST"},
	{"/api/mongo-versions", "/api/mongo-versions", "GET"},
	{"/api/mongo-versions/accept", "/api/mongo-versions/accept", "POST"},
	{"/api/probe/reachable", "/api/probe/reachable", "POST"},
	{"/api/master-key/status", "/api/master-key/status", "GET"},
	{"/api/master-key/setup", "/api/master-key/setup", "POST"},
	{"/api/master-key/unlock", "/api/master-key/unlock", "POST"},
	{"/api/master-key/lock", "/api/master-key/lock", "POST"},
	{"/api/master-key/rewrap", "/api/master-key/rewrap", "POST"},
	{"/api/master-key/reset-damaged", "/api/master-key/reset-damaged", "POST"},
	{"/api/info", "/api/info", "GET"},
	{"/api/version", "/api/version", "GET"},
	{"/api/update-check", "/api/update-check", "POST"},
	{"/api/update/status", "/api/update/status", "GET"},
	{"/api/ui/presence", "/api/ui/presence", "POST"},
	{"/api/ui/returned", "/api/ui/returned", "POST"},
	{"/api/update/result/dismiss", "/api/update/result/dismiss", "POST"},
	{"/api/update/settings", "/api/update/settings", "PUT"},
	{"/api/update/download", "/api/update/download", "POST"},
	{"/api/update/import", "/api/update/import", "POST"},
	{"/api/update/install", "/api/update/install", "POST"},
	{"/api/sources", "/api/sources", "GET, POST"},
	{"/api/sources/import-list", "/api/sources/import-list", "POST"},
	{"/api/sources/{id}/schema", "/api/sources/s/schema", "GET"},
	{"/api/sources/{id}/fields", "/api/sources/s/fields", "GET"},
	{"/api/sources/{id}/coverage", "/api/sources/s/coverage", "GET"},
	{"/api/sources/{id}/stats", "/api/sources/s/stats", "GET"},
	{"/api/sources/{id}", "/api/sources/s", "DELETE"},
	{"/api/mcp/evidence/{alias}", "/api/mcp/evidence/ev1_aaaaaaaaaaaaaaaaaaaaaaaaaa", "GET"},
	{"/api/analyze", "/api/analyze", "POST"},
	{"/api/requests", "/api/requests", "POST"},
	{"/api/activity", "/api/activity", "POST"},
	{"/api/slowest", "/api/slowest", "POST"},
	{"/api/breakdown", "/api/breakdown", "POST"},
	{"/api/daily", "/api/daily", "GET"},
	{"/api/hourgrid", "/api/hourgrid", "GET"},
	{"/api/patterns", "/api/patterns", "POST"},
	{"/api/endpoint-daily", "/api/endpoint-daily", "GET"},
	{"/api/export/preview", "/api/export/preview", "POST"},
	{"/api/export/confirm", "/api/export/confirm", "POST"},
	{"/api/ledger", "/api/ledger", "GET, POST"},
	{"/api/ledger/{id}", "/api/ledger/h1", "DELETE, PUT"},
	{"/api/ledger/{id}/reuse", "/api/ledger/h1/reuse", "POST"},
	{"/api/payload", "/api/payload", "POST"},
	{"/api/record", "/api/record", "POST"},
	{"/api/export", "/api/export", "POST"},
	{"/api/cases", "/api/cases", "GET, POST"},
	{"/api/cases/{id}/key", "/api/cases/c1/key", "GET"},
	{"/api/cases/{id}/key/unlock", "/api/cases/c1/key/unlock", "POST"},
	{"/api/cases/{id}/key/lock", "/api/cases/c1/key/lock", "POST"},
	{"/api/cases/{id}/key/set", "/api/cases/c1/key/set", "POST"},
	{"/api/cases/{id}/key/change", "/api/cases/c1/key/change", "POST"},
	{"/api/cases/{id}/key/remove", "/api/cases/c1/key/remove", "POST"},
	{"/api/cases/{id}/close", "/api/cases/c1/close", "POST"},
	{"/api/cases/{id}/reopen", "/api/cases/c1/reopen", "POST"},
	{"/api/cases/{id}/retries", "/api/cases/c1/retries", "PUT"},
	{"/api/cases/{id}/retries/{retryId}", "/api/cases/c1/retries/1", "DELETE"},
	{"/api/cases/{id}/retries/{retryId}/retry", "/api/cases/c1/retries/1/retry", "POST"},
	{"/api/cases/{id}/imports", "/api/cases/c1/imports", "GET, POST"},
	{"/api/cases/{id}/imports/check", "/api/cases/c1/imports/check", "POST"},
	{"/api/cases/{id}/imports/jobs/{job}", "/api/cases/c1/imports/jobs/j1", "DELETE, GET"},
	{"/api/cases/{id}/events", "/api/cases/c1/events", "GET"},
	{"/api/cases/{id}/series", "/api/cases/c1/series", "GET"},
	{"/api/cases/{id}/resource", "/api/cases/c1/resource", "GET"},
	{"/api/cases/{id}/collect", "/api/cases/c1/collect", "GET"},
	{"/api/cases/{id}/timeline", "/api/cases/c1/timeline", "POST"},
	{"/api/cases/{id}/call-trace", "/api/cases/c1/call-trace", "POST"},
	{"/api/cases/{id}/investigation", "/api/cases/c1/investigation", "POST"},
	{"/api/cases/{id}/tracing", "/api/cases/c1/tracing", "POST"},
	{"/api/cases/{id}/suspects", "/api/cases/c1/suspects", "POST"},
	{"/api/call-trace", "/api/call-trace", "POST"},
	{"/api/local/open-folder", "/api/local/open-folder", "POST"},
	{"/api/blackbox/this-pc/folders", "/api/blackbox/this-pc/folders", "GET"},
	{"/api/blackbox/this-pc/captures", "/api/blackbox/this-pc/captures", "GET"},
	{"/api/blackbox/this-pc/doctor", "/api/blackbox/this-pc/doctor", "GET"},
	{"/api/blackbox/this-pc/doctor/fixes", "/api/blackbox/this-pc/doctor/fixes", "GET"},
	{"/api/blackbox/this-pc/doctor/fix", "/api/blackbox/this-pc/doctor/fix", "POST"},
	{"/api/blackbox/this-pc/doctor/full-check", "/api/blackbox/this-pc/doctor/full-check", "POST"},
	{"/api/blackbox/this-pc/doctor/sql-port", "/api/blackbox/this-pc/doctor/sql-port", "GET"},
	{"/api/discover/capabilities", "/api/discover/capabilities", "GET"},
	{"/api/discover/scans", "/api/discover/scans", "POST"},
	{"/api/discover/scans/{scan}", "/api/discover/scans/s1", "DELETE, GET"},
	{"/api/discover/scans/{scan}/findings/{finding}/locate", "/api/discover/scans/s1/findings/f1/locate", "POST"},
	{"/api/cases/{id}/discover/imports", "/api/cases/c1/discover/imports", "POST"},
	{"/api/cases/{id}/sampler", "/api/cases/c1/sampler", "DELETE, GET, POST"},
	{"/api/cases/{id}/environments", "/api/cases/c1/environments", "GET, PUT"},
	{"/api/cases/{id}/sources", "/api/cases/c1/sources", "GET, POST"},
	{"/api/cases/{id}/sources/{sourceId}", "/api/cases/c1/sources/1", "DELETE, PUT"},
	{"/api/cases/{id}/mongo-sources", "/api/cases/c1/mongo-sources", "GET"},
	{"/api/cases/restore", "/api/cases/restore", "POST"},
	{"/api/cases/{id}/export", "/api/cases/c1/export", "POST"},
	{"/api/cases/erased/{id}", "/api/cases/erased/c1", "DELETE"},
	{"/api/cases/orphan-files", "/api/cases/orphan-files", "GET"},
	{"/api/cases/{id}/archive", "/api/cases/c1/archive", "DELETE, GET, POST"},
	{"/api/cases/{id}/verify", "/api/cases/c1/verify", "DELETE, GET, POST"},
	{"/api/cases/{id}/free", "/api/cases/c1/free", "POST"},
	{"/api/cases/{id}/restore-in-place", "/api/cases/c1/restore-in-place", "POST"},
	{"/api/cases/{id}/restore-as-new", "/api/cases/c1/restore-as-new", "POST"},
	{"/api/cases/{id}", "/api/cases/c1", "DELETE, GET"},
	{"/api/hosts", "/api/hosts", "GET, PUT"},
	{"/api/importers", "/api/importers", "GET"},
	{"/api/blackbox", "/api/blackbox", "GET, POST"},
	{"/api/blackbox/check-saved", "/api/blackbox/check-saved", "POST"},
	{"/api/blackbox/check-connection", "/api/blackbox/check-connection", "POST"},
	{"/api/blackbox/test", "/api/blackbox/test", "POST"},
	{"/api/blackbox/validate", "/api/blackbox/validate", "POST"},
	{"/api/blackbox/pack", "/api/blackbox/pack", "POST"},
	{"/api/blackbox/this-pc", "/api/blackbox/this-pc", "GET"},
	{"/api/blackbox/this-pc/install", "/api/blackbox/this-pc/install", "POST"},
	{"/api/blackbox/this-pc/start", "/api/blackbox/this-pc/start", "POST"},
	{"/api/blackbox/this-pc/stop", "/api/blackbox/this-pc/stop", "POST"},
	{"/api/blackbox/this-pc/apply", "/api/blackbox/this-pc/apply", "POST"},
	{"/api/blackbox/items", "/api/blackbox/items", "GET"},
	{"/api/blackbox/this-pc/record", "/api/blackbox/this-pc/record", "GET, POST"},
	{"/api/blackbox/this-pc/record/plan", "/api/blackbox/this-pc/record/plan", "POST"},
	{disksPath, disksPath, "GET, POST"},
	{disksPlan, disksPlan, "POST"},
	{disksTestURL, disksTestURL, "POST"},
	{"/api/blackbox/this-pc/remove", "/api/blackbox/this-pc/remove", "POST"},
	{"/api/blackbox/this-pc/snapshot", "/api/blackbox/this-pc/snapshot", "POST"},
	{"/api/blackbox/this-pc/doctor/bundle", "/api/blackbox/this-pc/doctor/bundle", "POST"},
	{"/api/blackbox/this-pc/update", "/api/blackbox/this-pc/update", "POST"},
	{"/api/blackbox/this-pc/config-history", "/api/blackbox/this-pc/config-history", "POST"},
	{"/api/blackbox/this-pc/config-rollback", "/api/blackbox/this-pc/config-rollback", "POST"},
	{"/api/blackbox/this-pc/sql/setup", "/api/blackbox/this-pc/sql/setup", "POST"},
	{"/api/blackbox/this-pc/sql/this-pc", "/api/blackbox/this-pc/sql/this-pc", "POST"},
	{"/api/blackbox/this-pc/sql/login/clear", "/api/blackbox/this-pc/sql/login/clear", "POST"},
	{"/api/blackbox/this-pc/mongo/check", "/api/blackbox/this-pc/mongo/check", "POST"},
	{"/api/blackbox/this-pc/redis/check", "/api/blackbox/this-pc/redis/check", "POST"},
	{"/api/blackbox/this-pc/redis/credential", "/api/blackbox/this-pc/redis/credential", "POST"},
	{"/api/blackbox/this-pc/redis/credential/clear", "/api/blackbox/this-pc/redis/credential/clear", "POST"},
	{"/api/blackbox/this-pc/mongo/credential", "/api/blackbox/this-pc/mongo/credential", "POST"},
	{"/api/blackbox/this-pc/mongo/test", "/api/blackbox/this-pc/mongo/test", "POST"},
	{"/api/blackbox/this-pc/mongo/credential/clear", "/api/blackbox/this-pc/mongo/credential/clear", "POST"},
	{"/api/blackbox/{id}/check", "/api/blackbox/bb-1/check", "POST"},
	{"/api/blackbox/{id}/diagnostics", "/api/blackbox/bb-1/diagnostics", "GET"},
	{"/api/blackbox/{id}/key", "/api/blackbox/bb-1/key", "PUT"},
	{"/api/blackbox/history", "/api/blackbox/history", "POST"},
	{"/api/blackbox/{id}/reveal-key", "/api/blackbox/bb-1/reveal-key", "POST"},
	{"/api/blackbox/{id}/host-reading", "/api/blackbox/bb-1/host-reading", "POST"},
	{"/api/blackbox/{id}/series", "/api/blackbox/bb-1/series", "POST"},
	{"/api/blackbox/{id}/coverage", "/api/blackbox/bb-1/coverage", "POST"},
	{"/api/blackbox/{id}/coverage-window", "/api/blackbox/bb-1/coverage-window", "POST"},
	{"/api/blackbox/{id}/facts", "/api/blackbox/bb-1/facts", "POST"},
	{"/api/blackbox/{id}/iis-routes", "/api/blackbox/bb-1/iis-routes", "POST"},
	{"/api/blackbox/{id}/suspects", "/api/blackbox/bb-1/suspects", "POST"},
	{"/api/blackbox/{id}", "/api/blackbox/bb-1", "DELETE"},
	{"/api/servers", "/api/servers", "GET, POST"},
	{"/api/servers/audit/verify", "/api/servers/audit/verify", "GET"},
	{"/api/servers/{id}", "/api/servers/srv-0123456789abcdef01234567", "DELETE, PATCH"},
	{"/api/servers/{id}/secret", "/api/servers/srv-0123456789abcdef01234567/secret", "PUT"},
	{"/api/servers/{id}/host-keys", "/api/servers/srv-0123456789abcdef01234567/host-keys", "POST"},
	{"/api/servers/{id}/pin", "/api/servers/srv-0123456789abcdef01234567/pin", "POST"},
	{"/api/servers/{id}/replace-key", "/api/servers/srv-0123456789abcdef01234567/replace-key", "POST"},
	{"/api/servers/{id}/test", "/api/servers/srv-0123456789abcdef01234567/test", "POST"},
	{"/api/servers/{id}/sources", "/api/servers/srv-0123456789abcdef01234567/sources", "POST"},
	{"/api/servers/{id}/machines", "/api/servers/srv-0123456789abcdef01234567/machines", "POST"},
	{"/api/servers/{id}/blackbox/config-history", "/api/servers/srv-0123456789abcdef01234567/blackbox/config-history", "GET"},
	{"/api/servers/{id}/browse", "/api/servers/srv-0123456789abcdef01234567/browse", "POST"},
	{"/api/servers/{id}/plan", "/api/servers/srv-0123456789abcdef01234567/plan", "POST"},
	{"/api/servers/{id}/pulls", "/api/servers/srv-0123456789abcdef01234567/pulls", "GET, POST"},
	{"/api/servers/{id}/pulls/{job}", "/api/servers/srv-0123456789abcdef01234567/pulls/job-0123456789abcdef", "DELETE, GET"},
	{"/api/servers/{id}/pulls/{job}/files/{name}", "/api/servers/srv-0123456789abcdef01234567/pulls/job-0123456789abcdef/files/a.log", "GET"},
	{"/api/mcp/profiles", "/api/mcp/profiles", "GET"},
	{"/api/mcp/profiles/{id}/{action}", "/api/mcp/profiles/claude/approve", "POST"},
	{"/api/mcp/stop", "/api/mcp/stop", "POST"},
	{"/api/mcp/resume", "/api/mcp/resume", "POST"},
	{"/api/code/types", "/api/code/types", "GET"},
	{"/api/code/settings", "/api/code/settings", "GET, PUT"},
	{"/api/code/run", "/api/code/run", "POST"},
	{"/api/code/runs/{id}/cancel", "/api/code/runs/r1/cancel", "POST"},
}

var routeTestMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}

func hasMethod(allow, method string) bool {
	for _, m := range strings.Split(allow, ", ") {
		if m == method {
			return true
		}
	}
	return false
}

func TestRouteTableCoversEveryRoute(t *testing.T) {
	want := map[string]bool{}
	for _, c := range routeCases {
		want[c.pattern] = true
		rt, _, ok := lookup(c.path)
		if !ok || rt.pattern != c.pattern {
			t.Errorf("lookup(%q) = %v, want pattern %q", c.path, rt, c.pattern)
			continue
		}
		if got := rt.allowHeader(); got != c.allow {
			t.Errorf("%s allows %q, want %q", c.pattern, got, c.allow)
		}
	}
	for _, rt := range routes {
		if !want[rt.pattern] {
			t.Errorf("route %q has no row in routeCases", rt.pattern)
		}
		delete(want, rt.pattern)
	}
	for pattern := range want {
		t.Errorf("routeCases row %q matches no route", pattern)
	}
}

// publicTestRoute: the routes that answer without the X-Audit-Token header. /api/ui/returned proves the session with an HMAC instead, so the
// token never travels to an address that may have been taken by another program (docs/ui/update-restart-flow.md).
func publicTestRoute(path string) bool {
	return path == "/" || path == sessionproof.Path || path == launchPath || path == launchStylePath || path == "/api/ui/returned"
}

func TestRoutesAnswerExpectedStatusPerMethod(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, false)
	for _, c := range routeCases {
		public := publicTestRoute(c.path)
		for _, method := range routeTestMethods {
			res := request(h, method, c.path, "", !public)
			if hasMethod(c.allow, method) {
				if res.Code == http.StatusMethodNotAllowed || strings.Contains(res.Body.String(), "API route was not found.") {
					t.Errorf("%s %s = %d %s, want the route's own handler", method, c.path, res.Code, res.Body.String())
				}
				continue
			}
			if res.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s = %d, want 405", method, c.path, res.Code)
			}
			if got := res.Header().Get("Allow"); got != c.allow {
				t.Errorf("%s %s Allow = %q, want %q", method, c.path, got, c.allow)
			}
			if !strings.Contains(res.Body.String(), "Method not allowed.") {
				t.Errorf("%s %s body = %q", method, c.path, res.Body.String())
			}
		}
	}
}

func TestRoutesRequireTokenBeforeMethodCheck(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, false)
	for _, c := range routeCases {
		if publicTestRoute(c.path) {
			continue
		}
		for _, method := range routeTestMethods {
			if res := request(h, method, c.path, "", false); res.Code != http.StatusUnauthorized {
				t.Errorf("%s %s without token = %d, want 401", method, c.path, res.Code)
			}
		}
	}
}

func TestUnknownRoutesAre404NotMethodErrors(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, false)
	for _, path := range []string{
		"/api/",
		"/api/nope",
		"/api/info/extra",
		"/api/analyze/",
		"/api/export/other",
		"/api/connections",
		"/api/connections/other",
		"/api/ledger/h1/other",
		"/api/ledger/h1/reuse/more",
		"/api/session-proof/x",
		"/api/cases/",
		"/api/cases/c1/other",
		"/api/cases/c1/imports/more",
		"/api/cases/c1/close/more",
		"/api/cases/c1/ledger/h1/other",
		"/api/cases/c1/ledger/h1/reuse/more",
		"/api/cases/c1/ledger/copy-shared/more",
		"/api/cases/c1/views/v1/more",
		"/api/cases/c1/checklist/i1/more",
		"/api/cases/c1/report/more",
		"/api/hosts/x",
	} {
		for _, method := range routeTestMethods {
			res := request(h, method, path, "", true)
			if res.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", method, path, res.Code)
			}
			if got := res.Header().Get("Allow"); got != "" {
				t.Errorf("%s %s sent Allow %q on a 404", method, path, got)
			}
		}
		// Without a token the API still reveals nothing about which paths exist.
		if res := request(h, http.MethodGet, path, "", false); res.Code == http.StatusNotFound {
			t.Errorf("GET %s without token = 404, want 401", path)
		}
	}
}

func TestAssetPathsAllowOnlyGetAndHead(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, false)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		res := request(h, method, "/assets/app.js", "", false)
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s asset = %d Allow %q", method, res.Code, res.Header().Get("Allow"))
		}
	}
	if res := request(h, http.MethodGet, "/missing.js", "", false); res.Code != http.StatusNotFound {
		t.Errorf("GET unknown asset = %d, want 404", res.Code)
	}
}

func TestSourceItemRouteAllowsDeleteOnly(t *testing.T) {
	// Before the route table GET/POST/PUT on /api/sources/{id} answered 404.
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		res := request(h, method, "/api/sources/s", "", true)
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != "DELETE" {
			t.Errorf("%s = %d Allow %q", method, res.Code, res.Header().Get("Allow"))
		}
	}
}
