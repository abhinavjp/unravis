package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/server"
)

// BL-1008 P-05: the services group, its change list and its notes through the MCP tools are the app's own answer. These tests run
// the tools against the real dashboard handler (server.New with a saved Blackbox), never bbFake, over one recording of a service
// that stopped and started again.

// svcPlanted are the marker strings the fake recording plants in fields a service has on Windows and the recorder never reads (REQ-004).
var svcPlanted = []string{"PLANTED_BINARY_PATH", "PLANTED_CMDLINE", "PLANTED_ACCOUNT", "PLANTED_SID", "PLANTED_DISPLAY", "PLANTED_DESCRIPTION"}

var svcStart = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

const (
	svcSamples = 120 // 30 seconds apart: one hour
	svcStopAt  = 40  // W3SVC is stopped from this reading
	svcUpAt    = 60  // and running again from this one
	svcAdded   = "MyAddedSvc"
	svcLeft    = "ZzLeftOutSvc"
)

// svcRecording builds the recording as raw JSON lines, so a row can carry the planted fields a real service has (path, command line,
// account, SID, display name, description) and the block can name services whose names break the safe-name rule.
func svcRecording(t *testing.T) iisSource {
	t.Helper()
	planted := map[string]any{
		"binaryPath": `C:\PLANTED_BINARY_PATH\w3svc.exe`, "commandLine": "PLANTED_CMDLINE -k iissvcs", "account": "PLANTED_ACCOUNT", // winok: a planted marker string, never opened as a path
		"sid": "PLANTED_SID", "displayName": "PLANTED_DISPLAY", "description": "PLANTED_DESCRIPTION",
	}
	row := func(r blackbox.ServiceRow) map[string]any {
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		for k, v := range planted {
			m[k] = v
		}
		return m
	}
	stoppedAt, upAt := svcStart.Add(svcStopAt*30*time.Second), svcStart.Add(svcUpAt*30*time.Second)
	exit := uint32(1067)
	var buf bytes.Buffer
	var times []time.Time
	for i := 0; i < svcSamples; i++ {
		ts := svcStart.Add(time.Duration(i) * 30 * time.Second)
		w3 := blackbox.ServiceRow{Name: "W3SVC", State: blackbox.ServiceRunning}
		switch {
		case i >= svcUpAt:
			w3.Restarts, w3.ChangedAt = 1, &upAt
		case i >= svcStopAt:
			w3.State, w3.ChangedAt, w3.ExitCode = blackbox.ServiceStopped, &stoppedAt, &exit
		}
		items := []any{row(w3), row(blackbox.ServiceRow{Name: "MSSQLSERVER", State: blackbox.ServiceRunning}),
			// A row a hand-edited recording could hold: its name is a path and an account. It must be dropped, never shown.
			row(blackbox.ServiceRow{Name: `C:\PLANTED_BINARY_PATH\PLANTED_ACCOUNT`, State: blackbox.ServiceStopped})} // winok: a hostile name string, never opened
		block := map[string]any{
			"items": items, "notFound": []string{svcAdded, `NT AUTHORITY\PLANTED_SID`},
			"unreadable": []string{"PLANTED_CMDLINE /run"}, "displayNames": []string{"PLANTED_DISPLAY"}, "description": "PLANTED_DESCRIPTION",
		}
		if i == svcSamples-1 {
			block["leftOut"], block["truncated"] = []string{svcLeft}, true
		}
		cpu := 25.0
		line, err := json.Marshal(blackbox.Sample{V: 1, Run: "run-1", Seq: uint64(i + 1), T: ts, CPU: &cpu})
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		m["services"] = block
		if line, err = json.Marshal(m); err != nil {
			t.Fatal(err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		times = append(times, ts)
	}
	hour := svcStart.Truncate(time.Hour)
	name := blackbox.FileNameFor(hour)
	first, last := times[0], times[len(times)-1]
	man := blackbox.Manifest{
		Format: blackbox.FormatVersion, Name: "web-svc", Version: "0.9.0", Host: "WEB-SVC", IntervalSeconds: 30,
		Created: svcStart, Updated: last, State: "running", Runs: []blackbox.RunEntry{{ID: "run-1", Start: svcStart, Version: "0.9.0"}},
		Gaps:        blackbox.DetectGaps(times, 30, blackbox.CauseLate),
		FirstSample: &first, LastSample: &last,
		Files: []blackbox.FileEntry{{Name: name, Hour: hour, Bytes: int64(buf.Len()), Samples: len(times), First: first, Last: last}},
	}
	return iisSource{man: man, files: map[string][]byte{name: buf.Bytes()}}
}

// svcEnv is the real dashboard handler over a saved Blackbox with that recording.
type svcEnv struct {
	t   *testing.T
	srv *httptest.Server
	id  string
}

func newSvcEnv(t *testing.T) *svcEnv {
	t.Helper()
	src := svcRecording(t)
	store, err := bbsaved.New(filepath.Join(t.TempDir(), "blackboxes.dat"), iisProtector{})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := blackbox.ParseLocation(`D:\ServicesParityFixture`) // winok: a saved location the fake source ignores, never opened
	if err != nil {
		t.Fatal(err)
	}
	entry, err := store.Add(bbsaved.AddInput{Name: "web-svc", Location: loc, RecorderHost: "WEB-SVC", RecorderName: "web-svc"})
	if err != nil {
		t.Fatal(err)
	}
	now := svcStart.Add(time.Hour + 10*time.Second)
	dash := server.New(audit.NewDemo(demoNow), nil, testSessionToken, true, server.WithBlackbox(server.BlackboxDeps{
		Store: store, Now: func() time.Time { return now },
		Open: func(blackbox.Location, string) blackbox.Source { return src },
	}))
	srv := httptest.NewServer(http.HandlerFunc(dash.ServeHTTP))
	t.Cleanup(srv.Close)
	return &svcEnv{t: t, srv: srv, id: entry.ID}
}

// tool runs one tool on a bridge of its own and gives the answer as a client reads it, and the envelope it is sent in.
func (e *svcEnv) tool(name string, extra map[string]any) (map[string]any, []byte) {
	e.t.Helper()
	args := map[string]any{"id": e.id, "start": svcStart.Format(time.RFC3339), "end": svcStart.Add(time.Hour).Format(time.RFC3339)}
	for k, v := range extra {
		args[k] = v
	}
	res, err := bridgeFor(e.t, e.srv).call(context.Background(), name, bbArgsOf(args))
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	env, err := encodeResult(name, res)
	if err != nil {
		e.t.Fatal(err)
	}
	return bbRoundTrip(e.t, res), env
}

// server is the app's own series answer for the window, as its route gives it (the code every door reads), undecoded by the tool.
func (e *svcEnv) server(points int, rows bool) map[string]any {
	e.t.Helper()
	var out map[string]any
	body := bbSeriesBody{Start: svcStart, End: svcStart.Add(time.Hour), Points: points, Rows: rows}
	if err := bridgeFor(e.t, e.srv).bbRequest(context.Background(), opSeries, e.id, body, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// svcLines are the key and unit of every services line, in order.
func svcLines(m map[string]any) [][2]string {
	var out [][2]string
	lines, _ := m["lines"].([]any)
	for _, l := range lines {
		lm := l.(map[string]any)
		if lm["group"] == "services" {
			out = append(out, [2]string{lm["key"].(string), lm["unit"].(string)})
		}
	}
	return out
}

func TestServicesMCPMatchesServer(t *testing.T) {
	e := newSvcEnv(t)
	app := e.server(bbDefPoints, false)
	series, _ := e.tool("blackbox_get_series", map[string]any{"groups": []string{"services"}})

	want := [][2]string{{"services.MSSQLSERVER.state", "state"}, {"services.W3SVC.state", "state"}, {"services.MSSQLSERVER.restarts", "count"}, {"services.W3SVC.restarts", "count"}}
	if got := svcLines(app); !reflect.DeepEqual(got, want) {
		t.Fatalf("the app's services lines are %v, want %v", got, want)
	}
	if got := svcLines(series); !reflect.DeepEqual(got, want) {
		t.Errorf("the tool's services lines are %v, the app's %v", got, want)
	}
	if lines := series["lines"].([]any); len(lines) != len(want) {
		t.Errorf("the tool returned %d lines for group services, want %d", len(lines), len(want))
	}
	if !reflect.DeepEqual(series["serviceNotes"], app["serviceNotes"]) || app["serviceNotes"] == nil {
		t.Errorf("serviceNotes: tool %v, app %v", series["serviceNotes"], app["serviceNotes"])
	}
	covered := false
	for _, c := range series["groups"].([]any) {
		covered = covered || c.(map[string]any)["group"] == "services"
	}
	if !covered {
		t.Errorf("the group cover of services is missing: %v", series["groups"])
	}

	// The change list: the tool's events answer and the app's series answer for the same window, the way blackbox_get_events reads it.
	appEv := e.server(1, true)
	events, _ := e.tool("blackbox_get_events", nil)
	appCh, _ := appEv["serviceChanges"].([]any)
	gotCh, _ := events["serviceChanges"].([]any)
	if len(appCh) != 2 {
		t.Fatalf("the app lists %d changes, want 2 (the stop and the start): %v", len(appCh), appCh)
	}
	if !reflect.DeepEqual(gotCh, appCh) {
		t.Errorf("serviceChanges differ:\n tool %v\n app  %v", gotCh, appCh)
	}
	if events["serviceChangesTruncated"] != false {
		t.Errorf("serviceChangesTruncated is %v, want false", events["serviceChangesTruncated"])
	}
	stop, up := gotCh[0].(map[string]any), gotCh[1].(map[string]any)
	stoppedAt, upAt := svcStart.Add(svcStopAt*30*time.Second), svcStart.Add(svcUpAt*30*time.Second)
	if stop["service"] != "W3SVC" || stop["state"] != 1.0 || stop["from"] != 4.0 || stop["restart"] != false || stop["exitCode"] != 1067.0 ||
		stop["t"] != stoppedAt.Format(time.RFC3339) || stop["recordId"] != bbRecID(e.id, "servicechange", stoppedAt, "W3SVC") {
		t.Errorf("the stop is %v", stop)
	}
	if up["service"] != "W3SVC" || up["state"] != 4.0 || up["from"] != 1.0 || up["restart"] != true || up["exitCode"] != nil ||
		up["recordId"] != bbRecID(e.id, "servicechange", upAt, "W3SVC") {
		t.Errorf("the start is %v", up)
	}
	// The same change read again gives the same id.
	again, _ := e.tool("blackbox_get_events", nil)
	if !reflect.DeepEqual(again["serviceChanges"], events["serviceChanges"]) {
		t.Errorf("a second read gave other changes: %v", again["serviceChanges"])
	}
}

func TestBBServicesPrivacy(t *testing.T) {
	e := newSvcEnv(t)
	series, seriesEnv := e.tool("blackbox_get_series", map[string]any{"groups": []string{"services"}})
	events, eventsEnv := e.tool("blackbox_get_events", nil)
	if len(svcLines(series)) == 0 || len(events["serviceChanges"].([]any)) == 0 {
		t.Fatalf("the answers carry no services data, so the test proves nothing: %v / %v", series["lines"], events["serviceChanges"])
	}
	for name, env := range map[string][]byte{"blackbox_get_series": seriesEnv, "blackbox_get_events": eventsEnv} {
		for _, m := range svcPlanted {
			if bytes.Contains(env, []byte(m)) {
				t.Errorf("%s answer holds %s", name, m)
			}
		}
		if !bytes.Contains(env, []byte("W3SVC")) {
			t.Errorf("%s answer does not name the service", name)
		}
	}
	// The service names are text the monitored host wrote: the envelope says so.
	var sEnv, eEnv struct {
		Untrusted struct {
			Paths []string `json:"paths"`
		} `json:"untrusted"`
	}
	if json.Unmarshal(seriesEnv, &sEnv) != nil || json.Unmarshal(eventsEnv, &eEnv) != nil {
		t.Fatal("an envelope does not decode")
	}
	for _, p := range []string{"serviceNotes.notFound[]", "serviceNotes.leftOut[]", "lines[].key"} {
		if !slices.Contains(sEnv.Untrusted.Paths, p) {
			t.Errorf("blackbox_get_series does not mark %s untrusted", p)
		}
	}
	if !slices.Contains(eEnv.Untrusted.Paths, "serviceChanges[].service") {
		t.Errorf("blackbox_get_events does not mark serviceChanges[].service untrusted")
	}
	// The tool's own help says what the group never records, in plain words.
	for _, tool := range blackboxTools() {
		if tool["name"] != "blackbox_get_series" && tool["name"] != "blackbox_get_events" {
			continue
		}
		raw, _ := json.Marshal(tool)
		doc := string(raw)
		for _, word := range []string{"never a path, command line or account", "a very fast restart can be missed"} {
			if !strings.Contains(doc, word) {
				t.Errorf("%s help lacks %q", tool["name"], word)
			}
		}
		for _, jargon := range []string{"SCM", "PID"} {
			if strings.Contains(doc, jargon) {
				t.Errorf("%s help says %q", tool["name"], jargon)
			}
		}
	}
}

func TestBBServicesNotesPassThrough(t *testing.T) {
	e := newSvcEnv(t)
	series, _ := e.tool("blackbox_get_series", map[string]any{"groups": []string{"services"}})
	notes, _ := series["serviceNotes"].(map[string]any)
	if got, _ := notes["notFound"].([]any); !reflect.DeepEqual(got, []any{svcAdded}) {
		t.Errorf("serviceNotes.notFound is %v, want [%s] (the unsafe name dropped)", notes["notFound"], svcAdded)
	}
	if got, _ := notes["leftOut"].([]any); !reflect.DeepEqual(got, []any{svcLeft}) {
		t.Errorf("serviceNotes.leftOut is %v, want [%s] from the newest reading", notes["leftOut"], svcLeft)
	}
	// Notes come with the services group only.
	host, _ := e.tool("blackbox_get_series", map[string]any{"groups": []string{"host"}})
	if _, ok := host["serviceNotes"]; ok {
		t.Errorf("serviceNotes came back without the services group: %v", host["serviceNotes"])
	}
	// The pass-through keeps safe names only, and gives nothing for empty lists.
	if got := bbServiceNotesOut(&BlackboxServiceNotes{NotFound: []string{`C:\x`, "Good_1"}, LeftOut: []string{"a b"}}); got == nil ||
		!reflect.DeepEqual(got.NotFound, []string{"Good_1"}) || got.LeftOut != nil {
		t.Errorf("bbServiceNotesOut kept %+v", got)
	}
	if got := bbServiceNotesOut(&BlackboxServiceNotes{NotFound: []string{"bad/name"}}); got != nil {
		t.Errorf("bbServiceNotesOut gave %+v for no safe name", got)
	}
	// The change list cap keeps the newest bbMaxServiceChanges and says it cut.
	var many []BlackboxServiceChange
	for i := 0; i < bbMaxServiceChanges+5; i++ {
		many = append(many, BlackboxServiceChange{T: svcStart.Add(time.Duration(i) * time.Minute), Service: "W3SVC", State: blackbox.ServiceRunning})
	}
	out, cut := bbServiceChangesOut(e.id, many, false)
	if len(out) != bbMaxServiceChanges || !cut || !out[0].T.Equal(many[5].T) {
		t.Errorf("the cap gave %d changes, cut %v, first %v", len(out), cut, out[0].T)
	}
	if out, cut := bbServiceChangesOut(e.id, nil, false); out == nil || len(out) != 0 || cut {
		t.Errorf("no change gave %v, cut %v (want an empty list)", out, cut)
	}
}
