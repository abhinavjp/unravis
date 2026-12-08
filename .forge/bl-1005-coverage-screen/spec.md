# BL-1005 spec: Blackbox coverage screen

Recommendations D-1 A, D-2 A and D-3 A are assumed below. If the owner picks differently, the REQs marked `[D-n]` change; the rest hold.

## Vocabulary (binding: these words are the contract)

Data types (the `type` value): `host_metrics`, `processes`, `events`, `sql`, `iis_log`, `queue`, `services`.

Type classes (how staleness is judged):
- heartbeat: `host_metrics`. Its newest record is the recorder's own newest sample.
- sparse: `events` (and crash dumps inside it). Written only when something happened.
- steady: `processes`, `sql`, `iis_log`, `queue`, `services`. Written each round while that collector is on.

Status words (one per row; `status` value, then the plain label the screen shows):

| `status` | Label | Meaning |
|---|---|---|
| `recording` | Recording | Fresh: the type's newest record is within 5 minutes of now (heartbeat type) or within 5 minutes of the heartbeat (steady type). |
| `behind` | Behind | Steady type: the recorder is alive but this type's newest record is more than 5 minutes older than the heartbeat. Shows how far behind. |
| `quiet` | Quiet | Sparse type, recorder alive, no new record lately. Normal for events. |
| `stopped` | Stopped | The heartbeat itself is more than 5 minutes old: the whole Blackbox is not recording. Every row reads `stopped`. |
| `not-recorded` | Not recorded | The read worked and this type has no record in the window (and the read was not cut short). |
| `not-allowed` | Not allowed | SQL only: verdict is `too-many-rights`, `needs-grant` or `denied`; the SQL row says which. |
| `cannot-tell` | Cannot tell | The read was cut short, or a remote recorder cannot report the reason; the row says why. |

`stale` (existing boolean) stays: true for `stopped`, `behind`, `not-recorded`, `cannot-tell`, `not-allowed`; false for `recording`, `quiet`.

## Status precedence (binding; first matching rule wins, per row)

0. No heartbeat in the 24 hour read: use the recorder's own `lastSample` fact as the heartbeat. If that is also unknown: every row is `cannot-tell` when the read was cut short, else `not-recorded`.
1. Heartbeat older than 5 minutes: `stopped` (every row, whatever its own records or SQL verdict; the `sql` object still carries the verdict).
2. Read cut short and this type has no record: `cannot-tell`.
3. SQL row with verdict `too-many-rights`, `needs-grant` or `denied`: `not-allowed`. Verdict `not-installed` or `not-recording` with no record: `not-recorded`. Verdict `not-reported` with no record: `cannot-tell`. A `ready` or `not-reported` verdict never overrides rules 5 and 6 when records exist.
4. No record in the window: sparse type `quiet`; steady type `not-recorded`.
5. Steady type whose newest record is more than 5 minutes older than the heartbeat: `behind`.
6. Otherwise: `recording` (heartbeat type, steady type, or a sparse type whose newest record is within 5 minutes of now); a sparse type with older records is `quiet`.

Item-level `stale`, `newest` and `lagSeconds` come from the heartbeat.

## Requirements

**REQ-001 (Goal 1, 2, D-1 A).** For every data type row the answer gives `status` and `say` (one fixed sentence of at most 160 characters, plain words, no jargon, no secret, no path) in addition to the existing fields (`type`, `recorded`, `first`, `last`, `lagSeconds`, `gaps`, `stale`). The row `say` is separate from `sql.say` (the existing fixed verdict sentences, some longer, frozen by P-01b). Testable: a table test over all status words checks `say` is non-empty, at most 160 characters, and free of the banned words in the copy lint.

**REQ-002 (Goal 2).** A heartbeat older than 5 minutes (`staleAfterSeconds`) makes every row `stopped` and `stale: true`. Exactly 5 minutes is not stale; 5 minutes 1 second is (existing boundary, `TestOpsCoverageStaleIsTrueAtTenMinutesAndFalseAtOne`).

