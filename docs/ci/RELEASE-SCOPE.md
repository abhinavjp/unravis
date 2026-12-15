# Release scope gate

An `rc.N` tag on a backlog item is a promise. `tools/release/check-release-scope.mjs` (called by `Promote-Develop.ps1` before every promotion, fail closed) refuses the promotion to rc.N while any item tagged `rc.M` with M <= N is neither merged nor visibly moved. Born from rc.90: it shipped while BL-1055, 1056, 1088, 1089 (Must, owner ask) and 1090 (Must) were still open and tagged for it.

**Merged** means the item is ticked `[x]` or carries `Merged: <PR or rc>` (built, waiting for the owner's live check).

**Moved** means: change the tag to a later `rc.K` (K > N) and add `Moved: rc.M -> rc.K; <reason of at least 10 characters>`. A Must or an owner ask also needs `Owner-ack: YYYY-MM-DD` (only the owner may descope what he asked for). A dropped item `[~]` needs `Dropped: <reason>`. The gate compares with the backlog at the newest release tag, so a silent retag, a deleted item or a silent drop is an error, not a quiet change.

Triage help: `node tools/release/check-release-scope.mjs --target 91 --git-evidence --evidence-ref origin/develop` adds how many commits mention each item (0 means it was never started).

This gate checks promises made in the backlog. The wider chain (decisions and approved prototypes to build, test and release) is tracked in `docs/factory/trace/`.

## Continuous scope status (owner rule, 15 Dec 2026)

A missing rc commitment must be visible within minutes of a push, never at Promote. `node tools/release/scope-status.mjs [--target N]` runs the same two gates Promote runs (this scope gate and the requirements chain S0, S1, S2, S4, S7) and adds evidence checks. `.github/workflows/release-scope.yml` runs it on every push to `develop`, on pull requests that touch `docs/BACKLOG.md` or `docs/requirements/rc-scope.json`, and every hour.

- Class: a Must or an owner ask is a BLOCKER, everything else a TARGET. Set at the start of the cycle by the tag and the priority; a BLOCKER is moved only with `Owner-ack:` (the owner's message id).
- State per item: DONE, MOVED, IN-FLIGHT (a commit names it), NOT-STARTED, FALSE-DONE (a `Merged: PR n` whose number is not in the first-parent history, or a tick with no commit naming the item: a label never replaces evidence), REPEAT-DEFER (moved twice without a later `Owner-ack:`).
- `cutAt` under `rc.N` in `docs/requirements/rc-scope.json` is the planned cut time. Within 24 h of it (or with no `cutAt`) every gate problem and every NOT-STARTED BLOCKER turns the run red; before that they are warnings listed as AT RISK. FALSE-DONE and REPEAT-DEFER are always red.
- A thread tagging an item for an rc, or building one, reads the table in the run's summary; nobody reconciles by hand at the end.

## Marker pre-flight

- **Continuous (no build):** `node tools/release/scope-status.mjs --markers` runs `tools/requirements/markers-sources.mjs` to check that every non-`doc` marker in `rc-scope.json` for `rc.N` appears in at least one tracked non-test source file under `web/src`, `cmd`, or `internal`. Missing markers are reported as `MARKER-MISSING-SOURCE` and exit `1`.
- **Before the tag (`Release.ps1`):** `Get-ScopeMarkerVerdict` builds `./cmd/audit-explorer` from the release tree and runs `tools/requirements/check.mjs` (`--only S0,S3,S5,S7,S8 --require-artifact`) against `docs/requirements/rc-scope.json` before tagging, so a missing marker fails pre-flight instead of failing at `Invoke-VerifyRelease.ps1` step B3a.
