package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

type cliFakeDoctorEnv struct {
	admin   bool
	sqlSvc  blackbox.SvcState
	sqlErr  error
	hostSvc blackbox.SvcState
	now     time.Time
}

func (f *cliFakeDoctorEnv) IsAdmin() bool { return f.admin }
func (f *cliFakeDoctorEnv) ServiceState(name string) (blackbox.SvcState, error) {
	if name == blackbox.SQLServiceName {
		return f.sqlSvc, f.sqlErr
	}
	return f.hostSvc, nil
}
func (f *cliFakeDoctorEnv) ServiceDetail(string) (blackbox.ServiceDetail, error) {
	return blackbox.ServiceDetail{StartType: "auto", HasRecovery: true, NonCrashFailures: true}, nil
}
func (f *cliFakeDoctorEnv) HasStoppedByPersonMarker() (bool, error) { return false, nil }
func (f *cliFakeDoctorEnv) LoadSettings() blackbox.DoctorConfigResult {
	cfg := blackbox.Default()
	cfg.Name = "box-1"
	cfg.Folder = `D:\UnravisBlackbox`
	cfg.Probe.Enabled = true
	cfg.Probe.Port = 1655
	return blackbox.DoctorConfigResult{Config: cfg, ConfigPath: `C:\Program Files\Unravis Blackbox\blackbox.json`}
}
func (f *cliFakeDoctorEnv) RecordingFacts(string) blackbox.DoctorRecordingFacts {
	last := f.now.Add(-5 * time.Second)
	return blackbox.DoctorRecordingFacts{
		FolderExists: true,
		FreePercent:  50, FreeKnown: true, Samples: 10, CadenceSeconds: 15, LastSample: &last,
	}
}
func (f *cliFakeDoctorEnv) SQLStatus(string, time.Time) (blackbox.SQLStatus, blackbox.SQLFacts, time.Duration, bool) {
	last := f.now.Add(-10 * time.Second)
	return blackbox.SQLStatus{Enabled: true, State: "on", LastOK: &last}, blackbox.SQLFacts{}, time.Minute, true
}
func (f *cliFakeDoctorEnv) SQLLatchAutoOff(string) (bool, error) { return false, nil }
func (f *cliFakeDoctorEnv) MongoStatus(string, time.Time) (blackbox.MongoStatus, error) {
	return blackbox.MongoStatus{State: blackbox.MongoOK, HasCredential: true}, nil
}
func (f *cliFakeDoctorEnv) RedisStatus(string, time.Time) (blackbox.RedisStatus, error) {
	return blackbox.RedisStatus{State: blackbox.RedisOK, HasCredential: true}, nil
}
func (f *cliFakeDoctorEnv) DialLocalTCP(int, time.Duration) error { return nil }
func (f *cliFakeDoctorEnv) SQLInstallRecord() blackbox.DoctorSQLInstallRecord {
	return blackbox.DoctorSQLInstallRecord{
		Present: true, Folder: `D:\UnravisBlackbox`,
		ConfigPath: `C:\Program Files\Unravis Blackbox\blackbox.json`, SettingsLocked: true,
	}
}
func (f *cliFakeDoctorEnv) ProgramFolderRights() (blackbox.DoctorProgramFolderRights, error) {
	return blackbox.DoctorProgramFolderRights{}, nil
}
func (f *cliFakeDoctorEnv) Leftovers() blackbox.DoctorLeftovers { return blackbox.DoctorLeftovers{} }

func withDoctorFake(t *testing.T, env blackbox.DoctorEnv) {
	t.Helper()
	orig := newDoctorEnv
	newDoctorEnv = func(string, deps) blackbox.DoctorEnv { return env }
	t.Cleanup(func() { newDoctorEnv = orig })
}

func TestDoctorCLIHealthyJSON(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	withDoctorFake(t, &cliFakeDoctorEnv{admin: true, hostSvc: blackbox.SvcRunning, sqlSvc: blackbox.SvcRunning, now: now})

	r := newRig(t)
	r.d.now = func() time.Time { return now }
	code, out, errs := r.do("doctor", "--json")
	if code != exitOK || errs != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 JSON line, got %d: %q", len(lines), out)
	}
	var rep blackbox.DoctorReport
	if err := json.Unmarshal([]byte(lines[0]), &rep); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if rep.Verdict != blackbox.VerdictHealthy || rep.Version != version || len(rep.Checks) != 12 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestDoctorCLIDegradedAndFailingExitCodesAndText(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)

	// Non-elevated -> degraded, exit 1.
	withDoctorFake(t, &cliFakeDoctorEnv{admin: false, hostSvc: blackbox.SvcRunning, sqlSvc: blackbox.SvcRunning, now: now})
	r := newRig(t)
	r.d.now = func() time.Time { return now }
	code, out, _ := r.do("doctor", "--json")
	if code != exitFail || !strings.Contains(out, `"verdict":"degraded"`) {
		t.Fatalf("degraded: code=%d out=%q", code, out)
	}

	// SQL not installed -> failing, exit 1, text output has numbered fix steps.
	withDoctorFake(t, &cliFakeDoctorEnv{admin: true, hostSvc: blackbox.SvcRunning, sqlSvc: blackbox.SvcNotInstalled, now: now})
	code, out, errs := r.do("doctor")
	if code != exitFail || errs != "" {
		t.Fatalf("failing text: code=%d err=%q", code, errs)
	}
	for _, want := range []string{
		"[ok] elevation",
		"[FAIL] sql-service: not-installed -",
		"  1. Run as administrator: unravis-blackbox install-sql",
		"  2. Run the grant it prints in SQL Server Management Studio",
		"  3. Run as administrator: unravis-blackbox enable-sql",
		"Verdict: failing",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
}

