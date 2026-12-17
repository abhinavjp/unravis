# Handover: the external workstream

Written on 2026-12-17 for whoever picks this up. Everything below is on GitHub and on this machine; nothing is only in a worktree.

## Where things are

| Thing | Where |
| --- | --- |
| Pull request | #1178, draft, `external/integration` into `develop` — https://github.com/abhinavjp/unravis/pull/1178 |
| Integrated work | `external/integration` (five items, see below) |
| Unfinished work | `external/bl-630` at `19aba1c08` and `external/swp-1129-1` at `bcb573990`, both pushed, neither merged into the pull request |
| Worktrees here | `unravis` (integration), `bl-630`, `swp-1129-1`, `lf-integration2` (gate worktree, has a working `web/node_modules` link), `lf-dev-tip` (an untouched `origin/develop`) |
| Progress record | `external/PROGRESS.md` |

## What is done and published

SWP-1126-5, BL-806, FID-17, BL-710 and BL-CF-05 are integrated, reviewed twice each and in the pull request. None of them is
live-verified; the pull request body says what each one would need.

## What is left, in the order it should be done

1. **BL-630** — read `.forge/bl-630/review-adversarial.md` and `.forge/bl-630/review-security.md` finding by finding and confirm that each
   fix is present and has a test. The checkpointed state builds, vets and passes `internal/blackbox` (91.930 s), `internal/bbsql`
   (69.863 s) and `cmd/unravis-blackbox` (52.438 s). Then merge `origin/develop` into `external/bl-630`, run the gate in an LF worktree,
   integrate with `git merge --no-ff`, re-run the impacted tests, push.
2. **SWP-1129-1** — its adversarial review was done but never written into the worktree. The findings, as they were relayed:
   **M1 (MUST)** read the snapshot before starting the walk; **S2** split defers; **S3** a test of the real `Recorder.stop`; **S4** unit
   tests of the stop channel; **S5** a goroutine and select guard; **S6** rate-limited diagnostics; **S7** commit the footprint document;
   **S8** wording. Check the checkpointed fix round against that list, finish what is missing, then the same integration steps. The
   checkpointed state builds, vets and passes `internal/blackbox` (88.974 s); the `-race` run in `green-race.log` was not repeated.
3. **Reserve items** — SWP-1125-1, SWP-1125-3, SWP-1206-2, BL-712, BL-750, SWP-1206-5, BL-714. Not started. Start them only once both
   items above are done or blocked. BL-712 and SWP-1125-3 need nachi's standalone prototype approval before their UI parts.
4. **Live verification** — nothing in the pull request has been proven on a real server, a real recorder, a real minion or a second
   browser profile.

## What the gate says, and why it never passed here

Four complete runs are recorded in `external/evidence/gate-integration-runs.md`. The last one, on the tree the pull request is on
(`0564bf77a`): fourteen steps ok, step 10 skipped, step 9 failed with `internal/pipesec` and `internal/remote/sshdirect`. Those two
packages are not in this workstream's diff, and they fail the same way on an untouched checkout of develop
(`external/evidence/gate-step9-process-start.md`). No gate has passed on this host, and none is recorded as passed.

## Environment facts that will cost you an hour if you do not know them

- **Toolchain.** `export PATH="$PWD/toolchains/node-22.23.5/node-v22.23.5-win-x64:$PWD/toolchains/go/bin:$PWD/toolchains/golangci-lint-2.15.0-windows-amd64:$PWD/toolchains:$PATH"` from the session root. Go 1.27.5, golangci-lint 2.15.0, Node v22.23.5.
- **Node version matters.** v22.22.0, the toolchain's original Node, fails six web tests on an untouched checkout of develop
  (`external/evidence/gate-step12-node-version.md`). Every CI job pins v22.23.5.
- **Run gates in a detached LF worktree**, one gate at a time: `git -c core.autocrlf=false worktree add --detach ../<name> <sha>`. A CRLF
  checkout fails three CI-tool self-tests. No git configuration may be stored.
- **`web/node_modules` in a gate worktree** must be a directory link whose target is an **absolute** path; a relative target resolves
  inside the worktree and the gate then skips step 12 without saying why it matters.
- **gofmt is judged on committed blobs**, not on the working tree; a CRLF worktree file is not a formatting signal.
- **Do not `git fetch` while a gate is running.** Step 1 compares against the local `origin/develop` ref.
- **Pushing** needs `git -c credential.helper= -c credential.helper='!gh auth git-credential' push …`. The machine's Git Credential
  Manager holds a credential for `shahnachiketdipak-coder`, which this repository refuses with 403.
- **The pull request body must carry** a `## Parity` section, a `## Reuse map` section of three to six lines, and a line
  `Matrix: unchanged, <reason>`. All four checks pass on the current body; re-run them after any body edit.

## Rules that still bind

- No merge into `develop` or `master`, no force push, no tag, no release, no `tools/release/`, no write to a live server or database, no
  GitHub settings change. Opening and pushing `external/*` and pull requests into `develop` is allowed.
- No new baseline or known-failure entries, no weakened check, no hand-edited `state.json`; dispatcher attestations stay unrecorded.
- A new or visibly changed screen needs nachi's standalone prototype approval first.
- The two personal access tokens pasted in chat must be rotated by the user; none is stored in the repository or in memory.
