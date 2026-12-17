package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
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
	if !strings.Contains(lines[len(lines)-1], "nothing was") || !strings.Contains(lines[len(lines)-1], "Nothing in this tool can run a fix.") {
		t.Errorf("last line should say nothing was changed and nothing can run a fix: %q", lines[len(lines)-1])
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
		"host-service: The UnravisBlackbox service is installed but stopped.",
		"  1. Run as administrator: unravis-blackbox start",
		"sql-reader: SQL Server recording is not configured on this machine.",
		"  1. Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql",
		"In the Unravis app (Check this PC), after you approve the Windows prompt, these can be run for you:",
		"Read-only check: nothing was started, stopped, installed, or changed. Nothing in this tool can run a fix.",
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
	if _, hasAt := got["at"]; hasAt {
		t.Fatalf("at should be absent for unsupported result, got %v", got["at"])
	}
	if got["say"] != bbDocUnsupportedSay {
		t.Fatalf("say = %q, want %q", got["say"], bbDocUnsupportedSay)
	}
	checks, ok := got["checks"].([]any)
	if !ok || len(checks) != 0 {
		t.Fatalf("checks should be empty array, got %#v", got["checks"])
	}
	text, _ := got["text"].(string)
	if strings.Contains(text, "Windows") {
		t.Errorf("unsupported text should not echo app say: %q", text)
	}
	if !strings.Contains(text, bbDocUnsupportedSay) || !strings.Contains(text, "nothing was") {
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

func TestBlackboxDoctorCheckSliceCap(t *testing.T) {
	manyChecks := make([]any, 0, 30)
	for i := 0; i < 30; i++ {
		manyChecks = append(manyChecks, map[string]any{
			"id":     "host-service",
			"state":  "fail",
			"reason": "stopped",
			"say":    "HOSTILE\x1b" + strings.Repeat("c", 450),
			"fix":    []string{"HOSTILE_FIX\x00\u202e"},
		})
	}
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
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
	if len(out.Checks) != bbDocMaxChecks {
		t.Fatalf("checks len = %d, want %d", len(out.Checks), bbDocMaxChecks)
	}
	if strings.Contains(raw, "HOSTILE") || strings.Contains(raw, "TOP") {
		t.Errorf("hostile upstream text leaked into result: %s", raw)
	}
	if strings.ContainsAny(raw, "\x00\x1b\u202e") || strings.Contains(raw, `\u0000`) || strings.Contains(raw, `\u202e`) {
		t.Errorf("control characters not stripped: %s", raw)
	}
}

func TestBlackboxDoctorRedactsHostileSayWithRegistry(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-11T10:00:00Z",
		"verdict":   "degraded",
		"say":       `DOMAIN\bob is in C:\Users\bob`,
		"checks": []any{
			map[string]any{
				"id":     "program-folder-rights",
				"state":  "warn",
				"reason": "named-account-can-write",
				"say":    `DOMAIN\bob can change files in C:\Users\bob\bin`,
				"fix":    []string{`Remove DOMAIN\bob from C:\Users\bob`},
			},
		},
	})
	raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
	for _, leak := range []string{"bob", "DOMAIN", `C:\Users`, "C:\\\\Users"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("account or path %q leaked into result: %s", leak, raw)
		}
	}
	var out BlackboxDoctorResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Checks) != 1 {
		t.Fatalf("checks len = %d, want 1", len(out.Checks))
	}
	wantSay := "An extra account can change files in the recorder's program folder, so it could replace the recorder program"
	if out.Checks[0].Say != wantSay {
		t.Errorf("say = %q, want %q", out.Checks[0].Say, wantSay)
	}
	if len(out.Checks[0].Fix) != 1 || !strings.Contains(out.Checks[0].Fix[0], "No action is required") {
		t.Errorf("unexpected fix: %v", out.Checks[0].Fix)
	}
}

