package blackbox

import (
	"fmt"
	"strings"
)

// The event allowlist (PK-EVENTS, BL-1140..): which (channel, provider, event
// ID) pairs the tailer subscribes to, the fixed numeric provider code each
// recorded entry carries, and the plain one-line meanings readers show.
//
// The provider code is an enum from this table and never a free-text name: the
// recorder maps the rendered provider name to its code in memory and writes
// only the number. Absent or 0 is "not recorded" (recordings made before the
// code existed). Two fixed codes stand for a source the table cannot name:
// EventProviderUnlisted (254, the name was read but the table does not list it;
// only System event 129 is subscribed from any provider, so in practice an
// unlisted storage driver) and EventProviderUnread (255, the name could not be
// read on this recording). Codes are stable: never renumber or reuse one; add
// new providers at the end of their range.
//
// Verification tags in the comments:
//   V  = a Microsoft page shows this provider name with this event ID.
//   P  = Microsoft shows the event ID (or the provider name) but the pairing or
//        the exact provider name comes from a vendor or community page.
//   U  = not confirmed against any source fetched in this packet; the name is
//        a real driver/service but no logged example was found. Zero bytes
//        when it never fires; a wrong name simply never matches.
// Nothing here was checked on a live host (no Windows in the build sandbox).

// eventProvider is one provider in the allowlist.
type eventProvider struct {
	code  uint8
	name  string // exact Provider/@Name in the log: a fixed driver or service name, never content
	about string // one plain line: what this source is
}

// Provider codes. 1-63: named Windows providers; 64-127: storage miniports.
const (
	provDisk              uint8 = 1
	provNtfs              uint8 = 2
	provVolmgr            uint8 = 3
	provResourceExhaust   uint8 = 4
	provWAS               uint8 = 5
	provAppError          uint8 = 6
	provDotNetRuntime     uint8 = 7
	provWER               uint8 = 8
	provAppHang           uint8 = 9
	provNtfsManifest      uint8 = 10
	provKernelPower       uint8 = 11
	provEventLog          uint8 = 12
	provUser32            uint8 = 13
	provSCM               uint8 = 14
	provTcpip             uint8 = 15
	provKernelGeneral     uint8 = 16
	provTimeService       uint8 = 17
	provKernelProcPower   uint8 = 18
	provWHEA              uint8 = 19
	provDNSClient         uint8 = 20
	provNetlogon          uint8 = 21
	provMsi               uint8 = 22
	provMiniportFirst     uint8 = 64
	miniportAbout               = "a storage controller driver (miniport); Windows logs disk resets under its name"
	eventsUnknownProvider       = "source not recorded"
)

// The two codes for a source the table cannot name. Both are above the miniport range and never a table entry.
const (
	// EventProviderUnlisted is the code of an entry whose provider name was read but is not in the table (review R-09).
	EventProviderUnlisted uint8 = 254
	// EventProviderUnread is the code of an entry whose provider name could not be read on a current recording (review
	// R-17). It is not 0, which means a recording made before the code existed.
	EventProviderUnread uint8 = 255
)

