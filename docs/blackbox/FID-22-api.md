# FID-22 API: the HTTP contract of "which drives to watch"

For the packet that builds the picker UI. Recorder side: `docs/blackbox/FID-22-contract.md` (config, capability, `/status` `disks`). Code: `internal/server/blackbox_disks.go` (get, plan, apply) and `blackbox_diskpath.go` (the path test). Parity twins are in section 7.

All routes are on the app's own server (the same session as the record routes), JSON in and out, for the Blackbox on THIS PC only. They need a Blackbox installed here and readable settings; otherwise they answer the same two 422 shapes as the record routes (`reason` `not-installed` or `config-unreadable`, see section 6).

| Route | What | Writes? | Who |
|---|---|---|---|
| `GET /api/blackbox/this-pc/disks` | the saved choice, the drives of this PC, the recorder's rows, whether the recorder takes the setting | never | window, CLI, MCP, Code Mode |
| `POST /api/blackbox/this-pc/disks/plan` | check a whole choice, say what it would change | never | window, CLI, MCP, Code Mode |
| `POST /api/blackbox/this-pc/disks/test` | check ONE share or folder (never waits, poll it) | never (it reads the path) | window only |
| `POST /api/blackbox/this-pc/disks` | save the choice and restart the recorder | blackbox.json | window only |

A choice is always sent WHOLE. A plan or a save replaces the saved `diskDrives`; there is no add or remove. The picker holds the draft and sends all of it.

## 1. The choice

```json
{ "mode": "selected", "letters": ["E"], "shares": ["\\\\fileserver\\backups", "E:\\Archive"] }
```

| Field | Rules |
|---|---|
| `mode` | Required. `recording` (only the recording drive), `all` (every fixed drive, including one added later) or `selected` (the recording drive plus `letters`). Case is ignored. |
| `letters` | Only with `selected`. A letter may be written `e`, `E` or `E:`; the answer always gives `E`. The recording drive may be listed or left out: it is always watched. |
| `shares` | Any mode. Full paths: `\\server\share[\folder]` or a folder on a drive such as `E:\Archive`. They are stored in ONE spelling (capital drive letter, no repeated or trailing backslashes, `.` and `..` resolved); the answers carry the stored spelling, so show THAT after "Add". |
| `check` | Plan and test only, optional: also read each new share (section 4). A save ignores it. |

Limit: 16 drives and paths together, the recording drive counted. Choosing `recording` on a Blackbox whose file has no choice yet IS a change (the recorder then writes only the recording drive into each sample line); the screen should say so only through `changed`, not by guessing.

## 2. GET /api/blackbox/this-pc/disks

```json
{
  "saved": false,
  "selection": { "mode": "recording", "letters": [], "shares": [] },
  "recordingDrive": "D",
  "recorderTakesIt": true,
  "drives": [
    { "letter": "C", "label": "Windows", "type": "fixed", "system": true, "freeBytes": 22883000000, "totalBytes": 448600000000, "pickable": true },
    { "letter": "D", "label": "NonWindows", "type": "fixed", "system": false, "freeBytes": 349600000000, "totalBytes": 550500000000, "pickable": true, "recording": true },
    { "letter": "F", "label": "", "type": "removable", "system": false, "freeBytes": null, "totalBytes": null, "pickable": false,
      "note": "Not read: a USB stick, network drive or optical drive can disappear or hang, and the recorder never waits for one." }
  ],
  "disks": { "mode": "recording", "rows": [ { "letter": "D", "type": "fixed", "recording": true, "state": "ok", "freePercent": 63.5, "freeBytes": 349600000000, "totalBytes": 550500000000, "lastGoodAt": "2026-12-06T10:00:15Z" } ] }
}
```

- `saved` is false when blackbox.json has no `diskDrives`. `selection` then reads `{"mode":"recording","letters":[],"shares":[]}` (the old-file state: "Only D: is watched"). `letters` and `shares` are always lists.
- `recordingDrive` is `""` when the recordings folder is not on a lettered drive. That drive is always watched: show it ticked and locked.
- `recorderTakesIt` is false, with `tooOld` (present only then) holding the fixed sentence `This recorder is too old to choose which drives to watch. Update it first.`, when the installed recorder does not report capability `disk.drives`, or cannot be asked (stopped, read from a folder). Disable Save and show `tooOld` plus the update offer. A recorder that cannot be asked counts as too old on purpose: it would refuse to start on a file with the new key. Plan and save refuse it the same way (section 6).
- `drives` is `GET /this-pc/drives` (same fields, still `null` for unreadable space) with `pickable` (true for a fixed drive: the only kind the recorder reads), `recording`, and `note` for a drive that is listed but never read. Another kind of drive can still be ticked; the recorder then shows it as `skipped`. No network is read for this list.
- `disks` is the recorder's own `/status` `disks` (contract section 3), unchanged: `mode`, `rows` (state `ok`, `waiting`, `unreachable`, `skipped`; `reason` only with `unreachable`: `notFound`, `accessDenied`, `unavailable`, `notReady`, `unreadable`; `lastGoodAt` is UTC, show the age) and `more`. It is ABSENT when the recorder reports none (too old, stopped, no choice saved yet, or before its first sample) and `rows` is `[]` before the first sample. Poll this route about every 15 s for fresh rows; the recorder itself reads once a minute.
- Wording for the rows is the prototype's: `Still waiting for this share. Last read 43% free, 4 min ago.` for `waiting`, `Windows says: not found` for `unreachable` (map the reasons to Windows' words in the screen).

