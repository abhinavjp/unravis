package cmdtree

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"api-audit-explorer/internal/mcp"
)

// BL-1004 P-02: the CLI door prints the server's top statements and deadlock markers as they come, and -o json is the MCP tool's
// answer. The numbers are those of internal/server/testdata/bl1004-series.golden.json, the one file the server, MCP and CLI tests
// read (P-02 Eval 6). Synthetic rows only: no recorder or SQL Server is read here.

func bl1004CLIGolden(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "server", "testdata", "bl1004-series.golden.json")) // winok: parsed as JSON
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// bl1004Dash is the fake dashboard with the golden's markers and sql part over its usual series answer.
func bl1004Dash(over map[string]any) *bbDash {
	d := newBBDash()
	for k, v := range over {
		d.serie[k] = v
	}
	return d
}

func bl1004Marshal(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBL1004CLISeriesPrintsServerNumbers(t *testing.T) {
	g := bl1004CLIGolden(t)
	d := bl1004Dash(g)
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.qhash")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var rank1, rank2 []string
	for _, line := range strings.Split(r.out, "\n") {
		f := strings.Fields(line)
		if len(f) > 2 && f[0] == "1" && f[1] == "0x1A2B3C4D5E6F7081" {
			rank1 = f
		}
		if len(f) > 2 && f[0] == "2" && f[1] == "0x00000000DEADBEEF" {
			rank2 = f
		}
	}
	// rank 1: 2000 us of CPU is 2 ms, 3200 us of total time 3.2 ms, 90 disk reads, run 7 times, one plan, no new plan.
	if want := []string{"1", "0x1A2B3C4D5E6F7081", "2", "3.2", "90", "7", "1", "(0xAAAA000000000001)", "-"}; strings.Join(rank1, " ") != strings.Join(want, " ") {
		t.Errorf("rank 1 row %q, want %q:\n%s", rank1, want, r.out)
	}
	if got := strings.Join(rank2, " "); !strings.HasSuffix(got, "2 (0xBBBB000000000002) yes 2026-11-23T10:10:00Z") {
		t.Errorf("rank 2 row %q: want two plans seen and a new plan seen at 10:10:00:\n%s", got, r.out)
	}
	for _, want := range []string{
		"Top statements",
		"Some readings were cut, so these totals are lower than the real ones.",
		"Deadlocks: 2 with an exact time, about 1 counted by SQL Server in a reading (time approximate).",
		// Decision D-6 A: both codes of the new plan.
		"A new plan was seen for 0x00000000DEADBEEF at 2026-11-23T10:10:00Z: 0xBBBB000000000002 before, 0xCCCC000000000003 after.",
		"Statement text is never shown",
		"procedure and function names are not recorded",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "Showing the newest") {
		t.Errorf("nothing was cut, yet the table says so:\n%s", r.out)
	}
	// -o json prints the MCP tool's answer: the sql object is byte for byte the one blackbox_get_series gives for the same call.
	j := data(t, o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.qhash", "-o", "json"))
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	args := `{"id":"` + bbCLIID + `","start":"` + bbStart + `","end":"` + bbEnd + `","groups":["sqlDmv.qhash"]}`
	res, err := bridge.Call(context.Background(), "blackbox_get_series", json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	var tool map[string]any
	if err := json.Unmarshal([]byte(bl1004Marshal(t, res)), &tool); err != nil {
		t.Fatal(err)
	}
	if cli, mcpSQL := bl1004Marshal(t, j["sql"]), bl1004Marshal(t, tool["sql"]); cli != mcpSQL || cli == "null" {
		t.Errorf("-o json sql differs from the MCP tool's:\n cli %s\n mcp %s", cli, mcpSQL)
	}
	gsql := g["sql"].(map[string]any)
	if cli, want := bl1004Marshal(t, j["sql"].(map[string]any)["topStatements"]), bl1004Marshal(t, gsql["topStatements"]); cli != want {
		t.Errorf("-o json topStatements differ from the server's:\n got %s\nwant %s", cli, want)
	}
	// The help names every new column, in capitals, in its Output text, and says what new plan seen means.
	long := blackboxSeriesSpec.command(&state{}).Long
	output := long[strings.Index(long, "Output:"):strings.Index(long, "Exit codes:")]
	for _, col := range bbTopHeader {
		for _, word := range strings.Fields(col) {
			if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(output) {
				t.Errorf("the column %q (word %q) is not named in the Output text of --help", col, word)
			}
		}
	}
	// The help names the two parts by the words the output prints (Top statements, Deadlocks:).
	group := ""
	for _, f := range blackboxSeriesSpec.flags {
		if f.name == "group" {
			group = f.usage
		}
	}
	for _, want := range []string{"New plan seen", "Top statements table", "Deadlocks: line", "deadlock-seen", "Showing the newest"} {
		if !strings.Contains(output, want) {
			t.Errorf("the series --help lacks %q", want)
		}
	}
	for _, text := range []string{long, group} {
		if strings.Contains(text, "TOP STATEMENTS") || strings.Contains(text, "DEADLOCKS") {
			t.Errorf("the series help names a part by a word the output does not print: %q", text)
		}
	}
	if !strings.Contains(group, "Top statements table and the Deadlocks: line") {
		t.Errorf("the --group usage does not name the Top statements table and the Deadlocks: line: %q", group)
	}
}

func TestBL1004CLIEventsPrintsDeadlockMarkers(t *testing.T) {
	g := bl1004CLIGolden(t)
	o := newBBOwner(t, bl1004Dash(map[string]any{"markers": g["markers"]}))
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	exact := "A deadlock happened here: SQL Server stopped one of two sessions that were waiting on each other."
	counted := "SQL Server counted about 1 deadlock in this reading with no exact time (time is approximate)." // BL-1004 D-2
	for _, want := range []string{"2026-11-23T10:01:12Z  deadlock ", "2026-11-23T10:14:03Z  deadlock ", "2026-11-23T10:09:00Z  deadlock-seen", exact, counted} {
		if !strings.Contains(r.out, want) {
			t.Errorf("events lacks %q:\n%s", want, r.out)
		}
	}
	if n := strings.Count(r.out, exact); n != 2 {
		t.Errorf("%d exact deadlock rows, want 2:\n%s", n, r.out)
	}
	// More than 100 markers: the MCP tool keeps the deadlock markers first and the CLI says the list was cut.
	many := make([]any, 0, 102)
	for i := 0; i < 101; i++ {
		many = append(many, map[string]any{"t": fmt.Sprintf("2026-12-01T10:%02d:%02dZ", i/60, i%60), "kind": "throttled", "detail": "own-cpu:clr"})
	}
	many = append(many, map[string]any{"t": "2026-12-01T10:59:00Z", "kind": "deadlock"})
	r = newBBOwner(t, bl1004Dash(map[string]any{"markers": many})).run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 || !strings.Contains(r.out, "The markers were cut at 100: the deadlock markers were kept first, newest first, then the others.") || !strings.Contains(r.out, exact) {
		t.Errorf("more than 100 markers: the cut line or the kept deadlock is missing:\n%s", r.out)
	}
	if r := newBBOwner(t, bl1004Dash(map[string]any{"markers": g["markers"]})).run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd); strings.Contains(r.out, "The markers were cut") {
		t.Errorf("nothing was cut, yet events says so:\n%s", r.out)
	}
	long := blackboxEventsSpec.command(&state{}).Long
	for _, want := range []string{"deadlock-seen", "deadlock (an exact", "newest 50"} {
		if !strings.Contains(long, want) {
			t.Errorf("the events --help lacks %q", want)
		}
	}
}

// BL-1004 REQ-045 (clumsy-user finding CLU-20): when the app left deadlock markers out, the DEADLOCKS line says so, with the
// numbers of the answer (deadlocksTotal minus deadlocksCut of deadlocksTotal), never a count of the markers.
func TestBL1004CLIDeadlocksCutSentence(t *testing.T) {
	sql := map[string]any{"topStatements": []any{}, "topStatementsState": "not-recorded", "deadlocksState": "rows", "deadlocksCut": 23, "deadlocksTotal": 73}
	o := newBBOwner(t, bl1004Dash(map[string]any{"sql": sql, "markers": []any{map[string]any{"t": "2026-12-01T10:30:00Z", "kind": "deadlock"}}}))
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.health")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Showing the newest 50 of 73 deadlocks.", "SQL statements are not recorded for this range."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("series lacks %q:\n%s", want, r.out)
		}
	}
	sql["deadlocksCut"], sql["deadlocksTotal"], sql["deadlocksState"] = 0, 0, "none"
	o = newBBOwner(t, bl1004Dash(map[string]any{"sql": sql, "markers": []any{}}))
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.health")
	if r.code != 0 || strings.Contains(r.out, "Showing the newest") || !strings.Contains(r.out, "No deadlock in this range. SQL Server was read.") {
		t.Errorf("an answer with nothing cut and no deadlock:\n%s", r.out)
	}
	// counter-only: the server says it only when no deadlock was found and only the counter is read (blackbox_sqldeadlocks.go), so the
	// line must not read as if deadlocks happened.
	sql["deadlocksState"] = "counter-only"
	o = newBBOwner(t, bl1004Dash(map[string]any{"sql": sql, "markers": []any{}}))
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.health")
	if want := "Deadlocks: No deadlock counted in this range; only SQL Server's counter is read on this setting, so exact times are not recorded."; r.code != 0 || !strings.Contains(r.out, want) {
		t.Errorf("counter-only: want %q:\n%s", want, r.out)
	}
	if strings.Contains(r.out, "Counted by SQL Server") {
		t.Errorf("counter-only reads as if deadlocks were counted:\n%s", r.out)
	}
	// A state this version does not know (the MCP door blanks it) prints no Deadlocks line rather than a bare "Deadlocks:".
	sql["deadlocksState"] = "a-later-word"
	o = newBBOwner(t, bl1004Dash(map[string]any{"sql": sql, "markers": []any{}}))
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "sqlDmv.health")
	if r.code != 0 || strings.Contains(r.out, "Deadlocks:") {
		t.Errorf("an unknown deadlock state prints a Deadlocks line:\n%s", r.out)
	}
}

// BL-1004 D-2: a counter marker says roughly how many deadlocks it stands for.
func TestBL1004CLIEventsSaysAboutHowMany(t *testing.T) {
	o := newBBOwner(t, bl1004Dash(map[string]any{"markers": []any{
		map[string]any{"t": "2026-11-23T10:09:00Z", "kind": "deadlock-seen", "about": 3},
		map[string]any{"t": "2026-11-23T10:10:00Z", "kind": "deadlock-seen"},
	}}))
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"SQL Server counted about 3 deadlocks in this reading with no exact time (time is approximate).",
		"SQL Server counted a deadlock in this reading (time is approximate)."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("events lacks %q:\n%s", want, r.out)
		}
	}
}
