package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/sealedfile"
)

// hostCASRequest deliberately never supplies an implicit precondition.
func hostCASRequest(h http.Handler, body string, tags ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/api/hosts", strings.NewReader(body))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	for _, tag := range tags {
		req.Header.Add("If-Match", tag)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func assertHostETag(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	tag := res.Header().Get("ETag")
	want := fmt.Sprintf(`"%x"`, sha256.Sum256(res.Body.Bytes()))
	if tag != want || len(tag) != 66 {
		t.Errorf("ETag = %q, want fixed-size hash of exact response %q", tag, want)
	}
	return tag
}

func TestHostsCASRefusesTwoTabLostUpdate(t *testing.T) {
	e := newCaseEnv(t, envConfig{})
	a, b := e.get("/api/hosts"), e.get("/api/hosts")
	tag := assertHostETag(t, a)
	if b.Header().Get("ETag") != tag {
		t.Fatal("unchanged snapshots have different tags")
	}
	first := hostCASRequest(e.h, hostsBodyFor([]string{`{"label":"web-a","aliases":["keep.example.test"],"tz":"Europe/London"}`}, "first", "UTC"), tag)
	if first.Code != http.StatusOK {
		t.Fatalf("first save = %d %s", first.Code, first.Body)
	}
	nextTag := assertHostETag(t, first)
	stale := hostCASRequest(e.h, hostsBodyFor([]string{`{"label":"web-a"}`}, "second", ""), tag)
	if stale.Code != http.StatusPreconditionFailed || failureOf(t, stale).Reason != "hosts-stale" {
		t.Fatalf("stale tab = %d %s; must not wipe first", stale.Code, stale.Body)
	}
	after := e.get("/api/hosts")
	if after.Body.String() != first.Body.String() || assertHostETag(t, after) != nextTag || len(e.saved) != 1 {
		t.Fatal("refused save changed the snapshot or reached the saver")
	}
}

func TestHostsCASPreconditionPrecedenceAndNoBypass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tags   []string
		status int
		reason string
	}{
		{"missing", nil, 428, "hosts-precondition-required"},
		{"empty", []string{""}, 428, "hosts-precondition-required"},
		{"wildcard", []string{"*"}, 412, "hosts-stale"},
		{"weak", []string{`W/"tag"`}, 412, "hosts-stale"},
		{"malformed", []string{"tag"}, 412, "hosts-stale"},
		// The same length as a real tag and the same quotes, so a check that only compared lengths would pass it.
		{"right length, wrong bytes", []string{`"` + strings.Repeat("f", 64) + `"`}, 412, "hosts-stale"},
		{"oversized", []string{strings.Repeat("x", 8192)}, 412, "hosts-stale"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCaseEnv(t, envConfig{})
			res := hostCASRequest(e.h, hostsDoc, tc.tags...)
			if res.Code != tc.status || failureOf(t, res).Reason != tc.reason || len(e.saved) != 0 {
				t.Fatalf("precondition = %d %s", res.Code, res.Body)
			}
		})
	}
	e := newCaseEnv(t, envConfig{})
	tag := e.get("/api/hosts").Header().Get("ETag")
	for _, tags := range [][]string{{tag, tag}, {tag + ", " + tag}, {"W/" + tag}, {tag + " "}} {
		if res := hostCASRequest(e.h, hostsDoc, tags...); res.Code != 412 {
			t.Errorf("non-exact tag accepted: %d", res.Code)
		}
	}
	// Validation and read-only errors retain their old precedence, even without a tag.
	if res := hostCASRequest(e.h, `{"version":2,"hosts":[]}`); res.Code != 400 {
		t.Errorf("invalid body precedence = %d", res.Code)
	}
	readonly := newCaseEnv(t, envConfig{noSaver: true})
	if res := hostCASRequest(readonly.h, hostsDoc); res.Code != 503 {
		t.Errorf("readonly precedence = %d", res.Code)
	}
}

func TestHostsCASConcurrentSingleWinner(t *testing.T) {
	e := newCaseEnv(t, envConfig{})
	tag := e.get("/api/hosts").Header().Get("ETag")
	const writers = 16
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, writers)
	var done sync.WaitGroup
	for i := 0; i < writers; i++ {
		done.Add(1)
		go func(i int) {
			defer done.Done()
			<-start
			results <- hostCASRequest(e.h, hostsBodyFor(nil, fmt.Sprintf("tab-%d", i), ""), tag)
		}(i)
	}
	close(start)
	done.Wait()
	close(results)
	wins := 0
	for res := range results {
		switch res.Code {
		case 200:
			wins++
			assertHostETag(t, res)
		case 412:
		default:
			t.Errorf("unexpected CAS result: %d %s", res.Code, res.Body)
		}
	}
	if wins != 1 || len(e.saved) != 1 {
		t.Fatalf("winners = %d, persistence calls = %d", wins, len(e.saved))
	}
}

