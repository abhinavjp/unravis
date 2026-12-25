package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// stubOpsDoctor replaces the doctor of the machine with a report that holds facts and free text in every place a real one can.
func stubOpsDoctor(t *testing.T) {
	t.Helper()
	old := opsRunDoctor
	t.Cleanup(func() { opsRunDoctor = old })
	opsRunDoctor = func() blackbox.DoctorReport {
		return blackbox.DoctorReport{
			Version: "SECRET-VERSION", At: time.Date(2026, 12, 22, 1, 2, 3, 0, time.UTC), Verdict: blackbox.VerdictDegraded, Elevated: true,
			Checks: []blackbox.DoctorCheck{
				{ID: blackbox.CheckLeftovers, State: blackbox.DoctorOK, Say: "SECRET-SAY", Facts: map[string]any{"path": "SECRET-FACT"}},
				{ID: blackbox.CheckProgramFolderRights, State: blackbox.DoctorWarn, Reason: blackbox.DoctorReasonNamedAccountCanWrite,
					Say: `SECRET\account can change files`, Fix: []string{"SECRET-FIX"}, Facts: map[string]any{"a": "SECRET-FACT"}},
				{ID: blackbox.CheckLeftovers, State: blackbox.DoctorFail, Reason: "SECRET-REASON", Say: "SECRET-SAY"},
				{ID: "SECRET-ID", State: blackbox.DoctorFail},
				{ID: blackbox.CheckLeftovers, State: "SECRET-STATE"},
			},
			Collections: []blackbox.DoctorCollection{{Group: "SECRET-GROUP", Reason: "off"}},
		}
	}
}

func TestOpsDoctorPrintsOnlyFixedWords(t *testing.T) {
	_ = newOpsEnv(t)
	stubOpsDoctor(t)
	r := run(t, nil, "ops", "doctor", "--json")
	if r.code != 0 || r.err != "" {
		t.Fatalf("%+v", r)
	}
	if strings.Contains(r.out, "SECRET") {
		t.Fatalf("free text left the reader: %s", r.out)
	}
	var env struct {
		Operation string        `json:"operation"`
		Data      opsDoctorData `json:"data"`
	}
	if err := json.Unmarshal([]byte(r.out), &env); err != nil {
		t.Fatal(err)
	}
	d := env.Data
	if env.Operation != "ops.doctor" || d.Verdict != blackbox.VerdictDegraded || len(d.Checks) != 3 {
		t.Fatalf("%s %+v", env.Operation, d)
	}
	if d.Checks[0].Say != "" || d.Checks[1].Say == "" || len(d.Checks[1].Fix) == 0 || d.Checks[2].Reason != "unknown" {
		t.Fatalf("%+v", d.Checks)
	}
}

func TestOpsDoctorRowCapIsPartialAndPanicReturnsNothing(t *testing.T) {
	_ = newOpsEnv(t)
	stubOpsDoctor(t)
	r := run(t, nil, "ops", "doctor", "--json", "--max-rows", "1")
	if r.code != 7 || !strings.Contains(r.out, `"partial"`) {
		t.Fatalf("%+v", r)
	}
	opsRunDoctor = func() blackbox.DoctorReport { panic("SECRET") }
	r = run(t, nil, "ops", "doctor", "--json")
	if r.code != 1 || strings.Contains(r.out+r.err, "SECRET") {
		t.Fatalf("%+v", r)
	}
}