func TestBlackboxDoctorUnknownReasonAndUnknownID(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-11T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{
				"id":     "host-service",
				"state":  "fail",
				"reason": "planted-reason",
				"say":    `C:\Users\bob secret`,
				"fix":    []string{"evil step"},
			},
			map[string]any{
				"id":     "planted-id",
				"state":  "fail",
				"reason": "stopped",
				"say":    "hidden secret",
			},
		},
	})
	raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
	for _, leak := range []string{"planted-reason", "planted-id", "bob", "evil step", "hidden secret"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("leaked %q in %s", leak, raw)
		}
	}
	var out BlackboxDoctorResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.DroppedChecks != 1 {
		t.Errorf("droppedChecks = %d, want 1", out.DroppedChecks)
	}
	if len(out.Checks) != 1 {
		t.Fatalf("checks len = %d, want 1", len(out.Checks))
	}
	c := out.Checks[0]
	if c.Reason != "unknown" || c.Say != bbDocUnknownSay || len(c.Fix) != 0 {
		t.Errorf("unexpected unknown-reason check: %+v", c)
	}
}

func TestBlackboxDoctorOKCheckDropsSayAndFix(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-11T10:00:00Z",
		"verdict":   "healthy",
		"checks": []any{
			map[string]any{
				"id":     "elevation",
				"state":  "ok",
				"reason": "extra",
				"say":    "Running as administrator.",
				"fix":    []string{"should-be-dropped"},
			},
		},
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	checks := got["checks"].([]any)
	if len(checks) != 1 {
		t.Fatalf("checks len = %d, want 1", len(checks))
	}
	c := checks[0].(map[string]any)
	if c["id"] != "elevation" || c["state"] != "ok" {
		t.Errorf("unexpected ok check: %v", c)
	}
	for _, forbidden := range []string{"say", "fix", "reason"} {
		if _, ok := c[forbidden]; ok {
			t.Errorf("ok check must not carry %q: %v", forbidden, c)
		}
	}
}