func TestHostsCASBoundsAndSaveFailure(t *testing.T) {
	e := newCaseEnv(t, envConfig{})
	items := make([]string, hosts.MaxHosts)
	for i := range items {
		items[i] = fmt.Sprintf(`{"label":"host-%03d"}`, i)
	}
	body := `{"version":1,"hosts":[` + strings.Join(items, ",") + `]}`
	tag := e.get("/api/hosts").Header().Get("ETag")
	res := hostCASRequest(e.h, body, tag)
	if res.Code != 200 {
		t.Fatalf("maximum map = %d %s", res.Code, res.Body)
	}
	tag = assertHostETag(t, res)
	if res := hostCASRequest(e.h, hostsBodyFor(items, "one-too-many", ""), tag); res.Code != 400 {
		t.Fatalf("host cap = %d", res.Code)
	}
	failing := newCaseEnv(t, envConfig{saveErr: fmt.Errorf("private disk failure")})
	before := failing.get("/api/hosts")
	res = hostCASRequest(failing.h, body, before.Header().Get("ETag"))
	if res.Code != 500 || failureOf(t, res).Reason != "hosts-not-saved" {
		t.Fatalf("save failure = %d %s", res.Code, res.Body)
	}
	after := failing.get("/api/hosts")
	if before.Body.String() != after.Body.String() || before.Header().Get("ETag") != after.Header().Get("ETag") {
		t.Fatal("save failure changed snapshot")
	}
}

// hostsBodyFor builds the document the web app sends when it adds one computer: the existing entries as the
// server listed them, plus the new one (web/src/lib/wizardHosts.svelte.ts saveHost and hostsBody).
func hostsBodyFor(existing []string, added string, tz string) string {
	parts := make([]string, 0, len(existing)+1)
	parts = append(parts, existing...)
	entry := `{"label":"` + added + `"`
	if tz != "" {
		entry += `,"tz":"` + tz + `"`
	}
	parts = append(parts, entry+`}`)
	return `{"version":1,"hosts":[` + strings.Join(parts, ",") + `]}`
}

