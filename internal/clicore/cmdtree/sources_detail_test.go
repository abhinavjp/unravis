package cmdtree

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/clicore"
)

// GAP-12 (BL-951): sources show and sources coverage.

const sourceDetailAnswer = `{"sourceId":"payroll-prod","sections":["stats","coverage","fields","schema"],"stats":{"docs":1234,"newestAt":"2026-12-09T06:00:00Z"},
"coverage":{"start":"2026-12-01T00:00:00Z","end":"2026-12-08T00:00:00Z","total":{"kind":"all","day":"","docs":20,"requestInitiatedAt":{"nonNull":20,"pct":100},"createdOn":{"nonNull":18,"pct":90},"apiTime":{"nonNull":16,"pct":80},"accountId":{"nonNull":2,"pct":10}},"tenantAttribution":"available"},
"coverageRows":[{"kind":"synchronous","day":"2026-12-01","docs":10,"requestInitiatedAt":{"nonNull":10,"pct":100},"createdOn":{"nonNull":9,"pct":90},"apiTime":{"nonNull":8,"pct":80},"accountId":{"nonNull":1,"pct":10}}],
"fieldPaths":[{"path":"Header.\u001b[31mEvil","types":["string"]}],"fieldsSampled":50,"fieldsTruncated":false,
"schemaFields":[{"name":"ApiTime","present":48,"types":["double","int"]}],"schemaSampled":50,
"sectionErrors":[{"section":"coverage","code":"broad_scan_refused","text":"This check reads every record in the window."}],"truncated":false,"note":"n"}`

func sourceDetailOwner(t *testing.T) *owner {
	return newOwner(t, fakeBackend(func(_ context.Context, tool string, _ json.RawMessage) (any, *clicore.Error) {
		var v map[string]any
		_ = json.Unmarshal([]byte(sourceDetailAnswer), &v)
		return v, nil
	}))
}

func TestSourcesShowAndCoverageSendTheToolArguments(t *testing.T) {
	o := sourceDetailOwner(t)
	d := data(t, o.run("sources", "show", "payroll-prod", "--json"))
	if d["sourceId"] != "payroll-prod" {
		t.Errorf("show: %v", d)
	}
	a := lastArgs(o)
	if a["source"] != "payroll-prod" || len(a) != 2 || strings.Join(strs(a["sections"]), ",") != "stats,fields,schema" {
		t.Errorf("show args: %v", a)
	}
	data(t, o.run("sources", "coverage", "payroll-prod", "--start", "2026-12-01T04:00:00+04:00", "--end", "2026-12-08T00:00:00Z", "--json"))
	a = lastArgs(o)
	if a["source"] != "payroll-prod" || a["start"] != "2026-12-01T00:00:00Z" || a["end"] != "2026-12-08T00:00:00Z" || strings.Join(strs(a["sections"]), ",") != "stats,coverage" || len(a) != 4 {
		t.Errorf("coverage args: %v", a)
	}
	// --request gives the whole argument object
	r := runOn(t, o.attacher(), `{"source":"payroll-prod","sections":["fields"]}`, nil, "sources", "show", "--request", "-", "--json")
	if r.code != 0 {
		t.Errorf("request: %+v", r)
	}
	if a := lastArgs(o); strings.Join(strs(a["sections"]), ",") != "fields" {
		t.Errorf("request args: %v", a)
	}
}

func strs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestSourcesDetailArgumentsAreRefusedBeforeTheOwner(t *testing.T) {
	o := sourceDetailOwner(t)
	before := len(o.opsSeen())
	w := []string{"--start", "2026-12-01T00:00:00Z", "--end", "2026-12-08T00:00:00Z"}
	for name, args := range map[string][]string{
		"show no id":          {"sources", "show"},
		"show empty id":       {"sources", "show", ""},
		"show two ids":        {"sources", "show", "a", "b"},
		"show bad id":         {"sources", "show", "../x"},
		"show upper id":       {"sources", "show", "Payroll"},
		"show id and file":    {"sources", "show", "payroll-prod", "--request", "-"},
		"coverage no id":      append([]string{"sources", "coverage"}, w...),
		"coverage no window":  {"sources", "coverage", "payroll-prod"},
		"coverage no end":     {"sources", "coverage", "payroll-prod", "--start", "2026-12-01T00:00:00Z"},
		"coverage no zone":    {"sources", "coverage", "payroll-prod", "--start", "2026-12-01T00:00:00", "--end", "2026-12-08T00:00:00Z"},
		"coverage id+request": {"sources", "coverage", "payroll-prod", "--request", "-"},
	} {
		r := runOn(t, o.attacher(), `{"source":"x"}`, nil, append(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if n := len(o.opsSeen()) - before; n != 0 {
		t.Errorf("%d requests reached the owner, want 0", n)
	}
}

func TestSourcesDetailTablesShowEverySectionAndCleanText(t *testing.T) {
	o := sourceDetailOwner(t)
	r := o.run("sources", "coverage", "payroll-prod", "--start", "2026-12-01T00:00:00Z", "--end", "2026-12-08T00:00:00Z")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Source: payroll-prod", "Documents: 1234", "synchronous", "2026-12-01", "9 (90.0%)", "Tenant attribution: available", "Header.", "ApiTime", "double, int", "Not read:", "broad_scan_refused"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the table has no %q:\n%s", want, r.out)
		}
	}
	if strings.ContainsRune(r.out, 0x1b) {
		t.Errorf("a control character reached the terminal: %q", r.out)
	}
}

func TestSourcesDetailHelpHasWorkedExamplesWithRealFlags(t *testing.T) {
	for _, tc := range []struct {
		cmd  []string
		want []string
	}{
		{[]string{"sources", "show", "--help"}, []string{"unravis sources show payroll-prod", "untrusted"}},
		{[]string{"sources", "coverage", "--help"}, []string{"unravis sources coverage payroll-prod --start 2026-12-01T00:00:00Z --end 2026-12-08T00:00:00Z", "--allow-broad-scans", "31 days"}},
	} {
		r := sourceDetailOwner(t).run(tc.cmd...)
		if r.code != 0 {
			t.Errorf("%v: %+v", tc.cmd, r)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(r.out, w) {
				t.Errorf("%v: help has no %q", tc.cmd, w)
			}
		}
	}
}
