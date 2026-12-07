package winprobe

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const DetachedFlags = windows.CREATE_NO_WINDOW | windows.DETACHED_PROCESS

// OpenShared allows the recorder to append, rotate, and delete while the
// reader holds the original file handle.
func OpenShared(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

const (
	slotAccess    = windows.SYNCHRONIZE | 0x0002 // SEMAPHORE_MODIFY_STATE
	mutexAccess   = windows.SYNCHRONIZE | 0x0001 // MUTEX_MODIFY_STATE (a different bit from the semaphore's)
	slotSDDL      = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x100002;;;AU)"
	mutexSlotSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x100001;;;AU)"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var createSemaphoreEx = kernel32.NewProc("CreateSemaphoreExW")
var openSemaphore = kernel32.NewProc("OpenSemaphoreW")
var releaseSemaphore = kernel32.NewProc("ReleaseSemaphore")

func OpenSemaphore(name string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	h, _, callErr := openSemaphore.Call(slotAccess, 0, uintptr(unsafe.Pointer(p))) //nolint:gosec // G103: Win32 API call needs a pointer to a local struct
	if h != 0 {
		return windows.Handle(h), nil
	}
	if !errors.Is(callErr, windows.ERROR_FILE_NOT_FOUND) {
		return 0, fmt.Errorf("open semaphore: %w", callErr)
	}
	sa, err := slotAttributes()
	if err != nil {
		return 0, err
	}
	h, _, callErr = createSemaphoreEx.Call(uintptr(unsafe.Pointer(sa)), 2, 2, uintptr(unsafe.Pointer(p)), 0, slotAccess) //nolint:gosec // G103: Win32 API call needs a pointer to a local struct
	if h != 0 {
		return windows.Handle(h), nil
	}
	return 0, fmt.Errorf("create semaphore: %w", callErr)
}

func ReleaseSemaphore(h windows.Handle) error {
	ok, _, err := releaseSemaphore.Call(uintptr(h), 1, 0)
	if ok == 0 {
		return err
	}
	return nil
}

func OpenSlots(prefix string) ([]windows.Handle, error) {
	sa, err := attributes(mutexSlotSDDL)
	if err != nil {
		return nil, err
	}
	var slots []windows.Handle
	for i := range 2 {
		name, err := windows.UTF16PtrFromString(fmt.Sprintf("%s-%d", prefix, i))
		if err == nil {
			var h windows.Handle
			h, err = windows.OpenMutex(mutexAccess, false, name)
			if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				h, err = windows.CreateMutexEx(sa, name, 0, mutexAccess)
			}
			if h != 0 { // A valid handle can also come with ERROR_ALREADY_EXISTS.
				slots = append(slots, h)
				continue
			}
		}
		for _, h := range slots {
			_ = windows.CloseHandle(h)
		}
		return nil, fmt.Errorf("open or create mutex slot %d: %w", i, err)
	}
	return slots, nil
}

func slotAttributes() (*windows.SecurityAttributes, error) { return attributes(slotSDDL) }

func attributes(sddl string) (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}, nil
}
