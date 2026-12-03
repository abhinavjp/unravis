# MCP tool changelog

What changed in the tools the Unravis MCP server offers, one section per contract version. The server reports the current number and the tool names in its `initialize` reply, under `capabilities.experimental.unravis` (`contractVersion` and `tools`; names only, no identifiers, paths or user data). `serverInfo.version` is the build's version (the one `unravis version` prints; `dev` for an unstamped build).

**When to bump** (`ContractVersion` in `internal/mcp/contract.go`): add 1 when a tool is added, removed or renamed, or when its input or output changes in a way an existing caller could trip over (a new required argument, a removed or retyped field). A new optional argument or a clearer description needs no bump. A bump needs a new section here, newest first, in the exact format below; never edit an older section. `TestBL893ChangelogMatchesContract` (`internal/mcp/contract_test.go`) fails when the newest section's number is not `ContractVersion`, or when its tool lists differ from the tools the server registers. The test compares names only; a schema change under the same names is for the author to bump and the reviewer to check.

Format of a section, read by the test: a `## Contract N` heading, a `Tools:` line (the sixteen tools, in the order `tools/list` returns them) and a `Code mode adds:` line (the two tools a code-mode server adds after them), each name in backticks, then free text.

## Contract 2

Adds three read-only Servers tools (BL-952): `servers_list`, `servers_browse` and `servers_plan`. They read the saved remote servers, a server's folders and the plan for a pull (what would be pulled and the size limits) without the screen. They never pull, download or write to a server, and they are refused on a scoped bridge. Existing tools are unchanged.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`, `servers_list`, `servers_browse`, `servers_plan`

Code mode adds: `unravis_types`, `unravis_execute`

## Contract 1

Baseline: the thirteen read-only tools of rc.80 and the two code-mode tools. Before this version the `initialize` reply carried no tool list.

Tools: `audit_get_activity`, `audit_get_guide`, `audit_list_sources`, `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown`, `blackbox_get_status`, `blackbox_get_series`, `blackbox_get_events`

Code mode adds: `unravis_types`, `unravis_execute`
