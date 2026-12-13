package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fixActionFixtureCase struct {
	Step   string `json:"step"`
	Action string `json:"action"`
}

// TestBL1107FixActionForStepMatchesFixture checks BL-1107 parity between FixActionForStep,
// the shared fix_action_cases.json fixture, and every fix line in doctorReasonRegistry.
func TestBL1107FixActionForStepMatchesFixture(t *testing.T) {
	path := filepath.Join("testdata", "fix_action_cases.json")
	raw, err := os.ReadFile(path) //nolint:gosec // fixed fixture path under testdata
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	var cases []fixActionFixtureCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse fixture %s: %v", path, err)
	}
	if len(cases) == 0 {
		t.Fatalf("fixture %s is empty", path)
	}

	inFixture := make(map[string]bool, len(cases))
	for i, tc := range cases {
		inFixture[tc.Step] = true
		got, ok := FixActionForStep(tc.Step)
		if tc.Action == "" {
			if ok {
				t.Errorf("case %d (%q): got action %q, want none", i, tc.Step, got)
			}
			continue
		}
		if !ok || string(got) != tc.Action {
			t.Errorf("case %d (%q): got (%q, %v), want (%q, true)", i, tc.Step, got, ok, tc.Action)
		}
	}

	for _, entry := range doctorReasonRegistry {
		for _, line := range entry.Fix {
			if !inFixture[line] {
				t.Errorf("registry check %s.%s fix line missing from %s: %q", entry.CheckID, entry.Reason, path, line)
			}
		}
	}
}

func TestBL1107PlanFromChecks(t *testing.T) {
	t.Run("empty input returns empty non-nil slice", func(t *testing.T) {
		got := PlanFromChecks(nil)
		if got == nil {
			t.Fatal("PlanFromChecks(nil) returned nil, want non-nil empty slice")
		}
		if len(got) != 0 {
			t.Fatalf("PlanFromChecks(nil) returned %d items, want 0", len(got))
		}
		got = PlanFromChecks([]PlanInput{})
		if got == nil || len(got) != 0 {
			t.Fatalf("PlanFromChecks([]) = %#v, want empty non-nil slice", got)
		}
	})

	t.Run("dedupes actions and checks, preserves order, fills catalogue fields", func(t *testing.T) {
		in := []PlanInput{
			{
				CheckID: CheckHostService,
				Fix: []string{
					"Run as administrator: sc.exe config " + ServiceName + " start= auto",
					"Run as administrator: sc.exe failure " + ServiceName + " reset= 86400 actions= restart/5000/restart/15000/restart/60000",
					"Run as administrator: unravis-blackbox start",
				},
			},
			{
				CheckID: CheckRecording,
				Fix: []string{
					"unravis-blackbox status",
					"Run as administrator: unravis-blackbox start",
					"Run as administrator: unravis-blackbox update",
				},
			},
			{
				CheckID: CheckHostService,
				Fix: []string{
					"Run as administrator: unravis-blackbox start",
					"Run as administrator: unravis-blackbox install",
				},
			},
			{
				CheckID: CheckSQLPort,
				Fix: []string{
					"Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>",
					"For a named instance instead. Run as administrator: unravis-blackbox config set probe.instance <instance name>",
				},
			},
		}

		got := PlanFromChecks(in)
		if len(got) != 4 {
			t.Fatalf("got %d items, want 4: %#v", len(got), got)
		}

		wantOrder := []struct {
			action FixAction
			checks []string
		}{
			{FixRepairService, []string{CheckHostService}},
			{FixStartRecorder, []string{CheckHostService, CheckRecording}},
			{FixUpdateRecorder, []string{CheckRecording}},
			{FixSetSQLPort, []string{CheckSQLPort}},
		}

		for i, want := range wantOrder {
			spec, ok := findFixSpec(want.action)
			if !ok {
				t.Fatalf("missing catalogue spec for %q", want.action)
			}
			item := got[i]
			if item.Action != want.action {
				t.Errorf("item[%d].Action = %q, want %q", i, item.Action, want.action)
			}
			if item.Title != spec.Title {
				t.Errorf("item[%d].Title = %q, want %q", i, item.Title, spec.Title)
			}
			if item.Consent != spec.Consent {
				t.Errorf("item[%d].Consent = %q, want %q", i, item.Consent, spec.Consent)
			}
			if item.NeedsPort != spec.NeedsPort {
				t.Errorf("item[%d].NeedsPort = %v, want %v", i, item.NeedsPort, spec.NeedsPort)
			}
			if !slices.Equal(item.Manual, spec.Manual) {
				t.Errorf("item[%d].Manual = %v, want %v", i, item.Manual, spec.Manual)
			}
			if !slices.Equal(item.Checks, want.checks) {
				t.Errorf("item[%d].Checks = %v, want %v", i, item.Checks, want.checks)
			}
		}
	})

	t.Run("no slice aliasing with catalogue or previous calls", func(t *testing.T) {
		in := []PlanInput{
			{
				CheckID: CheckHostService,
				Fix:     []string{"Run as administrator: sc.exe config " + ServiceName + " start= auto"},
			},
		}
		first := PlanFromChecks(in)
		if len(first) != 1 || len(first[0].Manual) == 0 || len(first[0].Checks) == 0 {
			t.Fatalf("unexpected first result: %#v", first)
		}
		origManual := slices.Clone(first[0].Manual)
		origChecks := slices.Clone(first[0].Checks)

		first[0].Manual[0] = "MUTATED"
		first[0].Checks[0] = "MUTATED"

		second := PlanFromChecks(in)
		if !slices.Equal(second[0].Manual, origManual) {
			t.Fatalf("Manual slice aliased: got %v, want %v", second[0].Manual, origManual)
		}
		if !slices.Equal(second[0].Checks, origChecks) {
			t.Fatalf("Checks slice aliased: got %v, want %v", second[0].Checks, origChecks)
		}
		spec, _ := findFixSpec(FixRepairService)
		if !slices.Equal(spec.Manual, origManual) {
			t.Fatalf("catalogue Manual mutated: got %v, want %v", spec.Manual, origManual)
		}
	})
}
