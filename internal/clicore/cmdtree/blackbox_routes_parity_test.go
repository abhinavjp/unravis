package cmdtree

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"api-audit-explorer/internal/clicap"
)

// Parity gap 10 (D:\Scratch\blackbox-parity-gaps.md): every /api/blackbox route the server registers must say how the command line
// and the MCP bridge serve it, or why they must not. A route added later fails TestBlackboxRoutesAreAllClassified until it is listed.
//
// Keys are "METHOD /pattern", the pattern as written in the route table (internal/server/blackbox.go).

// blackboxRouteMap: the route is, or should be, served by a read-only command or tool. The value is either a capability-matrix row
// (an operation name that exists in internal/clicap) or "gap N: ..." where N is the gap number of the parity analysis. A "gap"
// is work left, not a claim that something is mapped.
var blackboxRouteMap = map[string]string{
	"GET /api/blackbox":                         "blackbox.status", // 'unravis blackbox status': the list, the same tool as blackbox_get_status
	"POST /api/blackbox/validate":               "gap 11: settings-file validation is only in unravis-blackbox 'config validate'; no read-only unravis command",
	"POST /api/blackbox/{id}/check":             "blackbox.status", // 'unravis blackbox status --id ID': the one check blackbox_get_status makes
	"GET /api/blackbox/{id}/diagnostics":        "gap 1: recorder diagnostics; no status verb or tool yet",
	"POST /api/blackbox/{id}/coverage":          "blackbox.coverage",  // the dashboard's Coverage screen: the same tool code
	"POST /api/blackbox/{id}/coverage-window":   "blackbox.coverage",  // 'unravis blackbox coverage --from --to' (blackbox_get_coverage)
	"POST /api/blackbox/{id}/series":            "blackbox.series",    // 'unravis blackbox series' and 'blackbox events' read this route (blackbox_get_series, blackbox_get_events)
	"POST /api/blackbox/history":                "blackbox.history",   // 'unravis blackbox history' (blackbox_get_history)
	"POST /api/blackbox/{id}/iis-routes":        "blackbox.iisroutes", // 'unravis blackbox iis-routes' (blackbox_get_iis_routes)
	"POST /api/blackbox/{id}/suspects":          "blackbox.suspects",  // 'unravis blackbox suspects' (blackbox_get_suspects)
	"POST /api/blackbox/{id}/facts":             "blackbox.facts",     // 'unravis blackbox facts' (blackbox_get_facts): latest host facts and their changes
	"POST /api/blackbox/{id}/host-reading":      "gap 3: what happened at a time; no command or tool yet",
	"GET /api/blackbox/this-pc":                 "gap 1: find the recorder on this PC and its state; no status verb yet",
	"POST /api/blackbox/check-saved":            "blackbox.check.saved", // 'unravis blackbox check KIND --connection NAME' (blackbox_check_connection): a SAVED connection, no typed password
	"GET /api/blackbox/items":                   "blackbox.items",       // 'unravis blackbox items' (blackbox_list_items): BBCK-7
	"GET /api/blackbox/this-pc/doctor":          "blackbox.doctor",      // 'unravis blackbox doctor' (blackbox_doctor): the recorder's own dependency check of this PC, including --only quiet re-check
	"GET /api/blackbox/this-pc/captures":        "blackbox.captures",    // 'unravis blackbox captures' (blackbox_get_captures): the saved on-demand captures of this PC, read only (BL-823, BL-824)
	"GET /api/blackbox/this-pc/doctor/sql-port": "blackbox.doctor",      // 'unravis blackbox doctor' (blackbox_doctor): read-only SQL port candidates attached as sqlPort when a plan item has needsPort
	"GET /api/blackbox/this-pc/record":          "blackbox.record.get",  // 'unravis blackbox record get' (blackbox_get_record): BBCK-7
	"POST /api/blackbox/this-pc/record/plan":    "blackbox.record.plan", // 'unravis blackbox record set' (blackbox_set_record): says what a change would do, writes nothing
	"GET /api/blackbox/this-pc/disks":           "blackbox.disks.get",   // 'unravis blackbox disks get' (blackbox_get_disks): FID-22, also carries the drives of this PC (GET .../drives)
	"POST /api/blackbox/this-pc/disks/plan":     "blackbox.disks.plan",  // 'unravis blackbox disks plan' (blackbox_plan_disks): says what a choice would do, writes nothing
}

