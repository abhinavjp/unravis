package cmdtree

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// BL-1012: the same window gives the same two lists through every door, end to end over one recording on disk.

// rankMachine is three hours of a server whose processor, memory and disk queue change at known minutes: 11:40, 11:50 and 12:00.
func rankMachine(t *testing.T) string {
	t.Helper()
	dir, now := t.TempDir(), opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 10, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 * 360 {
		now = opsFixT0.Add(time.Duration(i*10) * time.Second)
		cpu, queue, mem := 20+float64(i%3), 0.5, uint64(8<<30)
		if now.After(opsFixT0.Add(100*time.Minute - time.Second)) {
			cpu = 92
		}
		if now.After(opsFixT0.Add(110*time.Minute - time.Second)) {
			mem = 1 << 30
		}
		if now.After(opsFixT0.Add(120*time.Minute - time.Second)) {
			queue = 40
		}
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu, DiskQueue: &queue, MemAvail: &mem}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// rankDash is the real dashboard with one saved Blackbox that reads the folder dir, and the id of that Blackbox.
func rankDash(t *testing.T, dir string) (http.Handler, string) {
	t.Helper()
	store, err := bbsaved.New(filepath.Join(t.TempDir(), "cfg", "blackboxes.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	h := dashboard.New(audit.NewDemo(opsFixNow), nil, ownerToken, false, dashboard.WithBlackbox(dashboard.BlackboxDeps{Store: store,
		Open: func(blackbox.Location, string) blackbox.Source {
			return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
		},
		Now: func() time.Time { return opsFixNow }}))
	if res := dashPost(h, "/api/blackbox", `{"location":"\\\\srv\\rec","key":""}`); res.Code != http.StatusCreated && res.Code != http.StatusOK { // winok: a saved location, never opened
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	items, err := store.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("saved: %+v", items)
	}
	return h, items[0].ID
}

func dashPost(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Audit-Token", ownerToken)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

// rankedIn takes ranked out of a JSON object, with the record ids cut to the part after the Blackbox id (each door cites its own).
func rankedIn(t *testing.T, raw []byte) (string, bbrank.Ranked) {
	t.Helper()
	var d struct {
		Ranked *bbrank.Ranked `json:"ranked"`
	}
	if err := json.Unmarshal(raw, &d); err != nil || d.Ranked == nil {
		t.Fatalf("no ranked (%v): %.300s", err, raw)
	}
	for _, l := range []*bbrank.List{&d.Ranked.ChangedFirst, &d.Ranked.ChangedMost} {
		for i := range l.Items {
			if l.Items[i].RecordID == "" {
				t.Errorf("%s has no record id", l.Items[i].Key)
			}
			l.Items[i].RecordID = ""
		}
	}
	out := *d.Ranked
	d.Ranked.NotLookedAt = nil // the ops door leaves out more, and says so
	b, _ := json.Marshal(d.Ranked)
	return string(b), out
}

func rankListKeys(l bbrank.List) []string {
	var out []string
	for _, it := range l.Items {
		out = append(out, it.Key)
	}
	return out
}

func TestBL1012DoorsEqual(t *testing.T) {
	e := newOpsEnv(t)
	dir := rankMachine(t)
	e.useRecording(dir)
	dash, id := rankDash(t, dir)
	o := newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))))
	const from, to = "2026-12-01T11:30:00Z", "2026-12-01T12:30:00Z"
	for name, cmp := range map[string][2]string{"just before": {}, "chosen": {"2026-12-01T10:00:00Z", "2026-12-01T10:30:00Z"}, "too close": {"2026-12-01T11:40:00Z", "2026-12-01T12:00:00Z"}} {
		t.Run(name, func(t *testing.T) {
			var flags []string
			compare := ""
			if cmp[0] != "" {
				flags = []string{"--compare-from", cmp[0], "--compare-to", cmp[1]}
				compare = `,"compareFrom":"` + cmp[0] + `","compareTo":"` + cmp[1] + `"`
			}
			route := dashPost(dash, "/api/blackbox/"+id+"/series", `{"start":"`+from+`","end":"`+to+`","rank":true`+compare+`}`)
			cli := o.run(append([]string{"blackbox", "series", "--id", id, "--start", from, "--end", to, "--group", "host", "--rank", "-o", "json"}, flags...)...)
			bridge := mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
			res, err := bridge.Call(context.Background(), "blackbox_get_series", json.RawMessage(`{"id":"`+id+`","start":"`+from+`","end":"`+to+`","groups":["host"],"rank":true`+compare+`}`))
			file := e.bbRun("blackbox", from, to, append([]string{"--group", "memory", "--summary", "--rank"}, flags...)...)
			if name == "too close" {
				if route.Code != http.StatusBadRequest || cli.code != 2 || err == nil || file.code == 0 {
					t.Fatalf("a comparison time inside the window: route %d, cli %d, mcp %v, ops %d", route.Code, cli.code, err, file.code)
				}
				return
			}
			if route.Code != http.StatusOK || err != nil {
				t.Fatalf("route %d %s, mcp %v", route.Code, route.Body, err)
			}
			want, r := rankedIn(t, route.Body.Bytes())
			// The planted order of the three changes, and nothing else moved.
			if got := rankListKeys(r.ChangedFirst); !slices.Equal(got, []string{"cpu", "memAvail", "diskQueue"}) || len(r.ChangedMost.Items) != 3 {
				t.Fatalf("changed first: %v, most: %v", got, rankListKeys(r.ChangedMost))
			}
			for i, at := range []string{"2026-12-01T11:40:00Z", "2026-12-01T11:50:00Z", "2026-12-01T12:00:00Z"} {
				if r.ChangedFirst.Items[i].At != at {
					t.Errorf("item %d began at %s, want %s", i, r.ChangedFirst.Items[i].At, at)
				}
			}
			tool, _ := json.Marshal(res)
			cliData, _ := json.Marshal(data(t, cli))
			opsBody, _ := json.Marshal(bbData(t, file))
			for door, raw := range map[string][]byte{"MCP series": tool, "CLI series": cliData, "ops": opsBody} {
				if got, _ := rankedIn(t, raw); got != want {
					t.Errorf("%s differs from the series route:\n%s\n%s", door, got, want)
				}
			}
		})
	}
}

