package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// hostReadingAnswer is the route's answer with hostile text, a secret, file names and statement text planted in it.
func (f *bbFake) hostReadingAnswer() map[string]any {
	return map[string]any{
		"step": map[string]any{"number": 9, "name": "Host", "readiness": "Ready", "reasons": []string{}, "nutshell": "Was it the host?",
			"findings": []string{"Host CPU stayed busy.\u202e password=PLANTED-PASSWORD"}, "statementText": "SELECT PLANTED-SQL FROM t"},
		"h1": "yes", "gaps": []any{map[string]any{"window": "incident", "start": "2026-12-01T09:10:00Z", "end": "2026-12-01T09:12:00Z", "minutes": 2, "kind": "gap"}},
		"onset": "2026-12-01T09:05:00Z", "topProcess": "w3wp\x07", "covered": 58, "note": "Host CPU stayed busy.",
		"read":      map[string]any{"files": 2, "samples": 100, "torn": 1, "dropped": []string{"PLANTED-FILE-A"}, "missing": []string{"PLANTED-FILE-B"}},
		"state":     map[string]any{"state": "running", "label": "Running", "detail": "PLANTED-DETAIL"},
		"statement": "SELECT PLANTED-SQL FROM t",
	}
}

func TestBlackboxHostReadingCopiesNamedFieldsOnly(t *testing.T) {
	f := newBBFake(t)
	args := map[string]any{"id": bbTestID, "start": "2026-12-01T09:00:00Z", "end": "2026-12-01T10:00:00Z", "compareStart": "2026-11-30T09:00:00Z", "compareEnd": "2026-11-30T10:00:00Z"}
	got, err := f.bridge().call(context.Background(), "blackbox_get_host_reading", bbArgsOf(args))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	text := string(raw)
	for _, bad := range []string{"PLANTED-SQL", "PLANTED-PASSWORD", "PLANTED-FILE", "PLANTED-DETAIL", "\u202e", `\u0007`, "statement"} {
		if strings.Contains(text, bad) {
			t.Errorf("answer contains %q: %s", bad, text)
		}
	}
	for _, want := range []string{`"h1":"yes"`, `"readiness":"Ready"`, `"topProcess":"w3wp"`, `"covered":58`, "Host CPU stayed busy."} {
		if !strings.Contains(text, want) {
			t.Errorf("answer lacks %s: %s", want, text)
		}
	}
	if hits := f.hitList(); !strings.Contains(hits, "POST /api/blackbox/"+bbTestID+"/host-reading") {
		t.Errorf("hits: %s", hits)
	}
}

func TestBlackboxHostReadingRefusesBadArgumentsBeforeAsking(t *testing.T) {
	f := newBBFake(t)
	for _, a := range []string{`{}`, `{"id":"` + bbTestID + `","start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z"}`,
		`{"id":"` + bbTestID + `","start":"2026-12-01T09:00:00Z","end":"2026-12-09T10:00:00Z","compareStart":"2026-11-30T09:00:00Z","compareEnd":"2026-11-30T10:00:00Z"}`} {
		if _, err := f.bridge().call(context.Background(), "blackbox_get_host_reading", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if f.count() != 0 {
		t.Errorf("requests were made: %s", f.hitList())
	}
}
