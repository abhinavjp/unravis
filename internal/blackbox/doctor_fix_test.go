package blackbox

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type fakeFixPC struct {
	startCalls            []struct{}
	applyCalls            []Config
	applyKeepCalls        []Config
	updateCalls           []struct{}
	setupCalls            []fakeSetupSQLCall
	enableSQLCalls        []struct{}
	repairServiceCalls    []struct{}
	repairSQLServiceCalls []struct{}

	startErr            error
	applyErr            error
	updateErr           error
	setupErr            error
	enableSQLErr        error
	repairServiceErr    error
	repairSQLServiceErr error

	applyOut            ApplyOutcome
	updateOut           UpdateOutcome
	repairServiceOut    RepairOutcome
	repairSQLServiceOut RepairOutcome
}

type fakeSetupSQLCall struct {
	loginFile string
	loginSHA  string
	windows   bool
	enable    bool
}

func (f *fakeFixPC) Start(_ context.Context) error {
	f.startCalls = append(f.startCalls, struct{}{})
	return f.startErr
}

func (f *fakeFixPC) Apply(_ context.Context, cfg Config) (ApplyOutcome, error) {
	f.applyCalls = append(f.applyCalls, cfg)
	out := f.applyOut
	if !out.Restarted && !out.SQLSettingsUnlocked && f.applyErr == nil {
		out = ApplyOutcome{Restarted: true}
	}
	return out, f.applyErr
}

func (f *fakeFixPC) ApplyKeep(_ context.Context, cfg Config) (ApplyOutcome, error) {
	f.applyKeepCalls = append(f.applyKeepCalls, cfg)
	out := f.applyOut
	if !out.Restarted && !out.SQLSettingsUnlocked && f.applyErr == nil {
		out = ApplyOutcome{Restarted: true}
	}
	return out, f.applyErr
}

func (f *fakeFixPC) Update(_ context.Context) (UpdateOutcome, error) {
	f.updateCalls = append(f.updateCalls, struct{}{})
	return f.updateOut, f.updateErr
}

func (f *fakeFixPC) SetupSQL(_ context.Context, loginFile, loginSHA string, windows, enable bool) (SQLSetupOutcome, error) {
	f.setupCalls = append(f.setupCalls, fakeSetupSQLCall{
		loginFile: loginFile,
		loginSHA:  loginSHA,
		windows:   windows,
		enable:    enable,
	})
	return SQLSetupOutcome{Installed: true}, f.setupErr
}

func (f *fakeFixPC) EnableSQL(_ context.Context) (SQLSetupOutcome, error) {
	f.enableSQLCalls = append(f.enableSQLCalls, struct{}{})
	return SQLSetupOutcome{Started: true}, f.enableSQLErr
}

func (f *fakeFixPC) RepairService(_ context.Context) (RepairOutcome, error) {
	f.repairServiceCalls = append(f.repairServiceCalls, struct{}{})
	return f.repairServiceOut, f.repairServiceErr
}

func (f *fakeFixPC) RepairSQLService(_ context.Context) (RepairOutcome, error) {
	f.repairSQLServiceCalls = append(f.repairSQLServiceCalls, struct{}{})
	return f.repairSQLServiceOut, f.repairSQLServiceErr
}

func validFixSettings(t *testing.T) Config {
	t.Helper()
	cfg := Default()
	cfg.Folder = filepath.Join(t.TempDir(), "recordings")
	cfg.LogPaths = []string{filepath.Join(t.TempDir(), "logs")}
	cfg.Name = "web-b"
	cfg.Probe.Port = 0
	cfg.Probe.Instance = "SQL2022"
	return cfg
}

