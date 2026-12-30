# Release scope gate

An `rc.N` tag on a backlog item is a promise. `tools/release/check-release-scope.mjs` (called by `Promote-Develop.ps1` before every promotion, fail closed) refuses the promotion to rc.N while any item tagged `rc.M` with M <= N is neither merged nor visibly moved. Born from rc.90: it shipped while BL-1055, 1056, 1088, 1089 (Must, owner ask) and 1090 (Must) were still open and tagged for it.

**Merged** means the item is ticked `[x]` or carries `Merged: <PR or rc>` (built, waiting for the owner's live check).

**Moved** means: change the tag to a later `rc.K` (K > N) and add `Moved: rc.M -> rc.K; <reason of at least 10 characters>`. A Must or an owner ask also needs `Owner-ack: YYYY-MM-DD` (only the owner may descope what he asked for) or `Owner-Delegation: cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1` for non-blocker moves (any other id is an error). A dropped item `[~]` needs `Dropped: <reason>`. The gate compares with the backlog at the newest release tag, so a silent retag, a deleted item or a silent drop is an error, not a quiet change.

- **Owner-Delegation limits:** Blockers (`"blocker": true` in `rc-scope.json` or `Blocker: true` in `docs/BACKLOG.md`) may only be moved with `Owner-ack: YYYY-MM-DD (cmsg_...)` from nachi; `Owner-Delegation:` alone fails. A second `Moved:` under `Owner-Delegation:` is accepted with a `REPEAT-DEFER` warning; a third `Moved:` is an error (nachi must move it again).

Triage help: `node tools/release/check-release-scope.mjs --target 91 --git-evidence --evidence-ref origin/develop` adds how many commits mention each item (0 means it was never started).

This gate checks promises made in the backlog. The wider chain (decisions and approved prototypes to build, test and release) is tracked in `docs/factory/trace/`.

## RC status and Blocker/Target

The slot writes `RC-STATUS.md` into its state folder (next to its log) for its green develop commit; the Fast gate summary of every develop push shows the same report. `--write docs/releases/RC-STATUS.md` makes a tracked copy on request. A Must, owner ask, or scoped item is a Blocker; other promised items are Targets. The slot refuses when an open Blocker lacks an implementing commit.

A commit counts only when it is on the chosen ref, names the ID in its subject, and changes product code. Backlog labels and Merged text are not commit evidence. The report also lists tests or markers, untagged owner commitments and items moved twice. A Blocker moved to a later rc shows its owner acknowledgement or MISSING. Open items without a commit are at risk when the slot is within 24 hours or already past.

A scope item may add `check: {"kind":"e2e","spec":"path"}`, `{"kind":"go-test","name":"test regex","pkg":"package"}`, or `{"kind":"cli","args":["arg"],"expect":"optional text"}`. Run with `--run-checks --exe <path>`; each check has a 120-second timeout. Without a declared check the report says markers only. The early slot has no exe, so it explicitly skips the marker/check scan.

The merge flow calls `node tools/release/rc-status.mjs --validate-checks --base <develop before the merge> --exe <exe built from the merge commit>`. Wiring this into the PR job needs a built exe, which that job does not have today.

## Continuous scope status (owner rule, 15 Dec 2026)

A missing rc commitment must be visible within minutes of a push, never at Promote. `node tools/release/scope-status.mjs [--target N]` runs the same two gates Promote runs (this scope gate and the requirements chain S0, S1, S2, S4, S7) and adds evidence checks. `.github/workflows/release-scope.yml` runs it on every push to `develop`, on pull requests that touch `docs/BACKLOG.md` or `docs/requirements/rc-scope.json`, and every hour.

- Class: a Must or an owner ask is a BLOCKER, everything else a TARGET. Set at the start of the cycle by the tag and the priority; a BLOCKER is moved only with `Owner-ack:` (the owner's message id).
- State per item: DONE, MOVED, IN-FLIGHT (a commit names it), NOT-STARTED, FALSE-DONE (a `Merged: PR n` whose number is not in the first-parent history, or a tick with no commit naming the item: a label never replaces evidence), REPEAT-DEFER (moved twice without a later `Owner-ack:`).
- `cutAt` under `rc.N` in `docs/requirements/rc-scope.json` is the planned cut time. Within 24 h of it (or with no `cutAt`) every gate problem and every NOT-STARTED BLOCKER turns the run red; before that they are warnings listed as AT RISK. FALSE-DONE and REPEAT-DEFER are always red.
- A thread tagging an item for an rc, or building one, reads the table in the run's summary; nobody reconciles by hand at the end.

## Marker pre-flight

- **Continuous (no build):** `node tools/release/scope-status.mjs --markers` runs `tools/requirements/markers-sources.mjs` to check that every non-`doc` marker in `rc-scope.json` for `rc.N` appears in at least one tracked non-test source file under `web/src`, `cmd`, or `internal`. Missing markers are reported as `MARKER-MISSING-SOURCE` and exit `1`.
- **Before the tag (`Release.ps1`):** `Get-ScopeMarkerVerdict` builds `./cmd/audit-explorer` from the release tree and runs `tools/requirements/check.mjs` (`--only S0,S3,S5,S7,S8 --require-artifact`) against `docs/requirements/rc-scope.json` before tagging, so a missing marker fails pre-flight instead of failing at `Invoke-VerifyRelease.ps1` step B3a.

## One-pass pre-flight

Run all release-readiness checks together in one pass before starting a promotion or release:

```powershell
pwsh tools/release/Preflight-Release.ps1 [-Version 0.1.0-rc.N] [-Ref origin/develop] [-Json]
```

- **Never runs Playwright or test suites, never writes outside a temp directory and Go's build cache.** Only `Markers in the programs` builds: the app and the recorder of the exact commit, in a temp directory (about 15 s, up to 19 minutes with an empty build cache). It enforces per-call timeouts on read-only `git`/`gh` reads.
- **Runs every check without stopping at the first failure** and prints one table (`GATE | STATUS | WHAT IS WRONG | EXACT ACTION`), exiting `0` (no `FAIL`), `1` (one or more `FAIL`), or `2` (preflight itself could not run):
  1. Tools present (`node`, `go` >= `go.mod` first on `PATH`, `gh` logged in)
  2. Release lock free (local/remote lock read-only, no unfinished release for another version)
  3. Prototype drift gate (`tools/release/drift-gate.mjs`)
  4. Release scope (`tools/release/check-release-scope.mjs`)
  5. Requirements chain (`tools/requirements/check.mjs --only S0,S1,S2,S4,S7`)
  6. Markers in sources (`tools/requirements/markers-sources.mjs`)
  7. Untagged commitments (`tools/requirements/reconcile-untagged.mjs`: scope items missing `rc.N` tag in `docs/BACKLOG.md`, plus `INFO` for untagged `Must`/`owner ask` items)
  8. Feature groups (`tools/release/check-feature-groups.mjs`)
  9. Completeness, click matrix, and Blackbox reliability (reports cached/verified status or `INFO` that they will run on promote, without running them)
  10. Fidelity attestation freshness (`tools/ci/check-fidelity-attest.mjs` / `builtGlobs` diff against `docs/prototypes/registry.json`)
  11. What's new notes (`Get-WhatsNewPromoteVerdict`)
  12. Owner words (S6 `tools/requirements/check-approved-edits.mjs` and `Owner-ack: cmsg_...` on moved `Must`/`owner ask` items)
  13. Passphrase logging risks (`Get-PassphraseLoggingRisks`)
  14. Markers in the programs (`tools/requirements/markers-built.mjs`: the text this release promises is in the built app and recorder)
- `Promote-Develop.ps1`, `Invoke-RcSlot.ps1`, and `Release.ps1` call `Preflight-Release.ps1` first before any other gate.

The `release-scope` check on develop (`tools/release/scope-after-roll.mjs`, BL-1301) is red only for what the automatic roll would not clear, because open items of a cycle that has just started are not a failure. The promotion gates are unchanged.