// blackboxUIOnly: the route stays in the web app on purpose. The value is the one-line reason.
var blackboxUIOnly = map[string]string{
	"POST /api/blackbox/this-pc/sql/this-pc":            "window-only form hint: answers whether the typed server name is this PC, to show the certificate box or the note; the sign-in itself enforces the same rule for every door",
	"POST /api/blackbox/this-pc/record":                 "write: changes what the recorder records; window-only (BBM-1), the command and the tools plan it through POST .../record/plan",
	"POST /api/blackbox/this-pc/disks":                  "write: changes which drives the Disk space card watches and restarts the recorder; window-only (BBM-1), the command and the tools plan it through POST .../disks/plan",
	"POST /api/blackbox/this-pc/disks/test":             "window-only picker step: checks one share or folder and answers waiting at once; the command and the tools get the same check from POST .../disks/plan with check true",
	"POST /api/blackbox":                                "write: adds a Blackbox to the list (carries a read key)",
	"POST /api/blackbox/test":                           "wizard step: dry run of adding a Blackbox (carries a read key)",
	"POST /api/blackbox/pack":                           "wizard step: builds a settings file for the installer",
	"GET /api/blackbox/this-pc/targets":                 "wizard step: lists what the install wizard can record",
	"GET /api/blackbox/this-pc/folders":                 "wizard step: folder picker of the install wizard",
	"GET /api/blackbox/this-pc/drives":                  "wizard step: drive picker of the install wizard",
	"GET /api/blackbox/this-pc/doctor/fixes":            "window-only: the full list of fixes; the command and the tools get the fixes that apply in the plan field of blackbox.doctor (BL-1107)",
	"POST /api/blackbox/this-pc/doctor/fix":             "write (elevated): a person must be at the Windows approval prompt; the command and the tools show the plan in the `plan` field of blackbox.doctor (BL-1107)",
	"POST /api/blackbox/this-pc/doctor/full-check":      "write (elevated): a person must be at the Windows approval prompt; the command and the tools run the plain doctor, `unravis-blackbox doctor` elevated is the manual fallback",
	"POST /api/blackbox/this-pc/doctor/bundle":          "write (elevated): a person must be at the Windows approval prompt; the support bundle of the last 2 hours (BL-AUD-086), `unravis-blackbox bundle --since 2h` in an administrator window is the manual fallback",
	"POST /api/blackbox/this-pc/install":                "write: installs the recorder service (elevated)",
	"POST /api/blackbox/this-pc/start":                  "write: starts the recorder service",
	"POST /api/blackbox/this-pc/stop":                   "write: stops the recorder service",
	"POST /api/blackbox/this-pc/apply":                  "write: applies a settings file and restarts the recorder (elevated)",
	"POST /api/blackbox/this-pc/remove":                 "write: removes the recorder service (elevated)",
	"POST /api/blackbox/this-pc/config-history":         "window-only (elevated): a person must be at the Windows approval prompt",
	"POST /api/blackbox/this-pc/config-rollback":        "write (elevated), screen only by design (BL-1073)",
	"POST /api/blackbox/this-pc/update":                 "write: replaces the recorder program (elevated)",
	"POST /api/blackbox/this-pc/snapshot":               "write: copies the recordings to a new folder",
	"POST /api/blackbox/this-pc/sql/setup":              "secret: turns SQL collection on and takes a SQL login",
	"POST /api/blackbox/this-pc/sql/login/clear":        "secret: removes the stored SQL login",
	"POST /api/blackbox/this-pc/redis/check":            "wizard step: probes Redis with a password the person just typed",
	"POST /api/blackbox/this-pc/mongo/check":            "wizard step: probes MongoDB with a password the person just typed",
	"POST /api/blackbox/check-connection":               "read-only connection check for a saved SQL or MongoDB source, or Redis with a password typed for that call. BACKEND ONLY today: the Check connection button is BBCHK-3 (docs/ui/BACKEND-ONLY.md); it stays out of the CLI and MCP on purpose because it takes a typed password; they use POST /api/blackbox/check-saved, which names a saved connection instead",
	"POST /api/blackbox/this-pc/redis/credential":       "secret: stores the Redis password",
	"POST /api/blackbox/this-pc/redis/credential/clear": "secret: removes the Redis password",
	"POST /api/blackbox/this-pc/mongo/credential":       "secret: stores the MongoDB password",
	"POST /api/blackbox/this-pc/mongo/test":             "secret: tests a MongoDB login without saving it (the password never reaches the CLI or an AI)",
	"POST /api/blackbox/this-pc/mongo/credential/clear": "secret: removes the MongoDB password",
	"PUT /api/blackbox/{id}/key":                        "secret: sets the read key",
	"POST /api/blackbox/{id}/reveal-key":                "secret: shows the sealed read key",
	"DELETE /api/blackbox/{id}":                         "write: removes a Blackbox from the list",
}