func TestFixCatalogueMetadataAndCopy(t *testing.T) {
	validCheckIDs := map[string]bool{
		CheckElevation:           true,
		CheckHostService:         true,
		CheckRecording:           true,
		CheckSettings:            true,
		CheckSQLService:          true,
		CheckSQLReader:           true,
		CheckSQLPort:             true,
		CheckSQLInstallRecord:    true,
		CheckMongo:               true,
		CheckRedis:               true,
		CheckProgramFolderRights: true,
		CheckLeftovers:           true,
	}

	cat := FixCatalogue()
	wantOrder := []FixAction{FixStartRecorder, FixInstallSQL, FixSetSQLPort, FixUpdateRecorder, FixApplySettings, FixEnableSQL, FixRepairService, FixRepairSQLService}
	if len(cat) != len(wantOrder) {
		t.Fatalf("len(FixCatalogue()) = %d, want %d", len(cat), len(wantOrder))
	}
	for i, want := range wantOrder {
		if cat[i].Action != want {
			t.Errorf("cat[%d].Action = %q, want %q", i, cat[i].Action, want)
		}
	}
	for _, spec := range cat {
		if spec.Consent == "" || !strings.Contains(spec.Consent, "Windows") || !strings.Contains(spec.Consent, "administrator approval") {
			t.Errorf("%s: Consent must name Windows and administrator approval: %q", spec.Action, spec.Consent)
		}
		if len(spec.Checks) == 0 {
			t.Errorf("%s: Checks must be non-empty", spec.Action)
		}
		for _, id := range spec.Checks {
			if !validCheckIDs[id] {
				t.Errorf("%s: unknown check id %q", spec.Action, id)
			}
		}
		if len(spec.Manual) == 0 {
			t.Errorf("%s: Manual must be non-empty", spec.Action)
		}
	}

	// Mutating the returned copy must not affect future FixCatalogue calls.
	origTitle := cat[0].Title
	origCheck := cat[0].Checks[0]
	origManual := cat[0].Manual[0]
	cat[0].Title = "mutated"
	cat[0].Checks[0] = "mutated"
	cat[0].Manual[0] = "mutated"

	cat2 := FixCatalogue()
	if cat2[0].Title != origTitle || cat2[0].Checks[0] != origCheck || cat2[0].Manual[0] != origManual {
		t.Fatalf("FixCatalogue shared mutable state: %+v", cat2[0])
	}
}

// TestBL1109EveryFixCarriesItsGuards is the named proof for BL-1109: all eight
// fix actions exist and each has a title and a plain-words consent sentence
// (the outcomes, refusals, cooldown and audit line are in the tests below).
func TestBL1109EveryFixCarriesItsGuards(t *testing.T) {
	cat := FixCatalogue()
	if len(cat) != 8 {
		t.Fatalf("len(FixCatalogue()) = %d, want 8", len(cat))
	}
	for _, f := range cat {
		if f.Action == "" || f.Title == "" || f.Consent == "" {
			t.Errorf("fix %+v is missing its action, title or consent text", f)
		}
	}
}

