//go:build windows

package blackbox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// openDirNoFollow opens dir as a directory without following a link, and with
// read and write sharing but not delete, so the folder cannot be renamed or
// removed while the handle is open. A reparse point (junction, symbolic link,
// mounted volume) or an item that is not a folder is refused.
func openDirNoFollow(dir string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	if fi.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || fi.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		windows.CloseHandle(h)
		return 0, fmt.Errorf("%w: it is a link or not a folder", ErrFolderChanged)
	}
	return h, nil
}

// finalPath is the real path of an open handle, without the \\?\ prefix.
func finalPath(h windows.Handle) (string, error) {
	buf := make([]uint16, 1024)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	if int(n) > len(buf) {
		buf = make([]uint16, n+1)
		if n, err = windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0); err != nil {
			return "", err
		}
	}
	p := windows.UTF16ToString(buf[:n])
	return strings.TrimPrefix(p, `\\?\`), nil
}

// checkedFolderPath judges the real path of an open folder against the path that was checked. A path that could not be read at all is its own
// error (nothing is known about the folder, so it is not said to have changed); ErrFolderChanged is only for a real mismatch.
func checkedFolderPath(got string, gerr error, want string) error {
	if gerr != nil {
		return fmt.Errorf("blackbox: could not verify the folder's path: %w", gerr)
	}
	if !samePath(got, want) {
		return fmt.Errorf("%w: it is not at the place it was checked", ErrFolderChanged)
	}
	return nil
}

// enableOwnerPrivilege turns on the privilege that lets an administrator give a
// folder to the Administrators group. It is best effort: without it the open
// below simply does not ask for the right to change the owner.
func enableOwnerPrivilege() {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return
	}
	defer tok.Close()
	name, _ := windows.UTF16PtrFromString("SeTakeOwnershipPrivilege")
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, name, &luid); err != nil {
		return
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	_ = windows.AdjustTokenPrivileges(tok, false, &tp, uint32(unsafe.Sizeof(tp)), nil, nil)
}

// secureDirHandle is SecureDir. It opens dir once, without following a link,
// checks that it is the folder the caller named and that it belongs to
// Administrators, SYSTEM, TrustedInstaller or the account running this
// program, and applies the owner and the protected permission list through that
// same handle, so a folder swapped for a link between the check and the change
// is never the target (SEC-FIX-05, SEC-FIX-06). setOwner false leaves the owner
// alone (used by tests that run without administrator rights).
func secureDirHandle(dir string, usersRead, setOwner bool) error {
	sd, err := windows.SecurityDescriptorFromString(secureSDDL(usersRead))
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	var admins *windows.SID
	access := uint32(windows.READ_CONTROL | windows.WRITE_DAC)
	if setOwner {
		if admins, err = windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid); err != nil {
			return err
		}
		enableOwnerPrivilege()
	}
	h, err := openDirNoFollow(dir, access|windows.WRITE_OWNER)
	if err != nil && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// The owner needs no extra right to change the list; only a change of
		// owner does, and that is needed only for a folder this program made.
		h, err = openDirNoFollow(dir, access)
		setOwner = false
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)

	got, gerr := finalPath(h)
	if err := checkedFolderPath(got, gerr, dir); err != nil {
		return err
	}
	cur, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := cur.Owner()
	if err != nil {
		return err
	}
	trusted := trustedFolderOwner(owner)
	if !trusted && !ownedByThisAccount(owner) {
		return fmt.Errorf("%w: it belongs to another account", ErrFolderChanged)
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	var newOwner *windows.SID
	if setOwner && !trusted {
		info |= windows.OWNER_SECURITY_INFORMATION
		newOwner = admins
	} else if !trusted {
		// A folder of this account that cannot be handed to Administrators
		// stays its account's: refuse rather than leave it open to a handle.
		if admins != nil {
			return fmt.Errorf("%w: it could not be given to the Administrators group", ErrFolderChanged)
		}
	}
	err = windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, info, newOwner, nil, dacl, nil)
	runtime.KeepAlive(sd)
	return err
}

// ownedByThisAccount says whether sid is the account this program runs as.
func ownedByThisAccount(sid *windows.SID) bool {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	return err == nil && sid != nil && sid.Equals(u.User.Sid)
}

// CreateSecureDir makes dir (one level; the parent must exist) with its owner and
// protected permission list set in the create call itself, so there is no moment
// when the new folder has inherited rights an ordinary user could use
// (SEC-FIX-06). It fails when the name already exists.
func (OSEnv) CreateSecureDir(dir string, usersRead bool) error {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var last error
	for _, text := range []string{"O:BA" + secureSDDL(usersRead), secureSDDL(usersRead)} {
		sd, err := windows.SecurityDescriptorFromString(text)
		if err != nil {
			return err
		}
		sa := windows.SecurityAttributes{SecurityDescriptor: sd}
		sa.Length = uint32(unsafe.Sizeof(sa))
		err = windows.CreateDirectory(p, &sa)
		runtime.KeepAlive(sd)
		if err == nil {
			return nil
		}
		last = err
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return err
		}
		// Otherwise try again without the owner: the owner is then set through
		// the folder's handle by SecureDir.
	}
	return last
}

// extendDirAccess holds the checked folder open while preserving its existing descriptor.
func extendDirAccess(path, sddl, serviceSID string) ([]SetupWarning, error) {
	h, err := openDirNoFollow(path, windows.READ_CONTROL)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	got, gerr := finalPath(h)
	if err := checkedFolderPath(got, gerr, path); err != nil {
		return nil, err
	}
	return extendObjectAccess(h, path, sddl, serviceSID, true)
}

// additiveOwnerCheck is the owner rule of the additive path. It is a variable only so a
// test can run that path on a folder the test account owns; production is additiveOwnerProblem.
var additiveOwnerCheck = additiveOwnerProblem

func extendObjectAccess(h windows.Handle, path, sddl, serviceSID string, directory bool) ([]SetupWarning, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	existing, err := describeSD(sd, path)
	if err != nil {
		return nil, err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return nil, err
	}
	var ownerSID string
	if owner != nil {
		ownerSID = owner.String()
	}
	// Refuse before anything is written: an object owned by an ordinary account
	// is theirs to re-open, and adding entries to it would bless it.
	if err := additiveOwnerCheck(path, ownerSID, windowsAccount); err != nil {
		return nil, err
	}
	warnings := preservedPermissionWarnings(path, ownerSID, listACEs(existing), serviceSID, windowsAccount)
	if !existing.present {
		// A NULL list already grants every right. Adding an explicit DACL would take rights away.
		return append(warnings, SetupWarning{Code: "permissions-left-as-is", Text: everyoneCanChangeText, Path: path, Account: "Everyone", Kind: "warning"}), nil
	}
	desiredSD, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return warnings, err
	}
	desired, err := describeSD(desiredSD, path)
	if err != nil {
		return warnings, err
	}
	var added [][]byte
	for _, entry := range desired.entries {
		if aceGrantNeeded(listACEs(existing), entry.ace) {
			added = append(added, entry.raw)
		}
	}
	if len(added) == 0 {
		return warnings, nil
	}
	var write windows.Handle
	if directory {
		write, err = openDirNoFollow(path, windows.WRITE_DAC)
	} else {
		write, err = openACLFile(path, windows.WRITE_DAC)
	}
	if err != nil {
		return warnings, err
	}
	defer windows.CloseHandle(write)
	var checked, writable windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &checked); err != nil {
		return warnings, err
	}
	if err := windows.GetFileInformationByHandle(write, &writable); err != nil {
		return warnings, err
	}
	if checked.VolumeSerialNumber != writable.VolumeSerialNumber || checked.FileIndexHigh != writable.FileIndexHigh || checked.FileIndexLow != writable.FileIndexLow {
		return warnings, ErrFolderChanged
	}
	entries := make([][]byte, 0, len(existing.entries)+len(added))
	for _, entry := range existing.entries {
		entries = append(entries, entry.raw)
	}
	// Place explicit grants before the inherited entries, preserving their relative order.
	firstInherited := len(entries)
	for i, entry := range existing.entries {
		if entry.ace.Flags&windows.INHERITED_ACE != 0 {
			firstInherited = i
			break
		}
	}
	entries = append(append(append([][]byte(nil), entries[:firstInherited]...), added...), entries[firstInherited:]...)
	raw, err := buildDACL(existing.header, entries)
	if err != nil {
		return warnings, err
	}
	err = windows.SetSecurityInfo(write, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, (*windows.ACL)(unsafe.Pointer(&raw[0])), nil)
	runtime.KeepAlive(raw)
	return warnings, err
}

// aclFileHandleProblem decides what a handle opened by openACLFile means. A failed query is reported as itself (wrapped), never as a
// changed folder; ErrFolderChanged is only for an object that turned out to be a reparse point or a directory.
func aclFileHandleProblem(path string, queryErr error, attrs uint32) error {
	if queryErr != nil {
		return fmt.Errorf("blackbox: could not read the details of %s: %w", path, queryErr)
	}
	if attrs&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return ErrFolderChanged
	}
	return nil
}

func openACLFile(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(h, &info)
	if perr := aclFileHandleProblem(path, err, info.FileAttributes); perr != nil {
		windows.CloseHandle(h)
		return 0, perr
	}
	// A file with another name (a hard link) is refused before anything is read or written.
	if lerr := additiveLinkProblem(path, info.NumberOfLinks); lerr != nil {
		windows.CloseHandle(h)
		return 0, lerr
	}
	return h, nil
}

func buildDACL(header []byte, entries [][]byte) ([]byte, error) {
	size := len(header)
	for _, entry := range entries {
		size += len(entry)
	}
	if size > 0xffff {
		return nil, errors.New("blackbox: the access list is too large to extend")
	}
	raw := make([]byte, 0, size)
	raw = append(raw, header...)
	for _, entry := range entries {
		raw = append(raw, entry...)
	}
	binary.LittleEndian.PutUint16(raw[2:4], uint16(size))
	binary.LittleEndian.PutUint16(raw[4:6], uint16(len(entries)))
	return raw, nil
}
