//go:build windows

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

// UNVERIFIED on a live server, like the rest of the facts (BL-696).

var (
	platformKernel32     = windows.NewLazySystemDLL("kernel32.dll")
	procGetFirmwareTable = platformKernel32.NewProc("GetSystemFirmwareTable")
	procIsProcessInJob   = platformKernel32.NewProc("IsProcessInJob")
)

func init() { factsWatchedLimits = readWatchedLimits }

// readPlatformFacts reads batch D, BL-1673 into f. Read-only questions only; a question that cannot be answered goes to f.Unread.
func readPlatformFacts(f *FactsGroup) {
	lm := winreg.LOCAL_MACHINE
	p := &PlatformFacts{}
	if present, sig, root, ok := readHypervisor(); ok {
		p.Hypervisor, p.HypervisorVendor, p.HostPartition = &present, hypervisorVendor(sig), root
	}
	const bios = `HARDWARE\DESCRIPTION\System\BIOS`
	maker, ok := regString(lm, bios, "SystemManufacturer")
	product, _ := regString(lm, bios, "SystemProductName")
	version, _ := regString(lm, bios, "BIOSVersion")
	if ok {
		p.Platform = smbiosPlatform(maker, product, version, smbiosHasAzureTag(readSMBIOS()))
	} else {
		f.Unread = append(f.Unread, "platform bios")
	}
	_, p.Container = regDWord(lm, `SYSTEM\CurrentControlSet\Control`, "ContainerType")
	for _, e := range platformEvents {
		t, err := tallyEvents(e.kind, e.channel, recentEventQuery(e.term))
		if err != nil {
			f.Unread = append(f.Unread, "events "+e.kind)
		} else if t.Count > 0 {
			p.Events = append(p.Events, t)
		}
	}
	f.Platform = p
}

// readSMBIOS is the raw SMBIOS table, or nil. The 8-byte header of the answer is cut off.
func readSMBIOS() []byte {
	const rsmb = 0x52534D42 // 'RSMB'
	n, _, _ := procGetFirmwareTable.Call(rsmb, 0, 0, 0)
	if n <= 8 || n > 256*1024 {
		return nil
	}
	buf := make([]byte, n)
	got, _, _ := procGetFirmwareTable.Call(rsmb, 0, uintptr(unsafe.Pointer(&buf[0])), n) //nolint:gosec // Windows fills a caller buffer
	if got != n {
		return nil
	}
	return buf[8:]
}

// tallyEvents counts the events an XPath picks, newest first, and stops at maxEventTally. Only the time of the newest is
// rendered.
func tallyEvents(kind, channel, query string) (EventTally, error) {
	out := EventTally{Kind: kind}
	ch, err := windows.UTF16PtrFromString(channel)
	if err != nil {
		return out, err
	}
	xp, err := windows.UTF16PtrFromString(query)
	if err != nil {
		return out, err
	}
	q, _, callErr := procEvtQuery.Call(0, uintptr(unsafe.Pointer(ch)), uintptr(unsafe.Pointer(xp)), evtQueryChannelPath|evtQueryReverseDirection) //nolint:gosec // Windows fills a caller buffer
	if q == 0 {
		return out, callErr
	}
	defer procEvtClose.Call(q) //nolint:errcheck // closing a handle; nothing to do if it fails
	var hs [32]uintptr
	for out.Count < maxEventTally {
		var got uint32
		r, _, nextErr := procEvtNext.Call(q, uintptr(len(hs)), uintptr(unsafe.Pointer(&hs[0])), 1000, 0, uintptr(unsafe.Pointer(&got))) //nolint:gosec // Windows fills a caller buffer
		if r == 0 {
			if nextErr == windows.ERROR_NO_MORE_ITEMS {
				break
			}
			return out, nextErr
		}
		for i := range int(got) {
			if out.Count == 0 && i == 0 {
				out.Last = eventTime(hs[0])
			}
			procEvtClose.Call(hs[i]) //nolint:errcheck,gosec // closing a handle; nothing to do if it fails
		}
		out.Count += int(got)
	}
	out.Count = min(out.Count, maxEventTally)
	return out, nil
}

func eventTime(h uintptr) string {
	paths := [...]*uint16{renderPathTime}
	ctx, _, _ := procEvtCreateContext.Call(1, uintptr(unsafe.Pointer(&paths[0])), evtRenderContextValues) //nolint:gosec // Windows fills a caller buffer
	if ctx == 0 {
		return ""
	}
	defer procEvtClose.Call(ctx) //nolint:errcheck // closing a handle; nothing to do if it fails
	var buf [1]evtVariant
	var used, count uint32
	r, _, _ := procEvtRender.Call(ctx, h, evtRenderEventValues, unsafe.Sizeof(buf),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&count))) //nolint:gosec // Windows fills a caller buffer
	if r == 0 || count < 1 || buf[0].typ != evtVarTypeFileTime {
		return ""
	}
	return filetimeRFC3339(buf[0].val)
}

// readWatchedLimits says for each watched program whether it is in a job object and, for an application pool, the
// configured CPU and recycle limits.
func readWatchedLimits(p *PlatformFacts, targets []ResolvedTarget) {
	if len(targets) == 0 {
		return
	}
	var pools map[string]WatchedLimit
	file, err := iislog.OpenShared(filepath.Join(os.Getenv("SystemRoot"), `System32\inetsrv\config\applicationHost.config`))
	if err == nil {
		data, readErr := io.ReadAll(io.LimitReader(file, maxIISConfigBytes))
		_ = file.Close()
		if readErr == nil {
			pools = iisPoolLimits(data)
		}
	}
	for i, t := range targets {
		if i == 4*maxWatchedLimits {
			break
		}
		w := WatchedLimit{}
		if t.Pool != "" {
			w = pools[strings.ToLower(t.Pool)]
		}
		w.Target = t.Key
		if h, err := windows.OpenProcess(processQueryLimitedInformation, false, t.PID); err == nil {
			var in int32
			if r, _, _ := procIsProcessInJob.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&in))); r != 0 { //nolint:gosec // Windows fills a caller buffer
				w.InJob = in != 0
			}
			_ = windows.CloseHandle(h)
		}
		p.Watched = append(p.Watched, w)
	}
}

// filetimeRFC3339 turns a Windows FILETIME into text to the second, or "" for one that is not set.
func filetimeRFC3339(ft uint64) string {
	if ft == 0 {
		return ""
	}
	v := windows.Filetime{LowDateTime: uint32(ft), HighDateTime: uint32(ft >> 32)} //nolint:gosec // a small registry value
	return time.Unix(0, v.Nanoseconds()).UTC().Format(time.RFC3339)
}
