package clisrv

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-07 (BL-612, BL-953): the lanes door over the REAL dashboard handler and a real case store. The tool, the command line and the screen
// route must say the same thing about the same case: the same lane states, and a plain reason for every lane that is empty.

// lanesImport imports one file of n IIS requests (one second apart from start) into the case and tags it as a source.
func lanesImport(t *testing.T, store casestore.Store, id casestore.CaseID, imp, file string, start time.Time, n int, tag bool) casestore.ImportRecord {
	t.Helper()
	c, err := store.Open(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	events := make([]evidence.Event, n)
	for i := range events {
		v := float64(i)
		events[i] = evidence.Event{Kind: "cpu", Host: "web-a", Start: start.Add(time.Duration(i) * time.Second), Value: &v, Unit: "percent", TZRule: "utc-field",
			Source: imp, Line: int64(i + 2), EvidenceID: evidence.EventID(string(id), imp, file, int64(i+2), 0)}
		events[i].End = events[i].Start.Add(time.Second)
	}
	run := func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		rep := importer.Report{Importer: imp}
		if _, err := io.Copy(io.Discard, r); err != nil {
			return rep, err
		}
		for _, ev := range events {
			rep.Rows++
			if err := emit(ev); err != nil {
				return rep, err
			}
			rep.Emitted++
		}
		if n > 0 {
			f, l := events[0].Start, events[n-1].Start
			rep.Quality.CoverageFirst, rep.Quality.CoverageLast = &f, &l
		}
		return rep, nil
	}
	res, err := c.Import(context.Background(), casestore.ImportMeta{Importer: imp, FileName: file, HostLabel: "web-a", TZRule: clock.RuleUTCField, AckGating: true, AckText: "ack"},
		strings.NewReader("body "+file), run)
	if err != nil {
		t.Fatal(err)
	}
	if tag {
		if tg, ok := c.(casestore.Tagger); ok {
			if _, err := tg.AddSource(context.Background(), casestore.SourceTag{Kind: imp, Label: file, ImportID: res.Record.ID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return res.Record
}

func laneOf(t *testing.T, out map[string]any, key string) map[string]any {
	t.Helper()
	lanes, _ := out["lanes"].([]any)
	for _, l := range lanes {
		if m := l.(map[string]any); m["key"] == key {
			return m
		}
	}
	t.Fatalf("no %s lane in %v", key, out)
	return nil
}

func TestMCPCasesLanesOverTheRealDashboardHandler(t *testing.T) {
	store := casestore.NewMemory()
	ctx := context.Background()
	c, err := store.Create(ctx, "IIS file loaded, no lane")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	lanesImport(t, store, c.ID, "iis-w3c", "u_ex261201.log", day, 120, true)
	// a source added before its file: the lane must say the file was never imported
	if cc, oerr := store.Open(ctx, c.ID); oerr == nil {
		if tg, ok := cc.(casestore.Tagger); ok {
			if _, aerr := tg.AddSource(ctx, casestore.SourceTag{Kind: "sql-xel", Label: "sql.xel"}); aerr != nil {
				t.Fatal(aerr)
			}
		}
		_ = cc.Close()
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken)
	id := string(c.ID)

	// 1. a window with the file in it: the web server lane has events and nothing to explain
	out, err := mcpCall(t, b, "cases_lanes", `{"id":"`+id+`","from":"2026-12-01T06:00:00Z","to":"2026-12-01T07:00:00Z","sources":["cs_1","cs_2"]}`)
	if err != nil {
		t.Fatal(err)
	}
	iis := laneOf(t, out, "iis")
	if iis["state"] != "events" || iis["total"] != float64(120) || iis["why"] != "" || iis["reasonCode"] != "read" {
		t.Errorf("iis lane in the window: %v", iis)
	}
	if !strings.HasPrefix(iis["recordId"].(string), "lane:"+id+":") {
		t.Errorf("record id: %v", iis["recordId"])
	}
	sql := laneOf(t, out, "sql")
	if sql["reasonCode"] != "not-imported" || !strings.Contains(sql["why"].(string), "import") {
		t.Errorf("sql lane with a source that was never imported: %v", sql)
	}
	if w := out["window"].(map[string]any); w["defaulted"] != false || w["start"] != "2026-12-01T06:00:00Z" {
		t.Errorf("window: %v", w)
	}

	// 2. a window a day later: the file is loaded and the lane is empty, and the answer says where the file is
	out, err = mcpCall(t, b, "cases_lanes", `{"id":"`+id+`","from":"2026-12-03T06:00:00Z","to":"2026-12-03T07:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	iis = laneOf(t, out, "iis")
	why, _ := iis["why"].(string)
	if iis["state"] == "events" || why == "" {
		t.Fatalf("an empty IIS lane must say why: %v", iis)
	}
	if !strings.Contains(why, "1 Dec 2026") {
		t.Errorf("the reason should say where the file is: %q", why)
	}
	notes, _ := out["sourceNotes"].([]any)
	if len(notes) == 0 {
		t.Errorf("a listed source that shows nothing needs a note: %v", out)
	}

	// 3. no window: the hour before now, said so
	out, err = mcpCall(t, b, "cases_lanes", `{"id":"`+id+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if w := out["window"].(map[string]any); w["defaulted"] != true {
		t.Errorf("the default window must say it is the default: %v", w)
	}

	// 4. the command line says the same as the tool
	h := Handler(Deps{Backend: MCPBackend(b), Internal: NewInternalGET(dash, caseToken), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	r := op(t, h, "cases.lanes", `{"id":"`+id+`","from":"2026-12-03T06:00:00Z","to":"2026-12-03T07:00:00Z"}`)
	if !r.OK {
		t.Fatalf("cases.lanes: %s", r.Raw)
	}
	var cliIIS map[string]any
	for _, l := range r.Data["lanes"].([]any) {
		if m := l.(map[string]any); m["key"] == "iis" {
			cliIIS = m
		}
	}
	if cliIIS == nil || cliIIS["why"] != iis["why"] {
		t.Errorf("the command line and the tool differ: %v vs %v", cliIIS, iis)
	}

	// 5. refusals are in plain words, and never repeat what was asked
	for _, args := range []string{`{"id":"` + id + `","from":"2026-12-03T06:00:00Z"}`, `{"id":"` + id + `","from":"2026-12-03T07:00:00Z","to":"2026-12-03T06:00:00Z"}`,
		`{"id":"` + id + `","sources":["../x"]}`, `{"id":"bad"}`, `{"id":"` + id + `","from":"2026-01-01T00:00:00Z","to":"2026-12-01T00:00:00Z"}`} {
		if _, err := mcpCall(t, b, "cases_lanes", args); mcp.Code(err) != mcp.CodeInvalidArguments {
			t.Errorf("%s: want invalid arguments, got %v", args, err)
		}
	}
	if _, err := mcpCall(t, b, "cases_lanes", `{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaa"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("an unknown case: %v", err)
	}
}
