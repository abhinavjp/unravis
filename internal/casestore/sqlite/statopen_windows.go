//go:build windows

package sqlite

import (
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// openForStat opens a file only to read its size and time, with every share mode (so a writer or a delete of a journal file that another
// process wants is never blocked by this handle; Go's os.Open leaves out FILE_SHARE_DELETE) and asking for attributes only.
func openForStat(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
