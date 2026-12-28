package server

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// nameSurrogate is the reparse tag bit of links that stand for another path: symbolic links and junctions. Cloud-file
// placeholders (OneDrive) do not have it.
const nameSurrogate = 0x20000000

// localFolder accepts only a full path to a folder on a drive of this PC, with no link anywhere in it. The text rules run before
// any file system call, because even looking at a network path contacts the server. The second result is a refusal code.
func localFolder(text string) (string, string) {
	p := strings.ReplaceAll(cleanFolderText(text), "/", `\`)
	switch {
	case strings.HasPrefix(p, `\\`):
		return "", "folder-network"
	case len(p) < 3 || p[1] != ':' || p[2] != '\\' || !((p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z'):
		return "", "folder-path"
	case strings.ContainsAny(p[2:], "\x00:*?\"<>|"):
		return "", "folder-path"
	}
	root := p[:3]
	rp, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", "folder-path"
	}
	switch windows.GetDriveType(rp) {
	case windows.DRIVE_REMOTE:
		return "", "folder-network"
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM, windows.DRIVE_RAMDISK:
	default:
		return "", "folder-missing"
	}
	cur := root
	for _, part := range pathParts(p[3:]) {
		if part == ".." || part == "." {
			return "", "folder-path"
		}
		cur = filepath.Join(cur, part)
		cp, err := windows.UTF16PtrFromString(cur)
		if err != nil {
			return "", "folder-path"
		}
		var fd windows.Win32finddata
		h, err := windows.FindFirstFile(cp, &fd)
		if err != nil {
			return "", "folder-missing"
		}
		_ = windows.FindClose(h)
		if fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && fd.Reserved0&nameSurrogate != 0 {
			return "", "folder-link"
		}
		if fd.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return "", "folder-missing"
		}
	}
	return cur, ""
}
