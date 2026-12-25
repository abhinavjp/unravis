package cmdtree

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	remoteaudit "api-audit-explorer/internal/remote/audit"
)

// BL-955 (GAP-28): the four Servers pull verbs, over the real command line, the real owner handler, the real MCP bridge code (for the plan) and the
// real in-process door (clisrv.InternalCall), against a fake dashboard. No network, no sealed registry, no Salt master and no real server: the
// verbs are proven on a fake route and NOT live-verified.

const srvCLIJob = "job-0123456789abcdef"

// a path on the PC that no answer may show
const pullPlanted = "/planted/home/pulled"

// pullDash adds the pull routes to the Servers read dashboard and records the actor each request carried.
type pullDash struct {
	*srvDash
	pmu      sync.Mutex
	states   []string // the state each GET of the job answers, in order; the last one repeats
	reads    int
	started  int
	deleted  int
	actors   []string
	pullErr  int    // when set, the pull routes answer this status
	pullWhy  string // with this reason
	lastBody string
	hang     chan struct{} // when set, a GET of the job whose state is "hang" blocks until it is closed (a stuck app)
}

func newPullDash() *pullDash { return &pullDash{srvDash: newSrvDash(), states: []string{"running"}} }

func (d *pullDash) job(state string) map[string]any {
	j := map[string]any{"id": srvCLIJob, "server": srvCLIID, "kind": "iis", "dir": srvWinDir, "state": state, "started": "2026-12-13T10:00:00Z",
		"stagedAt": pullPlanted, "blackboxId": "PLANTED-BBKEY"}
	switch state {
	case "running":
		j["progress"] = map[string]any{"file": "u_exa.log", "filesTotal": 2, "filesDone": 1, "planBytes": 4608, "bytesDone": 1536, "bytesPerSec": 1024.0, "quietSeconds": 1, "active": []any{}}
	case "done", "stopped", "failed":
		j["finished"] = "2026-12-13T10:01:00Z"
		files := []any{
			map[string]any{"name": "u_exa.log", "status": "done", "rawBytes": 1536, "outBytes": 1500, "sha256": strings.Repeat("a", 64), "verified": true, "linesScrubbed": 3, "linesDropped": 0},
			map[string]any{"name": "u_exb.log", "status": "failed", "rawBytes": 10, "reason": "The server stopped answering."},
		}
		if state == "done" {
			files = files[:1]
		}
		j["result"] = map[string]any{"jobId": srvCLIJob, "stagedAt": pullPlanted, "bytesCopied": 1536, "files": files, "skipped": []any{map[string]any{"name": "old.log", "reason": "older than the time range"}}}
		if state == "stopped" {
			j["stopReason"] = "user"
		}
		if state == "failed" {
			j["failure"] = map[string]any{"error": "PLANTED driver text 10.9.8.7", "reason": "unreachable"}
		}
	}
	return j
}

func (d *pullDash) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	base := "/api/servers/" + srvCLIID + "/pulls"
	if !strings.HasPrefix(r.URL.Path, base) {
		d.srvDash.ServeHTTP(w, r)
		return
	}
	b, _ := io.ReadAll(r.Body)
	d.pmu.Lock()
	d.actors = append(d.actors, remoteaudit.ActorFrom(r.Context()))
	key := r.Method + " " + r.URL.Path
	d.hits = append(d.hits, key)
	d.lastBody = string(b)
	failStatus, why := d.pullErr, d.pullWhy
	var state string
	if r.Method == http.MethodGet && r.URL.Path == base+"/"+srvCLIJob {
		i := min(d.reads, len(d.states)-1)
		state = d.states[i]
		d.reads++
	}
	hang := d.hang
	d.pmu.Unlock()
	if state == "hang" && hang != nil {
		<-hang // ignores the request's context on purpose: the app is stuck
		state = "running"
	}
	if failStatus != 0 {
		w.WriteHeader(failStatus)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "PLANTED driver text 10.9.8.7", "reason": why})
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == base:
		d.pmu.Lock()
		d.started++
		d.pmu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(d.job("running"))
	case r.Method == http.MethodGet && r.URL.Path == base:
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{d.job("done")}})
	case r.Method == http.MethodGet && r.URL.Path == base+"/"+srvCLIJob:
		_ = json.NewEncoder(w).Encode(d.job(state))
	case r.Method == http.MethodDelete && r.URL.Path == base+"/"+srvCLIJob:
		d.pmu.Lock()
		d.deleted++
		d.pmu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newPullOwner(t *testing.T, d *pullDash) *owner {
	t.Helper()
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	return newOwner(t, clisrv.MCPBackend(bridge), withCall(clisrv.NewInternalCall(d, ownerToken)))
}

