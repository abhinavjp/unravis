# BL-1005 Blackbox coverage screen (R7 and R5): context

Groomed 2026-12-08, branch `claude/rc-agent-grooming`, develop at e17e9178. Read-only groom: nothing was built, run or compiled.

## Goal

**Problem.** An investigator (and the AI agent) cannot see, in one place, what a Blackbox has recorded for each host and data type, from when, how fresh it is, how far back it keeps data and whether SQL is allowed to be read. The numbers exist behind `blackbox_get_coverage`, but (1) there is no screen, (2) the `events` row shows stale while the host is fresh (live finding), (3) IIS log, queue and service state have no row (they fold into `host_metrics`, or do not exist yet), and (4) the web app has no route to read coverage from, so a screen cannot be honest today.

**Outcome.** One table per host: a row per data type (host metrics, processes, Windows events, SQL, IIS request log, request queue, service state) with first and last record (UTC), lag, gaps, a plain status word and one sentence of why. Above or beside it, one line for retention (how far back the Blackbox keeps data, and why it is not longer) and one line for the SQL rights verdict. The screen opens from the Blackbox status pop-up and from the charts page. The same fields come back from the CLI, MCP, Code mode and the `ops` reader, from one shared piece of code.

**Done when** (all on the real data path):
1. `unravis blackbox coverage --host <name> -o json`, MCP `blackbox_get_coverage` and Code mode `unravis.blackbox_get_coverage` return, for the same Blackbox, the same rows, the same status words and the same stale flags as the screen. Proven by a Go test that runs one fixture through the shared code and each door.
2. A host that is recording (heartbeat fresh) never shows `events` as stale only because nothing happened. A stopped recorder shows every row as stopped within 5 minutes (R7 done-when).
3. IIS log, queue and (once BL-1008 lands) service state have their own rows. A type that was never recorded reads "Not recorded", never as zero or as "no problem" (R7 Why).
4. The SQL row shows the existing fixed verdict (ready, too-many-rights, needs-grant, denied, not-installed, not-recording, not-reported) with its sentence, and the retention line shows `earliest` and `limitedBy` (age, size, recording-started, unknown).
5. Live: I read This PC's recorder and the saved Blackbox `web` (read only). Your steps, only where needed: (1) for BG-SRV-UK-01, ask the person who runs the Salt master to allow the read on UK-01 again; (2) only if you want the "stopped recorder" proof, type "stop the recorder on <test server>" in chat. That stops recording on that test recorder (never a Live one) until it is started again.

**Not in scope.** A new collector or agent. Any per-type "first ever record" that needs the recorder to store more (see D-3). Pulling coverage of remote hosts into the central dashboard (BL-1010). Setting retention from the screen (BL-994 stays CLI/Salt only). Granting SQL rights from the screen (the grant script is printed on the host only). Alerts or notifications on stale.

## Evidence (verified by reading the repo)

