//go:build windows

package logread

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// openShared opens a log for reading with every share flag (read, write AND delete), which Go's os.Open does not: a plain os.Open would
// make the keeper's rotation and the ops audit's pruning fail while the reader holds the file. A link is opened as the link and
// refused (FILE_FLAG_OPEN_REPARSE_POINT); a file with more than one hard link is refused; on a strict open (the admin-only logs) the
// final path of the opened handle must be the path asked for, so a junction in a parent folder cannot redirect the read.
func openShared(path string, strict bool) (*os.File, int64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, 0, ErrDenied
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, ErrDenied
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return nil, 0, ErrDenied
	}
	if strict {
		// The file's final path must sit directly in the folder the caller named, as that folder resolves (a junction in a parent, or a
		// short-name spelling, resolves the same way for both).
		final, err := finalPathOf(h)
		dirFinal, derr := finalPathOfDir(filepath.Dir(path))
		if err != nil || derr != nil || !strings.EqualFold(filepath.Dir(final), dirFinal) || !strings.EqualFold(filepath.Base(final), filepath.Base(path)) {
			windows.CloseHandle(h)
			return nil, 0, ErrDenied
		}
	}
	size := int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
	return os.NewFile(uintptr(h), path), size, nil
}

func finalPathOf(h windows.Handle) (string, error) {
	buf := make([]uint16, 2048)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil || int(n) >= len(buf) {
		return "", ErrDenied
	}
	return strings.TrimPrefix(windows.UTF16ToString(buf[:n]), `\\?\`), nil
}

func finalPathOfDir(dir string) (string, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", ErrDenied
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", ErrDenied
	}
	defer windows.CloseHandle(h)
	return finalPathOf(h)
}

// systemProgramData asks Windows for the shared data folder, so the shared logs are never found through an environment variable
// (BL-1022 review F7). "" when it cannot be had.
func systemProgramData() string {
	p, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return ""
	}
	return p
}
