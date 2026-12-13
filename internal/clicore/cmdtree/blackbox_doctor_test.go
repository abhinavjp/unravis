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
	mu    sync.Mutex
	calls []string
	reply map[string]any
}

func (b *bbDoctorFakeBackend) Call(_ context.Context, tool string, _ json.RawMessage) (any, *clicore.Error) {
	b.mu.Lock()
	b.calls = append(b.calls, tool)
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

	got := formatBlackboxDoctorText(checks, nil, "failing")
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
