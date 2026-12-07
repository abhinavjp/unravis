//go:build windows

package blackbox

import (
	"runtime"
	"strings"

	"golang.org/x/sys/windows"
)

// OSShares reads real shares and folders with GetDiskFreeSpaceEx.
type OSShares struct{}

// Read asks Windows for the space of the path. It blocks for as long as Windows takes: the caller runs it on its own goroutine
// (shareWatch) and never gives it a timeout. A UNC root needs its trailing backslash.
func (OSShares) Read(path string) (DiskInfo, error) {
	if !strings.HasSuffix(path, `\`) {
		path += `\`
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return DiskInfo{}, err
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		return DiskInfo{}, err
	}
	return DiskInfo{Free: free, Total: total}, nil
}

// threadModeBackgroundBegin is THREAD_MODE_BACKGROUND_BEGIN: lowest CPU, I/O and memory priority for this thread.
const threadModeBackgroundBegin = 0x00010000

var procSetThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")

// runLowPriority runs f on a thread at background priority. The goroutine is locked to its thread and never unlocks: when it
// ends, Go discards the thread, so the low priority can never leak onto the threads other goroutines use.
func runLowPriority(f func()) {
	runtime.LockOSThread()
	h, err := windows.GetCurrentThread()
	if err == nil {
		_, _, _ = procSetThreadPriority.Call(uintptr(h), threadModeBackgroundBegin)
	}
	f()
}