// TestBL1012DoorsEqualSQL: with a SQL group asked for, the figures of the SQL Server service join the same two lists on every door, at the
// minute their planted workload began; without one no door names them. No door prints statement text, a fingerprint or a name.
func TestBL1012DoorsEqualSQL(t *testing.T) {
	e := newOpsEnv(t)
	dir := rankMachine(t)
	rec, err := synth.Write(t.TempDir(), synth.Options{Start: opsFixT0, Duration: 3 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, blackbox.SQLDataSubdir), os.DirFS(filepath.Join(rec.Dir, blackbox.SQLDataSubdir))); err != nil {
		t.Fatal(err)
	}
	e.useRecording(dir)
	dash, id := rankDash(t, dir)
	o := newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))))
	for name, c := range map[string]struct {
		from, to time.Time
		groups   []string
		first    string // the figure that changed first, or "" for none of the SQL service
		at       time.Time
	}{
		"blocking":         {rec.Blocking.From.Add(-10 * time.Minute), rec.Blocking.To.Add(10 * time.Minute), []string{"sqlDmv"}, "sqlDmv.requests.maxBlockMs", rec.Blocking.From},
		"spike and memory": {rec.CPUSpike.From.Add(-10 * time.Minute), rec.CPUSpike.To.Add(30 * time.Minute), []string{"host", "sqlDmv.memory", "sqlDmv.qhash"}, "sqlDmv.grants.maxWaitMs", rec.CPUSpike.From},
		"not asked":        {rec.CPUSpike.From.Add(-10 * time.Minute), rec.CPUSpike.To.Add(30 * time.Minute), []string{"host"}, "", time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			from, to := c.from.Format(time.RFC3339), c.to.Format(time.RFC3339)
			var flags, opsFlags []string
			for _, g := range c.groups {
				flags = append(flags, "--group", g)
				if g == "host" {
					g = "cpu" // the ops reader's name of a group of the machine
				}
				opsFlags = append(opsFlags, "--group", g)
			}
			asked, _ := json.Marshal(c.groups)
			sqlGroups, _ := json.Marshal(slices.DeleteFunc(slices.Clone(c.groups), func(g string) bool { return g == "host" }))
			route := dashPost(dash, "/api/blackbox/"+id+"/series", `{"start":"`+from+`","end":"`+to+`","rank":true,"sqlGroups":`+string(sqlGroups)+`}`)
			bridge := mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
			res, err := bridge.Call(context.Background(), "blackbox_get_series", json.RawMessage(`{"id":"`+id+`","start":"`+from+`","end":"`+to+`","groups":`+string(asked)+`,"rank":true}`))
			if route.Code != http.StatusOK || err != nil {
				t.Fatalf("route %d %s, mcp %v", route.Code, route.Body, err)
			}
			tool, _ := json.Marshal(res)
			cli, _ := json.Marshal(data(t, o.run(append([]string{"blackbox", "series", "--id", id, "--start", from, "--end", to, "--rank", "-o", "json"}, flags...)...)))
			file, _ := json.Marshal(bbData(t, e.bbRun("blackbox", from, to, append([]string{"--summary", "--rank"}, opsFlags...)...)))
			want, r := rankedIn(t, route.Body.Bytes())
			for door, raw := range map[string][]byte{"series route": route.Body.Bytes(), "MCP series": tool, "CLI series": cli, "ops": file} {
				got, own := rankedIn(t, raw)
				if got != want {
					t.Errorf("%s differs from the series route:\n%s\n%s", door, got, want)
				}
				said := strings.Contains(strings.Join(own.NotLookedAt, ";"), "were not asked for")
				if notAsked := strings.Contains(strings.Join(own.NotLookedAt, ";"), "(sqlDmv and its parts), which were not asked for"); !said || notAsked != (c.first == "") {
					t.Errorf("%s: not looked at: %v", door, own.NotLookedAt)
				}
				for _, private := range []string{synth.StatementSentinel, "WHERE k", synth.HeadQuery, synth.PlanQuery, synth.SpikeQuery} {
					if strings.Contains(got, private) {
						t.Errorf("%s: ranked holds %q", door, private)
					}
				}
			}
			if c.first == "" {
				if strings.Contains(want, "sqlDmv") {
					t.Errorf("a SQL figure without asking: %s", want)
				}
				return
			}
			if it := r.ChangedFirst.Items[0]; it.Key != c.first || it.At != c.at.Format(time.RFC3339) {
				t.Errorf("changed first: %+v, want %s at %s", it, c.first, c.at)
			}
			if name == "spike and memory" && !slices.Contains(rankListKeys(r.ChangedFirst), "cpu") {
				t.Errorf("the machine's figures are not in the same list: %v", rankListKeys(r.ChangedFirst))
			}
		})
	}
	// A byte cap that stops the read in the SQL files: nothing is ranked, and the answer is partial.
	cut := e.bbRun("blackbox", rec.Blocking.From.Add(-10*time.Minute).Format(time.RFC3339), rec.Blocking.To.Add(10*time.Minute).Format(time.RFC3339), "--group", "sqlDmv", "--summary", "--rank", "--max-bytes-read", "20000")
	if _, r := opsRankedOf(t, bbData(t, cut)); r.EmptyReason != bbrank.ReasonUnfinished || r.Total != 0 || decode(t, cut.out)["meta"].(map[string]any)["coverage"] != "partial" {
		t.Errorf("cut: %s", cut.out)
	}
}