## 3. POST /api/blackbox/this-pc/disks/plan

Request: the choice (section 1), optional `"check": true`. Never writes, never restarts. Answer 200:

```json
{
  "changed": true,
  "before": { "mode": "recording", "letters": [], "shares": [] },
  "after":  { "mode": "selected", "letters": ["E"], "shares": ["\\\\fileserver\\backups"] },
  "saved": false,
  "addedLetters": ["E"], "removedLetters": [],
  "addedShares": ["\\\\fileserver\\backups"], "removedShares": [],
  "watching": 3,
  "recordingDrive": "D",
  "paths": [ { "path": "\\\\fileserver\\backups", "type": "share", "state": "waiting" } ],
  "notes": [ "F: is a removable drive. It is listed but never read, because it can disappear or hang.", "Saving restarts the recorder, so recording pauses for a few seconds." ],
  "settings": { "diskDrives": { "mode": "selected", "letters": ["E"], "shares": ["\\\\fileserver\\backups"] } }
}
```

- `after` is the NORMALISED choice: replace the draft's spellings with it.
- `changed` false means a save would write nothing (the file is left alone and the recorder is not restarted).
- `watching` counts the rows the card would show, the recording drive included (with `all`, the fixed drives of this PC).
- `paths` is present only with `check: true`, and holds one check (section 4) for each NEW share (in `addedShares`); shares already saved are the recorder's to report in `disks`. Plan again to see a `waiting` one finish. The request never waits for them.
- `notes` are plain sentences to show under the list, in this order: removable or optical drives chosen, then the restart note when `changed`.
- A refused choice is a 422 (section 6) and the plan lists EVERY problem found, so the screen can mark each box in one round trip.

## 4. POST /api/blackbox/this-pc/disks/test (the "Test" button)

Request `{"path": "\\\\fileserver\\backups"}`. Answer 200, at once, always:

```json
{ "path": "\\\\fileserver\\backups", "type": "share", "state": "waiting" }
```
```json
{ "path": "\\\\fileserver\\backups", "type": "share", "state": "ok", "freePercent": 43.9, "freeBytes": 1580000000000, "totalBytes": 3600000000000, "checkedAt": "2026-12-06T10:02:11Z" }
```
```json
{ "path": "\\\\old\\share", "type": "share", "state": "unreachable", "reason": "notFound", "checkedAt": "2026-12-06T10:02:11Z" }
```

LOAD NOT DURATION (owner rule, 29 Nov). The server never holds this request on the share:

- The first ask starts one read on its own goroutine and answers `waiting`. **Ask the same route again** (every 1 to 2 s) with the same path until `state` is `ok` or `unreachable`. The spelling of the path does not matter: it is normalised first, case ignored.
- At most ONE read is outstanding per path. Asking while it runs starts nothing and answers `waiting`. At most 16 reads run at once; a 17th path answers `waiting` and starts when a slot frees (keep polling).
- There is NO timeout. A slow share stays `waiting` for as long as Windows takes, and is never an error: show `Still waiting for this share. Nothing to do. Recording is not affected.` and keep the Save button as it is. The screen must not stop polling and call it failed.
- `unreachable` is said only when Windows itself answered: `notFound` (path or server or share not found), `accessDenied`, `unavailable` (network unavailable), `notReady`. Wording `Can't read <path>. Windows says: <reason>. Check the name, that the server is on, and that this PC may read it. Recording is not affected.` Any other error (a timeout, an unknown failure) is not an answer and stays `waiting`.
- A finished answer is kept for 15 s so every poller sees it, then the next ask reads afresh.
- The read is made by THIS program's Windows account, not the recorder's (the recorder reads as SYSTEM). `ok` here does not prove the recorder may read it; say so next to the result, and in the footing that the recorder's account signs in to that server.
- A bad path is a 422 (section 6) with `problems[0].field` `path`. Nothing is read.

## 5. POST /api/blackbox/this-pc/disks (save)

Request: the choice (section 1). Window only (BBM-1): the CLI, MCP and Code Mode only plan. Same checks as the plan, then the recorder gate, then one change at a time. Answer 200:

```json
{ "ok": true, "restarted": true, "wrote": true, "changed": true, "before": { }, "after": { }, "saved": false,
  "addedLetters": [], "removedLetters": [], "addedShares": [], "removedShares": [], "watching": 3, "recordingDrive": "D",
  "notes": [], "settings": { "diskDrives": { } } }
```