**REQ-003 (Goal 2, D-1 A).** With a fresh heartbeat, a sparse type is never `stale` because of its own age. With records: `quiet` or `recording`. With none in the window: `not-recorded` is NOT used; the row is `quiet`, `recorded: false`, `say` names that the recorder cannot tell "nothing happened" from "not collected" for events. [D-1]

**REQ-004 (Goal 2, D-1 A).** With a fresh heartbeat, a steady type whose newest record is more than 5 minutes older than the heartbeat is `behind` and `stale: true`; the row carries `behindHostSeconds`. A steady type with no record in the window is `not-recorded`. [D-1]

**REQ-005 (Goal 3, D-2 A).** The DETAIL answer (one Blackbox, `id` or `host` given; the `ops coverage` answer; the app route) carries one row per type in the fixed order `host_metrics`, `processes`, `events`, `sql`, `iis_log`, `queue`, `services`, whether or not it was recorded. `host_metrics` is always first (callers that read `dataTypes[0]` stay correct). The OVERVIEW answer (every saved Blackbox, read from the list alone, no recording read) keeps today's shape: the host row, plus the sql row when SQL is switched on. It judges those rows by the same rules and adds no other row, so a healthy recorder is never shown as stale there. [D-2]

**REQ-006 (Goal 3).** Every series group name the recorder can emit maps to exactly one type, by one table in one place: `iisLog` to `iis_log`, `http` to `queue`, the service state group to `services`, every other host counter group to `host_metrics`, and so on. A test lists every name in `groupPresent` (`internal/clioffline/blackbox_window.go:82`) and `bbSeriesGroupNames` (`internal/mcp/blackbox.go:49`) and fails when one has no mapping decision. The ops reader, the MCP code and the screen all use that one table.

**REQ-007 (Goal 4).** The SQL row's `status` follows the precedence list (rule 3) from the existing SQL verdict (no new verdict): `not-allowed` for `too-many-rights`, `needs-grant`, `denied`; `not-recorded` or `cannot-tell` when there are no records and the verdict is `not-installed`/`not-recording` or `not-reported`; with records it is judged like any steady type. The `sql` object (verdict, state, code, failedAt, say, source) is unchanged. The `code` values `login-failed` and `permission` are shown as plain words next to a `needs-grant` verdict. `too-many-rights` means SQL recording stopped (`bbSQLSay`), so it is never described as "recording continues".

**REQ-008 (Goal 4, D-3 A).** The retention object (`keepDays`, `maxGB`, `bytes`, `earliest`, `targetFrom`, `limitedBy`) is shown once per Blackbox, not per type. `limitedBy` is shown in words: age ("kept for N days, as set"), size ("older records were removed to stay under N GB"), recording-started ("the recording began later than the keep window"), unknown ("this recorder does not say"). Per-type first is labelled as the first in the last 24 hours. [D-3]

**REQ-009 (Goal 1).** The CLI, MCP tool and Code mode function return, for the same input, a JSON that is identical to the screen's data (same shared code, same fields). The `ops coverage` reader returns the same type list, `status`, `say` and `stale` for a recording it reads from files. It has no `sql` verdict and no `retention` unless P-03 step 1 shows the manifest holds them; then it states a written reason in its help.

**REQ-010 (Goal 1).** The screen opens from (a) a "Coverage" button in the Blackbox status pop-up and (b) a link on the charts page. Both open the same view for the same Blackbox. The existing "Open charts" doorway of the pop-up stays (KNOWN-CONFUSIONS 2026-12-07). Reached by clicks from Home by a Playwright test.

**REQ-011 (Goal 5).** The screen shows the read time ("As of 14:02 UTC") and the window it covers ("last 24 hours") next to the table. All times are UTC, with the zone named. A time in the future reads as lag 0 (existing rule).

**REQ-012 (Goal 5).** A read that was cut short (`truncated`) says so above the table, and rows with no record read `cannot-tell`, not `not-recorded`.

