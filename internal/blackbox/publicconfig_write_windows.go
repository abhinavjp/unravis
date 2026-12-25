//go:build windows

package blackbox

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// writePublicCopy writes the settings copy so that it belongs to the Administrators group from the moment it exists (SWP-1213-1).
// The readers trust only a copy owned by the administrators or the system. A file written by an elevated administrator would otherwise
// belong to that person's own account when the policy "Default owner for objects created by members of the Administrators group" is
// "Object creator" (it is on GitHub's Windows runners), and an owner can always change a file's permissions: that account's programs
// that run without elevation could open it to change its permissions while it is written and rewrite it later. So the temporary file
// is created with owner BA in its security attributes (its permissions are inherited from the locked folder), opened with no sharing,
// written, flushed and renamed over the copy. The writers (Install, Apply, the service at each start) run elevated or as SYSTEM, whose
// tokens may name the Administrators group as owner.
func writePublicCopy(path string, data []byte) error {
	sd, err := windows.SecurityDescriptorFromString("O:BA")
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := path + ".tmp-" + hex.EncodeToString(suffix[:])
	p, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, 0, &sa, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = windows.DeleteFile(p)
		}
	}()
	var done uint32
	werr := windows.WriteFile(h, data, &done, nil)
	if werr == nil && int(done) != len(data) {
		werr = errors.New("the settings copy was written only in part")
	}
	if werr == nil {
		werr = windows.FlushFileBuffers(h)
	}
	if cerr := windows.CloseHandle(h); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	dst, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(p, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return err
	}
	ok = true
	return nil
}
