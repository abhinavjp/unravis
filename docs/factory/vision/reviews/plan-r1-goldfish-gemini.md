# Goldfish Newcomer Review: `.forge/factory-complete/`

Reviewed as a first-time builder (`plan.md` + 18 tasks across all 18 phases, verified against repo `develop`).

**Checks out:** `tools/ci/prepush.sh` (`pp_begin`/`pp_end`), `tools/decisions/*.schema.json`, and `tools/ci/tool-tests.txt` exist as referenced, and `plan.md` wave numbering matches the Mermaid dependency graph.

## Blockers

- **`plan.md` §5.3 vs all downstream tasks** — Builders receive "the task file only plus the files it names", yet most tasks omit the file paths of upstream modules they must import or match (`TSK-01.3` omits `gate-result.mjs`/schema; `TSK-03.3` omits `observe/*.mjs` and `derive.mjs`; `TSK-10.4` omits `store.mjs` and `attest.mjs`). *Failure:* A builder invents incompatible function signatures or JSON schemas, breaking integration at merge.
- **Missing repo files referenced as existing** — `docs/ci/MODEL-EFFORT-POLICY.md` (`plan.md`, `TSK-13.1`), `docs/prototypes/factory-board/src` (`TSK-07.3`), `docs/factory/vision/evidence.mjs` (`TSK-16.2`), and `tools/ci/impact.mjs` (`TSK-15.1`, `TSK-17.1`) do not exist in the repo. *Failure:* Builders of `TSK-07.3`, `TSK-13.1`, `TSK-15.1`, `TSK-16.2`, and `TSK-17.1` cannot start or hardcode guessed paths/rules.
- **`plan.md` §5.1 / `TSK-00.1` (`sharedAppendOnly`)** — `tools/factory/factory.mjs` is listed as append-only ("may only gain lines"), but its subcommand map on line 9 is a single-line object literal (`const scripts = { ... };`). *Failure:* Any task adding a `factory` subcommand (`TSK-07.4`, `TSK-09.1`) must edit/delete line 9, failing `eval.mjs` scope checks.
- **`TSK-01.3` (`prepush writes gate-result.json`)** — Neither `TSK-01.1` nor `TSK-01.3` specifies where `gate-result.json` is written (currently `prepush.sh` deletes `$tmp` on exit), nor how per-step logs are captured for `logFile` and the last 40 lines. *Failure:* `TSK-01.3` writes to a temp/arbitrary path that `TSK-01.4` (`sync`) cannot find, or leaves an untracked file dirtying `git status`.
- **`TSK-10.4` (`Dispatcher loop with hub transport`)** — Does not name the hub Claude lane API, CLI, endpoint, auth mechanism, or any existing hub file. *Failure:* A newcomer cannot implement `transport-hub.mjs` without guessing the hub protocol.
- **`TSK-13.1` (`Guard policy with the exclusion list`)** — References missing `docs/ci/MODEL-EFFORT-POLICY.md` for the risky file list, writes `routing.json` without `tools/factory/` prefix, and leaves "owner" / "factory" GitHub logins and exported function signature undefined. *Failure:* Risky files pass unguarded or valid owner PRs are held.

## Majors

- **`TSK-07.3` (Proof vs Outcome)** — Outcome requires rendering the approved prototype light/dark with identical markup/styles/copy, but `eval` only checks `filesExist: [index.html]` and runs `TSK-07.2`'s `snapshot-endpoint-valid` API test. *Failure:* A blank `index.html` passes `TSK-07.3` eval.
- **`TSK-08.3` (Proof vs Outcome)** — `eval` has `commands: []` and checks only `shadow-week-report.md` exists; `autonomy-l1.json` and the "0 false advances over 7 days" condition are unchecked. *Failure:* An empty report passes eval and gates L1 prematurely.
- **`TSK-01.3` (Proof fragility)** — `eval` runs `bash tools/ci/prepush.sh --skip-tests --no-fetch` expecting `exit: 0`, which fails if `origin/develop` is absent or the branch is behind `develop` (step 1). *Failure:* Valid `TSK-01.3` implementation fails eval in a shallow/offline worktree.
- **`TSK-03.3` (Undefined contracts)** — Input shapes (`facts, state, ledger, requests, usage`), non-diagnosis action key formats, and `kind` fields (`command|requestTemplate`) are omitted; asks to "capture the real snapshot of 2026-12-08" without naming the source command/file. *Failure:* Incompatible action objects break `TSK-03.4`/`TSK-03.5`.
- **`TSK-15.1` & `TSK-17.1` (Write scope vs Must not change)** — `TSK-15.1` shares `prepush.sh` / `prepush-lib.sh` write scope with `TSK-01.3` (and external thread X1); `TSK-17.1` forbids editing `prepush.sh` yet relies on a "single added line owned by TSK-01.3" that `TSK-01.3` never mentions. *Failure:* `TSK-17.1` hook is never wired in `prepush.sh`.
- **`TSK-06.2` (Eval gap)** — Writes `.github/workflows/factory-liveness.yml` but `eval` only tests `check-factory-liveness.mjs`; workflow YAML syntax/schedule/permissions are unchecked. *Failure:* Broken workflow YAML passes eval.

