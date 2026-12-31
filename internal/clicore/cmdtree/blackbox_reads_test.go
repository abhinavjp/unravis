package cmdtree

import (
	"api-audit-explorer/internal/blackbox"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// The four Blackbox read verbs run the MCP tools of the owner. These tests use the real command line, the real handler and the real MCP
// bridge code, over a small fake dashboard: no network and no recorder. The limit state of the bridge is shared by the whole process, so
// the tests give it a clock that only moves forward. These tests are the proof of BL-961 (built, not live-verified: no real recorder was read).

const bbCLIID = "bb-0123456789abcdef01234567"

// bbTick is a clock that moves on a fixed step at every read; with a step of 0 it stands still.
type bbTick struct {
	mu   sync.Mutex
	t    time.Time
	step time.Duration
}

var bbClock = &bbTick{t: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), step: 2 * time.Minute}

func (c *bbTick) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(c.step)
	return c.t
}

// freeze stops the clock for one test, and moves it past every call the test made when it ends.
func (c *bbTick) freeze(t *testing.T) {
	t.Helper()
	c.mu.Lock()
	c.t = c.t.Add(10 * time.Minute)
	c.step = 0
	c.mu.Unlock()
	t.Cleanup(func() {
		c.mu.Lock()
		c.t = c.t.Add(10 * time.Minute)
		c.step = 2 * time.Minute
		c.mu.Unlock()
	})
}

// bbDash is the dashboard side: it answers the three routes the four Blackbox tools may reach, and records what it was asked.
type bbDash struct {
	mu    sync.Mutex
	items []map[string]any
	hits  []string
	body  map[string]string
	serie map[string]any
	// facts is the answer of the facts route (GAP-17).
	facts map[string]any
	// restarting (BL-1049), when set, is the restart state of the Blackbox on this PC.
	restarting map[string]any
	// mongoRemote (BL-1040), when set, is the this-PC mongoAcceptedRemote object.
	mongoRemote map[string]any
	// pcExtra (GAP-31), when set, is merged into the this-PC block.
	pcExtra map[string]any
}

func newBBDash() *bbDash {
	d := &bbDash{body: map[string]string{}}
	d.items = []map[string]any{{
		"id": bbCLIID, "name": "Recorder A", "kind": "url", "location": "http://10.1.2.3:7788", "thisPc": true, "hasKey": true, "addedAt": "2026-11-01T08:00:00Z",
		"state": map[string]any{"state": "running", "label": "Running", "detail": "key ubk-PLANTEDSECRET"}, "stateReason": "",
		"facts": map[string]any{"name": "Recorder A", "host": "SRV01", "version": "1.4.2", "intervalSeconds": 10, "state": "running", "files": 3, "samples": 900, "gaps": 1,
			"firstSample": "2026-11-27T00:00:00Z", "lastSample": "2026-12-01T10:59:50Z", "freePercent": 41.5, "bytes": 123456},
	}}
	d.serie = map[string]any{
		"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "bucketSeconds": 60, "intervalSeconds": 10, "samples": 360,
		"first": "2026-12-01T10:00:00Z", "last": "2026-12-01T10:59:50Z",
		"lines": []any{
			map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "%", "points": [][]float64{{1.7e12, 10, 5, 20}, {1.7e12 + 60000, 30, 25, 40}}},
			map[string]any{"key": "iis.req", "group": "iis", "label": "Requests", "unit": "n", "points": [][]float64{{1.7e12, 7, 7, 7}}},
		},
		"groups":     []any{map[string]any{"group": "host", "read": 360, "missing": 0, "slow": 0, "busy": 0, "partial": 0}, map[string]any{"group": "iis", "read": 300, "missing": 60}},
		"processes":  []any{map[string]any{"name": "w3wp", "peakCpuPct": 12.5, "cpu": [][]float64{{1.7e12, 1, 0, 2}}}},
		"eventIds":   []any{map[string]any{"channel": 1, "eventId": 1000, "level": 2, "count": 4}},
		"dumps":      []any{map[string]any{"name": "a.dmp", "size": 100, "mtime": "2026-12-01T10:30:00Z", "target": "w3wp"}},
		"gaps":       []any{map[string]any{"from": "2026-12-01T10:10:00Z", "to": "2026-12-01T10:11:00Z", "seconds": 60, "cause": "stopped"}},
		"hostBreaks": []any{},
		"markers": []any{map[string]any{"t": "2026-12-01T10:05:00Z", "kind": "restart", "detail": "ubk-PLANTEDSECRET"},
			map[string]any{"t": "2026-12-01T10:06:00Z", "kind": "restart", "detail": "after-crash"}},
		"read":  map[string]any{"files": 3, "samples": 360, "torn": 0},
		"state": map[string]any{"state": "running", "label": "Running"},
	}
	return d
}

