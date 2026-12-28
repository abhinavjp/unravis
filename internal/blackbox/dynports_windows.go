//go:build windows

package blackbox

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The dynamic port range has no documented Win32 call and no registry value at the default, so it is read from the
// documented WMI class MSFT_NetTCPSetting (Root\StandardCimv2) with an in-process COM query: no child process. WMI runs its
// provider in its own host process.

var (
	ole32                 = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procCoSetProxyBlanket = ole32.NewProc("CoSetProxyBlanket")
	oleaut32              = windows.NewLazySystemDLL("oleaut32.dll")
	procSysAllocString    = oleaut32.NewProc("SysAllocString")
	procSysFreeString     = oleaut32.NewProc("SysFreeString")
	procVariantClear      = oleaut32.NewProc("VariantClear")

	clsidWbemLocator = windows.GUID{Data1: 0x4590F811, Data2: 0x1D3A, Data3: 0x11D0, Data4: [8]byte{0x89, 0x1F, 0x00, 0xAA, 0x00, 0x4B, 0x2E, 0x24}}
	iidIWbemLocator  = windows.GUID{Data1: 0xDC12A687, Data2: 0x737F, Data3: 0x11CF, Data4: [8]byte{0x88, 0x4D, 0x00, 0xAA, 0x00, 0x4B, 0x2E, 0x24}}
)

const (
	portRangeQuery = "SELECT DynamicPortRangeStartPort, DynamicPortRangeNumberOfPorts FROM MSFT_NetTCPSetting"

	clsctxInprocServer = 0x1
	// wbemConnectMaxWait makes ConnectServer return within about two minutes when WMI is broken.
	wbemConnectMaxWait = 0x80
	// wbemQueryFlags: forward only, return immediately (the wait is then in Next, which takes a timeout).
	wbemQueryFlags   = 0x20 | 0x10
	wbemNextWaitMs   = 10000
	wbemSFalse       = 1
	wbemSTimedOut    = 0x40004
	maxTCPSettingRow = 32

	// Vtable slots (wbemcli.h).
	slotRelease       = 2
	slotConnectServer = 3
	slotExecQuery     = 20
	slotEnumNext      = 4
	slotObjectGet     = 4

	vtI2, vtI4, vtUI2, vtUI4 = 2, 3, 18, 19
)

// comObject is any COM interface: a pointer to its vtable.
type comObject struct{ vtbl *[32]uintptr }

// call runs one method. The pragma keeps every pointer passed as a uintptr on the heap and alive during the call, as
// windows.LazyProc.Call does: without it a stack growth could move an out parameter under COM.
//
//go:uintptrescapes
func (o *comObject) call(slot int, args ...uintptr) uint32 {
	r, _, _ := syscall.SyscallN(o.vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...) //nolint:gosec // G103: a syscall argument, alive for the call
	return uint32(r)                                                                                     //nolint:gosec // an HRESULT is 32 bits
}

func (o *comObject) release() {
	if o != nil {
		o.call(slotRelease)
	}
}

// blanket sets the call security of a WMI proxy: packet privacy, impersonate. It is per proxy, so the process-wide COM
// security of the recorder is not touched.
func (o *comObject) blanket() uint32 {
	const authnWinNT, authzNone, levelPktPrivacy, impImpersonate = 10, 0, 6, 3
	r, _, _ := procCoSetProxyBlanket.Call(uintptr(unsafe.Pointer(o)), authnWinNT, authzNone, 0, levelPktPrivacy, impImpersonate, 0, 0) //nolint:gosec // G103: a syscall argument, alive for the call
	return uint32(r)                                                                                                                   //nolint:gosec // an HRESULT is 32 bits
}

// variant is a VARIANT, at least as large as the native one on 32 and 64 bit.
type variant struct {
	vt  uint16
	_   [3]uint16
	val uint64
	_   uintptr
}

// number reads the integer forms WMI uses for a uint16 property. ok is false for NULL and any other type.
func (v *variant) number() (uint32, bool) {
	switch v.vt {
	case vtI2, vtUI2:
		return uint32(uint16(v.val)), true //nolint:gosec // the low 16 bits are the value
	case vtI4, vtUI4:
		return uint32(v.val), true //nolint:gosec // the low 32 bits are the value
	default:
		return 0, false
	}
}

func failed(hr uint32) bool { return hr&0x80000000 != 0 }

// noRangeOf turns an HRESULT into a fixed word.
func noRangeOf(hr uint32) string {
	switch hr {
	case 0x80041003, 0x80070005: // WBEM_E_ACCESS_DENIED, E_ACCESSDENIED
		return noRangeDenied
	case 0x8004100E, 0x80041010, 0x80041017: // invalid namespace, class or query: an older Windows
		return noRangeUnsupported
	case 0x80070422, 0x800706BA, 0x800706BF, 0x80080005, 0x80041033, 0x80041014, 0x80041015: // disabled, RPC down, start or transport failed, shutting down
		return noRangeWMIDown
	default:
		return noRangeFailed
	}
}

