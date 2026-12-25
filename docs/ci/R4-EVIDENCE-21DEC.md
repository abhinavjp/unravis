# R4 evidence questions in the rc slot, 21 Dec 2026

## What happened
The 18:53 (+04) automatic rc slot stopped in Prepare-WhatsNew: the release completeness check (`check.mjs --mode release --run-tests`) returned 37 R4 questions ("Which passing test proves <ID>?"). rc.97 had gone out on 20 Dec.

## Cause (what is proven, what is not)
- R4 is not a static rule. For every backlog item that names a `Test:` file, release mode runs that test and asks for a pass (`tools/completeness/lib/analyze.mjs` `namedTestRule`, `lib/specs.mjs`). A question means the item's named test file is missing, lacks the ID, or its targeted run did not return `passed`.
- Nothing changed in the evidence: the `Test:` lines of all 37 items are identical to rc.97 (no backlog diff for them), the checker rules are unchanged since rc.97 (only slot/pre-flight scripts changed), and the slot ran on the same tree as develop tip `0b75a241b`.
- At that tip all 37 pass. Static release mode: 0 questions. Release mode with tests, fresh completeness cache (own TEMP), the slot's Go settings (`GOENV=off GOFLAGS= GOWORK=off GOTOOLCHAIN=auto`) and a redirected LOCALAPPDATA: 0 questions for every Go-test item (the only R4 results left were e2e specs reported "Playwright is missing" in this bare worktree, none of the 37, plus baselined legacy items).
- So the 37 are a failed targeted run in the slot, not a missing or fake test. Only passes are cached (`specs.mjs`), so each spec file that has no cached pass in the slot's own temp folder runs again, and a timeout (90 s per spec, slot is busy building web and demo exe) or a transient failure reports as R4. The slot output dropped the checker's reason (`failed`, `timed out`, `runner unavailable`), so this cannot be confirmed from the log. That is the demonstrated gap.
- The 37 all name Go tests in the Blackbox, MCP and CLI packages; none is an e2e spec.

## Fix
`tools/release/ReleaseLib.ps1` now prints the checker's own reason after each question (`Why: ...`), so the next slot failure names the cause (timeout, failed, runner unavailable, ID missing). No rule, baseline or test was changed or weakened.

## Per-ID resolution
All 37 are resolved with no test edits: the test file exists, contains the ID, has a Go `Test...` function named for it, and the targeted run passes at `0b75a241b`. No ID was added to any test; no item was unticked.

BBCK-3, BBCK-7, BBCK-8, BBRS-1, BBRS-2, BBRS-3, BBSC-1, BL-1015, BL-1017, BL-1019, BL-1076, BL-108, BL-1109, BL-1111, BL-1112, BL-1113, BL-1115, BL-1116, BL-1117, BL-1118, BL-1150, BL-1151, BL-1152, BL-1153, BL-1154, BL-1170, BL-1171, BL-121, BL-812, BL-892, BL-893, BL-952, BL-961, BL-962, BL-963, BL-992, BL-994: existing test, passes.

## Remaining gaps
- Genuine evidence gaps among the 37: 0.
- Unproven: why the slot's runs failed. The next slot run will say, with the new `Why:` text. If it reports `timed out`, the right fix is a longer per-spec timeout or running the check before the web/exe build, not editing evidence.
- Not in scope and unchanged: the baselined legacy R4 items (94) that name no spec.