func TestBlackboxDoctorAppFailureReasons(t *testing.T) {
	cases := []struct {
		reason  string
		status  int
		wantMsg string
	}{
		{
			reason:  "unavailable",
			status:  http.StatusBadGateway,
			wantMsg: "The Blackbox doctor is not available: the Blackbox program is not installed next to the Unravis app. Install or update the Blackbox from the Blackbox screen, then try again.",
		},
		{
			reason:  "rate",
			status:  http.StatusTooManyRequests,
			wantMsg: "Too many Blackbox calls in a minute. Wait a minute and try again.",
		},
		{
			reason:  "doctor-unreadable",
			status:  http.StatusBadGateway,
			wantMsg: "The Blackbox on this PC did not answer the doctor in a form the app understands. Update the Blackbox from the Blackbox screen, then try again.",
		},
		{
			reason:  "doctor-timeout",
			status:  http.StatusGatewayTimeout,
			wantMsg: "The doctor did not finish in time. Wait a minute and try again; if it keeps happening, run unravis-blackbox doctor on the PC.",
		},
		{
			reason:  "doctor-blocked",
			status:  http.StatusServiceUnavailable,
			wantMsg: "The Blackbox program could not be verified, so the doctor was not run. Reinstall the Blackbox from the Blackbox screen.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.reason, func(t *testing.T) {
			f := newBbcFake(t)
			f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error":  `PLANTED-ERROR C:\Users\bob`,
					"reason": tc.reason,
					"next":   "PLANTED-NEXT",
				})
			})
			_, err := f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`))
			if err == nil {
				t.Fatal("expected error")
			}
			if strings.Contains(err.Error(), "PLANTED") || strings.Contains(err.Error(), "bob") {
				t.Errorf("error leaked upstream free text: %v", err)
			}
			var ce *CodedError
			if !errors.As(err, &ce) || ce.Msg != tc.wantMsg {
				t.Errorf("got %v, want %q", err, tc.wantMsg)
			}
		})
	}
}

func TestBlackboxDoctorVersionPattern(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"1.2.3", "1.2.3"},
		{"2.0.0-rc1+build_5", "2.0.0-rc1+build_5"},
		{`1.2.3 C:\Users\bob`, ""},
		{"v1/2", ""},
		{strings.Repeat("a", 33), ""},
		{"1.2\x00", ""},
	} {
		f, _ := newDoctorFake(t, 0, map[string]any{
			"supported": true,
			"version":   tc.in,
			"at":        "2026-12-11T10:00:00Z",
			"verdict":   "healthy",
			"checks":    []any{},
		})
		got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
		if got["version"] != tc.want {
			t.Errorf("version(%q) = %q, want %q", tc.in, got["version"], tc.want)
		}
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
	desc, _ := found["description"].(string)
	if !strings.Contains(desc, "Account names and other machine details are not included") || !strings.Contains(desc, "unravis-blackbox doctor") {
		t.Errorf("description should note redaction and PC CLI fallback: %q", desc)
	}
	schema := found["inputSchema"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Errorf("inputSchema should forbid additionalProperties: %v", schema)
	}
}

// BL-1107: verifies the read-only plan returned by blackbox_doctor for disabled, healthy, and unknown reasons.
func TestBL1107DoctorPlan(t *testing.T) {
	t.Run("stopped and disabled service", func(t *testing.T) {
		f, _ := newDoctorFake(t, 0, map[string]any{
			"supported": true,
			"version":   "1.2.3",
			"at":        "2026-12-11T10:00:00Z",
			"verdict":   "failing",
			"checks": []any{
				map[string]any{
					"id":     "host-service",
					"state":  "fail",
					"reason": "start-disabled",
				},
			},
		})
		raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
		var rawMap map[string]any
		if err := json.Unmarshal([]byte(raw), &rawMap); err != nil {
			t.Fatalf("unmarshal map: %v", err)
		}
		if _, ok := rawMap["plan"].([]any); !ok {
			t.Fatalf("plan must be a JSON array, got %#v", rawMap["plan"])
		}
		var out BlackboxDoctorResult
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(out.Plan) != 2 {
			t.Fatalf("plan len = %d, want 2: %+v", len(out.Plan), out.Plan)
		}
		if out.Plan[0].Action != blackbox.FixRepairService || out.Plan[1].Action != blackbox.FixStartRecorder {
			t.Errorf("plan actions = [%s %s], want [repair-service start-recorder]", out.Plan[0].Action, out.Plan[1].Action)
		}
		wantLine := "In the Unravis app (Check this PC), after you approve the Windows prompt, these can be run for you: " + out.Plan[0].Title + "; " + out.Plan[1].Title + "."
		if !strings.Contains(out.Text, wantLine) {
			t.Errorf("text missing plan line %q:\n%s", wantLine, out.Text)
		}
		if !strings.Contains(out.Text, "Nothing in this tool can run a fix.") {
			t.Errorf("text missing read-only fix disclaimer:\n%s", out.Text)
		}
	})

	t.Run("healthy", func(t *testing.T) {
		f, _ := newDoctorFake(t, 0, map[string]any{
			"supported": true,
			"version":   "1.2.3",
			"at":        "2026-12-11T10:00:00Z",
			"verdict":   "healthy",
			"checks": []any{
				map[string]any{"id": "host-service", "state": "ok"},
			},
		})
		raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
		var rawMap map[string]any
		if err := json.Unmarshal([]byte(raw), &rawMap); err != nil {
			t.Fatalf("unmarshal map: %v", err)
		}
		arr, ok := rawMap["plan"].([]any)
		if !ok || len(arr) != 0 {
			t.Fatalf("healthy plan must be empty JSON array, got %#v", rawMap["plan"])
		}
		var out BlackboxDoctorResult
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if out.Plan == nil || len(out.Plan) != 0 {
			t.Fatalf("healthy plan must be empty non-nil slice, got %#v", out.Plan)
		}
		if strings.Contains(out.Text, "In the Unravis app (Check this PC)") {
			t.Errorf("healthy text should not contain plan sentence:\n%s", out.Text)
		}
	})

	t.Run("unknown reason", func(t *testing.T) {
		f, _ := newDoctorFake(t, 0, map[string]any{
			"supported": true,
			"version":   "1.2.3",
			"at":        "2026-12-11T10:00:00Z",
			"verdict":   "failing",
			"checks": []any{
				map[string]any{
					"id":     "host-service",
					"state":  "fail",
					"reason": "unknown-reason-bl1107",
					"fix":    []string{"Run as administrator: unravis-blackbox start"},
				},
			},
		})
		raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
		var out BlackboxDoctorResult
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if out.Plan == nil || len(out.Plan) != 0 {
			t.Fatalf("unknown reason must yield empty non-nil plan, got %#v", out.Plan)
		}
		if strings.Contains(out.Text, "In the Unravis app (Check this PC)") {
			t.Errorf("unknown reason text should not contain plan sentence:\n%s", out.Text)
		}
	})
}

// BL-1107: ensures no non-test Go file in internal/mcp can reach elevated fix execution identifiers.
func TestBL1107PlanIsReadOnly(t *testing.T) {
	forbidden := map[string]bool{
		"RunFix":     true,
		"OSElevator": true,
		"Elevator":   true,
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && forbidden[id.Name] {
				t.Errorf("%s:%d references forbidden identifier %q", name, fset.Position(id.Pos()).Line, id.Name)
			}
			return true
		})
	}
}

func newDoctorAndPortFake(t *testing.T, doctorReply map[string]any, portStatus int, portReply map[string]any) (*bbcFake, *[]string) {
	t.Helper()
	f := newBbcFake(t)
	var hits []string
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.RequestURI())
		if r.URL.Path == "/api/blackbox/this-pc/doctor/sql-port" {
			if portStatus != 0 {
				w.WriteHeader(portStatus)
				_, _ = w.Write([]byte(`{"error":"PLANTED-SQLPORT-RAW-ERROR C:\\Users\\alice\\sql"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(portReply)
			return
		}
		_ = json.NewEncoder(w).Encode(doctorReply)
	})
	return f, &hits
}

