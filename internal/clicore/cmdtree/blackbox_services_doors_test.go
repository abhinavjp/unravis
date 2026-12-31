package cmdtree

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// BL-1008 P-13 (REQ-014, REQ-012, REQ-026): one recording on disk of a Windows service that stopped and started again, read through
// the app's own series route, the MCP tools and the command line with -o json, gives the same lines, the same changes and the same
// notes; the command line schema files and the Code mode typing name the same fields.

const (
	svcDoorSamples = 120 // 30 seconds apart: one hour from opsFixT0
	svcDoorStopAt  = 40  // W3SVC is stopped from this reading
	svcDoorUpAt    = 60  // and running again from this one
	svcDoorAdded   = "MyAddedSvc"
	svcDoorLeft    = "ZzLeftOutSvc"
)

// svcDoorRecording writes the recording with the recorder's own store, as the services group writes its block.
func svcDoorRecording(t *testing.T) string {
	t.Helper()
	dir, now := t.TempDir(), opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 30, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	stoppedAt, upAt := opsFixT0.Add(svcDoorStopAt*30*time.Second), opsFixT0.Add(svcDoorUpAt*30*time.Second)
	exit := uint32(1067)
	for i := range svcDoorSamples {
		now = opsFixT0.Add(time.Duration(i*30) * time.Second)
		w3 := blackbox.ServiceRow{Name: "W3SVC", State: blackbox.ServiceRunning}
		switch {
		case i >= svcDoorUpAt:
			w3.Restarts, w3.ChangedAt = 1, &upAt
		case i >= svcDoorStopAt:
			w3.State, w3.ChangedAt, w3.ExitCode = blackbox.ServiceStopped, &stoppedAt, &exit
		}
		g := &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{w3, {Name: "MSSQLSERVER", State: blackbox.ServiceRunning}}, NotFound: []string{svcDoorAdded}}
		if i == svcDoorSamples-1 {
			g.LeftOut, g.Truncated = []string{svcDoorLeft}, true
		}
		cpu := 25.0
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu, Services: g}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// svcDoorLines are the key and unit of every line of the group services, in order.
func svcDoorLines(t *testing.T, raw []byte) [][2]string {
	t.Helper()
	var d struct {
		Lines []struct{ Key, Group, Unit string } `json:"lines"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v: %.300s", err, raw)
	}
	var out [][2]string
	for _, l := range d.Lines {
		if l.Group == "services" {
			out = append(out, [2]string{l.Key, l.Unit})
		}
	}
	return out
}

// svcDoorField takes one field out of a JSON object, as JSON, so two doors compare byte for byte after decoding the same way.
func svcDoorField(t *testing.T, raw []byte, field string) any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%v: %.300s", err, raw)
	}
	return m[field]
}

func TestServicesDoorsAgree(t *testing.T) {
	dir := svcDoorRecording(t)
	dash, id := rankDash(t, dir)
	o := newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))))
	bridge := mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	from, to := opsFixT0.Format(time.RFC3339), opsFixT0.Add(time.Hour).Format(time.RFC3339)
	window := `"start":"` + from + `","end":"` + to + `"`

	// The server: the app's series route, as the series tool asks it (60 points) and as the events tool asks it (one point, rows).
	route := dashPost(dash, "/api/blackbox/"+id+"/series", `{`+window+`,"points":60}`)
	routeEv := dashPost(dash, "/api/blackbox/"+id+"/series", `{`+window+`,"points":1,"rows":true}`)
	if route.Code != http.StatusOK || routeEv.Code != http.StatusOK {
		t.Fatalf("route %d %s / %d %s", route.Code, route.Body, routeEv.Code, routeEv.Body)
	}
	// The MCP tools.
	call := func(tool, args string) []byte {
		t.Helper()
		res, err := bridge.Call(context.Background(), tool, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		raw, _ := json.Marshal(res)
		return raw
	}
	mcpSeries := call("blackbox_get_series", `{"id":"`+id+`",`+window+`,"groups":["services"]}`)
	mcpEvents := call("blackbox_get_events", `{"id":"`+id+`",`+window+`}`)
	// The command line, -o json, through the same bridge code.
	cliSeries, _ := json.Marshal(data(t, o.run("blackbox", "series", "--id", id, "--start", from, "--end", to, "--group", "services", "-o", "json")))
	cliEvents, _ := json.Marshal(data(t, o.run("blackbox", "events", "--id", id, "--start", from, "--end", to, "-o", "json")))

	// The same lines and units.
	want := [][2]string{{"services.MSSQLSERVER.state", "state"}, {"services.W3SVC.state", "state"}, {"services.MSSQLSERVER.restarts", "count"}, {"services.W3SVC.restarts", "count"}}
	for door, raw := range map[string][]byte{"series route": route.Body.Bytes(), "MCP series": mcpSeries, "CLI series": cliSeries} {
		if got := svcDoorLines(t, raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the services lines are %v, want %v", door, got, want)
		}
	}

	// The same notes.
	wantNotes := map[string]any{"notFound": []any{svcDoorAdded}, "leftOut": []any{svcDoorLeft}}
	for door, raw := range map[string][]byte{"series route": route.Body.Bytes(), "MCP series": mcpSeries, "CLI series": cliSeries} {
		if got := svcDoorField(t, raw, "serviceNotes"); !reflect.DeepEqual(got, wantNotes) {
			t.Errorf("%s: serviceNotes is %v, want %v", door, got, wantNotes)
		}
	}

	// The same changes, with the same record ids and the same count.
	appCh, _ := svcDoorField(t, routeEv.Body.Bytes(), "serviceChanges").([]any)
	if len(appCh) != 2 {
		t.Fatalf("the app lists %d changes, want 2 (the stop and the start): %v", len(appCh), appCh)
	}
	stop, up := appCh[0].(map[string]any), appCh[1].(map[string]any)
	stoppedAt := opsFixT0.Add(svcDoorStopAt * 30 * time.Second).Format(time.RFC3339)
	if stop["service"] != "W3SVC" || stop["state"] != 1.0 || stop["from"] != 4.0 || stop["restart"] != false || stop["exitCode"] != 1067.0 || stop["t"] != stoppedAt {
		t.Errorf("the stop is %v", stop)
	}
	if up["service"] != "W3SVC" || up["state"] != 4.0 || up["from"] != 1.0 || up["restart"] != true || up["exitCode"] != nil {
		t.Errorf("the start is %v", up)
	}
	for _, c := range appCh {
		if rid, _ := c.(map[string]any)["recordId"].(string); !strings.HasPrefix(rid, id+":servicechange:") {
			t.Errorf("the app's record id is %q", rid)
		}
	}
	for door, raw := range map[string][]byte{"MCP events": mcpEvents, "CLI events": cliEvents} {
		if got := svcDoorField(t, raw, "serviceChanges"); !reflect.DeepEqual(got, any(appCh)) {
			t.Errorf("%s: serviceChanges differ:\n %v\n app %v", door, got, appCh)
		}
		if got := svcDoorField(t, raw, "serviceChangesTruncated"); got != false {
			t.Errorf("%s: serviceChangesTruncated is %v", door, got)
		}
	}

	// The command line's table names the same changes by the same record ids, and the notes under the lines.
	table := o.run("blackbox", "events", "--id", id, "--start", from, "--end", to)
	for _, c := range appCh {
		if rid := c.(map[string]any)["recordId"].(string); !strings.Contains(table.out, rid) {
			t.Errorf("the events table lacks %s:\n%s", rid, table.out)
		}
	}
	if !strings.Contains(table.out, "stopped, was running, exit code 1067") {
		t.Errorf("the events table does not say the stop in words:\n%s", table.out)
	}
	lines := o.run("blackbox", "series", "--id", id, "--start", from, "--end", to, "--group", "services")
	for _, w := range []string{"services.W3SVC.state", "Added, not found on this host: " + svcDoorAdded + ".", "Left out (more than 16 matched): " + svcDoorLeft + "."} {
		if !strings.Contains(lines.out, w) {
			t.Errorf("the series table lacks %q:\n%s", w, lines.out)
		}
	}

	// The command line schema files describe what the command prints.
	for op, field := range map[string]string{"blackbox.series": "serviceNotes", "blackbox.events": "serviceChanges"} {
		schema, ok := clicore.NativeSchema(op)
		if !ok {
			t.Fatalf("no schema %s", op)
		}
		props := schema["output"].(map[string]any)["properties"].(map[string]any)
		p, ok := props[field].(map[string]any)
		if !ok {
			t.Fatalf("%s: the output has no %s", op, field)
		}
		raw := cliSeries
		if op == "blackbox.events" {
			raw = cliEvents
		}
		if bad := schemaProblems(p, svcDoorField(t, raw, field), field); len(bad) != 0 {
			t.Errorf("%s: %v", op, bad)
		}
	}

	// The Code mode typing names every field the doors give, and no other.
	dts, err := os.ReadFile(filepath.Join("..", "..", "codemode", "bindings", "testdata", "unravis.d.ts")) // winok: the generated typing, read for its words
	if err != nil {
		t.Fatal(err)
	}
	for typ, sample := range map[string]map[string]any{"BlackboxServiceChange": stop, "BlackboxServiceNotes": wantNotes} {
		block := regexp.MustCompile(`(?s)type ` + typ + ` = \{(.*?)\n  \};`).FindSubmatch(dts)
		if block == nil {
			t.Fatalf("the Code mode typing has no %s", typ)
		}
		var typed []string
		for _, m := range regexp.MustCompile(`(?m)^    (\w+)\??:`).FindAllSubmatch(block[1], -1) {
			typed = append(typed, string(m[1]))
		}
		var given []string
		for k := range sample {
			given = append(given, k)
		}
		sort.Strings(typed)
		sort.Strings(given)
		if !slices.Equal(typed, given) {
			t.Errorf("the Code mode typing %s has %v, the doors give %v", typ, typed, given)
		}
	}
	for _, w := range []string{"serviceChanges?: BlackboxServiceChange[];", "serviceNotes?: BlackboxServiceNotes;"} {
		if !strings.Contains(string(dts), w) {
			t.Errorf("the Code mode typing lacks %q", w)
		}
	}
}

// BL-1008f: a recorder that found none of the watched services names the group in each sample's absent list. Written with the
// recorder's own store and read through the app's series route, the MCP tool and the command line with -o json, every door gives
// the same count, and the command line schema and the Code mode typing name the field.
func TestBL1008fAbsentDoorsAgree(t *testing.T) {
	dir, now := t.TempDir(), opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 30, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	const n = 40
	for i := range n {
		now = opsFixT0.Add(time.Duration(i*30) * time.Second)
		cpu := 12.0
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu, Absent: []string{"services"}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	dash, id := rankDash(t, dir)
	o := newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))))
	bridge := mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	from, to := opsFixT0.Format(time.RFC3339), opsFixT0.Add(time.Hour).Format(time.RFC3339)
	route := dashPost(dash, "/api/blackbox/"+id+"/series", `{"start":"`+from+`","end":"`+to+`","points":60}`)
	if route.Code != http.StatusOK {
		t.Fatalf("route %d %s", route.Code, route.Body)
	}
	res, err := bridge.Call(context.Background(), "blackbox_get_series", json.RawMessage(`{"id":"`+id+`","start":"`+from+`","end":"`+to+`","groups":["services"]}`))
	if err != nil {
		t.Fatal(err)
	}
	mcpRaw, _ := json.Marshal(res)
	cliRaw, _ := json.Marshal(data(t, o.run("blackbox", "series", "--id", id, "--start", from, "--end", to, "--group", "services", "-o", "json")))
	absentOf := func(raw []byte) any {
		gs, _ := svcDoorField(t, raw, "groups").([]any)
		for _, g := range gs {
			if m, _ := g.(map[string]any); m["group"] == "services" {
				return m["absent"]
			}
		}
		return nil
	}
	for door, raw := range map[string][]byte{"series route": route.Body.Bytes(), "MCP series": mcpRaw, "CLI series": cliRaw} {
		if got := absentOf(raw); got != float64(n) {
			t.Errorf("%s: services absent is %v, want %d", door, got, n)
		}
	}
	schema, ok := clicore.NativeSchema("blackbox.series")
	if !ok {
		t.Fatal("no schema blackbox.series")
	}
	items := schema["output"].(map[string]any)["properties"].(map[string]any)["groups"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	if _, ok := items["absent"]; !ok {
		t.Error("the command line schema of groups[] has no absent")
	}
	dts, err := os.ReadFile(filepath.Join("..", "..", "codemode", "bindings", "testdata", "unravis.d.ts")) // winok: the generated typing, read for its words
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?s)type BlackboxCover = \{[^}]*absent\?: number;`).Match(dts) {
		t.Error("the Code mode typing of BlackboxCover has no absent")
	}
}
