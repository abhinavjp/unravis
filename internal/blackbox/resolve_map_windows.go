//go:build windows

package blackbox

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Reuses the lazy pdh.dll (extras_windows.go), pdhMoreData (pdh_windows.go)
// and procPdhEnumObjects (sqlhost_windows.go); only the items proc is new.
var procPdhEnumObjectItems = pdh.NewProc("PdhEnumObjectItemsW")

const pdhDetailWizard = 400 // PERF_DETAIL_WIZARD: enumerate every detail level

// enumW3WPInstances lists the W3SVC_W3WP counter instances ("<PID>_<AppPool>").
// The PDH object cache is refreshed FIRST (PdhEnumObjectsW, bRefresh=TRUE):
// per MSDN, PdhEnumObjectItemsW otherwise returns a stale cached list, so a
// recycled pool's old <PID>_<Pool> instance could mis-target a reused PID.
// Only instance names are kept; no process is opened, no command line is read.
func enumW3WPInstances() ([]string, error) {
	if err := pdh.Load(); err != nil {
		return nil, err
	}
	if err := refreshW3WPObjects(); err != nil {
		return nil, err
	}
	return enumW3WPItems()
}

// The two PDH steps are seams so tests can fake them without live counters.
var (
	refreshW3WPObjects = refreshW3WPObjectCache
	enumW3WPItems      = enumW3WPObjectItems
)

// refreshW3WPObjectCache rebuilds the PDH object cache (all objects, including
// W3SVC_W3WP) via PdhEnumObjectsW: the size call refreshes (bRefresh=TRUE), the
// buffered call reads that fresh cache (bRefresh=FALSE), the same pattern the
// sqlhost group uses. A second refresh doubled the cost for nothing: measured on
// a dev PC the pair (1,1) took about 258 ms against about 144 ms for (1,0).
// The object list itself is discarded; only the refresh side effect is wanted.
// NOT verified against a live IIS host (see docs/blackbox/RESOLVE-COST.md).
func refreshW3WPObjectCache() error {
	var n uint32
	r, _, _ := procPdhEnumObjects.Call(0, 0, 0, uintptr(unsafe.Pointer(&n)), pdhDetailWizard, 1)
	if r != 0 && r != pdhMoreData {
		return fmt.Errorf("PdhEnumObjectsW: 0x%x", r)
	}
	if n == 0 {
		return nil
	}
	buf := make([]uint16, n)
	r, _, _ = procPdhEnumObjects.Call(0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), pdhDetailWizard, 0) //nolint:gosec // syscall argument: the buffer was just made and outlives the call
	if r != 0 {
		return fmt.Errorf("PdhEnumObjectsW: 0x%x", r)
	}
	return nil
}

// enumW3WPObjectItems lists the instances via PdhEnumObjectItemsW: one size
// call, one buffered call. The caller refreshes the object cache first.
func enumW3WPObjectItems() ([]string, error) {
	obj, err := windows.UTF16PtrFromString("W3SVC_W3WP")
	if err != nil {
		return nil, err
	}
	var nCounters, nInst uint32
	r, _, _ := procPdhEnumObjectItems.Call(0, 0, uintptr(unsafe.Pointer(obj)),
		0, uintptr(unsafe.Pointer(&nCounters)), 0, uintptr(unsafe.Pointer(&nInst)), pdhDetailWizard, 0)
	if r != 0 && r != pdhMoreData {
		return nil, fmt.Errorf("PdhEnumObjectItemsW: 0x%x", r)
	}
	if nInst == 0 {
		return nil, nil
	}
	inst := make([]uint16, nInst)
	var cPtr uintptr
	var counters []uint16
	if nCounters > 0 {
		counters = make([]uint16, nCounters)
		cPtr = uintptr(unsafe.Pointer(&counters[0]))
	}
	r, _, _ = procPdhEnumObjectItems.Call(0, 0, uintptr(unsafe.Pointer(obj)),
		cPtr, uintptr(unsafe.Pointer(&nCounters)), uintptr(unsafe.Pointer(&inst[0])),
		uintptr(unsafe.Pointer(&nInst)), pdhDetailWizard, 0)
	if r != 0 {
		return nil, fmt.Errorf("PdhEnumObjectItemsW: 0x%x", r)
	}
	var out []string // multi-string: NUL-separated names, double NUL at the end
	for start, i := 0, 0; i < int(nInst); i++ {
		if inst[i] == 0 {
			if i > start {
				out = append(out, windows.UTF16ToString(inst[start:i]))
			}
			start = i + 1
		}
	}
	return out, nil
}