var (
	bbRouteStart   = regexp.MustCompile(`\bbbRoute\(`)
	bbRoutePattern = regexp.MustCompile(`^bbRoute\(\s*"([^"]*)"`)
	bbRouteHead    = regexp.MustCompile(`^bbRoute\(\s*"([^"]*)"\s*,\s*(\w+)\(\s*"([^"]*)"\s*\)`)
	bbRouteMethod  = regexp.MustCompile(`http\.Method(Get|Post|Put|Delete|Patch)\b`)
)

const bbEntryPrefix = "/api/blackbox/{id}"

// bbCallEnd returns the index just after the parenthesis that closes the call opening at src[start] ("bbRoute(" starts there), so a
// route's methods are searched only inside its own call. String and rune literals are skipped. It returns len(src) when unbalanced.
func bbCallEnd(src string, start int) int {
	depth := 0
	for i := start; i < len(src); i++ {
		switch c := src[i]; c {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		case '"', '\'', '`':
			for i++; i < len(src) && src[i] != c; i++ {
				if c != '`' && src[i] == '\\' {
					i++
				}
			}
		}
	}
	return len(src)
}

// bbMatcherPattern is the pattern a matcher literal stands for: bbExact("/p") is "/p", bbEntryPath("/s") is "/api/blackbox/{id}/s".
// ok is false for a matcher this test does not know, which is then not compared.
func bbMatcherPattern(matcher, lit string) (string, bool) {
	switch matcher {
	case "bbExact":
		return lit, true
	case "bbEntryPath":
		return bbEntryPrefix + lit, true
	}
	return "", false
}

// scanBlackboxRoutes reads the route registrations out of Go source: each bbRoute("/pattern", matcher("..."), ...) call, with the
// http.Method... names inside that call only. It returns "METHOD /pattern" keys, sorted, and one problem per call it cannot read: a
// pattern that is not a string literal, a matcher that stands for another pattern, or a call with no http.Method... in it.
func scanBlackboxRoutes(src string) (routes, problems []string) {
	for _, m := range bbRouteStart.FindAllStringIndex(src, -1) {
		if strings.HasSuffix(src[:m[0]], "func ") {
			continue // the definition, not a registration
		}
		call := src[m[0]:bbCallEnd(src, m[1]-1)]
		pat := bbRoutePattern.FindStringSubmatch(call)
		if pat == nil {
			problems = append(problems, "a bbRoute call has a pattern that is not a string literal: "+firstLine(call))
			continue
		}
		pattern := pat[1]
		if !strings.HasPrefix(pattern, "/api/blackbox") {
			continue
		}
		head := bbRouteHead.FindStringSubmatch(call)
		if head == nil {
			problems = append(problems, "route "+pattern+" is not bbRoute(\"literal\", matcher(\"literal\"), ...): "+firstLine(call))
			continue
		}
		if want, ok := bbMatcherPattern(head[2], head[3]); ok && want != pattern {
			problems = append(problems, "route "+pattern+" has a matcher for another pattern: "+want)
		}
		methods := bbRouteMethod.FindAllStringSubmatch(call, -1)
		if len(methods) == 0 {
			problems = append(problems, "route "+pattern+" has no http.Method... in its bbRoute call")
		}
		for _, mm := range methods {
			routes = append(routes, strings.ToUpper(mm[1])+" "+pattern)
		}
	}
	sort.Strings(routes)
	return routes, problems
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// checkBlackboxRoutes returns one problem per route that is in neither map, in both, or has no reason, and per listed route that
// no longer exists.
func checkBlackboxRoutes(routes []string, mapped, uiOnly map[string]string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, r := range routes {
		seen[r] = true
		m, inMap := mapped[r]
		u, inUI := uiOnly[r]
		switch {
		case !inMap && !inUI:
			problems = append(problems, "route "+r+" has no CLI/MCP mapping: add it to blackboxRouteMap or blackboxUIOnly")
		case inMap && inUI:
			problems = append(problems, "route "+r+" is listed in both maps")
		case inMap && strings.TrimSpace(m) == "":
			problems = append(problems, "route "+r+" is mapped with no row or gap")
		case inUI && strings.TrimSpace(u) == "":
			problems = append(problems, "route "+r+" is ui-only with no reason")
		}
	}
	for _, list := range []map[string]string{mapped, uiOnly} {
		for r := range list {
			if !seen[r] {
				problems = append(problems, "listed route "+r+" is not registered any more")
			}
		}
	}
	sort.Strings(problems)
	return problems
}

func blackboxRoutesFromServer(t *testing.T) []string {
	t.Helper()
	routes, problems := scanServerSources(t)
	for _, p := range problems {
		t.Error(p)
	}
	return routes
}

func scanServerSources(t *testing.T) (routes, problems []string) {
	t.Helper()
	dir := filepath.Join("..", "..", "server")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot list the server sources in %s: %v", dir, err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f) //nolint:gosec // f comes from a directory listing of internal/server in this repo
		if err != nil {
			t.Fatal(err)
		}
		r, p := scanBlackboxRoutes(string(raw))
		routes = append(routes, r...)
		problems = append(problems, p...)
	}
	sort.Strings(routes)
	return routes, problems
}

