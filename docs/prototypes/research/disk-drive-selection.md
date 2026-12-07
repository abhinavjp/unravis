# Disk space card: choosing which drives are watched

Research only, nothing built. Code read on the working tree of D:\Scratch\bb-fid.

## Part 1: what the app does today

**Correction to the premise.** The card shows only the recordings drive, but the recorder already writes every fixed drive into each sample.

- Card: `diskCard` (web/src/lib/blackboxAreas.ts) reads one number, `item.facts.freePercent`. It comes from `Sample.DiskFreePct` (internal/blackbox/sample.go) and the status field `freePct` (recorder.go, near line 629). That is the drive holding the recordings folder only.
- Detail view: `statusFacts` case `'disk'` (web/src/lib/blackboxDetail.ts) shows one drive letter taken from the folder path, plus free, used, the floor and days kept.
- Fallback: `readDrive` and `withDriveFacts` (web/src/lib/blackboxDriveFacts.ts) fill in the card from the drives route when the recorder sent no number. They only look at the recordings drive's letter.
- One-drive read: `OSDisk.Free` (internal/blackbox/diskspace_windows.go) calls `GetDiskFreeSpaceEx` on the nearest existing folder.
- Floor: `MinFreePercent` (default 10, max 50; config.go) is used by housekeeping (housekeeping.go, `disk.Free(s.dir)`). Older files are removed and recording pauses if that drive stays below the floor. It always refers to the recordings drive. A drive selection must never change this.
- Already recorded but not shown: `Sample.Volumes` holds `{d: letter, p: free %, f: free bytes}` for every fixed drive. This is BL-802 (docs/blackbox/BL-802-footprint.md). `volumeCache` and `OSVolumes` (volumes.go, volumes_windows.go) read it at most once a minute, cap it at 16 drives, and skip removable, network and optical drives on purpose. I found no screen, chart lane or importer that reads it back. Only the offline CLI group list carries it (internal/clioffline/blackbox_group.go). The chart lane `LogicalDisk\% Free Space (recordings-volume)` (web/src/lib/tracing/bbLanes.ts) uses `DiskFreePct`. BL-802 is still unticked in docs/BACKLOG.md.
- Drives route: `GET /api/blackbox/this-pc/drives` (`bbDrives`, internal/server/blackbox_drives.go, `listDrives` in blackbox_drives_windows.go). Fields: `letter`, `label`, `type` (fixed, removable, network or other), `system` (the Windows drive), `freeBytes` and `totalBytes` (null if unreadable). Network drives get no label or space on purpose, because they can hang. It is marked ui-only for the wizard (blackbox_routes_parity_test.go, testdata/parity-routes.txt), with no CLI or MCP twin.

**What a selection needs.**
1. Config: one new field in `Config` (config.go), for example `diskDrives: { mode: "all" | "selected" | "recording", letters: ["C","D"] }`. Absent means today's behaviour. It must be added to `Validate` (letters A to Z, at most 16, no duplicates).
2. Recorder: `fixedVolumes` filters the `OSVolumes` result by mode and letters. That is still one `GetDiskFreeSpaceEx` per chosen fixed drive per minute. The card's one number needs no change.
3. Readback: a new status field or series read of `volumes`. Today nothing returns it to the app.
4. Storage and apply: `Config` is saved in blackbox.json. `DisallowUnknownFields` (config.go:554) means an older recorder rejects the new key. Reuse the "too old" gate that custom ticks use (`recorderTakesCustomTicks`, `recordTooOld`, blackbox_record.go).

**Which path to reuse.** The "What to record" path is the template: GET and POST `/api/blackbox/this-pc/record` (`bbRecordGet`, `bbRecordSet`), `planRecord`, then `bbApplyHeld`, which saves and restarts the recorder. The picker saves only when Save is pressed (BlackboxRecordPick.svelte). Its catalogue is `internal/blackbox/items` with `Patch.Apply`. The drive choice is not a tick in that catalogue, so the lighter way is a sibling route `/api/blackbox/this-pc/disks` that follows the same get, plan, apply shape and the same `bbApplyHeld`. Adding it as a Recorder item would also work, but it forces list-shaped data into a boolean catalogue.

## Part 2: how other tools choose drives

