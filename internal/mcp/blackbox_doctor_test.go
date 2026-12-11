package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func newDoctorFake(t *testing.T, status int, reply map[string]any) (*bbcFake, *[]string) {
	t.Helper()
	f := newBbcFake(t)
	var hits []string
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.Path)
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"PLANTED-RAW-SERVER-ERROR C:\\Users\\alice\\secret"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(reply)
	})
	return f, &hits
}

func TestBlackboxDoctorHealthy(t *testing.T) {
	f, hits := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-11T10:00:00+02:00",
		"verdict":   "healthy",
		"say":       "All checks passed.",
		"elevated":  true,
		"checks": []any{
			map[string]any{
				"id":    "host-service",
				"state": "ok",
				"say":   "The UnravisBlackbox service is running.",
				"facts": map[string]any{"leakyPath": `C:\Users\alice\data`},
			},
		},
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	if len(*hits) != 1 || (*hits)[0] != "GET /api/blackbox/this-pc/doctor" {
		t.Fatalf("unexpected hits: %v", *hits)
	}
	if got["supported"] != true || got["verdict"] != "healthy" || got["at"] != "2026-12-11T08:00:00Z" {
		t.Fatalf("unexpected result: %v", got)
	}
	text, _ := got["text"].(string)
	lines := strings.Split(text, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines for healthy report (verdict + read-only), got %d: %q", len(lines), text)
	}
	if !strings.Contains(lines[0], "healthy") {
		t.Errorf("first line should name verdict: %q", lines[0])
	}
	if !strings.Contains(lines[len(lines)-1], "nothing was") {
		t.Errorf("last line should say nothing was changed: %q", lines[len(lines)-1])
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "leakyPath") || strings.Contains(string(raw), "alice") || strings.Contains(string(raw), "elevated") {
		t.Errorf("disallowed fields leaked into result: %s", raw)
	}
}

func TestBlackboxDoctorFailingWithFixSteps(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-11T10:00:00Z",
		"verdict":   "failing",
		"say":       "One or more checks failed.",
		"checks": []any{
			map[string]any{
				"id":    "elevation",
				"state": "ok",
				"say":   "Running as administrator.",
			},
			map[string]any{
				"id":     "host-service",
				"state":  "fail",
				"reason": "stopped",
				"say":    "The UnravisBlackbox service is stopped.",
				"fix": []string{
					"Open Services and start UnravisBlackbox.",
					"Verify the service startup type is Automatic.",
				},
			},
			map[string]any{
				"id":     "sql-reader",
				"state":  "warn",
				"reason": "not-configured",
				"say":    "SQL Server monitoring is not configured.",
			},
		},
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	if got["verdict"] != "failing" {
		t.Fatalf("verdict = %v, want failing", got["verdict"])
	}
	text, _ := got["text"].(string)
	if strings.Contains(text, "elevation:") {
		t.Errorf("ok check should not appear in text: %q", text)
	}
	for _, want := range []string{
		"failing",
		"host-service: The UnravisBlackbox service is stopped.",
		"  1. Open Services and start UnravisBlackbox.",
		"  2. Verify the service startup type is Automatic.",
		"sql-reader: SQL Server monitoring is not configured.",
		"Read-only check: nothing was",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text missing %q:\n%s", want, text)
		}
	}
}

func TestBlackboxDoctorUnsupported(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": false,
		"say":       "Doctor is only supported on Windows.",
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	if got["supported"] != false || got["verdict"] != "unknown" {
		t.Fatalf("unexpected unsupported result: %v", got)
	}
	checks, ok := got["checks"].([]any)
	if !ok || len(checks) != 0 {
		t.Fatalf("checks should be empty array, got %#v", got["checks"])
	}
	text, _ := got["text"].(string)
	if !strings.Contains(text, "not supported") || !strings.Contains(text, "nothing was") {
		t.Errorf("unexpected unsupported text: %q", text)
	}
}

