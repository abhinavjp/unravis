# Release scope gate

An `rc.N` tag on a backlog item is a promise. `tools/release/check-release-scope.mjs` (called by `Promote-Develop.ps1` before every promotion, fail closed) refuses the promotion to rc.N while any item tagged `rc.M` with M <= N is neither merged nor visibly moved. Born from rc.90: it shipped while BL-1055, 1056, 1088, 1089 (Must, owner ask) and 1090 (Must) were still open and tagged for it.

**Merged** means the item is ticked `[x]` or carries `Merged: <PR or rc>` (built, waiting for the owner's live check).

**Moved** means: change the tag to a later `rc.K` (K > N) and add `Moved: rc.M -> rc.K; <reason of at least 10 characters>`. A Must or an owner ask also needs `Owner-ack: YYYY-MM-DD` (only the owner may descope what he asked for). A dropped item `[~]` needs `Dropped: <reason>`. The gate compares with the backlog at the newest release tag, so a silent retag, a deleted item or a silent drop is an error, not a quiet change.

Triage help: `node tools/release/check-release-scope.mjs --target 91 --git-evidence --evidence-ref origin/develop` adds how many commits mention each item (0 means it was never started).

This gate checks promises made in the backlog. The wider chain (decisions and approved prototypes to build, test and release) is tracked in `docs/factory/trace/`.