func TestDoctorCLIHelpAndUsage(t *testing.T) {
	r := newRig(t)
	code, out, errs := r.do("doctor", "--help")
	if code != exitOK || errs != "" || out != verbHelp["doctor"]+"\n" {
		t.Fatalf("doctor --help: code=%d out=%q err=%q", code, out, errs)
	}
	code, _, _ = r.do("doctor", "--unknown-flag")
	if code != exitUsage {
		t.Fatalf("unknown flag code=%d, want %d", code, exitUsage)
	}
}

func TestDoctorCLISQLServiceUnreadableExitsFail(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	withDoctorFake(t, &cliFakeDoctorEnv{
		admin:   true,
		hostSvc: blackbox.SvcRunning,
		sqlSvc:  blackbox.SvcNotInstalled,
		sqlErr:  errors.New("scm denied"),
		now:     now,
	})
	r := newRig(t)
	r.d.now = func() time.Time { return now }
	code, out, errs := r.do("doctor", "--json")
	if code != exitFail || errs != "" {
		t.Fatalf("code=%d err=%q out=%q", code, errs, out)
	}
	if !strings.Contains(out, `"verdict":"unknown"`) {
		t.Fatalf("expected unknown verdict, got %q", out)
	}
}

func TestDoctorCLIDoesNotFallBackToExeDirSettings(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	exeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(exeDir, defaultConfigName), []byte(`{"name":"exe-copy"}`), 0600); err != nil {
		t.Fatal(err)
	}

	var gotConfigPath string
	orig := newDoctorEnv
	newDoctorEnv = func(configPath string, d deps) blackbox.DoctorEnv {
		gotConfigPath = configPath
		return &cliFakeDoctorEnv{admin: true, hostSvc: blackbox.SvcRunning, sqlSvc: blackbox.SvcRunning, now: now}
	}
	t.Cleanup(func() { newDoctorEnv = orig })

	r := newRig(t)
	r.d.exeDir = func() string { return exeDir }
	r.d.now = func() time.Time { return now }
	code, _, errs := r.do("doctor", "--json")
	if code != exitOK || errs != "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if strings.HasPrefix(gotConfigPath, exeDir) {
		t.Fatalf("doctor fell back to exeDir settings %q", gotConfigPath)
	}
}

func TestDoctorCLIRelativeConfigBecomesAbsolute(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	var gotConfigPath string
	orig := newDoctorEnv
	newDoctorEnv = func(configPath string, d deps) blackbox.DoctorEnv {
		gotConfigPath = configPath
		return &cliFakeDoctorEnv{admin: true, hostSvc: blackbox.SvcRunning, sqlSvc: blackbox.SvcRunning, now: now}
	}
	t.Cleanup(func() { newDoctorEnv = orig })

	r := newRig(t)
	r.d.now = func() time.Time { return now }
	code, _, errs := r.do("doctor", "--config", "relative.json", "--json")
	if code != exitOK || errs != "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !filepath.IsAbs(gotConfigPath) {
		t.Fatalf("doctor --config relative.json passed non-absolute path %q", gotConfigPath)
	}
}

func TestDoctorRegistryCommandsExistInHelpTextAndHaveRequiredArgs(t *testing.T) {
	for _, entry := range blackbox.DoctorReasonRegistryEntries() {
		for _, step := range entry.Fix {
			lower := strings.ToLower(step)
			for _, bad := range []string{"remove that account", "narrow", "revoke", "remove access", "remove write"} {
				if strings.Contains(lower, bad) {
					t.Errorf("%s:%s fix step tells user to narrow/revoke access (%q): %q", entry.CheckID, entry.Reason, bad, step)
				}
			}
			idx := strings.Index(step, "unravis-blackbox ")
			if idx < 0 {
				continue
			}
			cmdLine := step[idx+len("unravis-blackbox "):]
			fields := strings.Fields(cmdLine)
			if len(fields) == 0 {
				t.Errorf("%s:%s empty command in %q", entry.CheckID, entry.Reason, step)
				continue
			}
			verb := fields[0]
			if _, ok := verbHelp[verb]; !ok {
				t.Errorf("%s:%s references unknown command %q in %q", entry.CheckID, entry.Reason, verb, step)
				continue
			}
			switch verb {
			case "remove-sql":
				if !strings.Contains(cmdLine, "--confirm-name") {
					t.Errorf("%s:%s remove-sql missing --confirm-name in %q", entry.CheckID, entry.Reason, step)
				}
			case "set-mongo-credentials":
				if !strings.Contains(cmdLine, "--mongo-address") {
					t.Errorf("%s:%s set-mongo-credentials missing --mongo-address in %q", entry.CheckID, entry.Reason, step)
				}
			case "config":
				if len(fields) < 4 || fields[1] != "set" {
					t.Errorf("%s:%s config step must be 'config set <key> <value>' in %q", entry.CheckID, entry.Reason, step)
				}
			}
		}
	}
}
