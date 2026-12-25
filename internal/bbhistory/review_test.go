package bbhistory

import (
	"api-audit-explorer/internal/blackbox"
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Fixtures for the review of H4 to H8 (BL-1211): stops, collector names, request budget and SQL bytes.

func bigAndSmall(t *testing.T) (a, b Server, budget int64) {
	t.Helper()
	ra, rb := newRec(t), newRec(t)
	for h := 15; h < 19; h++ {
		ra.hour(at(h, 0, 0), 0, time.Minute, 60, nil)
		rb.hour(at(h, 0, 0), 0, 6*time.Minute, 10, nil)
	}
	budget = ra.m.Files[0].Bytes * 5 / 2
	return serverAs(ra, "bb-0000000000000000000000a1", "A"), serverAs(rb, "bb-0000000000000000000000b2", "B"), budget
}

func pageAll(t *testing.T, servers []Server, r Request, o Options) (rows []Row, pages int) {
	t.Helper()
	for {
		resp, err := RunMany(context.Background(), servers, r, o)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, resp.Timeline...)
		pages++
		if resp.Page.NextCursor == "" {
			return
		}
		r.Page.Cursor = resp.Page.NextCursor
		if pages > 50 {
			t.Fatal("paging does not end")
		}
	}
}

func TestBL1211StoppedServerCutsThePage(t *testing.T) {
	fixture(t, "a server stopped by the byte budget cuts the merged page at its last row and says it is not complete", func(t *testing.T) {
		a, b, budget := bigAndSmall(t)
		whole, err := RunMany(context.Background(), []Server{a, b}, req(at(15, 0, 0), at(19, 0, 0), "cpu"), func() Options { o := opts(); o.MaxPageBytes = 64 << 20; return o }())
		if err != nil {
			t.Fatal(err)
		}
		o := opts()
		o.MaxReadBytes = budget
		r := req(at(15, 0, 0), at(19, 0, 0), "cpu")
		r.Page.Limit = 150
		resp, err := RunMany(context.Background(), []Server{a, b}, r, o)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Servers[0].Read.Stopped != "byte-budget" || resp.Servers[0].Complete {
			t.Fatalf("A must say it stopped and is not complete: %+v", resp.Servers[0].Read)
		}
		if resp.Page.NextCursor == "" {
			t.Fatal("a stop is not the end: the page needs a cursor")
		}
		// No row of B after A's last row may be shown: A's rows in between were not read.
		var lastA time.Time
		for _, row := range resp.Timeline {
			if row.Server == a.ID {
				lastA = row.T
			}
		}
		for _, row := range resp.Timeline {
			if row.T.After(lastA) {
				t.Fatalf("row %v after A's last row %v", row.T, lastA)
			}
		}
		// Paged to the end, the pages are exactly the whole: nothing lost, nothing twice.
		rows, pages := pageAll(t, []Server{a, b}, r, o)
		if pages < 2 || len(rows) != len(whole.Timeline) {
			t.Fatalf("%d rows in %d pages, whole %d", len(rows), pages, len(whole.Timeline))
		}
		for i := range rows {
			if rows[i].RecordID != whole.Timeline[i].RecordID {
				t.Fatalf("row %d differs", i)
			}
		}
	})
	fixture(t, "a single server stopped by the byte budget gives a cursor to continue from", func(t *testing.T) {
		a, _, budget := bigAndSmall(t)
		o := opts()
		o.MaxReadBytes = budget
		r := req(at(15, 0, 0), at(19, 0, 0), "cpu")
		rows, pages := pageAll(t, []Server{a}, r, o)
		if pages < 2 || len(rows) != 240 {
			t.Fatalf("%d rows in %d pages, want all 240", len(rows), pages)
		}
	})
}

