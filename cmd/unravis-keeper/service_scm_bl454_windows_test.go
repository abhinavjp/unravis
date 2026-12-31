//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/keeperwire"
)

const bl454ServiceArg = "bl454-keeper-service"

// TestMain turns this test binary into the keeper service when the service manager starts it with bl454ServiceArg, a service
// name, a data folder and a pipe name. Otherwise it runs the tests.
func TestMain(m *testing.M) {
	if len(os.Args) == 5 && os.Args[1] == bl454ServiceArg {
		name, dir, pipe := os.Args[2], os.Args[3], os.Args[4]
		d := realDeps()
		d.getenv = func(k string) string {
			switch k {
			case datadir.EnvKeeperDir:
				return dir
			case datadir.EnvKeeperPipe:
				return pipe
			}
			return ""
		}
		if err := svc.Run(name, &handler{d: d}); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// BL-454: a keeper installed as a real service serves its pipe from Session 0, the server process is the service's own process,
// the production dialer accepts it, and it stops and deletes cleanly. It registers a temporary service, so it runs only elevated
// and on a throwaway runner (GITHUB_ACTIONS) or when UNRAVIS_SERVICE_TESTS=1.
func TestBL454KeeperServiceServesPipeFromSession0(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" && os.Getenv("UNRAVIS_SERVICE_TESTS") != "1" {
		t.Skip("installs a temporary service: set UNRAVIS_SERVICE_TESTS=1 on a throwaway machine")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an elevated (administrator) process to create a service")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Disconnect() }()

	name := fmt.Sprintf("UnravisKeeperBL454Test%d", os.Getpid())
	pipe := `\\.\pipe\` + name
	// Not t.TempDir: its cleanup fails the test if the service process still holds a file for a moment.
	dir, err := os.MkdirTemp("", "bl454-keeper-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	s, err := m.CreateService(name, exe, mgr.Config{StartType: mgr.StartManual}, bl454ServiceArg, name, dir, pipe)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = s.Control(svc.Stop)
		if err := s.Delete(); err != nil {
			t.Errorf("delete service: %v", err)
		}
		_ = s.Close()
	}()

	// Generous limit: only a hang reaches it, a loaded runner does not.
	waitState := func(want svc.State) svc.Status {
		t.Helper()
		end := time.Now().Add(2 * time.Minute)
		for {
			st, err := s.Query()
			if err != nil {
				t.Fatal(err)
			}
			if st.State == want {
				return st
			}
			if want == svc.Running && st.State == svc.Stopped {
				t.Fatalf("the service stopped instead of running (exit %d, %d)", st.Win32ExitCode, st.ServiceSpecificExitCode)
			}
			if time.Now().After(end) {
				t.Fatalf("service state %v, want %v", st.State, want)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	running := waitState(svc.Running)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// The production dialer refuses a server outside Session 0 or with an untrusted pipe owner.
	if err := keeper.NewClient(keeper.NewPipeDialer(pipe)).Ping(ctx); err != nil {
		t.Fatalf("ping through the production dialer: %v", err)
	}

	namep, err := windows.UTF16PtrFromString(pipe)
	if err != nil {
		t.Fatal(err)
	}
	var h windows.Handle
	for {
		h, err = windows.CreateFile(namep, keeperwire.ClientPipeAccess, 0, nil, windows.OPEN_EXISTING,
			windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			break
		}
		if err != windows.ERROR_PIPE_BUSY || ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var pid, session uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		t.Fatal(err)
	}
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeServerSessionId")
	if r, _, e := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&session))); r == 0 {
		t.Fatal(e)
	}
	if pid != running.ProcessId {
		t.Errorf("pipe server process %d, service process %d", pid, running.ProcessId)
	}
	if session != 0 {
		t.Errorf("pipe server session %d, want 0", session)
	}

	if _, err := s.Control(svc.Stop); err != nil {
		t.Fatal(err)
	}
	waitState(svc.Stopped)
}