// eventProviders is the fixed provider table. Sources for the named providers:
//   - F2 1001 under "Windows Error Reporting" (V): https://learn.microsoft.com/en-us/archive/technet-wiki/3115.event-id-1001-windows-error-reporting
//   - F2 1002 under "Application Hang" (P: log source per winevt-kb, Application log):
//     https://winevt-kb.readthedocs.io/en/stable/sources/eventlog-providers/Provider-Application-Hang.html
//   - F3 both "Ntfs" and "Microsoft-Windows-Ntfs" publish to System on current Windows (P, winevt-kb):
//     https://winevt-kb.readthedocs.io/en/latest/sources/eventlog-providers/Provider-Ntfs.html
//     https://winevt-kb.readthedocs.io/en/latest/sources/eventlog-providers/Provider-Microsoft-Windows-Ntfs.html
//   - Kernel-Power 41 (V) and User32 1074 (V); 6006/6008 IDs (V) with provider "EventLog" (P):
//     https://learn.microsoft.com/en-us/troubleshoot/windows-client/performance/event-id-41-restart
//   - Service Control Manager 7000/7009/7011/7023/7024/7031/7034 (P: Geoff Chappell's SCM event list;
//     7000/7011 also https://learn.microsoft.com/en-US/troubleshoot/windows-server/system-management-components/service-not-start-events-7000-7011-time-out-error)
//   - Tcpip 4227 (V): https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-server-2008-R2-and-2008/cc735929(v=ws.10)
//     4231 (P: ID and System log shown, provider only in a screenshot): https://learn.microsoft.com/windows/client-management/troubleshoot-tcpip-port-exhaust
//   - Kernel-General 1 "system time changed" (P: Learn Q&A title only):
//     https://learn.microsoft.com/en-us/answers/questions/2194189/server-time-changed-automatically-event-id-1-kerna
//   - Time-Service 129 (V): https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-server-2008-R2-and-2008/ee410984(v=ws.10)
//     36 (V, "Time-Service"): https://learn.microsoft.com/windows-server/networking/windows-time-service/windows-server-2016-improvements
//     134 (P: Learn page title "Event ID 134 - Manual Time Source Acquisition")
//   - Kernel-Processor-Power 37 (V): https://learn.microsoft.com/en-us/troubleshoot/windows-server/setup-upgrade-and-drivers/event-id-37-windows-kernel-processor-power
//   - WHEA provider name (V): https://learn.microsoft.com/en-us/windows-hardware/drivers/whea/querying-the-system-event-log-for-hardware-error-events
//     18 and 19 (P: Learn Q&A quotes), 17 and 47 (P: Learn Q&A titles, IBM support for 47)
//   - DNS Client 1014 (P: TechNet wiki gives the source and ID, not the log or the exact provider name):
//     https://learn.microsoft.com/en-us/archive/technet-wiki/3336.event-id-1014-microsoft-windows-dns-client
//   - Netlogon 5719 (P: System log; Learn says Windows 10 and later no longer log it at start-up):
//     https://learn.microsoft.com/en-us/troubleshoot/windows-server/group-policy/netlogon-event-id-5719-or-group-policy-event-1129
var eventProviders = []eventProvider{
	{provDisk, "disk", "the Windows disk driver"},
	{provNtfs, "Ntfs", "the NTFS file system"},
	{provVolmgr, "volmgr", "the Windows volume manager"},
	{provResourceExhaust, "Microsoft-Windows-Resource-Exhaustion-Detector", "Windows' low-memory (commit) detector"},
	{provWAS, "Microsoft-Windows-WAS", "IIS application pool manager (WAS)"},
	{provAppError, "Application Error", "Windows crash reporting for programs"},
	{provDotNetRuntime, ".NET Runtime", "the .NET runtime"},
	{provWER, "Windows Error Reporting", "Windows Error Reporting"},
	{provAppHang, "Application Hang", "Windows hang reporting for programs"},
	{provNtfsManifest, "Microsoft-Windows-Ntfs", "the NTFS file system"},
	{provKernelPower, "Microsoft-Windows-Kernel-Power", "Windows power and restart handling"},
	{provEventLog, "EventLog", "the Windows event log service"},
	{provUser32, "User32", "Windows shutdown and restart requests"},
	{provSCM, "Service Control Manager", "the Windows service manager"},
	{provTcpip, "Tcpip", "the Windows TCP/IP stack"},
	{provKernelGeneral, "Microsoft-Windows-Kernel-General", "the Windows kernel"},
	{provTimeService, "Microsoft-Windows-Time-Service", "the Windows Time service"},
	{provKernelProcPower, "Microsoft-Windows-Kernel-Processor-Power", "processor power management"},
	{provWHEA, "Microsoft-Windows-WHEA-Logger", "Windows hardware error reporting (WHEA)"},
	{provDNSClient, "Microsoft-Windows-DNS-Client", "the Windows DNS client"},
	{provNetlogon, "NETLOGON", "the domain logon service (Netlogon)"},
	{provMsi, "MsiInstaller", "the Windows Installer"},
}

