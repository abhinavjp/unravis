package blackbox

import (
	"encoding/binary"
	"io/fs"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestIsLinkAt(t *testing.T) {
	old := irregularIsLink
	t.Cleanup(func() { irregularIsLink = old })
	var asked []string
	irregularIsLink = func(p string) bool { asked = append(asked, p); return true }
	for _, tc := range []struct {
		name string
		m    fs.FileMode
		want bool
	}{
		{"plain file", 0o644, false},
		{"plain folder", fs.ModeDir | 0o755, false},
		{"symlink", fs.ModeSymlink, true},
		{"junction (Go reports ModeIrregular with ModeDir)", fs.ModeIrregular | fs.ModeDir, true},
		{"other reparse alias", fs.ModeIrregular, true},
	} {
		if got := IsLinkAt(tc.m, "dir", "name"); got != tc.want {
			t.Errorf("%s: IsLinkAt(%v) = %v, want %v", tc.name, tc.m, got, tc.want)
		}
	}
	// Only a ModeIrregular entry is looked at, and with the full path; nothing extra for ordinary entries.
	if len(asked) != 2 || asked[0] != filepath.Join("dir", "name") {
		t.Errorf("irregularIsLink asked about %v", asked)
	}
	irregularIsLink = func(string) bool { return false }
	if IsLinkAt(fs.ModeIrregular|fs.ModeDir, "dir", "") {
		t.Error("an irregular entry the system says is not a link was refused")
	}
}

func reparseBuf(tag uint32, subst string) []byte {
	u := utf16.Encode([]rune(subst))
	b := make([]byte, 16+len(u)*2)
	binary.LittleEndian.PutUint32(b[0:], tag)
	binary.LittleEndian.PutUint16(b[4:], uint16(8+len(u)*2)) //nolint:gosec // test buffer, short
	binary.LittleEndian.PutUint16(b[10:], uint16(len(u)*2))  //nolint:gosec // test buffer, short
	// substitute name length; offset 0
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[16+2*i:], c)
	}
	return b
}

// A volume mount folder (a mount point to a volume GUID) and the points that are not name surrogates are real folders
// and files; symlinks, junctions to a folder and other name surrogates are links; anything unreadable is a link.
func TestReparseIsLink(t *testing.T) {
	for _, tc := range []struct {
		name string
		buf  []byte
		want bool
	}{
		{"symlink", reparseBuf(reparseTagSymlink, `\??\C:\x`), true},
		{"junction to a folder", reparseBuf(reparseTagMountPoint, `\??\C:\Data`), true},
		{"junction to a share path", reparseBuf(reparseTagMountPoint, `\??\UNC\evil\share`), true},
		{"volume mount folder", reparseBuf(reparseTagMountPoint, `\??\Volume{01234567-89ab-cdef-0123-456789abcdef}\`), false},
		{"volume mount folder, upper case", reparseBuf(reparseTagMountPoint, `\??\VOLUME{01234567-89AB-CDEF-0123-456789ABCDEF}\`), false},
		{"cloud placeholder", reparseBuf(0x9000601A, ""), false},
		{"dedup", reparseBuf(0x80000013, ""), false},
		{"wof", reparseBuf(0x80000017, ""), false},
		{"unknown name surrogate", reparseBuf(0xA0000099, ""), true},
		{"too short", []byte{1, 2, 3}, true},
		{"mount point cut short", reparseBuf(reparseTagMountPoint, `\??\Volume{x}\`)[:20], true},
		{"name length past the end", func() []byte {
			b := reparseBuf(reparseTagMountPoint, `\??\Volume{x}\`)
			binary.LittleEndian.PutUint16(b[10:], 60000)
			return b
		}(), true},
	} {
		if got := reparseIsLink(tc.buf); got != tc.want {
			t.Errorf("%s: reparseIsLink = %v, want %v", tc.name, got, tc.want)
		}
	}
}
