# SWP-1129-1, SWP-1126-3, SWP-1123-2, SWP-1126-4: Blackbox robustness: footprint record

Backlog: SWP-1129-1, SWP-1126-3, SWP-1123-2, SWP-1126-4. Rule: `LOAD-NOT-DURATION.md`. Numbers were measured on this PC (Windows, Go 1.27), 2026-12-02.

## What changed

1. Logs catalogue (`internal/blackbox/logs.go`, SWP-1129-1). The five-minute walk no longer uses `filepath.WalkDir`, which read and sorted every entry of a folder before the visit cap could stop it. It now opens each folder and reads it in batches of 64 entries against one shared budget of 5,000 entries across all roots (`logMaxVisited`), keeping only the newest 200 `.log` files while it goes. The budget is enforced while reading, so a folder of 200,000 files costs the same as one of 5,000. `CatalogueLogsStatus` also reports `Visited`, `Truncated` and `Unreadable`. Second step (2026-12-17): the walk no longer runs on the tick goroutine. `Recorder.Tick` only starts it (`internal/blackbox/logs_walk.go`) and reads the last completed result; at most one walk is in flight and a due round while one runs is skipped, never queued; a panic inside the walk publishes nothing and does not stop the recorder; a recorder stop ends the walk at its next batch or folder boundary and never waits for it. The bounds of the scan are unchanged. Because the tick reads the last COMPLETED walk before it starts a new one, the sample that starts a walk never carries the catalogue that walk produces; the first sample taken after the walk has finished carries it (the next one if the walk finished in time, a later one otherwise).
2. Links (SWP-1123-2, SWP-1126-3). One helper, `blackbox.IsLinkAt(mode, dir, name)`, replaces `IsLinkMode`. On non-Windows it tests `ModeSymlink` only. On Windows a junction is reported as `ModeIrregular` since Go 1.23, so for an irregular entry only it opens the entry with `FILE_FLAG_OPEN_REPARSE_POINT`, reads the reparse tag and decides by tag: a symlink, a name-surrogate tag, or a mount point whose target is not a volume GUID path (`\??\Volume{...}`) is a link; a volume mount folder and non-name-surrogate tags (cloud placeholders, WOF, dedup) are not. If the tag cannot be read, it fails closed and counts as a link. It is used by the logs walk, the folder opener, the Blackbox folder scan and the path collector. The path collector now walks each path from its drive root with `Lstat` and reports `err: "link"` for a path that is, or sits under, a link or junction. It never calls `Stat` on such a path.
3. Config-change audit (`internal/blackbox/configchange.go`, SWP-1126-4). The audit file no longer stops the change feature at 100,000 lines. When the current file holds `auditRollLines` (5,000) lines, the next change moves it to `audit.jsonl.<number of its last line, 9 digits>` and starts a new `audit.jsonl` whose first line carries on the line number and the previous hash. Nothing is deleted or rewritten. Every change now reads at most 5,000 lines (about 3 MB) instead of up to 100,000. The roll is its own step (`ensureAuditRoom`) that runs before any setting is touched, so a failed roll refuses the change with nothing applied.

## Audit roll-over rule

