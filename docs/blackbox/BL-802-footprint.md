# BL-802 footprint: free space of every volume

Each sample may now carry `volumes`: the free percent (one decimal) and free bytes of every fixed local drive, by drive letter only.

| Budget | Value | Enforced by |
|---|---|---|
| CPU / IO | At most one `GetLogicalDrives`, one `GetDriveType` per letter and one `GetDiskFreeSpaceEx` per fixed drive, once a minute. Samples in between reuse the reading (no call). No new timer; the read happens on the existing tick. | `TestVolumesCachedForAMinute`: 3 samples inside a minute call the lister once |
| Memory | At most 16 entries of about 40 bytes, replaced each minute | `TestVolumesCapAt16`: the 17th volume is dropped |
| Disk | 16 volumes add under 1 KB to a sample line (measured over a fake: 639 bytes is the marshalled `Sample` that `TestVolumesJSONUnder1KB` builds, holding only the 16 volumes with 12-digit sizes plus the always-present empty fields (`v`, `run`, `seq`, `t`); a real sample line carries the other metrics on top of this, so 639 is the volumes' share, not a whole real line) | `TestVolumesJSONUnder1KB` |
| SQL load | None | n/a |

Left out, never zero: removable, network and optical drives (they are not asked for space, so a sleeping network share or empty drive cannot stall the sample), any fixed drive whose read fails, and any fixed drive that reads without error but reports a total size of 0.

Cap: when more than 16 fixed volumes exist, the first 16 in the lister's order (drive letter order) are recorded and the rest are not recorded at all.

Not measured live: the real call time of `GetDiskFreeSpaceEx` on a server with many drives, and a drive that hangs (the read runs in its own goroutine and the tick waits at most 2 s for it, then uses the last reading). All figures above are over fakes.
