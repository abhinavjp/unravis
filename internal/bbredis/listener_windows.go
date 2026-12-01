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

const loopback = 0x0100007f // 127.0.0.1 as the table stores it

// tcpRowOwnerPID is MIB_TCPROW_OWNER_PID.
type tcpRowOwnerPID struct {
	State, LocalAddr, LocalPort, RemoteAddr, RemotePort, OwningPid uint32
}

// peerPIDs returns the owner of the server end of this very connection: the row whose local end is 127.0.0.1:port and
// whose remote end is 127.0.0.1:localPort (our own end). That names the process that accepted the connection, not
// whoever happens to listen on the port now.
func peerPIDs(port, localPort int) ([]uint32, error) {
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
				row.LocalAddr == loopback && row.RemoteAddr == loopback {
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
	la, ok := c.conn.LocalAddr().(*net.TCPAddr)
	if !ok {
		return ErrUntrustedListener
	}
	pids, err := peerPIDs(port, la.Port)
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