- The current file holds up to 5,000 lines. Before the next change starts (after any pending change was recovered), `ensureAuditRoom` starts a new file whose first line is a `roll` line (verb `roll`, result `rolled`) that carries on the number and the hash. `appendAudit` never rolls, so recording an applied change cannot fail for that reason.
- Fail closed: if the roll cannot be done, the change is refused with "The change history could not be moved to a new file, so nothing was changed. Another program may have it open. Try again in a minute." A rename is tried up to 5 times, 100 ms apart, because a virus scanner can hold the file for a moment. A failed promotion of `audit.jsonl.new` also refuses the change.
- The pending marker and the snapshot are removed only after the outcome line was recorded. If recording failed they stay, and the next change recovers and undoes the unrecorded change.
- Order, so a stop at any point loses nothing: write and flush `audit.jsonl.new`, rename `audit.jsonl` to the archive, rename `audit.jsonl.new` to `audit.jsonl`. If the process stops between the renames, `ReadAudit` reads `audit.jsonl.new` and the next append promotes it.
- An archive is never overwritten: if the archive name already exists the change is refused as a broken history.
- Tamper evidence: a current file that is missing, empty or starts at line 1 while archives exist is a problem in `ReadAudit` and `VerifyAudit` callers (a roll never leaves such a file). A leftover `audit.jsonl.new` with no archives is not a problem.
- `ReadAudit` (used by `config history` and by every change) checks the first line of the current file against the archive before it: that archive must verify and end on the line the current file follows. A deleted or edited archive is reported as a problem and changes are refused, as for any other broken chain.
- `config history` shows the newest lines of the current file, and when the current file holds fewer lines than it shows and starts after line 1, it adds the tail of the verified archive before it. Older lines are in the archive files in the same folder.
- A file that already holds more than 100,000 lines (written by an older version) says "The change history file is full", not "does not verify".
- Remote history (`internal/remote/service/history.go`) reads the current file and, when it starts at a later number, the one archive before it (both under the 8 MiB cap), and checks the anchor with the same `CheckAuditAnchor`. A current file that starts after line 1 with no matching archive, a missing current file with archives, and a current file that starts over with archives are reported as problems.

## Budget

| Resource | Budget | Why |
|---|---|---|
| Logs catalogue, entries read per scan | at most 5,000 across all roots, in batches of 64 | enforced while reading; test below |
| Logs catalogue, memory | the batch plus at most 400 kept entries | the kept list is trimmed to 200 whenever it reaches 400 |
| Paths collector | 10,000 B and 260 allocations per round (was 5,000 and 45) | the link walk adds one `Lstat` per path element, about 30 paths, once an hour |
| Audit read per change | at most 5,000 lines, about 3 MB | was up to 100,000 lines, about 400 MB at the largest line size |

## Measured

Logs catalogue, one folder of 50,000 empty `.log` files, one scan (temporary test, then removed):

| | bytes | allocations | time |
|---|---|---|---|
| Before (`WalkDir`) | 12,735,000 | 110,075 | 53 ms |
| After (batched, 5,000 budget) | 1,907,000 | 20,630 | 12 ms |

Before grows with the folder (about 250 bytes per file, so 200,000 files is about 50 MB in one burst). After does not grow: 5,000 entries is the ceiling.

Allocations per walk, now that the walk runs on its own goroutine (SWP-1129-1, second step; measured on this PC on 2026-12-17 with a temporary test that was removed afterwards, a folder of 50,000 empty `.log` files, five runs, smallest value taken): the scan alone cost 2,145,304 bytes, 20,630 allocations and 24.6 ms; the same scan run as the walk (`logsWalk.start` to `idle`, snapshot read) cost 2,080,192 bytes, 20,635 allocations and 24.6 ms — five allocations more than the scan alone, for the goroutine and the published snapshot. The tick pays none of it: it starts the walk and reads the last completed result. The whole first tick of a recorder with `Record.LogsCatalogue` on, while the walk was in flight, cost 137,424 bytes and 709 allocations (housekeeping and the sample write included). This PC only: no server, no network share, no live recorder.

Paths collector (per-group budget rig, fake `stat` and fake `Lstat`): 2,456 B and 22 allocs before, 8,280 B and 204 allocs after. The first version of the link walk used `filepath.Join` per element and cost 22,696 B and 581 allocs; it was rewritten as an allocation-free prefix walk.

Real PC: `CatalogueLogsStatus` was run on this PC against its real log folders. The paths collector was not run against a real server.

## Tests that hold it

