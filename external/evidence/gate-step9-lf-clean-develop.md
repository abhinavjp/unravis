# Step 9 on a clean LF checkout: what fails there and what passes

The integration gate's step 9 reported four "new failures" (`gate-failures-clean-develop.md`). They were re-run on a clean detached
checkout of `origin/develop` at `f870063c8` in an **LF** worktree (`git -c core.autocrlf=false worktree add --detach`; no git
configuration was changed or stored), so that neither this branch nor the checkout's line endings can be the cause.

| Command (clean develop `f870063c8`, LF) | Result | Log |
| --- | --- | --- |
| `go test -count=1 ./cmd/audit-explorer -run TestKillDuringWriteReopens` | **FAIL** — `open …\unravis-desktop.exe: The requested operation cannot be performed on a file with a user-mapped section open.` | `lf-clean-f870063c8-killduringwrite.log` |
| `go test -count=1 ./internal/pipesec ./internal/remote/sshdirect ./internal/setup` | **ok** — 3.380 s, 21.378 s, 614.783 s | `lf-clean-f870063c8-pkgs.log` |

What this settles:

- `TestKillDuringWriteReopens` fails on clean develop with CRLF endings **and** with LF endings, with the same Windows file-mapping
  message. It is not a line-ending artefact and not a defect of this workstream's branches; it is not in
  `docs/desktop/baseline-go-tests.windows.txt`. No baseline entry was added and no check was weakened.
- `internal/pipesec`, `internal/remote/sshdirect` and `internal/setup` **pass** on clean develop when they are run on their own. In
  the gate run they failed with `fork/exec … Access is denied`, which is Windows refusing to start a test binary, not a test
  assertion. That is an environment refusal that comes and goes with load: the same three packages passed on the first clean run and
  failed on the second (`clean-a0869-pkgs-1.log`, `clean-a0869-pkgs-2.log`).

The gate's own instruction for a failure that is not the change's is to run it twice on a clean develop and, when it fails there too,
not to "fix" it in the change (`docs/ci/THREAD-GATE.md`). That was done for every one of these.

Toolchain: Go 1.27.5 windows/amd64, Node v22.22.0, Windows 10.0.26300, Git Bash.