func pullNoSecrets(t *testing.T, where, text string) {
	t.Helper()
	srvNoSecrets(t, where, text)
	for _, bad := range []string{pullPlanted, "stagedAt", "blackboxId"} {
		if strings.Contains(text, bad) {
			t.Errorf("%s shows %q:\n%s", where, bad, text)
		}
	}
}

var pullArgs = []string{"servers", "pull", "--id", srvCLIID, "--kind", "iis", "--dir", srvWinDir}

func with(args []string, more ...string) []string {
	return append(append([]string{}, args...), more...)
}

// Without --yes the verb plans, prints the plan, changes nothing and exits 6.
func TestServersPullDryRunExits6(t *testing.T) {
	d := newPullDash()
	o := newPullOwner(t, d)
	r := o.run(with(pullArgs, "--since-hours", "24")...)
	if r.code != 6 {
		t.Fatalf("exit %d, want 6: %+v", r.code, r)
	}
	for _, want := range []string{"Plan for iis folder " + srvWinDir, "It fits the limits", "u_exa.log", "Nothing was copied. Run it again with --yes to start the pull."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the dry run lacks %q:\n%s", want, r.out)
		}
	}
	if d.started != 0 || d.deleted != 0 || strings.Contains(strings.Join(d.hits, ","), "POST /api/servers/"+srvCLIID+"/pulls") {
		t.Errorf("a dry run wrote: %v", d.hits)
	}
	j := o.run(with(pullArgs, "-o", "json")...)
	if j.code != 6 {
		t.Fatalf("json dry run exit %d", j.code)
	}
	got := decode(t, j.out)["data"].(map[string]any)
	if got["applied"] != false || got["plan"].(map[string]any)["fits"] != true || got["job"] != nil {
		t.Errorf("json: %v", got)
	}
	pullNoSecrets(t, "dry run", r.out+r.err+j.out)
}

func TestServersPullYesStartsTheJobAndNamesTheActor(t *testing.T) {
	d := newPullDash()
	o := newPullOwner(t, d)
	r := o.run(with(pullArgs, "--since-hours", "24", "--pattern", "u_ex*.log", "--machine", "web1", "--fresh", "--yes")...)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Pull " + srvCLIJob + " on server " + srvCLIID + ": running.", "started in the app", "unravis servers pull-status --id " + srvCLIID + " --job " + srvCLIJob} {
		if !strings.Contains(r.out, want) {
			t.Errorf("output lacks %q:\n%s", want, r.out)
		}
	}
	if d.started != 1 {
		t.Fatalf("started %d pulls: %v", d.started, d.hits)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(d.lastBody), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["kind"] != "iis" || sent["dir"] != srvWinDir || sent["machine"] != "web1" || sent["pattern"] != "u_ex*.log" || sent["sinceHours"] != float64(24) || sent["fresh"] != true {
		t.Errorf("the route was asked %v", sent)
	}
	for _, a := range d.actors {
		if a != remoteaudit.ActorCLI {
			t.Errorf("a pull request carried the actor %q, want cli", a)
		}
	}
	// the plan was asked first, through the plan route
	if got := strings.Join(d.hits, ","); !strings.HasPrefix(got, "POST /api/servers/"+srvCLIID+"/plan,POST /api/servers/"+srvCLIID+"/pulls") {
		t.Errorf("hits %s", got)
	}
	j := data(t, o.run(with(pullArgs, "--yes", "-o", "json")...))
	if j["applied"] != true || j["job"].(map[string]any)["id"] != srvCLIJob || j["job"].(map[string]any)["state"] != "running" {
		t.Errorf("json: %v", j)
	}
	pullNoSecrets(t, "start", r.out+r.err)
}

