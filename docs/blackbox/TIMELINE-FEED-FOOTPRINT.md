# Blackbox timeline feed: footprint record

The rates, the `service-state` events and the new lanes are computed by the importer and the web page from files the recorder already wrote. They add no command to Redis, Mongo or SQL Server and no sample to the recorder. Rule: `LOAD-NOT-DURATION.md`. Measured over fakes and fixtures only; no live server was contacted.

## What was added and where it runs

| Piece | Runs in | Load on the monitored server |
|---|---|---|
| `<key>_per_sec` series (`counterRate` in `internal/importer/bbsource/redis.go`, `mongo.go`) | importer, once per import, from samples already on disk | none |
| `service-state` events (`internal/importer/bbsource/servicestate.go`) | importer, one event per change of state in the status files already on disk | none |
| New lanes, unit guard, per-state sentences (`web/src/lib/tracing/bbLanes.ts`) | browser | none |
| `blackbox-source` export allow-lists (`internal/evidence/caseexport*.go`) | case export | none |

## Enforcing tests

- A rate is written only from two samples of the same run; the first sample, a restart and a reset (counter lower than the one before) write no rate (`internal/importer/bbsource/rates_test.go`).
- The lane names the web page asks for equal the names the importer writes (`web/tests/blackbox.lanes.contract.test.cjs`, `internal/importer/bbsource/testdata/lane-names.json`, 67 pairs).
- Only the allow-listed words reach an event attribute; anything else becomes `unknown` (`servicestate_test.go`, `allowlist_test.go`).

## Numbers

Recorder cost per sample: unchanged (no recorder file was edited). Importer cost: one extra subtraction and one division per counter per sample. Wall time for a large import was **not measured**.
