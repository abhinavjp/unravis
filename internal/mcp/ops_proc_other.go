//go:build !windows

package mcp

import (
	"os"
	"os/exec"
	"path/filepath"
)

// opHide has nothing to do off Windows.
func opHide(*exec.Cmd) {}

// opTrustedEnv off Windows has no per-machine folders to ask for: only PATH-free, empty environment and the root folder.
func opTrustedEnv() ([]string, string) { return []string{}, string(os.PathSeparator) }

func opResolve(p string) (string, error) { return filepath.EvalSymlinks(p) }
