//go:build windows

package cmdtree

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// callerInfo says who ran this process and what started it, for the audit line of an ops call: the SID of the user of the process
// token (Salt runs the reader as S-1-5-18) and the full image path of the parent process. It reads, never writes, and never panics:
// anything it cannot learn is "unknown".
func callerInfo() (sid string, parentImage string) {
	// Each half has its own guard, so a panic reading the parent never throws away a SID already read (the SID decides whether the
	// per-user logs are refused).
	return guarded(tokenUserSID), guarded(parentImagePath)
}

// guarded runs read and answers "unknown" if it panics.
func guarded(read func() string) (out string) {
	defer func() {
		if recover() != nil {
			out = "unknown"
		}
	}()
	return read()
}

func tokenUserSID() string {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &tok); err != nil {
		return "unknown"
	}
	defer func() { _ = tok.Close() }()
	u, err := tok.GetTokenUser()
	if err != nil || u == nil || u.User.Sid == nil {
		return "unknown"
	}
	return u.User.Sid.String()
}

// parentImagePath finds the parent process id in a Toolhelp snapshot, opens that process with the least right that allows the image
// name, and checks that it is older than this process (a parent id that has been reused by a newer process is not the parent).
func parentImagePath() string {
	ppid := parentOf(uint32(os.Getpid())) //nolint:gosec // G115: process ids are positive and fit in 32 bits
	if ppid == 0 {
		return "unknown"
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, ppid)
	if err != nil {
		return "unknown"
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var pc, pe, px, pk, mc, me, mx, mk windows.Filetime
	if windows.GetProcessTimes(h, &pc, &pe, &px, &pk) != nil || windows.GetProcessTimes(windows.CurrentProcess(), &mc, &me, &mx, &mk) != nil {
		return "unknown"
	}
	if pc.Nanoseconds() >= mc.Nanoseconds() {
		return "unknown"
	}
	buf := make([]uint16, 32768) // the longest path Windows has
	n := uint32(len(buf))        //nolint:gosec // G115: buffer length is the fixed 32768 elements
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil || n == 0 || int(n) > len(buf) {
		return "unknown"
	}
	return windows.UTF16ToString(buf[:n])
}

func parentOf(pid uint32) uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == pid {
			return e.ParentProcessID
		}
	}
	return 0
}