func (d *bbDash) hitCount() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.hits) }

func (d *bbDash) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	key := r.Method + " " + r.URL.Path
	d.mu.Lock()
	d.hits = append(d.hits, key)
	d.body[key] = string(b)
	items, serie, restarting, facts := d.items, d.serie, d.restarting, d.facts
	d.mu.Unlock()
	if restarting != nil {
		restart := map[string]any{"state": "restarting", "label": "Applying your change", "tone": "idle"}
		items = append([]map[string]any(nil), items...)
		items[0] = map[string]any{}
		for k, v := range d.items[0] {
			items[0][k] = v
		}
		items[0]["state"], items[0]["restarting"] = restart, restarting
	}
	var out any
	switch key {
	case "GET /api/blackbox":
		list := map[string]any{"items": items, "canPack": true}
		pc := map[string]any{}
		if restarting != nil {
			pc["restarting"] = restarting
		}
		if d.mongoRemote != nil {
			pc["mongoAcceptedRemote"] = d.mongoRemote
		}
		for k, v := range d.pcExtra {
			pc[k] = v
		}
		if len(pc) > 0 {
			list["thisPc"] = pc
		}
		out = list
	case "POST /api/blackbox/" + bbCLIID + "/check":
		out = items[0]
	case "POST /api/blackbox/" + bbCLIID + "/series":
		out = serie
	case "POST /api/blackbox/" + bbCLIID + "/facts":
		if facts == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out = facts
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func newBBOwner(t *testing.T, d *bbDash) *owner {
	t.Helper()
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	return newOwner(t, clisrv.MCPBackend(bridge))
}

const (
	bbStart = "2026-12-01T10:00:00Z"
	bbEnd   = "2026-12-01T11:00:00Z"
)

func TestBlackboxStatusLists(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"ID", "NAME", "STATE", bbCLIID, "Recorder A", "Running", "900", "2026-12-01T10:59:50Z", "41.5"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	for _, secret := range []string{"ubk-PLANTEDSECRET", "10.1.2.3", "SRV01"} {
		if strings.Contains(r.out, secret) {
			t.Errorf("table shows %q:\n%s", secret, r.out)
		}
	}
	j := o.run("blackbox", "status", "-o", "json")
	got := data(t, j)
	items, _ := got["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != bbCLIID || got["note"] == nil {
		t.Fatalf("json: %v", got)
	}
	if strings.Contains(j.out, "ubk-PLANTEDSECRET") || strings.Contains(j.out, "10.1.2.3") || strings.Contains(j.out, "location") {
		t.Errorf("json carries a host identifier: %s", j.out)
	}
	op := o.opsSeen()
	if last := op[len(op)-1]; last["op"] != "blackbox.status" {
		t.Errorf("op: %v", last)
	}
}

func TestBlackboxStatusOne(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status", "--id", bbCLIID)
	if r.code != 0 || !strings.Contains(r.out, bbCLIID) {
		t.Fatalf("%+v", r)
	}
	// One check, then (for the recorder on this PC) one read of the list for the this-PC block its cards are built from.
	if len(d.hits) == 0 || d.hits[0] != "POST /api/blackbox/"+bbCLIID+"/check" {
		t.Errorf("hits %v", d.hits)
	}
}

func TestBlackboxStatusNoneSaved(t *testing.T) {
	d := newBBDash()
	d.items = []map[string]any{}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 || !strings.Contains(r.out, "No Blackbox is saved yet") {
		t.Fatalf("%+v", r)
	}
	j := data(t, o.run("blackbox", "status", "--json"))
	if items, ok := j["items"].([]any); !ok || len(items) != 0 {
		t.Errorf("json: %v", j)
	}
}

func TestBlackboxSeriesReads(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--group", "processes", "--points", "30")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// the group filter is the tool's: the iis line is not asked for, so it is not shown; the process list is
	for _, want := range []string{"cpu", "CPU", "MIN", "AVG", "MAX", "w3wp", "12.5", "Coverage per group"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "iis.req") || strings.Contains(r.out, "ubk-PLANTEDSECRET") {
		t.Errorf("table shows what was not asked for:\n%s", r.out)
	}
	if got := d.body["POST /api/blackbox/"+bbCLIID+"/series"]; !strings.Contains(got, `"points":30`) {
		t.Errorf("the dashboard was asked %q", got)
	}
	j := data(t, o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "-o", "json"))
	lines, _ := j["lines"].([]any)
	if len(lines) != 1 || lines[0].(map[string]any)["key"] != "cpu" || j["truncated"] != false {
		t.Errorf("json: %v", j)
	}
	if got := d.body["POST /api/blackbox/"+bbCLIID+"/series"]; !strings.Contains(got, `"points":60`) {
		t.Errorf("the default points are not 60: %q", got)
	}
}

