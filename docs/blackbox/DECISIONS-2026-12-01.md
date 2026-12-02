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
