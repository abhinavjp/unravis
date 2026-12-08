# P-08 Live tuning of the thresholds on real recordings

Wave W2. Risk medium (decides the step table; remote steps need the owner). Release: after the rc that carries P-01 to P-07.

## Outcome

`docs/blackbox/RANKED-LIVE-CHECK.md` records what `rank` returned on real windows (this PC and BG-SRV-UK-01), whether the first item was the figure a person would name, and the final step table. If the numbers need to change, the table in `internal/bbrank/units.go` changes in this packet only.

## Write scope

- `docs/blackbox/RANKED-LIVE-CHECK.md` (new)
- `internal/bbrank/units.go` (only the step values, only if the note shows a need)
- `internal/bbrank/testdata/*.golden.json` (only the files a changed step moves, and `unit-floor-*` stays)

## Must not change

Rule structure (quiet start, run of 3, order). Any other code. Any remote host setting.

## Changes

1. This PC: pick 3 windows from the last 7 days that hold a known event (a restart, a busy hour, a quiet hour). Run `unravis blackbox series --rank -o json` and `unravis ops blackbox --rank --json`. Save `ranked.items` (keys and `at` only) in the note.
2. For each window write one sentence: the figure a person would name first, and whether it is item 1, in the top 3, or missing.
3. UK-01 (read-only, through the Salt master or the RC Agent): `unravis.blackbox` with `rank=True` on a 2-hour window around a known slow period. OWNER: the module must carry P-07; deploying it is a remote write that needs nachi's typed message. If not deployed, mark SKIPPED and say why.
4. Count: windows where item 1 was the figure a person named, over all windows. This is the only accuracy number; no claim beyond it. Datadog and Dynatrace publish none (`research/F-rollups-and-ranked-answers-primary.md`).
5. If a step floor lets noise in (more than 3 items for a quiet window) or hides a real change, change that one step in `units.go`, update the goldens it moves, and say which.
6. Write the final step table into the note and into `docs/blackbox/` text where the old table appears (grep `16777216`).

## Proof

The note, each command quoted, each result a number or a key list.

## Depends on

P-01 to P-07 merged and in an installed build; BL-1009 P-19 (the same live-check habit; no shared file).

## Eval

1. `test -f docs/blackbox/RANKED-LIVE-CHECK.md` exits 0.
2. `grep -ci 'TBD\|TODO' docs/blackbox/RANKED-LIVE-CHECK.md` is 0.
3. `grep -c 'LIVE:' docs/blackbox/RANKED-LIVE-CHECK.md` is at least 2.
4. `grep -c 'PASS\|FAIL\|SKIPPED' docs/blackbox/RANKED-LIVE-CHECK.md` is at least 4.
5. `go test ./internal/bbrank -count=1` exits 0 (goldens agree with `units.go`).
6. `git diff --name-only origin/develop...HEAD` lists only the allowed paths above.
7. `LIVE:` this PC: for each of 3 windows, `ranked.items` is non-empty or the note explains why not, and `ranked.note` ends with the closing sentence of REQ-013.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: a live-check note and a threshold table, no tool changes.
- MCP: no: a live-check note and a threshold table, no tool changes.
- Code mode: no: a live-check note and a threshold table, no tool changes.
