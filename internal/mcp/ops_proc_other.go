//go:build !windows

package mcp

import "os/exec"

// opHide has nothing to do off Windows.
func opHide(*exec.Cmd) {}
