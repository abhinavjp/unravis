//go:build windows

package winhide

import (
	"os/exec"
	"syscall"
)

const (
	detachedProcess = 0x00000008
	createNoWindow  = 0x08000000
)

// Hide makes cmd start without a console window. Every other SysProcAttr field is kept. CREATE_NO_WINDOW and
// DETACHED_PROCESS conflict, so a command that is already detached only gets HideWindow.
func Hide(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	if cmd.SysProcAttr.CreationFlags&detachedProcess == 0 {
		cmd.SysProcAttr.CreationFlags |= createNoWindow
	}
}
