package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

func turnOn(e *testEnv) Result {
	// What a hostile unelevated process could add to the request must not matter.
	o := Options{Scope: ScopeUser, Location: filepath.Join(e.dirs.LocalAppData, "evil"), StartAtSignIn: true, Blackbox: &BlackboxOptions{Name: "evil"}, ReadKeyFile: `C:\evil`}
	if runtime.GOOS == "windows" {
		return e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, ForThisPC: true, Silent: true, Options: o})
	}
	// Preflight needs Windows drive letters: here only the plan is run, as Perform makes it.
	o = forThisPC(o, e.dirs)
	old, err := detectMachine(e.sys.Reg)
	if err != nil {
		e.t.Fatal(err)
	}
	p, err := e.r.NewPlan(ResolveOp(OpInstall, old, "1.0.0"), o, UninstallOptions{}, old)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.r.Execute(t0ctx(), p)
}

// BL-1007: a just-for-me install becomes the one for everyone; the person's data stays and their own copy goes only afterwards.
func TestTurnOnForThisPCMovesAJustForMeInstall(t *testing.T) {
	e := newEnv(t, "1.0.0")
	e.mustRun(OpInstall, e.userOpts(), UninstallOptions{})
	own, err := DetectIn(e.sys.Reg, HKCU)
	if err != nil || own == nil {
		t.Fatal(own, err)
	}
	saved := filepath.Join(e.dirs.AppData, "APIAuditExplorer", "connections.dat")
	writeFile(t, saved, "sealed")
	res := turnOn(e)
	if res.Outcome != OutcomeDone {
		t.Fatalf("%+v", res)
	}
	if want := filepath.Join(e.dirs.ProgramFiles, "Unravis", AppExeName); res.AppExe != want || !exists(want) {
		t.Fatal(res.AppExe)
	}
	if !exists(filepath.Join(own.Location, AppExeName)) {
		t.Fatal("the elevated part removed the person's own copy")
	}
	if spec, err := e.sys.Svc.Config(keeper.ServiceName); err != nil || spec.ExePath != filepath.Join(e.dirs.ProgramFiles, "Unravis", KeeperExeName) {
		t.Fatal(spec, err)
	}
	if gone := e.r.RemoveUserCopy(t0ctx(), own); gone.Outcome != OutcomeDone {
		t.Fatalf("%+v", gone)
	}
	if exists(filepath.Join(own.Location, AppExeName)) {
		t.Fatal("the old copy is still there")
	}
	if left, _ := DetectIn(e.sys.Reg, HKCU); left != nil {
		t.Fatal("the old Installed apps entry is still there")
	}
	if b, _ := os.ReadFile(saved); string(b) != "sealed" { //nolint:gosec // a test path
		t.Fatal("saved connections changed")
	}
	if st, _ := e.sys.Svc.State(keeper.ServiceName); st != blackbox.SvcRunning {
		t.Fatal("the keeper does not run", st)
	}
}

// A keeper that is stopped is started again, and a second press repairs instead of installing twice.
func TestTurnOnForThisPCTwiceRepairs(t *testing.T) {
	e := newEnv(t, "1.0.0")
	if res := turnOn(e); res.Outcome != OutcomeDone || res.Op != OpInstall {
		t.Fatalf("%+v", res)
	}
	if err := e.sys.Svc.Stop(keeper.ServiceName); err != nil {
		t.Fatal(err)
	}
	if res := turnOn(e); res.Outcome != OutcomeDone || res.Op != OpRepair {
		t.Fatalf("%+v", res)
	}
	if st, _ := e.sys.Svc.State(keeper.ServiceName); st != blackbox.SvcRunning {
		t.Fatal(st)
	}
}

func TestTurnOnForThisPCIsAnInstallOnly(t *testing.T) {
	e := newEnv(t, "1.0.0")
	if res := e.r.Perform(t0ctx(), WorkRequest{Op: OpUninstall, ForThisPC: true}); res.Outcome != OutcomeInvalid {
		t.Fatalf("%+v", res)
	}
}

// Whatever the unelevated side asks for, the elevated part installs to the standard folder and nothing else.
func TestForThisPCDropsEveryOtherChoice(t *testing.T) {
	d := Dirs{ProgramFiles: `C:\Program Files`}
	o := forThisPC(Options{Scope: ScopeUser, Location: `C:\evil`, Blackbox: &BlackboxOptions{}, Firewall: &FirewallOptions{}, ReadKeyFile: "x", Releases: true, OpenWhenDone: true}, d)
	if o != (Options{Scope: ScopeMachine, Location: DefaultLocation(ScopeMachine, d), CloseRunningApp: true}) {
		t.Fatalf("%+v", o)
	}
}

// A Blackbox that is already here is written down from its own protected settings, so later upgrades keep it.
func TestTurnOnForThisPCRecordsTheBlackboxThatIsHere(t *testing.T) {
	e := newEnv(t, "1.0.0")
	l := NewLayout(forThisPC(Options{}, e.dirs), e.dirs)
	exe, cfgPath, _ := l.BlackboxPaths()
	cfg := blackbox.Default()
	cfg.Name, cfg.Folder, cfg.LogPaths = "here", filepath.Join(e.root, "D", "rec"), []string{}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfgPath, string(data))
	e.f.Svc.Put(ServiceSpec{Name: blackbox.ServiceName, ExePath: exe}, blackbox.SvcRunning)
	p := &Plan{Layout: l, r: e.r}
	var s State
	p.adoptInstalledBlackbox(&s)
	if s.Blackbox == nil || s.Blackbox.Name != "here" || s.Blackbox.Port != cfg.Port || s.Firewall != nil {
		t.Fatalf("%+v %v", s, e.log)
	}
}

// A downgrade asked for together with "for this PC" is dropped: the newer install stays.
func TestForThisPCNeverDowngrades(t *testing.T) {
	e := newEnv(t, "2.0.0")
	e.mustRun(OpInstall, e.machineOpts(), UninstallOptions{})
	e.r.Payload = testPayload(t, "1.2.0", true)
	res := e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, ForThisPC: true, AllowDowngrade: true})
	if res.Outcome != OutcomePreflightFailed {
		t.Fatalf("%+v", res)
	}
}
