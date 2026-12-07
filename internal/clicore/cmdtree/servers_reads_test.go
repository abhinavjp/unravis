package cmdtree

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// BL-952: the three Servers read verbs run the MCP tools servers_list, servers_browse and servers_plan of the owner. These tests use the
// real command line, the real handler and the real MCP bridge code, over a small fake dashboard: no network, no sealed registry, no Salt
// master and no real server. They prove the verbs on a fake route; nothing here was read from a real server (built, not live-verified).

const srvCLIID = "srv-0123456789abcdef01234567"

// Folders of the monitored server are opaque text sent to a fake dashboard: nothing here opens them on this PC's disk.
const (
	srvWinDir  = `C:\inetpub\logs` // winok: opaque text for a fake route, never a path on this machine
	srvUnixDir = "/var/blackbox"   // winok: opaque text for a fake route, never a path on this machine
)

// srvDash is the dashboard side: it answers the three Servers routes the tools may reach, and records what it was asked.
type srvDash struct {
	mu      sync.Mutex
	items   []map[string]any
	hits    []string
	body    map[string]string
	status  int    // when set, every route answers it
	reason  string // with this reason in the failure body
	problem string
	nFiles  int
}

func newSrvDash() *srvDash {
	d := &srvDash{body: map[string]string{}, nFiles: 2}
	d.items = []map[string]any{{
		"id": srvCLIID, "name": "UK-01", "host": "uk01.example.test", "port": 22, "os": "linux",
		"user": "PLANTED-USER", "auth": "key", "hasSecret": true, "secret": "sealed:v1:PLANTED", "hostKey": "SHA256:PLANTEDFINGERPRINT",
		"hostKeyPinnedAt": "2026-11-20T09:00:00Z", "transports": []string{"ssh", "salt"}, "minionIds": []string{"web1", "web2"}, "saltSudo": true,
		"folders":      map[string][]string{"iis": {srvWinDir}, "blackbox": {srvUnixDir}},
		"blackboxAddr": "10.9.8.7:7788", "blackboxId": "PLANTED-BBKEY", "addedAt": "2026-11-01T08:00:00Z", "running": "",
	}}
	return d
}

func (d *srvDash) hitCount() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.hits) }

func (d *srvDash) files() []any {
	out := make([]any, 0, d.nFiles)
	for i := 0; i < d.nFiles; i++ {
		out = append(out, map[string]any{"name": "u_ex" + string(rune('a'+i)) + ".log", "size": 1536 * (i + 1), "mtime": "2026-12-01T10:00:00Z"})
	}
	return out
}

func (d *srvDash) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	key := r.Method + " " + r.URL.Path
	d.mu.Lock()
	d.hits = append(d.hits, key)
	d.body[key] = string(b)
	items, status, reason, problem := d.items, d.status, d.reason, d.problem
	d.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "PLANTED driver text 10.9.8.7", "reason": reason})
		return
	}
	var out any
	switch key {
	case "GET /api/servers":
		out = map[string]any{"items": items}
	case "POST /api/servers/" + srvCLIID + "/browse":
		out = map[string]any{"dir": srvWinDir, "files": d.files()}
	case "POST /api/servers/" + srvCLIID + "/plan":
		out = map[string]any{"kind": "iis", "dir": srvWinDir, "files": d.files(), "bytes": 4608, "problem": problem,
			"skipped": []any{map[string]any{"name": "old.log", "reason": "older than the time range"}}}
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func newSrvOwner(t *testing.T, d *srvDash) *owner {
	t.Helper()
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	return newOwner(t, clisrv.MCPBackend(bridge))
}

func srvNoSecrets(t *testing.T, where, text string) {
	t.Helper()
	for _, secret := range []string{"PLANTED", "sealed:v1", "SHA256:", "10.9.8.7", `"user"`, `"auth"`, `"hostKey"`, "blackboxAddr"} {
		if strings.Contains(text, secret) {
			t.Errorf("%s shows %q:\n%s", where, secret, text)
		}
	}
}

func TestBL952ServersListTable(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	r := o.run("servers", "list")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"ID", "NAME", "HOST", "ROUTE", "MACHINES", "SIGN-IN", "HOST KEY", srvCLIID, "UK-01", "uk01.example.test", "web1, web2", "saved", "pinned",
		"Direct SSH, or through the Salt master", "Saved folders", "SERVER", "KIND", "FOLDER", "iis", srvWinDir, "blackbox", srvUnixDir} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "PULLING") {
		t.Errorf("an empty column is shown:\n%s", r.out)
	}
	srvNoSecrets(t, "table", r.out+r.err)
	if d.hits[len(d.hits)-1] != "GET /api/servers" || d.hitCount() != 1 {
		t.Errorf("hits %v", d.hits)
	}
	op := o.opsSeen()
	if last := op[len(op)-1]; last["op"] != "servers.list" {
		t.Errorf("op: %v", last)
	}
}

