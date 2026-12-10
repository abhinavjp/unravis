package cmdtree

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-1049: `unravis blackbox status` says in its first line that the app is restarting the recorder, and -o json carries the same
// restarting object the AI tool does. Without a restart the output has no such line and no such field.

func TestBL1049BlackboxStatusShowsTheRestartLine(t *testing.T) {
	d := newBBDash()
	d.restarting = map[string]any{"since": "2026-12-10T09:30:15Z", "reason": "update", "waitingForWindows": false, "elapsedSeconds": 12, "graceSeconds": 90}
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	first := strings.SplitN(r.out, "\n", 2)[0]
	if !strings.HasPrefix(first, "Applying your change: the recorder is restarting (since ") {
		t.Errorf("first line = %q\n%s", first, r.out)
	}
	if !strings.Contains(r.out, statuscards.RestartMessage) {
		t.Errorf("the plain sentence is missing:\n%s", r.out)
	}
	for _, bad := range []string{"Unreachable", "Not read", "Recording is stopped"} {
		if strings.Contains(r.out, bad) {
			t.Errorf("the table shows %q during a restart:\n%s", bad, r.out)
		}
	}
	got := data(t, o.run("blackbox", "status", "-o", "json"))
	rs, _ := got["restarting"].(map[string]any)
	if rs["reason"] != "update" || rs["since"] == nil || rs["waitingForWindows"] != false {
		t.Fatalf("json restarting = %v", got["restarting"])
	}
	// Past the 90 seconds the line is gone (the card says what to check instead).
	d.mu.Lock()
	d.restarting = map[string]any{"since": "2026-12-10T09:30:15Z", "reason": "update", "waitingForWindows": false, "elapsedSeconds": 95, "graceSeconds": 90}
	d.mu.Unlock()
	if r := o.run("blackbox", "status"); strings.Contains(r.out, "Applying your change: the recorder is restarting") {
		t.Errorf("the neutral line stayed after the grace:\n%s", r.out)
	}
}

func TestBL1049BlackboxStatusWithoutARestartHasNoLineAndNoField(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	r := o.run("blackbox", "status")
	if r.code != 0 || strings.Contains(r.out, "Applying your change") || strings.Contains(r.out, "restarting") {
		t.Fatalf("%+v", r)
	}
	if j := o.run("blackbox", "status", "-o", "json"); strings.Contains(j.out, "restarting") {
		t.Errorf("json has a restart field: %s", j.out)
	}
}
