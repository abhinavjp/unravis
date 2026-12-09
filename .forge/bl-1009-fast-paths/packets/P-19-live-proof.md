# P-19 Live proof of fast paths (this PC, then BG-SRV-UK-01)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W2. Risk medium (needs remote writes by the owner). Release: rc.84 (the proof of the installed rc.84 build; the chart part waits for rc.85).

## Outcome

`docs/blackbox/LIVE-CHECK-FASTPATHS.md` records, on real recorders: roll-ups are written, a 7-day summary is complete and faster, raw and summary agree, the handle works on a window over the limit, the recorder's own cost stayed in budget, and the PDF R9 first look was timed. Only what the live read proved is ticked in `docs/BACKLOG.md`, in a separate small pull request (SHARED-RULES R8).

## Write scope

- `docs/blackbox/LIVE-CHECK-FASTPATHS.md` (new; first pull request)
- `docs/BACKLOG.md` (ticks only; second, separate pull request)

## Must not change

Any code. Any remote host setting other than the steps below.

## Changes

Run in this order. Steps marked OWNER WRITE need nachi's own typed message in chat for each host; this packet never assumes it, and the note quotes that message's date and time in UTC. A live read through `--host` needs a saved Blackbox named exactly as the host (`unravis blackbox status -o json`; otherwise use `--id`).

The note holds one table row per step, each row starting `| <n> |` and ending `| PASS |`, `| FAIL |` or `| SKIPPED |` (a SKIPPED row says why).

1. This PC: install the new build locally (`owner tests; no release`: memory rule 2026-11-06). Wait for one hour roll. `Get-ChildItem D:\UnravisBlackbox -Filter '*.min'` shows the roll-up of the closed hour; backfill adds a few per pass.
2. This PC equality: for one whole-minute window of 6 hours, `unravis ops blackbox --summary --resolution raw --json` and `--resolution auto --json` give the same count, min, max and avg per figure. Save both outputs in the note.
3. This PC speed: the 7-day summary of P-01 repeated; wall time raw against minute.
4. This PC handle: ask for a series with `resolution raw` and `acceptHandle` over a window whose raw files add up to more than `PredictedRawLimitBytes` (7 days on a host that holds enough); show 202, the status, then `ready` on the repeat; also cancel one running read and show `cancelled`. If this PC is too small to reach the limit, mark SKIPPED and do it on UK-01 in step 7.
5. This PC recorder cost: `unravis-blackbox status` own CPU, heap and private bytes before and after one hour roll, against the P-04 budget, and the days of raw kept (`raw days kept` of `FASTPATHS-FOOTPRINT.md`) before and after.
6. OWNER WRITE: update the recorder on BG-SRV-UK-01 (`docs/remote/UPDATE.md`: `update.fetch`, `update.blackbox`, each `WriteRequest` then `WriteApprove` with his note). Never from this packet without his message; the row quotes the message's date and time as `owner message YYYY-MM-DD HH:MM UTC`.
7. UK-01 reads (read-only, from the Salt master): `unravis.blackbox` 168 h summary with `resolution=auto`: `ok`, `truncated`, `caps`, wall seconds; the same with `resolution=raw` for comparison; `unravis.coverage`.
8. First look of PDF R9 (audit, server, SQL, one host, 2 hours): time it end to end by the RC Agent. Write the seconds. Compare with 60.
9. If the audit part alone is over 60 seconds, write a new backlog item with the numbers (decision D-4), do not build it here.
10. Second pull request: tick in `docs/BACKLOG.md` only the BL-1009 items whose step above is PASS on the real data path (R8; on a conflict keep both sides).

## Proof

The note, with each command quoted and each result a number.

## Depends on

P-05 to P-17 merged and in an installed build; for steps 6 to 8 the owner's message and a deployed module (UNVERIFIED, see P-02).

## Eval

1. `test -f docs/blackbox/LIVE-CHECK-FASTPATHS.md` exits 0.
2. `grep -c '^| ' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is at least 12.
3. `grep -ci 'TBD\|TODO' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is 0.
4. `grep -c 'LIVE:' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is at least 3.
5. `grep -cE '^\| [1-9] \|.*\| (PASS|FAIL|SKIPPED) \|$' docs/blackbox/LIVE-CHECK-FASTPATHS.md` prints 9 (one verdict row per step 1 to 9, as in `LIVE-CHECK-2026-12-06.md`).
6. `grep -c '| FAIL |' docs/blackbox/LIVE-CHECK-FASTPATHS.md` prints 0, or `grep '| FAIL |' docs/blackbox/LIVE-CHECK-FASTPATHS.md | grep -vc 'BL-[0-9]'` prints 0 (every FAIL row names a backlog id).
7. `grep -cE '^\| [1235] \|.*\| PASS \|$' docs/blackbox/LIVE-CHECK-FASTPATHS.md` prints 4 (the four steps that need only this PC must pass; steps 4 and 6 to 8 may say SKIPPED with a reason).
8. `grep -E '^\| 6 \|' docs/blackbox/LIVE-CHECK-FASTPATHS.md | grep -cE 'SKIPPED|owner message [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2} UTC'` prints 1.
9. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/LIVE-CHECK-FASTPATHS.md | wc -l` prints 0 for the first pull request; for the tick pull request `git diff --name-only $BASE..HEAD | grep -vxF -e docs/BACKLOG.md | wc -l` prints 0 and `git diff $BASE..HEAD -U0 -- docs/BACKLOG.md | grep -E '^[-+][^-+]' | grep -vcE '\[ \]|\[x\]'` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
10. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
11. `LIVE:` BG-SRV-UK-01 `unravis.blackbox` 168 h summary, `resolution=auto`: `ok=true`, `truncated=false` (the answer that tests the hypothesis of P-02; never the only eval).
12. `LIVE:` this PC `unravis ops blackbox --summary --resolution auto` equals `--resolution raw` on a 6-hour whole-minute window.

## Parity

- CLI: no: a live-check note, no tool changes.
- MCP: no: a live-check note, no tool changes.
- Code mode: no: a live-check note, no tool changes.
