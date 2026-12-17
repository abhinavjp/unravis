# Step 9 fails the same way on an untouched checkout of develop

The gate's step 9 compares the Go test run with `docs/desktop/baseline-go-tests.windows.txt` and fails on any "new failure".
Three gate runs on this workstream's branches failed it. This is the same comparison run on a checkout that this workstream
never touched.

| Run | Tree | Result |
| --- | --- | --- |
| `gate-swp-1126-5.log` (packet gate, LF worktree) | `external/swp-1126-5` at `eae9dcb78` — changes no Go file | `13 failing, 39 in baseline, 9 new` |
| `gate-bl-806-run1.log` (packet gate, LF worktree, machine shared with the run above) | `external/bl-806` at `00cbf2998` — changes no Go file | `9 failing, 39 in baseline, 6 new` |
| `gate-bl-806-run2.log` (packet gate, quiet machine) | `external/bl-806` at `e017858c1` — changes no Go file | `13 failing, 39 in baseline, 11 new` |
| **`clean-f870063c8-all-compare.log`** | **`origin/develop` `f870063c8`, detached LF worktree, no branch of this workstream in it** | **`10 failing, 39 in baseline, 9 new`** |

The clean run used the same command step 9 uses — `CGO_ENABLED=0 go test -count=1 -timeout 10m -json ./...` — and the same
comparison (`node tools/ci/compare-go-failures.mjs --baseline docs/desktop/baseline-go-tests.txt`). It ran from 01:58 to 02:10
local; during it two review-fix agents and one targeted `go test` of three packages were also on the machine, so it was not
idle. Its new failures:

- `cmd/audit-explorer.TestKillDuringWriteReopens` — "open …\unravis-desktop.exe: The requested operation cannot be performed on
  a file with a user-mapped section open."
- `internal/blackbox.TestClumsyStopInTheMiddleOfWritingLeavesWholeLinesAndACleanManifest` — "only 1 ticks finished collecting,
  want 3". This is the one test that failed in **all three** gate runs.
- `internal/blackbox.TestCompositionStalledSourceBounded` — "no current recording file".
- `tools/ops-spike/jobspike.TestWindowsReader` and `TestWindowsReader/scheduled-interactive` — "The process cannot access the
  file because it is being used by another process."
- the packages `internal/localci`, `internal/pipesec`, `internal/remote/sshdirect`, `internal/setup`.

## What this settles, and what it does not

- **Settled:** a step 9 failure on this machine is not evidence that a change broke anything. An untouched checkout of
  `origin/develop` produces the same kind of result — nine "new failures" — and the set moves from run to run.
- **Settled:** the packets that failed step 9 change no Go file at all
  (`git diff --name-only origin/develop...HEAD -- '*.go'` prints nothing for SWP-1126-5 and BL-806), and the blobs of the
  named failing tests are identical to `origin/develop`.
- **Settled:** `TestClumsyStopInTheMiddleOfWritingLeavesWholeLinesAndACleanManifest` passes when it is run alone — 1 of 1 and
  3 of 3 on clean develop (`clean-f870063c8-two-tests-alone.log`, `clean-f870063c8-two-tests-loaded.log`) — and fails inside a
  whole-repository run, on clean develop as much as on our branches.
- **Not settled, and not claimed:** that the gate passes. It does not, on this machine. No baseline entry was added and no
  check was weakened; `docs/desktop/baseline-go-tests.windows.txt` was not touched.

The gate's own instruction for a failure that is not the change's is to run it again twice on a clean develop and, when it
fails there too, not to "fix" it in the change (`docs/ci/THREAD-GATE.md`, flaky policy). That was done for every failure named
here.

The raw JSON of the clean run (17.5 MB) is kept outside the repository at `../clean-f870063c8-all.json`; only the comparison
output is committed.
