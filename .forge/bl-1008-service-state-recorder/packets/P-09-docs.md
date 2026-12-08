# P-09 Documentation: what the service state records and what it never records

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 7 (parallel with P-10). **Release** rc.84. **Risk** low. **Spec** REQ-004, REQ-022, REQ-023, section H (heading "H. Honest limits to print in the docs" in `.forge/bl-1008-service-state-recorder/spec.md`).

## Outcome

A person can read in one page what the group records, in which words, how a change and a restart are counted, the limits, the privacy rule and the door for each of CLI, MCP, Code mode and the file reader. The coverage matrix and the whole-stack list say the data type exists.

## Write scope

- `docs/blackbox/SERVICE-STATE.md` (new)
- `docs/blackbox/COVERAGE-MATRIX.md` (the rows for service state and for the Salt minion)
- `docs/blackbox/WHOLE-STACK.md` (the line for service changes at section 6 and the watch-list row)

## Must not change

- Any other doc. `docs/BACKLOG.md` is edited by the coordinator, not by this packet (proposed lines are in `plan.md`; SHARED-RULES R8).
- No code.

## Changes

1. `SERVICE-STATE.md` sections: what is recorded (the nine words and their Windows numbers: running 4, stopped 1, paused 7, starting 2, stopping 3, resuming 5, pausing 6, not installed 0, and "could not be read", which has no number and no row); the default list (D-1 A) and how to add a service (`config set services.watch add <name>`); how names not found and names left out by the 16-row cap are shown (REQ-022, REQ-023); how a change time and a restart are counted and the three honest limits of spec section H (change times are accurate to one sample interval and a very fast restart in a shared host process can be missed; restart counts reset when the recorder restarts; Windows may show the old state for a moment after a change); privacy (names, states, times, counts, exit code only); the footprint link; the doors table (CLI, MCP, Code mode, ops reader, Salt); the non-goals.
2. Matrix rows updated: "service state per round: recorded (BL-1008)" with `unverified live` until W2; the line for SCM events stays "numbers only, not recorded".
3. Plain words for a first-time investigator: no "SCM", no "PID".

## Proof

Evals below.

## Depends on

- P-01 (words and numbers settled).
- Lane C (SHARED-RULES R1): edits `docs/blackbox/COVERAGE-MATRIX.md`; starts after this item's P-06 is merged (which is after BL-1005 P-05, the earlier editor of that file) and rebases on develop first.

## Eval

1. `grep -c "exit code" docs/blackbox/SERVICE-STATE.md` is at least 1 and `grep -c "never" docs/blackbox/SERVICE-STATE.md` is at least 1.
2. `grep -n -i -E "SCM|service control manager|\bPID\b" docs/blackbox/SERVICE-STATE.md` prints nothing (grep exit 1).
3. `grep -c "BL-1008" docs/blackbox/COVERAGE-MATRIX.md` is at least 1 (prints 0 today).
4. `test -s docs/blackbox/SERVICE-STATE.md && [ "$(grep -o "docs/[A-Za-z0-9/_.-]*\.md" docs/blackbox/SERVICE-STATE.md | sort -u | wc -l)" -ge 1 ] && grep -o "docs/[A-Za-z0-9/_.-]*\.md" docs/blackbox/SERVICE-STATE.md | sort -u | xargs -r -n1 test -f` exits 0 (the file exists and is not empty, it names at least one doc, and every doc it names exists; `xargs -r` runs nothing on empty input, so a missing file or an empty list can no longer pass; there is no docs link checker in this tree: `ls tools/ci` was searched for link and docs names and found none).
5. `git diff --stat $BASE..HEAD -- internal web cmd tools` prints nothing (docs only).
6. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-09-docs.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: no: documentation only; the doors are built in P-05 to P-08 and P-13.
- MCP: no: documentation only; the doors are built in P-05 and P-06.
- Code mode: no: documentation only; the doors are built in P-05 and P-10.
