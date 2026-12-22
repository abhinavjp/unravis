//go:build windows

package bbredis

import (
	"net"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	afInet                 = 2
	afInet6                = 23
	tcpTableOwnerModuleAll = 8 // TCP_TABLE_OWNER_MODULE_ALL: the rows carry liCreateTimestamp
	errInsufficientBuffer  = 122
	errNotSupported        = 50
)

// extendedTCPTable reads GetExtendedTcpTable(TCP_TABLE_OWNER_MODULE_ALL) for one family into a byte buffer. The table can
// grow between the size call and the read, so the read is retried a few times with a larger buffer (capped).
func extendedTCPTable(af uintptr) ([]byte, error) {
	size := uint32(0)
	for try := 0; try < 5; try++ {
		var buf []byte
		var p unsafe.Pointer
		if size > 0 {
			if size > tcpTableMaxBytes {
				return nil, errTCPTable
			}
			buf = make([]byte, size)
			p = unsafe.Pointer(&buf[0])
		}
		r, _, _ := procGetExtendedTcpTable.Call(uintptr(p), uintptr(unsafe.Pointer(&size)), 0, af, tcpTableOwnerModuleAll, 0) //nolint:gosec // the Windows table call needs raw pointers
		if r == errInsufficientBuffer {
			size += 4096 // the table can grow between the two calls
			continue
		}
		if r != 0 {
			return nil, syscall.Errno(r)
		}
		if int(size) < len(buf) {
			buf = buf[:size]
		}
		return buf, nil
	}
	return nil, errTCPTable
}

// readTCPRows reads the IPv4 and the IPv6 table. Any failure of the IPv4 read, ERROR_NOT_SUPPORTED included (a Windows that
// cannot give the module table, so no socket creation time), is returned and the caller trusts nothing. Once the IPv4 module
// table was read, ERROR_NOT_SUPPORTED for IPv6 means a machine with no IPv6 stack, so no IPv6 socket and an empty table.
// Leaving that table out can only refuse more: a connection whose server end is not in a table read has no row, and no row
// is refused; one IPv4 connection has one server end, so a missing IPv6 row cannot hide a second, foreign owner.
func readTCPRows() ([]tcpConnRow, error) {
	b4, err := extendedTCPTable(afInet)
	if err != nil {
		return nil, err
	}
	rows, err := rowsOfTable4(b4)
	if err != nil {
		return nil, err
	}
	b6, err := extendedTCPTable(afInet6)
	if err == syscall.Errno(errNotSupported) {
		return rows, nil
	}
	if err != nil {
		return nil, err
	}
	r6, err := rowsOfTable6(b6)
	if err != nil {
		return nil, err
	}
	return append(rows, r6...), nil
}

var procEnumServicesStatusEx = windows.NewLazySystemDLL("advapi32.dll").NewProc("EnumServicesStatusExW")

const (
	scEnumProcessInfo  = 0
	serviceWin32       = 0x30 // SERVICE_WIN32: own-process and shared-process services
	serviceUserBits    = 0xC0 // SERVICE_USER_SERVICE (0x40) and SERVICE_USERSERVICE_INSTANCE (0x80)
	serviceStateActive = 1    // SERVICE_ACTIVE
	errMoreData        = 234
)

// enumServiceStatusProcess is ENUM_SERVICE_STATUS_PROCESSW: two name pointers, then SERVICE_STATUS_PROCESS.
type enumServiceStatusProcess struct {
	ServiceName, DisplayName                                                 *uint16
	ServiceType, CurrentState, ControlsAccepted, Win32ExitCode, SpecificExit uint32
	CheckPoint, WaitHint, ProcessID, ServiceFlags                            uint32
}

