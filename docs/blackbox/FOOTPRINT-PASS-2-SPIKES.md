# Pass 2, spikes

## What the spike was
Live beat lines showed two periodic spikes: group `sqlHost` 365-770 ms in one round per ~5 minutes, group `dumps` 110-190 ms in one round per ~5 minutes.

- `sqlHost`: confirmed in code. `sqlRediscoverEvery = 5 * time.Minute` in `sqlhost.go` is a safety net in `discoveryWanted`: after a process-set change and 5 minutes since the last discovery, it re-reads the PDH object list (`PdhEnumObjectsW`, bRefresh=TRUE in `sqlhost_windows.go`), which refreshes every performance library on the machine. (Note: the net only fires when a process change happened in that round, so the live 5-minute cadence is the net combined with ordinary process churn.)
- `dumps`: confirmed. `dumpsEvery = 5 * time.Minute`; each scan lists up to 500 entries and stats each dump.

## The change
- `sqlRediscoverEvery` 5 min -> 30 min. Signature change (`sqlSig`), `sqlRecheckTicks` and due retries are untouched.
- `dumps`: `scanDumps` also returns the folders it opened. Next round `dumpsFingerprint` hashes the modified time of the roots and those folders (one `Lstat` each); if it equals the last scan's, the cached result is emitted. A new, removed or renamed dump/sub-folder moves its parent's time, so it is noticed on the next scheduled scan as before. Never skipped when: the last scan was truncated or had unreadable roots; a listed dump is under 10 minutes old (a growing file does not move its folder's time); a full scan is over an hour old.

## Before / after
Measured as call counts in tests, not CPU (`TestDumpsUnchangedFoldersSkipRescan`, `TestSQLDiscoveryWantedSignature...` in `perf_share_test.go`):
- sqlHost: forced discovery at t+5 min: before yes, after no; at t+30 min yes. Engine signature change: discovers at once, as before.
- dumps: 4 scheduled rounds on unchanged folders: before 4 full scans, after 1; a changed folder: scanned on the next round; emitted data equals a full scan.

## Still unmeasured on the server
Real CPU of the two spikes before and after; whether another group (iis/w3wp resolver in `resolve_map_windows.go`) also refreshes the PDH list in the same round (not checked, not changed); a dump rewritten in place long after it settled, without any folder change, is only picked up within an hour.
