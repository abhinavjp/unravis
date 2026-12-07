//go:build windows

package auditlog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func unsafeDir(reason string) error { return &UnsafeDirError{Reason: reason} }

// cleanAbs makes dir absolute and clean.
func cleanAbs(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// attributes reads the attributes of the path itself (a reparse point at the end is not followed).
func attributes(path string) (uint32, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.GetFileAttributes(p)
}

func isNotFound(err error) bool {
	return errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) || errors.Is(err, os.ErrNotExist)
}

// walkNoReparse checks every element of the path from the volume root down to path: each one that exists must be a folder and must not
// be a reparse point (a junction, a symbolic link, a mount point). Elements that do not exist yet end the walk without an error.
func walkNoReparse(path string) error {
	vol := filepath.VolumeName(path)
	cur := vol + string(filepath.Separator)
	rest := strings.TrimPrefix(path[len(vol):], string(filepath.Separator))
	for _, part := range strings.Split(rest, string(filepath.Separator)) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		attrs, err := attributes(cur)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return unsafeDir("a link or junction is in the path")
		}
		if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return unsafeDir("a part of the path is not a folder")
		}
	}
	return nil
}

// folderSDDL is the DACL of a new folder: protected (nothing inherited from the parent), full control for SYSTEM, Administrators and the
// creating user, inherited by files and subfolders. Nobody else. No owner is named: the owner stays the creator.
func folderSDDL(me *windows.SID) string {
	s := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if !me.IsWellKnown(windows.WinLocalSystemSid) {
		s += "(A;OICI;FA;;;" + me.String() + ")"
	}
	return s
}

// currentUser is a variable so that a test can stand in for an account whose SID SDDL shortens (see sddlTrustee).
var currentUser = func() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

// sddlTrustee is how the system writes sid in SDDL text. Windows shortens some accounts: the machine's own Administrator (RID 500, the
// account GitHub's runners and many admin shells run as) is "LA" and Guest is "LG", so the DACL read back from a folder this user just made
// names the user as "LA", never as the long S-1-5-21-... form it was created with. The folder check must know both spellings.
func sddlTrustee(sid *windows.SID) string {
	long := sid.String()
	sd, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;" + long + ")")
	if err != nil {
		return long
	}
	text := sd.String()
	end := strings.LastIndex(text, ")")
	start := strings.LastIndex(text, ";")
	if end < 0 || start < 0 || start+1 >= end {
		return long
	}
	return text[start+1 : end]
}

// createFolder makes the folder AND gives it its DACL in one CreateDirectory call, so there is no moment with a default ACL.
func createFolder(dir string, me *windows.SID) error {
	sd, err := windows.SecurityDescriptorFromString(folderSDDL(me))
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	return windows.CreateDirectory(p, sa)
}

// ownerAllowed: the owner of the folder is SYSTEM, Administrators or the user of this process. Anyone else who owns a folder can give
// themselves rights on it again whatever its DACL says.
func ownerAllowed(owner, me *windows.SID) bool {
	return owner != nil && (owner.Equals(me) || owner.IsWellKnown(windows.WinLocalSystemSid) || owner.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

// readOwner and readDACL are variables so that a test can stand in for a folder that belongs to another account.
var (
	readOwner = func(dir string) (*windows.SID, error) {
		sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			return nil, err
		}
		owner, _, err := sd.Owner()
		return owner, err
	}
	readDACL = func(dir string) (string, error) {
		sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			return "", err
		}
		return sd.String(), nil
	}
)

// verifyFolder checks a folder that already exists WITHOUT changing it: it is a folder and not a link, its owner is SYSTEM,
// Administrators or this user, and its DACL gives no other account a right to write, delete or append.
func verifyFolder(dir string, attrs uint32, me *windows.SID) error {
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return unsafeDir("a link or junction is in the path")
	}
	if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return unsafeDir("the path is not a folder")
	}
	owner, err := readOwner(dir)
	if err != nil {
		return err
	}
	if !ownerAllowed(owner, me) {
		return unsafeDir("the folder belongs to another account")
	}
	sddl, err := readDACL(dir)
	if err != nil {
		return err
	}
	if len(untrustedWriters(sddl, me.String(), sddlTrustee(me))) > 0 {
		return unsafeDir("another account can write to the folder")
	}
	return nil
}

// ensureDir makes the folder when it is missing and refuses it when it is not safe. It never changes the ACL of a folder that exists.
func ensureDir(dir string) error {
	dir, err := cleanAbs(dir)
	if err != nil {
		return err
	}
	me, err := currentUser()
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err := walkNoReparse(parent); err != nil { // before MkdirAll, which would follow a link and make folders in its target
		return err
	}
	if err := os.MkdirAll(parent, 0o700); err != nil { //nolint:gosec // G703: operator-chosen audit log folder; reparse points are rejected by walkNoReparse before and after
		return err
	}
	if err := walkNoReparse(parent); err != nil {
		return err
	}
	attrs, err := attributes(dir)
	if err != nil {
		if !isNotFound(err) {
			return err
		}
		if err := createFolder(dir, me); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return err
		}
		// Look at what is there now, whoever made it: a folder made by someone else a moment ago gets the same checks.
		if attrs, err = attributes(dir); err != nil {
			return err
		}
	}
	return verifyFolder(dir, attrs, me)
}

// checkDir is ensureDir without the creating: a missing folder is an error that matches os.ErrNotExist.
func checkDir(dir string) error {
	dir, err := cleanAbs(dir)
	if err != nil {
		return err
	}
	me, err := currentUser()
	if err != nil {
		return err
	}
	if err := walkNoReparse(dir); err != nil {
		return err
	}
	attrs, err := attributes(dir)
	if err != nil {
		if isNotFound(err) {
			return os.ErrNotExist
		}
		return err
	}
	return verifyFolder(dir, attrs, me)
}