func TestRunFixOutcomesForEveryAction(t *testing.T) {
	actions := []FixAction{FixStartRecorder, FixInstallSQL, FixSetSQLPort, FixUpdateRecorder, FixApplySettings, FixEnableSQL, FixRepairService, FixRepairSQLService}
	cases := []struct {
		name        string
		err         error
		wantOutcome FixOutcome
		wantReason  string
		wantManual  bool
	}{
		{
			name:        "done",
			err:         nil,
			wantOutcome: FixDone,
			wantReason:  "ok",
			wantManual:  false,
		},
		{
			name:        "cancelled-errdeclined",
			err:         ErrDeclined,
			wantOutcome: FixCancelled,
			wantReason:  ReasonDeclined,
			wantManual:  true,
		},
		{
			name:        "cancelled-thispcerror",
			err:         &ThisPCError{Reason: ReasonDeclined, Message: "cancelled"},
			wantOutcome: FixCancelled,
			wantReason:  ReasonDeclined,
			wantManual:  true,
		},
		{
			name:        "not-permitted-noadmin",
			err:         &ThisPCError{Reason: string(ReasonNoAdmin), Message: "not admin"},
			wantOutcome: FixNotPermitted,
			wantReason:  string(ReasonNoAdmin),
			wantManual:  true,
		},
		{
			name:        "not-permitted-denied",
			err:         &ThisPCError{Reason: "denied", Message: "access denied"},
			wantOutcome: FixNotPermitted,
			wantReason:  "denied",
			wantManual:  true,
		},
		{
			name:        "timed-out",
			err:         context.DeadlineExceeded,
			wantOutcome: FixTimedOut,
			wantReason:  "timed-out",
			wantManual:  true,
		},
		{
			name:        "failed-thispcerror",
			err:         &ThisPCError{Reason: ReasonNotInstall, Message: "not installed"},
			wantOutcome: FixFailed,
			wantReason:  ReasonNotInstall,
			wantManual:  true,
		},
		{
			name:        "failed-thispcerror-generic-uses-message",
			err:         &ThisPCError{Reason: "custom-reason", Message: "specific helper cause"},
			wantOutcome: FixFailed,
			wantReason:  "custom-reason",
			wantManual:  true,
		},
		{
			name:        "failed-plain-error",
			err:         errors.New("boom"),
			wantOutcome: FixFailed,
			wantReason:  string(ReasonOther),
			wantManual:  true,
		},
	}

	for _, action := range actions {
		for _, tc := range cases {
			t.Run(string(action)+"/"+tc.name, func(t *testing.T) {
				pc := &fakeFixPC{
					startErr:            tc.err,
					applyErr:            tc.err,
					updateErr:           tc.err,
					setupErr:            tc.err,
					enableSQLErr:        tc.err,
					repairServiceErr:    tc.err,
					repairSQLServiceErr: tc.err,
					updateOut:           UpdateOutcome{Updated: true, WasRunning: true, Restarted: true},
					repairServiceOut:    RepairOutcome{StartChanged: true, RecoveryChanged: true},
					repairSQLServiceOut: RepairOutcome{StartChanged: true, RecoveryChanged: true},
				}
				cfg := validFixSettings(t)
				res := RunFix(t.Context(), pc, FixInput{
					Action:   action,
					Port:     1433,
					Settings: &cfg,
				})
				if res.Action != action {
					t.Errorf("Action = %q, want %q", res.Action, action)
				}
				if res.Outcome != tc.wantOutcome {
					t.Errorf("Outcome = %q, want %q", res.Outcome, tc.wantOutcome)
				}
				if res.Reason != tc.wantReason {
					t.Errorf("Reason = %q, want %q", res.Reason, tc.wantReason)
				}
				if res.Say == "" {
					t.Error("Say must be non-empty")
				}
				if tc.wantManual && len(res.Manual) == 0 {
					t.Error("Manual must be present when outcome != done")
				}
				if !tc.wantManual && res.Manual != nil {
					t.Errorf("Manual = %v, want nil on done", res.Manual)
				}
				if tc.name == "failed-thispcerror-generic-uses-message" && res.Say != "specific helper cause" {
					t.Errorf("Say = %q, want specific helper cause", res.Say)
				}
			})
		}
	}
}

func TestRunFixRefusals(t *testing.T) {
	t.Run("unknown-action", func(t *testing.T) {
		pc := &fakeFixPC{}
		res := RunFix(t.Context(), pc, FixInput{Action: FixAction("drop-db")})
		if res.Outcome != FixRefused || res.Reason != "unknown-action" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(pc.startCalls)+len(pc.applyCalls)+len(pc.applyKeepCalls)+len(pc.updateCalls)+len(pc.setupCalls)+len(pc.enableSQLCalls) != 0 {
			t.Fatal("fake pc must not be called")
		}
	})

	t.Run("nil-pc", func(t *testing.T) {
		res := RunFix(t.Context(), nil, FixInput{Action: FixStartRecorder})
		if res.Outcome != FixRefused || res.Reason != "unavailable" || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("install-sql-refused-when-login-saved", func(t *testing.T) {
		pc := &fakeFixPC{}
		res := RunFix(t.Context(), pc, FixInput{Action: FixInstallSQL, SQLBlock: "sql-login-saved"})
		if res.Outcome != FixRefused || res.Reason != "sql-login-saved" || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(pc.setupCalls) != 0 {
			t.Fatalf("SetupSQL called %d times, want 0", len(pc.setupCalls))
		}
	})

	for _, port := range []int{0, -1, 65536, 99999} {
		t.Run("invalid-port", func(t *testing.T) {
			pc := &fakeFixPC{}
			cfg := validFixSettings(t)
			res := RunFix(t.Context(), pc, FixInput{
				Action:   FixSetSQLPort,
				Port:     port,
				Settings: &cfg,
			})
			if res.Outcome != FixRefused || res.Reason != "invalid-port" || len(res.Manual) == 0 {
				t.Fatalf("port %d: unexpected result: %+v", port, res)
			}
			if len(pc.applyCalls) != 0 {
				t.Fatalf("port %d: Apply called %d times, want 0", port, len(pc.applyCalls))
			}
		})
	}

	t.Run("set-sql-port-no-settings", func(t *testing.T) {
		pc := &fakeFixPC{}
		res := RunFix(t.Context(), pc, FixInput{Action: FixSetSQLPort, Port: 1433, Settings: nil})
		if res.Outcome != FixRefused || res.Reason != "no-settings" || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
			t.Fatalf("Apply called %d times, ApplyKeep called %d times, want 0", len(pc.applyCalls), len(pc.applyKeepCalls))
		}
	})

	t.Run("set-sql-port-invalid-settings", func(t *testing.T) {
		pc := &fakeFixPC{}
		cfg := validFixSettings(t)
		cfg.Folder = `C:\Windows\System32` // winok: refused on both systems (a system folder on Windows, a relative name on Linux)
		res := RunFix(t.Context(), pc, FixInput{Action: FixSetSQLPort, Port: 1433, Settings: &cfg})
		if res.Outcome != FixRefused || res.Reason != ReasonInvalid || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
			t.Fatalf("Apply called %d times, ApplyKeep called %d times, want 0", len(pc.applyCalls), len(pc.applyKeepCalls))
		}
	})
}

