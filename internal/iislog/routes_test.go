package iislog

// Backlog: BL-800.

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

func see(t *RouteTable, times int, method, path string, status uint32) {
	for i := 0; i < times; i++ {
		t.observe([]byte(method), []byte(path), true, status, 10, true)
	}
}

func routesOf(t *RouteTable) map[string]uint64 {
	list, other, _ := t.Take(1000)
	out := map[string]uint64{}
	for _, r := range list {
		out[r.Method+" "+r.Route] = r.Requests
	}
	if other.Requests > 0 {
		out["other"] = other.Requests
	}
	return out
}

// templateOf is the route of a path after it was asked for often enough to be shown.
func templateOf(path string) string {
	t := NewRouteTable()
	see(t, routeMinPlace, "GET", path, 200)
	list, _, _ := t.Take(10)
	return list[0].Route
}

func TestBL800RouteTemplate(t *testing.T) {
	for path, want := range map[string]string{
		"/":                                              "/",
		"//":                                             "/",
		"/api/employees":                                 "/api/employees",
		"/API/Employees/":                                "/api/employees",
		"/api/v2/PayRun/GetPayRunSummary":                "/api/v2/payrun/{id}", // after a collection noun only a verb is shown
		"/api/v2/Payroll/GetPayrollSummary":              "/api/v2/payroll/getpayrollsummary",
		"/api/employees/12345/payslips":                  "/api/employees/{id}/payslips",
		"/api/employees/smith/payslips":                  "/api/employees/{id}/payslips",
		"/api/employees/search":                          "/api/employees/search",
		"/api/employees/active":                          "/api/employees/{id}",
		"/api/employees/John.Smith":                      "/api/employees/{id}",
		"/api/employees/jo%20smith":                      "/api/employees/{id}",
		"/api/employees/jo@example.com":                  "/api/employees/{id}",
		"/api/employees/search;jsessionid=abcd":          "/api/employees/{id}",
		"/api/employees?name=smith":                      "/api/employees",
		"/api/employees/search?name=smith/x":             "/api/employees/search",
		"/reset/3f2504e0-4f89-11d3-9a0c-0305e82c3301":    "/{app}/{id}",
		"/api/reset/dGhpc2lzYXRva2Vu":                    "/api/reset/{id}",
		"/Account/Login.aspx":                            "/account/login.aspx",
		"/Login.aspx":                                    "/login.aspx",
		"/Smith/Login.aspx/Get":                          "/{app}/login.aspx/get",
		"/MayGroup/api/reports":                          "/{app}/api/reports",
		"/Payroll/api/reports":                           "/{app}/api/reports", // a listed word that is not a root is not shown first
		"/scripts/jquery-3.7.1.min.js":                   "/scripts/{file}",
		"/favicon.ico":                                   "/{file}",
		"/api/documents/payslip-john-smith.pdf":          "/api/documents/{file}",
		"/v1/v12/v99/v4":                                 "/v1/{id}/{id}/{id}",
		"/v123":                                          "/{app}",
		"/api/employees/V12":                             "/api/employees/{id}",
		"/api/reports/monthly/totals/v2":                 "/api/reports/monthly/totals/{id}",
		"/api/Bill":                                      "/api/{id}",
		"/api/BillList":                                  "/api/{id}",
		"/api/MayGrant":                                  "/api/{id}",
		"/api/APIVersions":                               "/api/apiversions",
		"/api/get-payroll_summary.totals":                "/api/get-payroll_summary.totals",
		"/a/b/c/d/e/f/g/h/i/j":                           "/{app}/{id}/{id}/{id}/{id}/{id}/{id}/{id}/{more}",
		"/{file}/{id}":                                   "/{app}/{id}",
		"/api/{app}":                                     "/api/{id}",
		"/api/" + strings.Repeat("list", 13):             "/api/{id}",
		"/api/-":                                         "/api/{id}",
		"/caf\xc3\xa9/\x00\xff":                          "/{app}/{id}",
		"/api/" + strings.Repeat("x", 5000) + "/reports": "/api/{id}/reports",
	} {
		if got := templateOf(path); got != want {
			t.Errorf("%.60q gives %q, want %q", path, got, want)
		}
	}
}

func readNames(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/names.txt")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var names []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, n := range strings.Fields(line) {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	if len(names) < 3500 {
		t.Fatalf("only %d names: the list was cut", len(names))
	}
	return names
}

