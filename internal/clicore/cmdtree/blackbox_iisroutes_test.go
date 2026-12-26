package cmdtree

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestBlackboxIISRoutesTable(t *testing.T) {
	show := func(data string) string {
		t.Helper()
		var b bytes.Buffer
		if err := blackboxIISRoutesTable(&b, json.RawMessage(data)); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	head := `{"start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z","hostName":"UK-WEB-01","sort":"slow","state":{"label":"Running"},`
	got := show(head + `"recorded":true,"partial":true,"totalRoutes":3,
		"routes":[{"site":"W3SVC2","method":"GET","route":"/api/payslips/{id}","requests":40,"status4xx":2,"status5xx":1,"timed":40,"over1s":4,"over5s":0,"over30s":0,"slowMs":9400,"p50Ms":31,"p95Ms":2047,"p99Ms":2047,"maxMs":2900}],
		"other":[{"site":"W3SVC2","other":true,"requests":7}],
		"sites":[{"site":"W3SVC2","siteName":"Payroll","requests":47,"withoutRoutes":3,"notCounted":1,"noPath":true,"flags":{"reset":1}}]}`)
	for _, want := range []string{"/api/payslips/{id}", "9.4", "2047", "(other)", "2 more routes", "Part of the window", "3 readings counted requests while the split by route was off", "no cs-uri-stem column", "reset 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "(other) ") && strings.Count(line, " -") < 9 {
			t.Errorf("a missing time is not shown as a dash: %q", line)
		}
	}
	if got := show(head + `"recorded":false,"routes":[],"other":[],"sites":[]}`); !strings.Contains(got, "web.iisroutes") || strings.Contains(got, "ROUTE ") {
		t.Errorf("a window with nothing recorded:\n%s", got)
	}
}
