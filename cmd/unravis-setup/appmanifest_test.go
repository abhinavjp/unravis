package main

import (
	"debug/pe"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The programs that are started as administrator must carry their own manifest: without one Windows uses a <program>.exe.manifest
// lying beside the file, which can name a DLL to load.
func TestElevatedProgramsCarryAnApplicationManifest(t *testing.T) {
	for _, cmd := range []string{"unravis-setup", "unravis-blackbox"} {
		exe := filepath.Join(t.TempDir(), cmd+".exe")
		build := exec.Command("go", "build", "-o", exe, "../"+cmd) //nolint:gosec // G204: fixed package names
		build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", cmd, err, out)
		}
		if m := manifestOf(t, exe); !strings.Contains(m, `level="asInvoker"`) {
			t.Errorf("%s: no asInvoker application manifest (RT_MANIFEST 1): %q", cmd, m)
		}
	}
}

// manifestOf returns the RT_MANIFEST resource with id 1, or "".
func manifestOf(t *testing.T, exe string) string {
	f, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := f.Section(".rsrc")
	if s == nil {
		return ""
	}
	b, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	u32 := func(at uint32) uint32 { return binary.LittleEndian.Uint32(b[at:]) }
	// entry finds id in the directory at off (0: the first entry) and returns where it points, without the directory bit.
	entry := func(off, id uint32) (uint32, bool) {
		n := uint32(binary.LittleEndian.Uint16(b[off+12:])) + uint32(binary.LittleEndian.Uint16(b[off+14:]))
		for i := range n {
			if at := off + 16 + i*8; id == 0 || u32(at) == id {
				return u32(at+4) &^ 0x80000000, true
			}
		}
		return 0, false
	}
	at, ok := entry(0, 24)
	if ok {
		at, ok = entry(at, 1)
	}
	if ok {
		at, ok = entry(at, 0)
	}
	if !ok {
		return ""
	}
	from := u32(at) - s.VirtualAddress
	return string(b[from : from+u32(at+4)])
}
