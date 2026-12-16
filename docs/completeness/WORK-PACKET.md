# Work packet: deterministic feature-completeness gates

Owner ask (nachi, 2026-12-02): rc.78 shipped the SQL/Redis/Mongo "Check connection" backend with no screen, and the release notes called it a feature. Build pipelines and deterministic hooks that challenge the AI, so it cannot say "done" on incomplete work.

Branch from `origin/develop`, PRs `--base develop`. Implement on this PC with delegate/hub-delegate. Sonnet. Hooks and checks are scripts (Node, no AI). `claude -p` on nachi's API key only for the build work, about $3 left, expires 2026-12-03 04:00 GMT+4: do not spend it on anything a script can do. Blanket approval applies (see project instructions).

## Do not duplicate: the factory thread is already building

Factory thread (cmsg_...M6yUhWRu94yuQMCGaJbD6Ww, "Continue backlog build as software factory") owns the DATA and the product-side checks:
1. Definition of done text in `docs/BACKLOG.md` header, `docs/prototypes/PIPELINE.md`, THREAD-GATE, PR template.
2. Per-item fields in BACKLOG (entry point, click path, Feature/Group).
3. Feature groups, and the release check that fails a promote when a group is partly merged (Promote-Develop / Release / Invoke-RcSlot / Prepare-WhatsNew).
4. Capability-to-UI/CLI mapping file + CI test (new route / collector / MCP tool without an entry).
5. Goldfish review on the real build; contradiction checks in `tools/uiaudit`.

FIRST: `git fetch`, read their open PRs and branches (`gh api repos/abhinavjp/unravis/pulls`), and read the field names and mapping file they chose. Build on their format. If it is not merged yet, message the factory thread (message_thread is not available to you: ask the coordinator via your reply) and use their branch as base. Never invent a second format.

## What this thread owns: the enforcement layer

All code under `tools/completeness/` (Node ESM, like `tools/ci/*.mjs`, with `test-*.mjs` tests run by the CI tools test step).

### 1. `tools/completeness/check.mjs`: one checker, three modes
`node tools/completeness/check.mjs --mode agent|pr|release [--base origin/develop] [--json]`

It reads the diff against base and the repo files. Every rule is a pure function with a test. Rules (each prints the QUESTION an agent must answer, not just "failed"):
- R1 Ticked item has proof. A BACKLOG line changed `[ ]` -> `[x]` needs: an entry point, a click path from the home screen (or a CLI command for CLI-only items), a `Test:` that names an existing spec (`tools/e2e/specs/*.spec.ts` or a Go/CLI test) that contains the item id, and `live-verified` or `demo-only-verified`. Question: "BL-123 is ticked. Where is the button? What are the clicks from home? Which test starts at home and reaches it?"
- R2 Backend-only is never "done". An item tagged backend-only (or whose entry point is empty while it adds a route, collector, MCP tool or CLI verb) cannot be `[x]` as a feature and cannot appear in a What's new fragment or release notes highlight.
- R3 New capability has an entry. A route, collector, MCP tool, capability or CLI verb added in the diff must be in the factory's mapping file with a UI or CLI entry (reuse their test, do not re-implement the scan).
- R4 Test exists and passes (modes pr/release; skipped in agent mode unless cached-green). Run only the named spec(s), `--grep <id>`, with a 90 s timeout, and cache the result by hash of the spec + changed files in `$TEMP/unravis-completeness-cache.json` so a repeat is instant. Never the whole suite.
- R5 Docs and notes agree. A What's new fragment highlight must map to a feature whose group is complete (all parts merged or flag off by default). Release notes may not mention a backend-only item.
- R6 Group complete (release mode only): call the factory's group check (module import), do not copy it.

Ratchet: `tools/completeness/baseline.json` lists today's known gaps (from the report, below). The gate blocks only NEW gaps. A PR that makes the baseline bigger fails. A shrinking baseline is welcome.

### 2. Claude Code hooks (committed in `.claude/settings.json`, keep the two Housekeeping hooks)
All hooks: `command -v node >/dev/null || exit 0`, 10 s hard cap, silent and instant when the diff touches nothing relevant (target under 300 ms). No AI call anywhere.
- `Stop`: run `check.mjs --mode agent`. On failure: print the questions to stderr, exit 2 (the agent must answer them before it can stop). Loop guard: read `stop_hook_active` and a per-session counter in the scratch folder; after 3 blocks in one session, allow the stop but write the unresolved list to the end of the reply as "UNRESOLVED GATE QUESTIONS" so nachi sees it. Never hang.
- `PreToolUse` matcher `Bash`: when the command is `gh pr create`, `gh api .*pulls` with POST, `git push`, or a Release/Promote script, run `--mode pr`; block (exit 2) with the questions. Also block `gh pr ready` and merges while the gate is red.
- `PreToolUse` matcher `Edit|Write|MultiEdit` on `.claude/settings*.json`, `tools/completeness/**` and `baseline.json`: block, reason "the gate guards itself; ask nachi or edit in a PR labelled gate-change". (CI is the real backstop for this, see 3.)
- `PostToolUse` matcher `Edit|Write` on `docs/BACKLOG.md` and `docs/whatsnew/fragments/*.json`: instant lint of the field format, feedback only (exit 0 with the message in `additionalContext`), so the agent learns the format on the first edit.
- Document in `docs/ci/COMPLETENESS-GATES.md`: what each hook does, how to read a block, how to run the checker by hand, what is NOT covered.

