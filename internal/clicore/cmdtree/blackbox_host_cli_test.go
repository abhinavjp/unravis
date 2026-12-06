package cmdtree

import (
	"strings"
	"testing"
	"time"
)

// The host name, record ids, UTC and coverage of RC R2 and R7, through the real command line, handler and MCP bridge code over the fake
// dashboard of blackbox_reads_test.go. These tests are the proof of BL-963 (built on a fake dashboard, not live-verified: no real recorder was read).

// bbLiveSerie is a series answer whose points are close to the time of the clock a test sets, so a coverage read finds a fresh record.
func bbLiveSerie(newest time.Time) map[string]any {
	ms := func(t time.Time) float64 { return float64(t.UnixMilli()) }
	return map[string]any{
		"start": newest.Add(-10 * time.Minute).Format(time.RFC3339), "end": newest.Format(time.RFC3339), "bucketSeconds": 60, "intervalSeconds": 10, "samples": 60,
		"first": newest.Add(-10 * time.Minute).Format(time.RFC3339), "last": newest.Format(time.RFC3339),
		"lines": []any{map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "%", "points": [][]float64{
			{ms(newest.Add(-3 * time.Minute)), 10, 5, 20}, {ms(newest.Add(-2 * time.Minute)), 12, 5, 20}, {ms(newest), 30, 25, 40}}}},
		"groups": []any{}, "processes": []any{}, "eventIds": []any{}, "dumps": []any{}, "gaps": []any{}, "hostBreaks": []any{}, "markers": []any{},
		"read": map[string]any{"files": 1, "samples": 60}, "state": map[string]any{"state": "running", "label": "Running"},
	}
}

func TestBL963BlackboxHostFlagReadsByName(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--host", "Recorder A", "--start", bbStart, "--end", bbEnd, "--group", "host")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Blackbox Recorder A.", "(UTC)", "RECORD ID", bbCLIID + ":line:cpu"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("series lacks %q:\n%s", want, r.out)
		}
	}
	if _, ok := d.body["POST /api/blackbox/"+bbCLIID+"/series"]; !ok {
		t.Errorf("the name did not resolve to the id: %v", d.hits)
	}
	ev := o.run("blackbox", "events", "--host", "Recorder A", "--start", bbStart, "--end", bbEnd)
	if ev.code != 0 {
		t.Fatalf("%+v", ev)
	}
	for _, want := range []string{"Blackbox Recorder A.", "RECORD ID", bbCLIID + ":gap:", bbCLIID + ":marker:", bbCLIID + ":dump:"} {
		if !strings.Contains(ev.out, want) {
			t.Errorf("events lack %q:\n%s", want, ev.out)
		}
	}
	st := o.run("blackbox", "status", "--host", "Recorder A", "-o", "json")
	if st.code != 0 || !strings.Contains(st.out, bbCLIID) {
		t.Fatalf("%+v", st)
	}
	j := data(t, o.run("blackbox", "events", "--host", "Recorder A", "--start", bbStart, "--end", bbEnd, "-o", "json"))
	if j["hostName"] != "Recorder A" || j["timeZone"] != "UTC" || j["id"] != bbCLIID {
		t.Errorf("json: %v", j)
	}
}

func TestBlackboxHostErrors(t *testing.T) {
	d := newBBDash()
	second := map[string]any{}
	for k, v := range d.items[0] {
		second[k] = v
	}
	second["id"], second["name"] = "bb-ffffffffffffffffffffffff", "Recorder B"
	d.items = append(d.items, second)
	o := newBBOwner(t, d)
	cases := []struct {
		name string
		args []string
		code int
		err  string
		must []string
	}{
		{"unknown host lists the choices", []string{"blackbox", "events", "--host", "Nope", "--start", bbStart, "--end", bbEnd}, 2, "INVALID_ARGUMENT", []string{"Recorder A", "Recorder B"}},
		{"id and host together", []string{"blackbox", "events", "--id", bbCLIID, "--host", "Recorder A", "--start", bbStart, "--end", bbEnd}, 2, "INVALID_ARGUMENT", nil},
		{"neither id nor host", []string{"blackbox", "series", "--start", bbStart, "--end", bbEnd, "--group", "host"}, 2, "INVALID_ARGUMENT", nil},
		{"empty host", []string{"blackbox", "coverage", "--host", ""}, 2, "INVALID_ARGUMENT", nil},
		{"a window with no zone", []string{"blackbox", "events", "--host", "Recorder A", "--start", "2026-12-01T10:00:00", "--end", "2026-12-01T11:00:00"}, 2, "INVALID_ARGUMENT", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := o.run(append(tc.args, "--json")...)
			if r.code != tc.code || errCode(t, r) != tc.err {
				t.Fatalf("%+v", r)
			}
			for _, m := range tc.must {
				if !strings.Contains(r.out+r.err, m) {
					t.Errorf("the error lacks %q: %s%s", m, r.out, r.err)
				}
			}
			if strings.Contains(r.out+r.err, "PLANTED") || strings.Contains(r.out+r.err, "10.1.2.3") {
				t.Errorf("leaks: %+v", r)
			}
		})
	}
}

