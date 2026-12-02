package blackbox

import (
	"encoding/binary"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// Windows reparse tags this file cares about (winnt.h).
const (
	reparseTagSymlink    = 0xA000000C
	reparseTagMountPoint = 0xA0000003
	reparseNameSurrogate = 0x20000000 // bit set in the tag of every point that names another place
)

// irregularIsLink says whether the entry at path, which Lstat or a directory entry reported as ModeIrregular, is a link
// that must not be followed. It is a variable so tests can stand in for the operating system.
var irregularIsLink = osIrregularIsLink

// IsLinkAt says whether a file mode (from Lstat or a directory entry) is a link that must not be followed. dir and name
// are joined to the path of the entry (name may be empty when dir is already the full path); the path is only built and
// looked at for a ModeIrregular entry, so an ordinary file or folder costs nothing extra.
//
// A symbolic link (ModeSymlink) is always a link. Since Go 1.23 Windows reports a junction as ModeIrregular and NOT as
// ModeSymlink, so testing ModeSymlink alone lets a junction through (SWP-1123-2, SWP-1126-3). But ModeIrregular also
// covers reparse points that are not links (cloud placeholders, dedup and WOF files) and volume mount folders (a mount
// point whose target is a volume GUID path). Those are real folders and files on this PC, so for ModeIrregular the
// reparse tag and target are read (Windows only; other systems report only ModeSymlink as a link). If they cannot be
// read the entry is treated as a link. Use the mode of an Lstat or of a directory entry, never of a Stat.
func IsLinkAt(m fs.FileMode, dir, name string) bool {
	if m&fs.ModeSymlink != 0 {
		return true
	}
	if m&fs.ModeIrregular == 0 {
		return false
	}
	p := dir
	if name != "" {
		p = filepath.Join(dir, name)
	}
	return irregularIsLink(p)
}

// irregularFilesPossible says whether a plain file can carry ModeIrregular on this system: only on Windows, where a file
// that is a reparse point which is not a link (cloud placeholder, dedup, WOF) is reported that way. It is a variable so
// tests can stand in for the operating system.
var irregularFilesPossible = runtime.GOOS == "windows"

// IsPlainFileAt says whether a file mode (from Lstat, a directory entry or a handle) is an ordinary file that may be
// read: a regular file, or on Windows an irregular entry that is not a link (see IsLinkAt). Symbolic links, junctions,
// folders, devices and every other kind of entry are not plain files.
func IsPlainFileAt(m fs.FileMode, dir, name string) bool {
	if m.IsRegular() {
		return true
	}
	return irregularFilesPossible && m.Type() == fs.ModeIrregular && !IsLinkAt(m, dir, name)
}

// reparseIsLink decides from the raw bytes of an FSCTL_GET_REPARSE_POINT answer (REPARSE_DATA_BUFFER) whether the
// point is a link to follow-and-refuse: a symbolic link, a junction or mount point whose target is not a volume GUID
// path (\??\Volume{...}\), or any other name-surrogate point. A volume mount folder and the points that are not name
// surrogates (cloud placeholders, dedup, WOF) are not links. A buffer that cannot be read is a link.
func reparseIsLink(buf []byte) bool {
	if len(buf) < 8 {
		return true
	}
	tag := binary.LittleEndian.Uint32(buf[0:4])
	switch tag {
	case reparseTagSymlink:
		return true
	case reparseTagMountPoint:
		if len(buf) < 16 {
			return true
		}
		off, n := int(binary.LittleEndian.Uint16(buf[8:10])), int(binary.LittleEndian.Uint16(buf[10:12]))
		if n%2 != 0 || 16+off+n > len(buf) {
			return true
		}
		u := make([]uint16, n/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(buf[16+off+2*i:])
		}
		return !strings.HasPrefix(strings.ToLower(string(utf16.Decode(u))), `\??\volume{`)
	default:
		return tag&reparseNameSurrogate != 0
	}
}
