package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// GAP-12 (BL-951): audit_get_source_coverage against a fake dashboard that counts every request. The real handler is run in
// internal/clisrv/source_coverage_test.go.

type scFake struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	hits    []string
	status  map[string]int // section suffix -> status it answers
	hostile string         // planted in every name the audited database writes
	many    int            // field paths and schema fields to answer
	broad   bool           // coverage answers the broad-scan 409
	block   chan struct{}
	enter   chan struct{}
}

func newScFake(t *testing.T) *scFake {
	f := &scFake{t: t, status: map[string]int{}, many: 3}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *scFake) bridge(opts ...Option) *Bridge {
	b := newBridge(fixed(f.srv.URL), f.srv.Client(), opts...)
	b.sc = &csLimit{}
	return b
}

func (f *scFake) hitList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.hits...)
}

func (f *scFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits = append(f.hits, r.Method+" "+r.URL.RequestURI())
	block, enter := f.block, f.enter
	if block != nil {
		f.block = nil
	}
	f.mu.Unlock()
	if block != nil {
		close(enter)
		<-block
	}
	suffix := r.URL.Path[strings.LastIndex(r.URL.Path, "/"):]
	if st := f.status[suffix]; st != 0 {
		w.WriteHeader(st)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "PLANTED-ERROR-TEXT /var/secret", "code": "other"})
		return
	}
	var out any
	switch suffix {
	case "/stats":
		out = map[string]any{"sourceId": "payroll-prod", "docs": 1234, "newestAt": "2026-12-09T10:00:00+04:00", "planted": "PLANTED-EXTRA"}
	case "/coverage":
		if f.broad {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "PLANTED-ERROR-TEXT", "code": "broad_scan_refused"})
			return
		}
		cov := func(n int64, p float64) map[string]any { return map[string]any{"nonNull": n, "pct": p} }
		row := map[string]any{"kind": "synchronous", "day": "2026-12-01", "docs": 10, "requestInitiatedAt": cov(10, 100), "createdOn": cov(9, 90), "apiTime": cov(8, 80), "accountId": cov(1, 10)}
		out = map[string]any{"sourceId": "payroll-prod", "rows": []any{row}, "total": row, "tenantAttribution": f.hostile + "available", "provenance": []any{}, "planted": "PLANTED-EXTRA"}
	case "/fields":
		paths := make([]any, 0, f.many)
		for i := 0; i < f.many; i++ {
			paths = append(paths, map[string]any{"path": f.hostile + "Header.Field" + string(rune('a'+i%26)) + strings.Repeat("x", i/26), "types": []string{"string", f.hostile + "int"}, "value": "PLANTED-VALUE"})
		}
		out = map[string]any{"sampled": 50, "paths": paths, "truncated": false}
	case "/schema":
		fs := make([]any, 0, f.many)
		for i := 0; i < f.many; i++ {
			fs = append(fs, map[string]any{"name": f.hostile + "Name" + string(rune('a'+i%26)) + strings.Repeat("y", i/26), "present": 40, "types": []string{"string"}})
		}
		out = map[string]any{"sampled": 50, "fields": fs}
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func scCall(t *testing.T, b *Bridge, args string) (map[string]any, error) {
	t.Helper()
	got, err := b.call(context.Background(), "audit_get_source_coverage", json.RawMessage(args))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(got)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out, nil
}

func TestSourceCoverageDefaultReadsStatsFieldsSchema(t *testing.T) {
	f := newScFake(t)
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.hitList(), ","); got != "GET /api/sources/payroll-prod/stats,GET /api/sources/payroll-prod/fields,GET /api/sources/payroll-prod/schema" {
		t.Errorf("requests: %s", got)
	}
	stats := out["stats"].(map[string]any)
	if stats["docs"] != float64(1234) || stats["newestAt"] != "2026-12-09T06:00:00Z" {
		t.Errorf("stats: %v", stats)
	}
	if out["coverage"] != nil || len(out["coverageRows"].([]any)) != 0 {
		t.Errorf("coverage came back with no window: %v", out)
	}
	if len(out["fieldPaths"].([]any)) != 3 || len(out["schemaFields"].([]any)) != 3 || out["fieldsSampled"] != float64(50) || out["schemaSampled"] != float64(50) {
		t.Errorf("fields or schema: %v", out)
	}
	if len(out["sectionErrors"].([]any)) != 0 || out["truncated"] != false {
		t.Errorf("errors or truncation: %v", out)
	}
	for _, planted := range []string{"PLANTED-EXTRA", "PLANTED-VALUE"} {
		if strings.Contains(scJSON(t, out), planted) {
			t.Errorf("%s reached the answer", planted)
		}
	}
}