// activeServicePIDs lists the process IDs of the running Windows services. The service manager is opened for connect and
// enumerate only. Any failure is returned, and the caller then trusts nothing.
func activeServicePIDs() (map[uint32]bool, error) {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(scm)

	var buf []byte
	var needed, returned, resume uint32
	for try := 0; try < 8; try++ {
		var p *byte
		if len(buf) > 0 {
			p = &buf[0]
		}
		resume = 0
		r, _, e := procEnumServicesStatusEx.Call(uintptr(scm), scEnumProcessInfo, serviceWin32, serviceStateActive,
			uintptr(unsafe.Pointer(p)), uintptr(len(buf)), uintptr(unsafe.Pointer(&needed)),
			uintptr(unsafe.Pointer(&returned)), uintptr(unsafe.Pointer(&resume)), 0) //nolint:gosec // the Windows service call needs raw pointers
		if r == 0 {
			if e == syscall.Errno(errMoreData) {
				// `needed` can count only the rows left after a partial page, so at least double the buffer (4 MiB cap).
				size := max(int(needed)+4096, 2*len(buf))
				if size > 4<<20 {
					return nil, ErrUntrustedListener
				}
				buf = make([]byte, size)
				continue
			}
			return nil, e
		}
		return pidsOfRows(buf, returned)
	}
	return nil, ErrUntrustedListener
}

// pidsOfRows reads `returned` rows from the buffer the service manager filled. A buffer shorter than its rows fails closed.
func pidsOfRows(buf []byte, returned uint32) (map[uint32]bool, error) {
	pids := make(map[uint32]bool, returned)
	size := unsafe.Sizeof(enumServiceStatusProcess{})
	for i := uintptr(0); i < uintptr(returned); i++ {
		if (i+1)*size > uintptr(len(buf)) {
			return nil, ErrUntrustedListener
		}
		row := (*enumServiceStatusProcess)(unsafe.Pointer(&buf[i*size])) //nolint:gosec // bounds checked just above
		// A per-user service instance runs under the logged-on user's own token, so it is not a trusted service.
		if row.ProcessID != 0 && row.ServiceType&serviceUserBits == 0 {
			pids[row.ProcessID] = true
		}
	}
	return pids, nil
}

// pidTrustedBefore is the SWP-1126-1 rule for the owner of a server-end row (ownerTrusted, with the Windows calls behind
// the ownerProcess seam): the process runs under a service account (SYSTEM, LocalService, NetworkService) or is the process
// of an active Windows service, which only an administrator can install; it is at least as old as the socket and started
// before notAfter (the dial). A process that cannot be opened is refused.
func pidTrustedBefore(pid uint32, sockCreated uint64, notAfter time.Time) bool {
	return ownerTrusted(pid, sockCreated, notAfter, openOwnerProcess, activeServicePIDs)
}

// winOwner is ownerProcess over a handle opened with PROCESS_QUERY_LIMITED_INFORMATION.
type winOwner struct{ h windows.Handle }

func openOwnerProcess(pid uint32) (ownerProcess, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	return winOwner{h}, nil
}

func (o winOwner) Times() (uint64, bool, error) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(o.h, &created, &exited, &kernel, &user); err != nil {
		return 0, false, err
	}
	var code uint32
	running := windows.GetExitCodeProcess(o.h, &code) == nil && code == stillActive
	if created == (windows.Filetime{}) {
		return 0, running, nil // no creation time: ownerTrusted refuses
	}
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), running, nil
}

func (o winOwner) ServiceAccount() bool { return tokenIsServiceAccount(o.h) }

func (o winOwner) Close() error { return windows.CloseHandle(o.h) }

const stillActive = 259 // STILL_ACTIVE

func tokenIsServiceAccount(h windows.Handle) bool {
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil || u.User.Sid == nil {
		return false
	}
	return u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) || u.User.Sid.IsWellKnown(windows.WinLocalServiceSid) ||
		u.User.Sid.IsWellKnown(windows.WinNetworkServiceSid)
}

// listenerTrusted is the Redis check before AUTH: the owner of the server end of this client's connection (127.0.0.1,
// found in the IPv4 and IPv6 tables) must pass pidTrustedBefore, bounded by the time the dial started.
func listenerTrusted(c *Client, port int) error {
	return redisConnTrustedBy(c, port, readTCPRows, pidTrustedBefore)
}

// ConnTrustedSince says whether the program that accepted conn (a TCP connection to port on this machine, IPv4 or IPv6)
// may be given a secret. The connection's own addresses name the table row, so the check holds for this connection, not
// for the port. dialStart is when the caller began the dial: the owner must have started before it.
func ConnTrustedSince(conn net.Conn, port int, dialStart time.Time) error {
	return connTrustedBy(conn, port, dialStart, readTCPRows, pidTrustedBefore)
}
