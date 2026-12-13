package cmdtree

import (
	"strings"
	"testing"
	"time"
)

// GAP-19, GAP-20, GAP-21 (BL-951, BL-1057, BL-1058): the day and hour views, the operation table, the activity filters and the stall minutes,
// through the owner's handler, the MCP bridge and the dashboard's own routes on the demo scenario.

func p4Window(o *owner, days int) []string {
	end := o.now.Add(-time.Hour)
	return []string{"--source", "demo-west", "--start", end.Add(-time.Duration(days) * 24 * time.Hour).Format(time.RFC3339), "--end", end.Format(time.RFC3339)}
}

func TestAuditDailyHourgridAndEndpointDailyOnTheDemo(t *testing.T) {
	o := newOwner(t, nil)
	d := data(t, o.run(append([]string{"audit", "daily", "-o", "json", "--zone", "Europe/Paris"}, p4Window(o, 7)...)...))
	if d["zone"] != "Europe/Paris" || len(d["days"].([]any)) < 7 || d["lowTrafficBelow"] == nil {
		t.Errorf("daily: %v", d)
	}
	if a := lastArgs(o); a["zone"] != "Europe/Paris" || len(a["sourceIds"].([]any)) != 1 || len(a) != 4 {
		t.Errorf("daily args: %v", a)
	}
	g := data(t, o.run(append([]string{"audit", "hourgrid", "-o", "json", "--slow-ms", "500"}, p4Window(o, 3)...)...))
	if g["zone"] != "UTC" || g["slowMs"].(float64) != 500 || len(g["cells"].([]any)) < 72 || int(g["cellCount"].(float64)) != len(g["cells"].([]any)) {
		t.Errorf("hourgrid: zone %v slowMs %v cells %d cellCount %v", g["zone"], g["slowMs"], len(g["cells"].([]any)), g["cellCount"])
	}
	// the endpoint series of an operation the demo has
	id, _ := compareKey(t, o)
	ops := data(t, o.run("audit", "operations", "--result-id", id, "-o", "json", "--limit", "1"))
	first := ops["operations"].([]any)[0].(map[string]any)
	op := first["controller"].(string) + "." + first["action"].(string)
	e := data(t, o.run(append([]string{"audit", "endpoint-daily", "-o", "json", "--operation", op}, p4Window(o, 5)...)...))
	if e["operation"] != op || len(e["days"].([]any)) < 4 {
		t.Errorf("endpoint-daily: %v", e)
	}
	for _, args := range [][]string{{"audit", "daily"}, {"audit", "hourgrid", "--source", "demo-west", "--start", "2026-01-01T00:00:00Z", "--end", "2026-06-01T00:00:00Z"}, {"audit", "daily", "--source", "demo-west", "--start", "2026-01-01T00:00:00Z", "--end", "2026-01-02T00:00:00Z", "--zone", "Local"}} {
		if r := o.run(append(args, "-o", "json")...); r.code == 0 {
			t.Errorf("%v: no error", args)
		}
	}
	if r := o.run(append([]string{"audit", "daily"}, p4Window(o, 3)...)...); r.code != 0 || !strings.Contains(r.out, "REQUESTS") || !strings.Contains(r.out, "Days in UTC") {
		t.Errorf("daily table: %+v", r)
	}
}

func TestAuditOperationsSortAndSlowerScope(t *testing.T) {
	o := newOwner(t, nil)
	id, _ := compareKey(t, o)
	all := data(t, o.run("audit", "operations", "--result-id", id, "-o", "json", "--limit", "100"))
	rows := all["operations"].([]any)
	if len(rows) == 0 || all["sort"] != "events" || all["state"] != "all" {
		t.Fatalf("operations: %v", all)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].(map[string]any)["events"].(float64) < rows[i].(map[string]any)["events"].(float64) {
			t.Errorf("rows not sorted by events at %d", i)
		}
	}
	slower := data(t, o.run("audit", "operations", "--result-id", id, "--state", "slower", "--sort", "p95", "-o", "json", "--limit", "100"))
	for _, r := range slower["operations"].([]any) {
		if d, ok := r.(map[string]any)["p95DeltaMs"].(float64); !ok || d <= 0 {
			t.Errorf("a row that is not slower is in the slower scope: %v", r)
		}
	}
	if int(slower["matchedOperations"].(float64)) > len(rows) {
		t.Errorf("slower holds more than all: %v of %d", slower["matchedOperations"], len(rows))
	}
	if r := o.run("audit", "operations", "--result-id", id, "--sort", "cost"); r.code == 0 {
		t.Error("an unknown sort was accepted")
	}
	groups := data(t, o.run("audit", "groups", "--result-id", id, "--state", "slower", "-o", "json"))
	if groups["matchedGroups"] == nil {
		t.Errorf("groups --state slower: %v", groups)
	}
	if r := o.run("audit", "operations", "--result-id", id); r.code != 0 || !strings.Contains(r.out, "OPERATION") {
		t.Errorf("operations table: %+v", r)
	}
}

