package iislog

import (
	"fmt"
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
	see(t, routeMinSeen, "GET", path, 200)
	list, _, _ := t.Take(10)
	return list[0].Route
}

func TestRouteTemplate(t *testing.T) {
	for path, want := range map[string]string{ //nolint:gosec // a table of made-up paths, no credential
		"/":                                                "/",
		"//":                                               "/",
		"/api/employees":                                   "/api/employees",
		"/API/Employees/":                                  "/api/employees",
		"/api/v2/PayRun/GetPayRunSummary":                  "/api/v2/payrun/getpayrunsummary",
		"/api/employees/12345/payslips":                    "/api/employees/{id}/payslips",
		"/api/employees/smith/payslips":                    "/api/employees/{id}/payslips",
		"/api/employees/John.Smith":                        "/api/employees/{id}",
		"/api/employees/jo%20smith":                        "/api/employees/{id}",
		"/api/employees/jo@example.com":                    "/api/employees/{id}",
		"/api/employees/search;jsessionid=abcd":            "/api/employees/{id}",
		"/api/employees?name=smith":                        "/api/employees",
		"/api/employees/search?name=smith/x":               "/api/employees/search",
		"/reset/3f2504e0-4f89-11d3-9a0c-0305e82c3301":      "/reset/{id}",
		"/reset/dGhpc2lzYXRva2Vu":                          "/reset/{id}",
		"/Account/Login.aspx":                              "/account/login.aspx",
		"/Smith/Login.aspx/Get":                            "/{id}/login.aspx/get",
		"/scripts/jquery-3.7.1.min.js":                     "/scripts/{file}",
		"/documents/payslip-john-smith.pdf":                "/documents/{file}",
		"/v1/v12/v123":                                     "/v1/v12/{id}",
		"/api/Bill":                                        "/api/{id}",
		"/api/BillList":                                    "/api/billlist",
		"/api/MayGrant":                                    "/api/{id}",
		"/api/APIKeys":                                     "/api/apikeys",
		"/a/b/c/d/e/f/g/h/i/j":                             "/{id}/{id}/{id}/{id}/{id}/{id}/{id}/{id}/{more}",
		"/{file}/{id}":                                     "/{id}/{id}",
		"/api/" + strings.Repeat("list", 13):               "/api/{id}",
		"/api/List-List-List-List-List-List-List":          "/api/{id}",
		"/caf\xc3\xa9/\x00\xff":                            "/{id}/{id}",
		"/api/" + strings.Repeat("x", 5000) + "/employees": "/api/{id}/employees",
	} {
		if got := templateOf(path); got != want {
			t.Errorf("%.60q gives %q, want %q", path, got, want)
		}
	}
}