// TestBL800RouteWordsHoldNoNames is the privacy rule of the word list: no listed word is a name, no name can be cut into listed words, and
// joining a name to a listed word never gives something made of listed words. It fails on any overlap, so a word that is also a name
// cannot be added.
func TestBL800RouteWordsHoldNoNames(t *testing.T) {
	names := readNames(t)
	words := strings.Fields(routeWordList)
	for _, n := range names {
		if routeWords[n] {
			t.Errorf("%q is a name and is on the word list", n)
		} else if listedWords([]byte(n)) {
			t.Errorf("the name %q can be made of listed words", n)
		}
	}
	if t.Failed() {
		return
	}
	for _, n := range names {
		for _, w := range words {
			for _, s := range []string{n + w, w + n} {
				if !routeWords[s] && listedWords([]byte(s)) { // a joined pair that is itself one listed word says nothing of the name
					t.Errorf("%q (the name %q next to %q) can be made of listed words", s, n, w)
				}
			}
		}
	}
	for _, w := range words {
		if len(w) > routeMaxWord || len(w) < 2 || w != strings.ToLower(w) {
			t.Errorf("%q: a listed word is 2 to %d lower-case letters", w, routeMaxWord)
		}
	}
	for name, set := range map[string]map[string]bool{"root": routeRoots, "verb": routeVerbs} {
		for w := range set {
			if !routeWords[w] {
				t.Errorf("the %s %q is not on the word list", name, w)
			}
		}
	}
	for _, n := range routeNouns {
		if routeVerbs[n] {
			t.Errorf("%q is a collection noun and a verb", n)
		}
	}
}

// The words and examples of the review of 26 December 2026 (C1). Each was shown as text after 20 successful requests.
const (
	reviewAlone  = "nino rota weeks fields keys link close sales stock ledger patch lock home person persons paye nav wage cost goal steps rule cart row trace core old new me the in"
	reviewJoined = "april august june may summer mark grant bill price page hall banks best book books branch case day english field french gross holiday house key law long main major march post read reader self short spring winter my ping to by on"
	reviewPaths  = "nino rota weeks keys link close sales patch nino.rota mark-stock markfields grant.weeks may-ledger billclose mark.keys maygroup hallgroup bestpayroll priceservices"
)

func TestRouteReviewExamplesAreHidden(t *testing.T) {
	all := strings.Fields(reviewAlone + " " + reviewJoined)
	for _, w := range all {
		if routeWords[w] {
			t.Errorf("%q is on the word list", w)
		}
	}
	values := strings.Fields(reviewPaths)
	for i, w := range all {
		other := all[(i*7+3)%len(all)]
		title := strings.ToUpper(w[:1]) + w[1:]
		values = append(values, w, title, title+strings.ToUpper(other[:1])+other[1:], w+"-"+other, w+"."+other, w+"_"+other, w+"group", "best"+w, title+"Services")
	}
	for _, v := range values {
		// Under a collection, under an ordinary place, as the first segment, and in the middle of a route.
		for path, want := range map[string]string{
			"/api/employees/" + v:        "/api/employees/{id}",
			"/api/reports/" + v:          "/api/reports/{id}",
			"/" + v + "/api":             "/{app}/api",
			"/api/" + v + "/reports":     "/api/{id}/reports",
			"/api/companies/" + v + "/x": "/api/companies/{id}/{id}",
		} {
			for _, times := range []int{routeMinSeen, 5000} {
				table := NewRouteTable()
				see(table, times, "GET", path, 200)
				got := routesOf(table)
				for route := range got {
					// After few requests more is hidden than in the end; the value is never there.
					if len(got) != 1 || strings.Contains(route, strings.ToLower(v)) || (times > routeMinPlace && route != "GET "+want) {
						t.Errorf("%q asked for %d times gives %v, want %s", path, times, got, want)
					}
				}
			}
		}
	}
}

