package cmdtree

import (
	"api-audit-explorer/internal/blackbox/items"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// BBCK-7: the three verbs that say what the Blackbox can record and what it records now.
func bbrCommands() map[string]*cobra.Command {
	st := &state{}
	return map[string]*cobra.Command{
		"blackbox.items":       blackboxItemsSpec.command(st),
		"blackbox.record.get":  blackboxRecordGetSpec.command(st),
		"blackbox.record.plan": st.recordSetCmd(),
	}
}

// BBCK-7: each verb is self-documenting, as the owner rule of 2026-12-03 asks of every Blackbox read.
func TestBBCK7RecordHelpIsSelfDocumenting(t *testing.T) {
	for op, cmd := range bbrCommands() {
		if cmd.Short == "" {
			t.Errorf("%s: no short line", op)
		}
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis blackbox"} {
			if !strings.Contains(cmd.Long, want) {
				t.Errorf("%s: the long help lacks %q", op, want)
			}
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("%s: flag --%s has no usage line", op, f.Name)
			}
		})
	}
}

// BBCK-7: every word of every column header is named in the Output text of the --help of its verb.
func TestBBCK7RecordHelpNamesEveryColumn(t *testing.T) {
	headers := map[string][][]string{"blackbox.items": {bbPointHeader, bbItemHeader}}
	cmds := bbrCommands()
	for op, tables := range headers {
		long := cmds[op].Long
		from, to := strings.Index(long, "Output:"), strings.Index(long, "Exit codes:")
		if from < 0 || to < from {
			t.Fatalf("%s: no Output: text before the Exit codes:", op)
		}
		for _, header := range tables {
			for _, col := range header {
				for _, word := range strings.Fields(col) {
					if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(long[from:to]) {
						t.Errorf("%s: the column %q (word %q) is not named in the Output text of --help", op, col, word)
					}
				}
			}
		}
	}
}

// BBCK-7: the plan table says what would change, and says that nothing was written.
func TestBBCK7RecordSetTableSaysNothingWasWritten(t *testing.T) {
	data := json.RawMessage(`{"area":"sql","applied":false,"changed":true,
		"before":{"startingPoint":"standard","basedOn":"standard","custom":false,"changes":0,"selected":["counters"]},
		"after":{"startingPoint":"custom","basedOn":"standard","custom":true,"changes":2,"selected":["counters","tempdb"]},
		"added":["tempdb"],"removed":["locks"],"settings":{},"customTicks":true,"note":"x"}`)
	var b bytes.Buffer
	if err := blackboxRecordSetTable(&b, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Area: sql", "turn on tempdb; turn off locks", "Before: standard", "After: custom (2 ticks differ from standard)", "Nothing was written"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the plan table lacks %q:\n%s", want, b.String())
		}
	}
	if got := (bbrPlan{}).changes(); got != "nothing would change" {
		t.Errorf("an empty plan says %q", got)
	}
}

// BBCK-7: the items table puts the cost and the needs in plain words, one row per item.
func TestBBCK7ItemsTableShowsCostAndNeeds(t *testing.T) {
	data := json.RawMessage(`{"areas":[{"area":"sql","startingPoints":[{"id":"standard","label":"Standard","plain":"The usual set","itemIds":["counters","tempdb"]}],
		"groups":[],"items":[{"id":"tempdb","kind":"check","label":"Tempdb use","cost":"Medium","cadence":"every minute","needs":["counters"],"needsRight":"VIEW SERVER STATE"},
		{"id":"facts","kind":"always","label":"Facts","cost":"Light","cadence":"hourly"}]}],"note":"n"}`)
	var b bytes.Buffer
	if err := blackboxItemsTable(&b, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Area: sql", "STARTING POINT", "standard", "Tempdb use", "Medium", "VIEW SERVER STATE", "always on"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the items table lacks %q:\n%s", want, b.String())
		}
	}
}

// ---- end to end: the real command line, handler and MCP bridge code over a small fake dashboard ----

// bbrDash answers the three routes the record tools read: the real catalog, and a canned saved selection and plan.
type bbrDash struct {
	mu   sync.Mutex
	hits []string
	// plan is the body of the last plan request, as the tool sent it.
	plan string
}

func (d *bbrDash) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	d.hits = append(d.hits, r.Method+" "+r.URL.Path)
	d.mu.Unlock()
	sel := map[string]any{"startingPoint": "custom", "basedOn": "standard", "custom": true, "changes": 2, "selected": []any{"locks", "tempdb"}}
	switch r.Method + " " + r.URL.Path {
	case "GET /api/blackbox/items":
		_, _ = w.Write(items.JSON())
	case "GET /api/blackbox/this-pc/record":
		out := map[string]any{"area": r.URL.Query().Get("area")}
		for k, v := range sel {
			out[k] = v
		}
		_ = json.NewEncoder(w).Encode(out)
	case "POST /api/blackbox/this-pc/record/plan":
		body, _ := io.ReadAll(r.Body)
		d.mu.Lock()
		d.plan = string(body)
		d.mu.Unlock()
		before := map[string]any{"startingPoint": "standard", "basedOn": "standard", "custom": false, "changes": 0, "selected": []any{"locks"}}
		_ = json.NewEncoder(w).Encode(map[string]any{"area": "sql", "applied": false, "changed": true, "before": before, "after": sel,
			"added": []any{"tempdb"}, "removed": []any{}, "settings": map[string]any{"profile": "standard"}, "customTicks": true, "note": "n"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (d *bbrDash) writes() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, h := range d.hits {
		if strings.HasPrefix(h, "POST ") && !strings.HasSuffix(h, "/plan") {
			n++
		}
	}
	return n
}

func newBBROwner(t *testing.T) (*owner, *bbrDash) {
	t.Helper()
	d := &bbrDash{}
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	return newOwner(t, clisrv.MCPBackend(bridge)), d
}

// BBCK-7: items and record get run the tools of the owner, and print the real catalog in plain words.
func TestBBCK7ItemsAndGetRunTheTools(t *testing.T) {
	o, _ := newBBROwner(t)
	r := o.run("blackbox", "items", "--area", "sql")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Area: sql", "STARTING POINT", "standard", "tempdb", "Medium"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the items table lacks %q:\n%.600s", want, r.out)
		}
	}
	g := o.run("blackbox", "record", "get", "--area", "sql")
	if g.code != 0 || !strings.Contains(g.out, "Records: custom (2 ticks differ from standard)") || !strings.Contains(g.out, "Ticked: locks, tempdb") {
		t.Errorf("record get: %+v", g)
	}
	if j := data(t, o.run("blackbox", "record", "get", "--area", "sql", "-o", "json")); j["area"] != "sql" {
		t.Errorf("json: %v", j)
	}
	if bad := o.run("blackbox", "record", "get"); bad.code != 2 {
		t.Errorf("record get without --area: %+v", bad)
	}
}

