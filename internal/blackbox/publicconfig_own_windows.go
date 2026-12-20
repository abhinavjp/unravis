//go:build windows

package blackbox

import "golang.org/x/sys/windows"

// ownPublicCopy gives the settings copy to the Administrators group right after it is written. A file written by an elevated
// administrator belongs to that person's own account when the policy "Default owner for objects created by members of the
// Administrators group" is "Object creator" (it is on GitHub's Windows runners), and the readers trust only a copy owned by the
// administrators or the system (SWP-1213-1). The handle does not follow a link. The writers (Install, Apply, the service at each
// start) run elevated or as SYSTEM, which hold the right to change the owner through the folder's own entries.
func ownPublicCopy(path string) error {
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	enableOwnerPrivilege()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.READ_CONTROL|windows.WRITE_OWNER,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, admins, nil, nil, nil)
}
