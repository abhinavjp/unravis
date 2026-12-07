//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/keeperwire"
)

var procServerSessionID = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeServerSessionId")

// realDialAppPipe opens the app's pipe at identification level (the app may learn who this program is, never act as it) and reports
// which process serves it and in which Windows session. It does not decide whether that is acceptable: fetchAppPipe does, before
// anything is sent.
func realDialAppPipe(ctx context.Context, name string) (appPipeConn, error) {
	namep, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return appPipeConn{}, err
	}
	var h windows.Handle
	for {
		h, err = windows.CreateFile(namep, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			break
		}
		// The pipe has one instance: while the app turns another program away it is busy for a moment.
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || ctx.Err() != nil {
			return appPipeConn{}, err
		}
		time.Sleep(50 * time.Millisecond)
	}
	var server uint32
	if err := windows.GetNamedPipeServerProcessId(h, &server); err != nil {
		_ = windows.CloseHandle(h)
		return appPipeConn{}, err
	}
	// The server's session is asked of the pipe, not of its process: this (elevated) account may not be allowed to open the app.
	var session uint32
	if r, _, e := procServerSessionID.Call(uintptr(h), uintptr(unsafe.Pointer(&session))); r == 0 { //nolint:gosec // G103: a local variable, for the duration of this call
		_ = windows.CloseHandle(h)
		return appPipeConn{}, e
	}
	c, err := keeperwire.NewPipeConn(h, false)
	if err != nil {
		_ = windows.CloseHandle(h)
		return appPipeConn{}, err
	}
	return appPipeConn{Conn: c, ServerPID: server, ServerSession: session}, nil
}

// realOwnParent is the process id of the program that started this one (the app, which asked for the permission prompt) and this
// program's own Windows session.
func realOwnParent() (parent, session uint32, err error) {
	self := uint32(os.Getpid())
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return 0, 0, err
	}
	for {
		if e.ProcessID == self {
			parent = e.ParentProcessID
			break
		}
		if err := windows.Process32Next(snap, &e); err != nil {
			return 0, 0, errors.New("this program's parent was not found")
		}
	}
	if err := windows.ProcessIdToSessionId(self, &session); err != nil {
		return 0, 0, err
	}
	if !parentOlderThanSelf(parent) {
		return 0, 0, errors.New("the parent process id belongs to a newer process")
	}
	return parent, session, nil
}

// parentOlderThanSelf guards against a reused process id: the parent that started this program must have been created before it. When the
// parent cannot be opened (this account may not be allowed to) the check cannot be made and is skipped; the pipe's own server process id and
// session are still checked, and the login still only goes to the pinned address on this PC.
func parentOlderThanSelf(parent uint32) bool {
	ph, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, parent)
	if err != nil {
		return true
	}
	defer func() { _ = windows.CloseHandle(ph) }()
	var cp, ep, kp, up, cs, es, ks, us windows.Filetime
	if windows.GetProcessTimes(ph, &cp, &ep, &kp, &up) != nil || windows.GetProcessTimes(windows.CurrentProcess(), &cs, &es, &ks, &us) != nil {
		return true
	}
	return cp.Nanoseconds() <= cs.Nanoseconds()
}