func TestRouteWordIsHeldBackUntilItAndItsPlaceAreProven(t *testing.T) {
	table := NewRouteTable()
	see(table, routeMinSeen-1, "GET", "/reports", 200)
	see(table, 500, "GET", "/reports", 404) // not answered: teaches nothing
	see(table, 500, "GET", "/docs", 302)
	got := routesOf(table)
	if len(got) != 2 || got["GET /{app}"] != 519 || got["other"] != 500 {
		t.Fatalf("a word was shown too early: %v", got)
	}
	see(table, 1, "GET", "/reports", 500)
	if got := routesOf(table); got["GET /reports"] != 1 {
		t.Fatalf("a root seen often enough is not shown: %v", got)
	}
	// Below the first segment the place must prove itself too: routeMinPlace requests without one value.
	see(table, routeMinPlace-1, "GET", "/reports/monthly", 200)
	if got := routesOf(table); len(got) != 1 || got["GET /reports/{id}"] != routeMinPlace-1 {
		t.Fatalf("a word was shown before its place was proven: %v", got)
	}
	see(table, 1, "GET", "/reports/monthly", 200)
	if got := routesOf(table); got["GET /reports/monthly"] != 1 {
		t.Fatalf("got %v", got)
	}
}

// H1: any value closes a place, whatever it is made of. Before, only unknown words of letters counted.
func TestRouteAnyValueClosesAPlace(t *testing.T) {
	for _, value := range []string{"12345", "jo+smith", "jo%20smith", "jo@example.com", "smith", "3f2504e0-4f89-11d3-9a0c-0305e82c3301", "v123", "x.pdf/y", strings.Repeat("a", 60)} {
		table := NewRouteTable()
		see(table, 5000, "GET", "/api/payroll/summary", 200)
		if got := routesOf(table); got["GET /api/payroll/summary"] != 5000 {
			t.Fatalf("got %v", got)
		}
		see(table, 1, "GET", "/api/payroll/"+value, 200)
		see(table, 100, "GET", "/api/payroll/summary", 200)
		if got := routesOf(table); got["GET /api/payroll/summary"] != 0 || got["GET /api/payroll/search"] != 0 {
			t.Errorf("after the value %.20q the place still shows a word: %v", value, got)
		}
		// A verb is still shown there, once it was asked for often enough.
		see(table, routeMinSeen, "GET", "/api/payroll/search", 200)
		if got := routesOf(table); got["GET /api/payroll/search"] != routeMinSeen {
			t.Errorf("after the value %.20q a verb is hidden: %v", value, got)
		}
	}
}

// H2: a closed place stays closed however much other traffic follows, and a full table does not forget that it is closed.
func TestRouteClosedPlaceNeverOpensAgain(t *testing.T) {
	table := NewRouteTable()
	see(table, 1, "GET", "/api/payroll/40212", 200)
	see(table, 1000000, "GET", "/api/payroll/summary", 200)
	if got := routesOf(table); got["GET /api/payroll/{id}"] != 1000001 {
		t.Fatalf("other traffic opened the place: %v", got)
	}
	words := strings.Fields(routeWordList)
	for i := 0; table.nodes < routeMaxNodes; i++ {
		see(table, 1, "GET", "/api/reports/"+words[i], 200)
	}
	for i := 0; i < 3*routeIdleTakes; i++ {
		table.Take(40)
	}
	if table.nodes >= routeMaxNodes {
		t.Fatalf("the full table forgot nothing: %d places", table.nodes)
	}
	see(table, 5000, "GET", "/api/payroll/summary", 200)
	if got := routesOf(table); got["GET /api/payroll/{id}"] != 5000 {
		t.Fatalf("the place opened again after it was idle: %v", got)
	}
	// A request that was not answered closes nothing.
	see(table, 100, "GET", "/api/billing/40212", 404)
	see(table, routeMinPlace, "GET", "/api/billing/summary", 200)
	if got := routesOf(table); got["GET /api/billing/summary"] != routeMinPlace {
		t.Fatalf("a 404 closed a place: %v", got)
	}
}

// M1: requests that are not answered never add a place, so a scanner cannot fill the table.
func TestRouteScannerAddsNoPlace(t *testing.T) {
	table := NewRouteTable()
	see(table, routeMinPlace, "GET", "/api/payroll/summary", 200)
	before := table.nodes
	words := strings.Fields(routeWordList)
	for i := 0; i < 20000; i++ {
		for _, status := range []uint32{404, 403, 401, 400, 301, 302} {
			path := fmt.Sprintf("/%s/%s/%d/%s.php/a/b/c/d/e/f/g", words[i%len(words)], words[(i*31)%len(words)], i, words[(i*7)%len(words)])
			see(table, 1, "GET", path[:len(path)-(i%8)*2], status)
		}
	}
	if table.nodes != before {
		t.Fatalf("%d places before the scan, %d after", before, table.nodes)
	}
	see(table, 1, "GET", "/api/payroll/summary", 200)
	got := routesOf(table)
	if got["GET /api/payroll/summary"] != routeMinPlace+1 || got["other"] == 0 {
		t.Fatalf("got %v", got)
	}
	var sum uint64
	for _, n := range got {
		sum += n
	}
	if sum != routeMinPlace+1+120000 {
		t.Fatalf("%d requests counted", sum)
	}
}

