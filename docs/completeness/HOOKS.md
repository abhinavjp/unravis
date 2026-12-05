# Completeness hooks (Claude Code)

Scripts in `tools/completeness/hooks/`, registered in `.claude/settings.json` (next to the two Housekeeping hooks). Node 22, no AI, no dependencies. Each entry is `command -v node >/dev/null || exit 0; node "$CLAUDE_PROJECT_DIR/tools/completeness/hooks/<x>.mjs"` with `timeout: 10`. Hooks are bypassable (another harness, a disabled hook); CI is the real backstop.

Common rules: event JSON on stdin; exit 0 allows; exit 2 blocks and stderr is shown to the model. A hard cap of 9.5 s kills the child checker and allows (stderr note). Any error inside a hook, a missing `check.mjs`, or checker exit 2 (tool error) **fails open**. Cheap path checks run before anything is spawned.

| Hook | Event / matcher | What it does |
|---|---|---|
| `stop.mjs` | Stop | Clean tree and no commits ahead of `origin/develop` (or master): silent no-op. Else runs `check.mjs --mode agent --json`; new gaps print the questions and exit 2. Loop guard: after 3 blocks in a session (counter `unravis-completeness-stop-<session_id>.json` in the OS temp dir) the stop is allowed and stdout carries `{"systemMessage":"UNRESOLVED GATE QUESTIONS\n..."}`. `stop_hook_active: true` also allows at once with that message, so it can never loop. A green run resets the counter. |
| `pre-bash.mjs` | PreToolUse Bash | `gh pr create/ready/merge`, `gh api .../pulls` with POST (or `-f/-F` fields), `git push` (not `--delete`/`-d`/`:ref`, and not when nothing changed) run `--mode pr`; the body from `--body`/`-b`/`--body-file`/`-F` goes to `--pr-body-file`. `Release.ps1`, `Promote-Develop.ps1`, `Invoke-RcSlot.ps1`, `Prepare-WhatsNew.ps1` run `--mode release`. Commands only mentioning these (`cat`, quoted text) do not trigger. |
| `protect.mjs` | PreToolUse Edit/Write/MultiEdit/NotebookEdit and Bash | Denies writes to `.claude/settings.json`, `.claude/settings.local.json`, `tools/completeness/**` (incl. `baseline.json`). Bash: a protected path with a write verb in the same command segment (`>`, `>>`, `tee`, `sed -i`, `mv`, `cp`, `rm`, `del`, `git checkout --`, `git restore`, `Set-Content`, `Out-File`, `Add-Content`, `Remove-Item`, `node -e` writing), `git commit --no-verify`/`-n`, `git config core.hooksPath`, and setting any `COMPLETENESS_*` variable. Reads (`cat`, `grep`, `git diff`, `ls`) pass. |
| `post-edit.mjs` | PostToolUse Edit/Write/MultiEdit | After `docs/BACKLOG.md`: `tools/ci/check-backlog-ids.mjs` plus a field lint of changed lines (uses `factory.lintBacklogFields` if `tools/completeness/lib/factory.mjs` exposes it, else a built-in: a ticked item needs `Path:` and `Test:`, backend-only items cannot be ticked). After `docs/whatsnew/fragments/*.json`: `validateFragment`. Feedback only: exit 0 with `additionalContext` naming `Group:`, `Path:`, `Test:`, `Flag:`, `Merged:`. Silent when clean. |

## Reading a block

Stop and pre-bash blocks start with `COMPLETENESS GATE` and a numbered list of questions (for example "BL-123 is ticked. Where is the button? ..."). Answer them by fixing the work (add the entry point, the `Path:`/`Test:` fields, the test) and retry; do not argue with the gate. Protect blocks say `the gate guards itself; ask nachi or edit in a PR labelled gate-change`.

## Human escape hatch

Only the owner: start the Claude Code process with `COMPLETENESS_HUMAN=1` in its environment (the protect hook reads its own process env). Text in a tool call never lifts the deny, and setting `COMPLETENESS_*` from a command is itself denied. Gate edits otherwise go through a PR labelled `gate-change`.

## Tests

`node tools/completeness/hooks/test-hooks.mjs` (fake checker via `COMPLETENESS_CHECK`, honoured only with `COMPLETENESS_TEST=1`; `COMPLETENESS_HOOK_CAP_MS` likewise). Covers all four hooks, the loop guard, the cap and no-op timing.

## Timing (Windows 11, Git Bash, median of 5, this worktree)

- No-op Stop (clean tree): 200 to 280 ms (3 git calls dominate; node start ~45 ms). Pre-bash no-op: 40 to 60 ms. Protect/post-edit no-op are the same order as pre-bash.
- Relevant Stop against the real `check.mjs` (dirty tree, agent mode, no new gaps, 3 runs): 496, 498, 506 ms. Pre-bash on `git push` (runs `--mode pr`): about 2.0 s. Both are inside the 10 s cap; the no-op path stays well under the 500 ms the test enforces (about 300 ms on a loaded Windows PC).

## Deviations / notes

- `stop_hook_active` is honoured literally (allow at once with the systemMessage), so the 3-block counter only matters when the flag is absent.
- The no-op check treats any uncommitted file or any commit ahead of base as "relevant"; it is not path-filtered.
- Quoting is parsed with a simple tokenizer, not a shell; exotic obfuscation of a write is not caught (CI is the backstop).
