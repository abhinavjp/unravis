//go:build windows

package winsandbox

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/codemode"
)

// Attributes and policy bits that golang.org/x/sys/windows does not name (winbase.h).
const (
	attrSecurityCapabilities = 0x00020009
	attrJobList              = 0x0002000D
	attrChildProcessPolicy   = 0x0002000E
	attrAllAppPackagesPolicy = 0x0002000F

	childProcessRestricted = 1
	allAppPackagesOptOut   = 1

	// PROCESS_CREATION_MITIGATION_POLICY_*_ALWAYS_ON
	policyHeapTerminate   = 1 << 12
	policyBottomUpASLR    = 1 << 16
	policyHighEntropyASLR = 1 << 20
	policyStrictHandles   = 1 << 24
	policyNoWin32k        = 1 << 28
	policyNoExtensions    = 1 << 32
	policyNoDynamicCode   = 1 << 36
	policyNoFonts         = 1 << 48
	policyNoRemoteImage   = 1 << 52
	policyNoLowImage      = 1 << 56
	policySystem32First   = 1 << 60
	mitigations           = policyHeapTerminate | policyBottomUpASLR | policyHighEntropyASLR | policyStrictHandles | policyNoWin32k |
		policyNoExtensions | policyNoDynamicCode | policyNoFonts | policyNoRemoteImage | policyNoLowImage | policySystem32First
	// PROCESS_CREATION_MITIGATION_POLICY2_FSCTL_SYSTEM_CALL_DISABLE_ALWAYS_ON. Windows before build 22000 does not know it and refuses the
	// whole list, so it is left out there. On those builds the worker can send control codes to what it holds: its two pipes, NUL and the
	// files of its own container.
	policy2NoFsctl = 1 << 56
)

// testHooks are nil outside tests.
type testHooks struct {
	// suspended looks at the worker before it runs.
	suspended func(process windows.Handle)
	// ordinaryContainer makes a container that is not a less privileged one and that knows SystemRoot, which is what the socket library
	// needs to work. The check before the start refuses it unless tamper lies about it.
	ordinaryContainer bool
	// capability is the one capability SID the container gets. The check before the start refuses it unless tamper lies about it.
	capability *windows.SID
}

type securityCapabilities struct {
	AppContainerSid *windows.SID
	Capabilities    *windows.SIDAndAttributes
	CapabilityCount uint32
	Reserved        uint32
}

// Available says whether a worker could start here: a pinned build, a supported Windows, a user session, and the pinned file in place.
func (s *Spawner) Available() error {
	if err := s.supported(); err != nil {
		return err
	}
	f, _, err := s.openWorker()
	if err != nil {
		return err
	}
	return f.Close()
}

func (s *Spawner) supported() error {
	if b, err := hex.DecodeString(s.pin); err != nil || len(b) != sha256.Size {
		return ErrNotPinned
	}
	if v := windows.RtlGetVersion(); v.BuildNumber < minBuild {
		return ErrUnsupported
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return err
	}
	if session == 0 && !s.AllowSession0 {
		return ErrSession0
	}
	return nil
}

// openWorker opens the worker so that nobody can open it for writing, rename or delete it while the handle is open, checks its hash, and
// returns the real path of exactly that file (links resolved), so what was checked is what is started. It does not stop a program that
// mapped the file for writing before this: such a program can already write in the install folder, and so replace Unravis itself.
func (s *Spawner) openWorker() (*os.File, string, error) {
	name, err := windows.UTF16PtrFromString(s.exe)
	if err != nil {
		return nil, "", err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, "", fmt.Errorf("winsandbox: opening the worker: %w", err)
	}
	f := os.NewFile(uintptr(h), s.exe)
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		_ = f.Close()
		return nil, "", fmt.Errorf("winsandbox: reading the worker: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum.Sum(nil))), []byte(s.pin)) != 1 {
		_ = f.Close()
		return nil, "", ErrWrongHash
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0) //nolint:gosec // 32768
	if err != nil || n == 0 || int(n) >= len(buf) {
		_ = f.Close()
		return nil, "", fmt.Errorf("winsandbox: the path of the worker: %w", errors.Join(err, ErrWrongHash))
	}
	return f, windows.UTF16ToString(buf[:n]), nil
}

// Start starts one confined worker for one run.
// Every failure is a plain error (sandbox_unavailable). ErrDegradedRefused is not used: it tells the person that allowing less isolation
// would help, and there is no less isolated way to start.
func (s *Spawner) Start(ctx context.Context, _ codemode.SpawnOptions) (codemode.Worker, error) {
	p, err := s.start(ctx)
	if err != nil {
		return nil, err // never a typed nil inside the interface
	}
	return p, nil
}

