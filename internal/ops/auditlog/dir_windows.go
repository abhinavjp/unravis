//go:build windows

package auditlog

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// platformDefaultDir is %ProgramData%\Unravis\ops-audit, asked of the system (the known folder), never read from an environment
// variable: whoever starts the process must not be able to move the log.
func platformDefaultDir() string {
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil || base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "Unravis", "ops-audit")
}
