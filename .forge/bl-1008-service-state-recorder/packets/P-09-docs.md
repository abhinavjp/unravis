# P-09 Documentation: what the service state records and what it never records

**Wave** W0 step 2 (parallel with P-02, P-04, P-07, P-08). **Release** rc.84. **Risk** low. **Spec** REQ-004, section H.

## Outcome

A person can read in one page what the group records, in which words, how a change and a restart are counted, the limits, the privacy rule and the door for each of CLI, MCP, Code mode and the file reader. The coverage matrix and the whole-stack list say the data type exists.

## Write scope

- `docs/blackbox/SERVICE-STATE.md` (new)
- `docs/blackbox/COVERAGE-MATRIX.md` (the rows for service state and for the Salt minion)
- `docs/blackbox/WHOLE-STACK.md` (the line for service changes at section 6 and the watch-list row)

## Must not change

- Any other doc. `docs/BACKLOG.md` is edited by the coordinator, not by this packet (proposed lines are in `plan.md`).
- No code.

## Changes

1. `SERVICE-STATE.md` sections: what is recorded (the nine words and numbers), the default list and how to add a service, how a change time and a restart are counted and the three honest limits of spec section H, privacy (names, states, times, counts, exit code only), the footprint link, the doors table (CLI, MCP, Code mode, ops reader, Salt), the non-goals.
2. Matrix rows updated: "service state per round: recorded (BL-1008)" with `unverified live` until W2; the line for SCM events stays "numbers only, not recorded".
3. Plain words for a first-time investigator: no "SCM", no "PID".

## Proof

Evals below.

## Depends on

P-01 (words and numbers settled).

## Eval

1. `grep -c "exit code" docs/blackbox/SERVICE-STATE.md` is at least 1 and `grep -c "never" docs/blackbox/SERVICE-STATE.md` is at least 1.
2. `grep -n -i -E "SCM|service control manager|\bPID\b" docs/blackbox/SERVICE-STATE.md` prints nothing.
3. `grep -c "BL-1008" docs/blackbox/COVERAGE-MATRIX.md` is at least 1.
4. `grep -o "docs/[A-Za-z0-9/_.-]*.md" docs/blackbox/SERVICE-STATE.md | sort -u | xargs -n1 test -f` exits 0 (every doc it names exists; there is no docs link checker in this tree: `ls tools/ci` was searched for link and docs names and found none).
5. `git diff --stat -- internal web cmd tools` prints nothing (docs only).

## Parity

- CLI: no: documentation only; the doors are built in P-05 to P-08.
- MCP: no: documentation only; the doors are built in P-05 and P-06.
- Code mode: no: documentation only; the doors are built in P-05 and P-10.
