//go:build !windows

package winhide

import "os/exec"

// Hide does nothing outside Windows.
func Hide(cmd *exec.Cmd) {}
