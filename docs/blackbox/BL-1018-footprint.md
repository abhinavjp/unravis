# BL-1018 footprint: how many programs to record (setting `record.processScope`)

Owner rule: footprint negligible, measured before and after, enforced by a test. Measured 9 Dec 2026 on a Windows PC with 32 logical cores and 678 programs (677 without PID 0), one reading every 15 s (5,760 readings a day), by `go test ./internal/blackbox -run TestProcCapReport` with `UNRAVIS_PROCCAP=1`.

| Case | Rows in a reading | Line bytes | MB a day | ns for rank and rows | ns with encode | allocs | B alloc |
|---|---|---|---|---|---|---|---|
| top 10 by CPU and 5 by memory (today, the default `top`) | 14 | 2,371 | 13.7 | 25,600 | 37,775 | 62 | 5,291 |
| top 20 and 10 | 27 | 4,430 | 25.5 | 30,380 | 52,001 | 114 | 9,209 |
| top 30 and 15 | 40 | 6,483 | 37.3 | 36,376 | 67,895 | 166 | 12,642 |
| `all`, capped at 600 rows (78 counted in `more`) | 600 | 85,360 | 491.7 | 165,950 | 562,137 | 2,404 | 179,775 |
| every program, no cap (not shipped) | 678 | 96,196 | 554.1 | n/a | n/a | n/a | n/a |

What it means:
- Disk is the cost, not the processor: the `all` setting adds about 0.5 ms of work every 15 s (about 0.003 % of one core) and about 180 KB of short-lived memory per reading; heap after 300 readings is flat in every case (the test prints the growth).
- Disk: about 12 MB a day (`top`) against about 490 MB a day (`all`). With the default 2 GB history limit, `all` keeps about 4 days instead of 7 (housekeeping removes the oldest recording files first).
- The cap is 600 rows a reading, so one reading cannot exceed about 85 KB; programs beyond the cap are counted in `more`, never silently dropped.
- Off by default (`top`). Old configuration files without the key behave as `top`; a recorder that is too old to know the key refuses `all` with one plain sentence on every door (CLI, MCP, Code Mode, server).

Enforced by: `internal/blackbox/processscope_test.go` (caps, defaults, old files), `internal/server/blackbox_record_scope_test.go` (plan, save, read back, switching back, refusals), `internal/mcp/blackbox_record_scope_test.go` (the cost words are the same on every door), `cmd/unravis-blackbox/processscope_test.go` (the recorder's own `config set`). The measurement test `TestProcCapReport` is opt-in (`UNRAVIS_PROCCAP=1`) so CI stays quiet.


## Levels (measured 9 Dec 2026, 608 programs, one reading every 15 s)

| Level | Busiest by processor | Largest by memory | MB a day | History at the 2 GB limit |
|---|---|---|---|---|
| `top5` | 5 | 3 | 7 | 7 days |
| `top10` (default) | 10 | 5 | 14 | 7 days |
| `top20` | 20 | 10 | 26 | 7 days |
| `top50` | 50 | 25 | 61 | 7 days |
| `top100` | 100 | 50 | 117 | 7 days |
| `all` (safety limit 600 rows) | every running program | | 490 | about 4 days |

The measurement test `TestProcCapReport` (opt-in, `UNRAVIS_PROCCAP=1`) prints every level. The safety limit of 600 is a fixed cap, not decided at run time: the list of running programs is read at every reading, so `all` means every program running at that moment, up to 600; any beyond are counted in `more`.