// The same arguments as one JSON object, from the input, give the same answer as the flags.
func TestBlackboxSeriesFromARequest(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	body := `{"id":"` + bbCLIID + `","start":"` + bbStart + `","end":"` + bbEnd + `","groups":["host"],"points":10}`
	r := runOn(t, o.attacher(), body, nil, "blackbox", "series", "--request", "-", "--json")
	j := data(t, r)
	if lines, _ := j["lines"].([]any); len(lines) != 1 {
		t.Errorf("json: %v", j)
	}
}

func TestBlackboxEventsReads(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Event ids", "1000", "Crash dumps", "a.dmp", "Gaps in the recording", "stopped", "Markers", "restart", "MEANING", "The earlier run did not stop cleanly"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "ubk-PLANTEDSECRET") {
		t.Errorf("table shows marker detail:\n%s", r.out)
	}
	j := data(t, o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--json"))
	if ids, _ := j["eventIds"].([]any); len(ids) != 1 {
		t.Errorf("json: %v", j)
	}
	if got := d.body["POST /api/blackbox/"+bbCLIID+"/series"]; !strings.Contains(got, `"points":1`) {
		t.Errorf("events asks for one point: %q", got)
	}
}

func TestBlackboxEventsNothingRecorded(t *testing.T) {
	d := newBBDash()
	d.serie = map[string]any{"start": bbStart, "end": bbEnd, "state": map[string]any{"state": "running", "label": "Running"}}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 || !strings.Contains(r.out, "Nothing was recorded") || !strings.Contains(r.out, "service changes") {
		t.Fatalf("%+v", r)
	}
	// A cut list is never "nothing recorded": the line that says it was cut still prints.
	d.serie["serviceChanges"] = []any{}
	d.serie["serviceChangesTruncated"] = true
	r = o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 || strings.Contains(r.out, "Nothing was recorded") || !strings.Contains(r.out, "The service changes were cut at 100") {
		t.Errorf("a cut service list:\n%s", r.out)
	}
}

