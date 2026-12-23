# Worker isolation review, 24 Dec 2026: NOT APPROVED (BL-1238)

Reviewer: independent security review subagent (did not author BL-1238). Base: `38283548e6ef6606981eaf5b119b269f4a16f939`; the four `REVIEW_PATHS` equal `origin/develop` as last fetched. `isolation-review.json` was not produced.

Findings 1, 2 and 3 are answered by BL-1313. A fresh review has to confirm that before anything is switched on.

## Findings

### 1. High, blocks: a merge commit hides denied paths and secrets from the publish check
`tools/factory/conduct/replenish.mjs:391` (path check) and `:396` (secret check); pushed at `:416`.

- **Cause.** Both checks use `git log` without `-m` or `--diff-merges`. Git then lists no files and no patch for a merge commit.
- **Attack.** The worker commits a harmless change A, then a merge commit (parents A and base) whose tree also adds `.github/workflows/x.yml`. Only A's files are listed, so both checks pass. A forged prepush pass is already accepted by design. The owner's credential then pushes the branch to the real repository and opens the PR.
- **Reproduced** in throwaway repositories through the real `publishIsolated` (local bare remote; `gh`, `submit` and job state stubbed). The same workflow file with a fake `ghp_` value:
  - in a plain commit: `failed: diff touches a denied path (.github/workflows/x.yml)`, nothing pushed;
  - in a merge commit: stage `pr`, and the workflow file is on the remote branch.
- **Reach.** The owner's `gh` token has the `workflow` scope, so GitHub should accept the push. An `on: push` workflow on a branch runs from that branch, before any review. The repository default token is read-only, but a workflow can ask for more in its own `permissions:` block, including `contents: write` (releases, unprotected branches). `develop` needs only the `fast-build` check and 0 approvals, and a check takes its job's name, so a planted workflow with a job named `fast-build` may satisfy that check itself and, with write permissions, merge its own PR. The GitHub part follows from how GitHub works and from settings I read; I did not run it. No repository Actions secrets or environments were listed.
- **Smallest fix.** After `base` is known, refuse the bundle unless `git rev-list --min-parents=2 <base>..<head>` succeeds and is empty. Also check `git diff --no-renames --name-only -z <base> <head>` against `DENIED_PATH`. Add the merge case to `test-replenish.mjs`. (`rev-list` does list the merge commit in my reproduction.)

### 2. Low: the owner reads the worker's outbox before, or despite, a failed link check
`tools/factory/isolation/isolation.mjs:202` reads `probe.json` before `linkProblem` at `:204`. `replenish.mjs:489` passes the isolation settings to `measureEffort` even when isolation has a problem, and in the dry run.
- **Attack.** Local-to-remote links are ENABLED on this PC now, so `status` and the dry run already read the outbox without the control in place. A planted link would be followed as the owner although status says NOT ISOLATED. The only thing preventing it today is that the worker is switched off. Apply `-HardenLinks` before the worker ever runs product code. Once local-to-remote links are disabled, this needs the setting to be switched back.
- **Fix.** Run `linkProblem` first and read nothing from the outbox if it fails; pass the settings to `measureEffort` only when isolation has no problem.

### 3. Low: the secret scan skips some added lines
`replenish.mjs:398` ignores every line starting `+++`, so an added line whose own text starts with `++` is never scanned (confirmed). Binary files are not scanned either. The worker holds none of the owner's secrets, so this is a backstop only.
- **Fix.** Skip `+++` only in file headers; refuse binary changes or scan them with `--text`.

### 4. Info
- `safe-read.mjs` `readTail` still compares the handle with a second `lstat`, and there is no race test (both asked for on 21 Dec). The OS setting is the control.
- The usage listener does not enforce a single connection: denial of service only.
- `WORKER-ISOLATION.md` owner step 5 omits `cli-usage.mjs`. The secret pattern (`dispatch.mjs`) and command check (`packets.mjs`) are outside `REVIEW_PATHS`.

## 1. Earlier findings at HEAD

| Earlier finding | State | Code |
|---|---|---|
| 1, 1b (planted links, swap race) | Fixed in code by requiring the OS setting; **not yet applied on this PC**. Path checks remain best effort. See finding 2 | `isolation.mjs` `linkProblem`, called at `:204`; installer `Set-LinkHardening`; `cli-usage.mjs` no longer reads worker files |
| 2 (review coverage) | Fixed | `REVIEW_PATHS` includes `cli-usage.mjs` |
| 3 (forged reading overrides a stop) | Fixed | `replenish.mjs` `hubStop`, about `:477-483` |
| 4 (worker times) | Fixed | usage comes over the loopback socket; the owner's clock is used |
| 5 (rate limit) | Fixed | `cli-usage.mjs:119`, owner's state file |
| 6 (CLI entry) | Fixed | `cli-usage.mjs:136`, `isolationStatus` |
| 7 (prototype keys) | Fixed | `cli-usage.mjs:47`, `Object.hasOwn` |
| Parser for the real `fsutil` output | Fixed | `parseSymlinkEvaluation`; reads this PC correctly |

## 2. New holes
Finding 1 is the one that blocks. No worker value reaches a shell: job id, branch and commit are matched by strict patterns, and commands use argument arrays. The bundle fetch uses one fixed refspec, no tags, and object checks. No repository hooks are configured. I found no way for the gate to report ISOLATED wrongly.

