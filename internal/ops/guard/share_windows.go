//go:build windows

package guard

import (
	"os"

	"golang.org/x/sys/windows"
)

// OpenShared opens a file read-only without ever blocking its writer.
// os.Open leaves out FILE_SHARE_DELETE, so a recorder that rotates or deletes
// the file gets "used by another process"; this open allows read, write and
// delete by others. The reader keeps reading the bytes it opened.
func OpenShared(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