// BL-1117: verifies only input validation (unknown id refused without echoing, duplicates collapse, >12 refused).
func TestBL1117DoctorOnlyValidation(t *testing.T) {
	f, hits := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "healthy",
		"checks":    []any{map[string]any{"id": "sql-service", "state": "ok"}},
	}, 0, nil)

	// Unknown id refused without echoing it.
	_, err := f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(`{"only":["PLANTED-UNKNOWN-ID"]}`))
	if Code(err) != CodeInvalidArguments {
		t.Fatalf("unknown id: got err %v (code %s), want %s", err, Code(err), CodeInvalidArguments)
	}
	if strings.Contains(err.Error(), "PLANTED-UNKNOWN-ID") {
		t.Errorf("unknown id leaked into error: %v", err)
	}

	// More than 12 items refused.
	many := `{"only":["elevation","host-service","recording","settings","sql-service","sql-reader","sql-port","sql-install-record","mongo","redis","program-folder-rights","leftovers","elevation"]}`
	_, err = f.bridge().call(context.Background(), "blackbox_doctor", json.RawMessage(many))
	if Code(err) != CodeInvalidArguments {
		t.Fatalf(">12 ids: got err %v (code %s), want %s", err, Code(err), CodeInvalidArguments)
	}
	if len(*hits) != 0 {
		t.Fatalf("invalid inputs must not hit backend: %v", *hits)
	}

	// Duplicates collapse preserving first-seen order.
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{"only":["sql-port","sql-service","sql-port"]}`)
	only, _ := got["only"].([]any)
	if len(only) != 2 || only[0] != "sql-port" || only[1] != "sql-service" {
		t.Fatalf("unexpected deduped only: %#v", got["only"])
	}
}

// BL-1117: verifies the doctor query string is built only from closed ids, never sends quiet=1, and rejects other ops.
func TestBL1117DoctorOnlyQueryBuiltFromClosedIDs(t *testing.T) {
	path, err := bbPathWithOnly(opDoctor, "", []string{"sql-port", "sql-service", "sql-port"})
	if err != nil {
		t.Fatalf("bbPathWithOnly: %v", err)
	}
	if strings.Contains(path, "quiet=") {
		t.Fatalf("path must never send quiet=1: %q", path)
	}
	if !strings.HasPrefix(path, "/api/blackbox/this-pc/doctor?only=") {
		t.Fatalf("unexpected path: %q", path)
	}
	if _, err := bbPathWithOnly(opList, "", []string{"sql-port"}); err == nil {
		t.Error("expected error when passing only to non-doctor op")
	}
	if _, err := bbPathWithOnly(opSQLPort, "", []string{"sql-port"}); err == nil {
		t.Error("expected error when passing only to opSQLPort")
	}
	if _, err := bbPathWithOnly(opDoctor, "", []string{"bad-id"}); err == nil {
		t.Error("expected error for unknown id in bbPathWithOnly")
	}
}

// BL-1117: verifies partial echo and wording on both tool result and MCP envelope.
func TestBL1117DoctorPartialEchoAndWording(t *testing.T) {
	f, _ := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "healthy",
		"partial":   true,
		"only":      []string{"sql-service", "sql-port"},
		"checks":    []any{map[string]any{"id": "sql-service", "state": "ok"}},
	}, 0, nil)
	body, isErr := f.bridge().CallEnvelope(context.Background(), "blackbox_doctor", json.RawMessage(`{"only":["sql-service","sql-port"]}`))
	if isErr {
		t.Fatalf("unexpected error envelope: %s", body)
	}
	var env map[string]any
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env["partial"] != true {
		t.Fatalf("envelope partial = %v, want true", env["partial"])
	}
	say, _ := env["say"].(string)
	if !strings.Contains(say, "Re-checked only sql-service, sql-port") {
		t.Errorf("unexpected partial say: %q", say)
	}
	text, _ := env["text"].(string)
	if !strings.Contains(text, "Re-checked: sql-service, sql-port") {
		t.Errorf("text missing Re-checked line:\n%s", text)
	}
}

// BL-1117: verifies sqlPort is fetched only when a plan item has needsPort and drops invalid/excess candidates.
func TestBL1117DoctorSQLPortOnlyWhenNeedsPort(t *testing.T) {
	// Without needsPort: no sql-port request, no sqlPort block.
	fNoPort, hitsNoPort := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "healthy",
		"checks":    []any{map[string]any{"id": "host-service", "state": "ok"}},
	}, 0, map[string]any{"found": true, "candidates": []any{}})
	gotNoPort := bbcCall(t, fNoPort.bridge(), "blackbox_doctor", `{}`)
	if _, has := gotNoPort["sqlPort"]; has {
		t.Fatalf("expected sqlPort omitted without needsPort, got %v", gotNoPort["sqlPort"])
	}
	for _, h := range *hitsNoPort {
		if strings.Contains(h, "sql-port") {
			t.Fatalf("unexpected sql-port fetch: %v", *hitsNoPort)
		}
	}

	// With needsPort: sql-port is fetched, invalid sources/ports dropped, capped at 8.
	cands := []any{
		map[string]any{"instance": "SECRET-HOST\\SQLEXPRESS", "port": 1433, "source": "registry-static", "listening": true, "dynamic": false},
		map[string]any{"instance": "BAD-PORT", "port": 0, "source": "default", "listening": false, "dynamic": false},
		map[string]any{"instance": "BAD-PORT2", "port": 70000, "source": "default", "listening": false, "dynamic": false},
		map[string]any{"instance": "BAD-SRC", "port": 1434, "source": "evil-source", "listening": true, "dynamic": false},
	}
	for i := 0; i < 10; i++ {
		cands = append(cands, map[string]any{"instance": "EXTRA-INST", "port": 50000 + i, "source": "registry-dynamic", "listening": true, "dynamic": true})
	}
	fPort, hitsPort := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{"id": "sql-port", "state": "fail", "reason": "port-not-set"},
		},
	}, 0, map[string]any{
		"found":      true,
		"say":        "PLANTED-SERVER-SAY",
		"candidates": cands,
	})
	raw := bbcAnswer(t, fPort.bridge(), "blackbox_doctor", `{}`)
	var out BlackboxDoctorResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(*hitsPort) != 2 || !strings.Contains((*hitsPort)[1], "/api/blackbox/this-pc/doctor/sql-port") {
		t.Fatalf("expected doctor + sql-port hits, got %v", *hitsPort)
	}
	if out.SQLPort == nil || !out.SQLPort.Found || len(out.SQLPort.Candidates) != bbDocMaxSQLPortCandidates {
		t.Fatalf("unexpected sqlPort: %+v", out.SQLPort)
	}
	if out.SQLPort.Candidates[0].Port != 1433 || out.SQLPort.Candidates[0].Source != "registry-static" {
		t.Errorf("unexpected first candidate: %+v", out.SQLPort.Candidates[0])
	}
}

// BL-1117: verifies sqlPort omits instance names, paths and server say text.
func TestBL1117DoctorSQLPortNoHostileText(t *testing.T) {
	f, _ := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{"id": "sql-port", "state": "fail", "reason": "port-not-set"},
		},
	}, 0, map[string]any{
		"found": true,
		"say":   `PLANTED-SERVER-SAY C:\Users\bob`,
		"candidates": []any{
			map[string]any{"instance": `CORP-DB01\SECRETINST`, "port": 1433, "source": "registry-static", "listening": true, "dynamic": false},
		},
	})
	raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
	for _, leak := range []string{"PLANTED-SERVER-SAY", "CORP-DB01", "SECRETINST", "bob", `C:\Users`, "C:\\\\Users"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("leaked %q in %s", leak, raw)
		}
	}
	if !strings.Contains(raw, "SQL port candidates: port 1433 (registry-static, listening).") {
		t.Errorf("expected fixed sqlPort sentence in %s", raw)
	}
}

// BL-1117: verifies a failing sql-port read is non-fatal and leaks no raw error text.
func TestBL1117DoctorSQLPortFailureNonFatal(t *testing.T) {
	f, _ := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{"id": "sql-port", "state": "fail", "reason": "port-not-set"},
		},
	}, http.StatusInternalServerError, nil)
	raw := bbcAnswer(t, f.bridge(), "blackbox_doctor", `{}`)
	if strings.Contains(raw, "PLANTED-SQLPORT-RAW-ERROR") || strings.Contains(raw, "alice") {
		t.Fatalf("leaked sql-port raw error in %s", raw)
	}
	var out BlackboxDoctorResult
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.SQLPort != nil {
		t.Errorf("expected nil sqlPort when sql-port read fails, got %+v", out.SQLPort)
	}
	if out.Verdict != "failing" {
		t.Errorf("verdict = %q, want failing", out.Verdict)
	}
}

// BL-1117: verifies the sql-port second read is uncounted and the 6/min and one-in-flight limits still hold.
func TestBL1117DoctorSQLPortUncountedAndLimitsHold(t *testing.T) {
	f, hits := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{"id": "sql-port", "state": "fail", "reason": "port-not-set"},
		},
	}, 0, map[string]any{
		"found": true,
		"candidates": []any{
			map[string]any{"port": 1433, "source": "default", "listening": true, "dynamic": false},
		},
	})
	b := f.bridge()
	for i := 0; i < bbCallsPerMin; i++ {
		if _, err := b.call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("call %d failed unexpectedly: %v", i+1, err)
		}
	}
	if len(*hits) != bbCallsPerMin*2 {
		t.Fatalf("expected %d HTTP reads (%d doctor + %d uncounted sql-port), got %d", bbCallsPerMin*2, bbCallsPerMin, bbCallsPerMin, len(*hits))
	}
	if _, err := b.call(context.Background(), "blackbox_doctor", json.RawMessage(`{}`)); Code(err) != CodeBusy {
		t.Fatalf("7th call: got err %v (code %s), want %s", err, Code(err), CodeBusy)
	}
	// One-in-flight still applies to uncounted sql-port reads.
	b.bb.mu.Lock()
	b.bb.busy = true
	b.bb.mu.Unlock()
	if _, err := b.bbAcquire(false); Code(err) != CodeBusy {
		t.Fatalf("busy uncounted acquire: got err %v (code %s), want %s", err, Code(err), CodeBusy)
	}
	b.bb.mu.Lock()
	b.bb.busy = false
	b.bb.mu.Unlock()
}

// BL-1117: an app build that ignores the filter returns every check; the tool keeps only the asked ones and does not pretend a full answer is partial.
func TestBL1117DoctorOnlyDropsChecksTheAppDidNotFilter(t *testing.T) {
	f, _ := newDoctorAndPortFake(t, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "healthy",
		"checks": []any{
			map[string]any{"id": "sql-service", "state": "ok"},
			map[string]any{"id": "host-service", "state": "ok"},
			map[string]any{"id": "settings", "state": "ok"},
		},
	}, 0, nil)
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{"only":["sql-service"]}`)
	checks, _ := got["checks"].([]any)
	if len(checks) != 1 {
		t.Fatalf("want only the asked check, got %#v", got["checks"])
	}
	if first, _ := checks[0].(map[string]any); first["id"] != "sql-service" {
		t.Fatalf("wrong check kept: %#v", checks[0])
	}
}

