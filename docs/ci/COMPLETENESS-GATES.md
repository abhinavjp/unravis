# Completeness gates: no incomplete feature called done

Why: rc.78 shipped the SQL, Redis and Mongo "Check connection" backend (#615) with no screen, and the item was ticked. The owner's question was "Where is the button?". These gates ask that question by machine, at every step, with no AI in the checker. Spec: `docs/completeness/WORK-PACKET.md`.

## The checker

`node tools/completeness/check.mjs --mode agent|pr|release [--base origin/develop] [--head <ref>] [--json] [--run-tests] [--pr-body-file f] [--check-baseline]`

Exit 0 = nothing new, 1 = open questions (printed, with "To close:" for each), 2 = the checker itself could not run.

| Mode | Compares | Used by |
|---|---|---|
| agent | working tree against the merge base | the Stop hook |
| pr | base..head, plus the PR body | pre-push, the `ci-tools` job, the push and PR hook |
| release | the whole tree, tests run, plus R6 | Promote-Develop (exit 7), Release, Prepare-WhatsNew, the rc slot |

Rules: R1 a ticked item needs an entry point, click path, an existing named test that contains the item id, and a live-verified or demo-only-verified tag. R2 backend-only is never "done". R3 a new route, MCP tool, CLI command or collector needs a caller or entry. R4 the named spec exists and passes (90 s, cached; run with `--run-tests`, always on in release mode). R5 What's new and release notes agree with group completeness. R6 a feature group is complete: all parts merged, or the merged parts flagged `Flag: off-by-default <name>`, or an unexpired line in `tools/release/partial-groups.txt`.

Backlog fields (`Name: value`, ended by `;` or end of line): `Group:`, `Path:`, `Test:`, `Flag: off-by-default <name>`, `Merged: PR #N, rc.N`. Tag "backend only" in the item's first bracket means it can never be ticked.

## The baseline ratchet

`tools/completeness/baseline.json` lists the gaps that existed when the gates landed (seeded by `node tools/completeness/report.mjs`, which also writes `docs/completeness/REPORT.md`). Only gaps not in the baseline block. The baseline may shrink freely; it may grow only in a PR labelled `gate-change` (CI sets `COMPLETENESS_GATE_CHANGE=1` from the label). Edit it with `check.mjs --update-baseline` in that PR, never by hand.

## Where it runs

1. Claude Code hooks (`.claude/settings.json`, `docs/completeness/HOOKS.md`): Stop questions the agent before it can finish; PreToolUse gates `gh pr create/ready/merge`, `git push` and the release scripts; the gate files protect themselves; PostToolUse lints the backlog and What's new fragments. Hooks are bypassable, so they are not the backstop.
2. `bash tools/ci/prepush.sh`, step 13: cheap, never skipped by `--skip-tests` or `--skip-web`.
3. CI: the `ci-tools` job of `fast-gate.yml` (a needed job of the required check `fast-build`): checker tests, `--mode pr` with the PR body and labels passed through `env:` (never interpolated into the script), and the baseline check against the first parent.
4. Release stage: `Get-CompletenessVerdict` in `tools/release/ReleaseLib.ps1` runs `--mode release --run-tests`. It fails closed: no node, or a checker that cannot run, refuses. `-Yes`, `-SkipVerify` and `-NoUserVisibleChange` never skip it. Promote-Develop exits 7; the rc slot records that as a stop, not a skip.

## Factory modules

The checker prefers the factory's modules when they exist (`tools/ci/check-backlog-reach.mjs`, `tools/release/check-feature-groups.mjs`, `docs/ui/entrypoints.json`, `tools/release/partial-groups.txt`) and otherwise uses local stubs that follow the same field format (this is why a run on an old commit such as rc.78 shows "factory: stub, module not landed": that tree has no modules). Every question says which it used ("factory: stub, module not landed" or "factory: module <path>"). On develop all four modules are present (PR 632), so the real ones run; items tagged guard, docs or prototype need no Path or Test, as in the factory check.

## Known limits

The source-fallback caller search can miss callers built from separate strings; direct collector construction and dynamically named registrations are not scanned. The rc.78 notes had no exact item, group or endpoint reference, so R5 did not flag them. These show up as questions or misses in review, not as silent passes of a ticked item (R1 still needs proof).

## Changing the gate

Edits to `.claude/settings*.json`, `tools/completeness/**` and `baseline.json` need a PR labelled `gate-change`. The owner can lift the hook protection for a session by starting Claude Code with `COMPLETENESS_HUMAN=1`.
