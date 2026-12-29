package blackbox

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"

	"api-audit-explorer/internal/iislog"
)

// UNVERIFIED on a live server, like facts_windows.go. Registry reads and single Win32 calls only: no process is started, nothing
// is asked of WMI and nothing leaves the machine.

var (
	procProcessorInfoEx  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLogicalProcessorInformationEx")
	procMemoryStatusEx   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	procListenerTable    = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	procSLOpen           = windows.NewLazySystemDLL("slc.dll").NewProc("SLOpen")
	procSLClose          = windows.NewLazySystemDLL("slc.dll").NewProc("SLClose")
	procSLLicensingState = windows.NewLazySystemDLL("slc.dll").NewProc("SLGetLicensingStatusInformation")
)

// windowsAppID is the software licensing application id of Windows itself.
var windowsAppID = windows.GUID{Data1: 0x55c92734, Data2: 0xd682, Data3: 0x4d71, Data4: [8]byte{0x98, 0x3e, 0xd6, 0xec, 0x3f, 0x16, 0x05, 0x9f}}

// readHostFacts reads batch A, BL-1670 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readHostFacts(f *FactsGroup) {
	h := &HostFacts{}
	f.Host = h
	lm := winreg.LOCAL_MACHINE
	unread := func(what string) { f.Unread = append(f.Unread, what) }

	h.CPUModel, _ = regString(lm, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	if !readProcessorCounts(h) {
		unread("processors")
	}
	var ms struct {
		length, load                                               uint32
		totalPhys, availPhys, totalPage, availPage, total, av, ext uint64
	}
	ms.length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := procMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r != 0 { //nolint:gosec // fixed struct
		h.MemoryBytes = ms.totalPhys
	} else {
		unread("memory")
	}
	const bios = `HARDWARE\DESCRIPTION\System\BIOS`
	h.BIOSVersion, _ = regString(lm, bios, "BIOSVersion")
	h.BIOSDate, _ = regString(lm, bios, "BIOSReleaseDate")
	if !readLicence(h) {
		unread("licence")
	}
	h.TimeSource, _ = regString(lm, `SOFTWARE\Policies\Microsoft\W32Time\Parameters`, "Type")
	if h.TimeSource == "" {
		h.TimeSource, _ = regString(lm, `SYSTEM\CurrentControlSet\Services\W32Time\Parameters`, "Type")
	}
	plan, _ := regString(lm, `SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`, "ActivePowerScheme")
	h.PowerPlan = powerPlanWord(plan)
	const intl = `.DEFAULT\Control Panel\International`
	h.DateFormat, _ = regString(winreg.USERS, intl, "sShortDate")
	h.Decimal, _ = regString(winreg.USERS, intl, "sDecimal")
	readProxySet(f, h)
	if !readListeners(h) {
		unread("listeners")
	}
	file, err := iislog.OpenShared(filepath.Join(os.Getenv("SystemRoot"), `System32\drivers\etc\hosts`))
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(file, maxHostsFileBytes))
		_ = file.Close()
	}
	switch {
	case err == nil:
		h.rawHosts, h.hostsOK = parseHosts(data), true
	case os.IsNotExist(err):
		h.hostsOK = true
	default:
		unread("hosts")
	}
	if cfg := factsSettings.Load(); cfg != nil {
		finishHostFacts(f, *cfg)
	}
}

func readProcessorCounts(h *HostFacts) bool {
	const relationAll = 0xffff
	var size uint32
	_, _, _ = procProcessorInfoEx.Call(relationAll, 0, uintptr(unsafe.Pointer(&size))) //nolint:gosec // size query
	if size == 0 || size > 1<<20 {
		return false
	}
	buf := make([]byte, size)
	r, _, _ := procProcessorInfoEx.Call(relationAll, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))) //nolint:gosec // sized buffer
	if r == 0 {
		return false
	}
	h.LogicalCPUs, h.PhysicalCPUs, h.Sockets, h.NUMANodes = parseProcessorInfo(buf[:size])
	return true
}

// readLicence asks the software licensing service for the state of Windows. No product key or key id is asked for.
func readLicence(h *HostFacts) bool {
	if procSLOpen.Find() != nil || procSLLicensingState.Find() != nil {
		return false
	}
	var slc uintptr
	if r, _, _ := procSLOpen.Call(uintptr(unsafe.Pointer(&slc))); r != 0 { //nolint:gosec // out handle
		return false
	}
	defer func() { _, _, _ = procSLClose.Call(slc) }()
	var count uint32
	var list *byte
	r, _, _ := procSLLicensingState.Call(slc, uintptr(unsafe.Pointer(&windowsAppID)), 0, 0, //nolint:gosec // out pointers
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&list))) //nolint:gosec // Windows fills a caller buffer
	if r != 0 || list == nil {
		return false
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(list))) }() //nolint:gosec // the API says LocalFree
	if count > 256 {
		count = 256
	}
	state, grace, ends, ok := parseLicence(unsafe.Slice(list, int(count)*40), int(count)) //nolint:gosec // Windows fills a caller buffer
	if !ok {
		return false
	}
	h.Licence, h.GraceDays = state, int(grace/(24*60))
	if ends > 0 {
		ft := windows.Filetime{LowDateTime: uint32(ends), HighDateTime: uint32(ends >> 32)} //nolint:gosec // a small registry value
		h.LicenceEnds = time.Unix(0, ft.Nanoseconds()).UTC().Format(time.RFC3339)
	}
	return true
}

// readProxySet says whether the machine's WinHTTP proxy is set. The proxy's name is freed unread.
func readProxySet(f *FactsGroup, h *HostFacts) {
	var info winhttpProxyInfo
	if procWinHTTPDefault.Find() != nil {
		f.Unread = append(f.Unread, "proxy")
		return
	}
	if r, _, _ := procWinHTTPDefault.Call(uintptr(unsafe.Pointer(&info))); r == 0 { //nolint:gosec // fixed struct
		f.Unread = append(f.Unread, "proxy")
		return
	}
	_, _ = takeString(info.proxy), takeString(info.bypass)
	const namedProxy = 3
	set := info.accessType == namedProxy
	h.ProxySet = &set
}

// readListeners lists the listening TCP ports of both address families with the base name of the owning program.
func readListeners(h *HostFacts) bool {
	names := processBaseNames()
	program := func(pid uint32) string {
		if pid == 4 {
			return "System"
		}
		return names[pid]
	}
	const listenerClass = 3 // TCP_TABLE_OWNER_PID_LISTENER
	ok := false
	for _, af := range []uintptr{windows.AF_INET, windows.AF_INET6} {
		var size uint32
		var buf []byte
		for try := 0; try < 4; try++ {
			var p uintptr
			if len(buf) > 0 {
				p = uintptr(unsafe.Pointer(&buf[0])) //nolint:gosec // sized buffer
			}
			r, _, _ := procListenerTable.Call(p, uintptr(unsafe.Pointer(&size)), 0, af, listenerClass, 0) //nolint:gosec // table call
			if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) && size < 1<<20 {
				size += 1024
				buf = make([]byte, size)
				continue
			}
			if r == 0 && buf != nil {
				h.Listeners = append(h.Listeners, parseListeners(buf, af == windows.AF_INET6, program)...)
				ok = ok || af == windows.AF_INET
			}
			break
		}
	}
	return ok
}

// processBaseNames maps process ids to the program's file name, from one snapshot. No command line, path or account.
func processBaseNames() map[uint32]string {
	out := map[uint32]string{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out[e.ProcessID] = strings.TrimSpace(windows.UTF16ToString(e.ExeFile[:]))
	}
	return out
}
