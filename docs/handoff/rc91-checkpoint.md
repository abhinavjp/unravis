# RC.91 execution checkpoint (14 Dec 2026, updated 19:40 UTC)

Written so that nothing is lost if the Claude session ends or the plan changes. Everything below can be finished by a person or by `D:\Scratch\rc91-auto\run.ps1` without a model.

## State in one table

| Item | Value |
| --- | --- |
| Pull request | #1030 `claude/bl1089-build` into `develop` (BL-1089, BL-1114, BL-AUD-066, BL-1125), MERGEABLE, required check `fast-build` not yet green |
| Built commit (the exe the final gate runs used) | `91f10359b387ddc9b9a4489d179cfa984f484209` (full matrix ran on the exe of `35492a948`; the SQL forms, Redis and MongoDB were re-gated on this one) |
| Head | built commit + docs-only commits (this file, What’s new notes). Nachi accepted the doctor button and "(example)" label differences as known deviations on 14 Dec 18:24Z (option B). |
| Gate exe | `D:\Scratch\rc91-auto\gate-exe-final\unravis-demo.exe`, sha256 `8c821c429cac39ada6b65f7cf5dfb11e89507ac9f06bb90c45e57dd09bfc2b6d`; facts for the attestation in `D:\Scratch\rc91-auto\NEED-ATTEST.md` |
| Final full gate | `D:\Scratch\rc109-gate-out\run3` (10528 states, 1440 and 390, dark and light), started 12:25Z, about 3.5 to 4 h; log `D:\Scratch\hub-jobs\rc84\chain.log` (`GATE_EXIT n` at the end) |
| Previous full gate | `run2` at `91ebb84ad`: PASS 9133, FAIL 1395, MISSING 0; the causes were fixed in 7 hub batches (see below) |
| Last filtered gate | `sub8` at `858e2b058`: 1440 dark 7 FAIL of 2145 (5 pixel-only SQL form states, 2 prototype-only "(example)"), 390 select widths and headline 8 px (fixed in `35492a948`) |
| Hub jobs | all landed: 107495, 107496, 107497, 107507, 107510, 107512. Failed twice, lane `claude-chhaya-sonnet` (107508, 107509, exit 1, empty): use lane `agy-claude-sonnet-5-5-medium-claude-sonnet-5-5-medium` instead |
| CI on head | all green except `ci-tools` (the `Parity ...` step runs `check-fidelity-attest`: attestation stale until the factory thread attests). Locally parity, backlog id and approved-edits checks pass |
| Release lock | free (`rc.90` last released, 13 Dec 16:27Z). No `v0.1.0-rc.91` tag |
| Passphrase | Proton Pass reads `rc.1` and `rc.2` references (checked 13:40Z, nothing printed) |
| What's new | `docs/whatsnew/fragments/bl1089-connection-screens.json`, `bl1125-no-report-state.json` (validated with `tools/whatsnew/lib.mjs`) |

## Facts the attestation message needs (also in `D:\Scratch\rc91-auto\NEED-ATTEST.md` once the gate ends)

- Four "(example)" notice states: prototype-only mock label. The prototype's `isExample(s.id)` adds " (example)" to the option text only; the notice uses the bare label (prototype lines about 1820 and 1748). The app has no demo mode, so the built text is the real one. Evidence: screenshots of ids `d4a38af7...`, `61abeb01...`, `abc07cbc...` in the gate report.
- Doctor "Find out why" button at 390: not in the prototype. Kept on purpose (nachi values the doctor, UI, CLI, MCP and Code mode).
- Import-graph check of the develop merge (`D:\Scratch\hub-jobs\rc84\rs\graph.mjs`): 158 gated files, 291 reachable, 38 files changed by the merge; hits only `lib/api.ts`, `lib/appState.svelte.ts`, `lib/codeModeFlow.svelte.ts` (logic only, no markup, CSS or text). Brand `Button`, CaseKey, Export, Ledger, Updates, servers/CommandBlock: 0 hits. The script reruns one fixture (pc, real data, no problem, 1440 dark) on an exe built from the head and compares it to run3.
- Deviations (PR body): SQL No-access card without "Not sure why? Check this PC"; recorder card without a doctor button; Redis/Mongo certificate-not-checked warning without the audit-log sentence; "Kept in your saved list." dropped; Windows-refusal Save and check stays on the form; SQL Change-connection pre-fill only on the No-access card; selects at 390 follow the prototype's intrinsic width.

## Who does what

| Step | Who |
| --- | --- |
| Final gate run3 | running now (background process, BelowNormal) |
| Release pipeline | `D:\Scratch\rc91-auto\run.ps1` (started detached; log `run.log`, state `state.json`, stops write `STOPPED.md`) |
| Attestation (`node tools/prototypes/attest.mjs`, review of every pair) | the factory thread, after it gets `NEED-ATTEST.md` from the coordinator |
| Merge, promote, release, verify | `run.ps1`, stages 5 to 8, no questions asked (authorised by nachi) |

## If the script cannot run, do this by hand (same order)

1. Wait for `GATE_EXIT` in `D:\Scratch\hub-jobs\rc84\chain.log`; read `D:\Scratch\rc109-gate-out\run3\report.json` (`node D:\Scratch\rc91-auto\digest.mjs D:/Scratch/rc109-gate-out/run3`).
2. Send `NEED-ATTEST.md` to the factory thread; it attests and pushes to `claude/bl1089-build`.
3. When `fast-build` is green on the new head: `gh pr merge 1030 --repo abhinavjp/unravis --squash`; confirm MERGED with `gh api repos/abhinavjp/unravis/pulls/1030 --jq '[.state,.merged,.merged_by.login]|@tsv'`.
4. Read the release lock (`gh api "repos/abhinavjp/unravis/contents/lock.json?ref=release-lock"`; `free`), then from a worktree of `origin/develop`: `node tools/release/drift-gate.mjs` and `pwsh tools/release/Promote-Develop.ps1 -WaitMinutes 30`.
5. From a clean worktree of `origin/master` in PowerShell: `pwsh tools/release/Release.ps1 -Channel rc -Yes -Requester "Backlog build and releases" -WaitMinutes 30` (Go 1.27.5 first on PATH; `pass-cli` reads the passphrase).
6. Verify: tag `v0.1.0-rc.91` with 7 assets on GitHub, `node tools/requirements/check.mjs --rc auto --exe <unravis.exe from the released zip> --require-artifact`, then the SQL, Redis and MongoDB specs and `blackbox-status-unread.spec.ts` with `UNRAVIS_EXE` set to that exe.

## Rules that stay in force

No waivers, no skipped or quarantined tests, nothing run on the UK-01 server, never use `--accept-*` on the fidelity gate, never edit `docs/ci/flaky-tests.txt`, stop only processes you started, all code edits through the hub or Codex (delegate skills), not in a Claude session.

## Owed after the release

Opus security review of the "Trust server certificate" wiring and `rc103-warn`; ship `rc104-triage` (needs a BL-AUD-009 retag to rc.92 with Owner-Ack), `rc97-rcslot` (BL-1119) and `rc98-deadend` (BL-1120); parked for nachi: UK-01 `install-sql` on BG-SRV-UK-01, draft PRs 925, 636, 289, other-thread PRs 1014, 1009, 1007, 946, 892, 1019, 1021. Weekly Claude usage was 91% at 08:00Z; nachi's plan drops to Pro on 14 Dec.
