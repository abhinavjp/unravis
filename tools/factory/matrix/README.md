# Test impact matrix

A derived, deterministic table: backlog id -> test specs -> areas -> modules -> UI states (screens).
Nothing is stored except `baseline.json`; the pieces already live in:

- `tools/ci/impact-map.json`: `e2e.areas` (area -> web path globs = modules), `e2e.specs` (spec -> areas), `uiaudit.areas` (area -> screen id globs)
- `tools/screens/screens.json` and `tools/uiaudit/extra-screens.json`: the screens
- `tools/e2e/specs/*.spec.ts` and the `Test:` field of `docs/BACKLOG.md`

## Commands
- `node tools/factory/matrix/build-matrix.mjs [--root R] [--out file]`: the matrix as JSON (byte-stable).
- `node tools/factory/matrix/check-matrix.mjs [--root R] [--json]`: exit 0 ok, 1 problems, 2 usage.
- `check-matrix.mjs --write-baseline`: writes the first `baseline.json` (refuses if hard failures exist or the file exists).
- `node tools/factory/matrix/test-matrix.mjs`: offline self-test.

## Honest limit
A journey is an **area**; a UI state is a **screen id** from the two screens lists. A screen reaches specs only through its
area, so "area X has a spec" does not prove that spec visits every screen of X. Interactions inside a screen
are not enumerated here.

## Reading a failure
Hard failures (never baselined): `specUnmapped`, `specUnknownArea`, `screenUnmapped`, `mapStaleSpec`, and `backlogTestMissing`
for ticked items (unticked items only warn). Each failure prints the question to answer, and the fix is
almost always one line in `tools/ci/impact-map.json` or `docs/BACKLOG.md`.

Ratchet gaps (`areaScreensNoSpec:<area>`, `specNoBacklog:<spec>`) are compared with `baseline.json`:
a gap that is not listed fails (new gap); a listed gap that is gone also fails ("remove it from baseline.json"),
so the list only shrinks. Never add entries by hand to hide a new gap.
