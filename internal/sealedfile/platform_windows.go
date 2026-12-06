//go:build windows

package sealedfile

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// waitTimeout is what WaitForSingleObject returns when the wait ran out.
const waitTimeout = 0x102

var (
	crypt32             = syscall.NewLazyDLL("crypt32.dll")
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	cryptProtectData    = crypt32.NewProc("CryptProtectData")
	cryptUnprotectData  = crypt32.NewProc("CryptUnprotectData")
	localFree           = kernel32.NewProc("LocalFree")
	createMutex         = kernel32.NewProc("CreateMutexW")
	waitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	releaseMutex        = kernel32.NewProc("ReleaseMutex")
	closeHandle         = kernel32.NewProc("CloseHandle")
	moveFileEx          = kernel32.NewProc("MoveFileExW")
)

type dataBlob struct {
	Size uint32
	Data *byte
}

// dpapiProtector seals with DPAPI. flags is CRYPTPROTECT_UI_FORBIDDEN (1), plus CRYPTPROTECT_LOCAL_MACHINE (4) for the machine scope.
type dpapiProtector struct{ flags uintptr }

const (
	cryptprotectUIForbidden  = 0x1
	cryptprotectLocalMachine = 0x4
)

// CurrentUser returns a Protector that seals data with Windows DPAPI for the
// current user (never the machine scope).
func CurrentUser() (Protector, error) { return dpapiProtector{flags: cryptprotectUIForbidden}, nil }

// LocalMachine returns a Protector that seals data with Windows DPAPI for this PC: any account on this PC can unseal it, no other PC can.
// It is used only for the shared data folder (cases, hosts, ledger), whose folder ACL decides who may read the files. Saved passwords and
// read keys are never sealed this way: they live in the key keeper, sealed for its own service account.
func LocalMachine() (Protector, error) {
	return dpapiProtector{flags: cryptprotectUIForbidden | cryptprotectLocalMachine}, nil
}

func (p dpapiProtector) Protect(plain []byte) ([]byte, error) {
	return dpapi(true, plain, p.flags)
}

func (p dpapiProtector) Unprotect(ciphertext []byte) ([]byte, error) {
	return dpapi(false, ciphertext, p.flags)
}

func dpapi(protect bool, input []byte, flags uintptr) ([]byte, error) {
	if len(input) == 0 {
		return nil, errors.New("empty DPAPI input")
	}
	in := dataBlob{Size: uint32(len(input)), Data: &input[0]}
	var out dataBlob
	var ok uintptr
	var callErr error
	if protect {
		ok, _, callErr = cryptProtectData.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, flags, uintptr(unsafe.Pointer(&out)))
	} else {
		ok, _, callErr = cryptUnprotectData.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, flags&cryptprotectUIForbidden, uintptr(unsafe.Pointer(&out)))
	}
	runtime.KeepAlive(input)
	if out.Data != nil {
		defer localFree.Call(uintptr(unsafe.Pointer(out.Data)))
	}
	if ok == 0 {
		if !protect && isBadDataError(callErr) {
			return nil, fmt.Errorf("Windows DPAPI operation failed: %w: %w", ErrBadData, callErr)
		}
		return nil, fmt.Errorf("Windows DPAPI operation failed: %w", callErr)
	}
	if out.Data == nil || out.Size == 0 || out.Size > maxBlob {
		return nil, errors.New("Windows DPAPI returned invalid data")
	}
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

// isBadDataError reports whether an Unprotect failure says the bytes cannot be opened by this account (ERROR_INVALID_DATA, ERROR_INVALID_PARAMETER, NTE_BAD_DATA,
// NTE_BAD_KEY_STATE) rather than that the unsealing service could not be reached or used right now.
func isBadDataError(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch uintptr(errno) {
	case 13, 87, 0x80090005, 0x8009000B:
		return true
	}
	return false
}

// lockSDDL is the access list of a machine-wide lock: SYSTEM and Administrators in full; any signed-in account and services may wait on
// it and release it (SYNCHRONIZE | MUTEX_MODIFY_STATE), nothing more.
const mutexModifyState = 0x0001

const lockSDDL = "D:(A;;0x1F0001;;;SY)(A;;0x1F0001;;;BA)(A;;0x100001;;;AU)(A;;0x100001;;;SU)"

// mutexName is the named mutex for a path: per session (Local) for a person's own files, machine-wide (Global) for the shared data
// folder, so two people signed in at once serialise on the same shared file.
func mutexName(canonical string) (name string, global bool) {
	return mutexNameFor(canonical, false)
}

