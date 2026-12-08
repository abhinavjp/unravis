# P-09 Tick the backlog from live results and record the real footprint numbers

Wave W2 (after P-08). Release: rc.85 docs, no code. Risk: low. Model: Haiku or Sonnet, low effort (mechanical doc edits from a finished file).

## Outcome

`docs/BACKLOG.md` ticks only the items that `docs/blackbox/LIVE-CHECK-BL-1004.md` shows working on the real data path, leaves the rest open with a plain reason, and carries the follow-up items found while building (owner rule: every chat adds items, a tick means live-verified). `docs/blackbox/BL-810-822-footprint.md` replaces its estimates with the numbers the owner typed in P-08 step 4 and the recorder-CPU numbers of step 6.

## Write scope

- `docs/BACKLOG.md` (tick lines for BL-791, BL-808, BL-810, BL-822, BL-816, BL-1004 as the live file allows; add new items below).
- `docs/blackbox/BL-810-822-footprint.md` (the "Measure on a live instance before enabling" list gets a `Measured on UK-01, <date>` block; the sentence marked UNVERIFIED about file size is replaced by the measured value, if P-03 has not already done it).

## Must not change

Any code or test. Any item P-08 did not prove stays unticked. Items under "Backlog (deferred)" are not started (new collector or agent needs the owner's go).

## Changes

1. For each backlog item named above: tick (`[x]`) only if the matching `RESULT:` line in the live file says it worked and names the step; otherwise leave `[ ]` and add one line `Not yet live: <step number and reason>`.
2. Add new items (each with id, one-sentence outcome, `Depends on`):
   - object names for statements (decision D-1 B or C) with the security-review prerequisite;
   - scrubbed statement text behind a click, after a read-back of the `qtext` extra (decision D-4 B);
   - plan-age or change-based candidate order (P-04) if P-08 showed a miss, else a line saying no miss was seen;
   - BL-812 (hourly deadlock scan cost on Standard and Enterprise) as a prerequisite, if step 4 broke the 5 s or 200 MB rule;
   - a deadlock detail item (who lost, which tables), which needs a reviewed statement that reads the graph and so a new owner go.
3. Footprint file: before and after recorder CPU from step 6 and the `Measured on UK-01` block with the owner-typed numbers (quote them as typed, with the date).
4. Never write a number that is not in `LIVE-CHECK-BL-1004.md`.

## Proof

`git diff` shows only the two files; every ticked id appears in the live file.

## Depends on

P-08 finished (its file has all `RESULT:` lines). P-03 if the file-size sentence is fixed there.

## Eval

1. `git diff --name-only origin/develop...HEAD | sort` prints exactly `docs/BACKLOG.md` and `docs/blackbox/BL-810-822-footprint.md`.
2. Every newly ticked item has live evidence: for each id in `git diff origin/develop...HEAD -- docs/BACKLOG.md | grep -E '^\+.*\[x\]' | grep -oE 'BL-[0-9]+'`, `grep -c "<id>" docs/blackbox/LIVE-CHECK-BL-1004.md` is at least 1 (the executor runs the loop and every count is at least 1).
3. No tick without a result: `grep -c '^RESULT: ' docs/blackbox/LIVE-CHECK-BL-1004.md` is at least the number of ticked ids; `grep -c 'Not yet live:' docs/BACKLOG.md` equals the number of unticked ids in the scope list.
4. `grep -c 'Measured on UK-01' docs/blackbox/BL-810-822-footprint.md` prints at least 1 and `grep -c 'UNVERIFIED' docs/blackbox/BL-810-822-footprint.md` prints 0.
5. Follow-ups present: `grep -cE 'object names for statements|scrubbed statement text|BL-812' docs/BACKLOG.md` prints at least 3.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
7. LIVE (not the only eval): the numbers in the footprint file match the live file: `grep -oE '[0-9]+(\.[0-9]+)? ?%' docs/blackbox/BL-810-822-footprint.md | sort -u` is a subset of the same command on `LIVE-CHECK-BL-1004.md` plus the existing budget values (1.0%).

## Parity

- CLI: no: documentation and backlog edit only, no behaviour
- MCP: no: documentation and backlog edit only, no behaviour
- Code mode: no: documentation and backlog edit only, no behaviour