func TestServersPullYesRefusesAPlanOverTheLimits(t *testing.T) {
	d := newPullDash()
	d.problem = "That is more than one pull may take (4 GiB). Narrow the time range."
	o := newPullOwner(t, d)
	r := o.run(with(pullArgs, "--yes", "--json")...)
	if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" || !strings.Contains(r.out+r.err, "nothing was started") {
		t.Fatalf("%+v", r)
	}
	if d.started != 0 {
		t.Errorf("a pull over the limits was started")
	}
}

func TestServersPullResumeIsSentAndBadIDsNeverReachTheApp(t *testing.T) {
	d := newPullDash()
	o := newPullOwner(t, d)
	if r := o.run(with(pullArgs, "--resume", srvCLIJob, "--yes")...); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(d.lastBody, `"resume":"`+srvCLIJob+`"`) {
		t.Errorf("the route was asked %s", d.lastBody)
	}
	before := len(d.hits)
	for _, args := range [][]string{
		with(pullArgs, "--resume", "../etc", "--yes"),
		with(pullArgs, "--resume", "job-x", "--yes"),
		{"servers", "pull", "--id", "srv-x", "--kind", "iis", "--dir", srvWinDir, "--yes"},
		{"servers", "pull", "--id", srvCLIID, "--kind", "everything", "--dir", srvWinDir, "--yes"},
		with(pullArgs, "--since-hours", "9000", "--yes"),
		with(pullArgs, "--wait"), // --wait without --yes
		{"servers", "pull", "--id", srvCLIID, "--kind", "iis", "--yes"},
		{"servers", "pull-status", "--id", srvCLIID, "--job", "job-x"},
		{"servers", "pull-discard", "--id", srvCLIID, "--job", "../../x", "--yes"},
		{"servers", "pulls", "--id", "nope"},
	} {
		r := o.run(with(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if len(d.hits) != before {
		t.Errorf("a bad request reached the dashboard: %v", d.hits[before:])
	}
}

func TestServersPullWaitFollowsToTheEnd(t *testing.T) {
	old := pullPoll
	pullPoll = time.Millisecond
	t.Cleanup(func() { pullPoll = old })
	for _, tc := range []struct {
		final string
		code  int
	}{{"done", 0}, {"stopped", 6}, {"failed", 7}} {
		t.Run(tc.final, func(t *testing.T) {
			d := newPullDash()
			d.states = []string{"running", "running", tc.final}
			o := newPullOwner(t, d)
			r := o.run(with(pullArgs, "--yes", "--wait")...)
			if r.code != tc.code {
				t.Fatalf("exit %d, want %d: %+v", r.code, tc.code, r)
			}
			if !strings.Contains(r.out, "Pull "+srvCLIJob+" on server "+srvCLIID+": "+tc.final+".") || !strings.Contains(r.err, "started on") || !strings.Contains(r.err, "1 of 2 files") {
				t.Errorf("stdout:\n%s\nstderr:\n%s", r.out, r.err)
			}
			if tc.final == "failed" && !strings.Contains(r.out, "Failed: Could not reach the server.") {
				t.Errorf("a failed pull says why in plain words:\n%s", r.out)
			}
			pullNoSecrets(t, "wait", r.out+r.err)
		})
	}
	// -o json keeps stdout one envelope: the progress goes nowhere
	d := newPullDash()
	d.states = []string{"running", "done"}
	o := newPullOwner(t, d)
	r := o.run(with(pullArgs, "--yes", "--wait", "-o", "json")...)
	if r.code != 0 || r.err != "" {
		t.Fatalf("%+v", r)
	}
	if got := decode(t, r.out)["data"].(map[string]any); got["job"].(map[string]any)["state"] != "done" {
		t.Errorf("json: %v", got)
	}
}

func TestServersPullsAndPullStatusRead(t *testing.T) {
	d := newPullDash()
	d.states = []string{"done"}
	o := newPullOwner(t, d)
	r := o.run("servers", "pulls", "--id", srvCLIID)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"JOB", "STATE", "KIND", "FOLDER", "STARTED", "FILES", srvCLIJob, "done", "iis", srvWinDir, "since it was started"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("list lacks %q:\n%s", want, r.out)
		}
	}
	s := o.run("servers", "pull-status", "--id", srvCLIID, "--job", srvCLIJob)
	if s.code != 0 {
		t.Fatalf("%+v", s)
	}
	for _, want := range []string{"FILE", "STATUS", "BYTES", "CHECKED", "SCRUBBED", "u_exa.log", "1.5 KiB", "yes", "Files left out:", "old.log", "older than the time range", "Result: 1 files"} {
		if !strings.Contains(s.out, want) {
			t.Errorf("status lacks %q:\n%s", want, s.out)
		}
	}
	j := data(t, o.run("servers", "pull-status", "--id", srvCLIID, "--job", srvCLIJob, "-o", "json"))
	res := j["result"].(map[string]any)
	if j["state"] != "done" || res["fileCount"] != float64(1) || res["files"].([]any)[0].(map[string]any)["verified"] != true {
		t.Errorf("json: %v", j)
	}
	pullNoSecrets(t, "reads", r.out+s.out+r.err+s.err)
	// the reads touch no write route
	for _, h := range d.hits {
		if strings.HasPrefix(h, "POST") || strings.HasPrefix(h, "DELETE") {
			t.Errorf("a read wrote: %s", h)
		}
	}
}

func TestServersPullDiscard(t *testing.T) {
	d := newPullDash()
	o := newPullOwner(t, d)
	// dry run: exit 6, nothing deleted
	r := o.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob)
	if r.code != 6 || !strings.Contains(r.out, "Nothing was stopped. Run it again with --yes") || !strings.Contains(r.out, "files already copied stay") {
		t.Fatalf("%+v", r)
	}
	if d.deleted != 0 {
		t.Fatal("a dry run stopped the pull")
	}
	y := o.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob, "--yes")
	if y.code != 0 || d.deleted != 1 || !strings.Contains(y.out, "nothing was deleted") {
		t.Fatalf("%+v deleted=%d", y, d.deleted)
	}
	for _, a := range d.actors {
		if a != remoteaudit.ActorCLI {
			t.Errorf("actor %q, want cli", a)
		}
	}
	// a pull that is not running is left alone, and no stop (so no audit line) is sent
	d2 := newPullDash()
	d2.states = []string{"done"}
	o2 := newPullOwner(t, d2)
	n := o2.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob, "--yes")
	if n.code != 0 || d2.deleted != 0 || !strings.Contains(n.out, "not running (done), so there is nothing to stop") {
		t.Fatalf("%+v deleted=%d", n, d2.deleted)
	}
	pullNoSecrets(t, "discard", r.out+y.out+n.out)
}

