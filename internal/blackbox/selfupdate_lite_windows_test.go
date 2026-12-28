package blackbox

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A Lite that Windows holds open (as a running program is) cannot be replaced; it is replaced once it is let go.
func TestBL617AnOpenLiteIsLeftAloneOnWindows(t *testing.T) {
	r := newLiteRig(t)
	r.publish(newLite(), nil)
	r.install("old lite")
	name, err := syscall.UTF16PtrFromString(filepath.Join(r.prog, liteProgramName))
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.check("old lite")
	if err := syscall.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	r.check("new lite")
}
