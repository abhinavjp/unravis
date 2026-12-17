# SWP-1129-1 logs catalogue walk off the tick goroutine

## Goal and current behavior
The bounded, batched logs catalogue scan already exists on develop (`internal/blackbox/logs.go`: open each folder, `ReadDir(logReadBatch)` against one shared budget of `logMaxVisited` = 5,000 entries, newest `MaxLogEntries` = 200 kept, depth `logMaxDepth`, `MergeLogRoots` for the IIS folders the sources manifest finds). What is left of the backlog item is its last clause: `CatalogueLogsStatus` is still called inline from `Recorder.Tick` (`internal/blackbox/recorder.go`, the `logsEvery` block), so a slow share or a huge folder can still delay a recording tick — exactly what the keeper comment in `internal/blackbox/sources_keeper.go:9-12` promises cannot happen. Move the walk to its own goroutine; the tick only starts it and reads the last completed result. The item stays NOT ticked: no live server verification is possible here.

## Acceptance and failure states
- The tick never waits for a walk: it starts one (when due and none is in flight) and reads the last completed result. An automated test must fail without the change.
- At most one walk in flight; a walk still running when the next `logsEvery` fires is skipped, never queued.
- No goroutine leak and no deadlock: a recorder stop/cancel ends the walk at its next batch or folder boundary and never waits for a hung system call.
- A panic inside the walk must not take the recorder down and must not publish a part-read result; the previous result stays.
- The result the tick reads is one consistent snapshot; `go test -race` must pass.
- The scan itself is not changed: same budget, same newest-200 trimming, same depth and visit caps, same `MergeLogRoots`, same link handling (SWP-1123-2 owns `IsLinkAt` use in `logs.go`).
- No new dependency, no new exported API, no change to any HTTP route, CLI verb, MCP tool, Code-mode binding, screen or state schema.
- Behaviour change that follows from the item and is stated, not hidden: a sample carries the catalogue of the last COMPLETED walk, so the first sample of a run carries no logs (the walk started on that tick lands on a later one).

## Reuse map
- `internal/blackbox/logs.go`: `CatalogueLogsStatus`, `logReadDir` (the batched read seam tests already wrap), `LogScanStatus`. Only a stop channel is added; `CatalogueLogsStatus` keeps its exact behaviour with a nil stop.
- `internal/blackbox/diskshare.go` (`shareWatch`): the pattern to copy — poll only starts work on a goroutine and returns, one outstanding read per item, the result is published under a mutex, a panic in the read becomes a soft answer.
- `internal/blackbox/sources_keeper.go`: the keeper goroutine whose comment is the promise this item keeps; `LogRoots()` is called from the walk goroutine, never from the tick.
- `internal/blackbox/recorder.go`: `Tick` (the `logsEvery` block), `stop` (closes the walk), `NewRecorder` (builds it).
- `internal/blackbox/dumps.go`: W12-06 bounded batched read, read for shape only; not changed.

## Plan
1. Commit this plan before any product code.
2. Red tests first, using only symbols that exist today (`logReadDir`, `Recorder.Tick`): the tick must return while the walk is blocked, and a panic in the walk must not take the recorder down. Keep the real red output in `.forge/swp-1129-1/red-*.log`.
3. Implement `internal/blackbox/logs_walk.go` (the goroutine, one in flight, snapshot under a mutex, stop channel, panic containment), add the stop channel to `logs.go` without touching the bounds or the link handling, and wire it into `Recorder`.
4. Adapt the two existing recorder tests that asserted the old synchronous contract (`TestRecorderLogsCatalogueOnFirstAndEveryFiveMinutes`, `TestRecorderLogsCatalogueIncludesExtraRoots`) to the completed-walk contract without weakening what they check; add the skip-not-queued, panic-keeps-last-result, stop-ends-the-walk and race tests.
5. Measure allocations for one walk on this PC (a folder of at least 50,000 names, temporary test, then removed) and add one honest line to `docs/blackbox/SWP-1129-1-footprint.md`. No server claim.
6. Verify from this worktree and keep the real output: `CGO_ENABLED=1 go test -count=1 ./internal/blackbox`, `CGO_ENABLED=1 go test -race -count=1 ./internal/blackbox`, `go vet ./internal/blackbox`, `gofmt -l` on every touched file.

