# FID-22 footprint: which drives and shares the Disk space card watches

Backlog FID-22. Code: `internal/blackbox/diskdrives.go`, `diskrows.go`, `diskshare.go`, `volumes.go`. Contract: `docs/blackbox/FID-22-contract.md`.

This extends the BL-802 volume read (`docs/blackbox/BL-802-footprint.md`). It is not a new collector: no new timer, no new sample field, no new agent. The one new thing the recorder reads is a network share, and that read never runs on the sample path.

## Budget

| Budget | Value | Enforced by |
|---|---|---|
| Drives and paths at once | At most 16 together: letters, shares and the recording drive. One number, shared with BL-802 (`MaxVolumes`) | `TestDiskBudgetCapsDrivesAndSharesAt16`, `TestDiskDrivesValidate`, `TestDiskDrivesRecordingDriveCountsToward16`, `TestComposeDiskStatusCapsAt16KeepsRecordingAndShares` |
| Local drive read | Once a minute, cached (BL-802 cache unchanged): one `GetDriveType`, one `GetDiskFreeSpaceEx` and one `GetVolumeInformation` (the label) per fixed drive. With "recording" or "selected" the other letters are not even classified. Removable, network and optical drives are never asked for space | `TestVolumesCachedForAMinute`, `TestDiskBudgetSkipLeavesUnwatchedLettersAlone`, `TestDiskFilterModes`, `TestOSVolumesRealRead` |
| Share read | Each share on its own goroutine at background priority (`THREAD_MODE_BACKGROUND_BEGIN`: lowest CPU, I/O and memory priority), at most once a minute per share, at most ONE read outstanding per share. No timeout: a slow share is waited for | `TestShareReadOncePerMinute`, `TestShareSlowReadWaitsWithLastGoodAndNeverPilesUp`, `TestDiskBudgetStuckSharesUseOneGoroutineEach` |
| Sample path | A stuck share never delays a sample. The tick only starts due reads (a lock and a time check per share) and never waits for one | `TestStuckShareDoesNotDelayASample` (20 ticks, one share hung, every tick under 500 ms, 21 samples written, 2 reads started), `TestDiskBudgetPollBetweenReadsAllocatesNothing` |
| Goroutines and threads | Normally 0 between reads. At most 16 (one per share) while every share is stuck, however long it lasts | `TestDiskBudgetStuckSharesUseOneGoroutineEach` (an hour of polls, goroutine count flat) |
| Memory | Rows: at most 16 of about 200 bytes, replaced each minute. Share state: 16 small structs | `TestComposeDiskStatusCapsAt16KeepsRecordingAndShares` |
| Disk | Nothing written. A read is a few system calls. Shares are NOT written into the sample line (a line holds drive letters only, never a path). 16 drives at their widest values add 751 bytes to a sample line, under the BL-802 limit of 1 KB | `TestDiskBudgetSampleLineUnderBL802Limit`, `TestSharesNeverEnterTheSampleLine` |
| SQL load | None | n/a |
| Floor | `MinFreePercent` and housekeeping still read the recording drive only; no selection changes them | `TestDiskDrivesDoNotTouchTheFloor` |

## Measured on the build PC (6 Dec 2026)

Intel Core i9-14900K, Windows 11, Go benchmarks (`go test ./internal/blackbox -run '^$' -bench 'ReadThreeDrives|ReadSixteenDrives|PollSixteenSharesNotDue' -benchtime=2s -count=3`), real system calls, nothing written to disk. The build PC has two fixed drives (C: and D:), so the 3-drive and 16-drive runs cycle over those two: the per-drive cost is the figure that carries over.

| Benchmark | ns/op | B/op | allocs/op |
|---|---|---|---|
| `BenchmarkReadThreeDrives` (3 reads, labels on) | 70,200 to 71,800 | 56 | 6 |
| `BenchmarkReadSixteenDrives` (16 reads, labels on) | 344,300 to 351,200 | 320 | 32 |
| `BenchmarkPollSixteenSharesNotDue` (what each sample pays for 16 shares between reads) | 125 to 127 | 0 | 0 |

That is about 23 microseconds per drive. The cap (16 drives) costs about 0.35 ms once a minute, which is under 0.001 percent of one core. Between reads each sample pays about 125 ns for 16 shares.

## Not measured

- A real network share. No share was available on the build PC, so the share read is proven with fakes (a blocking reader, Windows error numbers) and by `TestOSSharesRealRead` on a local folder and on a letter this PC does not have (Windows answers path not found). Its real call time, a real slow server, and the real wording of the answers from a file server are not verified.
- The recorder on UK-01 is read only with nachi's own message.
- A read that Windows never answers keeps its goroutine and thread until Windows does (a system call cannot be cancelled). That is at most one per share, so at most 16. A settings change restarts the recorder and leaves such a goroutine behind until Windows answers.
- Share reads run as the recorder's account (SYSTEM), so that machine account signs in to the file server. The logs catalogue still refuses shares (SEC-07, untouched); a share is read here only because the owner names it in the picker.
