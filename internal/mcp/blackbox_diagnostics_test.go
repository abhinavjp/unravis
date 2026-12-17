package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// GAP-23: blackbox_get_diagnostics against the fake app. The log of the real route holds 200 lines and a ready-to-copy text; hostile text and secrets
// are planted in them, and none of it may reach the answer unscrubbed.

func (f *bbFake) diagAnswer() map[string]any {
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("2026-12-01T10:%02d:00.000Z round n=%d err=-", i%60, i))
	}
	lines = append(lines,
		`2026-12-01T10:41:00.000Z update detail=failed token=PLANTED-TOKEN-1234 at C:\ProgramData\Rec\update.log host SRV-PLANTED-01 password=PLANTED-PASSWORD`, // winok: planted text compared as a string, never opened as a path
		"2026-12-01T10:42:00.000Z beat rounds=3\u202e hidden\x07")
	return map[string]any{
		"state": "late", "label": "Running late\u202e", "detail": "The newest sample is 9 minutes old. key ubk-PLANTEDSECRET",
		"headline": "The host read was still running.",
		"findings": []any{
			map[string]any{"code": "host-slow", "cause": true, "title": "The host read was still running.", "detail": "In 4 round(s) the basic read had not finished."},
			map[string]any{"code": "suppressed", "cause": false, "title": "Many slow rounds.", "detail": "12 more slow rounds happened than the log has room to list one by one.\x07"},
		},
		"lines": 42, "log": strings.Join(lines, "\n"),
		"text": "Unravis Blackbox diagnostics PLANTED-COPY-TEXT",
	}
}

func TestBlackboxDiagnosticsGivesVerdictFindingsAndScrubbedNewestLines(t *testing.T) {
	f := newBBFake(t)
	got, err := f.bridge().call(context.Background(), "blackbox_get_diagnostics", bbArgsOf(map[string]any{"id": bbTestID}))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var out struct {
		ID          string `json:"id"`
		HostName    string `json:"hostName"`
		StateDetail string `json:"stateDetail"`
		Headline    string `json:"headline"`
		CauseFound  bool   `json:"causeFound"`
		LogLines    int    `json:"logLines"`
		State       struct{ State, Label string }
		Findings    []struct {
			Code  string
			Cause bool
		} `json:"findings"`
		NewestLines []string `json:"newestLines"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != bbTestID || out.State.State != "late" || !out.CauseFound || out.Headline != "The host read was still running." || out.LogLines != 42 || len(out.Findings) != 2 || out.Findings[0].Code != "host-slow" || !out.Findings[0].Cause || out.Findings[1].Cause {
		t.Errorf("answer = %s", raw)
	}
	if len(out.NewestLines) != bbDiagMaxLines {
		t.Fatalf("newest lines: %d, want %d", len(out.NewestLines), bbDiagMaxLines)
	}
	text := string(raw)
	// the scrub test: a planted token, password and control characters never reach the answer; the route's own copy text and 200-line log are not passed on
	for _, bad := range []string{"PLANTED-TOKEN-1234", "PLANTED-PASSWORD", "PLANTED-COPY-TEXT", "\u202e", "\x07", `"text"`, `"log"`} {
		if strings.Contains(text, bad) {
			t.Errorf("answer contains %q: %s", bad, text)
		}
	}
	if !strings.Contains(out.NewestLines[len(out.NewestLines)-1], "beat rounds=3") {
		t.Errorf("the newest line is not last: %q", out.NewestLines[len(out.NewestLines)-1])
	}
	if strings.Contains(strings.Join(out.NewestLines, "\n"), " update ") || strings.Contains(text, "SRV-PLANTED-01") {
		t.Errorf("the update line was kept: %v", out.NewestLines)
	}
	if hits := f.hitList(); !strings.Contains(hits, "GET /api/blackbox/"+bbTestID+"/diagnostics") {
		t.Errorf("hits: %s", hits)
	}
}

func TestBlackboxDiagnosticsCutsLongLinesAndRefusesBadArguments(t *testing.T) {
	if lines := bbDiagTail(strings.Repeat("x", 5000) + "\nshort"); len(lines) != 2 || len(lines[0]) > bbDiagLineBytes+20 || lines[1] != "short" {
		t.Errorf("lines = %q", lines)
	}
	f := newBBFake(t)
	for _, a := range []string{`{}`, `{"id":"../x"}`, `{"id":"` + bbTestID + `","host":"A"}`, `{"id":"` + bbTestID + `","start":"x"}`} {
		if _, err := f.bridge().call(context.Background(), "blackbox_get_diagnostics", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if f.count() != 0 {
		t.Errorf("requests were made before the arguments were checked: %s", f.hitList())
	}
	if _, err := f.bridge(WithSources([]string{"s1"})).call(context.Background(), "blackbox_get_diagnostics", bbArgsOf(map[string]any{"id": bbTestID})); err == nil {
		t.Errorf("a scoped bridge was served")
	}
}

func TestBlackboxDiagnosticsTailDropsUpdateLinesAndMasksPaths(t *testing.T) {
	log := "2026-12-01T10:00:00.000Z round n=1 err=-\n" +
		`2026-12-01T10:01:00.000Z update result=failed detail=access denied for DOMAIN\user C:\x\y \\SRV\share` + "\n" +
		`2026-12-01T10:02:00.000Z beat note=DOMAIN\user rounds=3` + "\n"
	lines := bbDiagTail(log)
	text := strings.Join(lines, "\n")
	if len(lines) != 2 || strings.Contains(text, "update") || strings.Contains(text, "DOMAIN") || strings.Contains(text, `C:\x`) || strings.Contains(text, "SRV") {
		t.Errorf("lines = %q", lines)
	}
	if !strings.Contains(lines[1], "[path]") || !strings.Contains(lines[1], "rounds=3") {
		t.Errorf("the path word was not masked: %q", lines[1])
	}
}
