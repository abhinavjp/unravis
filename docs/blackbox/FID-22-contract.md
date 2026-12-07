# FID-22 contract: the recorder side of "which drives to watch"

For the next packet (HTTP routes, CLI, MCP, Code Mode) and the one after (the picker UI). Code: `internal/blackbox/diskdrives.go` (config), `diskrows.go` (status rows), `diskshare.go` (share reads). Footprint: `docs/blackbox/FID-22-footprint.md`. Prototype: `web/prototype/drives/blackbox-status-PROTOTYPE-drives.html`.

## 1. blackbox.json: `diskDrives`

```json
"diskDrives": {
  "mode": "selected",
  "letters": ["E"],
  "shares": ["\\\\fileserver\\backups", "E:\\Archive"]
}
```

| Field | Rules |
|---|---|
| `mode` | Required when the object is present. `"recording"` (only the recording drive), `"all"` (every fixed drive, including one added later), `"selected"` (the recording drive plus `letters`). |
| `letters` | Only with `"selected"`; with the other two a non-empty list is refused, not ignored. One capital letter A to Z each, no duplicates. The recording drive may be listed or left out: it is always watched. |
| `shares` | Allowed in every mode. Full paths: `\\server\share[\folder]` or a folder on a drive letter such as `E:\Archive` (a bare `E:\` is accepted for a drive that is not otherwise watched, so a USB stick can be watched on purpose; it is refused when the letter is already listed or is the recording drive). Stored in ONE spelling: capital drive letter, no trailing or repeated backslashes, `.` and `..` resolved (a `..` can never climb above its share). A path that is not already in that spelling is refused with `must be written as "<spelling>"`. |
| Limits | At most 16 drives and paths together, counting the recording drive. Raw `letters` + `shares` over 16 is refused; so is the count with the recording drive added. No duplicate shares (case ignored). |
| Absent | Changes nothing (see section 4). The object is `omitempty`: a default or old settings file never carries the key. |

Validation lives in `Config.Validate` (so `ParseConfig`, `LoadConfig` and `SaveConfig` all refuse a bad value with an error wrapping `ErrInvalidConfig`). The picker should call `blackbox.NormalizeDiskPath(raw) (string, error)` BEFORE saving: it returns the stored spelling, or the plain sentence to show next to the box. Its messages are the prototype's (empty, "looks like a script", over 260 characters, slashes, relative or one-backslash paths, missing server name, spaces in a server name, no share name, forbidden characters `* ? " < > | :`, above its share). The list-level messages of the prototype ("already in the list", "up to 16") are the caller's to produce, from `Validate` or its own check.

Helpers: `RecordingLetter(folder) string`, `(*DiskDrivesSettings).EffectiveMode()` (absent reads as `"recording"`), `NormalizeDiskPath`.

## 2. Capability gate

`blackbox.CapDiskDrives = "disk.drives"`, in `RecorderCapabilities()` and so in `/status` `capabilities`. `blackbox.SupportsDiskDrives(caps)`. `LoadConfig` uses `DisallowUnknownFields`, so a recorder without this capability REJECTS a blackbox.json that holds `diskDrives`. The save route must refuse (or offer the update) when the recorder's capabilities lack it, exactly like `recorderTakesCustomTicks` / `recordTooOld` do for custom ticks.

## 3. /status: the `disks` key

Present only when blackbox.json has `diskDrives`; `omitempty` otherwise, so a Blackbox without a selection answers byte for byte as before (the golden body test only gains the capability word).

```json
"disks": {
  "mode": "selected",
  "rows": [
    {"letter":"C","label":"Windows","type":"fixed","state":"ok","freePercent":5.1,"freeBytes":22883000000,"totalBytes":448600000000,"lastGoodAt":"2026-12-06T10:00:15Z"},
    {"letter":"D","label":"NonWindows","type":"fixed","recording":true,"state":"ok","freePercent":63.5,"freeBytes":349600000000,"totalBytes":550500000000,"lastGoodAt":"2026-12-06T10:00:15Z"},
    {"letter":"F","type":"removable","state":"skipped"},
    {"path":"\\\\fileserver\\backups","type":"share","state":"waiting","freePercent":43.9,"freeBytes":1580000000000,"totalBytes":3600000000000,"lastGoodAt":"2026-12-06T09:56:15Z"},
    {"path":"\\\\old\\share","type":"share","state":"unreachable","reason":"notFound","lastGoodAt":"2026-12-06T08:00:00Z"}
  ],
  "more": 0
}
```

`mode` is `recording`, `all` or `selected`. `rows` holds at most 16 rows: local drives in letter order, then shares in the order saved. `more` (omitted when 0) counts local drives left out because the 16 rows were full; shares and the recording drive are never dropped. Rows appear after the first sample; before that `rows` is `[]`.

Row fields (exactly one of `letter` and `path`):

| Field | Meaning |
|---|---|
| `letter` | Drive letter of a local drive, `"D"`. |
| `path` | The stored spelling of a share or folder. |
| `label` | Volume label of a fixed drive, when Windows gave one. Never for removable, network or optical drives. |
| `type` | `fixed`, `removable`, `network` (a mapped network letter), `optical`, `other`, `share` (a `\\server\share` path), `folder` (a folder on a lettered drive). |
| `recording` | `true` on the drive that holds the recordings, the only one whose floor stops the recording. Omitted otherwise. |
| `state` | `ok`, `waiting`, `unreachable` or `skipped` (below). |
| `reason` | Only with `unreachable`: `notFound`, `accessDenied`, `unavailable`, `notReady` or `unreadable`. A closed set: never raw error text, because `/status` is plain HTTP. |
| `freePercent`, `freeBytes`, `totalBytes` | The last good reading (percent has one decimal). Present with `ok` and `waiting`. Absent with `unreachable` and `skipped`. |
| `lastGoodAt` | UTC time of the last good reading. The caller shows the age. Present with `ok` and `waiting`; an `unreachable` share that once answered keeps it. |

States:

- `ok`: read at the last attempt.
- `waiting`: LOAD NOT DURATION (owner rule, 29 Nov). A read is outstanding for more than 2 s, or the last read ended in something that is not Windows saying the path is gone (a timeout, an unknown error), or a share has not answered yet. It keeps the last good value and `lastGoodAt`. Never an error, never timed out. The prototype's wording is "Still waiting for this share. Last read 43% free, 4 min ago."
- `unreachable`: Windows itself answered path not found (`notFound`: errno 2, 3, 53, 67, 123, 161, 206), network unavailable (`unavailable`: 51, 55, 59, 64, 1201, 1203, 1222, 1231, 1232), access denied (`accessDenied`: 5, 65, 1219, 1260, 1326, 1909) or not ready (`notReady`: 21); any other errno stays `waiting`; `unreadable` is a local fixed drive that answered with no size. The row is tried again every minute. The prototype's wording is "Windows says: not found".
- `skipped`: shown but never read: a removable, mapped network or optical letter that was chosen in `selected` or `recording` mode. In `all` mode these are not listed at all.

A chosen letter this PC does not have (a disk that was removed) is an `unreachable` row with `reason: "notFound"`.

Local drives are read once a minute with the BL-802 cache; if that read ever hangs past 2 s their `ok` rows read `waiting` with the last values. Shares are read each on its own goroutine at most once a minute; the HTTP route never reads a drive or a share itself, it only reports `Recorder.Status().Disks`.

The `/status` key list test (`status_contract_test.go`) and `TestBuildStatusDocJSONFieldNames` are unchanged on purpose: they build a status with no selection, so `disks` is absent and their key lists still hold. `TestStatusDocDisksKey` pins the key and the row shape when a selection is present.

## 4. Absent changes nothing, and what "absent" means to a screen

There are two readings of "absent" and they must not be mixed:

- Recorder: with no `diskDrives` every fixed drive is STILL written into `Sample.Volumes` (BL-802), no label is read, every letter is classified as before, and `/status` has no `disks`.
- Picker / card: an absent object reads as `"recording"` (the Disk space card shows the recording drive today, and the prototype's old-file state is "Only D: is watched"). `(*DiskDrivesSettings)(nil).EffectiveMode()` returns it. Once the owner saves any selection the sample line is filtered to match (`recording` writes only the recording drive, `selected` the recording drive plus its letters, `all` every fixed drive).
- Shares and folders are never written into a sample line, which holds drive letters only. They live in `/status` `disks` only.

The recording drive's floor (`minFreePercent`, 1 to 50, default 10) is not part of the selection and is never changed by it.

## 5. What the next packets need to do

- Routes: a sibling of the record route (`/api/blackbox/this-pc/disks`: get, plan, apply through `bbApplyHeld`). Get = the saved `diskDrives` (or `{"mode":"recording"}` for absent) plus the live `disks` rows from `/status` when the recorder reports the capability. The existing `/api/blackbox/this-pc/drives` (letter, label, type, system, free and total bytes, no network reads) still feeds the list of fixed and removable drives in the picker. Another server: rows come from its `/status` `disks`, read only.
- Save: validate with `Config.Validate`, refuse without `CapDiskDrives`, and keep `NormalizeDiskPath` on every share typed.
- A settings change restarts the recorder (the selection is read once at start).
- CLI parity uses `unravis blackbox disks get` and `unravis blackbox disks plan`. The corresponding MCP tools and Code Mode bindings are listed in [FID-22 API](FID-22-api.md).
- Privacy: a share path (server and share name) is in `/status` for any holder of the read key, and the recorder's account signs in to that server to read it. Say so in the picker's footing; the logs catalogue's SEC-07 refusal of shares is separate and untouched.