var apiLiteral = regexp.MustCompile(`"(/api/[^"]*)"`)

// bridgeAPIPaths returns every "/api/..." string literal in the non-test sources of internal/mcp. The MCP bridge allow-list
// (Bridge.request in bridge.go) is a switch of such literals, and the Code Mode tools call the same bridge, so this covers both.
func bridgeAPIPaths(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join("..", "..", "mcp")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot list the MCP sources in %s: %v", dir, err)
	}
	paths := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f) //nolint:gosec // f comes from a directory listing of internal/mcp in this repo
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range apiLiteral.FindAllStringSubmatch(string(raw), -1) {
			paths[m[1]] = true
		}
	}
	return paths
}

// bbPatternMatches reports whether a concrete path is the route pattern, a {id} segment standing for any one segment.
func bbPatternMatches(pattern, path string) bool {
	re := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), regexp.QuoteMeta("{id}"), "[^/]+") + "$")
	return re.MatchString(path)
}

// bbBridgeProblems returns one problem per bridge path that reaches a UI-only route, or that is a Blackbox path no map knows. A path
// equal to a pattern reaches that route only; any other path is tried against the {id} patterns.
func bbBridgeProblems(paths map[string]bool, mapped, uiOnly map[string]string) []string {
	var problems []string
	for p := range paths {
		if !strings.HasPrefix(p, "/api/blackbox") {
			continue
		}
		known := false
		for _, exact := range []bool{true, false} {
			for _, list := range []map[string]string{mapped, uiOnly} {
				for route := range list {
					pattern := route[strings.IndexByte(route, ' ')+1:]
					if (pattern == p) != exact || !bbPatternMatches(pattern, p) {
						continue
					}
					known = true
					if _, ui := uiOnly[route]; ui {
						problems = append(problems, "the MCP bridge reaches "+route+", which is classified UI-only")
					}
				}
			}
			if known {
				break
			}
		}
		if !known {
			problems = append(problems, "the MCP bridge names the Blackbox path "+p+", which is in neither route map")
		}
	}
	sort.Strings(problems)
	return problems
}

func TestBlackboxUIOnlyRoutesAreNotReachableFromMCP(t *testing.T) {
	paths := bridgeAPIPaths(t)
	if !paths["/api/info"] || !paths["/api/requests"] {
		t.Fatalf("the scan no longer finds the MCP bridge allow-list (bridge.go Bridge.request): %v", paths)
	}
	for _, p := range bbBridgeProblems(paths, blackboxRouteMap, blackboxUIOnly) {
		t.Error(p)
	}
}

func TestBlackboxBridgeCheckFlagsAUIOnlyRoute(t *testing.T) {
	paths := map[string]bool{"/api/info": true, "/api/blackbox/abc/reveal-key": true, "/api/blackbox/this-pc/start": true, "/api/blackbox/novel/deeper": true}
	got := strings.Join(bbBridgeProblems(paths, blackboxRouteMap, blackboxUIOnly), "\n")
	for _, want := range []string{"reaches POST /api/blackbox/{id}/reveal-key", "reaches POST /api/blackbox/this-pc/start", "path /api/blackbox/novel/deeper"} {
		if !strings.Contains(got, want) {
			t.Errorf("problems %q miss %q", got, want)
		}
	}
	if p := bbBridgeProblems(map[string]bool{"/api/blackbox/this-pc": true}, blackboxRouteMap, blackboxUIOnly); len(p) != 0 {
		t.Errorf("a mapped route was reported: %v", p)
	}
}

