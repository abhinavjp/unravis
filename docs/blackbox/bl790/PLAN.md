# BL-790 plan

> Update 2026-11-29: `bb:health` is OFF in this build (a compile-time constant, no config switch) after the live measurement. On a production host (SQL Server 2022, 24 CPUs) with the ring buffer at its 4 MB cap (8,388,028 bytes of UTF-16 text, about 4 million characters) the statement was heavy work for the SQL engine on every run (an XML cast of that buffer plus an XQuery over every event; it ran for more than 30 s in the live check before it was cancelled). The reason it is off is that server CPU and memory cost, NOT that it was slow: slowness alone is never a reason to cancel or drop a read (`docs/blackbox/LOAD-NOT-DURATION.md`). Deadlocks come from `bb:perfctr` (counter `Number of Deadlocks/sec`, key `lk.deadlocks`) and long waits from the requests and waiting data (`max_wait_ms`, `wt_max_ms`). The XQuery ring-buffer read is not to be used. The statement, sampler registration and profile entry are off (`healthEnabled = false` in `internal/bbsql/extras_health.go`); decoders and the read side stay for old dumps. A later cheaper read is BL-810 (`event_file` target, hard cap, measured cost, owner go). `internal/bbsql/cost_budget_test.go` now fails for any allowlisted statement without a stated server-load note and a row cap (a load gate, not a time gate).

One builder (Sonnet, medium effort), one branch `claude/bb-health`, one PR, one fresh Sonnet review.

1. `internal/bbsql/extras_health.go`: statement, payload type, sampler, registration, caps, header with doc links (copy the shape of `extras_trans.go` and `extras_waiting.go`).
2. `internal/bbsql/allowlist.go`: add the two DMVs to the source allowlist if needed; add lint tests (pass case, banned-word case).
3. `internal/bbsql/extras.go` registry: add `health` to the Everything tier list and to the `sql.extras` accepted names (`cmd/unravis-blackbox/config.go`).
4. `internal/bbsql/extras_health_test.go`: decode, cursor and 1 hour first-read rule, de-duplication, cap and truncation, permission error switches it off.
5. Read-back: `internal/blackbox/sqlsamples.go` and `bbsql/readback.go` decode `health` lines to `SQLHealthEvent`; add to the keeper list only if the keeper serves the other extras (check; do not widen what is served).
6. `blackbox-source` reader: map deadlock and long-wait events to timeline events (names and event kinds as the existing SQL log events). Unit test with a recorded line.
7. `docs/blackbox/COVERAGE-MATRIX.md` and `docs/BACKLOG.md`: update the rows for deadlock history and BL-790 text to "built, NOT verified live", do not tick.
8. Run: `go build ./...`, `go vet ./internal/bbsql/ ./internal/blackbox/`, `go test ./internal/bbsql/ ./internal/blackbox/ ./cmd/unravis-blackbox/`, then `tools/ci/prepush.sh`.

Out of scope: UI, any setting change on a server, `.xel` parsing, non-yielding events, blocked-process report.
Order note: the live proof depends on BL-791 (sampler installed and granted on a host).