// BBCK-7: record set is a plan. Without --yes it prints the plan and exits 6; with --yes it prints the plan and exits 0. Either way
// nothing but the read-only plan route is called, and the answer says nothing was written.
func TestBBCK7RecordSetIsAPlanGatedByYes(t *testing.T) {
	o, d := newBBROwner(t)
	args := []string{"blackbox", "record", "set", "--area", "sql", "--starting-point", "standard", "--tick", "tempdb"}
	no := o.run(args...)
	if no.code != clicore.ExitStopped {
		t.Fatalf("without --yes: exit %d, want 6: %+v", no.code, no)
	}
	if !strings.Contains(no.out, "turn on tempdb") || !strings.Contains(no.out+no.err, "--yes") || !strings.Contains(no.out+no.err, "Nothing was written") {
		t.Errorf("without --yes the plan and the way to confirm are not both said:\n%s\n%s", no.out, no.err)
	}
	nojson := o.run(append(args, "-o", "json")...)
	if nojson.code != clicore.ExitStopped || !strings.Contains(nojson.out+nojson.err, "CANCELED") {
		t.Errorf("json without --yes: %+v", nojson)
	}
	yes := o.run(append(args, "--yes")...)
	if yes.code != 0 || !strings.Contains(yes.out, "turn on tempdb") || !strings.Contains(yes.out, "Nothing was written") {
		t.Errorf("with --yes: %+v", yes)
	}
	if j := data(t, o.run(append(args, "--yes", "-o", "json")...)); j["applied"] != false {
		t.Errorf("applied must be false: %v", j)
	}
	if d.writes() != 0 {
		t.Errorf("the write route was called %d times", d.writes())
	}
	ops := o.opsSeen()
	for _, m := range ops {
		if m["op"] == "blackbox.record.set" {
			t.Errorf("the denied write op was sent: %v", m)
		}
	}
}

// BBCK-7: a plan that says nothing to change is refused at once with exit 2, and nothing is asked of the app.
func TestBBCK7RecordSetWithNothingToDoIsRefused(t *testing.T) {
	o, d := newBBROwner(t)
	r := o.run("blackbox", "record", "set", "--area", "sql", "--yes")
	if r.code != 2 || !strings.Contains(r.err, "INVALID_ARGUMENT") || len(d.hits) != 0 {
		t.Errorf("%+v hits=%v", r, d.hits)
	}
}

// FID-10: the command line may tick query text, but only with --confirm-query-text and a size the dashboard offers. The two flags reach the
// plan route as confirmQueryText and textSize; a refusal is made before anything is asked of the app.
func TestFID10RecordSetCarriesTheQueryTextFlags(t *testing.T) {
	o, d := newBBROwner(t)
	ok := o.run("blackbox", "record", "set", "--area", "sql", "--tick", "qhash", "--tick", "qtext", "--confirm-query-text", "--query-text-size", "2000", "--yes", "-o", "json")
	if ok.code != 0 {
		t.Fatalf("with the confirmation: %+v", ok)
	}
	var sent map[string]any
	d.mu.Lock()
	err := json.Unmarshal([]byte(d.plan), &sent)
	d.mu.Unlock()
	if err != nil || sent["confirmQueryText"] != true || sent["textSize"] != float64(2000) {
		t.Errorf("the plan request was %s (%v)", d.plan, err)
	}
	for name, args := range map[string][]string{
		"no confirmation":  {"--tick", "qhash", "--tick", "qtext", "--yes"},
		"size not offered": {"--tick", "qhash", "--tick", "qtext", "--confirm-query-text", "--query-text-size", "300", "--yes"},
	} {
		before := len(d.hits)
		r := o.run(append([]string{"blackbox", "record", "set", "--area", "sql"}, args...)...)
		if r.code != 2 || len(d.hits) != before {
			t.Errorf("%s: exit %d, %d new requests: %+v", name, r.code, len(d.hits)-before, r)
		}
	}
	// Unticking needs no confirmation.
	if r := o.run("blackbox", "record", "set", "--area", "sql", "--untick", "qtext", "--yes"); r.code != 0 {
		t.Errorf("untick: %+v", r)
	}
	if d.writes() != 0 {
		t.Errorf("the write route was called %d times", d.writes())
	}
}
