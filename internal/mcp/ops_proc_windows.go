//go:build windows

package mcp

import (
	"os/exec"
	"syscall"
)

// opHide starts the reader without a console window.
func opHide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