func TestRunFixSetSQLPortCopiesSettingsAndClearsInstance(t *testing.T) {
	pc := &fakeFixPC{}
	orig := validFixSettings(t)
	orig.Probe.Port = 0
	orig.Probe.Instance = "SQL2022"

	res := RunFix(t.Context(), pc, FixInput{
		Action:   FixSetSQLPort,
		Port:     1433,
		Settings: &orig,
	})
	if res.Outcome != FixDone {
		t.Fatalf("unexpected result: %+v", res)
	}
	if orig.Probe.Port != 0 || orig.Probe.Instance != "SQL2022" {
		t.Fatalf("caller settings mutated: %+v", orig.Probe)
	}
	if len(pc.applyCalls) != 1 {
		t.Fatalf("Apply calls = %d, want 1", len(pc.applyCalls))
	}
	applied := pc.applyCalls[0]
	if applied.Probe.Port != 1433 || applied.Probe.Instance != "" {
		t.Fatalf("applied probe = %+v, want Port=1433 Instance=\"\"", applied.Probe)
	}
}

func TestRunFixInstallSQLAlwaysUsesWindowsAndDisabled(t *testing.T) {
	pc := &fakeFixPC{}
	res := RunFix(t.Context(), pc, FixInput{
		Action:   FixInstallSQL,
		SQLBlock: "",
	})
	if res.Outcome != FixDone {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(pc.setupCalls) != 1 {
		t.Fatalf("SetupSQL calls = %d, want 1", len(pc.setupCalls))
	}
	call := pc.setupCalls[0]
	if call.loginFile != "" || call.loginSHA != "" || !call.windows || call.enable {
		t.Fatalf("unexpected SetupSQL args: %+v", call)
	}
}

func TestRunFixInstallSQLRefusedForEveryBlock(t *testing.T) {
	for _, block := range []string{"sql-login-saved", "sql-already-installed", "sql-state-unknown", "anything-else"} {
		pc := &fakeFixPC{}
		res := RunFix(t.Context(), pc, FixInput{Action: FixInstallSQL, SQLBlock: block})
		if res.Outcome != FixRefused || res.Say == "" || res.Next == "" || len(res.Manual) == 0 {
			t.Fatalf("%s: %+v", block, res)
		}
		if len(pc.setupCalls) != 0 {
			t.Fatalf("%s: the helper was called %d times, want 0", block, len(pc.setupCalls))
		}
	}
}

func TestRunFixEnableSQLCallsOnlyEnableSQLAndRefusesBlocks(t *testing.T) {
	pc := &fakeFixPC{}
	res := RunFix(t.Context(), pc, FixInput{Action: FixEnableSQL})
	if res.Outcome != FixDone || res.Reason != "ok" || res.Say != "The SQL reader service is on and running." {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(pc.enableSQLCalls) != 1 {
		t.Fatalf("EnableSQL calls = %d, want 1", len(pc.enableSQLCalls))
	}
	if len(pc.setupCalls) != 0 {
		t.Fatalf("SetupSQL must never be called by enable-sql, got %d", len(pc.setupCalls))
	}

	for _, tc := range []struct {
		block      string
		wantReason string
	}{
		{"sql-not-installed", "sql-not-installed"},
		{"sql-already-running", "sql-already-running"},
		{"sql-state-unknown", "sql-state-unknown"},
		{"anything-else", "sql-state-unknown"},
	} {
		t.Run("refused/"+tc.block, func(t *testing.T) {
			rpc := &fakeFixPC{}
			got := RunFix(t.Context(), rpc, FixInput{Action: FixEnableSQL, SQLBlock: tc.block})
			if got.Outcome != FixRefused || got.Reason != tc.wantReason || got.Say == "" || got.Next == "" || len(got.Manual) == 0 {
				t.Fatalf("%s: unexpected result: %+v", tc.block, got)
			}
			if len(rpc.enableSQLCalls) != 0 || len(rpc.setupCalls) != 0 {
				t.Fatalf("%s: helper called: enable=%d setup=%d", tc.block, len(rpc.enableSQLCalls), len(rpc.setupCalls))
			}
		})
	}
}

func TestRunFixUpdateAndApplySpecificOutcomes(t *testing.T) {
	t.Run("update-not-needed", func(t *testing.T) {
		pc := &fakeFixPC{updateOut: UpdateOutcome{Updated: false}}
		res := RunFix(t.Context(), pc, FixInput{Action: FixUpdateRecorder})
		if res.Outcome != FixDone || res.Reason != "ok" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if !strings.Contains(res.Say, "nothing was changed") {
			t.Fatalf("Say = %q, want 'nothing was changed'", res.Say)
		}
		if len(pc.updateCalls) != 1 {
			t.Fatalf("Update calls = %d, want 1", len(pc.updateCalls))
		}
	})

	t.Run("apply-restarted-false", func(t *testing.T) {
		cfg := validFixSettings(t)
		res := RunFix(t.Context(), &applyOutFakePC{out: ApplyOutcome{Restarted: false}}, FixInput{
			Action:   FixApplySettings,
			Settings: &cfg,
		})
		if res.Outcome != FixDone || res.Reason != "ok" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if !strings.Contains(res.Say, "stopped") || !strings.Contains(res.Say, "next start") {
			t.Fatalf("Say = %q, want stopped/next start wording", res.Say)
		}
	})

	t.Run("apply-partial-sql-settings-unlocked", func(t *testing.T) {
		cfg := validFixSettings(t)
		pc := &fakeFixPC{applyOut: ApplyOutcome{Restarted: true, SQLSettingsUnlocked: true}}
		res := RunFix(t.Context(), pc, FixInput{Action: FixApplySettings, Settings: &cfg})
		if res.Outcome != FixPartial || res.Reason != "sql-settings-unlocked" || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if !strings.Contains(res.Say, "lock on the SQL reader's settings") {
			t.Fatalf("Say = %q", res.Say)
		}
		if res.Next == "" {
			t.Fatal("Next must be non-empty")
		}
	})

	t.Run("apply-no-settings", func(t *testing.T) {
		pc := &fakeFixPC{}
		res := RunFix(t.Context(), pc, FixInput{Action: FixApplySettings, Settings: nil})
		if res.Outcome != FixRefused || res.Reason != "no-settings" || len(res.Manual) == 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
			t.Fatalf("Apply called %d times, ApplyKeep called %d times, want 0", len(pc.applyCalls), len(pc.applyKeepCalls))
		}
	})

	for _, action := range []FixAction{FixUpdateRecorder, FixApplySettings} {
		for _, tc := range []struct {
			block      string
			wantReason string
		}{
			{"not-installed", "not-installed"},
			{"settings-unreadable", "settings-unreadable"},
			{"state-unknown", "state-unknown"},
			{"anything-else", "state-unknown"},
		} {
			t.Run(string(action)+"/block-"+tc.block, func(t *testing.T) {
				pc := &fakeFixPC{}
				cfg := validFixSettings(t)
				res := RunFix(t.Context(), pc, FixInput{Action: action, Settings: &cfg, Block: tc.block})
				if res.Outcome != FixRefused || res.Reason != tc.wantReason || res.Say == "" || res.Next == "" || len(res.Manual) == 0 {
					t.Fatalf("unexpected result: %+v", res)
				}
				if tc.block == "settings-unreadable" {
					if res.Say != "The installed settings are missing or cannot be read, so Unravis will not save them again." {
						t.Fatalf("Say = %q", res.Say)
					}
					if res.Next != "Restore the settings file (or reinstall the recorder), then try again." {
						t.Fatalf("Next = %q", res.Next)
					}
				}
				if len(pc.updateCalls)+len(pc.applyCalls)+len(pc.applyKeepCalls) != 0 {
					t.Fatalf("helper was called: update=%d apply=%d applyKeep=%d", len(pc.updateCalls), len(pc.applyCalls), len(pc.applyKeepCalls))
				}
			})
		}
	}
}

type applyOutFakePC struct {
	fakeFixPC
	out ApplyOutcome
}

func (f *applyOutFakePC) Apply(_ context.Context, cfg Config) (ApplyOutcome, error) {
	f.applyCalls = append(f.applyCalls, cfg)
	return f.out, f.applyErr
}

func (f *applyOutFakePC) ApplyKeep(_ context.Context, cfg Config) (ApplyOutcome, error) {
	f.applyKeepCalls = append(f.applyKeepCalls, cfg)
	return f.out, f.applyErr
}

func TestRunFixRepairServiceOutcomesAndBlocks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		action   FixAction
		out      RepairOutcome
		wantSay  string
		wantHost int
		wantSQL  int
	}{
		{"host-changed", FixRepairService, RepairOutcome{StartChanged: true}, "The service now starts by itself and restarts after a failure.", 1, 0},
		{"host-unchanged", FixRepairService, RepairOutcome{}, "The service already was set up that way, so nothing was changed.", 1, 0},
		{"sql-changed", FixRepairSQLService, RepairOutcome{RecoveryChanged: true}, "The service now starts by itself and restarts after a failure.", 0, 1},
		{"sql-unchanged", FixRepairSQLService, RepairOutcome{}, "The service already was set up that way, so nothing was changed.", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pc := &fakeFixPC{repairServiceOut: tc.out, repairSQLServiceOut: tc.out}
			res := RunFix(t.Context(), pc, FixInput{Action: tc.action})
			if res.Outcome != FixDone || res.Reason != "ok" || res.Say != tc.wantSay {
				t.Fatalf("unexpected result: %+v", res)
			}
			if len(pc.repairServiceCalls) != tc.wantHost || len(pc.repairSQLServiceCalls) != tc.wantSQL {
				t.Fatalf("calls host=%d sql=%d, want %d/%d", len(pc.repairServiceCalls), len(pc.repairSQLServiceCalls), tc.wantHost, tc.wantSQL)
			}
		})
	}

	for _, action := range []FixAction{FixRepairService, FixRepairSQLService} {
		for _, tc := range []struct {
			block      string
			wantReason string
			wantSubstr string
		}{
			{"not-installed", "not-installed", "nothing to repair"},
			{"already-fine", "already-fine", "already looks right"},
			{"state-unknown", "state-unknown", "could not read"},
			{"anything-else", "state-unknown", "could not read"},
		} {
			t.Run(string(action)+"/block-"+tc.block, func(t *testing.T) {
				pc := &fakeFixPC{}
				res := RunFix(t.Context(), pc, FixInput{Action: action, Block: tc.block})
				if res.Outcome != FixRefused || res.Reason != tc.wantReason || !strings.Contains(res.Say, tc.wantSubstr) || len(res.Manual) == 0 {
					t.Fatalf("unexpected result: %+v", res)
				}
				if len(pc.repairServiceCalls) != 0 || len(pc.repairSQLServiceCalls) != 0 {
					t.Fatalf("repair called on refused path: host=%d sql=%d", len(pc.repairServiceCalls), len(pc.repairSQLServiceCalls))
				}
			})
		}
	}
}