## Minors

- **`TSK-00.1`** — `eval.mjs` is told to check `filesAbsent`, which is not in `plan.md` §6's schema (`commands`, `filesExist`, `scope`); `base` is hardcoded to `origin/develop` in every task eval block.
- **`TSK-09.1`** — `Changes` references `lib/statuses.mjs` without `tools/factory/` prefix; `factory attest` CLI wiring conflicts with `factory.mjs` append-only rule.
- **`TSK-11.1`** — Does not define "factory worktree root" path, "project attribution lines" format, or `delegate` / `hub-delegate` CLI invocation.
- **`TSK-12.3`** — Does not specify the path/schema of the L2 evidence file it validates.

## `plan.md` Newcomer Confusion

- **Undefined jargon:** `W0..W15`, `X1..X4`, `R1..R3`, `L1..L3`, `PAUSE file` (path unspecified), `hub`, `queue`, `sync`, `ledger`, `round`, `shadow`, `build-fidelity gate`, `nachi` (no GitHub handle).
- **Contradictions:** §5.3 (builders see only named files) contradicts §7 (later phases import earlier modules not named in task files); §5.1 (`factory.mjs` append-only) contradicts adding subcommands; §3 marks `TSK-06.3*` with `*` for external wait, but omits `*` on `TSK-01.3`/`TSK-15.1` despite their external X1 rebase dependency.

## Sampled Tasks (18 across all 18 phases)

| Task | (1) Start? | (2) Unknown / missing in repo | (3) Proof = Outcome? | (4) Most likely mistake |
|---|---|---|---|---|
| `TSK-00.1` | Yes | `filesAbsent` field; `PAUSE` path | Mostly (no `eval.mjs` self-test) | Strict diff check breaks `factory.mjs` edits |
| `TSK-01.3` | No | `gate-result.json` path; per-step log source | Partial (no schema check in `prepush.sh` run) | Writing `gate-result.json` to `$tmp` then deleting it |
| `TSK-02.1` | Yes | Exact `observed`/`unknown` error shape | Yes | Throwing on non-zero exit instead of returning `unknown` |
| `TSK-03.3` | No | `facts/state/ledger` shapes; 2026-12-08 source | Partial (golden created by same author) | Wrong action `key` or `requestTemplate` shape |
| `TSK-04.3` | Partial | `ledger-auto.jsonl` path; `hub` job fields | Yes | Overwriting `claude-verified` entries |
| `TSK-05.1` | Yes | `R*.round.json` / `answers.json` dir layout | Yes | Failing whole item on one malformed round |
| `TSK-06.2` | Partial | `factory/conductor` status context/repo | Partial (YAML not linted) | Leaving `permissions: write` or calling AI |
| `TSK-07.3` | No | `docs/prototypes/factory-board/src` missing | No (only checks `index.html` + API) | Inventing UI markup instead of matching prototype |
| `TSK-08.3` | Partial | `autonomy-l1.json` schema; shadow log path | No (`commands: []`, no L1 file check) | Writing L1 file despite false advances |
| `TSK-09.1` | Partial | `lib/statuses.mjs` path; `desk-item` writer | Yes | Allowing `attest` when `rev` != request `rev` |
| `TSK-10.4` | No | Hub lane API/CLI/auth; `store.mjs` path | Partial (mocked transport) | Polling before persisting `jobId` |
| `TSK-11.1` | No | Worktree root; attribution lines; `delegate` CLI | Partial (runner mocked) | Leaving worktree behind or auto-merging |
| `TSK-12.3` | Partial | L2 evidence file path/schema; decision app API | Yes | Allowing >5 questions or omitting `not-sure` |
| `TSK-13.1` | No | `MODEL-EFFORT-POLICY.md` missing; owner login | Partial (guard signature unpinned) | Missing `tools/factory/routing.json` path |
| `TSK-14.6` | Partial | Request log path/schema; `reset` time field | Yes | Treating `timer` as valid cause |
| `TSK-15.1` | No | `tools/ci/impact.mjs` missing | Partial (`<300s` on fixture only) | Marking `--scoped` result as full `pass` |
| `TSK-16.2` | No | `docs/factory/vision/evidence.mjs` missing | Partial (`--check` self-defined) | Fabricating/omitting `not measured` targets |
| `TSK-17.1` | No | `impact.mjs` & ratchet output paths; `01.3` hook | Yes | Reporting unmeasured regression as `ok` |
