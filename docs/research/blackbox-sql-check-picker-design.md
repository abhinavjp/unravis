# Blackbox "What to record": per-check picker (design and recorder spec)

Owner ask 2026-12-04 (nachi): "We need a way that we can do checkboxes. Obviously, one query gives two, then it should be according to that. Dependent checkboxes should always be checked together... I want to choose but only what is possible... I need a way to customize the selection too."

Status: prototype only (`web/prototype/blackbox-status-PROTOTYPE.html`, design-gate Run 11). Nothing here is built. The recorder part is a **spec**; it waits for nachi's approval of the prototype and for the owner's go on any recorder change. No new collector or agent: every tick below maps to a check or counter that already exists.

## 1. What was there before (git archaeology)

Per-item ticks for SQL never existed, in the real wizard or in the prototype. The real SQL step (`web/src/components/blackboxWizard/StepSql.svelte`) shows the 13 Windows counters as one locked, ticked fold plus a three-way starting point (Standard, Everything, Deep) and one query-text tick on Deep. The Redis and MongoDB steps and the Record step do have per-item ticks, which is most likely what nachi remembers. The recorder cannot remove a check today: `sqlEnabledExtras` (`cmd/unravis-blackbox/sqlrunner.go`) takes the profile's extras plus `sql.extras`, which only add.

## 2. What the recorder can really do today

| Thing | Setting | Can be switched off alone? |
|---|---|---|
| 7 Standard checks | always on with the SQL service | no |
| 13 Windows counters | `collectors."sql.host".on` (all 13 or none) | no, only all or none |
| 16 Everything-tier extras: agdetail, conns, facts, factsdb, factscfg, grants, latches, locks, mem, memclerks, pendingio, perfctr, rg, trans, waiting, workers | `sql.profile` = everything (all) or `sql.extras` (add-only, max 64) | no: nothing can be taken away from a profile |
| qhash (Deep tier) | `sql.profile` = deep or `sql.extras` | no |
| qtext (Text tier) | `sql.queryText` honoured only with the Deep profile; `sql.queryTextMaxChars` | yes, it is a flag |

Cadences: base 15 s, demoted 60 s; perfctr 30 s; qhash 5 min; facts once a day. Every extra needs View server state; a check the login cannot read is skipped and the others keep recording. The SQL service reads the profile at start, so a change goes through apply-and-restart.

## 3. The model: one tick per query

Research (settings screens with dependent options, tri-state parent patterns, accessible tooltips) points to one consistent rule: **the tick is the unit that can really be switched, and a tick never splits something that comes from one query.**

- **(a) Merge.** One query that gives several figures is one row. The row lists the figures in a "What is recorded" fold and says "These come from one query, so they are ticked together." Example: "SQL Server and Windows memory" is one tick for 8 figures; "Tasks waiting right now" is one tick for 4. Nobody can tick half a query, so dependent figures never get out of step.
- **(b) Linked ticks** only for a need between two different queries: Query text needs Heaviest queries (the text is looked up per query fingerprint); Redis "Slow command first argument" needs Slow commands. The row shows a "Needs <name>" tag. Ticking the dependent also ticks the parent ("Also ticked Heaviest queries, which it needs."). Unticking the parent unticks the dependent ("Also unticked Query text, which needs it."). The message is written in a status line that screen readers announce, so it works on keyboard and touch. No hover-only tooltips.
- **(c) Parent with mixed state** only where items are truly independent: the 13 Windows counters (read one at a time from Windows). A parent tick sets all 13, shows the mixed state when some are on, "n of 13", and a "Choose counters" fold with Tick all / Untick all.

Why not (c) everywhere: a parent tick that shows "mixed" for a single query would invite a choice the recorder cannot make. Why not (b) everywhere: linked ticks that tick each other are surprising; merging removes the surprise.

### Groups and cost

Rows sit under plain theme headings (the same on every screen): Windows counters; Waiting and blocking; Memory; Sessions and work; Disk and availability; Server facts; Heaviest queries. Each row shows a cost word: **Light** (reads a small view every 15 s to 1 minute), **Medium** (locks, bigger view), **Heavier** (Heaviest queries and Query text scan the plan cache every 5 minutes; the text one is the heaviest and is off unless ticked). The cost line under the starting point is arithmetic only: "13 of 13 Windows counters. 7 always-on checks. 14 extra checks. Load: Medium." Load is the heaviest ticked class. It is not a measurement; measured footprint comes with the build (rule: footprint negligible, measured per collector).

### Starting points and Custom

Standard (13 counters, no extras) / Everything (adds 14 extra checks, all read only) / Deep (adds Heaviest queries) / Custom. Any tick that differs from the three sets switches to Custom ("Custom, based on Everything: 1 change"); ticking back to a set switches the label back. "Reset to <starting point>" undoes edits. Query text stays off in every starting point.

Named user presets ("save this selection as ...") are not in the prototype; they are a later item (BBCK-9) so the first build stays small and the recorder keeps one source of truth.

### Same component in the wizard and Open status

One Svelte component pair (`CheckPicker` for the groups, `StartingPoint` for the radios) used by the Place Blackbox wizard SQL step and the Open status SQL panel. The Record step and the Redis and MongoDB panels use the same row, tag and tie rule. The wizard and the panel call one pure model (`web/src/lib/blackboxChecks.ts`: groups, cost, ties, presets, sums), so a test can prove the two screens never disagree.

## 4. Recorder spec (not built)

New optional settings in `blackbox.json` (`internal/blackbox/config.go`, `SQLConfig`):

```json
"sql": {
  "profile": "standard",
  "checks": ["locks", "waiting", "mem"],
  "hostCounters": ["batchRequestsPerSec", "userConnections"],
  "queryText": false,
  "queryTextMaxChars": 1000
}
```

