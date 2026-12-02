//go:build windows

package pull

import (
	"io/fs"
	"syscall"
)

// isReparsePoint is true for a junction, symbolic link or other reparse point, which the cleanup never follows.
func isReparsePoint(info fs.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