func TestBL1211CollectorNamesInDocsAreAccepted(t *testing.T) {
	fixture(t, "plain sqlDmv means every SQL kind, and every collector the docs and help quote passes ParseRequest", func(t *testing.T) {
		q, err := plan("k", req(at(15, 0, 0), at(16, 0, 0), "sqlDmv"), normalize(opts()), fixedNow)
		if err != nil {
			t.Fatal(err)
		}
		if len(q.sqlKinds) < 5 {
			t.Fatalf("sqlDmv expanded to %v", q.sqlKinds)
		}
		for _, k := range q.sqlKinds {
			if k == qtextCollector {
				t.Error("plain sqlDmv must not include the statement text collector")
			}
		}
		files := []string{"../../MCP.md", "../../docs/llms.txt", "../../docs/blackbox/HISTORY-EXAMPLES.md", "../../docs/blackbox/HISTORY-CONTRACT.md",
			"../capdata/llms.txt", "../mcp/blackbox_history.go", "../clicore/cmdtree/blackbox_history.go", "../clicore/cmdtree/ops_history.go", "../capabilities/docs.go"}
		flag := regexp.MustCompile(`--collector[ =]([A-Za-z][A-Za-z0-9.]*)`)
		list := regexp.MustCompile(`collectors?\\?"?'?[:=]\s*'?\[([^\]]*)\]`)
		name := regexp.MustCompile(`[A-Za-z][A-Za-z0-9.]*`)
		checked := map[string]bool{}
		for _, f := range files {
			raw, rerr := os.ReadFile(f) //nolint:gosec // fixed repo doc paths
			if rerr != nil {
				t.Fatal(rerr)
			}
			text := string(raw)
			var names []string
			for _, m := range flag.FindAllStringSubmatch(text, -1) {
				names = append(names, m[1])
			}
			for _, m := range list.FindAllStringSubmatch(text, -1) {
				names = append(names, name.FindAllString(strings.ReplaceAll(m[1], `\"`, ""), -1)...)
			}
			for _, n := range names {
				if strings.ToUpper(n) == n || n == "names" || checked[n] {
					continue // a placeholder such as NAME or C
				}
				checked[n] = true
				if _, perr := plan("k", req(at(15, 0, 0), at(16, 0, 0), n), normalize(opts()), fixedNow); perr != nil {
					t.Errorf("%s quotes the collector %q, which the request refuses: %v", f, n, perr)
				}
			}
		}
		if !checked["sqlDmv"] || !checked["cpu"] {
			t.Errorf("the scan found %v: it must at least see cpu and sqlDmv", checked)
		}
	})
}