// eventMiniports are the storage miniport provider names that STORPORT logs
// event 129 ("Reset to device, \Device\RaidPortN, was issued") under (F1). The
// event source is the HBA miniport's name, not "disk":
// https://learn.microsoft.com/en-us/archive/blogs/ntdebugging/understanding-storage-timeouts-and-event-129-errors
// Event 153 is NOT a miniport event: the class driver ("disk") logs it, so it
// stays under disk only:
// https://learn.microsoft.com/en-us/archive/blogs/ntdebugging/interpreting-event-153-errors
// Event 129 also exists for unrelated providers (Microsoft-Windows-Time-Service
// 129 is a time-source discovery failure). Since review R-09 the System channel
// subscribes 129 from any provider, so a reset logged by a miniport this list
// does not name is still recorded (as EventProviderUnlisted); the list gives
// the known names their own codes and keeps Time-Service 129 apart by its code.
// Codes are 64 + index: append only.
var eventMiniports = []string{
	"storvsc",   // V  Hyper-V synthetic SCSI: https://learn.microsoft.com/en-us/answers/questions/440255/event-129-storvsc-reset-to-device-deviceraidport1
	"storahci",  // V  inbox AHCI (Microsoft blog title spells it "storachi"): https://learn.microsoft.com/en-us/archive/blogs/kevinholman/event-id-129-storachi-reset-to-device-deviceraidport0-was-issued
	"stornvme",  // U  inbox NVMe storport miniport; no logged 129 example found
	"LSI_SAS",   // P  VMware/StarWind KBs: https://knowledgebase.starwindsoftware.com/troubleshooting/fixing-reset-to-device-error-when-running-the-lsi_sas-controller
	"LSI_SAS2",  // P  Dell community thread "event id 129 warning lsisas2"
	"LSI_SAS3",  // U  same family as LSI_SAS/LSI_SAS2
	"pvscsi",    // P  Broadcom KB 431220 "High workload Windows VMs report PVSCSI-alert-(129)"
	"iaStorA",   // P  Intel community "iaStorA many Events 129"
	"iaStorAC",  // U  Intel RST
	"iaStorAVC", // U  Intel RST
	"iaStorV",   // U  Intel RST (older)
	"megasas",   // P  tek-tips "event id 129 ... megasas"
	"HpCISSs2",  // P  HPE community "event id 129 source hpcisss2"
	"smartpqi",  // U  Microchip SmartPQI
	"vmscsi",    // U  listed in the packet brief; no example found
	"ql2300",    // P  QLogic HBA, comment on the ntdebugging 129 article
	"vhdmp",     // P  VHD miniport, comment on the ntdebugging 129 article
	"HpAHCIsr",  // P  HPE community "B110i HpAHCIsr event ID 129"
	"amd_sata",  // P  comment on the Microsoft 129 blog above
	"viostor",   // P  VirtIO block driver, Proxmox forum
	"megasas2i", // U  Dell PERC (review R-09); whether it logs 129 is not verified
	"megasas35", // U  Dell PERC (review R-09); not verified
	"HpSAMD",    // U  HPE Smart Array (review R-09); not verified
	"vioscsi",   // U  VirtIO SCSI, beside the viostor block driver (review R-09); not verified
}

// eventsDiskIDs is the shared disk/Ntfs/volmgr allowlist. 129 under these
// providers is kept from the original table (harmless); the real 129 is the
// miniport row below.
var eventsDiskIDs = []uint32{7, 9, 11, 15, 51, 55, 57, 98, 129, 140, 153}

// eventsAllow is one allowlist row: every provider in providers with every ID
// in ids, on one channel. A row with no providers matches its IDs from any
// provider (only System 129, review R-09).
type eventsAllow struct {
	channel   uint8
	providers []uint8
	ids       []uint32
}