func TestBlackboxDoctorUnknownStateAndVerdictRefused(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply map[string]any
	}{
		{
			name: "unknown state",
			reply: map[string]any{
				"supported": true,
				"verdict":   "failing",
				"checks": []any{
					map[string]any{"id": "host-service", "state": "PLANTED_STATE", "say": "bad"},
				},
			},
		},
		{
			name: "unknown verdict",
			reply: map[string]any{
				"supported": true,
				"verdict":   "PLANTED_VERDICT",
				"checks":    []any{},
			},
		},
		{
			name: "empty verdict when supported",
			reply: map[string]any{
				"supported": true,
				"verdict":   "",
				"checks":    []any{},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := newDoctorFake(t, 0, tc.reply)
			_, err := f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`))
			if Code(err) != CodeInternal {
				t.Fatalf("got err %v (code %s), want %s", err, Code(err), CodeInternal)
			}
			if strings.Contains(err.Error(), "PLANTED") {
				t.Errorf("error leaked raw server text: %v", err)
			}
		})
	}
}

func TestBlackboxDoctorStringAndSliceCaps(t *testing.T) {
	manyChecks := make([]any, 0, 30)
	manyFix := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		manyFix = append(manyFix, "FIX\x00\u202e"+strings.Repeat("x", 350))
	}
	for i := 0; i < 30; i++ {
		manyChecks = append(manyChecks, map[string]any{
			"id":     "ID\x00" + strings.Repeat("a", 80),
			"state":  "fail",
			"reason": "REASON\u202e" + strings.Repeat("b", 80),
			"say":    "SAY\x1b" + strings.Repeat("c", 450),
			"fix":    manyFix,
		})
	}
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "V\x00" + strings.Repeat("v", 80),
		"at":        "2026-12-11T10:00:00Z",
		"verdict":   "failing",
		"say":       "TOP\x00\u202e" + strings.Repeat("d", 450),
		"checks":    manyChecks,
	})
	raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
	var out BlackboxDoctorResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if utf8.RuneCountInString(out.Version) != bbDocMaxID {
		t.Errorf("version len = %d, want %d", utf8.RuneCountInString(out.Version), bbDocMaxID)
	}
	if utf8.RuneCountInString(out.Say) != bbDocMaxSay {
		t.Errorf("say len = %d, want %d", utf8.RuneCountInString(out.Say), bbDocMaxSay)
	}
	if len(out.Checks) != bbDocMaxChecks {
		t.Fatalf("checks len = %d, want %d", len(out.Checks), bbDocMaxChecks)
	}
	c := out.Checks[0]
	if utf8.RuneCountInString(c.ID) != bbDocMaxID || utf8.RuneCountInString(c.Reason) != bbDocMaxID || utf8.RuneCountInString(c.Say) != bbDocMaxSay {
		t.Errorf("check string caps wrong: id=%d reason=%d say=%d", utf8.RuneCountInString(c.ID), utf8.RuneCountInString(c.Reason), utf8.RuneCountInString(c.Say))
	}
	if len(c.Fix) != bbDocMaxFixSteps {
		t.Fatalf("fix len = %d, want %d", len(c.Fix), bbDocMaxFixSteps)
	}
	if utf8.RuneCountInString(c.Fix[0]) != bbDocMaxFixStep {
		t.Errorf("fix step len = %d, want %d", utf8.RuneCountInString(c.Fix[0]), bbDocMaxFixStep)
	}
	if strings.ContainsAny(raw, "\x00\x1b\u202e") || strings.Contains(raw, `\u0000`) || strings.Contains(raw, `\u202e`) {
		t.Errorf("control characters not stripped: %s", raw)
	}
}

func TestBlackboxDoctorNoRawErrorText(t *testing.T) {
	f, _ := newDoctorFake(t, http.StatusInternalServerError, nil)
	_, err := f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for 500 status")
	}
	if strings.Contains(err.Error(), "PLANTED-RAW-SERVER-ERROR") || strings.Contains(err.Error(), "alice") {
		t.Errorf("error leaked raw server text: %v", err)
	}
}

func TestBlackboxDoctorExtraArgumentAndScopeRefused(t *testing.T) {
	f, hits := newDoctorFake(t, 0, map[string]any{"supported": true, "verdict": "healthy", "checks": []any{}})
	for _, args := range []string{`{"extra":1}`, `{"host":"srv"}`, `[]`} {
		_, err := f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(args))
		if Code(err) != CodeInvalidArguments {
			t.Errorf("%s: got err %v, want %s", args, err, CodeInvalidArguments)
		}
	}
	for _, b := range []*Bridge{f.bridge(WithSources([]string{"s1"})), f.bridge(WithSources(nil))} {
		_, err := b.call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`))
		var ce *CodedError
		if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired || ce.Msg != bbScopeRefused {
			t.Errorf("scoped bridge: got %v", err)
		}
	}
	if len(*hits) != 0 {
		t.Fatalf("expected 0 HTTP requests, got %v", *hits)
	}
}

func TestBlackboxDoctorCatalogEntry(t *testing.T) {
	var found map[string]any
	for _, d := range connectionTools() {
		if d["name"] == "blackbox_doctor" {
			found = d
			break
		}
	}
	if found == nil {
		t.Fatal("blackbox_doctor not found in connectionTools()")
	}
	ann := found["annotations"].(map[string]any)
	if ann["readOnlyHint"] != true || ann["destructiveHint"] != false || ann["idempotentHint"] != true || ann["openWorldHint"] != false {
		t.Errorf("unexpected annotations: %v", ann)
	}
	schema := found["inputSchema"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Errorf("inputSchema should forbid additionalProperties: %v", schema)
	}
}
