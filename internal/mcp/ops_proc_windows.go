//go:build windows

package mcp

import (
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// opHide starts the reader without a console window.
func opHide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// opTrustedEnv asks Windows for the folders the child needs, so a parent that set SystemRoot, ProgramData and the like cannot point the reader at
// another settings copy. The second value is the folder the child starts in.
func opTrustedEnv() ([]string, string) {
	win, err := windows.GetWindowsDirectory()
	if err != nil || win == "" {
		win = `C:\Windows`
	}
	env := []string{"SystemRoot=" + win, "windir=" + win}
	if v := filepath.VolumeName(win); v != "" {
		env = append(env, "SystemDrive="+v)
	}
	if pd, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0); err == nil && pd != "" {
		env = append(env, "ProgramData="+pd, "ALLUSERSPROFILE="+pd)
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil || dir == "" {
		dir = filepath.Join(win, "System32")
	}
	return env, dir
}

// opResolve gives the real path of p, with links and junctions resolved.
func opResolve(p string) (string, error) {
	return filepath.EvalSymlinks(p)
}
