//go:build windows

package bbredis

import (
	"errors"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ConnTrustedSinceNoAdmin is ConnTrustedSince for a program that may run without administrator rights (BL-1520). An owner
// that passes the normal rule passes; one whose process cannot be opened passes only as a running installed service.
func ConnTrustedSinceNoAdmin(conn net.Conn, port int, dialStart time.Time) error {
	return connTrustedBy(conn, port, dialStart, readTCPRows, func(pid uint32, sockCreated uint64, notAfter time.Time) bool {
		return pidTrustedBefore(pid, sockCreated, notAfter) || listedTrusted(pid, sockCreated, notAfter, listedProcess, activeServicePIDs)
	})
}

// listedProcess reads one process's creation time from the system process list, which needs no rights on that process.
func listedProcess(pid uint32) (created uint64, running bool, err error) {
	size := uint32(512 << 10)
	for try := 0; try < 6; try++ {
		buf := make([]byte, size)
		var needed uint32
		err = windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &needed) //nolint:gosec // the Windows call needs a raw pointer
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			if size = max(needed+64<<10, 2*size); size > 32<<20 {
				break
			}
			continue
		}
		if err != nil {
			return 0, false, err
		}
		for off := uintptr(0); off+unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{}) <= uintptr(len(buf)); {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&buf[off])) //nolint:gosec // bounds checked just above
			if p.UniqueProcessID == uintptr(pid) {
				return uint64(p.CreateTime), p.NumberOfThreads > 0, nil //nolint:gosec // a FILETIME is positive
			}
			if p.NextEntryOffset == 0 {
				break
			}
			off += uintptr(p.NextEntryOffset)
		}
		break
	}
	return 0, false, errProcessGone
}
