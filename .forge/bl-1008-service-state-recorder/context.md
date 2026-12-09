# BL-1008 Service state recorder (R1g): context

Groomed 2026-12-08 on branch `claude/rc-agent-grooming` (develop at e17e9178). Read-only on product code. Target release: `rc.84` for the backend (W0), `rc.85` for the chart lane (W1, after the owner approves the prototype in the BL-1011 round).

## Goal

**Problem.** The RC Agent asks "which services were not running, and when did they change" (requirement R1g: "Service state: automatic services not running, with change times"; R2 tool `service_state`: "Services not running and state changes"). Today the recorder cannot answer. The only service data is the hourly `facts` block (name, state, start type, once an hour, `internal/blackbox/facts.go:27`, `:57`), so a service that stopped and started again inside the hour is invisible, and no change time or restart count exists. The status table says R1g has no door at all (`docs/research/rc-agent-completion-triage.md:39`).

**Outcome.** For a chosen set of Windows services, the Blackbox records every round: the state (running, stopped, paused or a pending state), the time of each change, and how many times the service restarted. A person or an AI reads it through the series group `services` and the change list, in the CLI, the MCP tools and Code mode, and sees it as a "Windows services" lane (step line with change markers; the lane, the check and the data type `services` use this one name) in the Blackbox charts. It records names, states, times and counts only. It costs the server about 1 ms a round (measured live, not enforced as a time) and a fixed small number of bytes and allocations (enforced in CI).

