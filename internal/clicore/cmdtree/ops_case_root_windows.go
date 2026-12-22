//go:build windows

package cmdtree

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// opsProgramData is the ProgramData folder from Windows itself, not from the environment of the caller (a hostile caller could set
// %ProgramData%; the trust check would still refuse it, but the reader does not read a path the caller can steer).
func opsProgramData() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return ""
	}
	return p
}

// opsBlackboxProgramDir is the recorder's program folder, from Windows itself for the same reason.
func opsBlackboxProgramDir() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return ""
	}
	return filepath.Join(p, "Unravis Blackbox")
}
