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

// pidTrusted is true for a service account (SYSTEM, LocalService, NetworkService) or a Windows service process (session 0)
// whose file is under a Program Files folder, which only an administrator can write to. A program an ordinary user
// started runs in a user session, so an interpreter under Program Files that a user launched does not pass.
func pidTrusted(pid uint32) bool {
	if pid <= 4 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)

	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err == nil {
		defer tok.Close()
		if u, err := tok.GetTokenUser(); err == nil && u.User.Sid != nil {
			if u.User.Sid.IsWellKnown(windows.WinLocalSystemSid) || u.User.Sid.IsWellKnown(windows.WinLocalServiceSid) ||
				u.User.Sid.IsWellKnown(windows.WinNetworkServiceSid) {
				return true
			}
		}
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(pid, &session); err != nil || session != 0 {
		return false
	}
	var name [windows.MAX_LONG_PATH]uint16
	n := uint32(len(name))
	if err := windows.QueryFullProcessImageName(h, 0, &name[0], &n); err != nil {
		return false
	}
	image := windows.UTF16ToString(name[:n])
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		if dir, err := windows.KnownFolderPath(id, 0); err == nil && pathUnder(image, dir) {
			return true
		}
	}
	return false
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
