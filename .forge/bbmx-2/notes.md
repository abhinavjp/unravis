# BBMX-2: shrink the button-coverage allow list

## Goal
`tools/ci/check-button-coverage.mjs` (static gate) lists every control in the watched Svelte folders. Each needs a stable `data-*` hook and a
Playwright spec that clicks it and checks the result. Known gaps sit in `tools/ci/button-coverage-allow.json` (228 entries at start), which may
only shrink. This item shrinks it.

## Allocator's rules (Abhinav, via the package brief)
"`data-*` hooks and click specs only, no visible change; merge develop often."
- Only attributes are added to controls: no text, class, layout, order, behaviour or style change.
- Never add or widen an allow entry, never weaken the gate (the gate itself is not edited).
- Skipped: `BlackboxStatusDialog.svelte` (open PR 1161), everything under `internal/mcpsrv` and the other not-ours files of common.md.

## Current behaviour
- Gate: `node tools/ci/check-button-coverage.mjs` -> `360 controls, 131 clicked by a spec, 228 on the allow list` at the start.
- Evidence the gate accepts: the hook string in a spec line, a `.click(` (or dblclick, ...) within 12 lines, an `expect(` after the click within 12
  lines; or a `// covers:` manifest for loops over a table of hooks. Bare hooks (`data-x`) match by attribute name; `data-testid` by value.

## Acceptance
- Allow list strictly smaller, `--check-allow --base origin/develop` ok, `test-button-coverage.mjs` ok, gate ok.
- Every removed entry has a real click-and-expect in a spec that starts from the start screen (or from the shared helper that does).
- No visible change: diff of the .svelte files adds only `data-*` attributes (checked with a diff filter, see below).

## Failure states considered
- A new attribute name that some CSS or script already selects would change behaviour: every new name was grepped in web/src and
  tools/e2e first and is new.
- A shared hook across several controls would let one click "cover" a different action: hooks are per action; one hook is shared only by
  the same action drawn in mutually exclusive branches (listed in the report).
- Specs cannot run here (no browser): every spec is "written, not run". Existing specs were changed only by swapping a text locator for the
  hook locator on the same element, keeping the old text as an explicit `toHaveText` / `toHaveAccessibleName` check.

## Reuse map
- Navigation: the existing `savedConnections` / `withPreview` pattern of sources-ui.spec.ts and keeper.spec.ts (case home, Saved connections).
- Error states: `page.route` + the fixture's `allow(...)`, as bb-click-matrix specs do.
- Demo answers: `internal/server/keeper.go` demo previews (`#keeper=moved`), demo migrate answer.
- Hook naming: the per-file convention (valueless `data-*` in sources/, `data-testid` where the file already uses it).

## Plan / batches
1. sources/ConnectionsPage, sources/KeeperCard, sources/SavedFileDamaged (hooks existed) -> keeper.spec, sources-ui.spec, new
   bbmx2-saved-connections.spec.
2. further sources/ and wizard/ files, then Blackbox* files, as budget allows.

## Result (2026-12-17)
- Allow list 228 -> 158 (70 entries closed). `node tools/ci/check-button-coverage.mjs`: `360 controls, 202 clicked by a spec, 158 on
  the allow list` (start: 131 clicked, 228 allowed). `test-button-coverage.mjs` ok. `--check-allow --base origin/develop`: none added.
- Every .svelte diff is attributes only: checked by stripping the added `data-*` tokens and comparing with the base (all files equal).
- One web source test (scn1.l3 L3-03) now lets the Refresh button carry a data-* hook; its point (Refresh not inside an {#if}) stays.
- Shared hooks across mutually exclusive branches of the same action: `data-forget-place`, `data-forget-cancel`,
  `data-forget-missing-back` (BlackboxRemove: the "not placed" and "other server" branches), `data-load-retry` (AddAnotherDay: failed
  and stale, both call load()). Repeated loop items share one hook (`data-conn-test`, `data-day-show`, `data-hub-tab`, ...).
- prepush (PREPUSH_FAILFAST=0, after merging origin/develop): every step ok except step 13, the three known stale fidelity
  attestations (blackbox-status prototype + built screen, blackbox-doctor-journey built screen) that need a browser to renew.
- Specs: written, not run (no browser here).

## Left (158 entries)
BlackboxCharts (29), BlackboxRedisConnect (15), BlackboxMongoConnect (14), ConnectionsDrawer (11), ImportFilesPanel (10),
CreateProgress (9), BlackboxPanel status, snapshot, settings and reload parts (13), SourceGallery (8), BlackboxSqlCollect (5), the rest of wizard/,
BlackboxPlaceWizard (4), BlackboxLanes (4), BlackboxReadKey (3), the hook-only entries data-open-for (BlackboxStatusRow),
data-remove-row and data-cancel-files (ImportFilesPanel).
