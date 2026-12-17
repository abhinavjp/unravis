# The gate runs on the integrated tree

Four complete runs of `bash tools/ci/prepush.sh` were made on `external/integration`, each in a detached LF worktree at the committed
HEAD (`git -c core.autocrlf=false worktree add`; no git configuration was stored). Go 1.27.5 and golangci-lint 2.15.0 throughout; the Node
version is named per run.

| Tree | Node | Result | Committed log |
| --- | --- | --- | --- |
| `d44fba779` | v22.22.0 | step 9 **ok**; step 11 **FAILED** (three `gosec` G304 findings in `internal/blackbox/update_result.go` and its test); step 12 skipped (`web/node_modules` missing — the dependency link in that worktree pointed at a relative path that did not resolve) | `gate-integration-d44fba779.log` (the whole log, 12 kB) |
| `d9191c18a` | v22.22.0 | steps 1–11 and 13–16 ok; step 12 **FAILED** (six web tests, `GMT` against `GMT+0`) | `gate-integration-d9191c18a-node2222-steps.log` |
| `d9191c18a` | v22.23.5 (the version CI pins) | steps 1–8 and 11–16 ok; step 10 skipped; step 9 **FAILED** (3 failing, 39 in baseline, 2 new: `internal/pipesec`, `internal/remote/sshdirect`) | `gate-integration-d9191c18a-steps.log` |
| `0564bf77a` (the tree this pull request is on) | v22.23.5 | the same shape as the run above: steps 1–8 and 11–16 ok, step 10 skipped, step 9 **FAILED** with the same two packages (`2 failing, 39 in baseline, 2 new`) | `gate-integration-0564bf77a-steps.log` |

- The step 11 findings were fixed on `external/bl-710` (`f0571a15c`) and integrated; the two lines now carry `// #nosec G304 -- <reason>`,
  and `go test ./internal/blackbox/ -count=1` is `ok` after the change.
- The step 12 failure follows the Node build, not the tree: `gate-step12-node-version.md`.
- The step 9 failure is in two packages this workstream does not touch, and it is Windows refusing to start their test binaries:
  `gate-step9-process-start.md`. An earlier whole-repository run on an untouched checkout of develop is in
  `gate-step9-reproduced-on-clean-develop.md`.
- `0564bf77a` merges `origin/develop` `683a5e397`, whose BL-1190 repeats the status probe before rolling an update back. It conflicted
  with BL-710 in `internal/blackbox/service_update.go`; both are kept — the probe waits, and a rollback after the swap still writes
  `rolled-back`. `internal/blackbox` (116.440 s) and `cmd/unravis-blackbox` (52.217 s) are ok on the merged tree, and the committed blob
  of the resolved file is gofmt-clean.

The two long logs (about 1.1 MB each, almost all of it the web suite's own output) are kept outside the repository. The committed files
hold every step line, every `::notice::`, every `FAIL` and `WARN`, and for the second run every failing test name.

No baseline entry was added, no check was weakened and no test was changed to make any of these runs look better.
