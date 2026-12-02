//go:build windows

package bbredis

import (
	"net"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	afInet                = 2
	tcpTableOwnerPidAll   = 5
	tcpEstablished        = 5
	errInsufficientBuffer = 122
)

// portOf turns a port in network byte order into a number.
func portOf(p uint32) int { return int(p&0xff)<<8 | int(p>>8&0xff) }

// tableAddr is an IPv4 address as the table stores it (the four bytes read as a little-endian number).
func tableAddr(ip net.IP) (uint32, bool) {
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}
	return uint32(v4[0]) | uint32(v4[1])<<8 | uint32(v4[2])<<16 | uint32(v4[3])<<24, true
}

// tcpRowOwnerPID is MIB_TCPROW_OWNER_PID.
type tcpRowOwnerPID struct {
	State, LocalAddr, LocalPort, RemoteAddr, RemotePort, OwningPid uint32
}

// peerPIDs returns the owner of the server end of this very connection: the row whose local end is server:port and
// whose remote end is ours (client:localPort). That names the process that accepted the connection, not whoever
// happens to listen on the port now.
func peerPIDs(server, client uint32, port, localPort int) ([]uint32, error) {
	size := uint32(0)
	for try := 0; try < 5; try++ {
		var buf []byte
		var p unsafe.Pointer
		if size > 0 {
			buf = make([]byte, size)
			p = unsafe.Pointer(&buf[0])
		}
		r, _, _ := procGetExtendedTcpTable.Call(uintptr(p), uintptr(unsafe.Pointer(&size)), 0, afInet, tcpTableOwnerPidAll, 0) //nolint:gosec // the Windows table call needs raw pointers
		if r == errInsufficientBuffer {
			size += 4096 // the table can grow between the two calls
			continue
		}
		if r != 0 {
			return nil, syscall.Errno(r)
		}
		if len(buf) < 4 {
			return nil, ErrUntrustedListener
		}
		n := int(*(*uint32)(p))
		const rowSize = 24
		if n < 0 || 4+n*rowSize > len(buf) {
			return nil, ErrUntrustedListener
		}
		var pids []uint32
		for i := 0; i < n; i++ {
			row := (*tcpRowOwnerPID)(unsafe.Add(p, 4+i*rowSize))
			if row.State == tcpEstablished && portOf(row.LocalPort) == port && portOf(row.RemotePort) == localPort &&
				row.LocalAddr == server && row.RemoteAddr == client {
				pids = append(pids, row.OwningPid)
			}
		}
		return pids, nil
	}
	return nil, ErrUntrustedListener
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

// pidTrusted is true when the process runs under a service account (SYSTEM, LocalService, NetworkService) or is the
// process of an active Windows service, which only an administrator can install. Where the file lives and which session
// the process is in prove nothing: a user can run an installed interpreter from a session-0 logon. If the services cannot
// be listed the process is not trusted.
func pidTrusted(pid uint32) bool {
	if pid <= 4 {
		return false
	}
	return trustDecision(tokenIsServiceAccount(pid), pid, activeServicePIDs)
}

func tokenIsServiceAccount(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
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

func listenerTrusted(c *Client, port int) error {
	if c == nil || c.conn == nil {
		return ErrUntrustedListener
	}
	return ConnTrusted(c.conn, port)
}

// ConnTrusted says whether the program that accepted conn (an IPv4 connection to port on this PC) may be given a
// secret. The connection's own addresses name the table row, so the check holds for this connection, not for the port.
func ConnTrusted(conn net.Conn, port int) error {
	if conn == nil {
		return ErrUntrustedListener
	}
	la, lok := conn.LocalAddr().(*net.TCPAddr)
	ra, rok := conn.RemoteAddr().(*net.TCPAddr)
	if !lok || !rok {
		return ErrUntrustedListener
	}
	client, cok := tableAddr(la.IP)
	server, sok := tableAddr(ra.IP)
	if !cok || !sok || ra.Port != port {
		return ErrUntrustedListener // IPv6 or an address that does not parse: no row can be matched
	}
	pids, err := peerPIDs(server, client, port, la.Port)
	if err != nil || len(pids) == 0 {
		return ErrUntrustedListener // no row for this connection, or the table could not be read: send nothing
	}
	for _, pid := range pids {
		if !pidTrusted(pid) {
			return ErrUntrustedListener
		}
	}
	return nil
}