// commonNames are given names, surnames and places in use in the UK, Ireland, India, the Gulf and the US, with the ones that are also
// English words first. A name asked for all day must never be shown.
const commonNames = `
page bill mark grant price field post case may june april august march rose hope grace joy faith art chase drew frank pat sue rich dean king young long
short white black brown green gray grey stone banks bush wood woods day summer autumn dawn eve penny ray rob will jack best sharp power cook baker carter
hunter mason parker reader major miles victor guy max main church hall house law lane park street west north east south booker branch holiday little
newman freeman goodwin underhill whitehead gross self bond bird fox wolf lamb pike rice berry cherry olive ivy violet lily daisy iris ruby pearl jade amber
crystal gold silver steel english french ireland england scott welch dale glen heath marsh forest rivers brook ford bridge gates temple abbey bishop pope
abbott prior monk knight noble earl duke prince queen marshall sergeant constable butler steward page porter potter miller weaver taylor tailor fuller tyler
smith jones williams johnson davies patel khan singh ali ahmed hussain hassan mohammed muhammad kumar sharma gupta shah begum akhtar murphy kelly byrne ryan
sullivan walsh john david michael james robert mary patricia jennifer linda elizabeth barbara susan jessica sarah karen lisa nancy betty margaret sandra
ashley emily donna michelle carol amanda melissa deborah stephanie rebecca laura helen sharon cynthia kathleen amy angela shirley anna brenda pamela emma
nicole samantha katherine christine debra rachel carolyn janet maria heather diane julie joyce victoria kelly christina joan evelyn lauren judith olivia
martha cheryl megan andrea ann alice jean doris jacqueline kathryn hannah julia theresa sara janice denise marilyn danielle beverly charles joseph thomas
daniel matthew anthony donald steven paul andrew joshua kenneth kevin brian george timothy ronald edward jason jeffrey jacob gary nicholas eric jonathan
stephen larry justin brandon benjamin samuel gregory alexander patrick dennis jerry aaron jose adam nathan henry zachary douglas peter kyle noah ethan
jeremy christian walter keith austin roger terry sean gerald carl harold dylan arthur lawrence jordan jesse bryan bruce gabriel joe logan alan juan albert
willie elijah wayne randy vincent mason roy ralph bobby russell bradley philip eugene clark lewis lee walker allen wright torres nguyen hill flores adams
nelson roberts gomez phillips evans turner diaz edwards collins reyes stewart morris morales cooper morgan peterson bailey reed howard ramos cox ward
richardson watson chavez bennett mendoza ruiz hughes alvarez castillo sanders myers ross foster jimenez powell jenkins perry barnes fisher henderson
coleman simmons patterson reynolds hamilton graham wallace woods cole owens gibson mcdonald cruz ortiz ng wong chan cheung lam leung ho ping to on my by an
lin wu xu sun ma zhu hu guo he luo yu lu bo jin wei min ming omar fatima aisha yusuf ibrahim noor zainab rashid saeed nasser anil sunil raj ravi priya
london dubai leeds bath reading york derby lincoln chester lancaster kent essex rugby deal
`

// TestRouteWordsHoldNoNames keeps the word list free of names: a word that is one can only appear inside a longer, known segment.
func TestRouteWordsHoldNoNames(t *testing.T) {
	names := strings.Fields(commonNames)
	for _, n := range names {
		if routeWords[n] == wordAlone {
			t.Errorf("%q is a name and may be a whole segment", n)
		}
	}
	for i, n := range names {
		title := strings.ToUpper(n[:1]) + n[1:]
		other := names[(i*7+3)%len(names)]
		for _, s := range []string{n, title, title + strings.ToUpper(other[:1]) + other[1:], n + "-" + other, n + "." + other, n + "_" + other} {
			if got := templateOf("/api/employees/" + s); got != "/api/employees/{id}" {
				t.Errorf("%q is shown as %q", s, got)
			}
		}
	}
	for w := range routeWords {
		if len(w) > routeMaxWord {
			t.Errorf("%q is longer than routeMaxWord", w)
		}
	}
}

func TestRouteWordNeedsManySuccessfulRequests(t *testing.T) {
	table := NewRouteTable()
	see(table, routeMinSeen-1, "GET", "/employees", 200)
	see(table, 500, "GET", "/employees", 404)
	see(table, 500, "GET", "/reports", 404) // never answered: never learnt
	see(table, 500, "GET", "/reports", 302)
	got := routesOf(table)
	if len(got) != 1 || got["GET /{id}"] != 1519 {
		t.Fatalf("a word was shown too early: %v", got)
	}
	see(table, 1, "GET", "/employees", 500)
	if got := routesOf(table); got["GET /employees"] != 1 {
		t.Fatalf("a word seen often enough is not shown: %v", got)
	}
}

