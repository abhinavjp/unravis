# BL-790 plan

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
