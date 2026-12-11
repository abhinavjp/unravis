//go:build windows

package blackbox

import (
	"errors"
	"os"
	"runtime"
	"strings"

	"golang.org/x/sys/windows"
)

// replaceSettingsFile prepares the replacement with the existing file?s owner and access list.
func replaceSettingsFile(from, to string) error {
	h, err := openACLFile(to, windows.READ_CONTROL)
	if errors.Is(err, os.ErrNotExist) {
		return os.Rename(from, to)
	}
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	windows.CloseHandle(h)
	if err != nil {
		return err
	}
	if err := copySettingsPermissions(from, sd); err != nil {
		return err
	}
	return os.Rename(from, to)
}

func copySettingsPermissions(path string, sd *windows.SECURITY_DESCRIPTOR) error {
	defer runtime.KeepAlive(sd)
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	current, err := ownerSID(path)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	control, _, err := sd.Control()
	if err != nil {
		return err
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		info |= windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if owner != nil && !strings.EqualFold(current, owner.String()) {
		restore, err := enablePrivilege(seRestorePrivilege)
		if err != nil {
			return err
		}
		defer restore()
		info |= windows.OWNER_SECURITY_INFORMATION
	} else {
		owner = nil
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, info, owner, nil, dacl, nil)
}