// eventsAllowlist is the fixed (channel, providers, IDs) table. Expected volume
// per row on a healthy server, all capped by maxEventsPerTick per tick:
//   - disk/Ntfs/volmgr, 129 from any provider: 0; bursts during storage
//     trouble (a 129 can repeat every 30-60 s while a path is stalled).
//   - Kernel-Power 41, EventLog 6005/6006/6008, User32 1074: a few per restart.
//   - Service Control Manager: 0 on a healthy host; a crash-looping service
//     with recovery set can log 7031 every few seconds (chatty, capped).
//   - Tcpip 4227/4231: 0; repeated while ports are exhausted (chatty, capped).
//   - Kernel-General 1: one per clock step; on VMs whose host time sync steps
//     the clock it can be a few per hour.
//   - Time-Service 36/129/134: retried with a doubling interval while the
//     time source is unreachable: a few per hour.
//   - Kernel-Processor-Power 37: periodic while firmware limits the CPU (about
//     one per processor per report interval; can be chatty on many cores).
//   - WHEA 17/19/47 corrected errors: 0 normally; a failing PCIe link or DIMM
//     can log many per minute (chatty, capped). 18 is fatal (one, then a crash).
//   - DNS Client 1014, Netlogon 5719: 0; a few per minute during an outage.
var eventsAllowlist = []eventsAllow{
	{1, []uint8{provDisk, provNtfs, provNtfsManifest, provVolmgr}, eventsDiskIDs},
	{1, nil, []uint32{129}}, // any provider: a storage reset from any miniport, and Time-Service 129 (told apart by code)
	{1, []uint8{provResourceExhaust}, []uint32{2004}},
	{1, []uint8{provWAS}, []uint32{5002, 5009, 5011, 5013, 5021, 5057, 5074, 5079, 5080, 5117, 5186}},
	{1, []uint8{provKernelPower}, []uint32{41}},
	{1, []uint8{provEventLog}, []uint32{6005, 6006, 6008}},
	{1, []uint8{provUser32}, []uint32{1074}},
	{1, []uint8{provSCM}, []uint32{7000, 7009, 7011, 7023, 7024, 7031, 7034, 7045}},
	{1, []uint8{provTcpip}, []uint32{4227, 4231}},
	{1, []uint8{provKernelGeneral}, []uint32{1}},
	{1, []uint8{provTimeService}, []uint32{36, 129, 134}},
	{1, []uint8{provKernelProcPower}, []uint32{37}},
	{1, []uint8{provWHEA}, []uint32{17, 18, 19, 47}},
	{1, []uint8{provDNSClient}, []uint32{1014}},
	{1, []uint8{provNetlogon}, []uint32{5719}},
	{2, []uint8{provMsi}, []uint32{1033, 1034, 1036}},
	{2, []uint8{provAppError}, []uint32{1000}},
	{2, []uint8{provWER}, []uint32{1001}},
	{2, []uint8{provAppHang}, []uint32{1002}},
	{2, []uint8{provDotNetRuntime}, []uint32{1026}},
}

// EventsStorageResetNote states the limit of the storage-reset reading (R-09) wherever event counts are shown (MCP
// blackbox_get_events, `unravis blackbox events`): event 129 on System is subscribed from any provider, the listed storage
// drivers get their own code, any other source is recorded as unlisted, and the flat fallback form reads none of them.
func EventsStorageResetNote() string {
	return fmt.Sprintf("Event 129 on the System log is recorded from any source: the %d storage drivers the recorder lists (storvsc, LSI_SAS, stornvme, pvscsi and others) "+
		"and the Windows Time service carry their own provider code, and any other source is recorded as provider %d (unlisted, its name is not kept), usually a storage driver resetting a disk. "+
		"None at all is recorded while the recording has an %s note with the flat form, so no 129 row there does not prove there were no resets.",
		len(eventMiniports), EventProviderUnlisted, EventEventsQueryFallback)
}

// eventProviderByCode returns the provider for a code (ok=false for 0, the
// unlisted and unread codes, and an unknown code).
func eventProviderByCode(code uint8) (eventProvider, bool) {
	if code == EventProviderUnlisted || code == EventProviderUnread {
		return eventProvider{}, false
	}
	if code >= provMiniportFirst {
		i := int(code - provMiniportFirst)
		if i < len(eventMiniports) {
			return eventProvider{code, eventMiniports[i], miniportAbout}, true
		}
		return eventProvider{}, false
	}
	for _, p := range eventProviders {
		if p.code == code {
			return p, true
		}
	}
	return eventProvider{}, false
}

// eventProviderCodeByName maps a rendered provider name to its code, ignoring
// case. 0 when the name is not in the table. The name itself is never stored.
var eventProviderCodeByName = func() map[string]uint8 {
	m := make(map[string]uint8, len(eventProviders)+len(eventMiniports))
	for _, p := range eventProviders {
		m[strings.ToLower(p.name)] = p.code
	}
	for i, n := range eventMiniports {
		m[strings.ToLower(n)] = provMiniportFirst + uint8(i)
	}
	return m
}()

func eventProviderCode(name string) uint8 { return eventProviderCodeByName[strings.ToLower(name)] }

// eventRenderedProviderCode is the code the recorder writes for a provider name it rendered: the table's code, or
// EventProviderUnlisted for a name the table does not list. The name is never kept.
func eventRenderedProviderCode(name string) uint8 {
	if c := eventProviderCode(name); c != 0 {
		return c
	}
	return EventProviderUnlisted
}

