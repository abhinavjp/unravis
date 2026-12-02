package server

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/sealedfile"
)

// hostsBodyFor builds the document the web app sends when it adds one computer: the existing entries as the
// server listed them, plus the new one (web/src/lib/wizardHosts.svelte.ts saveHost and hostsBody).
func hostsBodyFor(existing []string, added string, tz string) string {
	parts := make([]string, 0, len(existing)+1)
	for _, e := range existing {
		parts = append(parts, e)
	}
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
		if res.Code != http.StatusBadRequest || f.Reason != "invalid-hosts" || !strings.Contains(f.Error, c.want) {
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
		res := request(h, http.MethodPut, "/api/hosts", body, true)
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
