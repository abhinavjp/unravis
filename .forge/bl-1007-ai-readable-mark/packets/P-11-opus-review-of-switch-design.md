# P-11 opus-review-of-switch-design

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0-B (new, 2026-12-08), after P-10. Risk **high**. Touches credentials: reviews a path that changes which saved logins an AI may use. Release: rc.85 or later. Model: Opus, high effort (security review of a design; the owner's own rule: Opus for security review). A fresh reviewer, not the one who wrote P-10.

## Outcome

A written verdict on the design in `docs/ops/BL-1007-SWITCH-SPEC.md`: GO, GO with named changes, or NO-GO, before anything is built. The verdict file is `docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md`. No product code is written by this packet.

## Write scope

- `docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md` (new)

## Must not change

Everything else. The reviewer reads the repository and the spec and writes only the verdict file. If the design must change, the reviewer lists the change; the packet P-10 is re-run by its owner (one fixer pass, then at most one re-review by a fresh Sonnet reviewer for plain wording fixes; a changed design goes back to Opus).

## Changes

1. Check each of these against the code, quoting file and line, and write PASS, FAIL or UNVERIFIED for each: (a) the helper can only reach `ops.mark` and `ops.unmark` with validated fixed-shape arguments; (b) the keeper's own checks stay (`opsMarkCaller`: elevated token, not SYSTEM, signed-in session); (c) no web request can start the helper without the person accepting the Windows prompt; (d) a program running as the same Windows user cannot press the switch without the person seeing the prompt, and a replay of an old press fails; (e) the answer file or token cannot be read, replaced or raced by another user or process (`internal/blackbox/elevate_windows.go` is the precedent: check its folder permissions and cleanup); (f) the helper cannot be made to run another program (no `cmd.exe`, no path from the window); (g) the AI doors (MCP, Code mode, automation, sandbox) still cannot reach the helper, and the planned replacement of the guard test (P-15) fails when a new door appears; (h) fail-closed when the policy file cannot be read; (i) the audit line names the administrator and holds no database, collection or reads; (j) what the screen says about limits is true.
2. Name the tests P-13 to P-18 must contain for each FAIL or UNVERIFIED (so the code review P-19 can check them).
3. State the verdict on the first line: `Verdict: GO`, `Verdict: GO with changes` (then the list) or `Verdict: NO-GO`.

## Proof

The verdict file exists with a first-line verdict and ten checks (a to j), each PASS, FAIL or UNVERIFIED with file and line.

## Depends on

P-10. The build packets P-13, P-14 and P-15 wait for this verdict (graph edges). Nothing is merged by this packet.

## Eval

1. `head -1 docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md | grep -cE '^Verdict: (GO|GO with changes|NO-GO)'` prints 1.
2. `grep -cE '^\(?[a-j]\)?[ .:]*(PASS|FAIL|UNVERIFIED)|\| *(PASS|FAIL|UNVERIFIED) *\|' docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md` is at least 10.
3. `git diff --name-only $BASE..HEAD | grep -vxF docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md | wc -l` prints 0.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `no: a review document, no command.`
- MCP: `no: a review document, no tool.`
- Code mode: `no: a review document, no function.`
