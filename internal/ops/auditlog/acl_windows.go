//go:build windows

package auditlog

import (
	"errors"

	"golang.org/x/sys/windows"
)

// secureDir gives the folder a protected DACL (no inheritance from the parent) with full control, inherited by the files inside, for
// SYSTEM, Administrators and the user of this process, and nobody else. The SDDL is built at run time from the process token. It then
// checks the owner: a folder that someone else made first (an owner who is not this user, SYSTEM or Administrators) could be given
// back its old rights by that owner, so it is refused.
func secureDir(dir string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	me := user.User.Sid
	sddl := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if !me.IsWellKnown(windows.WinLocalSystemSid) && !me.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		sddl += "(A;OICI;FA;;;" + me.String() + ")"
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	if err != nil {
		return err
	}
	got, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := got.Owner()
	if err != nil {
		return err
	}
	if owner == nil || !(owner.Equals(me) || owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid)) {
		return errors.New("the ops audit folder belongs to another account")
	}
	return nil
}
