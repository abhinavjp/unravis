package cmdtree

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/mcp"
)

// bl1009CLIGolden is the minute-resolution series answer the server test pins (TestBL1009GoldenAnswer): the server, MCP and
// CLI tests read the same file.
func bl1009CLIGolden(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "server", "testdata", "bl1009-series-minute.golden.json")) // winok: parsed as JSON
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// TestBL1009CLISeriesResolution: `unravis blackbox series --resolution minute` asks the app for the per-minute summary, prints
// what the answer rests on and what it leaves out, and with -o json prints what the MCP tool answers; without the flag
// nothing changes, and a group or value the summaries cannot answer is a usage error.
func TestBL1009CLISeriesResolution(t *testing.T) {
	const seriesKey = "POST /api/blackbox/" + bbCLIID + "/series"
	// Without the flag: the request and the table are as before.
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host")
	if r.code != 0 || strings.Contains(r.out, "Resolution:") || strings.Contains(d.body[seriesKey], "resolution") {
		t.Fatalf("default: %+v, body %s", r, d.body[seriesKey])
	}

	d = newBBDash()
	d.serie = bl1009CLIGolden(t)
	o = newBBOwner(t, d)
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--resolution", "minute", "--points", "30")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(d.body[seriesKey], `"resolution":"minute"`) {
		t.Fatalf("the app was not asked for the summary: %s", d.body[seriesKey])
	}
	for _, want := range []string{
		"Resolution: per-minute summary. 1 hour(s) from stored summaries, 1 worked out from raw samples (2026-10-20T11Z not-finished).",
		"Not in a per-minute answer (ask with --resolution raw): groups, processes,",
		"60 s per point",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the table lacks %q:\n%s", want, r.out)
		}
	}
	// -o json is the MCP tool's answer for the same call.
	j := data(t, o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--resolution", "minute", "--points", "30", "-o", "json"))
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	args := `{"id":"` + bbCLIID + `","start":"` + bbStart + `","end":"` + bbEnd + `","groups":["host"],"resolution":"minute","points":30}`
	res, err := bridge.Call(context.Background(), "blackbox_get_series", json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	var tool map[string]any
	if err := json.Unmarshal([]byte(bl1004Marshal(t, res)), &tool); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"resolution", "summary", "lines", "bucketSeconds"} {
		if cli, m := bl1004Marshal(t, j[k]), bl1004Marshal(t, tool[k]); cli != m || cli == "null" {
			t.Errorf("-o json %s differs from the MCP tool's:\n cli %.300s\n mcp %.300s", k, cli, m)
		}
	}
	// Refused with a usage error, not answered from raw samples without saying so.
	for _, args := range [][]string{
		{"--group", "processes", "--resolution", "minute"},
		{"--group", "sqlDmv", "--resolution", "minute"},
		{"--group", "host", "--resolution", "hour"},
	} {
		r := o.run(append([]string{"blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd}, args...)...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2: %s%s", args, r.code, r.out, r.err)
		}
	}
	// The help says what the flag does, in the words the output prints.
	long := blackboxSeriesSpec.command(&state{}).Long
	for _, want := range []string{"--resolution minute", "Resolution: line", "summaries.minute", "not-finished"} {
		if !strings.Contains(long, want) {
			t.Errorf("the series --help lacks %q", want)
		}
	}
}
