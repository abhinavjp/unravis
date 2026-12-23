# Completeness gates: no incomplete feature called done

Why: rc.78 shipped the SQL, Redis and Mongo "Check connection" backend (#615) with no screen, and the item was ticked. The owner's question was "Where is the button?". These gates ask that question by machine, at every step, with no AI in the checker. Spec: `docs/completeness/WORK-PACKET.md`.

## The checker

`node tools/completeness/check.mjs --mode agent|pr|release [--base origin/develop] [--head <ref>] [--json] [--run-tests] [--pr-body-file f] [--check-baseline]`

Exit 0 = nothing new, 1 = open questions (printed, with "To close:" for each), 2 = the checker itself could not run.

| Mode | Compares | Used by |
|---|---|---|
| agent | working tree against the merge base | the Stop hook |
| pr | base..head, plus the PR body | pre-push, the `ci-tools` job, the push and PR hook |
| release | the whole tree, tests run, plus R6 | Promote-Develop (exit 7), Release, the rc slot |
| release, `--static` | the whole tree, no tests run, plus R6 | Preflight-Release, Prepare-WhatsNew |

Rules: R1 a ticked item needs an entry point, click path, an existing named test that contains the item id, and a live-verified or demo-only-verified tag. R2 backend-only is never "done". R3 a new route, MCP tool, CLI command or collector needs a caller or entry. R4 the named spec exists and passes (90 s, cached; run with `--run-tests`, always on in release mode). R5 What's new and release notes agree with group completeness. R6 a feature group is complete: all parts merged, or the merged parts flagged `Flag: off-by-default <name>`, or an unexpired line in `tools/release/partial-groups.txt`.

Backlog fields (`Name: value`, ended by `;` or end of line): `Group:`, `Path:`, `Test:`, `Flag: off-by-default <name>`, `Merged: PR #N, rc.N`. Tag "backend only" in the item's first bracket means it can never be ticked.

## The baseline ratchet

`tools/completeness/baseline.json` lists the gaps that existed when the gates landed (seeded by `node tools/completeness/report.mjs`, which also writes `docs/completeness/REPORT.md`). Only gaps not in the baseline block. The baseline may shrink freely; it may grow only in a PR labelled `gate-change` (CI sets `COMPLETENESS_GATE_CHANGE=1` from the label). Edit it with `check.mjs --update-baseline` in that PR, never by hand.

## Where it runs

1. Claude Code hooks (`.claude/settings.json`, `docs/completeness/HOOKS.md`): Stop questions the agent before it can finish; PreToolUse gates `gh pr create/ready/merge`, `git push` and the release scripts; the gate files protect themselves; PostToolUse lints the backlog and What's new fragments. Hooks are bypassable, so they are not the backstop.
2. `bash tools/ci/prepush.sh`, step 13: cheap, never skipped by `--skip-tests` or `--skip-web`.
3. CI: the `ci-tools` job of `fast-gate.yml` (a needed job of the required check `fast-build`): checker tests, `--mode pr` with the PR body and labels passed through `env:` (never interpolated into the script), and the baseline check against the first parent.
4. Release stage: `Get-CompletenessVerdict` in `tools/release/ReleaseLib.ps1` runs `--mode release --run-tests`. It fails closed: no node, or a checker that cannot run, refuses. `-Yes`, `-SkipVerify` and `-NoUserVisibleChange` never skip it. Promote-Develop exits 7; the rc slot records that as a stop, not a skip. Prepare-WhatsNew asks only the static rules, on the commit the notes are built from: the tests run in Promote-Develop, on the exact candidate (BL-1265).

## Factory modules

The checker prefers the factory's modules when they exist (`tools/ci/check-backlog-reach.mjs`, `tools/release/check-feature-groups.mjs`, `docs/ui/entrypoints.json`, `tools/release/partial-groups.txt`) and otherwise uses local stubs that follow the same field format (this is why a run on an old commit such as rc.78 shows "factory: stub, module not landed": that tree has no modules). Every question says which it used ("factory: stub, module not landed" or "factory: module <path>"). On develop all four modules are present (PR 632), so the real ones run; items tagged guard, docs or prototype need no Path or Test, as in the factory check.

## Parity: the UI is not the only door

Owner rule 2026-12-03: anything the UI can do must also be possible through the CLI (`unravis`), the MCP tools and Code mode (`unravis code run`). The RC Agent and other tools reach each server's Unravis through Salt and can only use those three. Gap list: `docs/research/ui-parity-gaps.md`. Plan: `docs/ops/CLI-PARITY-PLAN.md`.

- **Routes:** every `/api` route has a line in `internal/server/testdata/parity-routes.txt` (`cli`, `planned` with an OPS id, or `ui-only` with a reason). `internal/server/parity_routes_test.go` fails a new route without one.
- **Screens, controls and flows:** `node tools/ci/check-parity-answer.mjs --base <ref> --pr-body-file <file>` fails a pull request that changes `web/src` (not tests or `.d.ts`) unless its body has a "## Parity" section. Three lines, `CLI:`, `MCP:`, `Code mode:`. Each is one of: a `` `backticked command or tool` `` (exists or added by this PR), `no: <reason of 12+ characters>`, or `later: BL-123 <reason>` where the id is in `docs/BACKLOG.md` or `docs/ops/CLI-PARITY-PLAN.md`. One line "No new capability: <reason>" replaces all three for a restyle or copy change. It runs in the `ci-tools` job (pull requests) and `prepush.sh` step 13 (a note only; there is no body yet).
- **Help an AI can read:** `TestEveryCommandIsSelfDocumenting` (internal/clicore/cmdtree) fails a visible command with no Short line, a command that does work with no example, or a flag with no usage text. `TestEveryToolIsSelfDocumenting` (internal/mcp) fails a tool with a description under 40 characters or an input with no description. Code mode typings are generated from the tool descriptions, so they follow. Gaps that existed on 2026-12-03 are in `help-debt.txt` / `describe-debt.txt` next to the tests; the lists may only shrink (a fixed gap must be removed from the list).
- **Review:** the reviewer checks the answer is true (THREAD-GATE section 4, "Parity"). The machine checks the answer exists and is well formed, not that the command works.
- **Not a rule yet:** the check does not read the diff for a new control or check that a named command exists. Backlog BL-950 tracks that step.

## Collection lifecycle: a collection an investigator cannot use is not done

Every Blackbox collection is answered through nine stages: collection, configuration, recording, storage, retrieval, visualization, investigation, diagnosis, recovery. `docs/blackbox/collection-expectations.json` says per class which doors must read it and how each stage stands; `docs/blackbox/collection-matrix.json` (generated from the code registries) says what exists. `tools/ci/check-blackbox-expectations.mjs` fails a collection no class covers, a stage left blank, a gap naming no backlog item, and any expected door that does not read a collection without a reason or a known-gap entry. It runs in the pre-push hook and the fast gate by impact (Blackbox, ops, MCP, Code Mode, coverage or Salt files, the matrix or the expectations changed). The known-gap baseline only shrinks. Details: `docs/blackbox/COLLECTION-EXPECTATIONS.md`.

## Known limits

The source-fallback caller search can miss callers built from separate strings; direct collector construction and dynamically named registrations are not scanned. The rc.78 notes had no exact item, group or endpoint reference, so R5 did not flag them. These show up as questions or misses in review, not as silent passes of a ticked item (R1 still needs proof).

## Changing the gate

Edits to `.claude/settings*.json`, `tools/completeness/**` and `baseline.json` need a PR labelled `gate-change`. The owner can lift the hook protection for a session by starting Claude Code with `COMPLETENESS_HUMAN=1`.
