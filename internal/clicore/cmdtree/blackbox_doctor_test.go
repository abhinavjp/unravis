package cmdtree

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/clicore"
)

type bbDoctorFakeBackend struct {
	mu       sync.Mutex
	calls    []string
	lastArgs json.RawMessage
	reply    map[string]any
}

func (b *bbDoctorFakeBackend) Call(_ context.Context, tool string, args json.RawMessage) (any, *clicore.Error) {
	b.mu.Lock()
	b.calls = append(b.calls, tool)
	b.lastArgs = append(json.RawMessage(nil), args...)
	reply := b.reply
	b.mu.Unlock()
	return reply, nil
}

func (b *bbDoctorFakeBackend) setReply(reply map[string]any) {
	b.mu.Lock()
	b.reply = reply
	b.mu.Unlock()
}

func (b *bbDoctorFakeBackend) callCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.calls)
}

func (b *bbDoctorFakeBackend) lastTool() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.calls) == 0 {
		return ""
	}
	return b.calls[len(b.calls)-1]
}

func TestBlackboxDoctorHelpIsSelfDocumenting(t *testing.T) {
	st := &state{}
	cmd := st.blackboxDoctorCmd()
	if cmd.Short == "" {
		t.Error("blackbox.doctor: no short line")
	}
	if cmd.Example == "" {
		t.Error("blackbox.doctor: no example")
	}
	for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis "} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("blackbox.doctor: the long help lacks %q", want)
		}
	}
}

