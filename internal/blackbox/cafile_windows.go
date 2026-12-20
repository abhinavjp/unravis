//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// errCAFileNotLocal is the reason OpenCAFile refuses a path: the caller turns any error into its own fixed sentence.
var errCAFileNotLocal = errors.New("the CA file is not a file on a local disk")

// OpenCAFile opens a CA certificate file for the elevated helper (SWP-1213-5). MongoCAPathOK lets through any X:\... path, which can
// still be a mapped network drive or a device name (C:\con), and the helper runs elevated: a read there could hang it or stall it. So
// the file is opened for reading without following a link in its last part (a link is refused), and kept only when Windows says it is
// a file on a disk (GetFileType FILE_TYPE_DISK, not a device or a pipe) on a drive that is not a network drive (GetDriveType of its
// root is not DRIVE_REMOTE) and whose real path is not a share. The caller still checks that it is a regular file and reads at most its byte limit.
func OpenCAFile(path string) (*os.File, error) {
	if !MongoCAPathOK(path) {
		return nil, errCAFileNotLocal
	}
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return nil, errCAFileNotLocal
	}
	if t := windows.GetDriveType(root); t == windows.DRIVE_REMOTE || t == windows.DRIVE_NO_ROOT_DIR || t == windows.DRIVE_UNKNOWN {
		return nil, errCAFileNotLocal
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errCAFileNotLocal
	}
	// SECURITY_SQOS_PRESENT|SECURITY_IDENTIFICATION: if a link earlier in the path leads the open to a named pipe, the pipe's server can
	// at most identify the elevated helper, never act as it, before GetFileType refuses the handle. FILE_SHARE_WRITE as os.Open has,
	// so a CA file another program keeps open for writing still reads.
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = windows.CloseHandle(h)
		}
	}()
	if ft, err := windows.GetFileType(h); err != nil || ft != windows.FILE_TYPE_DISK {
		return nil, errCAFileNotLocal
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return nil, errCAFileNotLocal
	}
	// Any reparse point is refused, also one that only compresses, deduplicates or keeps a cloud placeholder of the file: that fails
	// closed with the helper's fixed "CA file" reason.
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return nil, errCAFileNotLocal
	}
	// A folder link earlier in the path can still lead to a share (C:\x linked to \\server\share): the real path of the open file
	// says so. The open itself already happened, so a slow share can still stall it; the read never goes there.
	if fp, err := finalPath(h); err != nil || strings.HasPrefix(strings.ToUpper(fp), `UNC\`) || strings.HasPrefix(fp, `\\`) {
		return nil, errCAFileNotLocal
	}
	ok = true
	return os.NewFile(uintptr(h), path), nil
}
