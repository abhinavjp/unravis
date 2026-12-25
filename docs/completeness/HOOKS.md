# Completeness hooks (Claude Code)

Scripts in `tools/completeness/hooks/`, registered in `.claude/settings.json` (next to the two Housekeeping hooks). Node 22, no AI, no dependencies. Each entry is `command -v node >/dev/null || exit 0; node "$CLAUDE_PROJECT_DIR/tools/completeness/hooks/<x>.mjs"` with `timeout: 10`; the push and PR check has `timeout: 60`. Hooks are bypassable (another harness, a disabled hook); CI is the real backstop.

Common rules: event JSON on stdin; exit 0 allows; exit 2 blocks and stderr is shown to the model. A hard cap of 9.5 s kills the child checker and allows (stderr note). Any error inside a hook, a missing `check.mjs`, or checker exit 2 (tool error) **fails open**, except for a push or PR command (next paragraph). Cheap path checks run before anything is spawned.

**A push or PR command this hook recognises is checked or refused** (owner, 25 Dec 2026: at most 60 seconds, and a timeout or missing evidence is never a pass). `pre-bash.mjs` runs with `--cap-ms 52000`, so it answers before Claude Code's own 60 s limit, after which the command would run. For these commands it refuses when the time runs out, the checker is missing or stops with an error, git fails, `origin/develop` is not in that copy (the message gives the fetch command), the event cannot be read, or the folder or branch cannot be worked out before the command runs (a `$variable`, `--all`, `--git-dir`). It checks the folder the push runs in (`git -C`, `cd`, the event's folder) with that folder's own checker, and the commit that is named (`git push origin <branch>`); without a name it checks the last commit.

**Only plain push and PR commands are accepted.** The check looks before the command runs, so nothing that could change what is published may run first in the same command. Before a push only a short, closed list may run: `cd`, readers (`echo`, `cat`, `grep`, `ls`, ...), `git add`, `git status`, `git log`, `git diff`, `git show`, `git rev-parse`, `git fetch`, and `gh` commands that only look. Everything else is refused with a sentence that says what to do: a commit, tag, checkout, pull or script before the push; a push inside `( )`, a loop, an `if`, a function or `$(...)`; `&`; `git -c ...`; variables such as `GIT_DIR` or `PATH`; an unknown push option; pushing a remote branch or tag right after a fetch; a PR text the check cannot read (standard input, a missing file). Commit first, then run `git push origin HEAD` as its own command.

| Hook | Event / matcher | What it does |
|---|---|---|
| `stop.mjs` | Stop | Clean tree and no commits ahead of `origin/develop` (or master): silent no-op. Else runs `check.mjs --mode agent --json`; new gaps print the questions and exit 2. Loop guard: after 3 blocks in a session (counter `unravis-completeness-stop-<session_id>.json` in the OS temp dir) the stop is allowed and stdout carries `{"systemMessage":"UNRESOLVED GATE QUESTIONS\n..."}`. `stop_hook_active: true` also allows at once with that message, so it can never loop. A green run resets the counter. |
| `pre-bash.mjs` | PreToolUse Bash | `gh pr create/new/ready/merge`, `gh api .../pulls` with POST (or `-f/-F` fields) or PUT `.../merge`, `git push` (not `--delete`/`-d`/`:ref`, and not when nothing changed) run `--mode pr`; the body from `--body`/`-b`/`--body-file`/`-F` goes to `--pr-body-file`. `Release.ps1`, `Promote-Develop.ps1`, `Invoke-RcSlot.ps1`, `Prepare-WhatsNew.ps1` run `--mode release`. Commands only mentioning these (`cat`, quoted text) do not trigger. |
| `protect.mjs` | PreToolUse Edit/Write/MultiEdit/NotebookEdit and Bash | Denies writes to `.claude/settings.json`, `.claude/settings.local.json`, `tools/completeness/**` (incl. `baseline.json`). Bash: a protected path with a write verb in the same command segment (`>`, `>>`, `tee`, `sed -i`, `mv`, `cp`, `rm`, `del`, `git checkout --`, `git restore`, `Set-Content`, `Out-File`, `Add-Content`, `Remove-Item`, `node -e` writing), `git commit --no-verify`/`-n`, `git config core.hooksPath`, and setting any `COMPLETENESS_*` variable. Reads (`cat`, `grep`, `git diff`, `ls`) pass. |
| `post-edit.mjs` | PostToolUse Edit/Write/MultiEdit | After `docs/BACKLOG.md`: `tools/ci/check-backlog-ids.mjs` plus a field lint of changed lines (uses `factory.lintBacklogFields` if `tools/completeness/lib/factory.mjs` exposes it, else a built-in: a ticked item needs `Path:` and `Test:`, backend-only items cannot be ticked). After `docs/whatsnew/fragments/*.json`: `validateFragment`. Feedback only: exit 0 with `additionalContext` naming `Group:`, `Path:`, `Test:`, `Flag:`, `Merged:`. Silent when clean. |