// mutexNameFor is mutexName with the machine-wide name forced: forceGlobal gives the Global name even when this process never named a
// shared root (a one-shot reader of the shared folder that the app locks under that same name).
func mutexNameFor(canonical string, forceGlobal bool) (name string, global bool) {
	if forceGlobal || underShared(canonical) {
		digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(canonical))))
		return `Global\Unravis-` + fmtHex(digest[:16]), true
	}
	digest := sha256.Sum256([]byte(canonical))
	return `Local\APIAuditExplorer-` + fmtHex(digest[:16]), false
}

// Lock takes a named, per-path mutex that also serialises separate processes (and, inside the shared data folder, separate people).
// The caller must call the returned function to release it.
func Lock(path string) (func(), error) {
	release, _, err := lockFor(path, 5000, false)
	return release, err
}

// LockWait is Lock that keeps waiting until ctx ends: it takes the lock in short
// waits and tries again after each one that timed out, so a long holder (an
// import) does not make it give up after 5 s, and a cancelled ctx stops it. Like
// Lock, the release function must be called on the goroutine that took the lock
// (the lock belongs to an OS thread, which this goroutine keeps until release). A wait slice that has started is not interrupted, so it can overrun ctx by up to 250 ms.
func LockWait(ctx context.Context, path string) (func(), error) {
	return lockWaitFor(ctx, path, false)
}

// LockWaitShared is LockWait for a path inside the shared data folder, taken under the machine-wide (Global) name even though this
// process never named the shared root: the app names it (SetSharedRoot) and locks the same path under the same Global name, so the two
// exclude each other. A one-shot reader that does not start the app's storage uses this one. Off Windows it is LockWait.
func LockWaitShared(ctx context.Context, path string) (func(), error) {
	return lockWaitFor(ctx, path, true)
}

func lockWaitFor(ctx context.Context, path string, forceGlobal bool) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		release, timedOut, err := lockFor(path, 250, forceGlobal)
		if err == nil {
			return release, nil
		}
		if !timedOut {
			return nil, err
		}
	}
}

// lockFor is Lock with a wait of its own (in milliseconds); timedOut says the only thing wrong was
// that another holder kept the lock for the whole wait.
func lockFor(path string, waitMS uintptr, forceGlobal bool) (release func(), timedOut bool, err error) {
	canonical, err := filepath.Abs(path)
	if err != nil {
		return nil, false, ErrUnavailable
	}
	mutex, global := mutexNameFor(canonical, forceGlobal)
	name, err := syscall.UTF16PtrFromString(mutex)
	if err != nil {
		return nil, false, ErrUnavailable
	}
	var attrs *windows.SecurityAttributes
	if global {
		sd, err := windows.SecurityDescriptorFromString(lockSDDL)
		if err != nil {
			return nil, false, ErrUnavailable
		}
		attrs = &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	}
	var handle uintptr
	if global {
		// Ask only for what the lock needs (wait and release): the list above grants no more to other accounts.
		h, err := windows.CreateMutexEx(attrs, name, 0, windows.SYNCHRONIZE|mutexModifyState)
		runtime.KeepAlive(attrs)
		if h == 0 {
			return nil, false, fmt.Errorf("%w: the shared folder lock cannot be opened: %v", ErrUnavailable, err)
		}
		handle = uintptr(h)
	} else {
		h, _, callErr := createMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
		if h == 0 {
			return nil, false, callErr
		}
		handle = h
	}
	runtime.LockOSThread()
	result, _, _ := waitForSingleObject.Call(handle, waitMS)
	if result != 0 && result != 0x80 {
		closeHandle.Call(handle)
		runtime.UnlockOSThread()
		return nil, result == waitTimeout, ErrUnavailable
	}
	return func() {
		releaseMutex.Call(handle)
		closeHandle.Call(handle)
		runtime.UnlockOSThread()
	}, false, nil
}

// Replace moves from over to, replacing it, and flushes the move to disk.
func Replace(from, to string) error {
	source, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	destination, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	ok, _, callErr := moveFileEx.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(destination)), 0x1|0x8)
	if ok == 0 {
		return callErr
	}
	return nil
}

// MoveNoReplace renames from to to and refuses, with an error that satisfies errors.Is(err, os.ErrExist), when to already exists. The check
// and the move are one system call (MoveFileEx without MOVEFILE_REPLACE_EXISTING), so nothing can be created at to between a check and the
// move. A file held open without delete sharing makes the move fail with a sharing violation, and from is then left where it was.
func MoveNoReplace(from, to string) error {
	source, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	destination, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	ok, _, callErr := moveFileEx.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(destination)), 0x8)
	if ok == 0 {
		if errno, isErrno := callErr.(syscall.Errno); isErrno && (errno == syscall.ERROR_ALREADY_EXISTS || errno == syscall.ERROR_FILE_EXISTS) {
			return os.ErrExist
		}
		return callErr
	}
	return nil
}

func fmtHex(value []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(value)*2)
	for i, b := range value {
		out[2*i], out[2*i+1] = digits[b>>4], digits[b&15]
	}
	return string(out)
}