func TestSourceCoverageWindowReadsCoverage(t *testing.T) {
	f := newScFake(t)
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod","start":"2026-12-01T04:00:00+04:00","end":"2026-12-08T00:00:00Z","sections":["stats","coverage"]}`)
	if err != nil {
		t.Fatal(err)
	}
	hits := f.hitList()
	if len(hits) != 2 || hits[1] != "GET /api/sources/payroll-prod/coverage?end=2026-12-08T00%3A00%3A00Z&start=2026-12-01T00%3A00%3A00Z" {
		t.Errorf("requests: %v", hits)
	}
	cov := out["coverage"].(map[string]any)
	total := cov["total"].(map[string]any)
	if cov["start"] != "2026-12-01T00:00:00Z" || total["docs"] != float64(10) || total["accountId"].(map[string]any)["pct"] != float64(10) {
		t.Errorf("coverage: %v", cov)
	}
	rows := out["coverageRows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["kind"] != "synchronous" {
		t.Errorf("rows: %v", rows)
	}
	if got := out["sections"].([]any); len(got) != 2 {
		t.Errorf("sections: %v", got)
	}
	// With a window and no sections, coverage is read too.
	f2 := newScFake(t)
	if _, err := scCall(t, f2.bridge(), `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2026-12-02T00:00:00Z"}`); err != nil || len(f2.hitList()) != 4 {
		t.Errorf("default with a window: %v %v", err, f2.hitList())
	}
}

func TestSourceCoverageRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newScFake(t)
	b := f.bridge()
	w := `"start":"2026-12-01T00:00:00Z","end":"2026-12-08T00:00:00Z"`
	for name, args := range map[string]string{
		"no source":           `{}`,
		"slash":               `{"source":"a/b"}`,
		"dots":                `{"source":"../x"}`,
		"percent":             `{"source":"a%2fb"}`,
		"upper":               `{"source":"Payroll"}`,
		"too long":            `{"source":"` + strings.Repeat("a", 65) + `"}`,
		"unknown field":       `{"source":"payroll-prod","path":"/api/x"}`,
		"coverage no window":  `{"source":"payroll-prod","sections":["coverage"]}`,
		"window no coverage":  `{"source":"payroll-prod","sections":["stats"],` + w + `}`,
		"only start":          `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","sections":["coverage"]}`,
		"no zone":             `{"source":"payroll-prod","start":"2026-12-01T00:00:00","end":"2026-12-02T00:00:00Z"}`,
		"end before start":    `{"source":"payroll-prod","start":"2026-12-02T00:00:00Z","end":"2026-12-01T00:00:00Z"}`,
		"32 days":             `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2027-01-02T00:00:01Z"}`,
		"unknown section":     `{"source":"payroll-prod","sections":["records"]}`,
		"not an object":       `[1]`,
		"trailing":            `{"source":"payroll-prod"} {}`,
		"source not a string": `{"source":5}`,
	} {
		if _, err := scCall(t, b, args); err == nil {
			t.Errorf("%s: accepted", name)
		} else if Code(err) != CodeInvalidArguments {
			t.Errorf("%s: code %s", name, Code(err))
		}
	}
	// 31 days exactly is allowed.
	if _, err := scCall(t, b, `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2027-01-01T00:00:00Z"}`); err != nil {
		t.Errorf("31 days refused: %v", err)
	}
	for _, h := range f.hitList() {
		if !strings.HasPrefix(h, "GET /api/sources/payroll-prod/") {
			t.Errorf("a refused call reached the dashboard: %s", h)
		}
	}
}

func TestSourceCoverageBroadScanRefusalKeepsTheOtherSections(t *testing.T) {
	f := newScFake(t)
	f.broad = true
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2026-12-02T00:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	errs := out["sectionErrors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("section errors: %v", errs)
	}
	e := errs[0].(map[string]any)
	if e["section"] != "coverage" || e["code"] != "broad_scan_refused" || !strings.Contains(e["text"].(string), "--allow-broad-scans") {
		t.Errorf("error: %v", e)
	}
	if out["coverage"] != nil || out["stats"] == nil || len(out["fieldPaths"].([]any)) == 0 {
		t.Errorf("the other sections were lost: %v", out)
	}
	if strings.Contains(scJSON(t, out), "PLANTED-ERROR-TEXT") {
		t.Error("upstream error text reached the answer")
	}
}

func TestSourceCoverageFailuresAreFixedAndNeverEchoUpstreamText(t *testing.T) {
	for status, code := range map[int]string{404: CodeNotFound, 423: CodeLocked, 429: CodeBusy, 504: CodeDeadlineExceeded, 401: CodeBackendUnavailable} {
		f := newScFake(t)
		f.status["/stats"] = status
		_, err := scCall(t, f.bridge(), `{"source":"payroll-prod"}`)
		if err == nil || Code(err) != code {
			t.Errorf("status %d: %v (code %s)", status, err, Code(err))
			continue
		}
		if strings.Contains(err.Error(), "PLANTED") || strings.Contains(err.Error(), "/var/secret") {
			t.Errorf("status %d echoes upstream text: %v", status, err)
		}
	}
	// A repository that cannot sample fields or schema is a section error, not a failed call.
	f := newScFake(t)
	f.status["/fields"], f.status["/schema"] = 503, 503
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod"}`)
	if err != nil {
		t.Fatal(err)
	}
	errs := out["sectionErrors"].([]any)
	if len(errs) != 2 || out["stats"] == nil || strings.Contains(scJSON(t, out), "PLANTED") {
		t.Errorf("answer: %v", out)
	}
}