func TestBlackboxRoutesAreAllClassified(t *testing.T) {
	routes := blackboxRoutesFromServer(t)
	if len(routes) < 20 {
		t.Fatalf("found only %d Blackbox routes: the scan no longer matches the route table: %v", len(routes), routes)
	}
	for _, p := range checkBlackboxRoutes(routes, blackboxRouteMap, blackboxUIOnly) {
		t.Error(p)
	}
}

// A mapped route may only name a matrix row that exists and is not denied; everything else must say which gap it waits on.
func TestBlackboxRouteMapNamesRealRowsOrGaps(t *testing.T) {
	for route, target := range blackboxRouteMap {
		if strings.HasPrefix(target, "gap ") {
			continue
		}
		row, ok := clicap.Lookup(target)
		if !ok || !row.Complete() {
			t.Errorf("route %s names %q, which is not a complete capability-matrix row (write \"gap N: ...\" if nothing serves it yet)", route, target)
		}
	}
}

func TestBlackboxRouteScanReadsMethodsAndPatterns(t *testing.T) {
	src := `bbRoute("/api/blackbox", bbExact("/api/blackbox"), map[string]routeFunc{
		http.MethodGet: f,
		http.MethodPost: g,
	}),
	bbRoute("/api/blackbox/{id}", bbEntryPath(""), bbM(http.MethodDelete, f)),
	bbRoute("/api/other", x, bbM(http.MethodGet, f)),`
	routes, problems := scanBlackboxRoutes(src)
	got := strings.Join(routes, "|")
	want := "DELETE /api/blackbox/{id}|GET /api/blackbox|POST /api/blackbox"
	if got != want || len(problems) != 0 {
		t.Fatalf("scan = %s %v, want %s", got, problems, want)
	}
}

func TestBlackboxRouteScanStopsAtTheEndOfItsCall(t *testing.T) {
	src := `bbRoute("/api/blackbox/x", bbExact("/api/blackbox/x"), bbM(http.MethodGet, f))
	func later() { _ = http.MethodPost }`
	routes, problems := scanBlackboxRoutes(src)
	if got := strings.Join(routes, "|"); got != "GET /api/blackbox/x" || len(problems) != 0 {
		t.Fatalf("scan = %s %v, want only GET /api/blackbox/x", got, problems)
	}
}

func TestBlackboxRouteScanReportsCallsItCannotRead(t *testing.T) {
	cases := map[string]string{
		"no method":            `bbRoute("/api/blackbox/a", bbExact("/api/blackbox/a"), nil)`,
		"pattern not lit":      `bbRoute(pathVar, bbExact("/api/blackbox/a"), bbM(http.MethodGet, f))`,
		"matcher differs":      `bbRoute("/api/blackbox/a", bbExact("/api/blackbox/b"), bbM(http.MethodGet, f))`,
		"entry suffix differs": `bbRoute("/api/blackbox/{id}/a", bbEntryPath("/b"), bbM(http.MethodGet, f))`,
	}
	for name, src := range cases {
		if routes, problems := scanBlackboxRoutes(src); len(problems) != 1 {
			t.Errorf("%s: routes %v problems %v, want exactly one problem", name, routes, problems)
		}
	}
	if _, problems := scanBlackboxRoutes(`func bbRoute(pattern string, match func(string) (string, bool)) route {`); len(problems) != 0 {
		t.Errorf("the function definition was reported: %v", problems)
	}
}

func TestBlackboxRouteCheckFailsForAnUnmappedRoute(t *testing.T) {
	routes := []string{"GET /api/blackbox/a", "GET /api/blackbox/b", "POST /api/blackbox/c", "GET /api/blackbox/d"}
	mapped := map[string]string{"GET /api/blackbox/a": "gap 1: x"}
	ui := map[string]string{"GET /api/blackbox/b": "write: y", "POST /api/blackbox/c": ""}
	got := strings.Join(checkBlackboxRoutes(routes, mapped, ui), "\n")
	for _, want := range []string{"GET /api/blackbox/d has no CLI/MCP mapping", "POST /api/blackbox/c is ui-only with no reason"} {
		if !strings.Contains(got, want) {
			t.Errorf("problems %q miss %q", got, want)
		}
	}
	if strings.Contains(got, "/a ") || strings.Contains(got, "/b ") {
		t.Errorf("a listed route was reported: %s", got)
	}
	if p := checkBlackboxRoutes(routes[:1], mapped, ui); len(p) != 2 {
		t.Errorf("stale entries not reported: %v", p)
	}
}
