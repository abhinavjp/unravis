//go:build windows

package blackbox

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// BL-1008 P-02: the Windows reader of the services group (services.go). The service manager is opened with the right to
// connect and to list names; each watched service is opened with the right to read its status only, read once and
// closed. Nothing else about a service is ever asked for.

// The group's right constants are Windows' own numbers: each line fails to build if one ever differs.
var (
	_ = [1]struct{}{}[scManagerConnect^windows.SC_MANAGER_CONNECT]
	_ = [1]struct{}{}[scManagerEnumerate^windows.SC_MANAGER_ENUMERATE_SERVICE]
	_ = [1]struct{}{}[serviceQueryStatus^windows.SERVICE_QUERY_STATUS]

	_ = [1]struct{}{}[winErrorInvalidHandle^uintptr(windows.ERROR_INVALID_HANDLE)]
	_ = [1]struct{}{}[winRPCServerUnavailable^uintptr(windows.RPC_S_SERVER_UNAVAILABLE)]
	_ = [1]struct{}{}[winRPCCallFailed^uintptr(windows.RPC_S_CALL_FAILED)]
	_ = [1]struct{}{}[winRPCCallFailedNotStarted^uintptr(windows.RPC_S_CALL_FAILED_DNE)]
)

// serviceRow is one service as the process resolver's listing gives it (resolve_map_windows.go).
type serviceRow struct {
	Name     string
	State    int // SERVICE_STATUS.dwCurrentState
	PID      uint32
	ExitCode uint32
}

// errServicesUnread is "the services could not be listed" (resolve_map_windows.go).
var errServicesUnread = errors.New("blackbox: services cannot be listed")

// winServiceManager is the kept service manager handle.
type winServiceManager struct {
	h      windows.Handle
	name16 map[string]*uint16 // UTF-16 copies of the names read, made once
}

func osOpenServiceManager(access uint32) (serviceManager, error) {
	h, err := windows.OpenSCManager(nil, nil, access)
	if err != nil {
		return nil, err
	}
	return &winServiceManager{h: h, name16: map[string]*uint16{}}, nil
}

// Names lists the installed names through the same listing the recorder's facts use (golang.org/x/sys/windows/svc/mgr
// ListServices on this handle): names only.
func (m *winServiceManager) Names() ([]string, error) {
	return (&mgr.Mgr{Handle: m.h}).ListServices()
}

func (m *winServiceManager) Status(name string, access uint32) (serviceStatus, error) {
	p, ok := m.name16[name]
	if !ok {
		var err error
		if p, err = windows.UTF16PtrFromString(name); err != nil {
			// A name with a NUL in it cannot be asked about: unreadable this round, not "does not exist", which would
			// list every round.
			return serviceStatus{}, fmt.Errorf("blackbox: service name cannot be passed to Windows: %w", err)
		}
		m.name16[name] = p
	}
	s, err := windows.OpenService(m.h, p, access)
	if err != nil {
		return serviceStatus{}, serviceReadErr(err)
	}
	defer func() { _ = windows.CloseServiceHandle(s) }()
	var st windows.SERVICE_STATUS_PROCESS
	var needed uint32
	buf := (*byte)(unsafe.Pointer(&st)) //nolint:gosec // G103: the status struct is the buffer QueryServiceStatusEx fills, with its own size
	if err := windows.QueryServiceStatusEx(s, windows.SC_STATUS_PROCESS_INFO, buf, uint32(unsafe.Sizeof(st)), &needed); err != nil {
		return serviceStatus{}, serviceReadErr(err)
	}
	out := serviceStatus{PID: st.ProcessId, ExitCode: st.Win32ExitCode}
	if st.CurrentState >= windows.SERVICE_STOPPED && st.CurrentState <= windows.SERVICE_PAUSED {
		out.State = uint8(st.CurrentState) // 1 to 7; any other number stays 0, which the tracker reads as unreadable
	}
	return out, nil
}

// serviceReadErr sorts an OpenService or QueryServiceStatusEx error: "does not exist", refused, the service manager
// lost (ERROR_INVALID_HANDLE, RPC_S_SERVER_UNAVAILABLE, RPC_S_CALL_FAILED, RPC_S_CALL_FAILED_DNE: the handle is given
// up), or any other failure, which makes only this service unreadable.
func serviceReadErr(err error) error {
	var code syscall.Errno
	switch {
	case errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST):
		return errServiceAbsent
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return errServiceDenied
	case errors.As(err, &code) && serviceManagerLostCode(uintptr(code)):
		return fmt.Errorf("%w: %w", errServiceManagerLost, err)
	}
	return err
}

func (m *winServiceManager) Close() error { return windows.CloseServiceHandle(m.h) }