func (s *Spawner) start(ctx context.Context) (_ *proc, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.supported(); err != nil {
		return nil, err
	}
	file, path, err := s.openWorker()
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // read only; held until the process exists

	sweepNow()
	container, sid, err := newContainer()
	if err != nil {
		return nil, err
	}
	defer windows.FreeSid(sid) //nolint:errcheck // nothing to do about it
	job, err := newJob()
	if err != nil {
		deleteContainer(container)
		return nil, err
	}
	p := &proc{job: job, sha: s.pin, container: container}
	defer func() {
		if err != nil {
			p.abandon()
		}
	}()

	// The worker's ends are inheritable, and only the handles in the list below are inherited at all.
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, fmt.Errorf("winsandbox: pipe: %w", err)
	}
	p.stdin = os.NewFile(uintptr(inW), "sandbox-stdin")
	defer windows.CloseHandle(inR) //nolint:errcheck // the child has its own copy
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		return nil, fmt.Errorf("winsandbox: pipe: %w", err)
	}
	p.stdout = os.NewFile(uintptr(outR), "sandbox-stdout")
	defer windows.CloseHandle(outW) //nolint:errcheck // the child has its own copy
	nulName, err := windows.UTF16PtrFromString("NUL")
	if err != nil {
		return nil, err
	}
	nul, err := windows.CreateFile(nulName, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("winsandbox: NUL: %w", err)
	}
	defer windows.CloseHandle(nul) //nolint:errcheck // the child has its own copy
	handles := []windows.Handle{inR, outW, nul}
	for _, h := range handles {
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return nil, fmt.Errorf("winsandbox: handle: %w", err)
		}
	}

	pi, err := create(path, handles, job, sid, s.testHooks)
	if err != nil {
		return nil, fmt.Errorf("winsandbox: starting the worker: %w", err)
	}
	p.process = pi.Process
	defer windows.CloseHandle(pi.Thread) //nolint:errcheck // only needed to resume

	// The worker has not run one instruction yet. It runs only if Windows says that every layer is on.
	got := readConfinement(pi.Process, job, windows.Handle(file.Fd()), sid)
	if s.suspended != nil {
		s.suspended(pi.Process)
	}
	if s.tamper != nil {
		s.tamper(&got)
	}
	if err := got.check(); err != nil {
		return nil, err
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		return nil, fmt.Errorf("winsandbox: resuming the worker: %w", err)
	}
	return p, nil
}