### 3. Server-side backstop (hooks can be bypassed: another harness, `--no-verify`, a disabled hook)
- Add step to `tools/ci/prepush.sh` ("completeness") calling `check.mjs --mode pr`.
- Add the same call inside the existing required `fast-build` job (so no GitHub setting change is needed). If a separate job is simpler, make it advisory first and tell nachi; do not change branch protection.
- Fail the PR when `tools/completeness/**`, `.claude/settings.json` or `baseline.json` grow looser (baseline gets longer, a rule removed) unless the PR has label `gate-change`.
- Add a PR template block: entry point, click path, test name, "backend only? say so".

### 4. Release / promote stage
- In `Promote-Develop.ps1` and `Prepare-WhatsNew.ps1` (and the rc slot script `Invoke-RcSlot.ps1`): run `check.mjs --mode release` and stop with the questions on failure. Reuse the factory's group check; this step only wires it in and adds R5. If the factory already wired it, add only R5 and the test.
- Test: a fixture where a group has backend merged and UI not merged must fail the promote; a flagged-off backend must pass.

### 5. Completeness report (the current gaps)
`node tools/completeness/report.mjs` writes `docs/completeness/REPORT.md` (md, not html):
- Every `[x]` item with no entry point / click path / named test / verified tag.
- Every route, MCP tool, collector, CLI verb with no UI or CLI entry (backend-only today), grouped by feature. Start with BBCHK-1 (`POST /api/blackbox/check-connection`).
- Counts by backlog section, a top-20 worst list, and "what the gate would have said about rc.78".
- Seed `baseline.json` from it. Regenerate in CI on `develop` (weekly or on promote) and fail only on growth.
- Include the report as an attachment in your reply.

## Research (already done, summarised; do one short check if a link is needed)
Same pattern appears in public write-ups: a `Stop` hook that runs a deterministic check and returns exit 2 or `{"decision":"block","reason":...}` so the agent cannot finish; must read `stop_hook_active` to avoid infinite loops; keep checks fast and cached; put the same check in CI because hooks are bypassable. Sources: dev.to "The hook that won't let the agent say done", codeongrass.com "Make done mean tests passed", fbakkensen "Quality gates for coding agents: stop hooks", hexisteme "Stop hooks as hard constraints".

## Done means
- Checker + hooks + CI step + release stage + report merged to develop, tests green (`fast-build`), prepush clean.
- Proof it works on the real case: run `check.mjs --mode agent` against the commit range of #615 (Check connection backend only); it must produce the "Where is the button?" questions. Paste the output in the PR.
- Hook timing numbers (ms) for a no-op stop and a relevant stop, in the PR.
- No UI is involved, so no prototype. Update `docs/BACKLOG.md` with a new section and items (next free ids), ticked only when verified.
- Housekeeping: clean temp files and worktrees after.
- Reuse and completeness (owner rule, nachi 15 Dec 2026 13:36 UTC): the PR body has a "## Reuse map" (3 to 6 lines) for Blackbox, ops, MCP and Code Mode changes; the parent requirement stays open until its matrix row is `investigation-ready` and its journey test passes; `node tools/ci/check-blackbox-matrix.mjs --base origin/develop --head HEAD` is clean or pending with a stated reason; no SQL statement text reaches an external interface, export or log.

## Factory names (final, from commit decccb12 on claude/reach-guards, may not be pushed yet; fetch it as base if it exists)
- BACKLOG fields are "Name: value" ended by ";" or end of line: `Group: <slug>`, `Path: <home > ... click path | CLI: <cmd> | MCP: <tool>>`, `Test: <spec file>`, `Flag: off-by-default <name>`, `Merged: PR #615, rc.78`. Tag "backend only" in an item's first [bracket] means it can never be ticked.
- Entry-point map: `docs/ui/entrypoints.json` (test `internal/server/entrypoints_test.go`). Backend-only gaps: `docs/ui/BACKEND-ONLY.md` (both land in the factory's next commits).
- Reach checker: `tools/ci/check-backlog-reach.mjs`, `checkBacklogReach(text,{baselineIds,fileExists})` + CLI; baseline `tools/ci/backlog-reach-baseline.txt`; tests `tools/ci/test-backlog-reach.mjs`, `tools/ci/test-check-feature-groups.mjs`.
- Group check: `tools/release/check-feature-groups.mjs [--backlog f] [--allow f] [--whatsnew f]... [--ref sha] [--today YYYY-MM-DD]` returns `{ok, errors[], notes[]}`; already called from `Promote-Develop.ps1` before the DryRun exit. Allowances: `tools/release/partial-groups.txt` ("group | reason | expiry YYYY-MM-DD", seed blackbox-check 2026-12-09).
- R1/R2 call checkBacklogReach, R3 reads entrypoints.json, R6 imports checkFeatureGroups. Own baseline stays separate. The factory will not touch tools/completeness/ or .claude/settings.json.