| Fact | Locator |
|---|---|
| Item text, parity and "fix first" | `docs/BACKLOG.md:1256` |
| Requirement R7 (coverage and health; done when stopping one Blackbox shows stale within 5 minutes), R5 (SQL verdict in coverage), R8 (coverage shows earliest time) | `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt:213-242` |
| Live finding: events lag 600 s, stale yes, host fresh; fix "judge events and SQL staleness by the host heartbeat" | `docs/blackbox/LIVE-CHECK-2026-12-06.md:13` and `:24` |
| Stale rule in the MCP door: type stale when newest record is more than 5 min old or none | `internal/mcp/blackbox_coverage.go:85` (`bbCoverageType`), constant `bbStaleAfter = 5 * time.Minute` at `internal/mcp/blackbox_host.go:20`, tail window 10 min at `:21` |
| Same rule, separate copy, in the file reader | `internal/clicore/cmdtree/ops_coverage.go:182` (type) and `:186` (host) |
| Group to type map has only 4 types; every other group (iisLog, http, iis, tcp, sqlLog, redis, mongo, ...) falls into `host_metrics` | `internal/mcp/blackbox_coverage.go:24-34` |
| The ops reader lists only host_metrics, processes, events, sql | `internal/clicore/cmdtree/ops_coverage.go:55`; group presence table `internal/clioffline/blackbox_window.go:82-111` (no service group yet) |
| Events are sparse: the events group is omitted when nothing happened ("omitted, never 0") | `internal/blackbox/events.go:~270` (`return nil, nil // no events and no quality signal`) and `sample.go:58` |
| SQL rights verdict and retention already exist in the MCP door (additive, optional objects `sql`, `retention`) | `internal/mcp/blackbox_coverage.go:292` (note), `:379` (`bbCoverageSQL`), `:445` (`bbCoverageRetention`); tests `internal/mcp/blackbox_coverage_sql_test.go:34`, `blackbox_coverage_retention_test.go:21` |
| `too-many-rights` SAYS the recorder stopped SQL; `login-failed` and `permission` are codes under verdict `needs-grant`, not verdicts of their own | `internal/mcp/blackbox_coverage.go:~330-345` (`bbSQLSay`, switch in `bbCoverageSQL`) |
| Remote recorders cannot say why SQL stopped (rule C11, status page keeps four SQL fields): verdict is `not-reported` or `not-recording` | `docs/blackbox/LIVE-CHECK-2026-12-06.md:25` |
| First and last for a type are in the 24 h read only; `retainedFrom` is the true earliest | `internal/mcp/blackbox_coverage.go:112` (note text), `:148-` (`bbCoverageDetail`) |
| CLI door: `unravis blackbox coverage [--id ID \| --host NAME]` runs the MCP tool code | `internal/clicore/cmdtree/blackbox_reads.go:83` (`blackboxCoverageSpec`), table printer `:546`; `internal/clisrv/handler_test.go:110` |
| Reader door: `unravis ops coverage` and MCP `ops_coverage` | `internal/clicore/cmdtree/ops_coverage.go:68`, `internal/mcp/ops.go:685` |
| Capability and entry rows | `internal/clicap/matrix.go:121`, `docs/ui/entrypoints.json:240,255,286,330,345` |
| The in-package tests of `internal/mcp` (`package mcp`: `bridge_test.go`, `inject_test.go`, `output_audit_test.go`, `result_test.go`, `sdk_lifecycle_test.go`) import `internal/server`; non-test mcp code does not. A server import of `internal/mcp` would therefore be an import cycle when `internal/mcp` is tested. The web app only calls server routes. `internal/blackbox/statuscards` is a neutral package used by mcp only and not by the server | `grep -ln 'internal/server"' internal/mcp/*.go`; `grep -rn 'internal/mcp"' internal/server/*.go` prints nothing |
| The server already reads recordings and builds series (24 h and 10 min reads possible in-process) | `internal/server/blackbox_series.go:408` (`bbSeries`), route table `internal/server/blackbox.go:244` |
| No coverage route exists for the Blackbox (the only `coverage` routes are audit-source coverage) | grep `coverage` in `internal/server/blackbox*.go`: none; `docs/ui/entrypoints.json:84` is the audit one |
| Existing CoverageDrawer is the AUDIT SOURCE coverage (`GET /api/sources/{id}/coverage`), a different feature. Reusable as prior art: the `Drawer` shell, the "starts only from its own button" pattern, the focus-return rule. Not reusable: its data or its table | `web/src/components/CoverageDrawer.svelte:1-19` |
| Status pop-up is `BlackboxStatusDialog.svelte`; charts open from `BlackboxPanel.svelte` (`chartsFor`) and the pop-up "Open charts" doorway (contract) | `web/src/components/BlackboxStatusDialog.svelte`, `BlackboxPanel.svelte:809`, `docs/prototypes/contracts/blackbox-status-charts.md` |
| "Recording health" rows already exist in the charts "What happened" view (prior art for wording) | `web/src/components/BlackboxCharts.svelte:294,776`, `web/src/lib/blackboxHappened.ts:362` |
| Contract rule: add a `## Contract N` section when output changes in a way a caller could trip over; test checks names only; current `ContractVersion = 9` | `docs/mcp/CHANGELOG.md:5-9`, `internal/mcp/contract.go:12`, `internal/mcp/contract_test.go:59` |
| Golden files that change with the output: `internal/mcp/testdata/outputschema/blackbox_get_coverage.json`, `ops_coverage.json`, `internal/clicore/schemas/blackbox.coverage.json`, `ops.coverage.json`, `internal/codemode/bindings/testdata/unravis.d.ts` (rewrite with `go test ./internal/codemode/bindings -update`) | file listing |
| Footprint: coverage adds no collector. It reads two windows on demand (24 h and 10 min), counted by the existing Blackbox read rate counter | `internal/mcp/blackbox_coverage.go:148-156` |