// BL-1008 P-13: events prints the changes of the watched Windows services as a table, in words, and a window that holds only a
// service change is not "nothing recorded".
func TestBlackboxServiceChangesPrint(t *testing.T) {
	d := newBBDash()
	d.serie = map[string]any{"start": bbStart, "end": bbEnd, "state": map[string]any{"state": "running", "label": "Running"},
		"serviceChanges": []any{
			map[string]any{"t": "2026-12-01T10:20:00Z", "service": "W3SVC", "state": 1, "from": 4, "restart": false, "exitCode": 1067},
			map[string]any{"t": "2026-12-01T10:30:00Z", "service": "W3SVC", "state": 4, "from": 1, "restart": true},
			map[string]any{"t": "2026-12-01T10:40:00Z", "service": "MSSQLSERVER", "state": 1, "exitCode": 0},
			// A name a hand-edited recording could hold: the tool drops it, so the table never shows it.
			map[string]any{"t": "2026-12-01T10:45:00Z", "service": `C:\PLANTED_BINARY_PATH`, "state": 1}, // winok: a hostile name string, never opened
		},
		"serviceChangesTruncated": true}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if strings.Contains(r.out, "Nothing was recorded") {
		t.Errorf("a window with service changes reads as nothing recorded:\n%s", r.out)
	}
	for _, want := range []string{"Service changes:", "TIME", "SERVICE", "CHANGED TO", "RESTART", "RECORD ID",
		"2026-12-01T10:20:00Z", "stopped, was running, exit code 1067", "running, was stopped", "exit code 0 (a normal stop)",
		"The service changes were cut at 100"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	rows := map[string][]string{}
	for _, l := range strings.Split(r.out, "\n") {
		if f := strings.Fields(l); len(f) > 1 && strings.HasPrefix(f[0], "2026-12-01T10:") {
			rows[f[0]] = f
		}
	}
	for at, restart := range map[string]string{"2026-12-01T10:20:00Z": "no", "2026-12-01T10:30:00Z": "yes", "2026-12-01T10:40:00Z": "-"} {
		f := rows[at]
		if len(f) < 3 || !slices.Contains(f, restart) || !strings.HasPrefix(f[len(f)-1], bbCLIID+":servicechange:"+at) {
			t.Errorf("the change at %s is %v, want RESTART %s and a record id", at, f, restart)
		}
	}
	if strings.Contains(r.out, "PLANTED") {
		t.Errorf("table shows a name that is not a service name:\n%s", r.out)
	}
	j := data(t, o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "-o", "json"))
	if ch, _ := j["serviceChanges"].([]any); len(ch) != 3 || j["serviceChangesTruncated"] != true {
		t.Errorf("json: %v / %v", j["serviceChanges"], j["serviceChangesTruncated"])
	}
	// The --help names every column of the new table in its Output text.
	help := o.run("blackbox", "events", "--help").out
	for _, col := range bbServiceChangeHeader {
		for _, word := range strings.Fields(col) {
			if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(help[strings.Index(help, "Output:"):]) {
				t.Errorf("events --help does not name the column word %q", word)
			}
		}
	}
	for _, jargon := range []string{"SCM", "PID"} {
		if strings.Contains(help, jargon) {
			t.Errorf("events --help says %q", jargon)
		}
	}
}

// BL-1008 P-13 (REQ-026): series prints the services group's notes under the lines, each only when it has a name.
func TestBlackboxServiceNotesPrint(t *testing.T) {
	d := newBBDash()
	d.serie["lines"] = []any{map[string]any{"key": "services.W3SVC.state", "group": "services", "label": "IIS web sites (W3SVC)", "unit": "state", "points": [][]float64{{1.7e12, 2.5, 1, 4}, {1.7e12 + 60000, 4, 4, 4}}}}
	d.serie["serviceNotes"] = map[string]any{"notFound": []string{"MyAddedSvc", `NT AUTHORITY\PLANTED_SID`}, "leftOut": []string{"ZzLeftOutSvc", "YyLeftOutSvc"}} // winok: a hostile name string
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "services")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"services.W3SVC.state", "Added, not found on this host: MyAddedSvc.", "Left out (more than 16 matched): ZzLeftOutSvc, YyLeftOutSvc."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("series lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "PLANTED") {
		t.Errorf("series shows a name that is not a service name:\n%s", r.out)
	}
	if strings.Index(r.out, "Added, not found") < strings.Index(r.out, "services.W3SVC.state") {
		t.Errorf("the notes are not under the lines:\n%s", r.out)
	}
	// A state line gives every number its word (MIN, MAX, LAST) and no average, since an average of states is no state.
	var stateRow []string
	for _, l := range strings.Split(r.out, "\n") {
		if strings.HasPrefix(l, "services.W3SVC.state") && stateRow == nil { // the first is the line's row, later ones its missing stretches
			stateRow = strings.Fields(l)
		}
	}
	if got := strings.Join(stateRow, " "); !strings.Contains(got, "state 2 1 stopped - 4 running 4 running") || strings.Contains(got, "3.25") {
		t.Errorf("state line row: %q", got)
	}
	j := data(t, o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "services", "-o", "json"))
	if ls, _ := j["lines"].([]any); len(ls) != 1 || jsonText(ls[0].(map[string]any)["points"]) != "[[1700000000000,2.5,1,4],[1700000060000,4,4,4]]" {
		t.Errorf("json lines changed: %v", j["lines"])
	}
	// An empty list prints no line; without the services group there are no notes at all.
	d.serie["serviceNotes"] = map[string]any{"leftOut": []string{"ZzLeftOutSvc"}}
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "services")
	if strings.Contains(r.out, "Added, not found") || !strings.Contains(r.out, "Left out (more than 16 matched): ZzLeftOutSvc.") {
		t.Errorf("one list:\n%s", r.out)
	}
	r = o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host")
	if strings.Contains(r.out, "Left out") {
		t.Errorf("notes without the services group:\n%s", r.out)
	}
	help := o.run("blackbox", "series", "--help").out
	for _, want := range []string{"--group services", "never a path, command line or account", "a very fast restart can be missed", "Added, not found on this host", "Left out (more than 16 matched)", "text written by the monitored host"} {
		if !strings.Contains(help, want) {
			t.Errorf("series --help lacks %q", want)
		}
	}
	for _, jargon := range []string{"SCM", "PID"} {
		if strings.Contains(help, jargon) {
			t.Errorf("series --help says %q", jargon)
		}
	}
}

