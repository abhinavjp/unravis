# Skip files that are already copied

Owner ask (2026-11-29): when Unravis copies files from a server, do not copy a file again if it was already copied and has not changed. Copy only what is not already on this PC. Offer a way to get it again.

## What exists today

- A pull is a job with its own folder `StagingRoot/<server>/<job-id>/`. The id is random per pull, so a second pull of the same folder starts empty and reads everything again.
- Inside one job (a resume), a file is skipped when its saved state says: same size, same modified time, status done, and the staged file has the saved size. This is `pull.Run` in `internal/remote/pull/pull.go`.
- Each job writes `pull-origin.txt` (`machine|kind|folder`) and `pull-record.json` (every file with name, out name, sizes, status).

So the check already exists but only for the same job. The gap is across jobs.

## Detection: what we compare

Cheapest first, nothing is read from the server for the first two:

1. **Same name, size and modified time as a file in an earlier finished job of the same origin.** The plan already carries size and time for every file (it is the listing from step 5), so the check costs nothing on the server.
2. **The earlier staged file still exists and has the size we recorded.** Catches a deleted or damaged local copy.
3. **The scrub rules are the same.** Files are scrubbed while copied, so a copy made under older rules must not be reused. A constant `scrubRev` is saved with each file and compared.

A file that passes all three is **reused**: it is placed in the new job folder (a hard link, or a plain copy when the drive cannot link) together with its state and result, marked reused. Nothing is read from the server for it and the file counts as done at once.

A file that fails any check is copied normally.

## Why not hash on the server

A hash needs the server to read the whole file, which is exactly the load we want to avoid. Size plus modified time is how rsync decides by default and is reliable for logs, which are written once and rotated. We leave the server hash for the one case it helps (same size, different modified time, for example a copied or touched file) and treat it as a later, optional step (BL item below): bounded, low priority, never time limited, and only for files that fail check 1.

## Files that grew

An active log has a new size, so it is copied again in full. Appending only the new tail needs proof that the old prefix is unchanged. The resume code already keeps a SHA-256 state at each saved offset, so the prefix check is possible, but it is a larger change and is deferred (BL item below).

## Get again

The Servers copy step gets a **Get again** choice for a pull: it ignores earlier copies and reads everything from the server, into a new job folder. Body field `fresh: true` on the pull start. Nothing earlier is deleted.

## What the person sees (UI, prototype first)

- In the copy progress and the result list, a reused file reads "Already copied, unchanged" instead of a transfer bar; the job summary says "N files already on this PC, M copied now".
- A "Get again" button next to Start on the copy step, with a tooltip in plain words.
- All wording checked for a first-time investigator. This goes through the prototype pipeline before the real screen changes.

## Data and safety

- Reuse never crosses an origin: only jobs of the same server whose `pull-origin.txt` is identical are considered. A job still running (no `pull-record.json`) is never a source.
- Files are matched by name, not by out name, so name clashes in a folder cannot mix files.
- A reused file keeps its original provenance fields (hash, scrub counts). The new record adds `reused: true` and `reusedFrom: <job id>`.
- Old jobs are not modified or deleted. Disk growth is already tracked as SWP-1129-2; hard links make reuse free where the drive supports them.
- No timeouts or new server load: reuse reads nothing from the server.

## Build plan (small packets)

1. **P1 backend, `internal/remote/pull`:** `scrubRev`, `FileResult.Reused/ReusedFrom`, `Result.ReusedFiles/ReusedBytes`, `Options.Fresh`, seeding step in `Run` before the existing reuse check, tests (reuse on match; no reuse on size, mtime, origin, scrubRev or missing file; fresh; link fallback; running job ignored).
2. **P2 wiring:** `fresh` in `srvPullBody`, passed through `service.Pull`; audit entry notes reuse counts; route tests and parity.
3. **P3 UI prototype** (standalone HTML, real snapshot), pipeline gates, nachi approves, then the real UI (labels, summary, Get again).
4. **P4 live check** on a real server pull (second pull reads nothing, Get again reads all); tick the backlog only after it.

Deferred: server-side hash for same-size files, append-resume for growing files.