## Reading a block

Stop and pre-bash blocks start with `COMPLETENESS GATE` and a numbered list of questions (for example "BL-123 is ticked. Where is the button? ..."). Answer them by fixing the work (add the entry point, the `Path:`/`Test:` fields, the test) and retry; do not argue with the gate. Protect blocks say `the gate guards itself; ask nachi or edit in a PR labelled gate-change`.

## Human escape hatch

Only the owner: start the Claude Code process with `COMPLETENESS_HUMAN=1` in its environment (the protect hook reads its own process env). Text in a tool call never lifts the deny, and setting `COMPLETENESS_*` from a command is itself denied. Gate edits otherwise go through a PR labelled `gate-change`.

## Tests

`node tools/completeness/hooks/test-hooks.mjs` (also checks the real `.claude/settings.json` limits; fake checker via `COMPLETENESS_CHECK`, honoured only with `COMPLETENESS_TEST=1`; `COMPLETENESS_HOOK_CAP_MS` likewise). Covers all four hooks, the loop guard, the cap and no-op timing.

## Timing (Windows 11, Git Bash, median of 5, this worktree)

- No-op Stop (clean tree): 200 to 280 ms (3 git calls dominate; node start ~45 ms). Pre-bash no-op: 40 to 60 ms. Protect/post-edit no-op are the same order as pre-bash.
- Relevant Stop against the real `check.mjs` (dirty tree, agent mode, no new gaps, 3 runs): 496, 498, 506 ms. Both are inside the cap; the no-op path stays well under the 500 ms the test enforces (about 300 ms on a loaded Windows PC).
- Pre-bash on `git push` (runs `--mode pr`), 25 Dec 2026: 2.5 s to 20.6 s over six real pushes on a busy PC, of which the checker itself took 2.9 to 9.7 s when timed alone. It had grown to 25 to 56 s, past the cap, so pushes went unchecked. The checker started one git process per path and checked out the whole tree for two small modules; it now lists the tree once, reads files in one batch and writes out only those modules. Same answer, output and exit code on 20 past ranges, three of them with real findings.

## Deviations / notes

- `stop_hook_active` is honoured literally (allow at once with the systemMessage), so the 3-block counter only matters when the flag is absent.
- The no-op check treats any uncommitted file or any commit ahead of base as "relevant"; it is not path-filtered.
- Quoting is parsed with a simple tokenizer, not a shell; exotic obfuscation of a write is not caught (CI is the backstop).
- One reader (`command.mjs`) splits the command the way Bash does, and both the push check and the cd check use it. Everything that mentions a push and is not a known reader is refused, so `awk '/git push/'`, `xargs grep "git push"` or `X=$(gh pr create ...)` are refused although some are harmless. A command over 200,000 characters that mentions a push is refused.
- Not covered: this check catches mistakes, it is not a security boundary, and the pre-push gate and CI still run. It does not see a push from the PowerShell tool, inside a script file or by a delegated agent (`bash x.sh`, `codex exec "..."`); a git alias for push; a command kept in a variable set earlier, or a name broken up on purpose (`g\it push`); a `gh api graphql` query read from a file that already existed; a repository whose own settings push more than the current branch (`push.default=matching`, `remote.*.push`); a reader that writes into `.git` with `>`; a PC without `node`, or a hook file that cannot load.
- `gh pr create --head <branch>` checks that branch. `gh pr merge 5` and `gh pr ready 5` check the last commit of the folder they run in, not PR 5. A session uses the hook files of its own project folder, so an old copy keeps the old behaviour until it takes develop.