func TestBL1211RequestBudget(t *testing.T) {
	fixture(t, "the request byte budget is shared: servers it leaves no room for are collection_failed request-budget", func(t *testing.T) {
		a, b, _ := bigAndSmall(t)
		o := opts()
		o.RequestBytes = 1 // the first server spends it
		resp, err := RunMany(context.Background(), []Server{a, b}, req(at(15, 0, 0), at(19, 0, 0), "cpu"), o)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Servers[1].Status != StatusCollectionFailed || resp.Servers[1].Reason != "request-budget" || resp.Servers[1].Complete {
			t.Fatalf("second server %+v", resp.Servers[1])
		}
		if resp.Servers[0].Complete {
			t.Errorf("the first server was cut by the shared budget: %+v", resp.Servers[0].Read)
		}
	})
	fixture(t, "a caller that went away stops the read and the rest are cancelled, promptly", func(t *testing.T) {
		a, b, _ := bigAndSmall(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		start := time.Now()
		resp, err := RunMany(ctx, []Server{a, b}, req(at(15, 0, 0), at(19, 0, 0), "cpu"), opts())
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(start) > 5*time.Second || resp.Servers[1].Reason != "cancelled" || resp.Servers[1].Status != StatusCollectionFailed {
			t.Fatalf("%v %+v", time.Since(start), resp.Servers)
		}
	})
	fixture(t, "the request wall clock is shared: a spent wall leaves later servers request-budget", func(t *testing.T) {
		a, b, _ := bigAndSmall(t)
		o := opts()
		o.RequestWall = time.Nanosecond
		resp, err := RunMany(context.Background(), []Server{a, b}, req(at(15, 0, 0), at(19, 0, 0), "cpu"), o)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Servers[1].Reason != "request-budget" {
			t.Fatalf("%+v", resp.Servers[1])
		}
	})
}

func TestBL1211SQLBytesCountInTheReadBudget(t *testing.T) {
	fixture(t, "SQL file bytes count in MaxReadBytes and in OnRead", func(t *testing.T) {
		rec := newRec(t)
		var lines []string
		for i := 0; i < 200; i++ {
			lines = append(lines, sqlLine(at(15, 0, i%60).Add(time.Duration(i/60)*time.Minute), "requests"))
		}
		rec.hour(at(15, 0, 0), 0, time.Minute, 5, nil)
		for h := 15; h < 18; h++ {
			rec.sqlHour(at(h, 0, 0), lines...)
		}
		var counted int64
		o := opts()
		o.OnRead = func(n int64) bool { counted += n; return true }
		resp := run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "sqlDmv.requests"), o)
		if resp.Servers[0].Read.BytesRead == 0 || counted == 0 || counted != resp.Servers[0].Read.BytesRead {
			t.Fatalf("SQL bytes not counted: engine %d, OnRead %d", resp.Servers[0].Read.BytesRead, counted)
		}
		o = opts()
		o.MaxReadBytes = resp.Servers[0].Read.BytesRead / 2
		small := run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "sqlDmv.requests"), o)
		if small.Servers[0].Read.Stopped != "byte-budget" || small.Servers[0].Complete {
			t.Fatalf("a SQL read over budget must stop: %+v", small.Servers[0].Read)
		}
		o = opts()
		o.OnRead = func(n int64) bool { return false }
		denied := run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "sqlDmv.requests"), o)
		if denied.Servers[0].Read.Stopped != "byte-budget" {
			t.Fatalf("OnRead false must stop a SQL read: %+v", denied.Servers[0].Read)
		}
	})
}

const (
	plantedWin = `C:\Users\secret\app\web.config`
	plantedUNC = `\\fileserver\share\private\x.log`
	plantedLog = `D:\inetpub\logs\site\u_ex261211.log`
)

func TestBL1211HostPathsNeverLeaveARow(t *testing.T) {
	fixture(t, "paths and logs rows hide the host's folders: fixed names stay, added paths are numbered, logs keep the file name", func(t *testing.T) {
		rec := newRec(t)
		fixed := blackbox.FixedPaths()[0]
		rec.hour(at(15, 0, 0), 0, time.Minute, 3, func(i int, s *blackbox.Sample) {
			s.Paths = &blackbox.PathsGroup{Paths: []blackbox.PathFact{{Path: fixed, Exists: true}, {Path: plantedWin, Exists: true}, {Path: plantedUNC}}}
			s.Logs = []blackbox.LogEntry{{Path: plantedLog, Size: 5}}
		})
		resp := run(t, rec.server(), req(at(15, 0, 0), at(16, 0, 0), "paths", "logs"), opts())
		raw, _ := json.Marshal(resp)
		text := string(raw)
		for _, bad := range []string{`secret`, `fileserver`, `private`, `inetpub`, `D:\\`, `C:\\Users`} {
			if strings.Contains(text, bad) {
				t.Errorf("the answer holds %q: %.400s", bad, text)
			}
		}
		for _, want := range []string{`added path 1`, `added path 2`, `u_ex261211.log`, strings.ReplaceAll(fixed, `\`, `\\`)} {
			if !strings.Contains(text, want) {
				t.Errorf("the answer lacks %q", want)
			}
		}
	})
	fixture(t, "a path inside any other text of a row is withheld", func(t *testing.T) {
		v := map[string]any{"a": "see " + plantedWin + " now", "n": map[string]any{"b": []any{plantedUNC, "plain"}}}
		maskRowValues("cpu", v)
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "fileserver") || !strings.Contains(string(raw), "plain") {
			t.Errorf("%s", raw)
		}
	})
}