// A site that answers 200 to everything: a scanner closes places, which costs words but shows nothing. Roots stay.
func TestRouteScannerOnASiteThatAnswersEverything(t *testing.T) {
	table := NewRouteTable("/api/payroll/summary")
	for i := 0; i < 100; i++ {
		see(table, 100, "GET", "/api/employees", 200)
		see(table, 100, "GET", "/api/payroll/summary", 200)
		see(table, 1, "GET", "/xq"+strings.Repeat("z", i%30), 200)
		see(table, 1, "GET", "/api/xq"+strings.Repeat("z", i%30), 200)
	}
	got := routesOf(table)
	if len(got) != 3 || got["GET /api/{id}"] != 10100 || got["GET /{app}"] != 100 || got["GET /api/payroll/summary"] != 10000 || got["GET /api"] != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestRouteNamedTemplates(t *testing.T) {
	table := NewRouteTable("/api/bacs/{id}/lines", "/api/employees/{id}", "/Clients/{clientId}/Rota", "not a template")
	if len(table.named) != 3 {
		t.Fatalf("%d templates kept", len(table.named))
	}
	see(table, 1, "GET", "/api/BACS/40212/Lines", 200)
	see(table, 2, "GET", "//api/bacs/smith/lines/", 404) // a named route is counted whatever the answer: it adds no place
	see(table, 3, "POST", "/api/bacs/40212/lines?x=1", 200)
	see(table, 4, "GET", "/api/bacs/40212/lines/9", 200) // one segment more: not the template
	see(table, 5, "GET", "/api/employees/smith", 200)
	see(table, 6, "GET", "/clients/acme/rota", 200)
	got := routesOf(table)
	want := map[string]uint64{"GET /api/bacs/{id}/lines": 3, "POST /api/bacs/{id}/lines": 3, "GET /{app}/{id}/{id}/{id}/{id}": 4, "GET /api/employees/{id}": 5, "GET /clients/{id}/rota": 6}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	if table.nodes > 6 {
		t.Fatalf("%d places", table.nodes)
	}
}

func TestCheckRouteTemplates(t *testing.T) {
	for in, want := range map[string]string{
		"/api/payslips/{id}/lines":      "/api/payslips/{id}/lines",
		"/API/Payslips/{employeeId}/x1": "/api/payslips/{id}/x1",
		"/a.b-c_d":                      "/a.b-c_d",
		"/a/b/c/d/e/f/g/h":              "/a/b/c/d/e/f/g/h",
	} {
		if got, err := CheckRouteTemplate(in); err != nil || got != want {
			t.Errorf("%q gives %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "/", "api/x", "/api/", "/api//x", "/api/x?y=1", "/api/x#y", "/api/jo%20smith", "/api/jo smith", "/api/jo@x", "/api/{id", "/api/{}",
		"/api/{1a}", "/api/{a-b}", "/api/x{id}", "/{id}/{id}", "/api/12345", "/api/caf\xc3\xa9", "/api/a\\b", "/a/b/c/d/e/f/g/h/i", "/api/" + strings.Repeat("x", 49),
		"/" + strings.Repeat("abcdefgh/", 14) + "x", "/api/x\n", "/api/*", "/api/..", "/api/{" + strings.Repeat("a", 21) + "}"} {
		if got, err := CheckRouteTemplate(bad); err == nil {
			t.Errorf("%q is accepted as %q", bad, got)
		}
	}
	many := make([]string, RouteMaxTemplates+1)
	for i := range many {
		many[i] = fmt.Sprintf("/api/r%d", i)
	}
	if _, err := CheckRouteTemplates(many); err == nil {
		t.Error("too many templates are accepted")
	}
	if got, err := CheckRouteTemplates(many[:RouteMaxTemplates]); err != nil || len(got) != RouteMaxTemplates {
		t.Errorf("%d templates: %v", len(got), err)
	}
	if _, err := CheckRouteTemplates([]string{"/api/x/{id}", "/API/X/{other}"}); err == nil {
		t.Error("the same template twice is accepted")
	}
}

// L3: the reader holds a stored route to the same rules, so a recording changed by hand shows placeholders, not names.
func TestShownRouteTrustsNoRecording(t *testing.T) {
	named := []string{"/api/bacs/{id}/lines"}
	for in, want := range map[string]string{
		"/":                                  "/",
		"":                                   "/",
		"employees/smith":                    "/",
		"/api/employees/{id}":                "/api/employees/{id}",
		"/api/employees/smith":               "/api/employees/{id}",
		"/employees/smith":                   "/{app}/{id}",
		"/api/employees/search":              "/api/employees/search",
		"/api/employees/summary":             "/api/employees/{id}",
		"/api/payroll/summary":               "/api/payroll/summary",
		"/api/payroll/Summary":               "/api/payroll/{id}",
		"/maygroup/api":                      "/{app}/api",
		"/api/nino.rota":                     "/api/{id}",
		"/api/v2/x/v12":                      "/api/v2/{id}/{id}",
		"/api/absences/v12":                  "/api/absences/{id}",
		"/v1/api/v2/reports/v3":              "/v1/api/v2/reports/{id}",
		"/api/{file}/reports":                "/api/{id}/reports",
		"/api/reports/{file}":                "/api/reports/{file}",
		"/{id}/api":                          "/{app}/api",
		"/api/{app}/{more}":                  "/api/{id}/{id}",
		"/api/bacs/{id}/lines":               "/api/bacs/{id}/lines",
		"/api/bacs/{id}/lines/smith":         "/api/{id}/{id}/{id}/{id}",
		"/api/jo@example.com/12345/a b":      "/api/{id}/{id}/{id}",
		"/a/b/c/d/e/f/g/h/i/j/k":             "/{app}/{id}/{id}/{id}/{id}/{id}/{id}/{id}/{more}",
		"/api/" + strings.Repeat("list", 13): "/api/{id}",
	} {
		if got := ShownRoute(in, named); got != want {
			t.Errorf("%q is shown as %q, want %q", in, got, want)
		}
	}
	if got := ShownRoute("/api/bacs/{id}/lines", nil); got != "/api/{id}/{id}/{id}" {
		t.Errorf("without the list a named route is shown as %q", got)
	}
}

func TestRouteTableIsBoundedAndReconciles(t *testing.T) {
	table := NewRouteTable()
	words := strings.Fields(routeWordList)
	var want Stats
	for i := 0; i < 40000; i++ {
		path := fmt.Sprintf("/%s/%s/%d", words[i%97], words[100+(i*31)%12], i)
		status, ms, timed := uint32(200+100*(i%4)), uint32((i*7919)%70000), i%5 != 0
		want.observe(status, ms, timed)
		table.observe([]byte("GET"), []byte(path), true, status, ms, timed)
	}
	if table.nodes > routeMaxNodes {
		t.Fatalf("%d places", table.nodes)
	}
	list, other, _ := table.Take(40)
	if len(list) != 40 || other.Requests == 0 {
		t.Fatalf("%d routes, %d other", len(list), other.Requests)
	}
	sum := other
	for i := range list {
		sum.add(&list[i])
	}
	want.P50Ms, want.P95Ms, want.P99Ms = want.percentile(50), want.percentile(95), want.percentile(99)
	if sum.Stats != want {
		t.Fatalf("routes and other do not add up:\n%+v\n%+v", sum.Stats, want)
	}
	if list, other, _ := table.Take(40); len(list) != 0 || other.Requests != 0 {
		t.Fatalf("a second Take counted again: %d routes", len(list))
	}
	// A full table forgets what nobody asked for in an hour, and learns new routes.
	for i := 0; i < routeIdleTakes+1; i++ {
		table.Take(40)
	}
	see(table, routeMinPlace, "GET", "/api/payroll/bureau/summary", 200)
	if got := routesOf(table); got["GET /api/payroll/{id}/summary"] != routeMinPlace {
		t.Fatalf("the full table did not make room: %d places, %v", table.nodes, got)
	}
}

func TestRouteMethodsAreAFixedList(t *testing.T) {
	table := NewRouteTable()
	for _, m := range []string{"GET", "POST", "PROPFIND", "smith", ""} {
		see(table, 30, m, "/api", 200)
	}
	got := routesOf(table)
	if len(got) != 4 || got["OTHER /api"] != 60 || got["ANY /api"] != 30 {
		t.Fatalf("got %v", got)
	}
}

func TestRouteObserveAllocatesNothingOnceLearnt(t *testing.T) {
	table := NewRouteTable()
	get, path := []byte("GET"), []byte("/api/Employees/12345/PaySlips")
	see(table, 30, "GET", string(path), 200)
	if n := testing.AllocsPerRun(100, func() { table.observe(get, path, true, 200, 5, true) }); n != 0 {
		t.Fatalf("%v allocations a row", n)
	}
}

var routeShape = regexp.MustCompile(`^/([a-z0-9._-]+|\{app\}|\{file\}|)(/([a-z0-9._-]+|\{id\}|\{file\}|\{more\}))*$`)

// FuzzRouteTemplate holds the promise of the file header for any path: every part of a route is a placeholder, a version, or made
// only of listed words, whatever the path holds and however often it is asked for; and the reader's check changes nothing in it.
func FuzzRouteTemplate(f *testing.F) {
	for _, s := range []string{"/api/employees/42", "/a//b/../c", "/api/John.Smith/x.aspx", "/%2e%2e/\xff", "/v2/{id}/{file}", "/API/getPayRuns;x=1?y#z", "/x.js/y.js", "/-/_/.", "/.aspx/..svc", "",
		"/api/payroll/GetSummary/v3", "/MayGroup/api", "/api/v1/v2/v3"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, path []byte) {
		table := NewRouteTable()
		for i := 0; i < routeMinPlace; i++ {
			table.observe([]byte("GET"), path, true, 200, 1, true)
		}
		list, other, _ := table.Take(10)
		if len(list) != 1 || list[0].Requests != routeMinPlace || other.Requests != 0 {
			t.Fatalf("%q: %d routes, %d other", path, len(list), other.Requests)
		}
		route := list[0].Route
		if !routeShape.MatchString(route) || len(route) > (routeMaxDepth+1)*(routeMaxText+1) {
			t.Fatalf("%q gives %q", path, route)
		}
		if got := ShownRoute(route, nil); got != route {
			t.Fatalf("%q gives %q, which the reader shows as %q", path, route, got)
		}
		if route == "/" {
			return
		}
		for i, part := range strings.Split(route[1:], "/") {
			switch part {
			case routeHidden, routeFile, routeDeeper, routeApp:
				continue
			}
			if !onlyListedWords(part, i) {
				t.Fatalf("%q shows %q", path, part)
			}
		}
	})
}

// onlyListedWords is an independent check: the part can be cut into listed words, with separators, a page extension or as a version.
func onlyListedWords(part string, depth int) bool {
	if regexp.MustCompile(`^v[0-9]{1,2}$`).MatchString(part) {
		return depth <= 2
	}
	if i := strings.LastIndexByte(part, '.'); i > 0 && routeExtensions[part[i+1:]] == extHandler {
		part = part[:i]
	}
	if depth == 0 {
		return routeRoots[part]
	}
	for _, run := range strings.FieldsFunc(part, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
		ok := make([]bool, len(run)+1)
		ok[0] = true
		for i := range run {
			for j := i + 1; ok[i] && j <= len(run); j++ {
				ok[j] = ok[j] || routeWords[run[i:j]]
			}
		}
		if !ok[len(run)] {
			return false
		}
	}
	return true
}

// BenchmarkRouteObserve is the cost of one row, without and with a full list of named templates that the path does not match.
func BenchmarkRouteObserve(b *testing.B) {
	paths := [][]byte{[]byte("/api/employees/12345/payslips"), []byte("/api/payroll/GetPayrollSummary"), []byte("/Clients/Acme/api/reports/monthly"), []byte("/scripts/app.min.js")}
	for _, named := range []int{0, RouteMaxTemplates} {
		var templates []string
		for i := 0; i < named; i++ {
			templates = append(templates, fmt.Sprintf("/api/product%d/{id}/lines", i))
		}
		b.Run(fmt.Sprintf("named=%d", named), func(b *testing.B) {
			table := NewRouteTable(templates...)
			get := []byte("GET")
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				table.observe(get, paths[i%len(paths)], true, 200, 5, true)
			}
		})
	}
}
