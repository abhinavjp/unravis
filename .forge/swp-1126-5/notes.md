# SWP-1126-5: remote log-path stream hardening

## Goal, behavior and acceptance

Allocated requirement: `tools/remote` ordinary log reads validate only path text and may follow minion-side junctions/links. Document that log roots must not be writable by ordinary users; refuse any colon other than an initial Windows drive-letter colon. No new remote traversal feature is requested.

Current `Test-PathCharset` and wildcard twin allow colons anywhere; `Test-PathAllowed` calls the wildcard validator. A path like `C:\ProgramData\Unravis\a.log:stream` reaches `file.read` or `Get-Content` as an allowed log path. Linux/relative colons and wildcard streams must also fail. Existing ordinary drive paths, case-insensitive Windows roots, Linux case-sensitive roots, wildcard-final-segment and 260-character limit remain unchanged. Root and nested junctions remain a documented operator trust boundary, not a technical prevention claim.

Acceptance: offline Windows PowerShell tests fail with the original validators for direct/config/wildcard/recipe/command stream inputs, then pass with the fix, while existing path/quoting/readonly tests stay green. No SSH connection, live server/database write, customer data or credentials. A real Windows test command is recorded. The patch has a fresh security/adversarial review and full prepush evidence before integration.

## Reuse map and plan

- `tools/remote/RemoteSalt.Lib.ps1` existing two charset validators and `Test-PathAllowed`: add one shared drive-colon check; preserve existing regex character/length caps. No separate path parser.
- `tools/remote/Test-RemoteSalt.ps1` existing offline Check harness, configured fake roots and dry-run command/recipe tests: add stream refusals and unchanged-path controls before implementation.
- `docs/ops/REMOTE-SALT.md` existing safety rules / REMOTE_LOG_PATHS: narrow text-vs-link trust warning and targeted remediation.
- `docs/user/remote-log-safety.md`: brief operator help and exact offline Windows command. `docs/whatsnew/fragments/remote-log-stream-safety.json`: honest change note, no new UI feature.

## Failure states / contracts

Empty/too-long/odd-character inputs, misplaced/multiple/stream colons, alternate Windows path separators, Linux and relative paths, terminal wildcards, YAML/shell injection, missing log roots and prefix traps remain bounded refusals. Allowed root syntax does not prove the minion's ACL or final path. Never fetch credentials or read a private file to demonstrate the problem.

No HTTP route, CLI verb, MCP tool, Code mode binding, state schema or secretscrub change. Existing PowerShell commands keep their help/flags. Backend/UI and Playwright/theme/keyboard/loading states: not applicable, no app capability or screen changed. CLI/MCP/Code mode parity: not applicable to an internal path validator; existing remote commands unchanged. No new route/parity registry entry. New concurrency/race: not applicable. Footprint: input regex/colon scan is bounded by 260 characters, no filesystem/network I/O added; preserve boundary controls in test.

## Evidence to fill

1. Commit notes/tests, run `powershell.exe -NoProfile -ExecutionPolicy Bypass -File tools/remote/Test-RemoteSalt.ps1` on Windows before the fix and preserve failure.
2. Implement only validator/check and docs, rerun exact command and fragment validation.
3. Fresh independent security review; fix findings and rerun. Full `bash tools/ci/prepush.sh` with no skipped checks; baseline failures disclosed, no weakened checks. Dispatcher `packets-verified` remains unrecorded.
4. Coordinator merges updated integration into this task and no-ff integrates only after checks/review; impacted tests rerun there. Backlog remains open until actual live/reachability proof; remote minion ACL/link behavior is not live-verified.

## Decisions taken during implementation (2026-12-17)

- The colon rule is one shared helper (`Test-OnlyDriveColon`) used by both validators: a colon is allowed only as `[A-Za-z]:` at the very
  start. The 1..260 length cap and the character classes are unchanged (the cap is now an explicit length test, because a regex that
  skips the drive prefix would otherwise have allowed 261 characters).