func TestServersListJSON(t *testing.T) {
	o := newSrvOwner(t, newSrvDash())
	j := o.run("servers", "list", "-o", "json")
	got := data(t, j)
	items, _ := got["items"].([]any)
	if len(items) != 1 || got["note"] == nil {
		t.Fatalf("json: %v", got)
	}
	it := items[0].(map[string]any)
	if it["id"] != srvCLIID || it["signInSaved"] != true || it["hostKeyPinned"] != true || it["pullRunning"] != false || it["route"] == nil {
		t.Errorf("item: %v", it)
	}
	srvNoSecrets(t, "json", j.out)
}

func TestServersListNoneSaved(t *testing.T) {
	for _, items := range [][]map[string]any{{}, nil} {
		d := newSrvDash()
		d.items = items
		o := newSrvOwner(t, d)
		r := o.run("servers", "list")
		if r.code != 0 || !strings.Contains(r.out, "No server is saved yet") {
			t.Fatalf("%+v", r)
		}
		j := data(t, o.run("servers", "list", "--json"))
		if list, ok := j["items"].([]any); !ok || len(list) != 0 {
			t.Errorf("json: %v", j)
		}
	}
}

func TestBL952ServersBrowseTable(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	r := o.run("servers", "browse", "--id", srvCLIID, "--machine", "web1", "--dir", srvWinDir)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Folder " + srvWinDir + " on machine web1: 2 files.", "NAME", "SIZE", "MODIFIED", "u_exa.log", "1.5 KiB", "u_exb.log", "3 KiB", "2026-12-01T10:00:00Z"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	got := d.body["POST /api/servers/"+srvCLIID+"/browse"]
	wantDir, _ := json.Marshal(srvWinDir)
	if !strings.Contains(got, `"machine":"web1"`) || !strings.Contains(got, `"dir":`+string(wantDir)) {
		t.Errorf("the dashboard was asked %q", got)
	}
	j := data(t, o.run("servers", "browse", "--id", srvCLIID, "--machine", "web1", "--dir", srvWinDir, "-o", "json"))
	files, _ := j["files"].([]any)
	if len(files) != 2 || files[0].(map[string]any)["size"] != float64(1536) || j["total"] != float64(2) || j["truncated"] != false {
		t.Errorf("json: %v", j)
	}
	srvNoSecrets(t, "browse", r.out)
}

func TestServersBrowseEmptyFolder(t *testing.T) {
	d := newSrvDash()
	d.nFiles = 0
	o := newSrvOwner(t, d)
	r := o.run("servers", "browse", "--id", srvCLIID, "--dir", srvWinDir)
	if r.code != 0 || !strings.Contains(r.out, "The folder is empty.") {
		t.Fatalf("%+v", r)
	}
}

func TestServersBrowseCutAt200(t *testing.T) {
	d := newSrvDash()
	d.nFiles = 205
	o := newSrvOwner(t, d)
	r := o.run("servers", "browse", "--id", srvCLIID, "--dir", srvWinDir)
	if r.code != 0 || !strings.Contains(r.out, "205 files") || !strings.Contains(r.out, "cut at its limit (200 files)") {
		t.Fatalf("%+v", r)
	}
}