- `logs_test.go`: `TestCatalogueLogsReadsAtMostTheBudget` (a fake folder of 100,000 names: fails if more than the budget is read, if a batch is larger than 64, or if a second root is opened after the budget is spent), `TestCatalogueLogsStatusIsCleanWhenNothingIsCut`.
- `logs_test.go` (the stop channel): `TestCatalogueLogsStatusIsTheScanWithANilStop`, `TestCatalogueLogsStatusStopsAtTheNextBoundaryWhenStopCloses` (between batches, before a subfolder, before the next root).
- `logs_walk_test.go`: `TestTickDoesNotWaitForTheLogsWalk` (the walk is held in the `logReadDir` seam: the tick must return, the recorder must keep recording and no sample may carry a catalogue yet — fails on the code where the walk runs on the tick goroutine), `TestLogsWalkPanicDoesNotStopTheRecorder`, `TestLogsWalkPanicWritesOneDiagLineAndClearsTheState`, `TestLogsWalkPanicInsideTheDiagWriteStillClearsTheState`, `TestLogsWalkInFlightTooLongIsReportedRateLimited`, `TestLogsWalkInFlightIsSkippedNotQueued`, `TestLogsWalkEndsWhenTheRecorderStops` (drives the real `Recorder.stop`), `TestLogsWalkCloseRacingStartLeavesNoWalkRunning`.
- `recorder_test.go`: `TestTickReadsTheWalkSnapshotBeforeStartingTheWalk` (the walk is run to its end inside `start` through the `spawn` seam, so a tick that read the snapshot after starting the walk fails on every run), `TestRecorderLogsCatalogueOnFirstAndEveryFiveMinutes`, `TestRecorderLogsCatalogueIncludesExtraRoots`.
- `sources_logroots_test.go`: `TestKeeperLogRootsIsSafeFromTheWalkGoroutine` (`SourcesKeeper.LogRoots` read from the walk goroutine while the keeper refreshes, under `-race`).
- `budget_pergroup_test.go`: `TestPerGroupFootprintBudget`, paths row.
- `linkmode_test.go`, `linkmode_windows_test.go`: the helper, a fake junction in the middle of a path, and real junctions made with `mklink /J` (skipped if it cannot be made).
- `internal/server/link_junction_windows_test.go`: `TestOpenFolderRefusesAJunction` (fails on the old code), `TestScanBlackboxFoldersSkipsJunctions` (a regression guard: `DirEntry.IsDir` was already false for a junction).
- `configchange_roll_test.go`: roll-over keeps numbers and hashes, no early roll, deleted or edited archive is reported, an archive is never overwritten, a stop between the renames recovers, a failed promotion refuses the change, a failed roll refuses the change with nothing applied, the rename is retried, a failed outcome append keeps the marker and the next change undoes it, a removed or reset current file is reported, and real change commands and a roll-back across a roll-over.
- `internal/remote/service/history_test.go`: `TestConfigHistoryChecksTheArchiveBeforeTheCurrentFile` (anchored, archive missing, archive from another chain, current missing, starts over, leftover `.new`).
- `linkmode_reparse_test.go`: the reparse-tag decision on synthetic buffers (symlink, junction to a folder, volume mount folder, cloud, WOF, dedup, name-surrogate, short buffer).
- `service_test.go`: `TestSnapshotSaysWhenTheLogScanWasCutShort`.

## Not measured

- The paths collector and the roll-over were not run on a real server. SWP-1126-3 is unconfirmed on a live host.
- A path whose ancestor is a legitimate administrator junction (for example `C:\inetpub\logs` linked elsewhere) is now reported as `link` and not followed. This is deliberate and can be relaxed later by allow-listing.
- There is a small gap between the `Lstat` walk and the `Stat` that follows (time of check to time of use). It narrows the exposure; it does not close it.
- Other places still test `ModeSymlink|ModeIrregular` inline (`dumps.go`, `reader.go`, `server.go` and others). They were not converted to the helper.
- The truncation status of the logs scan is now on the snapshot result (`LogsTruncated`) and written once to the Diag log when it changes. It is not on the wire and not shown in the UI: `sample.Logs` is a plain list.
- The volume mount folder allow path (mount point to a `\??\Volume{...}` target) and the cloud, WOF and dedup tags are tested on synthetic buffers only. There is no real volume mount folder on this PC. Junctions are tested with a real `mklink /J`.
- The remote anchor check is unit-tested against a fake runner only, not a real server.
- The walk on its own goroutine was measured and tested on this PC only: no server, no network share, no live recorder. A system call inside a walk that Windows never answers cannot be cancelled; a recorder stop signals the walk and does not wait for it, so such a walk keeps its one goroutine until Windows answers (the limit the share reads document).
- The item is not ticked: the scan is not verified on a live host.
