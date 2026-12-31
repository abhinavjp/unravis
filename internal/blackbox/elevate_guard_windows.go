//go:build windows

package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GuardHelper is the ThisPC.Guard used by the app (SEC-01). Before a permission
// prompt is shown it opens the program with writes and deletes denied, so the
// file cannot be swapped between the check and the launch, hashes that exact
// file, and asks Windows whether its signature is valid. The returned release
// function closes the lock; keep it until the program has ended.
func GuardHelper(program string) (func(), error) {
	return guardLocked(program, func(sum string, trust uint32) error { return helperDecision(PinnedHelperSHA256, sum, trust) })
}

// GuardSelf is GuardHelper for this program elevating itself. startSum is the SHA-256 taken when this program started, so a file swapped
// since then is refused; a signature that is present but wrong is refused too. The program, its folder and the folders above must be
// changeable only by administrators, or anyone could put a program or a DLL there for the prompt to run. The returned path is the one
// that was checked and locked, with links resolved: it is what must be started.
func GuardSelf(program, startSum string) (string, func(), error) {
	resolved, err := resolveSettingsPath(program)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrUnsafeProgram, err)
	}
	if err := adminOnlyProgram(resolved, readProgramACL); err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrUnsafeProgram, err)
	}
	release, err := guardLocked(resolved, func(sum string, trust uint32) error { return selfDecision(startSum, sum, trust) })
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrUnsafeProgram, err)
	}
	return resolved, release, nil
}

func readProgramACL(path string) (string, bool, []fileACE, error) {
	owner, err := ownerSID(path)
	if err != nil {
		return "", false, nil, err
	}
	present, aces, err := describeFileDACL(path, "the program")
	return owner, present, aces, err
}

func guardLocked(program string, decide func(sum string, trust uint32) error) (func(), error) {
	p, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), program)
	release := func() { f.Close() }
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		release()
		return nil, err
	}
	// f owns the handle (closing f closes it), so release is the only close.
	// WinVerifyTrust reads from the handle's position, so go back to the start.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		release()
		return nil, err
	}
	trust := verifyTrust(program, h)
	if err := decide(hex.EncodeToString(sum.Sum(nil)), trust); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// verifyTrust runs WinVerifyTrust on the open file and returns its result code.
// SEC-FIX-02: Windows documents the file path as required, so it is given along
// with the handle of the locked file; the handle makes it check that same file.
func verifyTrust(path string, h windows.Handle) uint32 {
	fp, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0xFFFFFFFF
	}
	fileInfo := windows.WinTrustFileInfo{FilePath: fp, File: h}
	fileInfo.Size = uint32(unsafe.Sizeof(fileInfo))
	data := windows.WinTrustData{
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&fileInfo),
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
	}
	data.Size = uint32(unsafe.Sizeof(data))
	action := windows.WINTRUST_ACTION_GENERIC_VERIFY_V2
	err = windows.WinVerifyTrustEx(windows.InvalidHWND, &action, &data)
	code := uint32(0)
	if err != nil {
		if en, ok := err.(windows.Errno); ok {
			code = uint32(en)
		} else {
			code = 0xFFFFFFFF
		}
	}
	data.StateAction = windows.WTD_STATEACTION_CLOSE
	_ = windows.WinVerifyTrustEx(windows.InvalidHWND, &action, &data)
	return code
}