It is the plan's answer (without `paths`) plus the apply answer of the record route (`ok`, `restarted`, optional `bindWarning`, `sqlWarning`). `wrote` is false, with no restart, when the request changed nothing. Only `diskDrives` is replaced: everything else in blackbox.json, including `minFreePercent` (the floor stays with the recording drive), is kept, and the file is read again under the lock so a change made meanwhile is kept. After a save the screen re-reads the GET route; the new rows appear after the recorder's first sample (up to a minute).

## 6. Errors

All failures share the app's failure shape `{"error", "reason", "what", "next"}` (`what` and `error` are the sentence to show). Status and `reason`:

| Status | `reason` | When | Show |
|---|---|---|---|
| 409 | `recorder-too-old` | plan or save on a recorder without `disk.drives` (or one that cannot be asked) | `what` = `This recorder is too old to choose which drives to watch. Update it first.`; `next` = `Update the Blackbox on this PC, then try again.` |
| 422 | `bad-disks` | a choice or path that cannot be followed | `what` = the first problem; `problems` lists all |
| 422 | `invalid` | the recorder's own `Validate` refused what the checks above let through (a backstop; show `what`) | `what` |
| 422 | `not-installed`, `config-unreadable` | no Blackbox here, or its file cannot be read | `what`, `next` |
| 409 | `busy-here` | save while another change to this PC runs (not queued) | `error`, `next` |
| 400, 413, 415 | (none) | the body is not JSON, has a field the server does not know, is over 1 MiB, or the Content-Type is not `application/json` | `error` |

A `bad-disks` body adds `problems`:

```json
{ "error": "That looks like a script, not a path.", "reason": "bad-disks", "what": "That looks like a script, not a path.",
  "problems": [ { "field": "shares", "index": 1, "value": "rm -rf x", "message": "That looks like a script, not a path." } ] }
```

`field` is `mode`, `letters`, `shares`, `path` (the test route) or `selection` (the whole list). `index` is the 0-based position in that list and is absent for the whole field. `value` is what was sent. The `message` sentences are fixed and are the prototype's:

| Rule | Message |
|---|---|
| empty | `Type a path, such as \\fileserver\backups.` |
| looks like a script | `That looks like a script, not a path.` |
| control characters | `A path cannot contain control characters.` |
| over 260 characters | `A path can have up to 260 characters.` |
| slashes | `Use backslashes (\), not slashes (/). For example \\fileserver\backups.` |
| one backslash | `Use a full path such as \\fileserver\backups or D:\Archive. Yours starts with one backslash. A server name starts with two.` |
| relative | `Use a full path such as \\fileserver\backups or D:\Archive. Yours is a relative path, so it does not say which drive or server it is on.` |
| no drive or server | `Use a full path such as \\fileserver\backups or D:\Archive. Yours has no drive letter or server name.` |
| no backslash after the letter | `Use a full path such as \\fileserver\backups or D:\Archive. Yours needs a backslash right after the drive letter.` |
| no server name | `Use a full path such as \\fileserver\backups or D:\Archive. Yours has no server name after the two backslashes.` |
| spaces in the server name | `Use a full path such as \\fileserver\backups or D:\Archive. A server name cannot have spaces.` |
| no share name | `Use a full path such as \\fileserver\backups or D:\Archive. Yours has a server name but no share name. Add one, such as \\fileserver\backups.` |
| forbidden characters | `A path cannot contain any of these characters: * ? " < > \| : Remove them and try again.` |
| above its share | `That path goes above its share. Check the .. parts.` |
| path twice | `That path is already in the list.` |
| a whole drive already watched (a listed letter or the recording drive, written `E:\`) | `That drive is already in the list.` |
| letter twice | `That drive is already in the list.` |
| not a letter | `A drive letter is one letter from A to Z, such as E.` |
| letters without `selected` | `Drive letters can be chosen only when the mode is selected.` |
| bad mode | `Mode must be recording, all or selected.` |
| over 16 | `You can watch up to 16 drives and paths.` |

The picker may keep its own copy of the path rules for typing as you go (the prototype does), but the server's answer is the one that counts, and the sentences above are the same.

## 7. Parity twins

| UI | CLI | MCP | Code Mode |
|---|---|---|---|
| GET disks | `unravis blackbox disks` (op `blackbox.disks.get`) | `blackbox_get_disks` | `unravis.blackbox_get_disks()` |
| POST disks/plan | `unravis blackbox disks plan --mode M [--letter L] [--share P] [--check]` (op `blackbox.disks.plan`) | `blackbox_plan_disks` | `unravis.blackbox_plan_disks({...})` |
| POST disks/test | `... disks plan --check` | `blackbox_plan_disks` with `check: true` | the same |
| POST disks (save) | none: window only (`blackbox.disks.set`, closed to every other surface) | none | none |

There is no separate `blackbox_list_drives`: the get tool carries the drives of this PC. The generated Code Mode names follow the tool names (`unravis.<tool>`), not the `blackbox.disks.get()` spelling of the contract note.

## 8. What the screen must not do

- Never call the save route to "try" a choice: plan.
- Never treat `waiting` as failure, never time it out, never block Save on it.
- Never show a share path outside the app: it is in `/status` for any holder of the read key (contract section 5, privacy).