- `REMOTE_LOG_PATHS` error text now names the rule (":" only as the drive letter).
- Scope narrowed against the first draft of this plan: **no `docs/user/` page and no `docs/whatsnew/fragments/` file.** Nothing a person
  sees in the app changes; `docs/user` pages are the in-app Help (`web/src/lib/help/pages.ts` lists `PAGE_ORDER`, and remote Salt is not
  in it), so a new page would be unreachable and would need a screen change. Per `docs/whatsnew/README.md`, a change nobody can see
  needs no fragment; the pull request says "no visible change". The operator-facing words live in `docs/ops/REMOTE-SALT.md`.
- Evidence: `.forge/swp-1126-5/red-windows.log` (the final test file against the original validators: `748 passed, 45 failed`) and
  `.forge/swp-1126-5/green-windows.log` (`793 passed, 0 failed`) from
  `powershell.exe -NoProfile -ExecutionPolicy Bypass -File tools/remote/Test-RemoteSalt.ps1` on Windows 10.0.26300. Not live-verified:
  no SSH connection, no minion, no junction on a real server was exercised.

## Review fixes (2026-12-17)

Two independent fresh-context reviews (one adversarial, one security) reviewed commit `59d15f176`; both said "accept with fixes".
Findings and dispositions are in `.forge/swp-1126-5/review-adversarial.md` and `.forge/swp-1126-5/review-security.md`. In short:

- A drive letter without a separator (`C:logs`, `C:`) is no longer a drive: the colon rule now needs `[A-Za-z]:` followed by `\` or `/`,
  matched case sensitively, and the helper refuses an empty or null input.
- The migration is documented: `docs/ops/REMOTE-SALT.md` and `tools/remote/remote.env.example` say that an entry with a colon anywhere
  else, or a drive-relative one, is refused at start and what to do about it.
- Tests grew: drive-relative forms (validators, allowed path, config root), the recipe builder and the pull gate now have their own
  stream checks. The red log is the raw output of the final test file against the original validators (`748 passed, 45 failed`); the
  green log is `793 passed, 0 failed`.
- A third independent pass then reviewed only the fixes (`59d15f176..99c3d0a94`) and said "accept"
  (`.forge/swp-1126-5/review-delta.md`); its one text finding (the refusal message still contradicted `C:logs`) and its one
  documentation finding (`Audit` returns before the settings are read) are fixed in `c0ad1fc3b`.

## Gate (2026-12-17)

First run, `bash tools/ci/prepush.sh` in a detached **LF** worktree at `eae9dcb78`, while a second gate and several `go test` runs
were on the same machine: steps 1, 2, 3, 4, 7, 8, 11, 13, 14, 15 and 16 ok; 5, 6, 10 and 12 skipped (no Go, module or web file
changed); **step 9 FAILED** — `13 failing, 39 in baseline, 9 new`. Logs: `.forge/swp-1126-5/gate-prepush-lf-first-run.log` and
`gate-result-first-run.json`.

This branch changes **no Go file at all** (`git diff --name-only origin/develop...HEAD -- '*.go'` prints nothing), and the blobs of
the two named failing tests are identical to `origin/develop` (`clumsy_test.go` `d198cf3f…`, `diag_test.go` `b53ead91…`), so step 9
cannot be caused by this change. The two named new failures were
`TestClumsyStopInTheMiddleOfWritingLeavesWholeLinesAndACleanManifest` ("only 1 ticks finished collecting, want 3") and
`TestDiagLogCallbacksRunOutsideTheLock` ("a callback that writes a line deadlocked the log"); on clean `origin/develop` `f870063c8`
both pass alone (`1/1` and `3/3`, `external/evidence/clean-f870063c8-two-tests-alone.log` and `-loaded.log`), and the same
`TestClumsyStopInTheMiddle…` also failed in the BL-806 gate, a second branch that likewise changes no Go file. The gate is re-run on
a quiet machine; no gate pass is claimed until then.