func TestRoutePlaceWithManyNamesHidesItsWords(t *testing.T) {
	table := NewRouteTable()
	see(table, 300, "GET", "/employees", 200)
	see(table, 30, "GET", "/employees/active", 200)
	if got := routesOf(table); got["GET /employees/active"] != 30 {
		t.Fatalf("got %v", got)
	}
	for i, n := range strings.Fields("ahmed patel khan byrne walsh singh jones davies smith murphy") {
		see(table, 1+i, "GET", "/employees/"+n, 200)
	}
	see(table, 30, "GET", "/employees/active", 200)
	if got := routesOf(table); len(got) != 1 || got["GET /employees/{id}"] != 85 {
		t.Fatalf("a word at a place full of names is shown: %v", got)
	}
}

func TestRouteScannerOnASiteThatAnswersEverythingHidesNothing(t *testing.T) {
	table := NewRouteTable()
	for i := 0; i < 100; i++ {
		see(table, 100, "GET", "/api/employees", 200)
		see(table, 1, "GET", "/xq"+strings.Repeat("z", i%30), 200)
	}
	if got := routesOf(table); got["GET /api/employees"] != 10000 || got["GET /{id}"] != 100 {
		t.Fatalf("got %v", got)
	}
}

func TestRouteTableIsBoundedAndReconciles(t *testing.T) {
	table := NewRouteTable()
	words := strings.Fields(routeWordsAlone)
	var want Stats
	for i := 0; i < 20000; i++ {
		path := fmt.Sprintf("/%s/%s/%d", words[i%97], words[(i*31)%len(words)], i)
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
	see(table, 50, "GET", "/payroll/bureau/payslips", 200)
	if got := routesOf(table); got["GET /payroll/{id}/payslips"] != 50 {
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

var routeShape = regexp.MustCompile(`^/([a-z0-9._-]+|\{id\}|\{file\}|\{more\}|)(/([a-z0-9._-]+|\{id\}|\{file\}|\{more\}))*$`)

// FuzzRouteTemplate holds the promise of the file header for any path: every part of a route is a placeholder, a version, or made
// only of listed words, whatever the path holds and however often it is asked for.
func FuzzRouteTemplate(f *testing.F) {
	for _, s := range []string{"/api/employees/42", "/a//b/../c", "/api/John.Smith/x.aspx", "/%2e%2e/\xff", "/v2/{id}/{file}", "/API/getPayRuns;x=1?y#z", "/x.js/y.js", "/-/_/.", "/.aspx/..svc", ""} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, path []byte) {
		table := NewRouteTable()
		for i := 0; i < routeMinSeen; i++ {
			table.observe([]byte("GET"), path, true, 200, 1, true)
		}
		list, other, _ := table.Take(10)
		if len(list) != 1 || list[0].Requests != routeMinSeen || other.Requests != 0 {
			t.Fatalf("%q: %d routes, %d other", path, len(list), other.Requests)
		}
		route := list[0].Route
		if !routeShape.MatchString(route) || len(route) > (routeMaxDepth+1)*(routeMaxText+1) {
			t.Fatalf("%q gives %q", path, route)
		}
		for _, part := range strings.Split(route[1:], "/") {
			switch part {
			case "", routeHidden, routeFile, routeDeeper:
				continue
			}
			if !onlyListedWords(part) {
				t.Fatalf("%q shows %q", path, part)
			}
		}
	})
}

// onlyListedWords is an independent check: the part can be cut into listed words, with separators, a page extension or as a version.
func onlyListedWords(part string) bool {
	if regexp.MustCompile(`^v[0-9]{1,2}$`).MatchString(part) {
		return true
	}
	if i := strings.LastIndexByte(part, '.'); i > 0 && routeExtensions[part[i+1:]] == extHandler {
		part = part[:i]
	}
	for _, run := range strings.FieldsFunc(part, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
		ok := make([]bool, len(run)+1)
		ok[0] = true
		for i := range run {
			for j := i + 1; ok[i] && j <= len(run); j++ {
				ok[j] = ok[j] || routeWords[run[i:j]] != 0
			}
		}
		if !ok[len(run)] {
			return false
		}
	}
	return true
}