// renderedProviderCode is the code for what the renderer gave: "" (the name could not be read) is EventProviderUnread
// (R-17), never 0, which means a recording made before the code existed.
func renderedProviderCode(name string) uint8 {
	if name == "" {
		return EventProviderUnread
	}
	return eventRenderedProviderCode(name)
}

// EventProviderCode returns the fixed code of a provider name in the table
// (case ignored), or 0 when the table does not list it. For tests and demo
// data; the recorder maps names in renderEventRow.
func EventProviderCode(name string) uint8 { return eventProviderCode(name) }

// EventProviderName returns the provider name for a recorded provider code, or
// "" for 0 (not recorded), the unlisted and unread codes, and unknown codes.
func EventProviderName(code uint8) string {
	if p, ok := eventProviderByCode(code); ok {
		return p.name
	}
	return ""
}

type eventMeaningKey struct {
	provider uint8
	id       uint32
}

// eventMeanings are one plain line per (provider, ID) for a first-time
// investigator. A pair without a line falls back to what the source is.
var eventMeanings = map[eventMeaningKey]string{
	{provDisk, 7}:               "A disk reported a bad block",
	{provDisk, 9}:               "A disk did not answer in time",
	{provDisk, 11}:              "The disk controller reported an error",
	{provDisk, 15}:              "A disk was not ready",
	{provDisk, 51}:              "A disk error happened while Windows was paging memory",
	{provDisk, 153}:             "A disk read or write timed out and was retried (no reset)",
	{provNtfs, 55}:              "The file system found damage on a volume",
	{provNtfsManifest, 55}:      "The file system found damage on a volume",
	{provNtfs, 98}:              "A volume needs or got a file system check",
	{provNtfsManifest, 98}:      "A volume needs or got a file system check",
	{provNtfs, 140}:             "The file system could not write its log to disk",
	{provNtfsManifest, 140}:     "The file system could not write its log to disk",
	{provResourceExhaust, 2004}: "Windows ran low on memory (commit) and named the biggest users",
	{provAppError, 1000}:        "A program crashed",
	{provWER, 1001}:             "Windows Error Reporting saved a crash or hang report",
	{provAppHang, 1002}:         "A program stopped responding and was closed",
	{provDotNetRuntime, 1026}:   "A .NET program stopped because of an unhandled error",
	{provKernelPower, 41}:       "Windows restarted without a clean shutdown (crash, power loss or reset)",
	{provEventLog, 6005}:        "The event log started (Windows booted)",
	{provEventLog, 6006}:        "The event log stopped cleanly (Windows shut down)",
	{provEventLog, 6008}:        "The previous shutdown was not expected",
	{provUser32, 1074}:          "Someone or something asked Windows to shut down or restart",
	{provSCM, 7000}:             "A service failed to start",
	{provSCM, 7009}:             "A service took too long to start",
	{provSCM, 7011}:             "A service took too long to answer the service manager",
	{provSCM, 7023}:             "A service stopped with an error",
	{provSCM, 7024}:             "A service stopped with its own error code",
	{provSCM, 7031}:             "A service ended unexpectedly; Windows will try to recover it",
	{provSCM, 7034}:             "A service ended unexpectedly",
	{provSCM, 7045}:             "A new service or driver was installed",
	{provMsi, 1033}:             "Windows Installer installed a product",
	{provMsi, 1034}:             "Windows Installer removed a product",
	{provMsi, 1036}:             "Windows Installer installed an update",
	{provTcpip, 4227}:           "Outgoing connections are reusing ports too fast (port exhaustion)",
	{provTcpip, 4231}:           "Windows ran out of ports for outgoing connections",
	{provKernelGeneral, 1}:      "The system clock was changed",
	{provTimeService, 36}:       "The clock has not synced with a time source for a while",
	{provTimeService, 129}:      "The time service could not find a domain time source",
	{provTimeService, 134}:      "The time service could not reach its configured time source",
	{provKernelProcPower, 37}:   "The firmware is holding the processor below full speed",
	{provWHEA, 17}:              "A hardware error was found and corrected (often a PCIe device)",
	{provWHEA, 18}:              "A fatal hardware error happened",
	{provWHEA, 19}:              "A processor hardware error was found and corrected",
	{provWHEA, 47}:              "A memory error was found and corrected",
	{provDNSClient, 1014}:       "A DNS name lookup timed out: no DNS server answered",
	{provNetlogon, 5719}:        "The server could not reach a domain controller",
	// The four events the website check of the investigation engine reads (appPoolEvents in internal/correlate/host.go).
	{provWAS, 5002}: eventWorkerMeaning,
	{provWAS, 5011}: eventWorkerMeaning,
	{provWAS, 5013}: eventWorkerMeaning,
	{provWAS, 5074}: eventWorkerMeaning,
}

