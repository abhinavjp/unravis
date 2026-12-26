package mcp

// GAP-35 (BL-610): two short parts of the audit_get_guide answer, placed between the investigation guide (pinned by testdata/guide.sha256, so it is
// not edited here) and the generated list of everything Unravis offers. They say which tool answers which question, and which screens have no
// door yet. guide_routing_test.go fails when a tool of the catalog is missing from the first part, so a new tool has to be placed here.
const guideRouting = `## Which tool for which question

Read this guide (audit_get_guide) first, then audit_list_sources (what sources exist, and their ids). Then pick by the question:

- Which APIs got slower than before: audit_compare, then audit_get_groups to rank, audit_get_timeline and audit_compare_timelines for one group over time, audit_get_requests and audit_get_slowest for the calls themselves, audit_get_breakdown for what they have in common (status, user, hour of day, size), audit_get_activity for what else was running around a time.
- When and how often, by day and hour: audit_get_patterns, audit_get_daily, audit_get_hourgrid, audit_get_endpoint_daily, audit_get_operations (what the operations are), audit_get_stall_minutes (minutes the system stood still).
- One slow call in detail, with the database, web server and Redis events around it: audit_get_call_trace.
- Whether a source can answer a question (its fields, how far back it reaches): audit_get_source_coverage. Which MongoDB version an audit server runs, which driver path reads it, and a version change that waits for the person: audit_get_mongo_versions.
- Was the host itself under stress (CPU, memory, disk, IIS, SQL Server, Redis, restarts, certificates): blackbox_get_status first, then blackbox_get_series, blackbox_get_events, blackbox_get_facts, blackbox_get_suspects (what may have slowed the server in one window: each suspect named, ruled out or not tellable), blackbox_get_happened (the words the screen shows for a window of up to 7 days: what the recorder noted and how each usual counter stands against its own range), blackbox_get_diagnostics (why the recorder is late or silent, with its newest log lines), blackbox_get_coverage, blackbox_get_history (what up to 16 Blackboxes recorded over an absolute UTC range of up to 366 days, per collector: data, no_events, never_recorded, collector_off, collection_failed, expired or restricted; read complete first), blackbox_list_items, blackbox_get_record, blackbox_get_disks, blackbox_get_captures (the saved on-demand captures: network bytes per program and Defender scan cost; a person starts one on the server, no tool can), blackbox_plan_disks, blackbox_check_connection, blackbox_get_fix_script, blackbox_doctor; connections_list shows the saved database links a Blackbox may use.
- What a saved case holds, and what the screens of a case show: cases_list, cases_show (sources, imported files, environments, the sampler), cases_lanes and cases_timeline (the Tracing paper, suspects and cross-source timeline), cases_resource (the Resource panel: the resource rules that fired, with their evidence), cases_health (saved database health runs, the case file check). To make, close or reopen a case, or import files into one: cases_plan gives the command and changes nothing.
- Why a log file or source was not read, and what is on this PC that Unravis could read (the Find on this PC scan, with the reason each place cannot be used): discover_scan.
- What a word on screen or in an answer means (P95, Extra waiting and the rest): glossary_get.
- Which hosts the app knows, with their role and time zone (the host map): hosts_list.
- Which rights an audit source's database login needs, or has: connections_grant_script (the grant text the grant panel shows: SQL Server, MongoDB roles, the MongoDB profiler guide) and connections_check_access (the access check of a saved SQL Server connection, with the login the app saved; no password).
- Which servers are saved, and what is in their log folders: servers_list, servers_browse, servers_plan (what a pull would copy); servers_check tests a server and checks the Servers audit log.
- The same reads for a server where Unravis runs under Salt: ops_blackbox, ops_coverage, ops_case, ops_audit, ops_live (the signed one-shot reader; no app window needed).
- Why Unravis itself misbehaves: logs_list, logs_tail, logs_search, diag_status, diag_bundle. Whether this Unravis is behind the newest release: update_status.
- blackbox_set_record, connections_forget and cases_plan only plan a change and write nothing. Nothing here installs, imports, deletes or saves a secret.

## What has no door yet

A few things the app window can do have no tool, command or Code mode function yet. Say so and ask the person to use the window; do not guess an answer for them: starting a database health run or a case file check; importing files into a case (cases_plan and the command line can; this tool set cannot), archiving, freeing or restoring a case; running a case's analysis; saving, editing or removing a server or a connection; installing, starting, stopping or updating the Blackbox on this PC, and installing or updating Unravis; discover scans; the Help and Glossary screens. The list is kept in docs/research/cli-parity-gap-audit-2026-12-10.md.`
