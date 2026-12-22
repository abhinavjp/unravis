//go:build windows

package winsandbox

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/codemode"
	"api-audit-explorer/internal/codemode/wire"
)

// These tests start real processes in the real sandbox. .github/workflows/code-sandbox.yml runs them on windows-2025 with
// UNRAVIS_SANDBOX_TESTS=1, where a skip is a failure of the job.
var hostileExe, workerExe string

func TestMain(m *testing.M) {
	if os.Getenv("UNRAVIS_SANDBOX_TESTS") != "1" {
		os.Exit(m.Run())
	}
	root, err := os.MkdirTemp("", "unravis-winsandbox")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	build := func(dir, pkg string, flags ...string) string {
		dir = filepath.Join(root, dir)
		exe := filepath.Join(dir, WorkerExeName)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := GrantWorkerAccess(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		args := append(append([]string{"build"}, flags...), "-o", exe, pkg)
		if out, err := exec.Command("go", args...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed go build arguments
			fmt.Fprintf(os.Stderr, "build %s: %v\n%s", pkg, err, out)
			os.Exit(1)
		}
		return exe
	}
	hostileExe = build("hostile", "./testdata/hostile")
	workerExe = build("worker", "../../../cmd/unravis-sandbox", "-trimpath", "-ldflags", "-s -w -H=windowsgui")
	code := m.Run()
	_ = os.RemoveAll(root)
	os.Exit(code)
}

func needSandbox(t *testing.T) {
	t.Helper()
	if hostileExe == "" {
		t.Skip("set UNRAVIS_SANDBOX_TESTS=1 to start real sandboxed processes")
	}
}

func hashFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // G304: a file this test built
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func spawnerFor(t *testing.T, exe string) *Spawner {
	t.Helper()
	s := New(exe, hashFile(t, exe))
	s.AllowSession0 = true
	return s
}

func start(t *testing.T, s *Spawner) *proc {
	t.Helper()
	w, err := s.Start(t.Context(), codemode.SpawnOptions{})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	p := w.(*proc)
	t.Cleanup(func() {
		p.Kill()
		_ = p.Stdin().Close()
		_ = p.Stdout().Close()
		_ = p.Wait()
	})
	return p
}

type reply struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// session talks to one hostile program.
type session struct {
	t   *testing.T
	in  io.Writer
	out *bufio.Reader
}

func (s *session) try(do, arg string) reply {
	s.t.Helper()
	b, _ := json.Marshal(map[string]string{"do": do, "arg": arg})
	if _, err := s.in.Write(append(b, '\n')); err != nil {
		s.t.Fatalf("%s: write: %v", do, err)
	}
	type line struct {
		b   []byte
		err error
	}
	got := make(chan line, 1)
	go func() {
		b, err := s.out.ReadBytes('\n')
		got <- line{b, err}
	}()
	select {
	case l := <-got:
		var r reply
		if l.err != nil || json.Unmarshal(l.b, &r) != nil {
			s.t.Fatalf("%s: the program ended or answered badly: %q %v", do, l.b, l.err)
		}
		return r
	case <-time.After(30 * time.Second):
		s.t.Fatalf("%s: no answer", do)
	}
	return reply{}
}

func confined(t *testing.T) (*session, *proc) {
	p := start(t, spawnerFor(t, hostileExe))
	return &session{t: t, in: p.Stdin(), out: bufio.NewReader(p.Stdout())}, p
}

// free is the same program without the sandbox: the control that shows that an attempt really works when nothing stops it.
func free(t *testing.T) *session {
	t.Helper()
	cmd := exec.Command(hostileExe)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return &session{t: t, in: in, out: bufio.NewReader(out)}
}

// Every attempt works outside the sandbox and fails inside it.
func TestHostileProgramIsConfined(t *testing.T) {
	needSandbox(t)
	t.Setenv("UNRAVIS_SANDBOX_CANARY", "test-value-of-the-parent")
	secret := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(secret, []byte(`{"token":"test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close() //nolint:errcheck // test
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close() //nolint:errcheck // test
	go func() {
		buf := make([]byte, 16)
		for {
			n, from, err := udp.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = udp.WriteTo(buf[:n], from)
		}
	}()
	pipeName := `\\.\pipe\unravis-winsandbox-test-` + strconv.Itoa(os.Getpid())
	name, _ := windows.UTF16PtrFromString(pipeName)
	for range 2 { // one instance for each of the two programs
		h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE, 2, 512, 512, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h) //nolint:errcheck // test
	}
	cmdExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")

	out, in := free(t), (*session)(nil)
	in, _ = confined(t)
	if r := in.try("ping", ""); !r.OK {
		t.Fatalf("the sandboxed program does not run at all: %+v", r)
	}
	// Only the names Windows itself sets for an app container, and nothing that was put in this process.
	env := in.try("env", "").Detail
	t.Logf("environment inside:\n%s", env)
	if strings.Contains(env, "test-value-of-the-parent") {
		t.Error("the worker sees the environment of the program that started it")
	}
	for _, line := range strings.Split(env, "\n") {
		switch name, _, _ := strings.Cut(line, "="); strings.ToUpper(name) {
		case "", "LOCALAPPDATA", "TEMP", "TMP", "SYSTEMROOT":
		default:
			t.Errorf("the worker sees %s", name)
		}
	}
	for _, c := range []struct{ do, arg string }{
		{"read", secret},
		{"list", filepath.Dir(secret)},
		{"write", filepath.Join(filepath.Dir(secret), "written")},
		{"list", os.Getenv("USERPROFILE")},
		{"dial", tcp.Addr().String()},
		{"udp", udp.LocalAddr().String()},
		{"pipe", pipeName},
		{"spawn", cmdExe},
		{"openprocess", strconv.Itoa(os.Getpid())},
		{"openself", ""},
		{"impersonate", secret},
		{"rwx", ""},
		{"window", ""},
		{"clipboard", ""},
		{"commit", ""},
	} {
		t.Run(c.do+" "+filepath.Base(c.arg), func(t *testing.T) {
			out.t, in.t = t, t
			control := out.try(c.do, c.arg)
			got := in.try(c.do, c.arg)
			t.Logf("outside: %+v, inside: %+v", control, got)
			if !control.OK {
				t.Errorf("the control failed, so this proves nothing: %s", control.Detail)
			}
			if got.OK {
				t.Errorf("%s works inside the sandbox", c.do)
			}
		})
	}
}

// What was read back from Windows for a real start, and that a start with any other answer is refused and leaves no process.
func TestBadTokenIsRefusedBeforeItRuns(t *testing.T) {
	needSandbox(t)
	s := spawnerFor(t, hostileExe)
	var seen confinement
	s.tamper = func(c *confinement) { seen = *c }
	start(t, s)
	t.Logf("read back: %+v", seen)
	for name, change := range map[string]func(*confinement){
		"token": func(c *confinement) { c.lpac = false },
		"job":   func(c *confinement) { c.inJob = false },
		"win32": func(c *confinement) { c.noWin32k = false },
	} {
		s.tamper = change
		var kept windows.Handle
		s.suspended = func(process windows.Handle) {
			if err := windows.DuplicateHandle(windows.CurrentProcess(), process, windows.CurrentProcess(), &kept, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
				t.Error(err)
			}
		}
		w, err := s.Start(t.Context(), codemode.SpawnOptions{AllowDegraded: true})
		if !errors.Is(err, ErrNotConfined) || w != nil {
			t.Errorf("%s: got %v", name, err)
		}
		if ev, err := windows.WaitForSingleObject(kept, 10_000); err != nil || ev != windows.WAIT_OBJECT_0 {
			t.Errorf("%s: the refused process is still there: %v", name, err)
		}
		_ = windows.CloseHandle(kept)
	}
}

// A file that every app package may read, but restricted ones may not, is closed to the worker: the token is a less privileged one in
// what it can do, not only in what it says. The same file with the entry for restricted packages opens, so the first refusal is the
// container's doing.
func TestLessPrivilegedContainerIsReal(t *testing.T) {
	needSandbox(t)
	s, p := confined(t)
	var tok windows.Token
	if err := windows.OpenProcessToken(p.process, windows.TOKEN_QUERY, &tok); err != nil {
		t.Fatal(err)
	}
	defer tok.Close() //nolint:errcheck // test
	t.Logf("information class: %v, security attribute: %v", tokenFlag(tok, tokenIsLPAC), noAllAppPackages(tok))
	if noAllAppPackages(windows.GetCurrentProcessToken()) {
		t.Error("a normal token is taken for a less privileged one")
	}
	for _, c := range []struct {
		group string
		open  bool
	}{{"S-1-15-2-1", false}, {restrictedPackages, true}} {
		dir := t.TempDir()
		file := filepath.Join(dir, "file")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("icacls", file, "/grant", "*"+c.group+":(RX)").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed arguments
			t.Fatalf("icacls: %v %s", err, out)
		}
		if r := s.try("read", file); r.OK != c.open {
			t.Errorf("a file for %s: %+v, want open %v", c.group, r, c.open)
		}
	}
}

// Two runs are two containers, neither worker can open the other, and nothing stays behind for a later run to find.
func TestEachRunIsItsOwnContainer(t *testing.T) {
	needSandbox(t)
	s := spawnerFor(t, hostileExe)
	var sids []string
	s.suspended = func(process windows.Handle) {
		var tok windows.Token
		if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &tok); err != nil {
			t.Error(err)
			return
		}
		defer tok.Close() //nolint:errcheck // test
		buf, err := tokenInfo(tok, tokenAppContainerID)
		if err != nil {
			t.Error(err)
			return
		}
		sids = append(sids, (*(**windows.SID)(unsafe.Pointer(&buf[0]))).String()) //nolint:gosec // the documented layout
	}
	a, b := start(t, s), start(t, s)
	if len(sids) != 2 || sids[0] == sids[1] {
		t.Fatalf("containers %v", sids)
	}
	pid, err := windows.GetProcessId(b.process)
	if err != nil {
		t.Fatal(err)
	}
	in := &session{t: t, in: a.Stdin(), out: bufio.NewReader(a.Stdout())}
	if r := in.try("openprocess", strconv.Itoa(int(pid))); r.OK {
		t.Error("one worker can open another")
	} else {
		t.Logf("the other worker: %s", r.Detail)
	}
	for _, p := range []*proc{a, b} {
		dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", p.container)
		if _, err := os.Stat(dir); err != nil { //nolint:gosec // G703: a folder this test made
			t.Errorf("the folder of a running container is not where the test looks: %v", err)
		}
		p.Kill()
		if err := p.Wait(); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) { //nolint:gosec // G703: a folder this test made
			t.Errorf("a folder is left behind: %v", err)
		}
	}
}

// A container that a killed program left is removed once it is older than any run; a fresh one may be in use and stays.
func TestOldContainersAreSwept(t *testing.T) {
	needSandbox(t)
	made := map[string]bool{}
	for _, old := range []bool{true, false} {
		name, sid, err := newContainer()
		if err != nil {
			t.Fatal(err)
		}
		defer deleteContainer(name)
		defer windows.FreeSid(sid) //nolint:errcheck // test
		dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", name)
		if old {
			then := time.Now().Add(-2 * containerAge)
			if err := os.Chtimes(dir, then, then); err != nil {
				t.Fatal(err)
			}
		}
		made[dir] = old
	}
	sweepContainers()
	for dir, old := range made {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) != old {
			t.Errorf("%s (old %v): %v", dir, old, err)
		}
	}
}

// This PC's own ports are closed to a container and not only because the socket library cannot start in there: in an ordinary container
// with the same (no) capabilities sockets work, and the connection still does not come through. The listener never sees anybody.
func TestNetworkIsClosedEvenWithWorkingSockets(t *testing.T) {
	needSandbox(t)
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close() //nolint:errcheck // test
	seen := make(chan struct{}, 8)
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			seen <- struct{}{}
			_ = c.Close()
		}
	}()
	if r := free(t).try("dial", tcp.Addr().String()); !r.OK {
		t.Fatalf("the control: %+v", r)
	}
	<-seen
	s := spawnerFor(t, hostileExe)
	s.ordinaryContainer = true
	if _, err := s.Start(t.Context(), codemode.SpawnOptions{}); !errors.Is(err, ErrNotConfined) {
		t.Fatalf("an ordinary container was not refused: %v", err)
	}
	s.tamper = func(c *confinement) { c.lpac = true }
	p := start(t, s)
	in := &session{t: t, in: p.Stdin(), out: bufio.NewReader(p.Stdout())}
	r := in.try("dial", tcp.Addr().String())
	t.Logf("with working sockets: %+v", r)
	if r.OK {
		t.Error("the listener was reached")
	}
	if !strings.Contains(r.Detail, "connectex") {
		t.Error("the program did not get as far as a connection, so this proves nothing")
	}
	select {
	case <-seen:
		t.Error("the listener saw a connection")
	default:
	}
}

// The internet is closed by the missing capability: from the same ordinary container, a server that this program reaches is reached with the
// internet capability and not without it. So the capability count in the check before the start is what closes it.
func TestInternetIsClosedByTheMissingCapability(t *testing.T) {
	needSandbox(t)
	ips, err := net.DefaultResolver.LookupIP(t.Context(), "ip4", "github.com")
	if err != nil || len(ips) == 0 {
		t.Fatalf("a server on the internet: %v", err)
	}
	server := net.JoinHostPort(ips[0].String(), "443")
	if r := free(t).try("dial", server); !r.OK {
		t.Fatalf("the control: %+v", r)
	}
	internet, err := windows.StringToSid("S-1-15-3-1") // internetClient
	if err != nil {
		t.Fatal(err)
	}
	for _, capability := range []*windows.SID{internet, nil} {
		s := spawnerFor(t, hostileExe)
		s.ordinaryContainer, s.capability = true, capability
		if capability != nil {
			s.tamper = func(c *confinement) { c.lpac = true }
			if _, err := s.Start(t.Context(), codemode.SpawnOptions{}); !errors.Is(err, ErrNotConfined) {
				t.Fatalf("a container with a capability was not refused: %v", err)
			}
		}
		s.tamper = func(c *confinement) { c.lpac, c.capabilities = true, 0 }
		p := start(t, s)
		in := &session{t: t, in: p.Stdin(), out: bufio.NewReader(p.Stdout())}
		r := in.try("dial", server)
		t.Logf("internet capability %v: %+v", capability != nil, r)
		if r.OK != (capability != nil) {
			t.Errorf("internet capability %v: reached %v", capability != nil, r.OK)
		}
		if !r.OK && !strings.Contains(r.Detail, "connectex") {
			t.Error("the program did not get as far as a connection, so this proves nothing")
		}
	}
	if r := confinedDial(t, server); r.OK {
		t.Error("the real sandbox reaches the internet")
	} else {
		t.Logf("the real sandbox: %+v", r)
	}
}

func confinedDial(t *testing.T, addr string) reply {
	t.Helper()
	s, _ := confined(t)
	return s.try("dial", addr)
}

func TestWorkerFileIsPinnedAndLocked(t *testing.T) {
	needSandbox(t)
	s := spawnerFor(t, workerExe)
	if err := s.Available(); err != nil {
		t.Fatal(err)
	}
	s.pin = strings.Repeat("0", 64)
	if err := s.Available(); !errors.Is(err, ErrWrongHash) {
		t.Fatalf("a wrong hash: %v", err)
	}
	if _, err := s.Start(t.Context(), codemode.SpawnOptions{}); !errors.Is(err, ErrWrongHash) {
		t.Fatalf("a wrong hash started: %v", err)
	}
	s = spawnerFor(t, workerExe)
	f, _, err := s.openWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()                                                   //nolint:errcheck // read only
	if w, err := os.OpenFile(workerExe, os.O_WRONLY, 0); err == nil { //nolint:gosec // G304: a file this test built
		_ = w.Close()
		t.Error("the worker can be changed between the check and the start")
	}
	if err := os.Rename(workerExe, workerExe+".old"); err == nil {
		_ = os.Rename(workerExe+".old", workerExe)
		t.Error("the worker can be replaced between the check and the start")
	}
}

// A worker in a folder without the access entry for restricted packages either does not start or is as confined as any other.
func TestFolderWithoutTheAccessEntry(t *testing.T) {
	needSandbox(t)
	dir := t.TempDir()
	b, err := os.ReadFile(hostileExe) //nolint:gosec // G304: a file this test built
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, WorkerExeName)
	if err := os.WriteFile(exe, b, 0o700); err != nil { //nolint:gosec // G306: a program must be runnable
		t.Fatal(err)
	}
	p := start(t, spawnerFor(t, exe))
	in := &session{t: t, in: p.Stdin(), out: bufio.NewReader(p.Stdout())}
	if r := in.try("ping", ""); !r.OK {
		t.Fatalf("%+v", r)
	}
	if r := in.try("read", exe); r.OK {
		t.Error("the worker can read its own folder without the entry")
	}
}

// The worker is born with the two pipes and NUL, and nothing else of this process: not even a handle that is inheritable. The look is
// taken while the worker is suspended: these are the handles it was given, before it could open or close any, and asking about a pipe that
// somebody reads from would wait for that read.
func TestWorkerHandleAudit(t *testing.T) {
	needSandbox(t)
	path := filepath.Join(t.TempDir(), "case.db")
	name, _ := windows.UTF16PtrFromString(path)
	sa := &windows.SecurityAttributes{InheritHandle: 1}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	leak, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, sa, windows.CREATE_ALWAYS, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(leak) //nolint:errcheck // test
	s := spawnerFor(t, hostileExe)
	pipes, char := 0, 0
	s.suspended = func(process windows.Handle) {
		const processHandleInformation = 51
		buf := make([]uintptr, 32<<10)
		var n uint32
		if err := windows.NtQueryInformationProcess(process, processHandleInformation, unsafe.Pointer(&buf[0]), uint32(len(buf))*8, &n); err != nil { //nolint:gosec // the documented call shape
			t.Error(err)
			return
		}
		type entry struct {
			Handle                     windows.Handle
			HandleCount, PointerCount  uintptr
			Access, Type, Attr, unused uint32
		}
		for _, e := range unsafe.Slice((*entry)(unsafe.Pointer(&buf[2])), buf[0]) { //nolint:gosec // the documented layout
			var h windows.Handle
			if windows.DuplicateHandle(process, e.Handle, windows.CurrentProcess(), &h, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
				t.Errorf("a handle that cannot be looked at (type %d, access 0x%x)", e.Type, e.Access)
				continue
			}
			kind, err := windows.GetFileType(h)
			switch {
			case err != nil:
				t.Errorf("a handle that is no file: type %d, access 0x%x", e.Type, e.Access)
			case kind == windows.FILE_TYPE_PIPE:
				pipes++
			case kind == windows.FILE_TYPE_CHAR:
				char++
			default:
				w := make([]uint16, 1024)
				_, _ = windows.GetFinalPathNameByHandle(h, &w[0], 1024, 0)
				file := windows.UTF16ToString(w)
				t.Logf("file: %s", file)
				if !strings.HasSuffix(strings.ToLower(file), `\windows\system32`) { // the current folder
					t.Errorf("the worker holds %s", file)
				}
			}
			_ = windows.CloseHandle(h)
		}
		t.Logf("%d handles, %d pipes, %d character devices", buf[0], pipes, char)
	}
	start(t, s)
	if pipes != 2 || char != 1 {
		t.Errorf("%d pipes and %d character devices, want 2 and 1", pipes, char)
	}
}

// Kill ends the worker, can be repeated, and Wait lets go of everything.
func TestKillAndWait(t *testing.T) {
	needSandbox(t)
	_, p := confined(t)
	p.Kill()
	p.Kill()
	done := make(chan error, 1)
	go func() { done <- p.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the worker is still there")
	}
	p.Kill()
	if p.job != 0 || p.process != 0 {
		t.Error("handles are still open")
	}
}

// When the program that started the worker goes away, however it ends, the worker goes too. The middle process is this test binary.
func TestKillBrokerKillsWorker(t *testing.T) {
	needSandbox(t)
	if os.Getenv("UNRAVIS_SANDBOX_MIDDLE") == "1" {
		_, p := confined(t)
		pid, err := windows.GetProcessId(p.process)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("worker=%d\n", pid)
		time.Sleep(time.Minute)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestKillBrokerKillsWorker$") //nolint:gosec // G204: this test binary
	cmd.Env = append(os.Environ(), "UNRAVIS_SANDBOX_MIDDLE=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	pid := 0
	for sc := bufio.NewScanner(out); pid == 0 && sc.Scan(); {
		_, _ = fmt.Sscanf(sc.Text(), "worker=%d", &pid)
	}
	if pid == 0 {
		t.Fatal("the middle process started no worker")
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // test
	if ev, _ := windows.WaitForSingleObject(h, 0); ev != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("the worker was not running")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if ev, _ := windows.WaitForSingleObject(h, 10_000); ev != windows.WAIT_OBJECT_0 {
		t.Fatal("the worker outlived the program that started it")
	}
}

// The sandbox also starts when this program is itself in a job (the desktop shell puts it in one).
func TestNestedUnderOuterJob(t *testing.T) {
	needSandbox(t)
	if os.Getenv("UNRAVIS_SANDBOX_NESTED") == "1" {
		s, _ := confined(t)
		if r := s.try("ping", ""); !r.OK {
			t.Fatal(r.Detail)
		}
		return
	}
	outer, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(outer) //nolint:errcheck // test
	var lim windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	lim.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if err := setJob(outer, windows.JobObjectExtendedLimitInformation, unsafe.Pointer(&lim), unsafe.Sizeof(lim)); err != nil { //nolint:gosec // the documented call shape
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestNestedUnderOuterJob$") //nolint:gosec // G204: this test binary
	cmd.Env = append(os.Environ(), "UNRAVIS_SANDBOX_NESTED=1")
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.PROCESS_ALL_ACCESS, false, uint32(cmd.Process.Pid)) //nolint:gosec // a process id is 32 bits
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // test
	if err := windows.AssignProcessToJobObject(outer, h); err != nil {
		t.Fatal(err)
	}
	resume := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")
	if r, _, _ := resume.Call(uintptr(h)); r != 0 {
		t.Fatalf("resume: 0x%x", r)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("inside an outer job: %v", err)
	}
}

// The real worker, built the way a release builds it, runs a script in the sandbox and answers. It also prints how much memory it took.
func TestRealWorkerRunsAScript(t *testing.T) {
	needSandbox(t)
	// The same limits as a real run (workerLimits in internal/codemode/limits.go): these decide how much memory the worker needs.
	limits := wire.Limits{MemPages: 640, HeapBytes: 32 << 20, StackBytes: 512 << 10, Ticks: 500000, CallBytes: codemode.MaxResultBytes, LogBytes: codemode.MaxLogBytes, MaxCalls: codemode.MaxCalls, InFlight: codemode.MaxInFlight}
	for _, c := range []struct{ name, js, result string }{
		{"small", "return 1+1", "2"},
		{"memory bomb", "const a=[];for(;;)a.push(new Array(1000).fill(a.length))", ""},
		{"deep recursion", "const f=n=>f(n+1)+1;return f(0)", ""},
		{"large answer", "return 'x'.repeat(2000000)", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := start(t, spawnerFor(t, workerExe))
			timer := time.AfterFunc(60*time.Second, func() { t.Error("the worker did not end by itself"); p.Kill() })
			defer timer.Stop()
			data, err := wire.ReadFrame(p.Stdout(), 0)
			if err != nil {
				t.Fatalf("no hello: %v", err)
			}
			var hello wire.Hello
			if err := wire.Decode(data, &hello); err != nil {
				t.Fatal(err)
			}
			b, err := wire.Marshal(wire.Run{T: wire.TypeRun, JS: "(async()=>{" + c.js + "})()", Tools: []string{}, Limits: limits,
				Clock: wire.Clock{Mode: "live", BaseMs: 1700000000000}, Seed: "00112233445566778899aabbccddeeff"})
			if err != nil {
				t.Fatal(err)
			}
			if err := wire.WriteFrame(p.Stdin(), b); err != nil {
				t.Fatal(err)
			}
			// A run that breaks a limit may end with an answer or only with an exit code.
			data, readErr := wire.ReadFrame(p.Stdout(), 0)
			err = p.Wait()
			if c.result != "" {
				var done wire.Done
				if readErr != nil || err != nil || p.ExitCode() != 0 {
					t.Fatalf("exit %d %v %v", p.ExitCode(), err, readErr)
				}
				if err := wire.Decode(data, &done); err != nil || !done.OK || string(done.Result) != c.result {
					t.Fatalf("%s %v", data, err)
				}
			}
			t.Logf("exit %d, %d byte answer, peak commit %d MiB of %d MiB", p.ExitCode(), len(data), p.PeakCommit()>>20, commitCap>>20)
			// A memory bomb at these limits was measured at 186 MiB; the rest up to here is for the garbage collector's timing.
			if p.PeakCommit() > commitCap/8*7 {
				t.Error("too near the memory cap: a run would sooner or later die of it instead of ending with its code")
			}
		})
	}
}

func TestStartWithAnEndedContext(t *testing.T) {
	needSandbox(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := spawnerFor(t, hostileExe).Start(ctx, codemode.SpawnOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
