//go:build windows

package localci

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var globalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// ReadMemory is the free and total physical memory and the share of the commit limit in use.
func ReadMemory() (free, total uint64, commitPct int, ok bool) {
	var s struct {
		length, load                                   uint32
		totalPhys, availPhys, totalCommit, availCommit uint64
		totalVirtual, availVirtual, availExtended      uint64
	}
	s.length = uint32(unsafe.Sizeof(s))
	if r, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&s))); r == 0 || s.totalCommit == 0 { //nolint:gosec // the size is given in length
		return 0, 0, 0, false
	}
	return s.availPhys, s.totalPhys, int((s.totalCommit - s.availCommit) * 100 / s.totalCommit), true
}
