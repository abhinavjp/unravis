# Gate failures reproduced on a clean checkout of the gate's base

The complete integration gate (`bash tools/ci/prepush.sh`) was run on `external/integration` at `de15954d8` with the session toolchain
(Go 1.27.5, Node 22.22.0, golangci-lint 2.15.0). Log: `external/evidence/integration-claim-complete-gate.log` (kept outside the
repository at `../integration-claim-complete-gate.log` and copied here). Result: **NOT ready to push**, two problems.

| Step | Result | Why it is not this branch |
| --- | --- | --- |
| 4/13 tests of the CI tools | FAILED: `node tools/ci/test-fast-gate-jobs.mjs` (exit 1), `node tools/decisions/test-decisions.mjs` (exit 7), `node tools/factory/watchdog/test-watchdog.mjs` (exit 1); 76 ok, 3 failed | The same three commands fail on a clean detached checkout of the gate's base `a0869d662` with the same toolchain: `clean-a0869-tool-fastgate.log` (exit 1), `clean-a0869-tool-decisions.log` (exit 7), `clean-a0869-tool-watchdog.log` (exit 1). They also failed three times on the earlier base `37c37ff13` (`clean-fastgate-*`, `clean-decisions-*`, `clean-watchdog-*`). |
| 9/13 tests of the affected packages | FAILED: 5 failing, 39 in baseline, 4 new — `cmd/audit-explorer.TestKillDuringWriteReopens`, `internal/pipesec`, `internal/remote/sshdirect`, `internal/setup` | This branch changes no Go file (step 5 and 6 were skipped for that reason). On the clean base `a0869d662`: `TestKillDuringWriteReopens` fails twice (`clean-a0869-killduringwrite-1.log`, `-2.log`, both "The requested operation cannot be performed on a file with a user-mapped section open"); the three packages **pass** on the first run (`clean-a0869-pkgs-1.log`) and fail on the second only because Windows refused to start the test binaries ("fork/exec ... Access is denied", `clean-a0869-pkgs-2.log`). |

Steps 1, 2, 3, 7, 8, 11, 13, 14, 15 and 16 were ok; steps 5, 6, 10 and 12 were skipped because no Go file, `go.mod`/`go.sum` or web
file changed.

The gate's own instruction for an unrelated failure is to run it twice on a clean develop and, when it fails there too, not to "fix" it
in the change (docs/ci/THREAD-GATE.md, flaky policy). That was done. No baseline entry was added and no check was weakened; the
repository's `docs/desktop/baseline-go-tests.windows.txt` was not touched.

The notice "baseline entry now passes, trim it from docs/desktop/baseline-go-tests.windows.txt:
api-audit-explorer/internal/blackbox.TestCompositionFootprintGate" is a repository-maintenance hint for the owners, not something this
workstream may act on.

Toolchain of the reproduction: `clean-a0869-go-version.txt` (`go version go1.27.5 windows/amd64`), Node v22.22.0 (printed in the three
tool logs), Windows 10.0.26300.
