//go:build windows

package blackbox

import (
	"strings"

	"golang.org/x/sys/windows"
)

// onLocalDisk says whether vol ("D:") is a local hard drive: not a mapped network drive, not a subst of another folder (which
// can point at a share), not removable media.
func onLocalDisk(vol string) bool {
	if len(vol) != 2 || vol[1] != ':' {
		return false
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return false
	}
	name, err := windows.UTF16PtrFromString(vol)
	if err != nil {
		return false
	}
	buf := make([]uint16, 1024)
	if _, err := windows.QueryDosDevice(name, &buf[0], uint32(len(buf))); err != nil {
		return false
	}
	return !strings.HasPrefix(windows.UTF16ToString(buf), `\??\`)
}
