# P-03 Footprint evidence: throttle markers, sample size, benchmark, the Windows machine test and the footprint document

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 3 (parallel with P-05, P-08). **Release** rc.84. **Risk** low. **Spec** REQ-008 (b, c, e), section F.

## Outcome

The footprint rule is met and written down for the new group: the `throttled` markers for `services` are tested, the size of a worst-case sample block is capped by a test, the real reader is proven on this Windows PC, the CPU of one round is measured on Windows and written beside the target of about 1 ms, and the group has its row in the footprint document.

## Write scope

- `internal/blackbox/services_footprint_test.go` (new)
- `internal/blackbox/services_bench_windows_test.go` (new, Windows only, benchmark)
- `internal/blackbox/services_windows_test.go` (new, Windows only: reads this machine through the real reader)
- `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` (new)
- `docs/blackbox/LOAD-NOT-DURATION.md` (add the `services` row to the per-group table and one line to the section list)

## Must not change

- Existing rows and limits of the table in `LOAD-NOT-DURATION.md`.
- `internal/blackbox/throttle.go` reasons: the closed set of reasons does not grow (`still-running`, `own-cpu`, `own-heap`, `own-private`, `failing` already exist; `read-cap` stays for `events` and `iisLog`).
- `budget_pergroup_test.go` (P-02 owns the row) and the listing rule of P-02 (this packet measures it, it does not change it).

## Changes

1. `TestServicesThrottleMarkers`: with the real `NewGroupCollector` and the fake reader of P-02, (a) a read still running when the next round starts writes `still-running:services`; (b) the recorder's own overspend writes `own-cpu:services`; (c) three real errors write `failing:services` and the group backs off; (d) a busy host alone (a slow `Collect` that returns) writes none and keeps the cadence. Each marker is rate limited as the existing ones.
2. `TestServicesSampleSizeCap`: a block of 16 rows with long names (64 characters), exit codes and `changedAt` marshals to at most 2,048 bytes. `TestServicesSampleSizeCapWorstNotes`: the same block with 8 `notFound` and 16 `leftOut` names of 64 characters marshals to at most 4,096 bytes.
3. `BenchmarkServicesRound` (Windows): the real reader over 10 services present on any Windows host, run with `-benchtime 200x`; it asserts no time and reports `ns/op` and allocations. A second benchmark line reports the one-off listing of installed names.
4. `TestServicesWindowsReadsThisMachine` (Windows only): adds `RpcSs` as an owner-added name, reads it through the real reader and asserts a state in 1..7 (`RpcSs` is present on every Windows version that runs this recorder: UNVERIFIED on Server Core; if absent the test picks `EventLog`). It also asserts a made-up name (`NoSuchServiceForUnravisTest`) lands in `NotFound`.
5. `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` in the pattern of `IIS-QUEUE-COUNTERS-FOOTPRINT.md`: the budget table (spec section F), "Tests that hold it" with the test names, the measured figures with the PC they came from and the date (a developer PC: written as such), "Not measured" listing the live host figure until W2.
6. The row in `LOAD-NOT-DURATION.md`: tier optional, cadence every sample, the limits of P-02 and the measured figures.

## Proof

Evals below. The CPU figure comes from `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` on Windows; paste the `services` line into the document with the PC description. The live figure on BG-SRV-UK-01 is step 4 of W2 (P-12).

## Depends on

P-02.

## Eval

1. `go test ./internal/blackbox -run '^(TestServicesThrottleMarkers|TestServicesSampleSizeCap|TestServicesSampleSizeCapWorstNotes)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all created here).
2. On Windows: `go test ./internal/blackbox -run '^TestServicesWindowsReadsThisMachine$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
3. On Windows: `go test ./internal/blackbox -run xxx -bench BenchmarkServicesRound -benchtime 200x -count=1` exits 0 and prints a line starting `BenchmarkServicesRound`.
4. On Windows: `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` exits 0 and its output contains a line with `services`.
5. `grep -c "services" docs/blackbox/LOAD-NOT-DURATION.md` is at least 2 and ``grep -cE '^\| `services` \|' docs/blackbox/LOAD-NOT-DURATION.md`` prints 1.
6. `grep -c "Measured on" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 1 and `grep -c "Not measured" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 1.
7. `go test ./internal/blackbox -run 'TestPerGroupTableCoversCatalogue|TestPerGroupFootprintBudget|TestReadCapThrottleDetail' -count=1` exits 0 (all three exist today).
8. `node tools/ci/windows-risk.mjs` exits 0.
9. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-03-footprint-evidence.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: no: footprint tests and documents only; the `services` group itself is reached by `unravis blackbox series --group services` (P-13).
- MCP: no: footprint tests and documents only; the group is reached by `blackbox_get_series` (P-05).
- Code mode: no: footprint tests and documents only; reached by `unravis.blackbox_get_series` (P-05).