// eventWorkerMeaning is the meaning of the website worker events the investigation engine counts (BL-1141).
const eventWorkerMeaning = "A website worker failed, restarted or was stopped"

// eventProviderPlain are the everyday words a screen shows for a source, beside its name (BL-1141). A source without one is
// shown by its name alone.
var eventProviderPlain = map[uint8]string{
	provDisk:          "Disk",
	provWAS:           "Website workers",
	provTimeService:   "Windows clock",
	provAppError:      "Program crashes",
	provDotNetRuntime: ".NET programs",
}

// EventProviderPlain is the everyday word for a recorded provider code: "Storage driver" for every listed storage driver
// (miniport), the word of eventProviderPlain for the sources that have one, and "" otherwise.
func EventProviderPlain(code uint8) string {
	if code >= provMiniportFirst && int(code-provMiniportFirst) < len(eventMiniports) {
		return "Storage driver"
	}
	return eventProviderPlain[code]
}

// eventMiniportResetMeaning is the meaning of event 129 under any miniport.
const eventMiniportResetMeaning = "The storage driver gave up waiting for a disk and reset it: disk reads and writes stalled (often about 30 seconds or more)"

// eventUnlistedMeaning and eventUnlisted129Meaning are the meanings of an entry from a source the table does not list.
const (
	eventUnlistedMeaning    = "Logged by a source the recorder does not list (its name is not recorded)"
	eventUnlisted129Meaning = "Event 129 from a source the recorder does not list, usually a storage driver resetting a disk (its name is not recorded)"
	eventUnreadMeaning      = "The recorder could not read the name of this event's source (a current recording, not an older one)"
)

// EventProviderIsStorageDriver is true for a storage driver (miniport) code of the table, and for EventProviderUnlisted: on
// System only event 129 is read from any source, so an unlisted source is usually a storage driver. The investigation
// engine reads a 129 under such a code as a storage reset (review R-08).
func EventProviderIsStorageDriver(code uint8) bool {
	if code == EventProviderUnlisted {
		return true
	}
	return code >= provMiniportFirst && int(code-provMiniportFirst) < len(eventMiniports)
}

// EventProviderLabel is the word a table shows for a provider code: the provider's name, "unlisted source" for
// EventProviderUnlisted, "source not read" for EventProviderUnread, and "" for 0 (not recorded) and unknown codes.
func EventProviderLabel(code uint8) string {
	switch code {
	case EventProviderUnlisted:
		return "unlisted source"
	case EventProviderUnread:
		return "source not read"
	}
	return EventProviderName(code)
}

// EventMeaning returns one plain line for a recorded (provider, event ID):
// the specific meaning when the table has one, otherwise what the source is;
// for the unlisted and unread codes, what the code stands for. "" when the
// provider is unknown or was not recorded (0, older recordings).
func EventMeaning(provider uint8, id uint32) string {
	if provider == EventProviderUnread {
		return eventUnreadMeaning
	}
	if provider == EventProviderUnlisted {
		if id == 129 {
			return eventUnlisted129Meaning
		}
		return eventUnlistedMeaning
	}
	if provider >= provMiniportFirst && id == 129 {
		if _, ok := eventProviderByCode(provider); ok {
			return eventMiniportResetMeaning
		}
	}
	if m, ok := eventMeanings[eventMeaningKey{provider, id}]; ok {
		return m
	}
	if p, ok := eventProviderByCode(provider); ok {
		return "Logged by " + p.about
	}
	return ""
}

