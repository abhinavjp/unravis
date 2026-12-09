# P-08 Live tuning of the thresholds on real recordings

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W2. Risk medium (decides the step table; remote steps need the owner). Release: rc.84 (the proof of the installed rc.84 build).

## Outcome

`docs/blackbox/RANKED-LIVE-CHECK.md` records what `rank` returned on real windows (this PC and BG-SRV-UK-01, the Live web server used for proof), whether the first item was the figure a person would name, and the final step table. If the numbers need to change, the table in `internal/bbrank/units.go` changes in this packet only. Only what the live read proved is ticked in `docs/BACKLOG.md`, in a separate small pull request (SHARED-RULES R8).

## Write scope

- `docs/blackbox/RANKED-LIVE-CHECK.md` (new; first pull request)
- `internal/bbrank/units.go` (only the step values, only if the note shows a need)
- `internal/bbrank/testdata/*.golden.json` (only the files a changed step moves, and `unit-floor-*` stays)
- `docs/BACKLOG.md` (ticks only; second, separate pull request)

## Must not change

Rule structure (quiet start, run of 3, order). Any other code. Any remote host setting.

## Changes

The note holds one table row per step 1 to 5, each row starting `| <n> |` and ending `| PASS |`, `| FAIL |` or `| SKIPPED |` (a SKIPPED row says why). A live read through `--host` needs a saved Blackbox named exactly as the host (`unravis blackbox status -o json`; otherwise use `--id`).

1. This PC: pick 3 windows from the last 7 days that hold a known event (a restart, a busy hour, a quiet hour). Run `unravis blackbox series --rank -o json` and `unravis ops blackbox --rank --json`. Save `ranked.changedFirst.items` and `ranked.changedMost.items` (keys and `at` only) in the note.
2. For each window write one sentence: the figure a person would name first, and whether it is item 1, in the top 3, or missing.
3. UK-01 (read-only, through the Salt master or the RC Agent): `unravis.blackbox` with `rank=True` on a 2-hour window around a known slow period. OWNER: the module must carry BL-1012 P-07; deploying it is a remote write that needs nachi's typed message, and the row quotes its date and time as `owner message YYYY-MM-DD HH:MM UTC`. If not deployed, mark SKIPPED and say why.
4. Count: windows where item 1 was the figure a person named, over all windows. This is the only accuracy number; no claim beyond it. Datadog and Dynatrace publish none (`docs/research/rc-agent-grooming/research/F-rollups-and-ranked-answers-primary.md`).
5. If a step floor lets noise in (more than 3 items for a quiet window) or hides a real change, change that one step in `units.go`, update the goldens it moves, and say which. Write the final step table into the note and into `docs/blackbox/` text where the old table appears (grep `16777216`).
6. Second pull request: tick in `docs/BACKLOG.md` only the BL-1012 items whose step above is PASS (R8; on a conflict keep both sides).

## Proof

The note, each command quoted, each result a number or a key list.

## Depends on

P-01 to P-07 merged and in an installed build; BL-1009 P-19 (the same live-check habit; no shared file).

## Eval

1. `test -f docs/blackbox/RANKED-LIVE-CHECK.md` exits 0.
2. `grep -ci 'TBD\|TODO' docs/blackbox/RANKED-LIVE-CHECK.md` is 0.
3. `grep -c 'LIVE:' docs/blackbox/RANKED-LIVE-CHECK.md` is at least 2.
4. `grep -cE '^\| [1-5] \|.*\| (PASS|FAIL|SKIPPED) \|$' docs/blackbox/RANKED-LIVE-CHECK.md` prints 5, `grep '| FAIL |' docs/blackbox/RANKED-LIVE-CHECK.md | grep -vc 'BL-[0-9]'` prints 0 (every FAIL row names a backlog id), and `grep -cE '^\| [1245] \|.*\| PASS \|$' docs/blackbox/RANKED-LIVE-CHECK.md` prints 4 (step 3 needs the owner and may say SKIPPED).
5. `grep -E '^\| 3 \|' docs/blackbox/RANKED-LIVE-CHECK.md | grep -cE 'SKIPPED|owner message [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2} UTC'` prints 1.
6. `go test ./internal/bbrank -count=1` exits 0 (goldens agree with `units.go`).
7. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/RANKED-LIVE-CHECK.md -e internal/bbrank/units.go | grep -vc '^internal/bbrank/testdata/'` prints 0 for the first pull request; for the tick pull request `git diff --name-only $BASE..HEAD | grep -vxF -e docs/BACKLOG.md | wc -l` prints 0 and `git diff $BASE..HEAD -U0 -- docs/BACKLOG.md | grep -E '^[-+][^-+]' | grep -vcE '\[ \]|\[x\]'` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
9. `LIVE:` this PC: for each of 3 windows, a list of `ranked` (`changedFirst.items` or `changedMost.items`) is non-empty, or `ranked.emptyReason` and the note say why, and `ranked.note` ends with the closing sentence of REQ-013.
10. `LIVE:` BG-SRV-UK-01, `unravis.blackbox` with `rank=True`, when step 3 is not SKIPPED: the answer holds a `ranked` object (never the only eval).

## Parity

- CLI: no: a live-check note and a threshold table, no tool changes.
- MCP: no: a live-check note and a threshold table, no tool changes.
- Code mode: no: a live-check note and a threshold table, no tool changes.