## Corrections to the item text

1. "New types ... retention, SQL verdict": retention and the SQL verdict ALREADY exist in the shared MCP code, CLI and Code mode (built under BL-992/BL-994). Only the screen and the ops reader lack them. The new TYPES are IIS log, queue and service state.
2. "SQL rights verdict (too many rights, login failed, permission)": in code these are verdict `too-many-rights` and verdict `needs-grant` with `code` `login-failed` or `permission`. The screen shows the verdict sentence and the code word.
3. "Judge staleness by the host heartbeat": right for events and dumps. Applied to every type it would hide a live recorder with a dead data type (the case R7 exists for). See D-1.
4. The `ops coverage` door has the SAME too-eager rule in its own copy of the code; the fix must reach both.

## Unavailable

- `RC-AGENT-STATUS-2026-12-08.md` (not on this PC).
- Any read of BG-SRV-UK-01: Salt user `rcagent` was refused `cmd.run` (live check, 6 Dec). A fresh try is an owner step.
- UNVERIFIED: the group name and sample field BL-1008 will give service state (`services` is the name in the BL-1008 text). grep run: `grep -n "services" internal/blackbox/sample.go internal/blackbox/groups_types.go` found only a comment about the hourly facts block.
- UNVERIFIED: whether the recording manifest stores keep days, max GB and bytes (needed to give `ops coverage` a `retention` object). Packet P-03 step 1 checks `internal/blackbox/manifest.go`.
- UNVERIFIED: SQL sampling cadence (SQL samples are read from the SQL service's own files, `internal/server/blackbox_series.go` `readSQLSamples`). The "behind" allowance for SQL uses the same 5 minutes until measured.

## Impact coverage

| Area | Effect |
|---|---|
| Actors | Investigator (first-time reader), the AI agent through MCP/Code mode, the owner reading `ops coverage` on a server. |
| States | Recorder running; running late; stopped; never recorded; truncated read; remote recorder (SQL `not-reported`); retention limited by age, size or start. |
| Permissions | Read only. No grant text ever on the screen (the grant is printed by `unravis-blackbox sql-status` on the host). Scoped MCP bridges stay refused (existing test `TestBBCoverageRefusedOnAScopedBridge`). |
| Integrations | Series route and recorder status; Salt reader for remote hosts (not changed). Collector catalogue BL-690 and BL-1008 (service type). |
| Regressions to guard | `stale` meaning changes for events and processes (contract note); existing tests that pin the old rule must be rewritten, not deleted (listed in `plan.md`); the `dataTypes` array gains rows (callers that index `dataTypes[0]` as host stay safe because host_metrics stays first); gap counts for `host_metrics` change slightly when `http`/`iisLog` leave that type. |

## Open human decisions

D-1, D-2, D-3 in `decisions.md`. Prototype questions are listed there as "waits for prototype".