// The subscription query. The Windows event log refuses a query whose
// expression tree is too deep ("The specified query is invalid", error 15001):
// KB970453 gives the cause as "a limit on the query depth to prevent ... a
// stack overflow from deep recursive queries"
// (https://mskb.pkisolutions.com/kb/970453), and a flat "a or b or ..." chain
// fails above 22-23 terms (Elastic beats #1491). Microsoft also says a compound
// XPath of "more than 20 expressions" must be a structured XML query
// (https://learn.microsoft.com/windows/win32/wes/consuming-events). No length
// limit is documented; eventsQueryMaxLen is our own bound.
//
// So the query is a structured XML QueryList with several <Select> elements
// (the event service returns the union), each with at most
// eventsSelectMaxTerms comparisons, built as a balanced binary tree with every
// binary operator in its own parentheses (depth grows with log2 of the terms).
const (
	eventsSelectMaxTerms = 20   // comparisons (Provider=/EventID=) per <Select>
	eventsSelectMaxDepth = 10   // nesting depth of one <Select> predicate, well under ~23
	eventsQueryMaxLen    = 8192 // characters of the whole query (own bound)
	eventsChunk          = 10   // providers or IDs per term
)

// eventsTerm is one (providers x IDs) conjunct of a Select.
type eventsTerm struct {
	providers []string
	ids       []uint32
}

func (t eventsTerm) size() int { return len(t.providers) + len(t.ids) }

// eventsTerms expands the channel's allowlist rows into terms of at most
// eventsChunk providers and eventsChunk IDs each.
func eventsTerms(channel uint8) []eventsTerm {
	var out []eventsTerm
	for _, a := range eventsAllowlist {
		if a.channel != channel {
			continue
		}
		names := make([]string, 0, len(a.providers)) // none: the IDs from any provider
		for _, c := range a.providers {
			names = append(names, EventProviderName(c))
		}
		if len(names) == 0 {
			for i := 0; i < len(a.ids); i += eventsChunk {
				out = append(out, eventsTerm{ids: a.ids[i:min(i+eventsChunk, len(a.ids))]})
			}
			continue
		}
		for p := 0; p < len(names); p += eventsChunk {
			for i := 0; i < len(a.ids); i += eventsChunk {
				out = append(out, eventsTerm{providers: names[p:min(p+eventsChunk, len(names))], ids: a.ids[i:min(i+eventsChunk, len(a.ids))]})
			}
		}
	}
	return out
}

