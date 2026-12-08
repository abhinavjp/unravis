# P-03 Footprint evidence: throttle markers, sample size, benchmark and the footprint document

**Wave** W0 step 3 (parallel with P-05, P-06). **Release** rc.84. **Risk** low. **Spec** REQ-008 (b, c, e), section F.

## Outcome

The footprint rule is met and written down for the new group: the `throttled` markers for `services` are tested, the size of a worst-case sample block is capped by a test, the CPU of one round is measured on Windows and written beside the target of about 1 ms, and the group has its row in the footprint document.

## Write scope

- `internal/blackbox/services_footprint_test.go` (new)
- `internal/blackbox/services_bench_windows_test.go` (new, Windows only, benchmark)
- `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` (new)
- `docs/blackbox/LOAD-NOT-DURATION.md` (add the `services` row to the per-group table and one line to the section list)

## Must not change

- Existing rows and limits of the table in `LOAD-NOT-DURATION.md`.
- `internal/blackbox/throttle.go` reasons: the closed set of reasons does not grow (`still-running`, `own-cpu`, `own-heap`, `own-private`, `failing` already exist; `read-cap` stays for `events` and `iisLog`).
- `budget_pergroup_test.go` (P-02 owns the row).

## Changes

1. `TestServicesThrottleMarkers`: with the real `NewGroupCollector` and the fake reader of P-02, (a) a read still running when the next round starts writes `still-running:services`; (b) the recorder's own overspend writes `own-cpu:services`; (c) three real errors write `failing:services` and the group backs off; (d) a busy host alone (a slow `Collect` that returns) writes none and keeps the cadence. Each marker is rate limited as the existing ones.
2. `TestServicesSampleSizeCap`: a block of 16 rows with long names (64 characters), exit codes and `changedAt` marshals to at most 2,048 bytes.
3. `BenchmarkServicesRound` (Windows): the real reader over 10 services present on any Windows host, run with `-benchtime 200x`; it asserts no time and reports `ns/op` and allocations.
4. `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` in the pattern of `IIS-QUEUE-COUNTERS-FOOTPRINT.md`: the budget table (REQ section F), "Tests that hold it" with the test names, the measured figures with the PC they came from and the date (a developer PC: written as such), "Not measured" listing the live host figure until W2.
5. The row in `LOAD-NOT-DURATION.md`: tier optional, cadence every sample, the limits of P-02 and the measured figures.

## Proof

Evals below. The CPU figure comes from `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` on Windows; paste the `services` line into the document with the PC description. The live figure on BG-SRV-UK-01 is step 4 of W2 (P-12).

## Depends on

P-02.

## Eval

1. `go test ./internal/blackbox -run 'TestServicesThrottleMarkers|TestServicesSampleSizeCap' -count=1` exits 0.
2. On Windows: `go test ./internal/blackbox -run xxx -bench BenchmarkServicesRound -benchtime 200x -count=1` exits 0 and prints a line starting `BenchmarkServicesRound`.
3. On Windows: `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v` exits 0 and its output contains a line with `services`.
4. `grep -c "services" docs/blackbox/LOAD-NOT-DURATION.md` is at least 2 and `grep -E "^\| \`services\` \|" docs/blackbox/LOAD-NOT-DURATION.md` prints one row.
5. `grep -c "Measured on" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 1 and `grep -c "Not measured" docs/blackbox/SERVICE-STATE-FOOTPRINT.md` is at least 1.
6. `go test ./internal/blackbox -run 'TestPerGroupTableCoversCatalogue|TestPerGroupFootprintBudget|TestReadCapThrottleDetail' -count=1` exits 0.
7. `node tools/ci/windows-risk.mjs` exits 0.

## Parity

- CLI: no: footprint tests and documents only; the `services` group itself is reached by `unravis blackbox series --group services` (P-05).
- MCP: no: footprint tests and documents only; the group is reached by `blackbox_get_series` (P-05).
- Code mode: no: footprint tests and documents only; reached by `unravis.blackbox_get_series` (P-05).
