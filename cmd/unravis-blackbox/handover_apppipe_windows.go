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
	var session uint32
	if err := windows.ProcessIdToSessionId(server, &session); err != nil {
		_ = windows.CloseHandle(h)
		return appPipeConn{}, err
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
	return parent, session, nil
}