**Done when** (all on the real data path):
1. Every round of the recorder on a real Windows host carries a `services` block for the watched services that exist; a read failure for one service is named as unreadable, never written as stopped or as a zero.
2. A stop and a start of a watched service between two reads on a real host shows as two changes with UTC times and `restarts` up by one in `unravis blackbox series --group services`, in `unravis blackbox events`, and through MCP `blackbox_get_series` and `blackbox_get_events`. You will need to: on a test service (not a real one), stop it and start it once, and type the time you did each in chat (plan step W2). Nothing in this item stops or starts a service for you.
3. `unravis blackbox coverage` and MCP `blackbox_get_coverage` always list the data type `services` (as one of BL-1005's seven kinds); on a recorded host it has first and last record, on a host without the group it says "Not recorded".
4. `unravis-blackbox config set host.services off` switches it off; `config set services.watch add <exact name>` adds a service; `config show` lists both.
5. The per-group footprint test has a `services` row and passes; a Windows run of `TestGroupCPUProfile` reports its CPU per round; a recorder under its own overspend writes a `throttled` marker for `services`.
6. No path, command line or account name appears in any recording, answer or doc of this item (a Go test proves it on a service that has those fields).
7. The chart lane exists, matches the approved prototype, and the Playwright spec carrying `BL-1008` passes (W1).

**Not in scope.** Time sync (`w32tm`), scheduled tasks, hotfixes, firewall rule hash, DNS (the rest of BL-801, still deferred and needing the owner's go). No write to any service (never start, stop or restart one). No SCM event-log reading (no change to the `events` group allow-list). No service configuration (start type, account, path, binary). No new collector process or agent (`CLAUDE.md` backlog rule). No Salt state or master change.

## Evidence (path:line)

Verified by reading the files today unless marked.

| Fact | Locator |
|---|---|
| The group framework: a group registers from `init()`, implements `Name`, `Optional`, `Collect`; a factory may answer `errNotApplicable` so a host without the thing records nothing | `internal/blackbox/groups.go:62-69`, `:230-235`; example `internal/blackbox/facts.go:17`, `:69-74` |
| Sample fields per group; a group result is written by `applyGroup` | `internal/blackbox/sample.go:41-87`, `internal/blackbox/groups.go:403-448` |
| Hourly service facts exist: fixed name list, `maxFactServices = 64`, reads with `OpenSCManager(SC_MANAGER_ENUMERATE_SERVICE)` then `OpenService(QUERY_STATUS or QUERY_CONFIG)` per service; "Names and states only: never the account a service runs as or its command line" | `internal/blackbox/facts.go:21`, `:181-189`; `internal/blackbox/facts_windows.go:172-215` |
| `golang.org/x/sys/windows/svc` and `svc/mgr` are already dependencies (`golang.org/x/sys v0.50.0`) | `go.mod:20`; `internal/blackbox/facts_windows.go:17-18` |
| BL-105 service resolver: `enumServiceProcs` lists RUNNING services with PIDs through `EnumServicesStatusEx` (names and PIDs only); `ResolvedTarget` key `svc:<name>`; `matchService` binds PID plus creation ticks and fails closed. It lists running services only and is refreshed when the process set changes, so it cannot see a stopped service. The state group needs its own read and reuses only the identity idea | `internal/blackbox/resolve_map_windows.go:106-141`; `internal/blackbox/groups.go:15-29`; `internal/blackbox/resolve_map.go:559-576` |
| Per-process "watch list" targets of kind `service` already exist in settings (up to 32) | `internal/blackbox/config.go:262-266`; `docs/blackbox/WHOLE-STACK.md:31` |
| Collector catalogue: id, kind, title, group, load, needs; `CollectorSetting` has `on` and `everySec`; settings can never add a collector; test ties every registered group to a catalogue id and `Always` to the group's `optional` flag | `internal/blackbox/catalogue.go:47-72`, `:101-111`; `internal/blackbox/catalogue_test.go:41-87` |
| Core tier is a fixed list and cannot be switched off; an optional group can, and backs off on the recorder's own overspend with a `throttled` marker | `internal/blackbox/group_collector.go:14-21`, `:380-386`; `internal/blackbox/throttle_test.go:13-26`; `docs/blackbox/bl813/SPEC.md:17`, `:27` |
| `throttled` marker reasons are a closed set; `read-cap` is allowed only for `events` and `iisLog`; group name is letters and digits only | `internal/blackbox/throttle.go:9-19`, `:41-62` |
| Manifest markers are capped at 200 total, so a flapping service must not write one marker per change | `internal/blackbox/manifest.go:28`; `internal/blackbox/store.go:350` |
| Per-group footprint budget table: a group needs a row in `pgBudgets` (bytes and allocations per round, about 2 times the measured figure) or the build's test fails; the rig registers fakes for groups that need Windows (`facts` is one) | `internal/blackbox/budget_pergroup_test.go:101-110`, `:495-497`, `:674-720`; `docs/blackbox/LOAD-NOT-DURATION.md` "Per-group footprint budgets" |
| Repo rule: no wall-time limit; limit allocations and own load; a measured live CPU figure is reported, not enforced | `docs/blackbox/LOAD-NOT-DURATION.md` rules 1-2 and "Rules for new code" |
| Windows per-group CPU harness exists: `UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v`; it iterates every registered group | `docs/blackbox/FOOTPRINT-PASS-2.md` "How it was measured"; `internal/blackbox/groups_cpu_windows_test.go:85` |
| Footprint doc pattern (budget table, tests that hold it, not measured) | `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` |
| Series route builds lines by walking every numeric field of every group; arrays of objects are keyed by a `name`, `pool`, `instance` or `target` field; `iisLog` has its own file for special handling | `internal/server/blackbox_series.go:33`, `:272`, `:285-334`, `:498`, `:639`; `internal/server/blackbox_series_iislog.go` |
| Series answer `markers[]` come from manifest events and carry `kind` (and `detail` on the server); the MCP events answer returns only `recordId, t, kind` for markers, so a service name cannot ride on a marker | `internal/server/blackbox_series.go:160-164`, `:718-724`; `internal/mcp/blackbox.go:736-748`; `internal/clicore/schemas/blackbox.events.json:15` |
| Series group lists that must gain `services`: server `bbSeriesGroups`, MCP `bbSeriesGroupNames`, CLI help text, CLI schema enum, capability manifest, Code mode typings | `internal/server/blackbox_series.go:33`; `internal/mcp/blackbox.go:49`, `:784`; `internal/clicore/cmdtree/blackbox_reads.go:55`, `:68`; `internal/clicore/schemas/blackbox.series.json:10`; `internal/capdata/capabilities.json:674`, `:2651`; `internal/codemode/bindings/testdata/unravis.d.ts:1644` |
| Coverage data type is chosen per series group by `bbTypeOfGroup`; today a type is listed only when recorded (as for `sql`); BL-1005 changes this to "all seven kinds always, `not-recorded` when absent" (SHARED-RULES R5), so this item adds only the presence entry (P-07) and tests (P-06); the type constant and the mapping are BL-1005 P-01/P-02 (R2A-01) | `internal/mcp/blackbox_coverage.go:15-35`, `:178-183`, `:280`; `internal/mcp/blackbox_recid.go:13-27`; reader twin `internal/clicore/cmdtree/ops_coverage.go:54-55`, `:157-167` |
| The file reader (`unravis ops blackbox`, MCP `ops_blackbox`) takes group names from a copier table and a presence table | `internal/clioffline/blackbox_group.go:32-60`; `internal/clioffline/blackbox_window.go:70-104` |
| The ops reader prints NO text without `--include-text`, hashes key names that are not `[A-Za-z0-9_.-]`, and drops values under names matching path, user, account, etc. So a `name` text and a key like `MSSQL$INST` would be lost or hashed | `internal/clicore/cmdtree/ops_blackbox.go:245-293` |
| Salt module allow-list of group names is `("counters","disk","facts","memory","queries","sessions","waiting")`; the Go reader's valid names are `clioffline.GroupNames()` (no `counters`, `queries`, `sessions` or `waiting`; `http`, `iis`, `iisLog`... are valid). So the Salt list has drifted: 4 of its 7 names are refused by the reader and the new groups cannot be passed | `tools/salt/_modules/unravis.py:33`, `:210-215`; `internal/clioffline/blackbox_group.go:32-60`; test `tools/salt/tests/test_unravis.py:79`, `:217` |
| Contract is 9; every contract section is a `## Contract N` heading with `Tools:` and `Code mode adds:` lines read by a test | `internal/mcp/contract.go:12`; `docs/mcp/CHANGELOG.md:3-9` |
| Capability manifest, `llms.txt` and Code mode typings are generated; drift tests fail when they differ from code. Regenerate: `go test ./internal/capabilities -run TestUpdateGolden -update` and `go test ./internal/codemode/bindings -update` | `internal/capabilities/generate_test.go:10`, `:31`; `internal/codemode/bindings/bindings_test.go:17`, `:40` |
| CLI remote settings verbs: `config set <collector-id> on\|off`, `counters.extra add\|remove`, `sql.extras add\|remove`; every verb is a fixed `ChangeOp` (nothing can name a command or path) | `cmd/unravis-blackbox/configchange.go:21-30`, `:77-110`; `internal/blackbox/configchange.go:43-55`, `:106` |
| Web: group titles and lane picker `GROUP_TITLES`; charts component; chart spec | `web/src/lib/blackboxSeries.ts:156-162`; `web/src/components/BlackboxCharts.svelte`; `tools/e2e/specs/bb-charts.spec.ts` |
| Service names in this repo: `UnravisBlackbox`, `UnravisBlackboxSql`, `UnravisKeeper` | `internal/blackbox/config.go:27`; `internal/blackbox/sqlservice.go:26`; `internal/keeperwire/owner.go:12` |
| Events group stores numbers only (no message text), and its allow-list has no Service Control Manager provider | `internal/blackbox/events.go:12-14`, `:38-47` |

Primary-source check of the hub note: `docs/research/rc-agent-grooming/research/C-service-state-primary.md` (2026-12-08). Key results used here: `SERVICE_STATUS_PROCESS` has no timestamp and no restart counter; its state numbers are 1 to 7; default rights let local authenticated users and LocalSystem query status; Microsoft publishes no cost figure; Datadog documents a restart count and an uptime (the hub note was wrong); windows_exporter exposes `run_as` and `path_name` (avoid); Zabbix has a separate "no such service" code (copy).

## What is unavailable

| Item | State |
|---|---|
| A real Windows host with the services running | This PC is a developer PC; BG-SRV-UK-01 is the live host. No live read was done by this groom. |
| The cost of one round | Not documented by Microsoft; not measured. The 1 ms target is unverified. |
| Whether `dwProcessId` change catches every restart | A restart faster than the round, inside a shared host process, keeps the same id. Unverified; the spec says so in the user words. |
| `RC-AGENT-STATUS-2026-12-08.md` | Not on this PC. The triage and the BL-1001 text carry it. |
| SCM events 7034, 7036 per service | Not recorded. The events group stores no names. Not needed for this item. |
| Whether the Salt module is used live with these group names | UNVERIFIED (grep of `tools/salt` and docs shows the allow-list only; no live call seen). |

## Impact coverage

| Area | Effect |
|---|---|
| Actors | Owner (adds services, reads the lane); RC Agent and any AI through Salt, MCP, Code mode, `ops blackbox`; a first-time investigator reading the lane. |
| States | Service running, stopped, paused, each pending state; not installed (seen before, now gone); never installed (no row); unreadable (denied or SCM error); recorder gap (no sample). Host busy: the group backs off only on the recorder's own overspend. |
| Permissions | Recorder runs as LocalSystem; default rights allow status queries (`C-service-state-primary.md` section 1). A service with a changed security descriptor gives `unreadable`. No new right, no grant script. |
| Integrations | Catalogue (BL-690), coverage (BL-1005), series and events routes, MCP, CLI, Code mode, ops reader, Salt module, capability manifest, charts. |
| Regressions | The `facts` hourly service list stays as is (no change to `facts`). Adding a field to `Sample` is additive; older readers ignore it; an older recorder simply has no group (coverage shows not recorded). A new series unit `state` is additive. The Salt allow-list and `ops` text rule are touched (see risks). |
| Storage | One block per round: about 12 services at about 40 bytes is under 0.5 KB per round (estimate, not measured). Decision D-3 asks about it. |

## Open human decisions

See `decisions.md`: D-1 default services, D-2 how an owner adds a service, D-3 write every round, D-4 record the exit code at a stop, D-5 service names through the ops reader. UI decisions wait for the prototype (listed in `decisions.md`).

Open, not for the owner (found by the first goldfish review, R1): (1) what the recorder does at start when `blackbox.json` is refused as a whole is the framework's rule for every key (`internal/blackbox/config.go:539-547` refuses; no "last good settings" fallback was found by grep for `last good|lastgood` in `internal/blackbox/*.go` outside the disk rows). This item only makes a bad `services` block refused by `Validate` (REQ-024); a fallback for every key would be a separate item. (2) Factory state: spec and plan gates sit inside the discover stage because the prototype and clarify stages cannot be passed truthfully before the BL-1011 approval and the owner's answers; the coordinator decides how to sync it.