// eventsSelects packs the channel's terms into Select groups of at most
// eventsSelectMaxTerms comparisons each, in table order.
func eventsSelects(channel uint8) [][]eventsTerm {
	var out [][]eventsTerm
	var cur []eventsTerm
	n := 0
	for _, t := range eventsTerms(channel) {
		if len(cur) > 0 && n+t.size() > eventsSelectMaxTerms {
			out = append(out, cur)
			cur, n = nil, 0
		}
		cur = append(cur, t)
		n += t.size()
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// balanced joins leaves with op as a balanced binary tree; every binary node is
// parenthesised, so the nesting depth is ceil(log2(len(leaves))).
func balanced(leaves []string, op string) string {
	switch len(leaves) {
	case 0:
		return ""
	case 1:
		return leaves[0]
	}
	mid := len(leaves) / 2
	return "(" + balanced(leaves[:mid], op) + " " + op + " " + balanced(leaves[mid:], op) + ")"
}

// eventsSelectPredicate renders one Select's predicate (inside System[...]). A term with no providers is its IDs alone
// (any provider).
func eventsSelectPredicate(terms []eventsTerm) string {
	conj := make([]string, 0, len(terms))
	for _, t := range terms {
		if len(t.providers) == 0 {
			ids := make([]string, len(t.ids))
			for i, id := range t.ids {
				ids[i] = fmt.Sprintf("EventID=%d", id)
			}
			conj = append(conj, balanced(ids, "or"))
			continue
		}
		ps := make([]string, len(t.providers))
		for i, p := range t.providers {
			ps[i] = fmt.Sprintf("Provider[@Name='%s']", p)
		}
		ids := make([]string, len(t.ids))
		for i, id := range t.ids {
			ids[i] = fmt.Sprintf("EventID=%d", id)
		}
		conj = append(conj, "("+balanced(ps, "or")+" and "+balanced(ids, "or")+")")
	}
	return balanced(conj, "or")
}

// eventsXPathSubscribe builds the subscription query for one channel: a
// structured XML query of the allowlisted pairs and nothing else. It has no
// record-ID or time term, so the event service filters each new event as it is
// written and never rescans the log. Provider names are fixed table words with
// no quote or XML-special character (checked by a test).
func eventsXPathSubscribe(channel uint8) string {
	name := eventsChannelLogName(channel)
	var b strings.Builder
	b.WriteString(`<QueryList><Query Id="0" Path="` + name + `">`)
	for _, sel := range eventsSelects(channel) {
		b.WriteString(`<Select Path="` + name + `">*[System[` + eventsSelectPredicate(sel) + `]]</Select>`)
	}
	b.WriteString(`</Query></QueryList>`)
	return b.String()
}

// eventsQueryForm is how one channel's subscription query is written (R-10). The structured form is the designed one; the other two
// are fallbacks for an event service that refuses it, tried in this order. The form in use is a fixed code (eventsQueryForm.code)
// recorded in the manifest as an EventEventsQueryFallback note whenever a fallback opens.
type eventsQueryForm uint8

const (
	// eventsQueryStructured: a QueryList of several Selects, each at most eventsSelectMaxTerms comparisons (eventsXPathSubscribe).
	eventsQueryStructured eventsQueryForm = iota
	// eventsQueryPerRow: a QueryList with one Select per allowlist term (at most eventsChunk providers and eventsChunk IDs), so no
	// Select holds more than one provider-by-ID block and the nesting is the shallowest the table allows.
	eventsQueryPerRow
	// eventsQueryFlat: the plain XPath the recorder used before the provider table (develop before PK-EVENTS), for the original
	// rows only: disk, Ntfs and volmgr storage IDs, Resource-Exhaustion-Detector 2004 and WAS on System; Application Error
	// 1000/1001/1002 and .NET Runtime 1026 on Application. It was accepted on live hosts. The new events and the miniport 129
	// rows are not read in this form.
	eventsQueryFlat
)

// eventsQueryForms is the order the forms are tried in.
var eventsQueryForms = []eventsQueryForm{eventsQueryStructured, eventsQueryPerRow, eventsQueryFlat}

// code is the form's fixed word, as recorded in the manifest note.
func (f eventsQueryForm) code() string {
	switch f {
	case eventsQueryStructured:
		return "structured"
	case eventsQueryPerRow:
		return "per-row"
	case eventsQueryFlat:
		return "flat"
	}
	return "unknown"
}

// eventsQuery builds one channel's subscription query in the given form.
func eventsQuery(channel uint8, form eventsQueryForm) string {
	switch form {
	case eventsQueryPerRow:
		name := eventsChannelLogName(channel)
		var b strings.Builder
		b.WriteString(`<QueryList><Query Id="0" Path="` + name + `">`)
		for _, t := range eventsTerms(channel) {
			b.WriteString(`<Select Path="` + name + `">*[System[` + eventsSelectPredicate([]eventsTerm{t}) + `]]</Select>`)
		}
		b.WriteString(`</Query></QueryList>`)
		return b.String()
	case eventsQueryFlat:
		return eventsXPathFlat(channel)
	}
	return eventsXPathSubscribe(channel)
}

// eventsFlatRows is the allowlist as it was before the provider table, kept only for the flat fallback query.
var eventsFlatRows = []struct {
	channel  uint8
	provider string
	ids      []uint32
}{
	{1, "disk", eventsDiskIDs},
	{1, "Ntfs", eventsDiskIDs},
	{1, "volmgr", eventsDiskIDs},
	{1, "Microsoft-Windows-Resource-Exhaustion-Detector", []uint32{2004}},
	{1, "Microsoft-Windows-WAS", []uint32{5002, 5009, 5011, 5013, 5021, 5057, 5074, 5079, 5080, 5117, 5186}},
	{2, "Application Error", []uint32{1000, 1001, 1002}},
	{2, ".NET Runtime", []uint32{1026}},
}

// eventsXPathFlat is the pre-PK-EVENTS subscription query: one plain XPath, a flat "or" of (provider and (id or id ...)).
func eventsXPathFlat(channel uint8) string {
	var b strings.Builder
	first := true
	for _, a := range eventsFlatRows {
		if a.channel != channel {
			continue
		}
		if !first {
			b.WriteString(" or ")
		}
		first = false
		fmt.Fprintf(&b, "(Provider[@Name='%s'] and (", a.provider)
		for i, id := range a.ids {
			if i > 0 {
				b.WriteString(" or ")
			}
			fmt.Fprintf(&b, "EventID=%d", id)
		}
		b.WriteString("))")
	}
	return fmt.Sprintf("*[System[(%s)]]", b.String())
}

// eventsChannelLogName maps the fixed channel enum to its log name.
func eventsChannelLogName(channel uint8) string {
	for _, ch := range eventsChannels {
		if ch.num == channel {
			return ch.name
		}
	}
	return ""
}
