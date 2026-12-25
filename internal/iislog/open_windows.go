//go:build windows

package iislog

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

// openShared opens a log file for reading with every share mode, so IIS can go
// on writing it and an administrator, a log-rotation job or IIS itself can
// rename or delete it while a round is reading it. Go's os.Open leaves out
// FILE_SHARE_DELETE, which would make those fail (or make IIS fail to roll the
// file over) for as long as a handle is open. A link is not followed, and the
// opened handle must be a plain disk file.
func openShared(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, shareAll, nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	if t, err := windows.GetFileType(h); err != nil || t != windows.FILE_TYPE_DISK {
		_ = windows.CloseHandle(h)
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrInvalid}
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = windows.CloseHandle(h)
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrInvalid}
	}
	// FILE_FLAG_OPEN_REPARSE_POINT guards only the file's own name, so a link
	// swapped in at the folder after the round's folder check would still be
	// followed. Check, after the open, that the folder is not a link and that
	// the file really sits in it (SWP-1206-4).
	if err := fileIsInFolder(h, filepath.Dir(path)); err != nil {
		_ = windows.CloseHandle(h)
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// fileIsInFolder says whether the open file h is in the folder at dir, with the
// folder itself not a link: the real path of the file's parent must be the real
// path of the folder opened without following a link. A link at the folder that
// was there when the file was opened is refused either way: it is still there
// (the folder open refuses it) or was swapped back (the paths differ).
func fileIsInFolder(h windows.Handle, dir string) error {
	dh, err := openFolderHandle(dir)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(dh) }()
	folder, file, err := finalPaths(dh, h, 0)
	if err != nil {
		// Some file servers refuse the normalized name: compare the names the
		// handles were opened by instead (both the same way).
		if folder, file, err = finalPaths(dh, h, fileNameOpened); err != nil {
			return err
		}
	}
	if !strings.EqualFold(filepath.Dir(file), filepath.Clean(folder)) {
		return errFolderIsLink
	}
	return nil
}

// fileNameOpened is FILE_NAME_OPENED for GetFinalPathNameByHandle.
const fileNameOpened = 0x8

// finalPaths is the real path of the folder handle and of the file handle, both
// asked the same way (flags).
func finalPaths(folder, file windows.Handle, flags uint32) (string, string, error) {
	f, err := finalPath(folder, flags)
	if err != nil {
		return "", "", err
	}
	p, err := finalPath(file, flags)
	return f, p, err
}

// finalPath is the real path of an open handle.
func finalPath(h windows.Handle, flags uint32) (string, error) {
	buf := make([]uint16, 1024)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), flags)
	if err != nil {
		return "", err
	}
	if int(n) >= len(buf) {
		buf = make([]uint16, n+1)
		if n, err = windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), flags); err != nil {
			return "", err
		}
		if int(n) >= len(buf) {
			return "", windows.ERROR_INSUFFICIENT_BUFFER // the path grew between the two calls
		}
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// openDirShared opens a folder for listing with every share mode, so the folder
// (or a parent of it) can be renamed or deleted while it is being listed. A
// link at the folder's name is not followed: the handle is the folder itself,
// and a reparse point (a junction, a symbolic link, a mount folder) is refused
// as openShared refuses one for a file (SWP-1206-4).
func openDirShared(path string) (*os.File, error) {
	h, err := openFolderHandle(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// openFolderHandle opens the folder at path as itself (a link at its name is
// not followed) and refuses a reparse point or anything that is not a folder.
func openFolderHandle(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, shareAll, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(h)
		return 0, errFolderIsLink
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		_ = windows.CloseHandle(h)
		return 0, fs.ErrInvalid
	}
	return h, nil
}
