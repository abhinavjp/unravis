//go:build windows

package blackbox

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi          = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetTcpTable2  = iphlpapi.NewProc("GetTcpTable2")
	procGetTcp6Table2 = iphlpapi.NewProc("GetTcp6Table2")
)

// tcpTableCounts snapshots the TCP table via GetTcpTable2 and counts rows by
// dwState. The raw buffer goes straight to tcpStateCountsFromTable and
// tcpOwnersFromTable, which read only the state and owning-pid DWORDs (and, for
// tcpTableCountsIn with a range, compare the local port):
// addresses and ports are never copied into any struct. No handle is held between calls; no goroutine. The byte
// ceiling is checked BEFORE allocation and retries are bounded (W6-03) by
// tcpTableSnapshot; the native calls are the injected seams below.
func tcpTableCounts() (tcpStates, error) { return tcpTableCountsIn(portRange{}) }

func tcpTableCountsIn(rng portRange) (tcpStates, error) {
	if err := iphlpapi.Load(); err != nil {
		return tcpStates{}, err
	}
	return tcpTableSnapshotIn(tcpNativeSize, tcpNativeRead, rng)
}

// tcp6TimeWaitCount counts the TIME_WAIT rows of the IPv6 table (GetTcp6Table2).
func tcp6TimeWaitCount() (uint32, bool, error) {
	if err := procGetTcp6Table2.Find(); err != nil {
		return 0, false, err
	}
	return tcp6TimeWait(
		func() (uint32, error) { return tableSize(procGetTcp6Table2) },
		func(b []byte) (uint32, error) { return tableRead(procGetTcp6Table2, b) })
}

// tcpNativeSize asks GetTcpTable2 for the table's byte size (no allocation).
func tcpNativeSize() (uint32, error) { return tableSize(procGetTcpTable2) }

func tableSize(proc *windows.LazyProc) (uint32, error) {
	var size uint32
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0) //nolint:gosec // G103: a syscall argument, alive for the call
	if r != 0 && r != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
		return 0, errTCPTableUnreadable
	}
	return size, nil
}

// tcpNativeRead fills buf with the table. A too-small buffer (the table grew)
// is errTCPTableGrew so the snapshot helper retries within its bound.
func tcpNativeRead(buf []byte) (uint32, error) { return tableRead(procGetTcpTable2, buf) }

func tableRead(proc *windows.LazyProc, buf []byte) (uint32, error) {
	size := uint32(len(buf))
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0) //nolint:gosec // G103: a syscall argument, alive for the call
	if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
		return 0, errTCPTableGrew
	}
	if r != 0 {
		return 0, errTCPTableUnreadable
	}
	return size, nil
}