// enumServiceProcs lists RUNNING win32 services with their PIDs. Only names and PIDs are read — never binary paths or
// command lines.
func enumServiceProcs() ([]svcProc, error) {
	var out []svcProc
	err := enumServiceRows(func(r serviceRow) {
		if r.State == windows.SERVICE_RUNNING && r.PID != 0 {
			out = append(out, svcProc{name: r.Name, pid: r.PID})
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

var serviceEnumBuffers = sync.Pool{New: func() any { b := make([]byte, 64<<10); return &b }}

// enumServiceRows visits every win32 service with its state and process id via EnumServicesStatusEx (winenv_windows.go
// pattern).
func enumServiceRows(visit func(serviceRow)) error {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	var resume uint32
	// The buffer is reused: the services group lists every sample, and 64 KiB a round was most of its cost.
	held := serviceEnumBuffers.Get().(*[]byte)
	buf := *held
	defer func() { *held = buf; serviceEnumBuffers.Put(held) }()
	for {
		var needed, returned uint32
		err := windows.EnumServicesStatusEx(m, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32,
			windows.SERVICE_STATE_ALL, &buf[0], uint32(len(buf)), &needed, &returned, &resume, nil)
		if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
			return err
		}
		if returned > 0 {
			entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), int(returned))
			for _, e := range entries {
				visit(serviceRow{Name: serviceName(e.ServiceName), State: int(e.ServiceStatusProcess.CurrentState), PID: e.ServiceStatusProcess.ProcessId, ExitCode: e.ServiceStatusProcess.Win32ExitCode})
			}
		}
		runtime.KeepAlive(buf)
		if err == nil {
			return nil
		}
		if returned == 0 && needed > uint32(len(buf)) {
			buf = make([]byte, needed) // buffer too small for even one entry
		}
	}
}

// serviceListed is how many rows the last listing had, so the next one allocates its slice once.
var serviceListed atomic.Int64

// Service names hardly ever change, so each is converted once: a listing every sample would otherwise allocate a string
// per installed service every time.
var (
	serviceNamesMu sync.Mutex
	serviceNames   = map[string]string{} // keyed by the UTF-16 bytes
)

const serviceNamesMax = 4096

func serviceName(p *uint16) string {
	n := 0
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; ptr = unsafe.Add(ptr, 2) { //nolint:gosec // walks a NUL-terminated name the service manager returned
		n++
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(p)), n*2) //nolint:gosec // the n characters just counted, inside the same string
	serviceNamesMu.Lock()
	defer serviceNamesMu.Unlock()
	if name, ok := serviceNames[string(raw)]; ok {
		return name
	}
	if len(serviceNames) >= serviceNamesMax {
		clear(serviceNames)
	}
	name := windows.UTF16PtrToString(p)
	serviceNames[string(raw)] = name
	return name
}

// osServiceRows is the Windows reader of the services group.
func osServiceRows() ([]serviceRow, error) {
	out := make([]serviceRow, 0, serviceListed.Load()+8)
	if err := enumServiceRows(func(r serviceRow) { out = append(out, r) }); err != nil {
		return nil, errServicesUnread
	}
	serviceListed.Store(int64(len(out)))
	return out, nil
}