// TestPutHostsAcceptsRealComputerNames: the name typed on the Check step card must save, whatever the
// spelling (dashes, dots, digits, upper case) and whatever the list already holds.
func TestPutHostsAcceptsRealComputerNames(t *testing.T) {
	existing := []string{
		`{"label":"web-a","aliases":["web-a.example.test"],"role":"iis","tz":"UTC"}`,
		`{"label":"sandbox"}`,
		`{"label":"SQL-01","tz":"Europe/London","logicalCores":8,"runtime":"iis-10"}`,
	}
	for _, name := range []string{"BG-SRV-UK-01", "bg-srv-uk-02", "srv.example.local", "A1", "7zip-box", "host_1", "UK-01.corp.example"} {
		for _, tz := range []string{"", "Europe/London", "GMT Standard Time"} {
			e := newCaseEnv(t, envConfig{})
			res := e.json(http.MethodPut, "/api/hosts", hostsBodyFor(existing, name, tz))
			if res.Code != http.StatusOK {
				t.Errorf("name %q tz %q: put = %d %s", name, tz, res.Code, res.Body)
				continue
			}
			if len(e.saved) != 1 || !contains(e.saved[0].Labels(), name) {
				t.Errorf("name %q tz %q: not saved: %+v", name, tz, e.saved)
			}
		}
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// TestPutHostsRefusalsSayWhy: a name that really is refused says which rule it broke, so the person can fix it.
func TestPutHostsRefusalsSayWhy(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"space in a name":       {hostsBodyFor(nil, "BG SRV", ""), "characters outside"},
		"starts with a dash":    {hostsBodyFor(nil, "-srv", ""), "characters outside"},
		"same as web-a in case": {hostsBodyFor([]string{`{"label":"web-a"}`}, "WEB-A", ""), "already belongs to another host"},
		"same as an alias":      {hostsBodyFor([]string{`{"label":"web-a","aliases":["BG-SRV-UK-01"]}`}, "bg-srv-uk-01", ""), "already belongs to another host"},
		"bad zone":              {hostsBodyFor(nil, "x", "Not/AZone"), "tz is not a known"},
	}
	for name, c := range cases {
		e := newCaseEnv(t, envConfig{})
		res := e.json(http.MethodPut, "/api/hosts", c.body)
		f := failureOf(t, res)
		wantReason := "invalid-hosts"
		if c.want == "already belongs to another host" {
			wantReason = "host-name-taken" // its own code, so the app can say it plainly
		}
		if res.Code != http.StatusBadRequest || f.Reason != wantReason || !strings.Contains(f.Error, c.want) {
			t.Errorf("%s: %d %s", name, res.Code, res.Body)
		}
	}
}

// TestPutHostsRealSealedFile saves through the same sealed file the app uses (hosts.dat in a data folder),
// one computer after another, the way the Check step does, and reads the file back.
func TestPutHostsRealSealedFile(t *testing.T) {
	protector, err := sealedfile.CurrentUser()
	if err != nil {
		t.Skipf("no sealer on this platform: %v", err)
	}
	path := filepath.Join(t.TempDir(), "hosts.dat")
	sealed, err := hosts.OpenSealed(path, protector)
	if err != nil {
		t.Fatal(err)
	}
	h := New(&fakeRepository{}, testAssets(), testToken, false,
		WithCases(casestore.NewMemory(), sealed.Map(), importer.NewRegistry()),
		WithHostsSaver(sealed.Save))
	put := func(body string) int {
		res := hostCASRequest(h, body, request(h, http.MethodGet, "/api/hosts", "", true).Header().Get("ETag"))
		if res.Code != http.StatusOK {
			t.Logf("put %s -> %d %s", body, res.Code, res.Body)
		}
		return res.Code
	}
	if code := put(`{"version":1,"hosts":[{"label":"sandbox"}]}`); code != http.StatusOK {
		t.Fatalf("first put = %d", code)
	}
	if code := put(`{"version":1,"hosts":[{"label":"sandbox"},{"label":"BG-SRV-UK-01","tz":"Europe/London"}]}`); code != http.StatusOK {
		t.Fatalf("second put = %d", code)
	}
	reopened, err := hosts.OpenSealed(path, protector)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Map().Labels(); len(got) != 2 || !contains(got, "BG-SRV-UK-01") {
		t.Fatalf("saved labels = %v", got)
	}
}

// TestPutHostsMinionIdSavedAsAnAliasOfAnotherHost reproduces the error a person met when pulling a Salt machine
// whose minion id is already listed as another computer's other name: the web app builds the list it would
// send (the saved list plus a blank entry named after the minion id) and the server refuses it. The refusal
// must say which two hosts clash and what to do, without echoing the name.
func TestPutHostsMinionIdSavedAsAnAliasOfAnotherHost(t *testing.T) {
	protector, err := sealedfile.CurrentUser()
	if err != nil {
		t.Skipf("no sealer on this platform: %v", err)
	}
	sealed, err := hosts.OpenSealed(filepath.Join(t.TempDir(), "hosts.dat"), protector)
	if err != nil {
		t.Fatal(err)
	}
	h := New(&fakeRepository{}, testAssets(), testToken, false,
		WithCases(casestore.NewMemory(), sealed.Map(), importer.NewRegistry()),
		WithHostsSaver(sealed.Save))
	put := func(body string) (int, string) {
		res := hostCASRequest(h, body, request(h, http.MethodGet, "/api/hosts", "", true).Header().Get("ETag"))
		return res.Code, res.Body.String()
	}
	if code, body := put(`{"version":1,"hosts":[{"label":"sandbox"},{"label":"UK-01","aliases":["BG-SRV-UK-01"],"tz":"Europe/London"}]}`); code != http.StatusOK {
		t.Fatalf("seed put = %d %s", code, body)
	}
	// What the web app sends after reading the list: every saved entry, then one more named after the minion id.
	code, body := put(`{"version":1,"hosts":[{"label":"sandbox"},{"label":"UK-01","aliases":["BG-SRV-UK-01"],"tz":"Europe/London"},{"label":"bg-srv-uk-01"}]}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "host-name-taken") {
		t.Fatalf("clash = %d %s", code, body)
	}
	for _, want := range []string{"host 3", "host 2", "already belongs to another host", "remove host 3"} {
		if !strings.Contains(body, want) {
			t.Errorf("message lacks %q: %s", want, body)
		}
	}
	if strings.Contains(strings.ToLower(body), "bg-srv-uk-01") {
		t.Errorf("message echoes the name: %s", body)
	}
	if got := sealed.Map().Labels(); len(got) != 2 {
		t.Errorf("a refused save changed the list: %v", got)
	}
}
