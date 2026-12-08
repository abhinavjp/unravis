# P-19 Live proof of fast paths (this PC, then BG-SRV-UK-01)

Wave W2. Risk medium (needs remote writes by the owner). Release: after the rc that carries P-05 to P-14.

## Outcome

`docs/blackbox/LIVE-CHECK-FASTPATHS.md` records, on real recorders: roll-ups are written, a 7-day summary is complete and faster, raw and summary agree, the handle works on a window over the limit, the recorder's own cost stayed in budget, and the PDF R9 first look was timed.

## Write scope

- `docs/blackbox/LIVE-CHECK-FASTPATHS.md` (new)

## Must not change

Any code. Any remote host setting other than the steps below.

## Changes

Run in this order. Steps marked OWNER WRITE need nachi's own typed message in chat for each host; this packet never assumes it.

1. This PC: install the new build locally (`owner tests; no release`: memory rule 2026-11-06). Wait for one hour roll. `Get-ChildItem D:\UnravisBlackbox -Filter '*.min'` shows the roll-up of the closed hour; backfill adds a few per pass.
2. This PC equality: for one whole-minute window of 6 hours, `unravis ops blackbox --summary --resolution raw --json` and `--resolution auto --json` give the same count, min, max and avg per figure. Save both outputs in the note.
3. This PC speed: the 7-day summary of P-01 repeated; wall time raw against minute.
4. This PC handle: ask for a series with `resolution raw` over a window whose raw files add up to more than `PredictedRawLimitBytes` (7 days on a host that holds enough); show 202, the status, then `ready` on the repeat. If this PC is too small to reach the limit, mark SKIPPED and do it on UK-01 in step 7.
5. This PC recorder cost: `unravis-blackbox status` own CPU, heap and private bytes before and after one hour roll, against the P-04 budget.
6. OWNER WRITE: update the recorder on BG-SRV-UK-01 (`docs/remote/UPDATE.md`: `update.fetch`, `update.blackbox`, each `WriteRequest` then `WriteApprove` with his note). Never from this packet without his message.
7. UK-01 reads (read-only, from the Salt master): `unravis.blackbox` 168 h summary with `resolution=auto`: `ok`, `truncated`, `caps`, wall seconds; the same with `resolution=raw` for comparison; `unravis.coverage`.
8. First look of PDF R9 (audit, server, SQL, one host, 2 hours): time it end to end by the RC Agent. Write the seconds. Compare with 60.
9. If the audit part alone is over 60 seconds, write a new backlog item with the numbers (decision D-4), do not build it here.

## Proof

The note, with each command quoted and each result a number.

## Depends on

P-05 to P-14 merged and in an installed build; for steps 6 to 8 the owner's message and a deployed module (UNVERIFIED, see P-02).

## Eval

1. `test -f docs/blackbox/LIVE-CHECK-FASTPATHS.md` exits 0.
2. `grep -c '^| ' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is at least 12.
3. `grep -ci 'TBD\|TODO' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is 0.
4. `grep -c 'LIVE:' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is at least 3.
5. `grep -c 'PASS\|FAIL\|SKIPPED' docs/blackbox/LIVE-CHECK-FASTPATHS.md` is at least 8 (one verdict per step, as in `LIVE-CHECK-2026-12-06.md`).
6. `git diff --name-only origin/develop...HEAD` lists only the note.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `LIVE:` BG-SRV-UK-01 `unravis.blackbox` 168 h summary, `resolution=auto`: `ok=true`, `truncated=false` (the answer that tests the hypothesis of P-02).
9. `LIVE:` this PC `unravis ops blackbox --summary --resolution auto` equals `--resolution raw` on a 6-hour whole-minute window.

## Parity

- CLI: no: a live-check note, no tool changes.
- MCP: no: a live-check note, no tool changes.
- Code mode: no: a live-check note, no tool changes.
