//go:build windows

package blackbox

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"api-audit-explorer/internal/bbsql"

	"golang.org/x/sys/windows"
)

// The pure launch plan (sqlLaunchGrants) names the rights as literals so it can
// be decided and tested off Windows. These compile-time checks refuse the build
// the moment a literal stops matching the Windows constant it stands for, in
// either direction: a silent drift would hand the service rights nobody decided,
// or take away ones it needs.
var (
	_ [int(windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE) - int(maskSQLProgram)]struct{}
	_ [int(maskSQLProgram) - int(windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE)]struct{}
	_ [int(windows.FILE_GENERIC_READ) - int(maskSQLSettings)]struct{}
	_ [int(maskSQLSettings) - int(windows.FILE_GENERIC_READ)]struct{}
	_ [int(windows.FILE_TRAVERSE|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE) - int(maskSQLTraverse)]struct{}
	_ [int(maskSQLTraverse) - int(windows.FILE_TRAVERSE|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE)]struct{}
	_ [int(windows.ACCESS_ALLOWED_ACE_TYPE) - int(aceTypeAllow)]struct{}
	_ [int(aceTypeAllow) - int(windows.ACCESS_ALLOWED_ACE_TYPE)]struct{}
)

// SecureSQLDir locks the SQL data folder to the SQL service SID, SYSTEM and
// Administrators: a protected DACL and Administrators as owner, written in one
// descriptor, after the ancestors and the existing children are proved to belong
// to a trusted owner (W7-03, R1-s1). It is never additive: the SQL data folder is a
// folder the PRODUCT owns, so it keeps its original lock. It never adds access.
// Only a NETWORK SERVICE or LOCAL SERVICE owner above the data folder does not
// refuse (the warning is dropped here; SecureSQLDirWithWarnings returns it);
// TrustedInstaller is accepted; any other owner above still refuses (a folder an
// ordinary account owns could be swapped under the privileged write).
func (OSEnv) SecureSQLDir(dir, sid string) error { return secureSQLDir(dir, sid) }

// SecureSQLDirWithWarnings applies the same lock and also returns the warnings
// found on the way: one for each folder above the data folder owned by NETWORK
// SERVICE or LOCAL SERVICE (setup warns and changes nothing there). A
// TrustedInstaller owner above is accepted silently; any other owner above still
// refuses (a folder an ordinary account owns could be swapped under the
// privileged write). created is only
// reported by the caller; the lock is identical for a folder this install made and
// for one it adopts.
func (OSEnv) SecureSQLDirWithWarnings(dir, sid string, created bool) ([]SetupWarning, error) {
	_ = created
	return secureSQLDirWithWarnings(dir, sid)
}

// GrantSQLLaunchAccess gives the SQL service SID the least-privilege rights it
// needs to start (W7-01): read/execute on the installed program, read on the
// settings file, and traverse on the folders that hold them. It only APPENDS
// allow ACEs to the existing DACLs: write, owner and DACL-change rights stay
// with SYSTEM and Administrators, the ACEs are not inheritable, and nothing is
// granted to ordinary users. The service never runs as SYSTEM.
//
// SEC-6: an entry an object already holds exactly is not added again, so a
// re-install leaves one entry per object instead of another copy, and the grant
// stops at the two folders that hold the files — a service account holds bypass
// traverse checking, so the folders it only passes through need nothing.
// RevokeSQLLaunchGrants takes the same entries back on remove-sql.
func (OSEnv) GrantSQLLaunchAccess(exePath, configPath, sid string) error {
	return grantSQLLaunchAccess(exePath, configPath, sid)
}

// VerifyAdminOnlyFile verifies the private SQL install record.
func (OSEnv) VerifyAdminOnlyFile(path string) error { return verifyAdminOnlyFile(path) }

// VerifyAdminOnlyFileWithWarnings is VerifyAdminOnlyFile plus the warnings about the folders above the record.
func (OSEnv) VerifyAdminOnlyFileWithWarnings(path string) ([]SetupWarning, error) {
	return verifyAdminOnlyFileWarnings(path)
}

func (OSEnv) VerifySQLSettings(path string) ([]SetupWarning, error) { return inspectSQLSettings(path) }

func (OSEnv) VerifySettingsFileForStart(path string) error { return verifySettingsFileOnly(path) }

func (OSEnv) ReadVerifiedSettings(path string) ([]byte, error) { return readVerifiedSettings(path) }

func (OSEnv) ReadVerifiedSettingsWithWarnings(path string, warn func(SetupWarning)) ([]byte, error) {
	return readVerifiedSettings(path, warn)
}

// LockSQLInstallMarker locks the SQL install record to SYSTEM and
// Administrators only (SEC-3): a protected DACL with full control for SY/BA
// and nothing for anyone else — not even the SQL service SID, which never
// reads the record. The record is OWNED by BUILTIN\Administrators because the
// installer says so in the same single descriptor write as the DACL (R1-s2),
// never because the account that created it happens to be an administrator:
// the owner holds implicit WRITE_DAC, so an owner of the installer's choosing
// could re-open the record this proof is anchored to. verifyAdminOnlyFile
// proves both halves. No inheritance: the record's lock is its own.
func (OSEnv) LockSQLInstallMarker(path string) error { return lockSQLInstallMarker(path) }

// LockSQLSettingsFile locks the settings file the SQL service binds (the product's
// own installed file) to administrators: Administrators as owner and a protected
// DACL for SYSTEM and Administrators, in one write. It touches the FILE only, never
// the folders above it: those are the user's, and install-sql warns about them.
func (OSEnv) LockSQLSettingsFile(path string) error { return lockSQLSettingsFile(path) }

// lockSQLSettingsFile refuses a path that is not a plain local absolute file with a
// link-free chain (nothing is written then), and otherwise applies lockAdminOnlyFile
// to that one file.
func lockSQLSettingsFile(path string) error {
	if err := settingsPathProblem(path); err != nil {
		return err
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("blackbox: the settings file path must be absolute")
	}
	if err := localDriveProblem(clean[:2]); err != nil {
		return err
	}
	if err := refuseSettingsFileChain(clean); err != nil {
		return err
	}
	// A file with a second name (a hard link) is refused before any ACL write: the write would change what the other name reaches.
	h, err := openSettingsFileNoFollow(clean)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return lockAdminOnlyFile(clean)
}

