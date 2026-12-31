package main

import (
	"os"
	"path/filepath"

	"api-audit-explorer/internal/blackbox"
)

// BL-617: the tray's "Open Unravis Lite". Lite is a zip the person unzips; it is offered only when it is already where it is kept: beside
// this app, or in the Blackbox program folder (where the Blackbox self-update keeps it current). Nothing is downloaded or installed here.

const liteExe = "unravis-lite.exe"

func liteDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if dir, err := (blackbox.OSEnv{}).ProgramDir(); err == nil {
		dirs = append(dirs, dir)
	}
	return dirs
}

// findLite returns the first plain file unravis-lite.exe in dirs, or "". A link is not followed.
func findLite(dirs []string) string {
	for _, dir := range dirs {
		p := filepath.Join(dir, liteExe)
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
