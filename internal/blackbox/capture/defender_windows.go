//go:build windows && (amd64 || arm64)

package capture

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

type winDefender struct{}

// NewDefenderRunner returns the real Defender side.
func NewDefenderRunner() DefenderRunner { return winDefender{} }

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

// limitedBuffer keeps at most max bytes and drops the rest.
type limitedBuffer struct {
	b   bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		l.b.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// Record starts Windows PowerShell from the system folder with a fixed argument list: the constant script, encoded. The recording
// goes to a folder made for this run in the administrator's own temporary folder (it holds file paths, so it must not be in a folder
// other accounts read) and is deleted before this returns. It is not stopped early: a recording cut off in the middle could leave
// Defender's own recorder running.
func (winDefender) Record(_ context.Context, seconds int) ([]byte, error) {
	if err := ValidSeconds(seconds); err != nil {
		return nil, &ReasonError{Word: "seconds", Err: err}
	}
	lock, err := takeLock()
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(lock) }()
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, &ReasonError{Word: "system-folder", Err: err}
	}
	// What a crashed run left behind goes first.
	if old, _ := filepath.Glob(filepath.Join(os.TempDir(), "unravis-capture-*")); len(old) > 0 {
		for _, d := range old {
			_ = os.RemoveAll(d)
		}
	}
	dir, err := os.MkdirTemp("", "unravis-capture-")
	if err != nil {
		return nil, &ReasonError{Word: "temp-folder", Err: err}
	}
	defer func() { _ = os.RemoveAll(dir) }()

	u := utf16.Encode([]rune(DefenderScript))
	raw := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(raw[2*i:], c)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second+3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), //nolint:gosec // fixed program, fixed arguments
		"-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	cmd.Env = append(os.Environ(), "UNRAVIS_CAPTURE_SECONDS="+strconv.Itoa(seconds), "UNRAVIS_CAPTURE_DIR="+dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out := &limitedBuffer{max: maxDefenderOutput}
	cmd.Stdout = out
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, &ReasonError{Word: "timeout", Err: ErrDefenderTimeout}
	}
	if err != nil && out.b.Len() == 0 {
		return nil, &ReasonError{Word: "powershell", Err: err}
	}
	return out.b.Bytes(), nil
}