// Every failure has a code and a fixed plain text, and none of them leaks what the dashboard wrote.
func TestServersPullErrors(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		status int
		reason string
		code   int
		err    string
	}{
		{"busy", with(pullArgs, "--yes"), 409, "busy", 3, "OWNER_BUSY"},
		{"unknown server", with(pullArgs, "--yes"), 404, "not-listed", 5, "NOT_FOUND"},
		{"host key changed", with(pullArgs, "--yes"), 409, "host-key-changed", 3, "UPSTREAM_UNAVAILABLE"},
		{"rate", with(pullArgs, "--yes"), 429, "rate", 3, "OWNER_BUSY"},
		{"cannot resume", with(pullArgs, "--yes"), 422, "invalid", 2, "INVALID_ARGUMENT"},
		{"status of a forgotten pull", []string{"servers", "pull-status", "--id", srvCLIID, "--job", srvCLIJob}, 404, "not-listed", 5, "NOT_FOUND"},
		{"list of an unknown server", []string{"servers", "pulls", "--id", srvCLIID}, 404, "not-listed", 5, "NOT_FOUND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newPullDash()
			d.pullErr, d.pullWhy = tc.status, tc.reason
			o := newPullOwner(t, d)
			r := o.run(with(tc.args, "--json")...)
			if r.code != tc.code || errCode(t, r) != tc.err {
				t.Errorf("exit %d code %q, want %d %q: %+v", r.code, errCode(t, r), tc.code, tc.err, r)
			}
			pullNoSecrets(t, "the error", r.out+r.err)
		})
	}
}