// create makes the suspended process with every layer set at birth: it is never outside the job or the container, not even suspended.
func create(path string, handles []windows.Handle, job windows.Handle, sid *windows.SID, hooks testHooks) (*windows.ProcessInformation, error) {
	attrs, err := windows.NewProcThreadAttributeList(6)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	jobs := []windows.Handle{job}
	policy := []uint64{mitigations, 0}
	policySize := unsafe.Sizeof(policy[0])
	if windows.RtlGetVersion().BuildNumber >= fsctlBuild {
		policy[1] = policy2NoFsctl
		policySize *= 2
	}
	child, packages := new(uint32), new(uint32)
	*child, *packages = childProcessRestricted, allAppPackagesOptOut
	caps := &securityCapabilities{AppContainerSid: sid}
	if hooks.ordinaryContainer {
		*packages = 0
	}
	if hooks.capability != nil {
		caps.Capabilities = &windows.SIDAndAttributes{Sid: hooks.capability, Attributes: windows.SE_GROUP_ENABLED}
		caps.CapabilityCount = 1
	}
	private, err := privateObject()
	if err != nil {
		return nil, err
	}
	for _, a := range []struct {
		id    uintptr
		value unsafe.Pointer
		size  uintptr
	}{
		{windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles)) * unsafe.Sizeof(handles[0])}, //nolint:gosec // the documented call shape
		{attrJobList, unsafe.Pointer(&jobs[0]), unsafe.Sizeof(jobs[0])},                                                             //nolint:gosec // the documented call shape
		{windows.PROC_THREAD_ATTRIBUTE_MITIGATION_POLICY, unsafe.Pointer(&policy[0]), policySize},                                   //nolint:gosec // the documented call shape
		{attrChildProcessPolicy, unsafe.Pointer(child), unsafe.Sizeof(*child)},                                                      //nolint:gosec // the documented call shape
		{attrSecurityCapabilities, unsafe.Pointer(caps), unsafe.Sizeof(*caps)},                                                      //nolint:gosec // the documented call shape
		{attrAllAppPackagesPolicy, unsafe.Pointer(packages), unsafe.Sizeof(*packages)},                                              //nolint:gosec // the documented call shape
	} {
		if err := attrs.Update(a.id, a.value, a.size); err != nil {
			return nil, err
		}
	}
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	cmd, err := windows.UTF16PtrFromString(windows.EscapeArg(WorkerExeName))
	if err != nil {
		return nil, err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(sys)
	if err != nil {
		return nil, err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = handles[0], handles[1], handles[2]
	// Nothing of the user's environment reaches the worker. Windows refuses to start an app container without LOCALAPPDATA (it points it
	// at the folder of the container), so that one name is there, with a value that says nothing about the user.
	env, err := windows.UTF16FromString("LOCALAPPDATA=" + sys)
	if err != nil {
		return nil, err
	}
	if hooks.ordinaryContainer {
		root, err := windows.UTF16FromString("SystemRoot=" + filepath.Dir(sys))
		if err != nil {
			return nil, err
		}
		env = append(env, root...)
	}
	env = append(env, 0)
	pi := new(windows.ProcessInformation)
	err = windows.CreateProcess(app, cmd, private, private, true,
		windows.CREATE_SUSPENDED|windows.EXTENDED_STARTUPINFO_PRESENT|windows.DETACHED_PROCESS|windows.CREATE_UNICODE_ENVIRONMENT,
		&env[0], dir, &si.StartupInfo, pi)
	runtime.KeepAlive(handles)
	runtime.KeepAlive(sid)
	if err != nil {
		return nil, err
	}
	return pi, nil
}

// privateObject is the access list of the worker's process and thread: this user and the system, and no app container, so a worker cannot
// open another one (or itself by its number).
func privateObject() (*windows.SecurityAttributes, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)(A;;GA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return sa, nil
}

// proc is one worker process.
type proc struct {
	stdin, stdout *os.File
	sha           string
	container     string

	mu           sync.Mutex // guards the two handles
	job, process windows.Handle

	wait     sync.Once
	waitErr  error
	exitCode uint32
	peak     uint64
}

func (p *proc) Stdin() io.WriteCloser { return p.stdin }
func (p *proc) Stdout() io.ReadCloser { return p.stdout }

// Mode is always the LPAC sandbox: a process whose token says anything else was never resumed.
func (p *proc) Mode() string   { return codemode.ModeLPAC }
func (p *proc) SHA256() string { return p.sha }

// Kill ends everything in the job.
func (p *proc) Kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job != 0 {
		_ = windows.TerminateJobObject(p.job, 1)
	}
}

// Wait returns when the process is gone, and lets go of its handles.
func (p *proc) Wait() error {
	p.wait.Do(func() {
		p.mu.Lock()
		h := p.process
		p.mu.Unlock()
		// Only this function closes the handle, so it stays good for the whole wait.
		if ev, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil || ev != windows.WAIT_OBJECT_0 {
			p.waitErr = fmt.Errorf("winsandbox: waiting for the worker: %w", errors.Join(err, os.ErrInvalid))
		} else if err := windows.GetExitCodeProcess(h, &p.exitCode); err != nil {
			p.waitErr = err
		}
		p.mu.Lock()
		p.peak = peakCommit(p.job)
		p.mu.Unlock()
		p.closeHandles()
		deleteContainer(p.container)
	})
	return p.waitErr
}

func (p *proc) closeHandles() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.process != 0 {
		_ = windows.CloseHandle(p.process)
		p.process = 0
	}
	if p.job != 0 {
		_ = windows.CloseHandle(p.job)
		p.job = 0
	}
}

// ExitCode is the exit code of the worker, once Wait returned nil.
func (p *proc) ExitCode() int { return int(p.exitCode) }

// PeakCommit is the most memory the worker had committed at once, in bytes, once Wait returned.
func (p *proc) PeakCommit() uint64 { return p.peak }

// abandon undoes a start that failed.
func (p *proc) abandon() {
	p.Kill()
	p.mu.Lock()
	if p.process != 0 {
		_ = windows.TerminateProcess(p.process, 1) // also when it is not in the job, which may be why it was refused
		_, _ = windows.WaitForSingleObject(p.process, 2000)
	}
	p.mu.Unlock()
	p.closeHandles()
	deleteContainer(p.container)
	if p.stdin != nil {
		_ = p.stdin.Close()
	}
	if p.stdout != nil {
		_ = p.stdout.Close()
	}
}
