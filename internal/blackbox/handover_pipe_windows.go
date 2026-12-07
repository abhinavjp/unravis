//go:build windows

package blackbox

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/keeperwire"
)

// The one-shot pipe the elevated helper takes a typed login from (see handover_pipe.go). NOT RUN on a clean VM with a real permission
// prompt: the tests in handover_pipe_windows_test.go use the real pipe with a client in the same process.

const (
	// The values of FILE_FLAG_FIRST_PIPE_INSTANCE and PIPE_REJECT_REMOTE_CLIENTS (named here so the build never depends on a library constant).
	fileFlagFirstPipeInstance = 0x00080000
	pipeRejectRemoteClients   = 0x00000008
)

var (
	procDisconnectNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("DisconnectNamedPipe")
	procClientSessionID     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeClientSessionId")
)

// newHandoverPipe makes the pipe. It is listening when this returns, so it exists before the helper is started.
func newHandoverPipe(nonce string, l HandoverLogin) (HandoverPipe, error) {
	doc, err := handoverDocument(nonce, l)
	if err != nil {
		return nil, err
	}
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		wipeBytes(doc)
		return nil, err
	}
	name, err := newHandoverName()
	if err != nil {
		wipeBytes(doc)
		return nil, err
	}
	h, err := createHandoverPipe(name, tu.User.Sid.String())
	if err != nil {
		wipeBytes(doc)
		return nil, err
	}
	return &winHandoverPipe{name: name, nonce: nonce, doc: doc, h: h}, nil
}

// newHandoverName is the pipe name: the prefix and 128 random bits.
func newHandoverName() (string, error) {
	n, err := newNonce() // the same 32 hex digits of randomness; a separate value from the nonce
	if err != nil {
		return "", err
	}
	return HandoverPipePrefix + n, nil
}

// createHandoverPipe makes the first and only instance: byte mode, one instance, remote clients refused, and the access list of
// handoverSDDL.
func createHandoverPipe(name, userSID string) (windows.Handle, error) {
	sd, err := windows.SecurityDescriptorFromString(handoverSDDL(userSID))
	if err != nil {
		return 0, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	namep, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CreateNamedPipe(namep,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|fileFlagFirstPipeInstance,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|pipeRejectRemoteClients,
		1, keeperwire.PipeBuffer, keeperwire.PipeBuffer, 0, sa)
}

type winHandoverPipe struct {
	name  string
	nonce string

	mu     sync.Mutex
	h      windows.Handle // 0 once closed or handed to a conn
	doc    []byte
	served bool
	sent   bool
}

func (p *winHandoverPipe) Delivered() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sent
}

func (p *winHandoverPipe) Name() string { return p.name }

// Serve is the app's side, once. wantPID is the helper process Windows just started.
func (p *winHandoverPipe) Serve(ctx context.Context, helperPID uint32) error {
	p.mu.Lock()
	if p.served || p.h == 0 {
		p.mu.Unlock()
		return errors.New("the private channel was already used or closed")
	}
	p.served = true
	doc := p.doc
	p.mu.Unlock()
	own, err := sessionOfPID(uint32(os.Getpid()))
	if err != nil {
		return err
	}
	l := &winListener{p: p}
	// The client's session is asked of the pipe, not of its process: a helper run under another administrator account cannot be opened
	// by this (standard) account, so a process lookup would turn the real helper away.
	clientSession := func(uint32) (uint32, error) {
		if h := l.handle(); h != 0 {
			return pipeSessionOf(procClientSessionID, h)
		}
		return 0, os.ErrClosed
	}
	err = serveHandover(ctx, l, helperPID, clientSession, own, p.nonce, doc, HandoverDeadline)
	if err == nil {
		p.mu.Lock()
		p.sent = true
		p.mu.Unlock()
	}
	_ = p.Close()
	return err
}

func (p *winHandoverPipe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	wipeBytes(p.doc)
	p.doc = nil
	if p.h != 0 {
		h := p.h
		p.h = 0
		return windows.CloseHandle(h)
	}
	return nil
}

