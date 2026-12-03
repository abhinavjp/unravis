# MCP tool changelog

What changed in the tools the Unravis MCP server offers, one section per contract version. The server reports the current number and the tool names in its `initialize` reply, under `capabilities.experimental.unravis` (`contractVersion` and `tools`; names only, no identifiers, paths or user data). `serverInfo.version` is the build's version (the one `unravis version` prints; `dev` for an unstamped build).

**When to bump** (`ContractVersion` in `internal/mcp/contract.go`): add 1 when a tool is added, removed or renamed, or when its input or output changes in a way an existing caller could trip over (a new required argument, a removed or retyped field). A new optional argument or a clearer description needs no bump. A bump needs a new section here, newest first, in the exact format below; never edit an older section. `TestBL893ChangelogMatchesContract` (`internal/mcp/contract_test.go`) fails when the newest section's number is not `ContractVersion`, or when its tool lists differ from the tools the server registers. The test compares names only; a schema change under the same names is for the author to bump and the reviewer to check.

Format of a section, read by the test: a `## Contract N` heading, a `Tools:` line (the tools, in the order `tools/list` returns them) and a `Code mode adds:` line (the two tools a code-mode server adds after them), each name in backticks, then free text.

## Contract 3

RC wish list R2 and R7: Blackbox reads by host name and UTC window, with citable ids and explicit gaps, and a coverage tool.

- New tool `blackbox_get_coverage`: per Blackbox (or one host) and per data type (host metrics, processes, events, SQL), the first and last record time in UTC (exact for host metrics, bucket-accurate for the others, and never before `retainedFrom`), the lag now, a gaps count (from the start of the recording) and `stale` (newest record older than 5 minutes). `truncated` says the read was cut short. A coverage `recordId` names that one read and is a per-read snapshot; the other record ids are the same when the same recording is read again, and an event id count's `recordId` is made from the channel, event id and level.
- New optional argument `host` (the Blackbox name, which is the Salt minion id) on `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events` and `blackbox_get_coverage`, beside `id`. Exactly one of the two; an unknown or ambiguous host is an error that lists the choices. `id` is no longer a required property of series and events (the tool still needs one of the two).
- `start` and `end` are RFC3339 times with a zone; a time without a zone is refused, never read as UTC. Every time in an answer is RFC3339 UTC.
- Series and events answers: `id`, `hostName` and `timeZone` fields; a `recordId` on each line, gap, dump, marker and event id count; series lines list their missing stretches in `gaps`, and the series answer lists the recorder's own `gaps`. A missing stretch is a gap, never zero.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 2

Adds three read-only Servers tools (BL-952): `servers_list`, `servers_browse` and `servers_plan`. They read the saved remote servers, a server's folders and the plan for a pull (what would be pulled and the size limits) without the screen. They never pull, download or write to a server, and they are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 1

Baseline: the thirteen read-only tools of rc.80 and the two code-mode tools. Before this version the `initialize` reply carried no tool list.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`

Code mode adds: `unravis_types`, `unravis_execute`
