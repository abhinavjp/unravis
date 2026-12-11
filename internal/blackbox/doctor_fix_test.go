package blackbox

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type fakeFixPC struct {
	startCalls []struct{}
	applyCalls []Config
	setupCalls []fakeSetupSQLCall

	startErr error
	applyErr error
	setupErr error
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
	return ApplyOutcome{Restarted: true}, f.applyErr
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
	if len(cat) != 3 {
		t.Fatalf("len(FixCatalogue()) = %d, want 3", len(cat))
	}
	for _, spec := range cat {
		if spec.Consent == "" || !strings.Contains(spec.Consent, "Windows") {
			t.Errorf("%s: Consent must be non-empty and name Windows: %q", spec.Action, spec.Consent)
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

func TestRunFixOutcomesForEveryAction(t *testing.T) {
	actions := []FixAction{FixStartRecorder, FixInstallSQL, FixSetSQLPort}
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
					startErr: tc.err,
					applyErr: tc.err,
					setupErr: tc.err,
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
		if len(pc.startCalls)+len(pc.applyCalls)+len(pc.setupCalls) != 0 {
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
		if len(pc.applyCalls) != 0 {
			t.Fatalf("Apply called %d times, want 0", len(pc.applyCalls))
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
		if len(pc.applyCalls) != 0 {
			t.Fatalf("Apply called %d times, want 0", len(pc.applyCalls))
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
