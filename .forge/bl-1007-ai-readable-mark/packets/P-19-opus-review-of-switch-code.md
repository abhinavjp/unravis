# P-19 opus-review-of-switch-code

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after P-13 to P-18 are built on the branch. Risk **high**. Reviews the Keeper path, the helper that runs with administrator rights and the rewritten guard test. Release: rc.85 or later. Model: Opus, high effort (the owner's rule: Opus for security review). A fresh reviewer, not the one of P-11. Replaces the held P-07. The merge of P-13 to P-18 waits for the verdict.

## Outcome

A written verdict on the built code in `docs/ops/BL-1007-SWITCH-CODE-REVIEW.md`: GO, GO with named changes, or NO-GO, with ten checks. It answers the design review's open items (P-11 check list) against the code, and states what was and was not run.

## Write scope

- `docs/ops/BL-1007-SWITCH-CODE-REVIEW.md` (new)

## Must not change

Everything else. The reviewer writes only the verdict file. Fixes go back to the builders (one fixer pass; a fresh Sonnet re-review for wording fixes, Opus again for any change in `internal/aireadable`, `internal/server/ai_readable_switch.go` or the guard).

## Changes

1. Read the diff of P-13 to P-18 and `docs/ops/BL-1007-SWITCH-DESIGN-REVIEW.md`. For each FAIL and UNVERIFIED of the design review, find the test that now covers it and say PASS, FAIL or UNVERIFIED.
2. Check, quoting file and line: the helper starts only an argument array and never a command interpreter; every value is validated twice (window and helper) with the same patterns; the one-call folder and its permissions and removal on every path; the timeout cannot report done; a second press is refused; the route returns no keeper text and logs no database, collection or read name; the keeper files are untouched (`git diff --name-only $BASE..HEAD -- internal/keeper` prints nothing); the replacement guard fails when a new file starts the helper or a new AI door appears, and the old test's removal is the ONLY change to `sources_aireadable_test.go`; the matrix rows are exactly what the spec says; no MCP, Code mode, automation or sandbox path reaches the starter; the screen says nothing untrue about limits.
3. Run (read only) the Go tests of P-13 to P-15 and the guard, and record the counts. Anything not run (the real prompt, the real keeper) is written NOT RUN.
4. First line: `Verdict: GO`, `Verdict: GO with changes` (then the list) or `Verdict: NO-GO`.

## Proof

The verdict file exists with a first-line verdict and ten checks.

## Depends on

P-13, P-14, P-15, P-16, P-17 and P-18 built on the branch. Nothing in P-13 to P-18 is merged until the verdict is GO. The live proof P-20 and the release wait for it. The lane K successor (BL-1010 P-14, deferred last) starts only after this verdict.

## Eval

1. `head -1 docs/ops/BL-1007-SWITCH-CODE-REVIEW.md | grep -cE '^Verdict: (GO|GO with changes|NO-GO)'` prints 1.
2. `grep -cE '^\(?[0-9a-j]+\)?[ .:]*(PASS|FAIL|UNVERIFIED|NOT RUN)|\| *(PASS|FAIL|UNVERIFIED|NOT RUN) *\|' docs/ops/BL-1007-SWITCH-CODE-REVIEW.md` is at least 10.
3. `git diff --name-only $BASE..HEAD | grep -vxF docs/ops/BL-1007-SWITCH-CODE-REVIEW.md | wc -l` prints 0.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `no: a review document, no command.`
- MCP: `no: a review document, no tool.`
- Code mode: `no: a review document, no function.`
