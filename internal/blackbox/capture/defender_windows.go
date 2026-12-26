//go:build windows && (amd64 || arm64)

package capture

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winDefender struct{ host Host }

// NewDefenderRunner returns the real Defender side.
func NewDefenderRunner(h Host) DefenderRunner { return winDefender{host: h} }

func (winDefender) Service() (string, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return "", ErrNoAdmin
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return "", &ReasonError{Word: "service-manager", Err: err}
	}
	defer func() { _ = windows.CloseServiceHandle(m) }()
	name, _ := windows.UTF16PtrFromString("WinDefend")
	s, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return ServiceAbsent, nil
	}
	if err != nil {
		return "", &ReasonError{Word: "service-unreadable", Err: err}
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s, &st); err != nil {
		return "", &ReasonError{Word: "service-unreadable", Err: err}
	}
	if st.CurrentState == windows.SERVICE_RUNNING {
		return ServiceRunning, nil
	}
	return ServiceStopped, nil
}

// readSystemFolders asks Windows for its folders. An environment variable can be set by the person's own programs; these cannot.
func readSystemFolders() (systemFolders, error) {
	var f systemFolders
	var err error
	if f.System, err = windows.GetSystemDirectory(); err != nil {
		return f, err
	}
	if f.Windows, err = windows.GetSystemWindowsDirectory(); err != nil {
		return f, err
	}
	if f.ProgramData, err = windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0); err != nil {
		return f, err
	}
	f.ProgramFiles, err = windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return f, err
}

func (w winDefender) Record(ctx context.Context, seconds int, started func()) ([]byte, error) {
	folders, err := readSystemFolders()
	if err != nil {
		return nil, &ReasonError{Word: "system-folder", Err: err}
	}
	return defenderSteps{
		lock:     func() (string, func(), error) { return lockCapture(w.host) },
		present:  func() bool { return recorderPresent(folders) },
		watchdog: w.host.Watchdog,
		script: func(ctx context.Context, dir string, seconds int, out io.Writer) error {
			return runScript(ctx, folders, dir, seconds, out)
		},
		cancel: cancelRecorder,
	}.record(ctx, seconds, started)
}

func recorderPresent(f systemFolders) bool {
	st, err := os.Stat(filepath.Join(f.System, "wpr.exe"))
	return err == nil && st.Mode().IsRegular()
}

// encodeScript is the script in the form -EncodedCommand takes.
func encodeScript(text string) string {
	u := utf16.Encode([]rune(text))
	raw := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(raw[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// runScript starts Windows PowerShell from the system folder with a fixed argument list (the constant script, encoded), the
// environment of recorderEnv and a console of its own that has no window, so Ctrl+C and the closing of the person's console do not
// reach it half way. It and everything it starts are in a job object that ends with this process.
func runScript(ctx context.Context, f systemFolders, dir string, seconds int, out io.Writer) error {
	return runInJob(ctx, f, dir, seconds, out, filepath.Join(f.System, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodeScript(DefenderScript))
}

func runInJob(ctx context.Context, f systemFolders, dir string, seconds int, out io.Writer, program string, args ...string) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(job) }()
	var lim windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	lim.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&lim)), uint32(unsafe.Sizeof(lim))); err != nil { //nolint:gosec // the documented call shape
		return err
	}
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // a program of the system folder, fixed arguments
	cmd.Env = recorderEnv(f, dir, seconds)
	cmd.Dir = f.System
	cmd.Stdout = out
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	cmd.Cancel = func() error {
		_ = windows.TerminateJobObject(job, 1)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 10 * time.Second // a grandchild that keeps the output open does not keep this waiting
	if err := cmd.Start(); err != nil {
		return err
	}
	// PowerShell needs far longer to load than this takes, so nothing it starts is outside the job.
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)) //nolint:gosec // a process id
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		_ = windows.CloseHandle(h)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}

// cancelRecorder throws away the recording Defender's cmdlet started, if one is running. The recording belongs to Windows, not to the
// process that started it, so killing PowerShell does not end it.
func cancelRecorder(base string) leftover {
	f, err := readSystemFolders()
	if err != nil {
		return leftUnknown
	}
	if !recorderPresent(f) {
		return leftNothing
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(f.System, "wpr.exe"), "-cancel", "-instancename", recorderInstance) //nolint:gosec // fixed program and arguments
	cmd.Env = recorderEnv(f, base, 0)
	cmd.Dir = f.System
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) || ctx.Err() != nil {
		return leftUnknown
	}
	return cancelMeaning(true, uint32(cmd.ProcessState.ExitCode())) //nolint:gosec // Windows exit codes are 32 bits
}