func TestSourceCoverageListsAreCappedAndCleaned(t *testing.T) {
	f := newScFake(t)
	f.many = 250
	f.hostile = "\u202e\x1b[31m"
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod","sections":["fields","schema"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out["fieldPaths"].([]any)) != scMaxFields || len(out["schemaFields"].([]any)) != scMaxFields || out["truncated"] != true {
		t.Errorf("caps: %d %d %v", len(out["fieldPaths"].([]any)), len(out["schemaFields"].([]any)), out["truncated"])
	}
	raw := scJSON(t, out)
	if strings.ContainsAny(raw, "\u202e") || strings.Contains(raw, `\u001b`) {
		t.Errorf("control or bidi characters reached the answer")
	}
	// The answer stays inside the frame budget even when every list is full.
	if len(raw)*2 > FrameBudget {
		t.Errorf("a full answer is %d bytes, twice that is over the frame budget %d", len(raw), FrameBudget)
	}
}

func TestSourceCoverageHostileTextIsAtUntrustedPathsOnly(t *testing.T) {
	f := newScFake(t)
	f.hostile = "CNRY-HOSTILE-"
	out, err := scCall(t, f.bridge(), `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2026-12-02T00:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	res, werr := encodeResult("audit_get_source_coverage", out)
	if werr != nil {
		t.Fatal(werr)
	}
	var env map[string]any
	if err := json.Unmarshal(res, &env); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, p := range env["untrusted"].(map[string]any)["paths"].([]any) {
		paths[p.(string)] = true
	}
	for _, want := range []string{"coverage.tenantAttribution", "fieldPaths[].path", "fieldPaths[].types[]", "schemaFields[].name", "sectionErrors[].text"} {
		if !paths[want] {
			t.Errorf("%s is not an untrusted path of the answer", want)
		}
	}
	seen := 0
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case string:
			if strings.Contains(x, "CNRY-HOSTILE-") {
				seen++
				if !paths[path] {
					t.Errorf("hostile text at %s, which is not an untrusted path", path)
				}
			}
		case map[string]any:
			for k, c := range x {
				if k == "untrusted" {
					continue
				}
				walk(strings.TrimPrefix(path+"."+k, "."), c)
			}
		case []any:
			for _, c := range x {
				walk(path+"[]", c)
			}
		}
	}
	walk("", env)
	if seen < 4 {
		t.Errorf("only %d planted values reached the answer", seen)
	}
}

func TestSourceCoverageIsRefusedOnAScopedBridgeBeforeAnyRequest(t *testing.T) {
	f := newScFake(t)
	b := f.bridge(WithSources([]string{"payroll-prod"}))
	for _, args := range []string{`{"source":"payroll-prod"}`, `{"source":"other"}`, `{}`, `[`} {
		_, err := scCall(t, b, args)
		if err == nil || Code(err) != CodeInvalidArguments || err.Error() != scScopeRefused {
			t.Errorf("%s: %v", args, err)
		}
		var ce *CodedError
		if e, ok := err.(*CodedError); ok {
			ce = e
		}
		if ce == nil || ce.Wire != WirePermissionRequired {
			t.Errorf("%s: wire code %v", args, ce)
		}
	}
	if n := len(f.hitList()); n != 0 {
		t.Errorf("the dashboard received %d requests", n)
	}
}

func TestSourceCoverageOneCallAtATimeAndThirtyAMinute(t *testing.T) {
	f := newScFake(t)
	release := make(chan struct{})
	f.block, f.enter = release, make(chan struct{})
	b := f.bridge()
	done := make(chan error, 1)
	go func() { _, err := scCall(t, b, `{"source":"payroll-prod"}`); done <- err }()
	<-f.enter
	if _, err := scCall(t, b, `{"source":"payroll-prod"}`); err == nil || Code(err) != CodeBusy {
		t.Errorf("a second call while one runs: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for i := 1; i < scCallsPerMin; i++ {
		if _, err := scCall(t, b, `{"source":"payroll-prod","sections":["stats"]}`); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	if _, err := scCall(t, b, `{"source":"payroll-prod","sections":["stats"]}`); err == nil || Code(err) != CodeBusy {
		t.Errorf("the 31st call in a minute: %v", err)
	}
}

func TestSourceCoveragePathsAreTheFourRoutes(t *testing.T) {
	for section, want := range map[string]string{"stats": "/api/sources/s-1/stats", "fields": "/api/sources/s-1/fields", "schema": "/api/sources/s-1/schema"} {
		if got, err := scPath(section, "s-1", time.Time{}, time.Time{}); err != nil || got != want {
			t.Errorf("%s: %q %v", section, got, err)
		}
	}
	if _, err := scPath("payload", "s-1", time.Time{}, time.Time{}); err == nil {
		t.Error("an operation outside the table was built")
	}
	if _, err := scPath("stats", "s/1", time.Time{}, time.Time{}); err == nil {
		t.Error("a slash in the id was built")
	}
}

func scJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
