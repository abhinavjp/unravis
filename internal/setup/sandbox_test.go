package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/codemode/winsandbox"
)

func TestSandboxFolderSDDL(t *testing.T) {
	const entry = "(A;OICI;0x1200a9;;;S-1-15-2-2)"
	for in, want := range map[string]string{
		DefaultUserSDDL:                  "D:AI" + entry + "(A;OICIID;FA;;;S-1-5-21-1000)(A;OICIID;FA;;;SY)",
		"O:BAD:P(A;OICI;FA;;;SY)":        "D:P(A;OICI;FA;;;SY)" + entry,
		"D:AI(D;;FW;;;BU)(A;ID;FA;;;SY)": "D:AI(D;;FW;;;BU)" + entry + "(A;ID;FA;;;SY)",
	} {
		got, err := SandboxFolderSDDL(in)
		if err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", in, got, err, want)
		}
		if again, err := SandboxFolderSDDL(got); err != nil || again != got {
			t.Errorf("%s: added twice: %s %v", in, again, err)
		}
	}
	if _, err := SandboxFolderSDDL("O:BA"); err == nil {
		t.Error("a list with no entries was accepted")
	}
}

// The worker goes alone into its own folder, only that folder is opened to app packages, an update puts both right again, and an
// uninstall leaves nothing.
func TestSandboxWorkerIsPlacedOpenedAndRemoved(t *testing.T) {
	e := newEnv(t, "1.2.0")
	e.r.Payload = testPayload(t, "1.2.0", true, CLIExeName, SandboxExeName)
	o := e.machineOpts()
	l := NewLayout(o, e.dirs)
	opened := func(dir string) bool {
		s, err := e.sys.Sec.SDDL(dir)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(s, "S-1-15-2-2")
	}
	e.mustRun(OpInstall, o, UninstallOptions{})
	assertPayloadFile(t, e.r.Payload, SandboxExeName, l.SandboxExe)
	if !opened(l.SandboxDir) || opened(l.InstallDir) || opened(l.CLIDir) {
		t.Errorf("open to app packages: sandbox %v, program folder %v, bin %v", opened(l.SandboxDir), opened(l.InstallDir), opened(l.CLIDir))
	}
	if !workFolderOwned(l.InstallDir, SandboxDirName) {
		t.Error("setup does not know its own sandbox folder")
	}

	if err := e.sys.Sec.SetSDDL(l.SandboxDir, DefaultUserSDDL); err != nil {
		t.Fatal(err)
	}
	e.r.Payload = testPayload(t, "1.3.0", true, CLIExeName, SandboxExeName)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.3.0"
	e.mustRun(OpUpgrade, o, UninstallOptions{})
	assertPayloadFile(t, e.r.Payload, SandboxExeName, l.SandboxExe)
	if !opened(l.SandboxDir) {
		t.Error("the update did not open the sandbox folder again")
	}

	e.mustRun(OpUninstall, o, UninstallOptions{})
	if exists(l.SandboxDir) {
		t.Error("the sandbox folder is still there")
	}
}

// A setup program without the worker (every one until it ships) makes no folder, and a foreign file in the folder is not ours to delete.
func TestSandboxFolderOnlyWithAWorker(t *testing.T) {
	e := newEnv(t, "1.2.0")
	o := e.machineOpts()
	l := NewLayout(o, e.dirs)
	e.mustRun(OpInstall, o, UninstallOptions{})
	if exists(l.SandboxDir) {
		t.Error("a sandbox folder without a worker")
	}
	if err := os.Mkdir(l.SandboxDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(l.SandboxDir, "mine.txt"), "x")
	if workFolderOwned(l.InstallDir, SandboxDirName) {
		t.Error("a folder with somebody's file counts as ours")
	}
	e.mustRun(OpUninstall, o, UninstallOptions{})
	if !exists(filepath.Join(l.SandboxDir, "mine.txt")) {
		t.Error("the uninstall deleted a file it did not make")
	}
}

// Setup must put the worker where the app looks for it.
func TestSandboxNamesMatchTheApp(t *testing.T) {
	if SandboxDirName != winsandbox.WorkerDirName || SandboxExeName != winsandbox.WorkerExeName {
		t.Errorf("setup places %s in %s, the app looks for %s in %s", SandboxExeName, SandboxDirName, winsandbox.WorkerExeName, winsandbox.WorkerDirName)
	}
}
