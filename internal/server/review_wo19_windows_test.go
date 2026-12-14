package server

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// WO19-F07 on a real Windows volume: the 8.3 short name of a bookkeeping file opens it, but is not a name the job folder lists.
func TestPulledFileShortNameIsRefusedOnWindows(t *testing.T) {
	dir := t.TempDir()
	long := filepath.Join(dir, "u_ex1.log.part")
	if err := os.WriteFile(long, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	from, err := syscall.UTF16PtrFromString(long)
	if err != nil {
		t.Fatal(err)
	}
	const size = syscall.MAX_PATH
	buf := make([]uint16, size)
	n, err := syscall.GetShortPathName(from, &buf[0], size)
	if err != nil || n == 0 || n > size {
		t.Skipf("no short name here: %v", err)
	}
	short := filepath.Base(syscall.UTF16ToString(buf[:n]))
	if strings.EqualFold(short, "u_ex1.log.part") {
		t.Skip("8.3 short names are off on this volume")
	}
	if _, err := os.Lstat(filepath.Join(dir, short)); err != nil {
		t.Fatalf("the short name %q does not open the file: %v", short, err)
	}
	if listedName("windows", dir, short) {
		t.Errorf("the short name %q of a bookkeeping file is served", short)
	}
	if !listedName("windows", dir, "u_ex1.log.part") {
		t.Error("the listed name itself must pass the listing check")
	}
}