// Every failure has the code the MCP tool gives, and none of them is retryable.
func TestBlackboxReadErrors(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	t0 := func(args ...string) []string { return args }
	cases := []struct {
		name string
		args []string
		code int
		err  string
	}{
		{"bad id", t0("blackbox", "status", "--id", "bb-short"), 2, "INVALID_ARGUMENT"},
		{"uppercase id", t0("blackbox", "status", "--id", "BB-0123456789ABCDEF01234567"), 2, "INVALID_ARGUMENT"},
		{"unknown id", t0("blackbox", "status", "--id", "bb-ffffffffffffffffffffffff"), 5, "NOT_FOUND"},
		{"end before start", t0("blackbox", "events", "--id", bbCLIID, "--start", bbEnd, "--end", bbStart), 2, "INVALID_ARGUMENT"},
		{"window over 24 hours", t0("blackbox", "events", "--id", bbCLIID, "--start", "2026-12-01T00:00:00Z", "--end", "2026-12-02T00:00:01Z"), 2, "INVALID_ARGUMENT"},
		{"unknown group", t0("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "nope"), 2, "INVALID_ARGUMENT"},
		{"five groups", t0("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--group", "http", "--group", "iis", "--group", "tcp", "--group", "vm"), 2, "INVALID_ARGUMENT"},
		{"points over 120", t0("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--points", "121"), 2, "INVALID_ARGUMENT"},
		{"points zero", t0("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "--points", "0"), 2, "INVALID_ARGUMENT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := d.hitCount()
			r := o.run(append(tc.args, "--json")...)
			if r.code == 0 {
				t.Fatalf("exit 0: %+v", r)
			}
			if tc.code != 0 && r.code != tc.code {
				t.Errorf("exit %d, want %d: %+v", r.code, tc.code, r)
			}
			if got := errCode(t, r); got != tc.err {
				t.Errorf("code %q, want %q: %+v", got, tc.err, r)
			}
			if strings.Contains(r.out+r.err, "PLANTED") {
				t.Errorf("leaks: %+v", r)
			}
			if tc.err == "INVALID_ARGUMENT" && d.hitCount() != before {
				t.Errorf("an invalid request reached the dashboard")
			}
		})
	}
}

func TestBlackboxReadsNeedTheirFlags(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	for _, args := range [][]string{
		{"blackbox", "series", "--start", bbStart, "--end", bbEnd, "--group", "host"},
		{"blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd},
		{"blackbox", "series", "--id", bbCLIID, "--end", bbEnd, "--group", "host"},
		{"blackbox", "events", "--id", bbCLIID, "--start", bbStart},
		{"blackbox", "events", "--start", bbStart, "--end", bbEnd},
		{"blackbox", "events", "--id", bbCLIID, "--start", "yesterday", "--end", bbEnd},
		{"blackbox", "status", "--id", ""},
		{"blackbox", "status", "extra"},
	} {
		r := o.run(append(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

// A dashboard that answers a null list (no Blackbox saved) is an empty list, not a failure.
func TestBlackboxStatusNullList(t *testing.T) {
	d := newBBDash()
	d.items = nil
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 || !strings.Contains(r.out, "No Blackbox is saved yet") {
		t.Fatalf("%+v", r)
	}
}

// At most 6 Blackbox calls a minute, whichever verb makes them: the limit is the bridge's, so it is the same for the CLI and the MCP.
func TestBlackboxReadsAreRateLimited(t *testing.T) {
	bbClock.freeze(t)
	d := newBBDash()
	o := newBBOwner(t, d)
	for i := 0; i < 6; i++ {
		if r := o.run("blackbox", "status", "--id", bbCLIID, "--json"); r.code != 0 {
			t.Fatalf("call %d: %+v", i+1, r)
		}
	}
	r := o.run("blackbox", "events", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--json")
	if r.code != 3 || errCode(t, r) != "OWNER_BUSY" {
		t.Fatalf("the 7th call: %+v", r)
	}
	// The first call also read the list once (the this-PC block of its cards); that read is part of the call and is cached for the rest.
	if d.hitCount() != 7 {
		t.Errorf("the dashboard saw %d calls, want 7", d.hitCount())
	}
	if e := decode(t, r.err+r.out)["error"].(map[string]any); e["retryable"] != false {
		t.Errorf("error: %v", e)
	}
	// a minute later the window has moved on
	bbClock.mu.Lock()
	bbClock.t = bbClock.t.Add(2 * time.Minute)
	bbClock.mu.Unlock()
	if r := o.run("blackbox", "status", "--id", bbCLIID, "--json"); r.code != 0 {
		t.Errorf("after the minute: %+v", r)
	}
}

// The events table names the provider and its meaning from the recorder's fixed table by code, and shows "-" for an older recording.
func TestBlackboxEventsTableShowsSourceAndMeaning(t *testing.T) {
	data := []byte(`{"start":"2026-12-01T10:00:00Z","end":"2026-12-01T11:00:00Z","eventIds":[` +
		`{"recordId":"r1","channel":1,"provider":64,"providerName":"forged","eventId":129,"level":3,"count":5},` +
		`{"recordId":"r2","channel":1,"eventId":41,"level":1,"count":1}],"dumps":[],"gaps":[],"markers":[],"hostBreaks":[]}`)
	var b strings.Builder
	if err := blackboxEventsTable(&b, data); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "SOURCE") || !strings.Contains(out, "MEANING") || !strings.Contains(out, "storvsc") || !strings.Contains(out, "reset") {
		t.Fatalf("table:\n%s", out)
	}
	if strings.Contains(out, "forged") {
		t.Fatalf("the source came from the answer's text:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "r2") && !strings.Contains(l, " - ") {
			t.Fatalf("older row has no '-' source: %q", l)
		}
	}
}

// R-09: the storage-reset reading states its limit where it is shown, also when nothing was recorded (silence is not "no resets").
func TestBlackboxEventsTableStatesTheStorageResetLimit(t *testing.T) {
	for _, data := range []string{
		`{"start":"2026-12-01T10:00:00Z","end":"2026-12-01T11:00:00Z","eventIds":[{"recordId":"r1","channel":1,"provider":64,"eventId":129,"level":3,"count":5}],"dumps":[],"gaps":[],"markers":[],"hostBreaks":[]}`,
		`{"start":"2026-12-01T10:00:00Z","end":"2026-12-01T11:00:00Z","eventIds":[],"dumps":[],"gaps":[],"markers":[],"hostBreaks":[]}`,
	} {
		var b strings.Builder
		if err := blackboxEventsTable(&b, []byte(data)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), blackbox.EventsStorageResetNote()) {
			t.Fatalf("no storage-reset limit:\n%s", b.String())
		}
	}
}

// jsonText is v as compact JSON, for comparing what the JSON output holds.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// BL-1008f: the coverage table says in how many samples the recorder said a group does not apply on this server, in its own
// column, and the help names it.
func TestBL1008fSeriesPrintsAbsent(t *testing.T) {
	d := newBBDash()
	d.serie["groups"] = []any{map[string]any{"group": "services", "read": 0, "missing": 0, "slow": 0, "busy": 0, "partial": 0, "absent": 240}}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "services")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var head, row []string
	for _, l := range strings.Split(r.out, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && f[0] == "GROUP" && slices.Contains(f, "READ") {
			head = f
		}
		if len(f) > 0 && f[0] == "services" && head != nil && row == nil {
			row = f
		}
	}
	if i := slices.Index(head, "ABSENT"); i < 0 || len(row) <= i || row[i] != "240" {
		t.Fatalf("coverage table without ABSENT 240: head %v row %v\n%s", head, row, r.out)
	}
	if help := o.run("blackbox", "series", "--help").out; !strings.Contains(help, "none of the watched Windows services is installed") {
		t.Errorf("series --help does not say what ABSENT means")
	}
}
