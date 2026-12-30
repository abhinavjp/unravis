//go:build windows

package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetLastInputInfo = windows.NewLazySystemDLL("user32.dll").NewProc("GetLastInputInfo")
	procGetTickCount     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
)

// userIdleFor is how long this session has had no keyboard or mouse input; 0 when Windows will not say.
func userIdleFor() time.Duration {
	info := struct{ size, tick uint32 }{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 { //nolint:gosec // the API fills this struct
		return 0
	}
	now, _, _ := procGetTickCount.Call()
	// Both are 32 bit tick counts, so the subtraction stays right across the wrap.
	return time.Duration(uint32(now)-info.tick) * time.Millisecond //nolint:gosec // a tick count
}
