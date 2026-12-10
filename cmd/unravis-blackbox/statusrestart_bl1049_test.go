package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-1049: `unravis-blackbox status` shows the restart state the Unravis app keeps. The recorder program cannot see the app's marker, so it
// asks the app over the verified local pipe, and only when no --folder is given (then the status is the one of the recorder on this PC).
// When the app is not running it asks nothing more and prints exactly what it printed before.

func appSays(raw string, asked *int) func(context.Context) []byte {
	return func(context.Context) []byte {
		*asked++
		if raw == "" {
			return nil
		}
		return []byte(raw)
	}
}

func restartAnswer(t *testing.T, since time.Time, elapsed int, waiting bool) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"restarting": statuscards.Restarting{Since: since, Reason: "apply", WaitingForWindows: waiting, ElapsedSeconds: elapsed, GraceSeconds: statuscards.RestartGraceSeconds}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBL1049StatusShowsTheRestartLineWhileTheAppRestarts(t *testing.T) {
	since := time.Date(2026, 12, 10, 9, 30, 15, 0, time.UTC)
	for _, waiting := range []bool{false, true} {
		asked := 0
		r := newRig(t)
		r.d.restartStatus = appSays(restartAnswer(t, since, 20, waiting), &asked)
		code, out, errs := r.do("status")
		if code != 0 || errs != "" || asked != 1 {
			t.Fatalf("code %d asked %d out %q err %q", code, asked, out, errs)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if lines[0] != statuscards.RestartLine(since) || !strings.HasPrefix(lines[0], "Applying your change: the recorder is restarting (since ") {
			t.Fatalf("first line = %q", lines[0])
		}
		wantSecond := statuscards.RestartMessage
		if waiting {
			wantSecond = statuscards.RestartWindows
		}
		if len(lines) != 2 || lines[1] != wantSecond {
			t.Fatalf("lines = %q, want second %q", lines, wantSecond)
		}
		code, out, _ = r.do("status", "--json")
		var got map[string]any
		if code != 0 || json.Unmarshal([]byte(out), &got) != nil {
			t.Fatalf("code %d out %q", code, out)
		}
		rs, _ := got["restarting"].(map[string]any)
		if got["ok"] != true || got["state"] != statuscards.StateRestarting || rs["reason"] != "apply" || rs["waitingForWindows"] != waiting || rs["graceSeconds"] != float64(90) || rs["since"] == nil {
			t.Fatalf("json = %v", got)
		}
	}
}

func TestBL1049StatusAfterTheGraceSaysWhatToCheck(t *testing.T) {
	asked := 0
	r := newRig(t)
	r.d.restartStatus = appSays(restartAnswer(t, time.Now(), 95, false), &asked)
	code, _, errs := r.do("status")
	if code == 0 || !strings.Contains(errs, statuscards.RestartUnreachable) || strings.Contains(errs, statuscards.RestartHeadline) {
		t.Fatalf("code %d err %q", code, errs)
	}
	code, out, _ := r.do("status", "--json")
	var got map[string]any
	if code == 0 || json.Unmarshal([]byte(out), &got) != nil || got["restarting"] == nil || !strings.Contains(got["message"].(string), statuscards.RestartUnreachable) {
		t.Fatalf("code %d out %q", code, out)
	}
}

func TestBL1049StatusSaysRestartedOnce(t *testing.T) {
	dir, last := statusFolder(t)
	r := statusRig(t, last)
	r.d.restartStatus = func(context.Context) []byte { return []byte(`{"restartNote":"Restarted. Recording again."}`) }
	// Without --folder there is no recording folder known in the rig: the note rides on that answer.
	_, _, errs := r.do("status")
	if !strings.Contains(errs, statuscards.RestartedMessage) {
		t.Fatalf("err %q", errs)
	}
	// With --folder the app is not asked: that status is not necessarily this PC's recorder.
	asked := 0
	r.d.restartStatus = appSays(restartAnswer(t, time.Now(), 5, false), &asked)
	code, out, _ := r.do("status", "--folder", dir)
	if code != 0 || asked != 0 || strings.Contains(out, statuscards.RestartHeadline) {
		t.Fatalf("code %d asked %d out %q", code, asked, out)
	}
}

// App not running, or an answer that is not the marker: nothing extra, the same words as before.
func TestBL1049StatusPrintsNothingExtraWithoutTheApp(t *testing.T) {
	base := newRig(t)
	_, wantOut, wantErr := base.do("status", "--json")
	for name, raw := range map[string]string{"no app": "", "garbage": "not json", "empty marker": `{}`, "zero since": `{"restarting":{"reason":"apply"}}`} {
		asked := 0
		r := newRig(t)
		r.d.restartStatus = appSays(raw, &asked)
		_, out, errs := r.do("status", "--json")
		if asked != 1 || out != wantOut || errs != wantErr {
			t.Errorf("%s: asked %d out %q (want %q) err %q", name, asked, out, wantOut, errs)
		}
	}
	// A recorder program with no app hook at all behaves the same.
	r := newRig(t)
	r.d.restartStatus = nil
	if _, out, _ := r.do("status", "--json"); out != wantOut {
		t.Errorf("out %q, want %q", out, wantOut)
	}
}

func TestBL1049StatusHelpMentionsTheRestartLine(t *testing.T) {
	if h := verbHelp["status"]; !strings.Contains(h, "Applying your change") || !strings.Contains(h, "restarting") {
		t.Fatalf("status help: %q", h)
	}
}