// pipeSessionOf asks the pipe which session its other end runs in. A failure is an error, never session 0.
func pipeSessionOf(proc *windows.LazyProc, h windows.Handle) (uint32, error) {
	var s uint32
	r, _, e := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&s))) //nolint:gosec // G103: a local variable, for the duration of this call
	if r == 0 {
		return 0, e
	}
	return s, nil
}

func sessionOfPID(pid uint32) (uint32, error) {
	var s uint32
	if err := windows.ProcessIdToSessionId(pid, &s); err != nil {
		return 0, err
	}
	return s, nil
}

// winListener is the single pipe instance as serveHandover uses it.
type winListener struct {
	p   *winHandoverPipe
	ev  windows.Handle
	ovl windows.Overlapped
}

func (l *winListener) handle() windows.Handle {
	l.p.mu.Lock()
	defer l.p.mu.Unlock()
	return l.p.h
}

// Accept waits until a client has connected to the pipe, in slices, so ctx and Close are noticed.
func (l *winListener) Accept(ctx context.Context) (uint32, error) {
	h := l.handle()
	if h == 0 {
		return 0, os.ErrClosed
	}
	if l.ev == 0 {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			return 0, err
		}
		l.ev = ev
	}
	_ = windows.ResetEvent(l.ev)
	l.ovl = windows.Overlapped{HEvent: l.ev}
	err := windows.ConnectNamedPipe(h, &l.ovl)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		// connected already (a client may arrive before this call)
	case errors.Is(err, windows.ERROR_IO_PENDING):
		for {
			if ctx.Err() != nil || l.handle() == 0 {
				_ = windows.CancelIoEx(h, &l.ovl)
				var n uint32
				_ = windows.GetOverlappedResult(h, &l.ovl, &n, true)
				if ctx.Err() != nil {
					return 0, ctx.Err()
				}
				return 0, os.ErrClosed
			}
			ev, werr := windows.WaitForSingleObject(l.ev, 200)
			if werr != nil {
				return 0, werr
			}
			if ev == windows.WAIT_OBJECT_0 {
				break
			}
		}
		var n uint32
		if gerr := windows.GetOverlappedResult(h, &l.ovl, &n, false); gerr != nil {
			if errors.Is(gerr, windows.ERROR_NO_DATA) || errors.Is(gerr, windows.ERROR_PIPE_NOT_CONNECTED) {
				return 0, errHandoverRetry
			}
			return 0, gerr
		}
	case errors.Is(err, windows.ERROR_NO_DATA), errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED):
		return 0, errHandoverRetry
	default:
		return 0, err
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(h, &pid); err != nil {
		return 0, errHandoverRetry
	}
	return pid, nil
}

// Reject drops the connected client. The next Accept listens again on the same instance.
func (l *winListener) Reject() {
	if h := l.handle(); h != 0 {
		_, _, _ = procDisconnectNamedPipe.Call(uintptr(h))
	}
}

// Conn turns the connected instance into a conn with deadlines. The pipe object no longer owns the handle: the conn closes it (after
// flushing, so the helper reads all it was sent).
func (l *winListener) Conn() (handoverConn, error) {
	l.p.mu.Lock()
	h := l.p.h
	l.p.h = 0
	l.p.mu.Unlock()
	if h == 0 {
		return nil, os.ErrClosed
	}
	pc, err := keeperwire.NewPipeConn(h, true)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return &flushingConn{PipeConn: pc, h: h}, nil
}

func (l *winListener) Close() error {
	if l.ev != 0 {
		_ = windows.CloseHandle(l.ev)
		l.ev = 0
	}
	return l.p.Close()
}

// flushingConn waits, for a bounded time, until the helper has read what was written, before the handle is closed: closing first can
// throw away data the client has not read yet.
type flushingConn struct {
	*keeperwire.PipeConn
	h    windows.Handle
	once sync.Once
}

func (c *flushingConn) Close() error {
	c.once.Do(func() {
		done := make(chan struct{})
		go func() {
			_ = windows.FlushFileBuffers(c.h)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(HandoverDeadline):
		}
	})
	return c.PipeConn.Close()
}