// An app with no pull door (an old or headless build) answers ENDPOINT_UNAVAILABLE and nothing else.
func TestServersPullWithoutADoor(t *testing.T) {
	d := newPullDash()
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	o := newOwner(t, clisrv.MCPBackend(bridge))
	r := o.run(with(pullArgs, "--yes", "--json")...)
	if r.code != 3 || errCode(t, r) != "ENDPOINT_UNAVAILABLE" {
		t.Fatalf("%+v", r)
	}
}

// The published output schemas describe what -o json really prints.
func TestServersPullOutputsHoldTheirSchemas(t *testing.T) {
	check := func(op string, data map[string]any) {
		t.Helper()
		schema, ok := clicore.NativeSchema(op)
		if !ok {
			t.Fatalf("no schema for %s", op)
		}
		if bad := schemaProblems(schema["output"].(map[string]any), any(data), "data"); len(bad) != 0 {
			t.Errorf("%s: %v", op, bad)
		}
	}
	d := newPullDash()
	d.states = []string{"running", "done"}
	o := newPullOwner(t, d)
	dry := decode(t, o.run(with(pullArgs, "-o", "json")...).out)["data"].(map[string]any)
	check("servers.pull", dry)
	check("servers.pull", data(t, o.run(with(pullArgs, "--yes", "-o", "json")...)))
	check("servers.pulls", data(t, o.run("servers", "pulls", "--id", srvCLIID, "-o", "json")))
	check("servers.pull.status", data(t, o.run("servers", "pull-status", "--id", srvCLIID, "--job", srvCLIJob, "-o", "json")))
	d2 := newPullDash()
	o2 := newPullOwner(t, d2)
	check("servers.pull.discard", data(t, o2.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob, "--yes", "-o", "json")))
	r := o2.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob, "-o", "json")
	check("servers.pull.discard", decode(t, r.out)["data"].(map[string]any))
}

// --wait has no overall time limit: --timeout bounds each call to the app, not the waiting.
func TestServersPullWaitOutlivesTheTimeout(t *testing.T) {
	old := pullPoll
	// One call must fit in --timeout even on a busy PC; the six waits together (2.4 s) must not.
	pullPoll = 400 * time.Millisecond
	t.Cleanup(func() { pullPoll = old })
	d := newPullDash()
	d.states = []string{"running", "running", "running", "running", "running", "running", "done"}
	o := newPullOwner(t, d)
	r := o.run(with(pullArgs, "--yes", "--wait", "--timeout", "2s", "-o", "json")...)
	if r.code != 0 {
		t.Fatalf("exit %d: %+v", r.code, r)
	}
	d.pmu.Lock()
	reads := d.reads
	d.pmu.Unlock()
	if reads < 7 { // seven polls 400 ms apart need more than the 2 s timeout
		t.Errorf("the wait polled %d times, want 7", reads)
	}
}

// --wait has no overall time limit, but each call to the app has one (--timeout): a status read that never answers ends the command with
// TIMEOUT instead of holding it (and a Salt job behind it) for ever.
func TestServersPullWaitEndsACallThatHangs(t *testing.T) {
	old := pullPoll
	pullPoll = time.Millisecond
	t.Cleanup(func() { pullPoll = old })
	d := newPullDash()
	d.states = []string{"running", "hang"}
	d.hang = make(chan struct{})
	o := newPullOwner(t, d)
	t.Cleanup(func() { close(d.hang) }) // runs before the owner's own cleanup
	got := make(chan result, 1)
	go func() { got <- o.run(with(pullArgs, "--yes", "--wait", "--timeout", "300ms", "-o", "json")...) }()
	select {
	case r := <-got:
		if errCode(t, r) != "TIMEOUT" {
			t.Fatalf("a call that hangs: %+v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("servers pull --wait waited for ever on a call that does not answer")
	}
}

// A pull that is not running is not "applied" by --yes: nothing was stopped.
func TestServersPullDiscardOfAnEndedPullIsNotApplied(t *testing.T) {
	d := newPullDash()
	d.states = []string{"done"}
	o := newPullOwner(t, d)
	j := data(t, o.run("servers", "pull-discard", "--id", srvCLIID, "--job", srvCLIJob, "--yes", "-o", "json"))
	if j["applied"] != false || j["stopRequested"] != false {
		t.Errorf("json: %v", j)
	}
}
