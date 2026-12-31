# Blackbox decisions taken without the owner (2026-12-01)

The owner's standing rule is: decide small choices, pick the safest option, write it down, flag it for a later look. Nothing here is built. Each decision says what would change it.

Rules used to pick the safest option: offline-safe, read-only, no new outbound call without an opt-in, no new load on the server, no unverified number written into a recording.

## 1. `update --check` (network)

**Decision: do not add a network check verb.** `unravis-blackbox update-status` (PR 558) is the check: it reads only the program folder and the settings, with no network. The recorder's own service updater already asks the feed on its own interval and reports the result in `/status` (`internal/blackbox/selfupdate.go`, `CheckOnce`, `Status`). A second, on-demand outbound path would add a new network call and a second way to hit the feed, for a question the status already answers.

**What would change it:** an owner request for an on-demand check. Then it ships as an explicit opt-in flag on `update-status` (for example `--online`), refused when the settings say updates are off, using the same updater code as the service (no second client).

## 2. BL-803 (VM `stealPct`)

**Decision: keep the field, read nothing yet.** The VMware counter for CPU stolen time is known only by name (`vm-probe` lists it); its unit is not verified on any real VMware guest. Writing a guessed unit would put a wrong number into every recording, which is worse than a missing one. The field stays (the charts already read it when present) and stays empty.

**What would change it:** the output of `unravis-blackbox vm-probe` from a real VMware guest. Then the read is a one-counter addition to `vm.go` through the same tolerant PDH path, with its footprint line.

## 3. BL-818 (dynamic port range, TIME_WAIT share)

**Decision: do not build the range read now.** Findings on a Windows 11 PC (read-only commands):
- `netsh int ipv4 show dynamicport tcp` and `Get-NetTCPSetting` both give the range (49152, 16384 ports here), but each starts a process or a WMI query. The recorder never starts child processes while recording (only the elevation helper does), so a read through either is a new kind of load.
- The registry has no value for the range at the default setting (`MaxUserPort` and `TcpTimedWaitDelay` are absent and ignored by modern Windows), so a registry read would silently report nothing or a stale legacy value.
- No documented Win32 call returns the range.

Assuming the default range for a share would be a wrong number on any server where it was changed, which are exactly the servers where the answer matters.

**What would change it:** an owner go for one hourly WMI read (`MSFT_NetTCPSetting`) with a measured footprint, or a documented API found later. The TIME_WAIT count itself is already recorded (`host.tcp`), so a person can compare it with the range by hand today.

# Addendum, 2026-12-26

The decisions above stand as written on 1 December. This is what a second look found.

## BL-803 (VM `stealPct`): still nothing recorded

**What is documented.** The value behind the counter has a unit. VMware's Guest API says `VMGuestLib_GetCpuStolenMs` gives "the number of milliseconds that the virtual machine was in a ready state (able to transition to a run state), but was not scheduled to run", and `vmGuestLib.h` in open-vm-tools says "CPU stolen time. The time (in ms) that the VM was runnable but not scheduled to run."

**What is not documented.** The recorder reads the Windows counter `\VM Processor(...)\CPU stolen time`, not that function. No VMware or Broadcom page we found gives:
1. the counter type VMware Tools registers. Windows formats a value by that type, so the type decides whether a formatted reading is a running total, a rate or a percent;
2. whether `_Total` is a sum over the virtual processors. The Guest programming guide says so for its newer figure `vm.cpu.contention.cpu` ("reported as a sum across VCPUs") and calls stolen time "similar"; it does not say it for stolen time.

**Why the documented unit cannot simply be applied.** Published formatted readings are not running totals in milliseconds:
- one capture reads `5E-06` at a 2 s interval. That is exactly what Windows gives for 1 raw unit in a counter declared as a 100 ns percent timer (100 x 1 / 20,000,000). This is our inference from one sample. If it is right, the formatted number is 10,000 times too small as a percent;
- another user reports about 0.04 on busy servers and multiplies by 60,000 to match vCenter, which fits a different reading of the same number.
- windows_exporter treats the raw counter as cumulative milliseconds. That agrees with the SDK, but it is another project's assumption, not a VMware document.

A delta over the formatted value would therefore be wrong, and choosing a factor would be a guess. `stealPct` stays empty.

**What settles it.** One `unravis-blackbox vm-probe` on a VMware guest with some CPU contention. The probe now also prints the raw number and the counter type of each reading, per instance, which answers both open points. The alternative is to call the documented function in VMware's `vmGuestLib.dll`; that means loading another vendor's library into the recorder and was not done.

**Hyper-V guests.** We found no documented counter or call for stolen time inside a Windows guest on Hyper-V. The Hyper-V figures (such as `Hyper-V Hypervisor Virtual Processor\CPU Wait Time Per Dispatch`) belong to the host. Nothing is recorded, and none is invented.

Sources, read 2026-12-26:
- https://developer.broadcom.com/xapis/vsphere-guest-api/latest/guest_sdk_GuestApi.4.3.html
- https://raw.githubusercontent.com/vmware/open-vm-tools/master/open-vm-tools/lib/include/vmGuestLib.h
- https://docs.vmware.com/en/VMware-vSphere/8.0/vsphere-guest-sdk-programming-guide/GUID-53033149-35AA-406F-B77C-95BBF376C7CA.html
- https://rvdnieuwendijk.com/2012/06/19/use-performance-monitor-to-get-vm-performance-statistics/ (`5E-06`)
- https://community.broadcom.com/vmware-cloud-foundation/discussion/win2012-and-cpu-stolen-time (0.04, times 60,000)
- https://raw.githubusercontent.com/prometheus-community/windows_exporter/v0.31.3/internal/collector/vmware/vmware.go

## BL-818 (dynamic port range): built, off by default

The condition was an owner go for one hourly WMI read. The owner's message of 26 December ("Finish every outstanding collector", cmsg_01VVUHoHEyyvssnDwyqE3iAcAsnyXHhRkhndDtyDGLdVEh) is taken as that go. No better documented call was found.

- `host.tcpports` is a collector setting, off unless switched on. It is part of the `tcp` group.
- The range comes from `MSFT_NetTCPSetting` through COM inside the recorder. The recorder starts no process. WMI may start its own provider host (`WmiPrvSE.exe`), as it does for any WMI query.
- A range that cannot be read is absent with a fixed word. The Windows default is never assumed.
- IPv6: the class documents one range and names no address family, while `netsh` keeps one per family. The value is recorded for IPv4 only, where a Windows test compares it with `netsh`. IPv6 gives its TIME_WAIT count and the word `ipv6-range-not-published`.
- The figure is called "TIME_WAIT connections on range ports, per 100 ports of the range". It is not "ports used". One local port can serve several remote addresses, so it can pass 100 with ports still free, and one busy remote can run out of ports well below 100. It also counts a service that listens on a port inside the range.

Sources: https://learn.microsoft.com/en-us/previous-versions/windows/desktop/nettcpipprov/msft-nettcpsetting and https://learn.microsoft.com/en-us/troubleshoot/windows-server/networking/default-dynamic-port-range-tcpip-chang
