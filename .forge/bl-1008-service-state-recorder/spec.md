# BL-1008 Service state recorder: specification

Traces: G = Goal in `context.md`; D-n = `decisions.md`; E = evidence row in `context.md`; R = `research/C-service-state-primary.md`. Each requirement is observable. No class or algorithm is named unless it is binding. Requirements marked (D-n) follow the recommended answer; if the owner answers differently the named packets change.

REQ-022 to REQ-026 were added after the first goldfish review (R1); they follow the same rules. Run-order rules that bind every packet are in `docs/research/rc-agent-grooming/SHARED-RULES.md`.

Words used for the states, everywhere a person reads them: **running**, **stopped**, **paused**, **starting**, **stopping**, **resuming**, **pausing**, **not installed**, **could not be read**. Machine words and numbers are in REQ-002.

## A. What is recorded

**REQ-001 (G1; E catalogue, group framework).** The recorder has one new group named `services`, in the collector catalogue as id `host.services` (title in plain words: "Windows services: running or stopped, and when it changed"), kind command, load light, optional tier, on by default. `unravis-blackbox config set host.services off` stops it and `on` starts it; `config show` lists it with its state and cadence; `config set host.services --every 60` slows it. A group that is off writes nothing and no `throttled` or Missing entry.

**REQ-002 (G1; D-3; R section 1).** Every round the group writes, in the sample, one block `services` with one row per watched service that exists on the host. A row holds: `name` (the short Windows service name, case kept), `state` (a whole number, Microsoft's own: 1 stopped, 2 start pending, 3 stop pending, 4 running, 5 continue pending, 6 pause pending, 7 paused; 0 means not installed, see REQ-006), `restarts` (a count, REQ-007), `changedAt` (UTC, REQ-007; left out until a change has been seen) and `exitCode` (REQ-009). Nothing else per row. The block itself also carries the short name lists `unreadable` (REQ-005), `notFound` (REQ-022), `leftOut` and the flag `truncated` (REQ-023). A group that has nothing to say writes no block (REQ-006), never an empty one.

**REQ-003 (G1; D-1, D-2; E facts list and `Targets`).** The watched set is the default list of D-1 (only those installed on the host) plus the names the owner added (D-2, at most 8, each exact, 1 to 64 characters of letters, digits and `_ . $ - #`, no duplicate ignoring case). A service chosen as a per-process watch target (`targets`, kind `service`) is also watched. At most 16 services are recorded in one round; if more match, the first 16 by name are recorded and the block says `truncated`. The default list is fixed in code and cannot be changed by a settings file. Which names win when more than 16 match is REQ-023.

**REQ-004 (G6; owner narrow form).** Only names, states, times, counts and the exit code are ever recorded or returned. No binary path, command line, account or SID, description, display name read from Windows, start type, dependency or environment value is read, stored, logged or answered. A Go test feeds the group a fake service that carries those fields filled with marker strings and asserts that none of the markers is in: the written sample JSON, the series answer, the events answer, the coverage answer, the MCP tool answers, the CLI output, the `ops blackbox` answer, the diagnostics log lines and the throttle markers. A second test asserts the Windows reader asks for the least rights: on the service manager `SC_MANAGER_CONNECT` and `SC_MANAGER_ENUMERATE_SERVICE` (to list installed names, names only), on each service `SERVICE_QUERY_STATUS` only, never `SERVICE_QUERY_CONFIG`, and calls no config query.

**REQ-005 (G1; repo rule "a gap is a gap, never a zero").** A service the recorder cannot read in a round (access denied, SCM error) is named in `unreadable` for that round and has no row. It is never written as stopped, not installed or 0. If the service manager cannot be opened at all, the whole group is a missing reading for that round (the existing `Missing` entry), and the handle is opened again on the next round.

**REQ-006 (G1; E `errNotApplicable`).** (a) A default name that is not installed on the host gets no row and no marker. (b) If none of the watched services is installed, the group is "not applicable": silent, no Missing entry, with a plain reason line at recorder start ("none of the watched services is installed on this host"), re-checked about every 30 minutes by the existing lazy group, so a service installed later is picked up. (c) A service that the recorder saw earlier in the same run and then no longer finds gets state 0 (not installed) for as long as it is missing, and the change is recorded. After a recorder restart it is simply not listed (nothing is remembered across a restart).

**REQ-007 (G2; R section 1: no timestamp and no counter in Windows).** Change and restart rules, tested on a fake reader:
1. A change is any round whose state for a service differs from the round before. `changedAt` is the time of the round that first saw it (so the true time is within one sample interval earlier); it stays on that service's rows until the next change.
2. `restarts` counts the times the service came up again since the recorder started: seen running then not running then running again; seen running with one process id and later running with another; or seen stopped or stopping and later starting or running. The first reading of a service in a run never counts. Two reads of the same running process never count. Count and `changedAt` start again when the recorder restarts (the sample's `run` changes); readers must not add counts across runs.
3. A restart that completes between two rounds with the same process id (a service in a shared host process) is not seen. The help text says "a very fast restart can be missed" in plain words.

**REQ-008 (G5; E footprint rules, `LOAD-NOT-DURATION.md`; D-3).** Load. (a) One round makes at most one status query per watched service. The installed service names are listed once when the group starts, again when a status read answers "service does not exist", and about every 30 minutes; a normal round never lists all services (fixed rule, no per-host choice). (b) Nothing in the group enforces a time: a slow read is never a failure. One read is in flight at a time (the framework slot); if one is still running the next round skips it and writes the existing `throttled` marker `still-running:services`. (c) On the recorder's own overspend the group backs off like any optional group and writes `own-cpu:services`, `own-heap:services` or `own-private:services`; host busyness alone never thins it. After three real errors it backs off with `failing:services`. (d) The group has a row in `pgBudgets` and in the table of `LOAD-NOT-DURATION.md`; the row is measured over a fake of 12 services with one change in the round, and its limits are about twice the measured figure and never above **4,000 bytes and 40 allocations per round**. (e) The live CPU of one round is measured on Windows with the existing `TestGroupCPUProfile` and written in `docs/blackbox/SERVICE-STATE-FOOTPRINT.md` beside the target of about 1 ms; the target is a reported figure, not a CI limit. (f) The SCM handle is kept between rounds and closed with the group; it is never left open past `Close`.

**REQ-009 (G1; D-4, recommended A).** While a service is stopped, its row carries `exitCode`: the whole number Windows reports for the last stop (0 is a normal stop). It is omitted while the service is not stopped. No text is derived from it in the recorder.

**REQ-010 (G2; E `maxEvents = 200`).** Changes are carried by the samples (`changedAt`, `restarts`, `state`). The group writes no manifest event per change, so a flapping service cannot push out the other markers.

**REQ-022 (G1; CLU-13).** A name the owner added (D-2) that is not installed on the host does not stay silent. It is listed in the block as `notFound` (owner-added names only, at most 8) for every round in which it is not found, and `config show` prints it as "added, not found on this host". Default names that are not installed stay silent (REQ-006a). A name that was found earlier in this run and is gone follows REQ-006c (state 0), not `notFound`.

**REQ-023 (G1; CLU-14).** When more than 16 services match, the 16 recorded are chosen in this order: names the owner added, then services chosen as per-process watch targets (kind `service`), then default names by name. The block says `truncated` and lists up to 16 names that were left out (`leftOut`). `config show` prints the same two lists from the host's current services. The names in both lists follow the safe-name rule of REQ-003 (others are counted, not named).

**REQ-026 (G2; CLU-13, CLU-14).** The series answer for the group `services` carries an optional `serviceNotes` object with `notFound` and `leftOut` (names, taken from the newest sample of the window that has the block). The CLI prints them under the lines ("Added, not found on this host: ..."), MCP and Code mode return them, and the file reader returns them. The same test as REQ-014 proves the doors agree.

## B. What is read back (series, events, coverage)

**REQ-011 (G2; E series builder).** The series route, for a window and the group `services`, returns for each service in the window two lines: `services.<name>.state` (unit `state`, the numbers of REQ-002; a round with no row for the service is a gap in the line, never 0) and `services.<name>.restarts` (unit `count`). The line label says the words, for example "IIS web sites (W3SVC): 1 stopped, 4 running ...". A fixed table in code gives a plain label for each default service; an owner-added service has only its name. A line's `group` is `services`; the group list in the answer carries read, missing, slow and busy counts for `services` like every group. If the lines exceed the answer cap the state lines are kept and the restarts lines are cut first, with `truncated` set.

**REQ-012 (G2; E markers carry kind only through MCP).** The events answer (CLI `unravis blackbox events`, MCP `blackbox_get_events`, Code mode `unravis.blackbox_get_events`, the page's route) has a new optional list `serviceChanges`, newest last, at most 100: each entry has `recordId`, `t` (UTC), `service` (name), `state` (number), `from` (number, when the earlier state is in the window or known), `restart` (true when REQ-007 counted it) and `exitCode` (when REQ-009 applies). The list is built from the samples by the same code for every door. The recordId is stable: the same change read again gives the same id. If the list is cut at 100, `truncated` says so.

**REQ-013 (G3; E coverage code; SHARED-RULES R5, BL-1005 REQ-005 and D-2 A).** The coverage answers (`unravis blackbox coverage`, MCP `blackbox_get_coverage`, Code mode, and the file reader `unravis ops coverage` / `ops_coverage`) always list the data type `services`, as one of the seven kinds BL-1005 lists. When no line of the group has a point in the window the row says `recorded: false` and has BL-1005's status word `not-recorded` (so does a host whose recorder does not have the group: never an error, never "stale because of age"). When it was recorded the row carries `first`, `last`, `lagSeconds`, `gaps`, `stale` by the same rules as the other types. This item adds only the data side: the presence entry the file reader uses (P-07) and tests with rounds written by this item's recorder shape (P-06, test files only). The constant and the mapping of the group name `services` to the type `services` are BL-1005 P-01/P-02 (R2A-01). It does not edit the list of kinds or BL-1005's status rules.

## C. Doors

**REQ-014 (G2; Parity).** The group name `services` is accepted wherever a series group is named: the dashboard route, `unravis blackbox series --group services`, MCP `blackbox_get_series` (group enum and description), Code mode `unravis.blackbox_get_series`, the CLI schema file, the capability manifest and `llms.txt`, the Code mode typings, the file reader `unravis ops blackbox --group services` and MCP `ops_blackbox`, and the Salt module allow-list. One Go test (`TestServicesDoorsAgree`, in P-13) takes one recorded sample set and asserts that the server answer, the MCP tool answer, the CLI JSON output and the Code mode typing name the same lines, the same `serviceChanges` and the same `serviceNotes`.

**REQ-015 (G2; D-5, recommended A; E ops reader text rule).** In `unravis ops blackbox --group services` and `ops_blackbox`, the service name and the number fields pass without `--include-text`, so the answer says which service each state belongs to. A name that does not match the safe pattern of REQ-003 is dropped, and the field is marked untrusted like other text. The same group through the Salt module returns names.

**REQ-016 (G2; E Salt drift).** The Salt module accepts the group `services` in its group allow-list. A Go or Python test fails when any group name in the Salt allow-list is not a valid reader group name (`clioffline.GroupNames()`), so the drift of today (`counters`, `queries`, `sessions`, `waiting`) is found by a test and listed in the PR; whether those four are removed is decided by the packet owner with the Salt module owner and must not widen what the module can run.

**REQ-017 (G2; E contract rules; SHARED-RULES R2).** This item does not change `ContractVersion` or `docs/mcp/CHANGELOG.md`. It writes one fragment `docs/mcp/contract-fragments/BL-1008-P-10.md` (plain text: the new group value `services`, the optional output fields `serviceChanges` and `serviceNotes`, the coverage row and the series unit `state`) and regenerates the generated files it changes. BL-1009 P-17 folds the fragment into the one contract section of rc.84. The changes are additive, which `docs/mcp/CHANGELOG.md` (lines 5 and 49) says needs no bump on its own. `TestBL893ChangelogMatchesContract` still passes.

## D. Settings

**REQ-018 (G4; D-2; E `counters.extra` verbs).** `unravis-blackbox config set services.watch add <name>` and `remove <name>` change the owner's added names through the same locked, validated, rolled-back path as the other settings; a bad name is refused with a plain sentence; a ninth name is refused; `config show` lists the added names; `config validate <file>` checks them; `blackbox.json` with a `services` block is read by this version and refused (not silently ignored) by a recorder that does not know the key. Nothing in the verb can name a command or a path. `config show` (text) lists each added name with "found" or "added, not found on this host" (REQ-022). The remote Salt tool is not extended: no remote write is planned in this item.

**REQ-024 (G4; CLU-37).** Removing a name that is not in the owner's added list is refused with "That name is not in your added list." and changes nothing. Adding a default name that is already watched is accepted and has no effect (the owner's list keeps it, the round has one row). A hand-edited `blackbox.json` with a bad `services` block (a bad name, nine names, an unknown key inside the block) is refused by the same `Validate` as every other setting and the file is not rewritten. What the recorder does at start when it is handed a refused file is the framework's existing rule for every key and is not changed here (not verified; see `context.md` open items).

**REQ-025 (G4; CLU-38).** The cadence of the group accepts exactly what every other optional group accepts (`everySec`: 5, 15, 30, 60, 300, 900 or 3600, a whole multiple of the sample interval; `internal/blackbox/catalogue.go:128-133`). Any other value, including 1 and negative numbers, is refused by `config set host.services --every N` and by `config validate` with the sentence that lists the allowed values.

## E. The chart lane (W1, waits for prototype approval)

**REQ-019 (G7).** The Blackbox charts show a lane group titled "Windows services" in the lane picker and the check picker, with one row per watched service drawn as a step line or coloured bands (the prototype decides), a word legend (never a bare number), change markers with the UTC time in the tooltip, a restart tick, and the plain words of this spec. A gap (no sample) is drawn as a gap. A service that could not be read is drawn as "could not be read", never as stopped. The lane reads the same series route as the CLI and MCP (`group services`), the markers come from `serviceChanges`, and a one-line note under the lane lists `serviceNotes` ("added, not found on this host", "left out because more than 16 matched").

**REQ-020 (G7; UI states).**
- Empty: no watched service is installed on this host: "None of the watched services is installed on this server. You can add one." (wording from the prototype).
- Loading: the same skeleton as the other lanes.
- Error: the read failed: the plain error, with a retry.
- Many: 16 rows fit without a scroll inside the lane; more is not possible (cap).
- Long names: `MSSQL$LONGINSTANCENAME` is cut in the middle with the full name in a tooltip; the legend does not move.
- Keyboard: every row, every marker and the legend are reachable with Tab and arrow keys; Enter on a marker opens its tooltip; no hover-only information.
- Narrow screens: desktop layout wins when they conflict (owner rule 2026-11-22).

**REQ-021 (G7; docs/prototypes/KNOWN-CONFUSIONS.md).** Copy rules for a first-time investigator: say "stopped" not "state 1"; show Windows' number only in a tooltip next to the word; "restarts" is explained once ("times the service came up again since the recorder last started"); never "SCM"; "not installed" and "could not be read" never look like "stopped"; the change time is "between this time and the one before" in the tooltip text because it is accurate to one sample interval; no jargon (service manager, PID, SCM) on the first screen. The words pass `internal/blackbox/words_lint_test.go` style checks where they live in Go.

## F. Footprint budget (binding summary)

| Resource | Budget per round | How it is held |
|---|---|---|
| CPU | about 1 ms target on a busy server | measured live with `TestGroupCPUProfile`, written in the footprint doc, not enforced as a time |
| Memory | at most 4,000 bytes and 40 allocations (12 services, one change) | row in `pgBudgets`, `TestPerGroupFootprintBudget` |
| Disk | about 0.4 KB a round for 10 services (estimate; the name lists of REQ-022 and REQ-023 are empty on a healthy host) | written in the footprint doc after a measured JSON size; a test fails above 2,048 bytes for 16 long-named rows and above 4,096 bytes with the worst-case `notFound` (8 names) and `leftOut` (16 names) lists |
| I/O | none beyond the sample write | no file read |
| SCM calls | at most one status query per watched service, handle kept open | fake counting calls in the group test |
| SQL | none | no SQL |
| Marker | `throttled` with reasons `still-running`, `own-cpu`, `own-heap`, `own-private`, `failing` for group `services` | throttle tests extended |

## G. Non-goals

Time sync, scheduled tasks, hotfixes, firewall hash, DNS (rest of BL-801). Start type, account, path, command line, display name read from Windows, description, dependencies. Any write to a service. SCM event-log reading (7034, 7036) and the event allow-list. A crash-versus-planned label beyond the exit code. Wildcards in owner names (D-2). Remote change of the watch list. A new collector program. Roll-ups (BL-1009 owns minute roll-ups of this group's numbers).

## H. Honest limits to print in the docs

- Change times are accurate to one sample interval. A very fast restart in a shared host process can be missed (REQ-007.3).
- Restart counts reset when the recorder restarts.
- Windows reports "the most recent status reported to the service control manager"; a service that just changed may show its old state for a moment (R section 1).
- Nothing in this spec was read on a live host; steps in `plan.md` W2 do that.