- **Perfmon LogicalDisk**: one instance per drive letter plus `_Total`, picked by ticking instances. [LogicalDisk object](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-server-2003/cc784596(v=ws.10)), [askcore blog](https://learn.microsoft.com/en-us/archive/blogs/askcore/windows-performance-monitor-disk-counters-explained). The page says it covers "hard or fixed disk drives". I did not verify how removable, optical or network drives or new drives appear.
- **Datadog disk check**: monitors "all local partitions" by default, and Windows lettered drives work out of the box. Options are `device_include/exclude`, `mount_point_include/exclude` and `file_system_include/exclude` (regex, case ignored on Windows). Defaults: `all_partitions` false, global exclude `iso9660$` and `tracefs$`. Network shares need `create_mounts`. [Sample conf](https://raw.githubusercontent.com/DataDog/integrations-core/master/disk/datadog_checks/disk/data/conf.yaml.default), [docs](https://docs.datadoghq.com/integrations/disk/). New drives are not stated, but with no include list they match.
- **Telegraf disk input**: all mount points unless `mount_points` limits it. `ignore_fs` in the sample config is tmpfs, devtmpfs, devfs, iso9660, overlay, aufs and squashfs (optical and virtual types). The page does not mention Windows, new mounts or removable or network drives. [README](https://github.com/influxdata/telegraf/blob/master/plugins/inputs/disk/README.md).
- **Netdata diskspace**: every mount except the default exclusion lists, which cover system paths and network or FUSE types such as sshfs and gluster. New mounts are found every 15 s, and charts for unmounted disks are removed. A per-mount on/off switch exists. No Windows note. [Disk space](https://learn.netdata.cloud/docs/collecting-metrics/collectors/storage-and-filesystems/disk-space).
- **Windows Admin Center**: its Storage tool lists disks and volumes, but I could not find any page that says how it treats removable, network or optical drives. [Manage servers](https://learn.microsoft.com/en-us/windows-server/manage/windows-admin-center/use/manage-servers). Not verified.
- **Pattern**: everything is "all" by default, with exclusions for non-local or virtual types. Nobody here asks the person to tick drives by hand first.

## Part 3: recommendation

- **Options**: "All drives" (default), "Selected drives", "Only the recording drive".
  - All drives: every fixed drive, and a new fixed drive is included from the next read. This matches what `Volumes` already does.
  - Selected drives: a multi-select. Each row shows letter, label, type, total size and free space, using the `bbDriveInfo` fields. The recording drive is always ticked and cannot be unticked, because the floor depends on it.
  - Only the recording drive: today's behaviour. It is the saved state for old settings files with no field.
- **Removable and network drives**: shown but greyed out with a plain reason ("Not checked: a USB stick or network drive can disappear or hang, and the recorder never waits for one"). This matches the BL-137 ruling and the BL-802 rule. Optical drives are not shown.
- **Footprint**: no new timer. Per minute it makes one `GetLogicalDrives`, one `GetDriveType` per letter and one `GetDiskFreeSpaceEx` per chosen fixed drive, the same as the BL-802 budget (cached for a minute, at most 16 entries, under 1 KB per line). The existing read already waits at most 2 s (`volumesWait`) and runs in its own goroutine. Not measured live, as the BL-802 footprint doc says.
- **CLI, MCP and Code Mode** (UI parity rule; the existing twins are `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record` and `unravis blackbox items | record get | record set`, `blackbox_routes_parity_test.go`):
  - A list-drives read. Today `/this-pc/drives` is ui-only, so it must become a read-only tool.
  - A get-selection read, plus a set-selection plan (never writes, like `blackbox_set_record`) via a `.../disks/plan` route. The real write stays window-only (BBM-1).
  - Map the new routes in `blackboxRouteMap` and `parity-routes.txt`, and add the tools to the capability docs (internal/capabilities/docs.go, internal/clicap/matrix.go).

## Not verified

- Live behaviour with real removable or network drives, and live `GetDiskFreeSpaceEx` timing on many drives.
- Perfmon and Windows Admin Center treatment of removable, optical and network drives and new drives.
- Whether any screen outside the files I read uses `Sample.Volumes` (grepped internal/, web/src and cmd/ only).
