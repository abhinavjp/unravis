# Step 12's six web failures are the Node build, not the change

The gate's step 12 (`cd web && npm run check`, `cd web && npm test`) failed on the integrated tree `d9191c18a` with six failing tests.
Every one of them is the same difference: the word a zone label uses for the zero offset.

| Test | Expected | Actual |
| --- | --- | --- |
| `BBUI-3: one zone label, the same offset word the timestamps use` | `GMT+0` | `GMT` |
| `BBUI-3: a picker value is read as UTC, whatever the browser zone is, and a bad value is not guessed from now` | `London time (GMT+0)` | `London time (GMT)` |
| `SWEEP-F2-01: the zone name beside a box is the name on that day, so summer and winter differ` | `GMT+0` | `GMT` |
| `SWEEP-F2-02: the heading says GMT+1 over London summer rows, whatever day the clock says it is` | a heading naming `GMT+1` | a heading naming `GMT` |
| `SWEEP-F2-02: rows that straddle a clock change name their zone in each cell and not in the heading` | the heading without a zone | the heading naming `GMT` |
| `SWEEP-F2-C13: a moment on a row is shown in the header zone first, with the UTC text second` | `18 Dec 2026 13:00 GMT+0 (2026-12-18 13:00 UTC)` | `18 Dec 2026 13:00 GMT (2026-12-18 13:00 UTC)` |

The two files that hold them, `web/tests/blackbox.bbui.test.cjs` and `web/tests/sweep.f2.test.cjs`, are not in this workstream's diff:
`git diff --name-only origin/develop...HEAD` does not list either.

## What settles it

Those two files were run on a detached LF checkout of `origin/develop` `2b99a1fbf`, which this workstream never touched:

| Node | Result on untouched develop |
| --- | --- |
| v22.22.0 (the session toolchain's Node) | 36 tests, 30 pass, **6 fail** — the same six, in two separate runs |
| v24.18.0 (the Node installed on this machine) | 36 tests, **36 pass** |
| v22.23.5 (the version every job in `.github/workflows/fast-gate.yml` pins) | 36 tests, **36 pass** |

The failure follows the Node build, not the tree: v22.22.0 prints the zero offset as `GMT` where the tests expect `GMT+0`. Only the two
files that hold the six failures were run on the untouched checkout; the rest of the web suite was not re-run there.

The gate was therefore run again on the same integrated tree with the CI-pinned Node v22.23.5 first on the PATH.

## The toolchain

`node-v22.23.5-win-x64.zip` was downloaded from `https://nodejs.org/dist/v22.23.5/`; its SHA-256
`4a191082e9706866830379d577d2cc8a50c776fcd9436a8d061b063ed0d9a0e3` matches the official `SHASUMS256.txt` of that release. It is extracted
under the session's `toolchains/`, outside the repository. No git configuration was stored or changed.

No test, no baseline file and no check was changed to make this pass.