// bstr allocates a BSTR of a fixed text; the caller frees it.
func bstr(s string) uintptr {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return 0
	}
	b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(p))) //nolint:gosec // G103: a syscall argument, alive for the call
	return b
}

// readDynamicPortRange runs the query on a thread of its own apartment and leaves nothing behind: every interface is
// released and the apartment closed before the thread goes back to the runtime. portRangeReader keeps it single flight.
func readDynamicPortRange() (portRange, string) {
	for _, p := range []*windows.LazyProc{procCoCreateInstance, procCoSetProxyBlanket, procSysAllocString, procSysFreeString, procVariantClear} {
		if p.Find() != nil {
			return portRange{}, noRangeUnsupported
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE (already initialized) comes back as an error value too, and must be balanced as well.
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err == nil || err == syscall.Errno(wbemSFalse) { //nolint:errorlint // a plain Errno
		defer windows.CoUninitialize()
	} else {
		return portRange{}, noRangeFailed
	}
	rows, hr := queryPortRanges()
	if hr == wbemSTimedOut {
		return portRange{}, noRangeTimeout
	}
	if failed(hr) {
		return portRange{}, noRangeOf(hr)
	}
	return agreedRange(rows)
}

func queryPortRanges() ([]portRange, uint32) {
	var loc, svc, enum *comObject
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidWbemLocator)), 0, clsctxInprocServer, //nolint:gosec // G103: a syscall argument, alive for the call
		uintptr(unsafe.Pointer(&iidIWbemLocator)), uintptr(unsafe.Pointer(&loc))) //nolint:gosec // G103: a syscall argument, alive for the call
	if hr := uint32(r); failed(hr) || loc == nil { //nolint:gosec // an HRESULT is 32 bits
		return nil, hr | 0x80000000
	}
	defer loc.release()

	ns, lang, query := bstr(`ROOT\StandardCimv2`), bstr("WQL"), bstr(portRangeQuery)
	defer func() {
		for _, b := range []uintptr{ns, lang, query} {
			_, _, _ = procSysFreeString.Call(b)
		}
	}()
	if ns == 0 || lang == 0 || query == 0 {
		return nil, 0x8007000E // E_OUTOFMEMORY
	}
	if hr := loc.call(slotConnectServer, ns, 0, 0, 0, wbemConnectMaxWait, 0, 0, uintptr(unsafe.Pointer(&svc))); failed(hr) || svc == nil { //nolint:gosec // G103: a syscall argument, alive for the call
		return nil, hr | 0x80000000
	}
	defer svc.release()
	if hr := svc.blanket(); failed(hr) {
		return nil, hr
	}
	if hr := svc.call(slotExecQuery, lang, query, wbemQueryFlags, 0, uintptr(unsafe.Pointer(&enum))); failed(hr) || enum == nil { //nolint:gosec // G103: a syscall argument, alive for the call
		return nil, hr | 0x80000000
	}
	defer enum.release()
	if hr := enum.blanket(); failed(hr) {
		return nil, hr
	}
	start, err := windows.UTF16PtrFromString("DynamicPortRangeStartPort")
	if err != nil {
		return nil, 0x80004005
	}
	ports, err := windows.UTF16PtrFromString("DynamicPortRangeNumberOfPorts")
	if err != nil {
		return nil, 0x80004005
	}
	var rows []portRange
	for len(rows) < maxTCPSettingRow {
		var obj *comObject
		var got uint32
		hr := enum.call(slotEnumNext, wbemNextWaitMs, 1, uintptr(unsafe.Pointer(&obj)), uintptr(unsafe.Pointer(&got))) //nolint:gosec // G103: a syscall argument, alive for the call
		if failed(hr) || hr == wbemSTimedOut {
			obj.release()
			return nil, hr
		}
		if got == 0 || obj == nil {
			break // WBEM_S_FALSE: no more rows
		}
		s, okS, hrS := obj.number(start)
		n, okN, hrN := obj.number(ports)
		obj.release()
		if failed(hrS) || failed(hrN) {
			return nil, max(hrS, hrN)
		}
		if okS && okN {
			rows = append(rows, portRange{start: s, ports: n})
		}
	}
	return rows, 0
}

// number reads one integer property. ok is false when it is NULL (a template that has no range).
func (o *comObject) number(name *uint16) (v uint32, ok bool, hr uint32) {
	var out variant
	if hr = o.call(slotObjectGet, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&out)), 0, 0); failed(hr) { //nolint:gosec // G103: a syscall argument, alive for the call
		return 0, false, hr
	}
	v, ok = out.number()
	_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(&out))) //nolint:gosec // G103: a syscall argument, alive for the call
	return v, ok, hr
}
