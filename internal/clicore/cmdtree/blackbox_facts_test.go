package cmdtree

import (
	"strings"
	"testing"
)

func bbFactsDash() *bbDash {
	d := newBBDash()
	d.facts = map[string]any{
		"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "state": map[string]any{"state": "running", "label": "Running", "detail": "key ubk-PLANTEDSECRET"},
		"read": map[string]any{"files": 1, "samples": 60},
		"facts": map[string]any{"readings": 2, "changesMore": 0,
			"latest": map[string]any{"t": "2026-12-01T10:00:00Z", "os": "Windows Server 2019 Standard", "iis": "10.0", "zone": "GMT Standard Time", "dotNetRelease": 528049,
				"pendingReboot": true, "bootTime": "2026-12-01T09:55:00Z",
				"sql":          []any{map[string]any{"instance": "MSSQLSERVER", "version": "16.0.1000.6"}},
				"services":     []any{map[string]any{"name": "W3SVC", "state": "stopped", "start": "auto"}},
				"certificates": []any{map[string]any{"id": "aabbccdd", "notAfter": "2026-12-10T00:00:00Z", "daysLeft": 9, "state": "ends-soon", "subject": "CN=PLANTED-SUBJECT"}},
				"unread":       []any{}},
			"changes": []any{map[string]any{"t": "2026-12-01T10:00:00Z", "what": "boot-time", "from": "2026-11-20T03:00:00Z", "to": "2026-12-01T09:55:00Z"},
				map[string]any{"t": "2026-12-01T10:00:00Z", "what": "service-state", "name": "W3SVC", "from": "running", "to": "stopped"}}},
	}
	return d
}

func TestBlackboxFactsPrintsLatestAndChanges(t *testing.T) {
	d := bbFactsDash()
	o := newBBOwner(t, d)
	r := o.run("blackbox", "facts", "--host", "Recorder A", "--start", bbStart, "--end", bbEnd)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Blackbox Recorder A.", "FACT", "pending reboot", "yes", "sql MSSQLSERVER", "16.0.1000.6", "SERVICE", "W3SVC", "stopped", "CERTIFICATE", "aabbccdd", "ends-soon",
		"Changes between readings", "boot-time", "service-state", "RECORD ID", bbCLIID + ":fact:"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("table lacks %q:\n%s", want, r.out)
		}
	}
	for _, bad := range []string{"PLANTED", "CN="} {
		if strings.Contains(r.out, bad) {
			t.Errorf("leaks %q:\n%s", bad, r.out)
		}
	}
	if !strings.Contains(d.body["POST /api/blackbox/"+bbCLIID+"/facts"], bbStart) {
		t.Errorf("the window was not sent: %v", d.body)
	}
	j := data(t, o.run("blackbox", "facts", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "-o", "json"))
	if j["timeZone"] != "UTC" || j["readings"] != float64(2) || j["id"] != bbCLIID {
		t.Errorf("json: %v", j)
	}
}

func TestBlackboxFactsHelpAndErrors(t *testing.T) {
	d := bbFactsDash()
	o := newBBOwner(t, d)
	for _, args := range [][]string{
		{"blackbox", "facts", "--start", bbStart, "--end", bbEnd},
		{"blackbox", "facts", "--host", "Recorder A", "--start", bbStart, "--end", "2026-12-03T11:00:00Z"},
		{"blackbox", "facts", "--host", "Recorder A", "--start", "2026-12-01T10:00:00", "--end", bbEnd},
	} {
		if r := o.run(append(args, "--json")...); r.code != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	long := blackboxFactsSpec.command(&state{}).Long
	for _, want := range []string{"Examples:", "unravis blackbox facts", "never by its subject"} {
		if !strings.Contains(long, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