func TestBlackboxCoverageOverview(t *testing.T) {
	d := newBBDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "coverage")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"BLACKBOX", "TYPE", "STALE", "Recorder A (" + bbCLIID + ")", "host_metrics", "2026-12-01T10:59:50Z", "yes"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	if len(d.hits) != 1 || d.hits[0] != "GET /api/blackbox" {
		t.Errorf("the overview reads the list only: %v", d.hits)
	}
	j := data(t, o.run("blackbox", "coverage", "-o", "json"))
	items, _ := j["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["detailed"] != false || j["timeZone"] != "UTC" || j["staleAfterSeconds"] != float64(300) {
		t.Errorf("json: %v", j)
	}
	if strings.Contains(r.out, "10.1.2.3") || strings.Contains(r.out, "PLANTED") {
		t.Errorf("leaks:\n%s", r.out)
	}
}

func TestBlackboxCoverageDetailFreshAndStale(t *testing.T) {
	bbClock.freeze(t)
	// the clock stays near its own time: the call counter of the bridge is shared by every test, so it must never go back
	bbClock.mu.Lock()
	now := bbClock.t
	bbClock.mu.Unlock()
	d := newBBDash()
	d.serie = bbLiveSerie(now.Add(-30 * time.Second))
	o := newBBOwner(t, d)
	j := data(t, o.run("blackbox", "coverage", "--host", "Recorder A", "-o", "json"))
	item := j["items"].([]any)[0].(map[string]any)
	if item["detailed"] != true || item["gapsScope"] != "window" {
		t.Fatalf("item: %v", item)
	}
	var host map[string]any
	for _, x := range item["dataTypes"].([]any) {
		if m := x.(map[string]any); m["type"] == "host_metrics" {
			host = m
		}
	}
	if host == nil || host["recorded"] != true || host["stale"] != false {
		t.Errorf("host_metrics should be recorded and fresh: %v", item["dataTypes"])
	}
	// the clock moves on six minutes with the same recording: now it is stale
	bbClock.mu.Lock()
	bbClock.t = bbClock.t.Add(6 * time.Minute)
	bbClock.mu.Unlock()
	d.serie = bbLiveSerie(now.Add(-30 * time.Second))
	j = data(t, o.run("blackbox", "coverage", "--id", bbCLIID, "-o", "json"))
	host = nil
	for _, x := range j["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		if m := x.(map[string]any); m["type"] == "host_metrics" {
			host = m
		}
	}
	if host == nil || host["stale"] != true {
		t.Errorf("six minutes later host_metrics should be stale: %v", host)
	}
	if r := o.run("blackbox", "coverage", "--id", bbCLIID); r.code != 0 || !strings.Contains(r.out, "host_metrics") {
		t.Errorf("%+v", r)
	}
}

func TestBlackboxCoverageNoneSaved(t *testing.T) {
	d := newBBDash()
	d.items = nil
	o := newBBOwner(t, d)
	r := o.run("blackbox", "coverage")
	if r.code != 0 || !strings.Contains(r.out, "No Blackbox is saved yet") {
		t.Fatalf("%+v", r)
	}
	if r := o.run("blackbox", "coverage", "--host", "Nope", "--json"); r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
		t.Errorf("an unknown host with none saved: %+v", r)
	}
}

// A missing stretch of a line is printed as a gap with its own record id, never as a zero.
func TestBlackboxSeriesPrintsMissingStretches(t *testing.T) {
	d := newBBDash()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ms := func(m int) float64 { return float64(t0.Add(time.Duration(m) * time.Minute).UnixMilli()) }
	d.serie["lines"] = []any{map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "%", "points": [][]float64{
		{ms(0), 10, 5, 20}, {ms(1), 11, 5, 20}, {ms(2), 12, 5, 20}, {ms(30), 40, 30, 50}, {ms(31), 41, 30, 50}}}}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Missing stretches", "MISSING STRETCHES", "2026-12-01T10:03:00Z", "2026-12-01T10:30:00Z", bbCLIID + ":linegap:"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("series lacks %q:\n%s", want, r.out)
		}
	}
	j := data(t, o.run("blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host", "-o", "json"))
	lines, _ := j["lines"].([]any)
	if gaps, _ := lines[0].(map[string]any)["gaps"].([]any); len(gaps) == 0 {
		t.Errorf("the json has no gap: %v", lines[0])
	}
}

func TestBlackboxHostHelpExplainsItself(t *testing.T) {
	for _, sp := range blackboxReadSpecs() {
		long := sp.command(&state{}).Long
		if !strings.Contains(long, "--host") || !strings.Contains(long, "UTC") {
			t.Errorf("%s: the help does not explain --host and UTC", sp.op)
		}
	}
}