// TestBL1012RankInputEverywhere: rank and the comparison time are an input of every door.
func TestBL1012RankInputEverywhere(t *testing.T) {
	for _, tool := range []string{"blackbox_get_series", "ops_blackbox"} {
		i := slices.IndexFunc(mcp.BindingTools(), func(x mcp.BindingTool) bool { return x.Name == tool })
		if i < 0 {
			t.Fatalf("no tool %s", tool)
		}
		schema, _ := json.Marshal(mcp.BindingTools()[i])
		for _, in := range []string{`"rank":`, `"compareFrom":`, `"compareTo":`} {
			if !strings.Contains(string(schema), in) {
				t.Errorf("%s has no input %s", tool, in)
			}
		}
	}
	for _, args := range [][]string{{"blackbox", "series", "--help"}, {"ops", "blackbox", "--help"}} {
		r := run(t, nil, args...)
		for _, want := range []string{"--rank", "--compare-from", "--compare-to", "not cause"} {
			if want == "not cause" && args[0] == "ops" {
				want = "not proof of what started the problem"
			}
			if !strings.Contains(r.out, want) {
				t.Errorf("%v does not say %q", args, want)
			}
		}
	}
	salt, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "salt", "_modules", "unravis.py")) // winok: searched for words only
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"rank"`, `"compare_from_utc"`, `"compare_to_utc"`} {
		if !strings.Contains(string(salt), want) {
			t.Errorf("the Salt module has no %s", want)
		}
	}
}

// TestBL1012NoSecondRanker: bbrank.Rank has one caller, the converter clioffline.RankWindow, and no door ranks by itself.
func TestBL1012NoSecondRanker(t *testing.T) {
	root := filepath.Join("..", "..")
	calls := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path) //nolint:gosec // G304: this repository's own source files
		if err != nil || !strings.Contains(string(src), "Rank") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			s, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := s.X.(*ast.Ident)
			if !ok {
				return true
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if name := pkg.Name + "." + s.Sel.Name; (name == "bbrank.Rank" || name == "clioffline.RankWindow") && !slices.Contains(calls[name], rel) {
				calls[name] = append(calls[name], rel)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := calls["bbrank.Rank"]; !slices.Equal(got, []string{"clioffline/blackbox_rank.go"}) {
		t.Errorf("bbrank.Rank is called by %v, want the one converter", got)
	}
	want := []string{"clicore/cmdtree/ops_blackbox_rank.go", "server/blackbox_series_rank.go"}
	slices.Sort(calls["clioffline.RankWindow"])
	if got := calls["clioffline.RankWindow"]; !slices.Equal(got, want) {
		t.Errorf("clioffline.RankWindow is called by %v, want %v", got, want)
	}
}
