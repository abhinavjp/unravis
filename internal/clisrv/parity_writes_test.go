package clisrv

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/importer/all"
	"api-audit-explorer/internal/ledger"
	dashboard "api-audit-explorer/internal/server"
)

func parityHandler(t *testing.T, log CaseAudit) http.Handler {
	t.Helper()
	store, err := sqlite.New(sqlite.Options{Root: t.TempDir(), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	hm, err := hosts.Load(strings.NewReader(`{"version":1,"hosts":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	shared, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, hm, all.Registry()), dashboard.WithLedger(shared))
	return Handler(Deps{Backend: echo(), Internal: NewInternalGET(dash, caseToken), InternalCase: NewInternalCase(dash, caseToken), CaseAudit: log,
		Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
}

// Environments, checklist and both ledgers on the real dashboard handler: a dry run changes nothing and writes no line; a write has two
// lines that hold ids only; a set keeps what it was not given.
// TestBL1069BL1071WritesOverTheRealDashboardHandler proves BL-1069 and BL-1071 over the real routes.
func TestBL1069BL1071WritesOverTheRealDashboardHandler(t *testing.T) {
	log := &memAudit{}
	h := parityHandler(t, log)
	id := op(t, h, "cases.create", `{"title":"Parity","apply":true}`).Data["id"].(string)
	log.lines = nil
	arg := `{"id":"` + id + `"`

	// write runs a dry run and then the write, and returns the applied answer.
	write := func(name, args string) reply {
		t.Helper()
		before := len(log.lines)
		if r := op(t, h, name, args+"}"); !r.OK || r.Data["applied"] != false || len(log.lines) != before {
			t.Fatalf("dry %s: %s", name, r.Raw)
		}
		r := op(t, h, name, args+`,"apply":true}`)
		if !r.OK || r.Data["applied"] != true || len(log.lines) != before+2 {
			t.Fatalf("%s: %s (%d lines)", name, r.Raw, len(log.lines)-before)
		}
		return r
	}
	entries := func(name, args string) []any {
		t.Helper()
		r := op(t, h, name, args)
		if !r.OK {
			t.Fatalf("%s: %s", name, r.Raw)
		}
		list, _ := r.Data["entries"].([]any)
		return list
	}

	write("cases.environments.set", arg+`,"environments":["production-zzz"]`)
	if r := op(t, h, "cases.environments.get", arg+`}`); !r.OK || !strings.Contains(r.Raw, "production-zzz") {
		t.Fatalf("environments: %s", r.Raw)
	}

	item := write("cases.checklist.add", arg+`,"list":"todo","text":"Check the pool zzz"`).Data["itemId"].(string)
	write("cases.checklist.set", arg+`,"item":"`+item+`","list":"learned"`)
	got := entries("cases.checklist.list", arg+`}`)
	if len(got) != 1 || got[0].(map[string]any)["itemId"] != item || got[0].(map[string]any)["list"] != "learned" || got[0].(map[string]any)["text"] != "Check the pool zzz" {
		t.Fatalf("checklist: %v", got)
	}
	write("cases.checklist.remove", arg+`,"item":"`+item+`"`)
	if got := entries("cases.checklist.list", arg+`}`); len(got) != 0 {
		t.Fatalf("after remove: %v", got)
	}

	// The case's own ledger, then the shared one.
	for _, c := range []struct{ prefix, caseID string }{{arg + ",", id}, {"{", ""}} {
		entry := write("ledger.add", c.prefix+`"text":"Pool exhaustion zzz"`).Data["itemId"].(string)
		write("ledger.set", c.prefix+`"item":"`+entry+`","notes":"seen twice zzz"`)
		write("ledger.set", c.prefix+`"item":"`+entry+`","state":"contradicted"`)
		// The shared list is read by ledger.list (an MCP tool, faked here), so its effect is checked by the dry run finding the entry.
		if c.caseID != "" {
			if raw := op(t, h, "cases.theories.list", arg+`}`).Raw; !strings.Contains(raw, entry) || !strings.Contains(raw, "seen twice zzz") || !strings.Contains(raw, "contradicted") || !strings.Contains(raw, "Pool exhaustion zzz") {
				t.Fatalf("theories: %s", raw)
			}
		}
		write("ledger.remove", c.prefix+`"item":"`+entry+`"`)
		if r := op(t, h, "ledger.remove", c.prefix+`"item":"`+entry+`","apply":true}`); r.OK {
			t.Fatalf("second remove: %s", r.Raw)
		}
	}

	for _, l := range log.lines {
		if l.Actor != "cli" || strings.Contains(l.Path+l.Reason+l.Verb, "zzz") {
			t.Errorf("audit line: %+v", l)
		}
	}

	// Without the log nothing is changed.
	log.fail = true
	if r := op(t, h, "cases.environments.set", arg+`,"environments":[],"apply":true}`); r.OK {
		t.Errorf("a write without an audit line: %s", r.Raw)
	}
	if r := op(t, h, "cases.environments.get", arg+`}`); !strings.Contains(r.Raw, "production-zzz") {
		t.Errorf("changed without a log: %s", r.Raw)
	}
}

// TestBL1069SamplerAndRefusals proves BL-1069 over the real routes.
func TestBL1069SamplerAndRefusals(t *testing.T) {
	log := &memAudit{}
	h := parityHandler(t, log)
	id := op(t, h, "cases.create", `{"title":"Sampler","apply":true}`).Data["id"].(string)
	log.lines = nil
	arg := `{"id":"` + id + `"`
	if r := op(t, h, "cases.sampler.get", arg+`}`); !r.OK || !strings.Contains(r.Raw, `"idle"`) {
		t.Fatalf("get: %s", r.Raw)
	}
	if r := op(t, h, "cases.sampler.set", arg+`,"interval":15}`); !r.OK || r.Data["applied"] != false || r.Data["notice"] == "" || len(log.lines) != 0 {
		t.Fatalf("dry set: %s", r.Raw)
	}
	for name, args := range map[string]string{
		"cases.sampler.set":      arg + `,"interval":7,"apply":true}`,
		"cases.sampler.get":      arg + `,"apply":true}`,
		"cases.environments.set": arg + `,"apply":true}`,
		"cases.checklist.add":    arg + `,"list":"nope","text":"x","apply":true}`,
		"ledger.set":             `{"item":"nope","apply":true}`,
		"ledger.add":             `{"text":"  ","apply":true}`,
		"ledger.remove":          `{"item":"0123456789ab","text":"x","apply":true}`,
	} {
		if r := op(t, h, name, args); r.OK {
			t.Errorf("%s %s was accepted: %s", name, args, r.Raw)
		}
	}
	if len(log.lines) != 0 {
		t.Errorf("a refused request wrote lines: %+v", log.lines)
	}
	// A closed case takes no write.
	if r := op(t, h, "cases.close", arg+`,"apply":true}`); !r.OK {
		t.Fatalf("close: %s", r.Raw)
	}
	if r := op(t, h, "cases.sampler.set", arg+`,"interval":15,"apply":true}`); r.OK {
		t.Errorf("a closed case records: %s", r.Raw)
	}
	for _, p := range []string{"/api/cases/" + id + "/ledger/copy-shared", "/api/ledger/0123456789ab/reuse", "/api/cases/" + id + "/archive"} {
		if allowedCaseCall(http.MethodPost, p) {
			t.Errorf("%s must stay out of reach", p)
		}
	}
}