**REQ-013 (Contract).** `docs/mcp/CHANGELOG.md` gets a new `## Contract N` section (newest first, N = `ContractVersion` + 1 at merge time) that says: new types, new fields `status`, `say`, `behindHostSeconds`, changed meaning of `stale` for events and processes, rows now always present. `ContractVersion` is bumped in the same change. `TestBL893ChangelogMatchesContract` passes.

**REQ-014 (Footprint).** No collector or recorder change. The screen and route make at most two series reads (24 hours and 10 minutes) per open and per manual refresh, count against the existing Blackbox read rate counter, and do not poll when closed. Budget: 2 reads per refresh; evidence is a counter test, not wall time (repo rule `docs/blackbox/LOAD-NOT-DURATION.md`).

**REQ-015 (Safety).** The answer and screen never hold a password, path, grant script text, connection string or event message text. Only closed words, counts and UTC times (existing no-secret test `TestBBCoverageAnswerHoldsNoSecretAndMatchesItsSchema`).

## States (screen)

| State | What the first-time reader sees |
|---|---|
| Loading | Skeleton rows, "Reading the recording...", the button disabled once. |
| Empty (no Blackbox saved) | One sentence and the "Add a Blackbox" button. Never a blank table. |
| Never recorded | Every row "Not recorded"; headline "This Blackbox has not recorded anything yet." |
| All fresh | Headline "Recording. Newest reading 12 seconds ago." One green line, table below. |
| Stopped | Headline "Stopped. The newest reading is 14 minutes old." Rows greyed with their last times kept visible. |
| One type behind | Headline names the type: "SQL is 22 minutes behind the rest." |
| SQL not allowed | SQL row "Not allowed" plus the fixed verdict sentence; no grant text, a pointer to the read-only check on the host. |
| Remote host, SQL `not-reported` | "This server's recorder cannot say why SQL is off. Run the read-only check on that host." |
| Error | The existing fixed error sentence of the Blackbox reads, with a Try again button. |
| Long (long names, many hosts) | Host name wraps; one host per screen (the pop-up's own Blackbox). |
| Many hosts | Not a list screen: opened per Blackbox; a host picker only if the prototype adds one. |
| Keyboard | Tab reaches Refresh, then the table (a real table with row and column headers), then Close; Esc closes and returns focus to the button that opened it (existing CoverageDrawer rule). |

## Plain-English copy rules

- Read `docs/prototypes/KNOWN-CONFUSIONS.md` first. Specifically: text budget (one in, one out), no jargon on the first screen, no inert buttons, do not drop a working feature.
- Words on screen: Recording, Behind, Quiet, Stopped, Not recorded, Not allowed, Cannot tell. Never: stale, lag, heartbeat, bucket, verdict, collector id. Under a "?" help: "Lag is how old the newest reading is."
- Say the number: "Behind by 22 minutes", not "Behind".
- "Not recorded" and "Not allowed" are never the same colour or blank; neither is shown as zero.
- Retention in words: "Keeps 30 days. Oldest reading: 8 Nov 2026 14:00 UTC." plus the `limitedBy` reason.
- Same wording through the CLI table (`unravis blackbox coverage`), whose lines come from `say`.
- Check messages, tooltips and empty states for a first-time investigator (project rule 2026-11-12).

## Non-goals

No alerts or e-mail; no change to retention or keep days; no SQL grant; no new collector; no per-type first-ever time (D-3 B); no central multi-host pull (BL-1010); no chart drawing on this screen.

## Traceability

REQ-001..004 Goal 2 and D-1; REQ-005 Goal 3 and D-2; REQ-006 Goal 3; REQ-007, 008 Goal 4 and D-3; REQ-009 Goal 1; REQ-010..012 Goal 1, 5; REQ-013 Contract rule (`docs/mcp/CHANGELOG.md:5`); REQ-014 footprint rule; REQ-015 `internal/mcp` no-secret tests.
