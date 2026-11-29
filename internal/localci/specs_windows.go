//go:build windows

package localci

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

type memoryStatus struct {
	Length        uint32
	Load          uint32
	TotalPhys     uint64
	AvailPhys     uint64
	TotalPage     uint64
	AvailPage     uint64
	TotalVirtual  uint64
	AvailVirtual  uint64
	AvailExtended uint64
}

func totalRAMGb() float64 {
	var m memoryStatus
	m.Length = uint32(unsafe.Sizeof(m))
	p := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	ok, _, _ := p.Call(uintptr(unsafe.Pointer(&m))) //nolint:gosec // Windows API call with a local struct
	if ok == 0 {
		return 0
	}
	return float64(m.TotalPhys) / (1 << 30)
}
