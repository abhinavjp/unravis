//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

var errSQLCrashUnsafe = errors.New("blackbox: unsafe SQL crash storage")

// sqlCrashOwner reads the owner of an open handle. It is a test seam in the same
// shape as ownerSID and setNamedSecurityInfo in sqlservice_windows.go: it only
// FEEDS trustedSQLFolderOwner, which stays the one rule and is never replaced,
// so a test can prove the rest of the guard (reparse chain, hard link, unexpected
// child, the permission list) on a folder this account owns.
var sqlCrashOwner = func(h windows.Handle) (string, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return "", err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return "", err
	}
	if owner == nil {
		return "", nil
	}
	return owner.String(), nil
}

// openSQLCrashObject holds the verified object against rename/delete during
// inspection and ACL mutation. Hardlinks are rejected by openACLFile before any
// write. Owners are ONLY SYSTEM, Administrators or the pinned SQL service SID.
func openSQLCrashObject(path string, dir bool, sid string, access uint32) (windows.Handle, error) {
	var h windows.Handle
	var err error
	if dir {
		h, err = openDirNoFollow(path, access)
	} else {
		h, err = openACLFile(path, access)
	}
	if err != nil {
		return 0, err
	}
	fail := func(err error) (windows.Handle, error) { _ = windows.CloseHandle(h); return 0, err }
	got, err := finalPath(h)
	if err := checkedFolderPath(got, err, path); err != nil {
		return fail(err)
	}
	owner, err := sqlCrashOwner(h)
	if err != nil {
		return fail(err)
	}
	if !trustedSQLFolderOwner(owner, sid) {
		return fail(errSQLCrashUnsafe)
	}
	return h, nil
}

func applySQLCrashDACL(h windows.Handle, sid string, dir bool) error {
	flags := ""
	if dir {
		flags = "OICI"
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;" + flags + ";FA;;;SY)(A;" + flags + ";FA;;;BA)(A;" + flags + ";FA;;;" + sid + ")")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// verifySQLCrashFolder is the narrow exception for installer child adoption.
// It verifies EVERY child before the installer mutates the SQL folder at all.
func verifySQLCrashFolder(dir, sid string) ([]string, error) {
	h, err := openSQLCrashObject(dir, true, sid, windows.READ_CONTROL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var children []string
	for _, e := range entries {
		if !knownSQLCrashFile(e.Name()) || e.IsDir() {
			return nil, errSQLCrashUnsafe
		}
		path := filepath.Join(dir, e.Name())
		child, err := openSQLCrashObject(path, false, sid, windows.READ_CONTROL)
		if err != nil {
			return nil, err
		}
		_ = windows.CloseHandle(child)
		children = append(children, path)
	}
	return children, nil
}

// SecureSQLCrashDir runs after CheckFolderAccess. The SQL parent already has
// its strict DACL/owner proof; hold the whole reparse-free chain while verifying
// and securing the child. Never adopt an ordinary user-owned crash directory.
//
// The chain above the crash folder is held with FILE_READ_ATTRIBUTES only. Those
// handles exist to refuse a reparse point and to pin each folder against rename
// (openDirNoFollow shares read and write but never delete), and that needs no
// more right than reading attributes. GrantSQLLaunchAccess gives the service SID
// read/execute on the program, read on the settings file and traverse on the
// folders it passes through - SeChangeNotifyPrivilege covers traverse, not
// READ_CONTROL - so asking for READ_CONTROL on an ancestor the service only
// passes through would switch the whole feature off on a correctly installed
// host. The crash folder itself is still opened with READ_CONTROL (its owner is
// read) and with READ_CONTROL|WRITE_DAC where its permission list is written.
func SecureSQLCrashDir(dir string) error {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || !strings.EqualFold(filepath.Base(dir), CrashDirName) || !strings.EqualFold(filepath.Base(filepath.Dir(dir)), SQLDataSubdir) {
		return errSQLCrashUnsafe
	}
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		return err
	}
	var held []windows.Handle
	defer func() {
		for _, h := range held {
			_ = windows.CloseHandle(h)
		}
	}()
	for p := filepath.Dir(dir); ; p = filepath.Dir(p) {
		h, err := openDirNoFollow(p, windows.FILE_READ_ATTRIBUTES)
		if err != nil {
			return err
		}
		held = append(held, h)
		if filepath.Dir(p) == p {
			break
		}
	}
	files, err := verifySQLCrashFolder(dir, sid)
	if err != nil {
		return err
	}
	h, err := openSQLCrashObject(dir, true, sid, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if err := applySQLCrashDACL(h, sid, true); err != nil {
		return err
	}
	for _, file := range files {
		if err := SecureSQLCrashFile(file); err != nil {
			return err
		}
	}
	return nil
}

// SecureSQLCrashFile protects both raw and sanitized files before crashlog
// writes any text. The folder's protected inherited ACL protects creation too.
func SecureSQLCrashFile(path string) error {
	if !knownSQLCrashFile(filepath.Base(path)) || !strings.EqualFold(filepath.Base(filepath.Dir(path)), CrashDirName) {
		return errSQLCrashUnsafe
	}
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		return err
	}
	h, err := openSQLCrashObject(path, false, sid, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return applySQLCrashDACL(h, sid, false)
}