func TestAuditActivityOperationAndUserFilters(t *testing.T) {
	o := newOwner(t, nil)
	w := []string{"--source", "demo-west", "--start", o.now.Add(-6 * time.Hour).Format(time.RFC3339), "--end", o.now.Format(time.RFC3339), "-o", "json", "--limit", "100"}
	all := data(t, o.run(append([]string{"audit", "activity"}, w...)...))
	rows := all["rows"].([]any)
	if len(rows) == 0 {
		t.Fatalf("no activity: %v", all)
	}
	row := rows[0].(map[string]any)
	op := row["controller"].(string) + "." + row["action"].(string)
	one := data(t, o.run(append([]string{"audit", "activity", "--operation", op}, w...)...))
	if n := len(one["rows"].([]any)); n == 0 || n > len(rows) {
		t.Errorf("operation filter kept %d of %d", n, len(rows))
	}
	for _, r := range one["rows"].([]any) {
		if m := r.(map[string]any); m["controller"].(string)+"."+m["action"].(string) != op {
			t.Errorf("a call to another API is in the answer: %v", m)
		}
	}
	if a := lastArgs(o); a["operation"] != op {
		t.Errorf("args: %v", a)
	}
	if r := o.run(append([]string{"audit", "activity", "--user-id", "1003"}, w...)...); r.code != 0 {
		t.Errorf("user filter: %+v", r)
	}
	if r := o.run(append([]string{"audit", "activity", "--operation", "bad op"}, w...)...); r.code == 0 {
		t.Error("a malformed operation was accepted")
	}
}

func TestAuditStallMinutesOnTheDemo(t *testing.T) {
	o := newOwner(t, nil)
	// an episode where the demo has activity: the start of one of its calls
	act := data(t, o.run("audit", "activity", "--source", "demo-west", "--start", o.now.Add(-6*time.Hour).Format(time.RFC3339), "--end", o.now.Format(time.RFC3339), "--limit", "5", "-o", "json"))
	rows := act["rows"].([]any)
	if len(rows) == 0 {
		t.Fatalf("no activity on the demo: %v", act)
	}
	at, err := time.Parse(time.RFC3339, rows[0].(map[string]any)["initiatedAt"].(string))
	if err != nil {
		t.Fatal(err)
	}
	start := at.Add(-time.Minute)
	end := at.Add(2 * time.Minute)
	d := data(t, o.run("audit", "stall-minutes", "--source", "demo-west", "--start", start.Format(time.RFC3339), "--end", end.Format(time.RFC3339), "--pm", "5", "--stall-ms", "1000", "-o", "json"))
	if d["minutes"].(float64) < 13 || d["padMinutes"].(float64) != 5 || d["stallMs"].(float64) != 1000 || d["requestsCounted"].(float64) < 1 {
		t.Errorf("stall minutes: %v", d)
	}
	var started float64
	for _, b := range d["buckets"].([]any) {
		started += b.(map[string]any)["started"].(float64)
	}
	if started < 1 {
		t.Errorf("no request started in the window: %v", d["buckets"])
	}
	if a := lastArgs(o); a["padMinutes"] != float64(5) || a["stallMs"] != float64(1000) {
		t.Errorf("args: %v", a)
	}
	// around one record: the id comes from the slowest list, which this owner (identifiers allowed) fills; the dashboard's own record route
	// answers its start and finish and the window is read around them
	cid, _ := compareKey(t, o)
	slow := data(t, o.run("audit", "slowest", "--result-id", cid, "--limit", "1", "-o", "json"))
	srows := slow["rows"].([]any)
	if len(srows) == 0 {
		t.Fatalf("no slowest row on the demo: %v", slow)
	}
	srow := srows[0].(map[string]any)
	id, _ := srow["id"].(string)
	if id == "" {
		t.Fatalf("the slowest row has no id: %v", srow)
	}
	a := data(t, o.run("audit", "stall-minutes", "--source", srow["sourceId"].(string), "--around", id, "--pm", "2", "-o", "json"))
	callStart, _ := time.Parse(time.RFC3339, srow["initiatedAt"].(string))
	ws, _ := time.Parse(time.RFC3339, a["start"].(string))
	we, _ := time.Parse(time.RFC3339, a["end"].(string))
	if a["minutes"].(float64) < 4 || ws.After(callStart) || !we.After(callStart) || a["requestsCounted"].(float64) < 1 {
		t.Errorf("around a record: window %v to %v for a call that started at %v: %v", ws, we, callStart, a)
	}
	if strings.Contains(o.run("audit", "stall-minutes", "--source", srow["sourceId"].(string), "--around", id, "-o", "json").out, id) {
		t.Error("the record id was echoed")
	}
	for _, args := range [][]string{{"--source", "demo-west"}, {"--source", "demo-west", "--start", start.Format(time.RFC3339)}, {"--source", "demo-west", "--start", start.Format(time.RFC3339), "--end", end.Format(time.RFC3339), "--pm", "500"}} {
		if r := o.run(append([]string{"audit", "stall-minutes", "-o", "json"}, args...)...); r.code == 0 {
			t.Errorf("%v: no error", args)
		}
	}
	if r := o.run("audit", "stall-minutes", "--source", "demo-west", "--start", start.Format(time.RFC3339), "--end", end.Format(time.RFC3339), "--stall-ms", "1000"); r.code != 0 || !strings.Contains(r.out, "MINUTE (UTC)") {
		t.Errorf("table: %+v", r)
	}
}
