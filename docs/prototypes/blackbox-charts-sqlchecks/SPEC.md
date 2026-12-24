# Charts: the new SQL Server readings

Version 1. Status: approved 2026-12-24 (owner message cmsg_01VVUHoHEyyvssnDwyqE3iAcPBq7vSabmcHt7Tna9Aprtu), decisions D-1 to D-4 as drafted. Built as BL-1330; contract `docs/prototypes/contracts/blackbox-charts-sqlchecks.md`.
Prototype: `web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html`. Every number in it is made up.

## Baseline (today)

- The recorder records and reads back these figures (`internal/blackbox/sqlfigures_upkeep.go`, `sqlfigures_querystore.go`), and the CLI, MCP and Code mode return them.
- The Charts screen (`web/src/components/BlackboxCharts.svelte`) never asks for the SQL extras, so none of them are shown.
- The server already draws lines for extras (`internal/server/blackbox_sqlseries_extras.go:20`, `addSQLExtraSeries`).

## Screen

Five cards in the Charts panel, each with a plain status line first, then the detail.

| Card | Shows | Figures |
|---|---|---|
| SQL Server processor share | three lines: SQL Server, other programs, idle | `cpuSplit.*` |
| Backups | counts, then per database: full, differential, log age | `backups.*` |
| Consistency checks and damaged pages | page totals, then per database: last clean check | `checkdb.*`, `suspect.*` |
| Agent jobs | counts, then per job: failures in the last day, running time | `jobs.*` |
| Slowest query plans (Query Store) | the 4 plans with the longest runs | `queryStore.*` |

Databases are numbers, jobs are the first 8 characters of an id, queries are fingerprints. No names and no statement text.
Tables show the latest reading inside the chosen time range.

## States

Problems, all fine, not ticked (or Query Store off), no permission, no reading yet. Dark and light, 1440 and 390.
Screenshots (1440, dark): `screens/`.

## Decisions for the owner (the prototype uses the first value)

- D-1 Backups: red when a database has no full backup in 35 days; amber when its log backup is older than 24 hours.
- D-2 Consistency check: amber when never checked, or older than 14 days.
- D-3 Processor: amber when SQL Server holds 70% or more for 10 minutes.
- D-4 Query plans: amber when one query has 2 or more plans and one runs at least 4 times longer than another.

## Acceptance

Each card matches the prototype in every state, both themes, both widths, on This PC and Another server, against recorded data from a real SQL Server.
