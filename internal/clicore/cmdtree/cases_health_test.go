package cmdtree

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"api-audit-explorer/internal/locator"
)

// GAP-33 (BL-1063): `cases health|verify` check the case id before any call, and the tables say what the answer says (the real route runs in
// internal/clisrv/cases_health_test.go).

func TestCasesHealthLocalChecksBeforeAnyCall(t *testing.T) {
	o := newOwner(t, nil)
	_ = os.Remove(locator.FilePath(o.runDir, false))
	for name, args := range map[string][]string{
		"no id":         {"cases", "health"},
		"bad id":        {"cases", "verify", "nope"},
		"flag not here": {"cases", "health", "abcdefghijklmnopqrstuvwxyz", "--from", "2026-12-01T06:00:00Z"},
	} {
		r := o.run(append(args, "--json")...)
		if r.code != 2 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestCasesHealthAndVerifyTables(t *testing.T) {
	var b bytes.Buffer
	runs := `{"runs":[{"at":"2026-12-02T10:00:00Z","kind":"sql","label":"Prod SQL","overall":"warn","findings":[{"title":"Memory","status":"warn","summary":"Page life is low."}]}],"truncated":true}`
	if err := casesHealthTable(&b, []byte(runs)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Prod SQL", "overall: warn", "Page life is low.", "was cut"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("health table lacks %q:\n%s", want, b.String())
		}
	}
	b.Reset()
	if err := casesHealthTable(&b, []byte(`{"runs":[]}`)); err != nil || !strings.Contains(b.String(), "not the same as healthy") {
		t.Errorf("empty health table: %v %q", err, b.String())
	}
	b.Reset()
	if err := casesVerifyTable(&b, []byte(`{"verify":{"state":"failed","phase":"checking","percent":40,"reason":"The copy did not match.","verified":false}}`)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"failed", "checking", "40", "no", "The copy did not match."} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("verify table lacks %q:\n%s", want, b.String())
		}
	}
}