// Drift test: formatBlackboxDoctorText with no plan must match formatDoctorText in cmd/unravis-blackbox/doctorcmd.go byte for byte.
func TestBlackboxDoctorFormatMatchesDoctorCmd(t *testing.T) {
	checks := []bbDoctorCheck{
		{ID: "elevation", State: "ok", Say: "Running as administrator."},
		{ID: "host-service", State: "fail", Reason: "stopped", Say: "The UnravisBlackbox service is installed but stopped.", Fix: []string{"Run as administrator: unravis-blackbox start"}},
		{ID: "recording", State: "warn", Reason: "late", Say: "The newest sample is older than expected for the configured interval.", Fix: []string{"unravis-blackbox status", "Run as administrator: unravis-blackbox start"}},
		{ID: "sql-service", State: "skipped", Reason: "timed-out", Say: "Skipped because reading the SQL recording service state timed out.", Fix: []string{"unravis-blackbox doctor (check again)"}},
		{ID: "leftovers", State: "unknown", Reason: "mystery", Say: "Unknown state."},
	}
	const want = "[ok] elevation\n" +
		"[FAIL] host-service: stopped - The UnravisBlackbox service is installed but stopped.\n" +
		"  1. Run as administrator: unravis-blackbox start\n" +
		"[WARN] recording: late - The newest sample is older than expected for the configured interval.\n" +
		"  1. unravis-blackbox status\n" +
		"  2. Run as administrator: unravis-blackbox start\n" +
		"[SKIP] sql-service: timed-out - Skipped because reading the SQL recording service state timed out.\n" +
		"  1. unravis-blackbox doctor (check again)\n" +
		"[?] leftovers: mystery - Unknown state.\n" +
		"Verdict: failing"

	got := formatBlackboxDoctorText(checks, nil, nil, "failing")
	if got != want {
		t.Errorf("drift from formatDoctorText:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestBlackboxDoctorTextFixtures(t *testing.T) {
	bbClock.freeze(t)
	backend := &bbDoctorFakeBackend{}
	o := newOwner(t, backend)

	cases := []struct {
		name     string
		reply    map[string]any
		wantAll  []string
		wantNone []string
	}{
		{
			name: "healthy",
			reply: map[string]any{
				"supported": true,
				"version":   "1.0.0",
				"at":        "2026-12-11T16:00:00Z",
				"verdict":   "healthy",
				"checks": []map[string]any{
					{"id": "elevation", "state": "ok", "say": "Running as administrator."},
					{"id": "host-service", "state": "ok", "say": "The UnravisBlackbox service is running."},
				},
			},
			wantAll:  []string{"[ok] elevation", "[ok] host-service", "Verdict: healthy"},
			wantNone: []string{"[FAIL]", "[WARN]", "[SKIP]"},
		},
		{
			name: "failing",
			reply: map[string]any{
				"supported": true,
				"version":   "1.0.0",
				"at":        "2026-12-11T16:00:00Z",
				"verdict":   "failing",
				"checks": []map[string]any{
					{"id": "elevation", "state": "ok", "say": "Running as administrator."},
					{
						"id":     "host-service",
						"state":  "fail",
						"reason": "stopped",
						"say":    "The UnravisBlackbox service is installed but stopped.",
						"fix":    []string{"Run as administrator: unravis-blackbox start"},
					},
				},
			},
			wantAll: []string{
				"[ok] elevation",
				"[FAIL] host-service: stopped - The UnravisBlackbox service is installed but stopped.",
				"  1. Run as administrator: unravis-blackbox start",
				"Verdict: failing",
			},
		},
		{
			name: "skipped",
			reply: map[string]any{
				"supported": true,
				"version":   "1.0.0",
				"at":        "2026-12-11T16:00:00Z",
				"verdict":   "degraded",
				"checks": []map[string]any{
					{
						"id":     "sql-service",
						"state":  "skipped",
						"reason": "needs-admin",
						"say":    "Skipped because this command is not running as administrator.",
						"fix":    []string{"Run this command from an elevated (Run as administrator) prompt"},
					},
				},
			},
			wantAll: []string{
				"[SKIP] sql-service: needs-admin - Skipped because this command is not running as administrator.",
				"  1. Run this command from an elevated (Run as administrator) prompt",
				"Verdict: degraded",
			},
		},
		{
			name: "unsupported",
			reply: map[string]any{
				"supported": false,
				"say":       "Blackbox doctor is only supported on Windows.",
			},
			wantAll:  []string{"Blackbox doctor is only supported on Windows."},
			wantNone: []string{"Verdict:", "[ok]", "[FAIL]"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend.setReply(tc.reply)
			r := o.run("blackbox", "doctor")
			if r.code != 0 {
				t.Fatalf("exit %d, want 0: %+v", r.code, r)
			}
			for _, w := range tc.wantAll {
				if !strings.Contains(r.out, w) {
					t.Errorf("output lacks %q:\n%s", w, r.out)
				}
			}
			for _, n := range tc.wantNone {
				if strings.Contains(r.out, n) {
					t.Errorf("output should not contain %q:\n%s", n, r.out)
				}
			}
			if backend.lastTool() != "blackbox_doctor" {
				t.Errorf("tool %q, want blackbox_doctor", backend.lastTool())
			}
		})
	}
}

func TestBlackboxDoctorJSONAndArgs(t *testing.T) {
	bbClock.freeze(t)
	backend := &bbDoctorFakeBackend{
		reply: map[string]any{
			"supported": true,
			"version":   "1.0.0",
			"at":        "2026-12-11T16:00:00Z",
			"verdict":   "healthy",
			"checks": []map[string]any{
				{"id": "elevation", "state": "ok", "say": "Running as administrator."},
			},
		},
	}
	o := newOwner(t, backend)

	j := data(t, o.run("blackbox", "doctor", "-o", "json"))
	if j["supported"] != true || j["verdict"] != "healthy" {
		t.Errorf("json: %v", j)
	}
	checks, _ := j["checks"].([]any)
	if len(checks) != 1 {
		t.Errorf("checks: %v", j["checks"])
	}

	before := backend.callCount()
	bad := o.run("blackbox", "doctor", "extra")
	if bad.code != 2 {
		t.Errorf("extra arg: exit %d, want 2: %+v", bad.code, bad)
	}
	if backend.callCount() != before {
		t.Errorf("extra arg reached backend")
	}

	ops := o.opsSeen()
	if len(ops) == 0 || ops[0]["op"] != "blackbox.doctor" {
		t.Errorf("opsSeen: %v", ops)
	}
}

// BL-1107: verifies blackbox doctor prints the plan sentence before Verdict when plan is non-empty.
func TestBL1107DoctorPlanOutput(t *testing.T) {
	bbClock.freeze(t)
	backend := &bbDoctorFakeBackend{
		reply: map[string]any{
			"supported": true,
			"version":   "1.0.0",
			"at":        "2026-12-11T16:00:00Z",
			"verdict":   "failing",
			"checks": []map[string]any{
				{
					"id":     "host-service",
					"state":  "fail",
					"reason": "start-disabled",
					"say":    "The UnravisBlackbox service is disabled.",
				},
			},
			"plan": []map[string]any{
				{"title": "Repair recorder service"},
				{"title": "Start recorder"},
			},
		},
	}
	o := newOwner(t, backend)
	r := o.run("blackbox", "doctor")
	if r.code != 0 {
		t.Fatalf("exit %d, want 0: %+v", r.code, r)
	}
	wantLine := "In the Unravis app (Check this PC), after you approve the Windows prompt, these can be run for you: Repair recorder service; Start recorder."
	planIdx := strings.Index(r.out, wantLine)
	verdictIdx := strings.Index(r.out, "Verdict: failing")
	if planIdx < 0 {
		t.Fatalf("output missing plan line %q:\n%s", wantLine, r.out)
	}
	if verdictIdx < 0 || planIdx > verdictIdx {
		t.Errorf("plan line must appear before Verdict:\n%s", r.out)
	}
}

// BL-1117: verifies the --only flag, Re-checked line, and sqlPort line in blackbox doctor output.
func TestBL1117DoctorOnlyFlagAndSQLPortOutput(t *testing.T) {
	bbClock.freeze(t)
	backend := &bbDoctorFakeBackend{
		reply: map[string]any{
			"supported": true,
			"version":   "1.0.0",
			"at":        "2026-12-13T10:00:00Z",
			"verdict":   "failing",
			"partial":   true,
			"only":      []string{"sql-service", "sql-port"},
			"checks": []map[string]any{
				{"id": "sql-port", "state": "fail", "reason": "port-not-set", "say": "SQL port is not set."},
			},
			"sqlPort": map[string]any{
				"found": true,
				"candidates": []map[string]any{
					{"port": 1433, "source": "registry-static", "listening": true, "dynamic": false},
				},
			},
		},
	}
	o := newOwner(t, backend)
	r := o.run("blackbox", "doctor", "--only", "sql-service,sql-port,sql-service")
	if r.code != 0 {
		t.Fatalf("exit %d, want 0: %+v", r.code, r)
	}
	if !strings.Contains(string(backend.lastArgs), `"only":["sql-service","sql-port"]`) {
		t.Errorf("unexpected backend args: %s", backend.lastArgs)
	}
	recheckIdx := strings.Index(r.out, "Re-checked: sql-service, sql-port")
	portIdx := strings.Index(r.out, "SQL port candidates: port 1433 (registry-static, listening).")
	verdictIdx := strings.Index(r.out, "Verdict: failing")
	if recheckIdx < 0 {
		t.Errorf("output missing Re-checked line:\n%s", r.out)
	}
	if portIdx < 0 {
		t.Errorf("output missing SQL port candidates line:\n%s", r.out)
	}
	if verdictIdx < 0 || portIdx > verdictIdx {
		t.Errorf("SQL port candidates line must appear before Verdict:\n%s", r.out)
	}
}

// BL-1117: verifies invalid --only ids fail with exit code 2 without reaching the backend.
func TestBL1117DoctorOnlyFlagInvalidID(t *testing.T) {
	bbClock.freeze(t)
	backend := &bbDoctorFakeBackend{}
	o := newOwner(t, backend)
	r := o.run("blackbox", "doctor", "--only", "not-a-real-check")
	if r.code != 2 {
		t.Fatalf("exit %d, want 2: %+v", r.code, r)
	}
	if backend.callCount() != 0 {
		t.Errorf("invalid --only must not reach backend")
	}
}

// BL-1117: verifies blackbox doctor help mentions --only and sqlPort.
func TestBL1117DoctorHelpMentionsOnlyAndSQLPort(t *testing.T) {
	st := &state{}
	cmd := st.blackboxDoctorCmd()
	if !strings.Contains(cmd.Example, "--only") {
		t.Errorf("Example missing --only: %q", cmd.Example)
	}
	for _, want := range []string{"--only", "Re-checked", "sqlPort"} {
		if !strings.Contains(cmd.Long, want) {
			t.Errorf("Long help missing %q", want)
		}
	}
}