- `sql.checks`: an explicit allow-list of extra check ids. Same id regex `^[a-z][A-Za-z0-9]{0,31}$`, at most 32, no duplicates, unknown ids ignored by the service. **When present it replaces the profile's extras.** The 7 Standard checks stay on. A check added to the recorder later never switches on by itself (it is not in anyone's list).
- `sql.hostCounters`: the field part of each `sqlHost.<field>` the recorder reads (for example `lockWaitsPerSec`). Absent means all 13. An empty list means none (equal to today's `collectors."sql.host".on = false`). Unknown names are ignored. `GroupDeps` carries the list so only the chosen PDH paths are built (to confirm in `internal/blackbox/sqlhost*.go`).
- `sql.queryText` is honoured when the Heaviest queries check (`qhash`) is in the effective set AND the flag is set, not only for the Deep profile. This widens a gate that exists to protect statement text. **Security review needed (Opus, per the repo rule).** The text still goes through `querytext.Scrub`, the three send gates in `conn.go` and the size cap; none of that changes. If the review says no, the wizard keeps Query text on the Deep starting point only.
- Apply path: the same apply-and-restart as the profile; the UI says so before saving. The auto-check-then-save rule is the existing one (a rejected sign-in blocks, an unreachable server offers Save anyway).

### Migration and compatibility

- Absent keys behave exactly as today. Existing Blackboxes keep recording the same 13 counters and the same set for their profile. **No data migration.**
- The wizard writes the new keys only for Custom. Standard, Everything and Deep keep writing `sql.profile` only, so an older recorder still loads the file.
- **Risk:** `LoadConfig` decodes with `DisallowUnknownFields` (`internal/blackbox/config.go:530`), so an older recorder rejects a config that has `sql.checks` or `sql.hostCounters`. The write must be gated on the recorder's version or capability (the recorder reports it in its status; the web already compares versions for update checks). A Custom selection on an older recorder shows "Needs a newer recorder" and offers Update, not a failed save.

### Footprint

Fewer ticked checks means fewer statements and fewer PDH paths, never more. The Custom load is at most the Everything load. Tests to add with the build: (1) N effective checks send exactly N statements per due tick; (2) the host allow-list builds exactly the chosen PDH paths; (3) an absent `sql.checks` and `sql.hostCounters` yields the byte-identical set of today for each profile; (4) a Custom set with every extra equals Everything. Measured numbers (CPU, memory, bytes written per hour) are recorded per area with the build.

## 5. Other areas

- **Redis**: `slowArgs` is gated today as disabled while Slow commands is off. The new rule ties it instead (tick pulls Slow commands in; unticking Slow commands unticks it).
- **MongoDB** and **Recorder** (Record step): same row, tag, Custom and Reset; no dependent pairs today.
- **Disk space, Gaps, Time zone, Files**: nothing to choose (no multi-item selection); they keep their numbers.

## 6. Entry points: UI, CLI, MCP, Code Mode ship together

Owner rule 2026-12-04 and the parity rule (PR 657): every capability in the Open status and What to record work ships with a named command-line command, MCP tool and Code Mode function, each with full `--help` text, MCP tool descriptions, typed Code Mode docs and JSON output, and entries in `docs/ui/entrypoints.json` and the capability manifest (Connect-an-AI list). Tests fail on drift. No partial group.

| Capability | CLI | MCP tool | Code Mode |
|---|---|---|---|
| Blackbox status per area (cards) | `unravis blackbox status --area` | `blackbox_get_status` (area filter) | `blackbox.status(area)` |
| Check connection per database | `unravis blackbox check sql\|redis\|mongo` | `blackbox_check_connection` | `blackbox.check(kind)` |
| List, choose, save connections (names only, no passwords) | `unravis connections list\|save\|forget` | `connections_list`, `connections_save` | `connections.list()`, `connections.save()` |
| List recordable items per area with groups and dependencies | `unravis blackbox items --area` | `blackbox_list_items` | `blackbox.items(area)` |
| Get and set what an area records (starting points, per-check ticks, counters) | `unravis blackbox record get\|set --area` | `blackbox_get_record`, `blackbox_set_record` | `blackbox.record.get/set` |
| Apply with the same auto-check-then-save rule | `unravis blackbox record apply` | `blackbox_apply_record` | `blackbox.record.apply()` |
| Idempotent fix script for a failed check | `unravis blackbox fix-script --kind` | `blackbox_get_fix_script` | `blackbox.fixScript(kind)` |

Names above are proposals; the build confirms them against the existing `blackbox status|series|events` family (BL-961). Passwords never appear in any output or argument echo.

## 7. Open points

- Confirm the PDH counter names and a live read of each check on a real SQL Server (marked UNVERIFIED in the code today).
- Confirm that `qtext` really needs `qhash` rows (the text is looked up per query hash; the tie follows that).
- Security review of the widened `sql.queryText` gate.
- nachi's OK on the prototype before any build.

## Flow continuity (nachi, 4 Dec)

After any save or connect, the next step must show what happens next and let the person finish without going back to the card list. In the prototype, Save on SQL, Redis or MongoDB lands on that area with a "Saved. Next: choose what to record." line, the What to record panel already open (Recommended on first setup, the saved selection on a change), and one primary Done. A Redis connection saved from the Case screen offers "Use it for recording", which opens the Redis connection with the new one picked and ends in the same Done step. The real Place Blackbox wizard already has its Record step right after the SQL step, so keep that order. Real-build work is BBCK-10; the Playwright flow spec counts clicks per area (0 extra to reach the choice, 1 to finish, no card list in between).
