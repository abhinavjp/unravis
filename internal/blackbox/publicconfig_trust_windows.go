//go:build windows

package blackbox

import (
	"path/filepath"

	"api-audit-explorer/internal/datadir"
)

// publicConfigCheck reads the owner, access list and link flag of the copy's folder and of the copy itself, each from one handle that
// does not follow a link, and applies datadir.CheckReadOnlyFolder and datadir.CheckReadOnlyFile. A folder or file that is missing or
// cannot be read is not trusted.
func publicConfigCheck(path string) error {
	fs, err := datadir.ReadFolderSecurity(filepath.Dir(path))
	if err != nil {
		return err
	}
	if err := datadir.CheckReadOnlyFolder("The Blackbox settings copy folder", fs); err != nil {
		return err
	}
	ffs, err := datadir.ReadFileSecurity(path)
	if err != nil {
		return err
	}
	return datadir.CheckReadOnlyFile("The Blackbox settings copy", ffs)
}