## Hard limits
No push, PR, merge, tag or force-push; no git config or GitHub settings change; no live server or database write; no real service install. Do not touch `docs/BACKLOG.md`, `external/PROGRESS.md`, `.forge/swp-1129-1/state.json`, factory usage/report files, `tools/release`, `internal/cicli`, `internal/localci`, generated folders or any baseline/known-failure file. Another executor owns junction handling in `logs.go` (SWP-1123-2): link detection is not changed here.

## Tests and evidence plan
Red (must fail on the current code, kept in `.forge/swp-1129-1/red-*.log`):
- `TestTickDoesNotWaitForTheLogsWalk`: the walk blocks in the `logReadDir` seam; the tick must return, the recorder must keep recording, and no sample may carry logs while the walk is blocked.
- `TestLogsWalkPanicDoesNotStopTheRecorder`: a second walk panics in the seam; the recorder must survive and keep the previous result.

Green (with the implementation): a walk in flight is skipped and not queued at the next `logsEvery`; a stop ends the walk and does not deadlock; the tick reads a consistent snapshot under `-race`.

Exact Git Bash commands from this worktree (nachi):
```bash
export PATH="$(cd ../toolchains && pwd):$(cd ../toolchains && pwd)/go/bin:$(cd ../toolchains && pwd)/mingw64/bin:$PATH"
CGO_ENABLED=1 go test -count=1 ./internal/blackbox
CGO_ENABLED=1 go test -race -count=1 ./internal/blackbox
go vet ./internal/blackbox
```

## Evidence (filled in as the work lands)
- Red output: `.forge/swp-1129-1/red-tick-waits.log`, `.forge/swp-1129-1/red-walk-panic.log`.
- Green output and the footprint measurement: `.forge/swp-1129-1/green-tests.log`, `.forge/swp-1129-1/green-race.log`, `.forge/swp-1129-1/green-vet.log`, `.forge/swp-1129-1/footprint.log`.
- Not proven: no server, no network share, no live recorder; a hung system call inside a walk cannot be cancelled (same limit the share reads document).
- Review fix round (2026-12-17): `.forge/swp-1129-1/review-adversarial.md` (each finding and its state), `red-m1-deterministic.log` and `green-m1-deterministic.log` (M1 order test, red with the order swapped by hand, green as committed, 50 runs each). The green, race and vet logs above were rewritten by this round's runs on Linux (Go as installed in the session), with `GOOS=windows` build and vet as cross-checks; nothing was run on Windows in this round.

## Review fix round (2026-12-17)

### Can a Recorder be started again after stop()?
No, so `logsWalk.close` being permanent is safe. Checked:
- Production has one caller of `NewRecorder` that runs it: `internal/blackbox/host.go` (`runHost`) builds a Recorder, calls `rec.Run(ctx)` once and returns. A service restart goes through `runHost` again and builds a new Recorder (and a new store, collector and keeper).
- `tools/uiaudit/litefixture/main.go` builds a Recorder with `Record.LogsCatalogue = false` and only calls `Tick`; it never calls `Run` or `stop`.
- No test calls `Run` twice on one Recorder (`grep` for `.Run(ctx)` and `.stop(` in `internal/blackbox/*_test.go`: each call is on a fresh rig).
- `Recorder.stop` also closes the Store (`Store.Close`) and the Collector; a second `Run` would write to a closed store, so reuse was never supported, before or after this item. `Recorder.Run`'s comment now says a Recorder runs once.

### ExtraLogRoots on the walk goroutine
`SourcesKeeper.LogRoots` reads `Doc()` under the keeper's `RWMutex`; `Refresh` builds a whole new `SourcesDoc` and swaps it in under the lock and never writes a published one (`WriteSourcesFile` and the `/sources` handler only read it); `LogRoots` and `MergeLogRoots` build new slices. `r.o.Config` is not written after `NewRecorder`. So it is safe; `TestKeeperLogRootsIsSafeFromTheWalkGoroutine` holds it under `-race` (and fails under `-race` if the `RLock` in `Doc` is removed). The option's comment now says it must be safe for concurrent use.

