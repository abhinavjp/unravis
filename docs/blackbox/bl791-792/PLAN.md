# BL-791 / BL-792 plan

Runs longer than BL-790 on purpose: twelve packets. One builder (Sonnet, medium) per packet, one branch and one PR each, one fresh Sonnet review each. Value order is P3 first (waiting, locks), P8 last.

Graph: P0, P0b, P1 and P2 start together (independent). P3 to P8 each need P2. P9 needs P2 (fixtures may use P3 to P8). P10 needs P0 and P1. HELD-LIVE for BL-791 needs P0, P1 and the Servers thread; for BL-792 it also needs P0b, P3 to P9. P0b needs nothing, reviewed as a security change. Packets P3 to P8 may run in parallel but all edit `sqlsamples.go`, so merge them one by one.

| Pkt | Task | Files | Tests |
|---|---|---|---|
| P0 | Salt verbs `blackbox.sqlstatus` (read), `blackbox.installsql`, `blackbox.enablesql` (write); first check `sql-status --json` in the parser | `tools/remote/RemoteSalt.Lib.ps1:798-853`, `Invoke-RemoteSalt.ps1`, `Test-RemoteSalt.ps1`, `docs/ops/REMOTE-SALT.md`, `cmd/unravis-blackbox/main.go` | read allowed in readonly; writes refused in readonly; exact command text; extra args refused; hash expiry and reuse; `sql-status --json` |
| P0b | `config set sql.profile standard\|everything\|deep` (new ChangeOp, same check and rollback) and Salt write verb `blackbox.sqlprofile`; find out if the service needs a restart | `internal/blackbox/configchange.go:36-145`, `cmd/unravis-blackbox/configchange.go:64`, `RemoteSalt.Lib.ps1` | valid and invalid values; rollback on an unhealthy recorder; Salt refuses any other word; request, hash and approve flow |
| P1 | Both grant texts (2022+, 2019-) in install-sql and sql-status | `cmd/unravis-blackbox/grant.go`, `main.go:640-655, 694` | both labels present; `--json` carries both; no SQL is run |
| P2 | Decoder scaffold: registry test (every extra kind has a `SampleKinds` entry and decoder case); caps from exported writer constants; shared single-row and array helpers | `internal/bbsql/readback.go`, `internal/blackbox/sqlsamples.go` | registry test; cap equals writer constant; unknown field, trailing value, over cap all corrupt |
| P3 | `waiting`, `locks` decoders and lanes; export the lock, latch, clerk and qhash validators from `bbsql` | `sqlsamples.go`, `blackbox_sqlseries.go`, `internal/bbsql/readback.go` | good line; each rejection rule; bad enum string; lane from a recorded line |
| P4 | `trans`, `qhash` decoders and lanes (numbers only) | same | same; qhash sort order kept |
| P5 | `pendingio`, `latches`, `grants`, `workers` | same | same |
| P6 | `mem`, `memclerks` | same | same |
| P7 | `conns`, `perfctr`, `agdetail`, `rg` | same | same; perfctr 1024 cap |
| P8 | `facts`, `factsdb`, `factscfg`: decode only, no lane; version regex and 0/1 flag checks | `sqlsamples.go` | good line; bad version; flag over 1 |
| P9 | Per-kind verify in the reader, app-side: expected kinds vs files seen (lines, last time, corrupt, truncated, silent) | `internal/blackbox/sqlsamples.go` | fixtures: all present; one silent; one corrupt; profile standard vs everything |
| P10 | Docs: COVERAGE-MATRIX rows and BACKLOG text to "built, NOT verified live"; runbook for the HELD order | `docs/blackbox/COVERAGE-MATRIX.md`, `docs/BACKLOG.md`, `docs/ops/REMOTE-SALT.md` | none (docs) |

Checks for every Go packet: `go build ./...`, `go vet ./internal/bbsql/ ./internal/blackbox/ ./internal/server/`, `go test ./internal/bbsql/ ./internal/blackbox/ ./internal/server/ ./cmd/unravis-blackbox/`, then `tools/ci/prepush.sh`. For P0 also `tools/remote/Test-RemoteSalt.ps1`.

HELD-LIVE (not built, not run until the Servers thread lands): the UK-01 sequence in SPEC "Done means". No packet touches UK-01.

Out of scope: UI, any new collector or agent, `qtext` / `bb-sqlq` serving (open question 1), name mapping beyond ids (open question 2), `.xel` parsing.
