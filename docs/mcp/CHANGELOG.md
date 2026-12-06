# MCP tool changelog

What changed in the tools the Unravis MCP server offers, one section per contract version. The server reports the current number and the tool names in its `initialize` reply, under `capabilities.experimental.unravis` (`contractVersion` and `tools`; names only, no identifiers, paths or user data). `serverInfo.version` is the build's version (the one `unravis version` prints; `dev` for an unstamped build).

**When to bump** (`ContractVersion` in `internal/mcp/contract.go`): add 1 when a tool is added, removed or renamed, or when its input or output changes in a way an existing caller could trip over (a new required argument, a removed or retyped field). A new optional argument or a clearer description needs no bump. A bump needs a new section here, newest first, in the exact format below; never edit an older section. `TestBL893ChangelogMatchesContract` (`internal/mcp/contract_test.go`) fails when the newest section's number is not `ContractVersion`, or when its tool lists differ from the tools the server registers. The test compares names only; a schema change under the same names is for the author to bump and the reviewer to check.

Format of a section, read by the test: a `## Contract N` heading, a `Tools:` line (the twenty-five tools, in the order `tools/list` returns them) and a `Code mode adds:` line (the two tools a code-mode server adds after them), each name in backticks, then free text.

## Contract 5

Adds two read-only Blackbox tools for the Disk space card (FID-22): `blackbox_get_disks` (which drives and shares the card watches: the saved choice of recording drive only, every fixed drive or chosen letters plus any share or folder paths; the local drives of this PC; and the rows the recorder reports for each, with state ok, waiting, unreachable or skipped) and `blackbox_plan_disks` (a plan of a whole choice: it says what would change and writes nothing, refuses a bad path with the plain reason and the entry that is wrong, and with `check` true starts a read of each new share that never waits: state waiting means ask again, and a slow share is never an error). Saving the choice stays in the Blackbox page of the app. Both read the Blackbox on this PC only, share the other Blackbox tools' rate limit and are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_get_disks`, `blackbox_plan_disks`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 4

Adds four read-only tools for the Blackbox Open status and the connections the Unravis app has saved (BBCK-8, BBRS-3): `blackbox_check_connection` (one read-only check of SQL Server, Redis or MongoDB, for a saved connection named by the caller, or for the recorder on this PC), `blackbox_get_fix_script` (the step list and the safe-to-run-twice script of a database card), `connections_list` (saved connections by kind, name, host, port and user) and `connections_forget` (a plan only: it answers whether a saved connection has that name and removes nothing). None takes or returns a password, a connection string or an id; saving a connection stays in the app window. `blackbox_get_status` gains an optional `area` argument and its items gain `headline` and `cards` (the eight cards of the window in plain words); the existing fields are unchanged. The four new tools share the other Blackbox tools' rate limit (6 counted calls a minute, one at a time) and are refused on a scoped bridge. A `blackbox_get_status` call with `area` makes a second read inside the same call to build the cards; that second read is not counted against the limit.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `blackbox_check_connection`, `blackbox_get_fix_script`, `connections_list`, `connections_forget`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 3

Adds three read-only Blackbox tools (BBCK-7): `blackbox_list_items`, `blackbox_get_record` and `blackbox_set_record`. They read what each area can record, what an area records now, and what a change to it would do. `blackbox_set_record` only plans: it answers what would change and never writes (changes are applied in the Blackbox page of the app). They share the other Blackbox tools' rate limit and are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `blackbox_list_items`, `blackbox_get_record`, `blackbox_set_record`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 2

Adds three read-only Servers tools (BL-952): `servers_list`, `servers_browse` and `servers_plan`. They read the saved remote servers, a server's folders and the plan for a pull (what would be pulled and the size limits) without the screen. They never pull, download or write to a server, and they are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 1

Baseline: the thirteen read-only tools of rc.80 and the two code-mode tools. Before this version the `initialize` reply carried no tool list.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`

Code mode adds: `unravis_types`, `unravis_execute`