// lockSQLInstallMarker applies the admin-only owner and protected DACL to the
// record in one write.
func lockSQLInstallMarker(path string) error { return lockAdminOnlyFile(path) }

// lockAdminOnlyFile is the one descriptor every object the installer claims for
// administrators gets: a protected DACL that leaves change rights with SYSTEM
// and Administrators alone, and BUILTIN\Administrators as the owner, both in a
// single write so there is no moment when the file is locked but still owned by
// whoever created it.
func lockAdminOnlyFile(path string) error {
	sd, err := windows.SecurityDescriptorFromString("D:PAI(A;;FA;;;SY)(A;;FA;;;BA)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	owner, err := windows.StringToSid(bbsql.FolderOwnerSID())
	if err != nil {
		return err
	}
	return writeOwnerAndProtectedDACL(path, owner, dacl)
}

// winFileProbe reports whether path is a reparse point or a directory using
// Win32 GetFileAttributes, which does not follow symbolic links or junctions.
func winFileProbe(path string) (reparse, isDir bool, err error) {
	attrs, err := fileAttributes(path)
	if err != nil {
		return false, false, err
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0, nil
}

// refuseSettingsFileChain is the path half of the settings-file proof: the path
// is absolute, the whole ancestor chain is real directories with no reparse
// point (a junction could redirect the privileged service at another file), and
// the file itself is a regular file, not a link or a directory. It writes
// nothing, so the lock runs it before its descriptor write.
func refuseSettingsFileChain(path string) error {
	path = filepath.Clean(path)
	if err := checkNoReparseChain(path, winFileProbe); err != nil {
		switch {
		case errors.Is(err, errReparseInChain):
			return fmt.Errorf("blackbox: refusing a reparse point in the settings file chain")
		case errors.Is(err, errReparseTarget):
			return fmt.Errorf("blackbox: refusing a reparse point as the settings file")
		case errors.Is(err, errAncestorNotDir):
			return fmt.Errorf("blackbox: the settings file chain contains a non-directory")
		default:
			if !filepath.IsAbs(path) {
				return fmt.Errorf("blackbox: the settings file path must be absolute")
			}
			return err
		}
	}
	attrs, err := fileAttributes(path)
	if err != nil {
		return err
	}
	if attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fmt.Errorf("blackbox: the settings file is a directory")
	}
	return nil
}

// verifyAdminOnlyFile is the real Windows proof behind OSEnv.VerifyAdminOnlyFile.
func verifyAdminOnlyFile(path string) error {
	_, err := verifyAdminOnlyFileWarnings(path)
	return err
}

// verifyAdminOnlyFileWarnings proves the FILE itself exactly as before: a trusted
// owner (SYSTEM or Administrators) and a DACL nobody else can change. The folders
// above it are the user's own: an extra owner or an extra change entry on one of
// them is a warning (inspectSettingsPermissions per ancestor), never a refusal. A
// link or an alias anywhere on the path is still refused, because the proof is
// only about the file the service will really open (BL-140).
func verifyAdminOnlyFileWarnings(path string) ([]SetupWarning, error) {
	// The final path is resolved ONCE and every check below reads that same path, so a link, a short 8.3 name or a case alias cannot make
	// the file and the folders above it be judged under different names (BL-140).
	resolved, err := resolveSettingsPath(path)
	if err != nil {
		return nil, err
	}
	if err := verifySettingsFileResolved(resolved); err != nil {
		return nil, err
	}
	return ancestorWarnings(resolved), nil
}

// resolveSettingsPath refuses a network or device path, then returns the file's final path (links, short names and case resolved). A path
// that is not already in that final form is refused: the proof is only about the file the service will really open.
func resolveSettingsPath(path string) (string, error) {
	if err := settingsPathProblem(path); err != nil {
		return "", err
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("blackbox: the settings file path must be absolute")
	}
	// A mapped network drive and a subst alias both look like a local drive letter, and a subst drive hides a writable parent (the chain
	// would stop at the alias's target). Only a letter that is a local disk volume is proven.
	if err := localDriveProblem(clean[:2]); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", err
	}
	resolved = strings.TrimPrefix(resolved, `\\?\`)
	if err := settingsPathProblem(resolved); err != nil {
		return "", err
	}
	if !strings.EqualFold(filepath.Clean(resolved), clean) {
		return "", fmt.Errorf("blackbox: the settings file path goes through a link or an alias; give its real path")
	}
	return filepath.Clean(resolved), nil
}

// verifySettingsFileOnly checks the path, then the file itself: a trusted owner and a list nobody else can change.
func verifySettingsFileOnly(path string) error {
	// No EvalSymlinks here: it lists folders on the way, and the service holds only traverse on the program folder. The path string the
	// service will open is the one judged, and refuseSettingsFileChain refuses a link or reparse point anywhere on it.
	if err := settingsPathProblem(path); err != nil {
		return err
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("blackbox: the settings file path must be absolute")
	}
	if err := localDriveProblem(clean[:2]); err != nil {
		return err
	}
	// The file is the product's own and a SYSTEM service trusts it: owner and list are proved strictly (the chain check is inside).
	return verifySettingsFileResolved(clean)
}

// settingsFileHandleProblem is the decision on what the settings file turned out to be once opened: a failed query is its own error, a
// folder or a link is refused, and so is a file with more than one name.
func settingsFileHandleProblem(path string, queryErr error, attrs, links uint32) error {
	switch {
	case queryErr != nil:
		return fmt.Errorf("blackbox: could not read the details of the settings file: %w", queryErr)
	case attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
		return fmt.Errorf("blackbox: the settings file is a folder; nothing was changed")
	case attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0:
		return fmt.Errorf("blackbox: the settings file is a link; nothing was changed")
	case links != 1:
		return fmt.Errorf("blackbox: the settings file has more than one name (%d names), so what the service reads could be changed through another name; nothing was changed", links)
	}
	return nil
}

// openSettingsFileNoFollow opens the file for its attributes only, without following a link and without sharing delete, and refuses what
// settingsFileHandleProblem refuses. The caller closes the handle.
func openSettingsFileNoFollow(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	qerr := windows.GetFileInformationByHandle(h, &info)
	if perr := settingsFileHandleProblem(path, qerr, info.FileAttributes, info.NumberOfLinks); perr != nil {
		windows.CloseHandle(h)
		return 0, perr
	}
	return h, nil
}

// verifySettingsFileResolved is verifySettingsFileOnly for a path already resolved by resolveSettingsPath.
func verifySettingsFileResolved(path string) error {
	path = filepath.Clean(path)
	if err := refuseSettingsFileChain(path); err != nil {
		return err
	}
	// The file is opened once without following a link and held while it is judged: a second name (hard link) or a reparse point is refused.
	h, err := openSettingsFileNoFollow(path)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	// The owner holds implicit WRITE_DAC no matter what the DACL says, so an
	// ordinary owner could re-grant themselves write at any time: refuse. Since
	// R1-s2 the installer OWNS this file as Administrators in the same write that
	// locked it (lockSQLInstallMarker), so the account that happened to create it
	// is no longer accepted here; the folder chain in secureSQLDir still uses
	// trustedOwner, which does, because the installer cannot re-own folders that
	// belong to the operator. The split is written down on trustedFileOwner.
	owner, err := ownerSID(path)
	if err != nil {
		return err
	}
	if !trustedFileOwner(owner) {
		return fmt.Errorf("blackbox: the settings file has an untrusted owner")
	}
	present, aces, err := describeAdminDACL(path)
	if err != nil {
		return err
	}
	return adminOnlyDACL(present, aces)
}

// inspectSQLSettings is the proof the settings file gets at install, enable, the launch grant and the confirm of a saved login: the FILE is
// proved exactly as before (a trusted owner, and nobody else able to change it; a file that fails is refused), while the folders above
// it are the user's own and only produce warnings. Nothing is changed.
func inspectSQLSettings(path string) ([]SetupWarning, error) {
	return verifyAdminOnlyFileWarnings(path)
}

// ancestorWarnings reports, as warnings only, who besides SYSTEM, Administrators
// and TrustedInstaller owns or can change a folder above path, up to the drive
// root. A folder whose list cannot be read is reported as unverified, not refused.
func ancestorWarnings(path string) []SetupWarning {
	var warnings []SetupWarning
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		found, err := inspectSettingsPermissions(p, true)
		if err != nil {
			found = []SetupWarning{ancestorProblemWarning(p, err)}
		}
		warnings = append(warnings, found...)
		if filepath.Dir(p) == p {
			return warnings
		}
	}
}

func inspectSettingsPermissions(path string, folder bool) ([]SetupWarning, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return nil, err
	}
	return settingsDescriptorWarnings(path, sd, folder)
}

func settingsDescriptorWarnings(path string, sd *windows.SECURITY_DESCRIPTOR, folder bool) ([]SetupWarning, error) {
	owner, _, err := sd.Owner()
	if err != nil {
		return nil, err
	}
	var ownerSID string
	if owner != nil {
		ownerSID = owner.String()
	}
	list, err := describeSD(sd, "the SQL settings object")
	if err != nil {
		return nil, err
	}
	findings, err := settingsPermissionFindings(path, ownerSID, list.present, listACEs(list), folder)
	if err != nil {
		return nil, err
	}
	return settingsWarnings(findings, windowsAccount), nil
}

func listACEs(list describedDACL) []fileACE {
	aces := make([]fileACE, 0, len(list.entries))
	for _, entry := range list.entries {
		aces = append(aces, entry.ace)
	}
	return aces
}

// describeAdminDACL reads the file's DACL and describes every ACE for the pure
// rule. A missing (NULL) DACL is reported as not present (the rule refuses it).
// A malformed or truncated entry is an error, never a skipped entry.
func describeAdminDACL(path string) (bool, []fileACE, error) {
	return describeFileDACL(path, "the settings file")
}

// describeFileDACL describes an object's access list for a pure rule, with the
// same fail-closed reads as the settings-file proof: an unreadable, absent or
// malformed ACL is an error, never a shorter list.
func describeFileDACL(path, what string) (bool, []fileACE, error) {
	list, err := describeACEs(path, what)
	if err != nil {
		return false, nil, err
	}
	aces := make([]fileACE, 0, len(list.entries))
	for _, e := range list.entries {
		aces = append(aces, e.ace)
	}
	return list.present, aces, nil
}

// describedDACL is one object's access list in every form the ACL writers need:
// the entries as the pure rules judge them, their raw bytes (so a rebuilt list
// carries the entries this code was never asked to touch, unchanged) and the
// header bytes (so a rebuilt list keeps the revision the original declared).
type describedDACL struct {
	present bool
	header  []byte
	entries []describedACE
}

// describedACE is one access entry: its description and its exact bytes.
type describedACE struct {
	ace fileACE
	raw []byte
}

// describeACEs reads path's DACL and describes every entry. Every read failure
// is returned: an entry that cannot be parsed is never dropped, and a list that
// cannot be read is never treated as an empty one (SEC-1, SEC-6). what names the
// object in an error message.
func describeACEs(path, what string) (describedDACL, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return describedDACL{}, err
	}
	return describeSD(sd, what)
}

// describeSD describes the access list of a security descriptor that was already read (by name, as describeACEs does, or from an open
// handle, as the settings reader does). The same fail-closed rules apply whichever way the descriptor was read.
func describeSD(sd *windows.SECURITY_DESCRIPTOR, what string) (describedDACL, error) {
	defer runtime.KeepAlive(sd)
	// The second value of SECURITY_DESCRIPTOR.DACL() is "defaulted" (the list came from a default source), NOT "present". A missing or NULL
	// list comes back as a nil ACL, so that is the only test for "no list". Reading the second value as "present" made every real list look
	// absent (found on a Windows PC, BL-140).
	dacl, _, err := sd.DACL()
	if err != nil {
		return describedDACL{}, err
	}
	if dacl == nil {
		return describedDACL{}, nil
	}
	// The ACL header is 8 bytes: revision, a spare byte, the total size, the
	// entry count and a final spare word. x/sys keeps all but the count
	// unexported, so the header is taken straight from the bytes.
	hdr := make([]byte, 8)
	copy(hdr, unsafe.Slice((*byte)(unsafe.Pointer(dacl)), 8))
	list := describedDACL{present: true, header: hdr, entries: make([]describedACE, 0, int(dacl.AceCount))}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return describedDACL{}, err
		}
		size := int(ace.Header.AceSize)
		if size < 8 {
			return describedDACL{}, fmt.Errorf("blackbox: a truncated access entry on %s", what)
		}
		// Copy so the SID is aligned and owned; String() returns "" for an
		// invalid SID, which the rules treat as an untrusted trustee.
		raw := make([]byte, size)
		copy(raw, unsafe.Slice((*byte)(unsafe.Pointer(ace)), size))
		a, err := describeACEBytes(raw, what)
		if err != nil {
			return describedDACL{}, err
		}
		list.entries = append(list.entries, describedACE{ace: a, raw: raw})
		runtime.KeepAlive(ace)
	}
	return list, nil
}

// describeACEBytes describes one access entry from its bytes. The trustee SID
// starts at offset 8 for plain and callback ACEs; an object ACE carries a flags
// word and up to two GUIDs before the SID.
func describeACEBytes(raw []byte, what string) (fileACE, error) {
	a := fileACE{Type: raw[0], Flags: raw[1], Mask: binary.LittleEndian.Uint32(raw[4:8])}
	sidOff := 8
	switch a.Type {
	case 0x5, 0x6, 0x7, 0x8, 0xB, 0xC, 0xF, 0x10:
		if len(raw) < 12 {
			return a, fmt.Errorf("blackbox: a truncated object access entry on %s", what)
		}
		objFlags := binary.LittleEndian.Uint32(raw[8:12])
		sidOff = 12
		if objFlags&0x1 != 0 { // ACE_OBJECT_TYPE_PRESENT
			sidOff += 16
		}
		if objFlags&0x2 != 0 { // ACE_INHERITED_OBJECT_TYPE_PRESENT
			sidOff += 16
		}
	}
	if sidOff+8 > len(raw) {
		return a, fmt.Errorf("blackbox: a truncated access entry on %s", what)
	}
	sidLen := 8 + 4*int(raw[sidOff+1]) // revision + count + authority + sub-authorities
	if sidOff+sidLen > len(raw) {
		return a, fmt.Errorf("blackbox: a malformed trustee on %s", what)
	}
	a.Trustee = (*windows.SID)(unsafe.Pointer(&raw[sidOff])).String()
	return a, nil
}

// secureSQLDir applies sqlSDDL(sid) to dir as a protected DACL after the
// adoption checks, and re-secures every existing child file the same way. Only a
// NETWORK SERVICE or LOCAL SERVICE owner of a folder above dir is not a refusal
// (its warning is dropped here); TrustedInstaller is accepted; any other owner
// above still refuses (a folder an ordinary account owns could be swapped under
// the privileged write).
func secureSQLDir(dir, sid string) error {
	_, err := secureSQLDirWithWarnings(dir, sid)
	return err
}

// secureSQLDirWithWarnings is secureSQLDir that also returns a warning for every
// folder above dir owned by NETWORK SERVICE or LOCAL SERVICE (already
// SYSTEM-equivalent). A TrustedInstaller owner above is accepted silently; any
// other untrusted owner above still refuses (a folder an ordinary account owns
// could be swapped under the privileged write). Reparse points, non-directories,
// an unreadable owner and an untrusted owner of dir itself also refuse.
func secureSQLDirWithWarnings(dir, sid string) ([]SetupWarning, error) {
	var warnings []SetupWarning
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("blackbox: the SQL data folder path must be absolute")
	}
	self := currentTokenSID()
	// 1. The whole ancestor chain must be free of reparse points (a junction
	// could redirect the privileged ACL mutation) and have a trusted owner.
	for p := dir; ; p = filepath.Dir(p) {
		attrs, err := fileAttributes(p)
		if err != nil {
			return nil, err
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return nil, fmt.Errorf("blackbox: refusing a reparse point in the SQL data folder chain")
		}
		if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return nil, fmt.Errorf("blackbox: the SQL data folder chain contains a non-directory")
		}
		owner, err := ownerSID(p)
		if err != nil {
			return nil, err
		}
		if !trustedOwner(owner, self) {
			if p == dir {
				return nil, fmt.Errorf("blackbox: the SQL data folder chain has an untrusted owner")
			}
			if strings.EqualFold(owner, sidTrustedInstallerSID) {
				// More privileged than Administrators: accepted silently.
				if filepath.Dir(p) == p {
					break
				}
				continue
			}
			if !strings.EqualFold(owner, sidNetworkServiceSID) && !strings.EqualFold(owner, sidLocalServiceSID) {
				return nil, fmt.Errorf("blackbox: the SQL data folder chain has an untrusted owner")
			}
			name, admin := windowsAccount(owner)
			if name == "" {
				name = owner
			}
			warning := SetupWarning{Code: "sql-data-folder-owner", Path: p, Account: name, Kind: "warning", Text: dataFolderOwnerRiskText(name, p)}
			if admin {
				warning.Kind = "administrator"
			}
			if !slices.Contains(warnings, warning) {
				warnings = append(warnings, warning)
			}
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	// 2. Enumerate and verify every existing child BEFORE mutating anything:
	// only regular files with trusted owners are adopted; a subfolder, a
	// reparse point or an unowned file refuses the whole operation (safe
	// rollback: nothing has been changed yet). The one exception is the crash
	// folder: one that fails its own verification is left as it is with a
	// warning (sqlCrashFolderSetup); a reparse point in its place still refuses.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var children []string
	var crashDir string
	var crashChildren []string
	for _, e := range entries {
		child := filepath.Join(dir, e.Name())
		attrs, err := fileAttributes(child)
		if err != nil {
			return nil, err
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return nil, fmt.Errorf("blackbox: refusing a reparse point inside the SQL data folder")
		}
		if attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
			if e.Name() != CrashDirName {
				return nil, fmt.Errorf("blackbox: the SQL data folder holds an unexpected subfolder")
			}
			// BL-630 review round 3: a crash folder that fails verification is a warning, not a failed setup. It
			// is left as it is and never adopted; capture stays off (sqlCrashFolderSetup).
			kids, verr := verifySQLCrashFolder(child, sid)
			var left *SetupWarning
			crashDir, crashChildren, left = sqlCrashFolderSetup(child, kids, verr)
			if left != nil && !slices.Contains(warnings, *left) {
				warnings = append(warnings, *left)
			}
			continue
		}
		owner, err := ownerSID(child)
		if err != nil {
			return nil, err
		}
		if !trustedChildOwner(owner, self, sid) {
			return nil, fmt.Errorf("blackbox: an existing SQL data file has an untrusted owner")
		}
		children = append(children, child)
	}
	// 3. Lock the folder and give it its owner in ONE write (R1-s1), then prove
	// the owner landed, then re-lock each verified child, so explicit/protected
	// child ACEs are replaced, not merely supplemented. A child keeps its own
	// owner: the sampler's rule is about the folder it is handed.
	if err := lockAndOwnSQLDir(dir, sid); err != nil {
		return nil, err
	}
	folderOwner, err := ownerSID(dir)
	if err != nil {
		return nil, err
	}
	if !trustedSQLFolderOwner(folderOwner, sid) {
		return nil, fmt.Errorf("%w (the folder kept a different owner)", errSQLFolderOwner)
	}
	for _, child := range children {
		if err := setProtectedDACL(child, sid); err != nil {
			return nil, err
		}
	}
	if crashDir != "" {
		if err := SecureSQLCrashDir(crashDir); err != nil {
			return nil, err
		}
		for _, child := range crashChildren {
			if err := SecureSQLCrashFile(child); err != nil {
				return nil, err
			}
		}
	}
	return warnings, nil
}

// setProtectedDACL writes sqlSDDL(sid) as the object's protected DACL.
func setProtectedDACL(path, sid string) error {
	sd, err := windows.SecurityDescriptorFromString(sqlSDDL(sid))
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return setNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil)
}

// Privilege names, as Windows spells them (x/sys has no constant for either).
const (
	seRestorePrivilege       = "SeRestorePrivilege"
	seTakeOwnershipPrivilege = "SeTakeOwnershipPrivilege"
)

// errPrivilegeNotHeld is the one answer this package gives for a token that was
// asked to hold a privilege it cannot. A bare windows.Errno carries no context
// once it reaches the sentence the person reads, and the identity of the code is
// what a test checks the refusal for, so the read-back reports through this
// variable.
var errPrivilegeNotHeld = windows.ERROR_NOT_ALL_ASSIGNED

// enablePrivilege turns one named privilege on for this process and returns the
// function that puts the token back the way it was.
//
// Naming an owner that is not the caller is what SeRestorePrivilege (or
// SeTakeOwnershipPrivilege) lets a process do, and an elevated install token
// carries both present-but-disabled, so they are enabled for the length of one
// descriptor write and taken back straight after it instead of being left on for
// the rest of the install.
//
// A privilege the token does not hold is a failure, never a success. Windows
// answers that case with ERROR_NOT_ALL_ASSIGNED and returns TRUE, which x/sys
// reports as no error at all - measured on this host's filtered token, where the
// call "succeeded" and the owner write afterwards failed with WIN32 1307. So the
// token is read back and the assignment is proved, not trusted: an install that
// cannot hold the privilege refuses, instead of attempting a write it has no
// right to make.
var enablePrivilege = enablePrivilegeOnToken

func enablePrivilegeOnToken(name string) (func(), error) {
	sysName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, sysName, &luid); err != nil {
		return nil, err
	}
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return nil, err
	}
	// What the token says about itself before anything changes is what it has to
	// say afterwards. PrevState cannot carry that: measured on this host, enabling
	// SeChangeNotifyPrivilege - held and switched on by default - came back with
	// PrivilegeCount 0, no entry for the privilege at all, and a restore computed
	// from that turns off a privilege the process was already using.
	wasOn, err := tokenPrivilegeEnabled(tok, luid)
	if err != nil {
		_ = tok.Close()
		return nil, err
	}
	on := windows.Tokenprivileges{PrivilegeCount: 1, Privileges: [1]windows.LUIDAndAttributes{{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}}}
	if err := windows.AdjustTokenPrivileges(tok, false, &on, 0, nil, nil); err != nil {
		_ = tok.Close()
		return nil, err
	}
	if err := holdsPrivilege(tok, luid); err != nil {
		_ = tok.Close()
		return nil, err
	}
	back := attributesToRestore(wasOn)
	restore := func() {
		state := windows.Tokenprivileges{PrivilegeCount: 1, Privileges: [1]windows.LUIDAndAttributes{{Luid: luid, Attributes: back}}}
		_ = windows.AdjustTokenPrivileges(tok, false, &state, 0, nil, nil)
		_ = tok.Close()
	}
	return restore, nil
}

// attributesToRestore is the state enablePrivilege puts the token back into: the
// enabled bit the privilege had before the write, and nothing else. One that was
// already enabled stays enabled (switching it off would take a right the process
// was using before the install), and one that was off goes off again, so the
// privilege lives only for the single write that needed it.
func attributesToRestore(wasEnabled bool) uint32 {
	if wasEnabled {
		return windows.SE_PRIVILEGE_ENABLED
	}
	return 0
}

// tokenPrivilegeEnabled reports whether this token's own privilege list has the
// named privilege switched on right now.
func tokenPrivilegeEnabled(tok windows.Token, luid windows.LUID) (bool, error) {
	var n uint32
	// Ask for the size first: the call fails with ERROR_INSUFFICIENT_BUFFER and
	// reports how large the privilege list is.
	if err := windows.GetTokenInformation(tok, windows.TokenPrivileges, nil, 0, &n); err != nil && err != windows.ERROR_INSUFFICIENT_BUFFER {
		return false, err
	}
	if n < uint32(unsafe.Sizeof(windows.Tokenprivileges{})) {
		return false, nil
	}
	buf := make([]byte, n)
	if err := windows.GetTokenInformation(tok, windows.TokenPrivileges, &buf[0], n, &n); err != nil {
		return false, err
	}
	ps := (*windows.Tokenprivileges)(unsafe.Pointer(&buf[0]))
	for _, p := range ps.AllPrivileges() {
		if p.Luid == luid {
			runtime.KeepAlive(buf)
			return p.Attributes&windows.SE_PRIVILEGE_ENABLED != 0, nil
		}
	}
	runtime.KeepAlive(buf)
	return false, nil
}

// holdsPrivilege refuses unless the token's own privilege list has the named
// privilege switched on right now.
//
// Nothing here trusts a successful call: Windows answers AdjustTokenPrivileges
// with TRUE and ERROR_NOT_ALL_ASSIGNED when the token does not hold the
// privilege, and x/sys reports an error only when the call returns FALSE
// (measured on this host's token, where enabling "succeeded" and the owner write
// afterwards failed with WIN32 1307). So the assignment is proved against the
// token itself, and an install that cannot hold the privilege refuses instead of
// attempting a write it has no right to make.
func holdsPrivilege(tok windows.Token, luid windows.LUID) error {
	on, err := tokenPrivilegeEnabled(tok, luid)
	if err != nil {
		return err
	}
	if !on {
		return errPrivilegeNotHeld
	}
	return nil
}

// writeOwnerAndProtectedDACL is the one Windows call that assigns an owner and a
// protected DACL together, holding the privilege that makes naming another owner
// possible for the length of that single write and no longer. Windows refusing
// the owner (the measured WIN32 1307 of a token that cannot hold it) is the
// install's own sentence, because a folder that kept its creator as owner is the
// defect R1-s1 reported.
func writeOwnerAndProtectedDACL(path string, owner *windows.SID, dacl *windows.ACL) error {
	restore, err := enablePrivilege(seRestorePrivilege)
	if err != nil {
		restore, err = enablePrivilege(seTakeOwnershipPrivilege)
		if err != nil {
			return fmt.Errorf("%w: this process cannot enable either %s or %s (%w)", errSQLFolderOwner, seRestorePrivilege, seTakeOwnershipPrivilege, err)
		}
	}
	defer restore()
	if err := setNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		owner, nil, dacl, nil); err != nil {
		return fmt.Errorf("%w: Windows refused the owner write (%w)", errSQLFolderOwner, err)
	}
	return nil
}

// setNamedSecurityInfo is the Win32 write behind every descriptor the installer
// makes, again a variable only so a test can read the exact request.
var setNamedSecurityInfo = windows.SetNamedSecurityInfo

// lockAndOwnSQLDir writes the install DACL AND the folder's owner in a single
// descriptor write (A1, R1-s1). The owner is the one SID bbsql's sample-folder
// rule accepts and the installer must produce, named through bbsql.FolderOwnerSID
// so the rule and the install cannot drift apart. Writing the two together leaves
// no moment where the folder is locked but still owned by whoever created it, and
// no half state to undo if the second write failed.
func lockAndOwnSQLDir(path, sid string) error {
	sd, err := windows.SecurityDescriptorFromString(sqlSDDL(sid))
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	owner, err := windows.StringToSid(bbsql.FolderOwnerSID())
	if err != nil {
		return err
	}
	return writeOwnerAndProtectedDACL(path, owner, dacl)
}

// grantSQLLaunchAccess applies the least-privilege launch plan (W7-01), which
// sqlLaunchGrants decides in pure Go: the installed program, the bound settings
// file and the two folders that hold them — nothing above them, and never the
// same entry twice (SEC-6).
func grantSQLLaunchAccess(exePath, configPath, sid string) error {
	// SEC-1: re-prove the settings lock here, at the real ACL boundary, so the
	// grant can never widen access on a user-writable config even if a caller
	// skipped the entry proof. Unverifiable means refused.
	if _, verr := inspectSQLSettings(configPath); verr != nil {
		return verr
	}
	grants, err := sqlLaunchGrants(exePath, configPath, sid)
	if err != nil {
		return err
	}
	return applySQLLaunchGrants(grants, sid)
}

// GrantSQLLastGoodRead gives the SQL service SID read on the last-known-good settings copy and nothing else (BL-1104). It re-proves the lock at
// the ACL boundary, like the launch grant.
func (OSEnv) GrantSQLLastGoodRead(path, sid string) error {
	if !strings.EqualFold(filepath.Base(path), ConfigFileName+LastKnownGoodSuffix) || !filepath.IsAbs(path) || strings.TrimSpace(sid) == "" {
		return errors.New("blackbox: not a last-known-good settings copy")
	}
	h, err := openSettingsFileNoFollow(path)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if _, err := inspectSQLSettings(path); err != nil {
		return err
	}
	return applySQLLaunchGrants([]sqlLaunchGrant{{Path: filepath.Clean(path), ACE: sqlAllowACE(maskSQLSettings, sid)}}, sid)
}

// applySQLLaunchGrants writes the entries of a plan that are not there yet.
func applySQLLaunchGrants(grants []sqlLaunchGrant, sid string) (err error) {
	// PROVE FIRST, in the W7-03 order: every target's access list is read and the
	// entries that are genuinely missing are worked out BEFORE a single write. A
	// target whose list cannot be read therefore refuses the whole grant with
	// nothing written, and a re-install whose entries are all already present
	// writes nothing at all instead of another copy of each (SEC-6).
	var todo []sqlLaunchGrant
	for _, gr := range grants {
		aces, derr := describeGrantDACL(gr.Path)
		if derr != nil {
			return derr
		}
		if aceGrantNeeded(aces, gr.ACE) {
			todo = append(todo, gr)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	sidObj, err := windows.StringToSid(sid)
	if err != nil {
		return err
	}
	// A write that fails half way is taken back, so an install that did not
	// finish never leaves its rights on some of its objects and not on others.
	// The failure itself is still what the caller sees.
	var done []sqlLaunchGrant
	defer func() {
		if err != nil && len(done) > 0 {
			_ = revokeSQLLaunchGrants(done)
		}
	}()
	for _, gr := range todo {
		if aerr := appendAllowACE(gr.Path, sidObj, gr.ACE); aerr != nil {
			err = aerr
			return err
		}
		done = append(done, gr)
	}
	return nil
}

// describeGrantDACL reads the access list an object must already hold before the
// grant rule may touch it. Everything is fail-closed: an unreadable or malformed
// list is an error, and so is a missing (NULL) one — the host install always
// writes an explicit list, and a NULL list means the program or settings are
// world-writable, which is a broken install rather than a grant target. Unknown
// never becomes "empty", because an empty list would make every grant look missing.
func describeGrantDACL(path string) ([]fileACE, error) {
	list, err := describeACEs(path, "the SQL launch grant target")
	if err != nil {
		return nil, err
	}
	if !list.present {
		return nil, fmt.Errorf("blackbox: refusing to grant on an object with no access list")
	}
	aces := make([]fileACE, 0, len(list.entries))
	for _, e := range list.entries {
		aces = append(aces, e.ace)
	}
	return aces, nil
}

// appendAllowACE adds one entry to path's existing DACL, leaving every other
// entry, the owner and the protection state untouched. The caller decides first
// whether it is needed at all (aceGrantNeeded): an object that already holds
// exactly this entry is never handed a second copy (SEC-6).
// The owner this write leaves alone is NOT left to chance anywhere: it was
// assigned by lockAndOwnSQLDir for the SQL data folder and by
// lockSQLInstallMarker for the install record (R1-s1, R1-s2), and a DACL-only
// write is exactly the shape that used to let an owner drift unnoticed.
func appendAllowACE(path string, sid *windows.SID, want fileACE) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	old, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if old == nil {
		return fmt.Errorf("blackbox: refusing to grant on an object with no access list")
	}
	sidLen := int(sid.Len())
	aceSize := 8 + sidLen // ACE header (4) + access mask (4) + SID
	// The ACL's total size lives in its header (offset 2, little-endian
	// uint16); x/sys keeps that field unexported, so read it from the bytes.
	oldSize := int(binary.LittleEndian.Uint16(unsafe.Slice((*byte)(unsafe.Pointer(old)), 4)[2:4]))
	newSize := oldSize + aceSize
	if newSize > 0xFFFF {
		return fmt.Errorf("blackbox: the access list is too large to extend")
	}
	buf := make([]byte, newSize)
	copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(old)), oldSize))
	off := oldSize
	buf[off] = want.Type
	buf[off+1] = want.Flags // no inheritance: the grant stays on this object only
	binary.LittleEndian.PutUint16(buf[off+2:], uint16(aceSize))
	binary.LittleEndian.PutUint32(buf[off+4:], uint32(want.Mask))
	copy(buf[off+8:], unsafe.Slice((*byte)(unsafe.Pointer(sid)), sidLen))
	acl := (*windows.ACL)(unsafe.Pointer(&buf[0]))
	// Rewrite the header size in the bytes (the struct field is unexported).
	binary.LittleEndian.PutUint16(buf[2:4], uint16(newSize))
	acl.AceCount = old.AceCount + 1
	err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
	runtime.KeepAlive(buf)
	return err
}

// RevokeSQLLaunchAccess takes back the launch entries install-sql added
// (BL-1105, SEC-6). It builds the exact same plan as GrantSQLLaunchAccess via
// sqlLaunchGrants (or only the program half when configPath is empty) and
// delegates to revokeSQLLaunchGrants, which only drops exact-match explicit
// ALLOW entries and never touches DENY entries, other principals, inheritance,
// or owners. Missing objects count as done.
func (OSEnv) RevokeSQLLaunchAccess(exePath, configPath, sid string) error {
	var grants []sqlLaunchGrant
	var err error
	if strings.TrimSpace(configPath) == "" {
		grants, err = sqlProgramLaunchGrants(exePath, sid)
	} else {
		grants, err = sqlLaunchGrants(exePath, configPath, sid)
		grants = mergeLaunchGrants(grants, sqlLastGoodGrants(exePath, configPath, sid))
	}
	if err != nil {
		return err
	}
	return revokeSQLLaunchGrants(grants)
}

// RevokeSQLLaunchGrants takes back the launch entries install-sql added (SEC-6).
// It is handed the very entries of the install plan, so an entry this code did
// not add — an operator's grant, an inherited one, a deny, SYSTEM's or
// Administrators' full control — is never removed, and the folder's protection
// state and owner are left exactly as they are.
func (OSEnv) RevokeSQLLaunchGrants(grants []sqlLaunchGrant) error {
	return revokeSQLLaunchGrants(grants)
}

// revokeSQLLaunchGrants takes the planned entries back. Every target is read and
// its replacement list built BEFORE anything is written (the W7-03 prove-first
// order), so an object whose list cannot be read stops the whole revoke and no
// folder is stripped while another keeps its entry. What survives is written back
// byte for byte, in order, under the header the object itself declared, and only
// DACL_SECURITY_INFORMATION is ever set: the protection flag, the owner and the
// group stay exactly as they were. A write that fails is returned: what did go was
// one of this install's own read entries, so a part-finished revoke only ever
// narrows access — it never widens it and never rewrites an entry that is not
// ours — and the caller is told instead of being shown a clean removal.
func revokeSQLLaunchGrants(grants []sqlLaunchGrant) error {
	return revokeCopySeparately(grants, revokeSQLGrantPlan)
}

// revokeSQLGrantPlan is one prove-first revoke over the objects it is given.
func revokeSQLGrantPlan(grants []sqlLaunchGrant) error {
	// One rewrite per object, even when two planned entries sit on the same
	// folder: the second removal is applied to the list the first one produced,
	// never to a stale copy that would write the entry back.
	type target struct {
		header  []byte
		entries []describedACE
		dirty   bool
	}
	byPath := make(map[string]*target, len(grants))
	skipped := make(map[string]bool, len(grants))
	var order []string
	var reparseErr error
	for _, gr := range grants {
		if skipped[gr.Path] {
			continue
		}
		t := byPath[gr.Path]
		if t == nil {
			// BL-1105: refuse any target whose path or ancestor chain contains
			// a reparse point (symlink/junction) before reading or writing its ACL.
			if err := checkNoReparseChain(gr.Path, winFileProbe); err != nil {
				if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
					skipped[gr.Path] = true
					continue
				}
				if errors.Is(err, errReparseInChain) || errors.Is(err, errReparseTarget) || errors.Is(err, errAncestorNotDir) {
					skipped[gr.Path] = true
					if reparseErr == nil {
						reparseErr = errors.New("blackbox: refusing to revoke launch permissions on a link or reparse point path")
					}
					continue
				}
				return err
			}
			list, err := describeACEs(gr.Path, "the SQL launch grant target")
			if err != nil {
				// The object is gone (a replaced program folder, an already
				// deleted settings file): its entries went with it, so there is
				// nothing left to revoke. Any other read failure is returned:
				// unknown is never treated as an empty access list.
				if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
					skipped[gr.Path] = true
					continue
				}
				return err
			}
			if !list.present {
				return fmt.Errorf("blackbox: refusing to revoke on an object with no access list")
			}
			t = &target{header: list.header, entries: list.entries}
			byPath[gr.Path] = t
			order = append(order, gr.Path)
		}
		kept, removed, err := dropGrantACEs(t.entries, gr.ACE)
		if err != nil {
			return err
		}
		if removed > 0 {
			t.entries, t.dirty = kept, true
		}
	}
	for _, path := range order {
		t := byPath[path]
		if !t.dirty {
			continue
		}
		raws := make([][]byte, len(t.entries))
		for i, e := range t.entries {
			raws[i] = e.raw
		}
		if err := writeDACL(path, t.header, raws); err != nil {
			return err
		}
	}
	return reparseErr
}

// dropGrantACEs returns the entries of a read list that survive revoking want and
// how many went. The entries dropped here and the ones the pure rule counted must
// agree; if they ever do not, the list is refused rather than rewritten from a
// count this code cannot account for.
func dropGrantACEs(list []describedACE, want fileACE) ([]describedACE, int, error) {
	described := make([]fileACE, len(list))
	for i, e := range list {
		described[i] = e.ace
	}
	keptAces, removed := aceGrantKept(described, want)
	if removed == 0 {
		return list, 0, nil
	}
	kept := make([]describedACE, 0, len(list))
	dropped := 0
	for _, e := range list {
		if dropped < removed && aceEqual(e.ace, want) {
			dropped++
			continue
		}
		kept = append(kept, e)
	}
	if len(kept) != len(keptAces) {
		return nil, 0, fmt.Errorf("blackbox: the access list of the SQL launch grant target could not be rebuilt safely")
	}
	return kept, removed, nil
}

// writeDACL replaces path's access list with exactly these entries, keeping the
// header the original list declared. Only DACL_SECURITY_INFORMATION is set, so
// the protection flag, the owner and the group stay as they were.
func writeDACL(path string, header []byte, entries [][]byte) error {
	size := 8
	for _, e := range entries {
		size += len(e)
	}
	if size > 0xFFFF {
		return fmt.Errorf("blackbox: the access list is too large to rewrite")
	}
	buf := make([]byte, size)
	copy(buf, header[:8])
	binary.LittleEndian.PutUint16(buf[2:4], uint16(size))
	binary.LittleEndian.PutUint16(buf[4:6], uint16(len(entries)))
	off := 8
	for _, e := range entries {
		copy(buf[off:], e)
		off += len(e)
	}
	acl := (*windows.ACL)(unsafe.Pointer(&buf[0]))
	err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
	runtime.KeepAlive(buf)
	return err
}

// trustedOwner reports whether owner is SYSTEM, Administrators, or the
// installing administrator's own token user (a folder this admin created is
// theirs to lock). Any other owner — an ordinary user who pre-created the
// folder — is untrusted and refuses adoption (W7-03).
//
// This is the rule for the folder chain the installer adopts. An install must
// not re-own an operator's folders to satisfy a proof, so the installing token
// counts here. Files inside the SQL data folder follow trustedChildOwner.
// Objects the installer creates follow trustedFileOwner because the installer
// chooses their owner.
func trustedOwner(owner, self string) bool {
	return strings.EqualFold(owner, sidSystemSID) ||
		strings.EqualFold(owner, "S-1-5-32-544") ||
		(self != "" && strings.EqualFold(owner, self))
}

// ownerSID reads the owner SID of a file or folder.
//
// It is a variable for the same reason the two writes above are: the install's
// owner read-back can only be watched end to end, with an operator-owned chain,
// by a test that answers the read instead of the machine — this host has one
// drive, its root is owned by NT SERVICE\TrustedInstaller, and W7-03 then refuses
// every absolute path before the folder step is reached. The production value is
// the Win32 read itself.
var ownerSID = ownerSIDFromWindows

func ownerSIDFromWindows(path string) (string, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return "", err
	}
	return ownerFromDescriptor(sd)
}

// ownerFromDescriptor is the owner SID of a descriptor that was read. A descriptor with no owner is an error, never a nil SID to print.
func ownerFromDescriptor(sd *windows.SECURITY_DESCRIPTOR) (string, error) {
	sid, _, err := sd.Owner()
	if err != nil {
		return "", err
	}
	if sid == nil {
		return "", errors.New("blackbox: could not read the owner")
	}
	return sid.String(), nil
}

// currentTokenSID is the installing process's token user, used only to decide
// whether an existing owner is the installing administrator themselves.
func currentTokenSID() string {
	h, err := windows.GetCurrentProcess()
	if err != nil {
		return ""
	}
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return ""
	}
	defer tok.Close()
	user, err := tok.GetTokenUser()
	if err != nil || user == nil {
		return ""
	}
	return user.User.Sid.String()
}

// fileAttributes reads the Win32 file attributes (reparse/directory flags).
func fileAttributes(path string) (uint32, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return 0, err
	}
	return attrs, nil
}

// localDriveProblem refuses a drive letter that is not a local disk: not a fixed drive, or a DOS-device target that is not a disk volume
// (a mapped network drive resolves to a redirector, a subst alias to another path).
func localDriveProblem(drive string) error {
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return err
	}
	if windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return fmt.Errorf("blackbox: the settings file must be on a fixed local drive")
	}
	name, err := windows.UTF16PtrFromString(drive)
	if err != nil {
		return err
	}
	buf := make([]uint16, 1024)
	n, err := windows.QueryDosDevice(name, &buf[0], uint32(len(buf)))
	if err != nil {
		return err
	}
	// The result is a list of NUL-separated targets; the first is the current one.
	target := windows.UTF16ToString(buf[:n])
	if !localVolumeTarget(target) {
		return fmt.Errorf("blackbox: the settings file's drive is a network or alias drive, not a local disk")
	}
	return nil
}