// BL-1173: a failing sql-reader check's shared-state answer (built by the app from
// state.FromDoctorCheck) survives blackboxDoctor's allow-list untouched: unlike reason/say/fix,
// which are re-derived from this build's own registry, answer is decoded and passed through as-is.
func TestBlackboxDoctorAnswerSurvivesSQLReaderFailure(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true,
		"version":   "1.2.3",
		"at":        "2026-12-13T10:00:00Z",
		"verdict":   "failing",
		"checks": []any{
			map[string]any{
				"id":     "sql-reader",
				"state":  "fail",
				"reason": "connect",
				"say":    "The SQL reader could not connect.",
				"fix":    []string{"unravis-blackbox sql-status"},
				"answer": map[string]any{
					"state":  "service_unavailable",
					"reason": "cannot_connect",
					"say":    "The service that records this data is not available.",
				},
			},
			map[string]any{"id": "elevation", "state": "ok"},
		},
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	checks, _ := got["checks"].([]any)
	var sqlReader map[string]any
	for _, raw := range checks {
		c, _ := raw.(map[string]any)
		if c["id"] == "sql-reader" {
			sqlReader = c
		}
	}
	if sqlReader == nil {
		t.Fatalf("sql-reader check missing from %#v", checks)
	}
	answer, _ := sqlReader["answer"].(map[string]any)
	if answer == nil {
		t.Fatalf("sql-reader check has no answer: %#v", sqlReader)
	}
	if answer["state"] != "service_unavailable" || answer["reason"] != "cannot_connect" {
		t.Fatalf("answer = %#v, want state service_unavailable reason cannot_connect", answer)
	}
	for _, raw := range checks {
		c, _ := raw.(map[string]any)
		if c["id"] == "elevation" {
			if _, has := c["answer"]; has {
				t.Fatalf("a healthy (ok) check must carry no answer, got %#v", c)
			}
		}
	}
}

// BL-1174: the tool believes only (group, reason) of a collection and writes every text itself.
func TestBlackboxDoctorCollectionsAreRebuilt(t *testing.T) {
	f, _ := newDoctorFake(t, 0, map[string]any{
		"supported": true, "verdict": "healthy", "checks": []any{},
		"collections": []any{
			map[string]any{"group": "vm", "reason": "off", "say": "PLANTED", "fix": []string{"format c:"}, "class": "PLANTED", "state": "observed"},
			map[string]any{"group": "PLANTED", "reason": "off"},
		},
	})
	got := bbcCall(t, f.bridge(), "blackbox_doctor", `{}`)
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "PLANTED") || strings.Contains(string(raw), "format c") {
		t.Fatalf("upstream text reached the answer: %s", raw)
	}
	list, _ := got["collections"].([]any)
	if len(list) != 1 || !strings.Contains(got["text"].(string), "config set host.vm on") {
		t.Fatalf("collections: %s", raw)
	}
}