func TestBL952ServersPlanFits(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	r := o.run("servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir, "--pattern", "u_ex*.log", "--since-hours", "24")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Plan for iis folder " + srvWinDir + ": 2 files to copy, 4.5 KiB in all, 1 skipped.", "It fits the limits", "Files a pull would copy:", "u_exa.log",
		"Files a pull would skip:", "SKIPPED", "REASON", "old.log", "older than the time range", "Limits of one pull: 512 MiB for a file, 4 GiB for a job, 2000 files."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	got := d.body["POST /api/servers/"+srvCLIID+"/plan"]
	for _, want := range []string{`"kind":"iis"`, `"pattern":"u_ex*.log"`, `"sinceHours":24`} {
		if !strings.Contains(got, want) {
			t.Errorf("the dashboard was asked %q, lacks %s", got, want)
		}
	}
	j := data(t, o.run("servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir, "-o", "json"))
	if j["fits"] != true || j["bytes"] != float64(4608) || j["fileCount"] != float64(2) || j["skippedCount"] != float64(1) {
		t.Errorf("json: %v", j)
	}
	lim, _ := j["limits"].(map[string]any)
	if lim["perFileBytes"] != float64(512<<20) || lim["perJobBytes"] != float64(4<<30) || lim["maxFiles"] != float64(2000) {
		t.Errorf("limits: %v", lim)
	}
	srvNoSecrets(t, "plan", r.out)
}

// A plan that is over a limit is an answer, not an error: exit 0, fits false, and the problem says what to narrow.
func TestServersPlanTooLargeIsData(t *testing.T) {
	d := newSrvDash()
	d.problem = "That is more than one pull may take (4 GiB). Narrow the time range."
	o := newSrvOwner(t, d)
	r := o.run("servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir)
	if r.code != 0 || !strings.Contains(r.out, "It does not fit: a pull would not run. That is more than one pull may take") {
		t.Fatalf("%+v", r)
	}
	j := data(t, o.run("servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir, "-o", "json"))
	if j["fits"] != false || !strings.Contains(j["problem"].(string), "Narrow the time range") {
		t.Errorf("json: %v", j)
	}
}

// The same arguments as one JSON object, from the input, give the same answer as the flags.
func TestServersPlanFromARequest(t *testing.T) {
	o := newSrvOwner(t, newSrvDash())
	dir, _ := json.Marshal(srvWinDir)
	body := `{"id":"` + srvCLIID + `","kind":"iis","dir":` + string(dir) + `,"sinceHours":12}`
	r := runOn(t, o.attacher(), body, nil, "servers", "plan", "--request", "-", "--json")
	if j := data(t, r); j["fits"] != true {
		t.Errorf("json: %v", j)
	}
}

// Every failure has the code the MCP tool gives, with a fixed plain text, and none leaks what the dashboard wrote.
func TestServersReadErrors(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		status int
		reason string
		code   int
		err    string
	}{
		{"no remote configured", []string{"servers", "list"}, 503, "unavailable", 3, "UPSTREAM_UNAVAILABLE"},
		{"list damaged", []string{"servers", "list"}, 500, "list-damaged", 3, "UPSTREAM_UNAVAILABLE"},
		{"unknown host", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 404, "not-listed", 5, "NOT_FOUND"},
		{"unknown host on plan", []string{"servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", "/x"}, 404, "not-listed", 5, "NOT_FOUND"},
		{"host key not pinned", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 409, "need-host-key", 3, "UPSTREAM_UNAVAILABLE"},
		{"host key changed", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 409, "host-key-changed", 3, "UPSTREAM_UNAVAILABLE"},
		{"need a machine", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 400, "need-machine", 2, "INVALID_ARGUMENT"},
		{"machine offline", []string{"servers", "browse", "--id", srvCLIID, "--machine", "web1", "--dir", "/x"}, 502, "machine-offline", 3, "UPSTREAM_UNAVAILABLE"},
		{"folder not saved", []string{"servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", "/x"}, 403, "folder-not-allowed", 2, "INVALID_ARGUMENT"},
		{"server unreachable", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 502, "unreachable", 3, "UPSTREAM_UNAVAILABLE"},
		{"timeout", []string{"servers", "browse", "--id", srvCLIID, "--dir", "/x"}, 504, "timeout", 6, "TIMEOUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newSrvDash()
			d.status, d.reason = tc.status, tc.reason
			o := newSrvOwner(t, d)
			r := o.run(append(tc.args, "--json")...)
			if r.code != tc.code {
				t.Errorf("exit %d, want %d: %+v", r.code, tc.code, r)
			}
			if got := errCode(t, r); got != tc.err {
				t.Errorf("code %q, want %q: %+v", got, tc.err, r)
			}
			srvNoSecrets(t, "the error", r.out+r.err)
		})
	}
}

// A bad id, kind or number is refused before the dashboard is asked.
func TestServersBadArgumentsNeverReachTheDashboard(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	cases := [][]string{
		{"servers", "browse", "--id", "srv-short", "--dir", "/x"},
		{"servers", "browse", "--id", "SRV-0123456789ABCDEF01234567", "--dir", "/x"},
		{"servers", "browse", "--id", srvCLIID + "/../x", "--dir", "/x"},
		{"servers", "plan", "--id", srvCLIID, "--kind", "everything", "--dir", "/x"},
		{"servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", "/x", "--since-hours", "8785"},
		{"servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", "/x", "--since-hours", "-1"},
		{"servers", "browse", "--id", srvCLIID, "--dir", "a\nb"},
	}
	for _, args := range cases {
		r := o.run(append(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if d.hitCount() != 0 {
		t.Errorf("an invalid request reached the dashboard: %v", d.hits)
	}
}

func TestServersReadsNeedTheirFlags(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	for _, args := range [][]string{
		{"servers", "browse", "--dir", "/x"},
		{"servers", "browse", "--id", srvCLIID},
		{"servers", "plan", "--id", srvCLIID, "--dir", "/x"},
		{"servers", "plan", "--id", srvCLIID, "--kind", "iis"},
		{"servers", "plan", "--kind", "iis", "--dir", "/x"},
		{"servers", "list", "extra"},
	} {
		r := o.run(append(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if d.hitCount() != 0 {
		t.Errorf("a request with a missing flag reached the dashboard: %v", d.hits)
	}
}

// The three verbs are read-only: the dashboard sees only GET /api/servers and the browse and plan POSTs, never a pull, a pin or a write.
func TestBL952ServersReadsTouchOnlyTheReadRoutes(t *testing.T) {
	d := newSrvDash()
	o := newSrvOwner(t, d)
	o.run("servers", "list")
	o.run("servers", "browse", "--id", srvCLIID, "--dir", srvWinDir)
	o.run("servers", "plan", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir)
	want := "GET /api/servers,POST /api/servers/" + srvCLIID + "/browse,POST /api/servers/" + srvCLIID + "/plan"
	if got := strings.Join(d.hits, ","); got != want {
		t.Errorf("hits %s, want %s", got, want)
	}
}

// At most 6 Servers calls a minute, whichever verb makes them: the limit is the bridge's, so it is the same for the CLI and the MCP.
func TestServersReadsAreRateLimited(t *testing.T) {
	bbClock.freeze(t)
	d := newSrvDash()
	o := newSrvOwner(t, d)
	for i := 0; i < 6; i++ {
		if r := o.run("servers", "list", "--json"); r.code != 0 {
			t.Fatalf("call %d: %+v", i+1, r)
		}
	}
	r := o.run("servers", "browse", "--id", srvCLIID, "--dir", "/x", "--json")
	if r.code != 3 || errCode(t, r) != "OWNER_BUSY" {
		t.Fatalf("the 7th call: %+v", r)
	}
	if d.hitCount() != 6 {
		t.Errorf("the dashboard saw %d calls, want 6", d.hitCount())
	}
	// a minute later the window has moved on
	bbClock.mu.Lock()
	bbClock.t = bbClock.t.Add(2 * time.Minute) // winok: a fake clock the test owns, not the wall clock
	bbClock.mu.Unlock()
	if r := o.run("servers", "list", "--json"); r.code != 0 {
		t.Errorf("after the minute: %+v", r)
	}
}

// BL-952: browse and plan ask a server itself, and the dashboard route lets such a read run 90 seconds, so their default --timeout is
// 90 seconds (written out, so the test cannot follow a changed constant); servers list reads the app's own list and keeps the usual 30.
// A --timeout or UNRAVIS_TIMEOUT that the person gave always wins.
func TestServersLiveReadsDefaultToNinetySeconds(t *testing.T) {
	o := newSrvOwner(t, newSrvDash())
	deadline := func() float64 { s := o.opsSeen(); return s[len(s)-1]["deadlineMs"].(float64) }
	browse := []string{"servers", "browse", "--id", srvCLIID, "--dir", srvUnixDir}
	plan := []string{"servers", "plan", "--id", srvCLIID, "--kind", "blackbox", "--dir", srvUnixDir}
	o.run(browse...)
	if deadline() != 90000 {
		t.Errorf("browse: %v", deadline())
	}
	o.run(plan...)
	if deadline() != 90000 {
		t.Errorf("plan: %v", deadline())
	}
	o.run("servers", "list")
	if deadline() != 30000 {
		t.Errorf("list: %v", deadline())
	}
	o.run(append(browse, "--timeout", "45s")...)
	if deadline() != 45000 {
		t.Errorf("flag: %v", deadline())
	}
	runOn(t, o.attacher(), "", map[string]string{"UNRAVIS_TIMEOUT": "20s"}, plan...)
	if deadline() != 20000 {
		t.Errorf("variable: %v", deadline())
	}
}