## 3. replenish.mjs
It only pushes a branch and opens a PR; it has no merge call. It respects the usage reserve: a hub reading over the reserve cannot be overridden, no usable reading means no start, and limits are clamped. When the hub gives no usable reading, the worker-supplied reading decides and could be forged low; starts stay capped (accepted earlier). The conductor's separate merge step needs autonomy level 3 and its own guard, which holds `.github/`, `tools/factory/` and other paths.

## 4. Installer
`-HardenLinks` is safe to run once, elevated, in PowerShell 7. From `D:\Projects\api-audit-explorer\.claude\worktrees\autonomy` (the main checkout is on `master`, which lacks these files):

    pwsh -File tools\factory\isolation\Install-WorkerIsolation.ps1 -HardenLinks

- **Changes one thing:** the machine-wide Windows setting `SymlinkEvaluation` local-to-remote, from enabled to disabled. Local symbolic links that point to network shares stop working for every user.
- **Does not touch** the account, task, ACLs, runtime or credential. It loosens nothing. A second run changes nothing. It throws if the setting did not take; it expects English `fsutil` text.
- **Undo (elevated):** `fsutil behavior set SymlinkEvaluation L2R:1`. `-Uninstall` does not undo it.

Status also says the installed `launcher.mjs` differs from HEAD. Adding `-RefreshRuntime` also copies `launcher.mjs` and `probe.mjs` from the checkout's HEAD into `C:\UnravisWorker\runtime`. That copy has no undo switch; do it after finding 1 is fixed and reviewed. A new probe is then needed.

## Evidence
- Unit tests: 67 of 67 pass. None covers a merge commit in the bundle.
- `isolation.mjs status`: NOT ISOLATED. Reasons: launcher differs from HEAD, probe missing a time or too old, local-to-remote links enabled, review covers another version.

## Not checked
- Nothing was run on GitHub, so the workflow run and self-merge are not demonstrated.
- The installer, the probe and the worker task were not run; ACLs were not tested as the worker.
- Whether the link setting also stops device-path link targets (`\\?\GLOBALROOT\...`). A full read of `conduct.mjs` (merge and replenish parts only), and whether forged `factory/*` statuses could satisfy its merge guard at level 3. By reasoning only: posting a status needs write access to the repository, and finding 1 is the only route to that I found; the guard also reads GitHub's PR file list, which should show the net diff and so hold on `.github/`.
- Windows privilege escalation, and vulnerabilities in git, Node or claude.exe.

## Second review, 24 December, and what was changed
The merge-commit finding is closed. The second review did not approve and found four more; each now has a test.

| Severity | Finding | Change |
|---|---|---|
| Medium | A Windows short name (`CLAUDE~1/settings.local.json`) or a nested `.claude` folder passed the path check | Every part of every path is checked. Short names, colons, backslashes, control characters and trailing dots or spaces are refused, and `.claude`, `CLAUDE.md`, `AGENTS.md`, `.mcp.json`, `.gitmodules` and `.githooks` are refused in any folder |
| Medium | One very long line could stall the scan for many seconds | A patch over 1 MiB or a line over 16 KB is refused before the scan |
| Low | `isolation.mjs probe` read the outbox while links could be followed | It checks the links first and does not start |
| Low | UTF-16 text after the first 8 KB passed the scan | A patch holding NUL or undecodable bytes is refused |

Also closed: links and submodules, secrets in file names, commit messages and other commit headers. The review now also covers `dispatch.mjs` (the secret pattern) and `packets.mjs`.

## Third review, 24 December, and what was changed
All four findings of the second review are closed. The third review did not approve and found two more ways past the check; each now has a test.

| Severity | Finding | Change |
|---|---|---|
| Medium | A `.lfsconfig` passed: checking the branch out would make git-lfs contact a server the worker chose | `.lfsconfig` is refused in any folder |
| Low | A commit that names another text encoding hid a secret in its message | The commit record is read as the bytes that are pushed, and refused when it is not UTF-8 |
| Low | Settings of other tools passed (`.codex`, `.cursor`, `GEMINI.md`, `.vscode`, `.husky`) | Refused in any folder |

What the secret check is for: it stops accidental leaks. A worker that wants to leak a value can split it over two lines, and no pattern finds that; the worker account has no secrets to leak.

Known cost: of 95 earlier pull requests without merge commits or blocked paths, 19 would be refused, 10 for ordinary text such as `key :=` and 9 for lines over 16 KB (mostly `followups.golden`). This fails safe. Make the reason name the file and line before the worker is switched on.

## Fourth review (delta `5c884ec35..e65d7fa94`): approved, code only

No High or Medium findings. This approves the code at that commit. It does not switch the feature on, and `isolation-review.json` was not written.

- **Low, open:** `.gitattributes` with `filter=lfs` plus a pointer file still passes. The worker chooses the object ID, never the server; the
  effect is a checkout that fails and content the check cannot see. Later fix: refuse added lines that start with
  `version https://git-lfs.github.com/spec/`, or `filter=` in `.gitattributes`.
- **Before switching on:** a refusal should name the file and line. A change to a module the reviewed files import, to `lib/control.mjs` or to
  `jobs.mjs` does not invalidate the review record by itself: treat such a change as needing a new review.
- **Not checked:** a real restricted account, the installer, real GitHub, and LFS servers that ask for a login.
