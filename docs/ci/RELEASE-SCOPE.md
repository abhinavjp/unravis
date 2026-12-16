# Release scope gate

An `rc.N` tag on a backlog item is a promise. `tools/release/check-release-scope.mjs` (called by `Promote-Develop.ps1` before every promotion, fail closed) refuses the promotion to rc.N while any item tagged `rc.M` with M <= N is neither merged nor visibly moved. Born from rc.90: it shipped while BL-1055, 1056, 1088, 1089 (Must, owner ask) and 1090 (Must) were still open and tagged for it.

**Merged** means the item is ticked `[x]` or carries `Merged: <PR or rc>` (built, waiting for the owner's live check).

**Moved** means: change the tag to a later `rc.K` (K > N) and add `Moved: rc.M -> rc.K; <reason of at least 10 characters>`. A Must or an owner ask also needs `Owner-ack: YYYY-MM-DD` (only the owner may descope what he asked for). A dropped item `[~]` needs `Dropped: <reason>`. The gate compares with the backlog at the newest release tag, so a silent retag, a deleted item or a silent drop is an error, not a quiet change.

Triage help: `node tools/release/check-release-scope.mjs --target 91 --git-evidence --evidence-ref origin/develop` adds how many commits mention each item (0 means it was never started).

This gate checks promises made in the backlog. The wider chain (decisions and approved prototypes to build, test and release) is tracked in `docs/factory/trace/`.

## RC status and Blocker/Target

The slot writes `RC-STATUS.md` into its state folder (next to its log) for its green develop commit; the Fast gate summary of every develop push shows the same report. `--write docs/releases/RC-STATUS.md` makes a tracked copy on request. A Must, owner ask, or scoped item is a Blocker; other promised items are Targets. The slot refuses when an open Blocker lacks an implementing commit.

A commit counts only when it is on the chosen ref, names the ID in its subject, and changes product code. Backlog labels and Merged text are not commit evidence. The report also lists tests or markers, untagged owner commitments and items moved twice. A Blocker moved to a later rc shows its owner acknowledgement or MISSING. Open items without a commit are at risk when the slot is within 24 hours or already past.

A scope item may add `check: {"kind":"e2e","spec":"path"}`, `{"kind":"go-test","name":"test regex","pkg":"package"}`, or `{"kind":"cli","args":["arg"],"expect":"optional text"}`. Run with `--run-checks --exe <path>`; each check has a 120-second timeout. Without a declared check the report says markers only. The early slot has no exe, so it explicitly skips the marker/check scan.

The merge flow calls `node tools/release/rc-status.mjs --validate-checks --base <develop before the merge> --exe <exe built from the merge commit>`. Wiring this into the PR job needs a built exe, which that job does not have today.

## Authoritative RC manifest

Run `node tools/release/rc-manifest.mjs --target 92 --ref origin/develop --json` for the combined backlog, scope, approved audit requirements and release-group inventory; `--write FILE.md` also writes the Markdown report. The working-tree inputs and the commit evidence on the selected ref can differ. Findings on Blockers exit 1; unreadable or invalid inputs exit 2. The report preserves unknown dependency references for review and counts findings, not distinct items. It checks commit evidence only; the existing artifact and release gates remain necessary.

Add `--propose-reschedule` to see eligible Target moves. `--apply` writes those moves to the backlog and appends them to `docs/releases/RESCHEDULE-LOG.json` (override with `--log`); it requires `--propose-reschedule`. Items moved twice have raised priority, and three moves require an owner decision. `--now` supplies the report time and the log date.
