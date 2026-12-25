# Contract: blackbox-charts-sqlchecks

Prototype file: `web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html`; specification `docs/prototypes/blackbox-charts-sqlchecks/SPEC.md`
Approved by nachi: 24 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAcPBq7vSabmcHt7Tna9Aprtu), decisions D-1 to D-4 as drafted. Backlog: BL-1330.

Container: the existing Blackbox Charts pop-up (`dialog.bbc`). The five cards stand in its scrolling body, after the other SQL Server and web charts. They are read-only and add no counter to the picker.

| Component | Widget type | Notes |
|---|---|---|
| Card | `section` with `h3`, "?" and a status line | `[data-testid="bb-sqlcheck"][data-card="cpu|backups|checks|jobs|queryStore"]`, `data-tone` good, warn, bad or idle. |
| Status line | Tone bar, icon, headline, one sentence | The server decides the state and the tone (`internal/blackbox/sqlcheckcards.go`); the words are in `web/src/lib/copy/blackboxSqlChecksCopy.ts`. |
| Processor drawing | Three lines and a key | A hole in the readings breaks the line. |
| Figures | 2 to 4 boxes | Backups, consistency checks, jobs. |
| Table | Real `table`, scrolls inside the card | The latest reading inside the chosen range, never a mix of readings. |
| Not ticked | "Open What to record" | Query Store has the command instead. |
| No permission | "Show how to fix it" | Opens the script to run. Unravis never runs it. |

Key states: `[data-state="problems|fine|off|rights|empty"]` of the prototype toolbar, dark and light, 1440 and 390, This PC and another server.

Owner rules: D-1 red without a full backup in 35 days, amber when the log backup is older than 24 hours. D-2 amber when never checked or older than 14 days. D-3 amber at 70% or more for 10 minutes. D-4 amber when one plan of a query runs at least 4 times longer than another.

Deviations (all seven approved by nachi on 24 Dec 2026, cmsg_01VVUHoHEyyvssnDwyqE3iAcJpqSkfRW2bTmhP9MGK4ceR):
1. "Open What to record" is hidden on another server: that server's settings cannot be opened from here.
2. "Show how to fix it" opens a script box in the card with Copy, and the button then reads "Hide how to fix it". The prototype button does nothing.
3. States the prototype does not have: SQL Server refused the sign-in; stopped after 10 failures; failing and trying again; not available on this SQL Server; Query Store on in no database; nothing known (an older recorder); no user database.
4. A range shorter than the hour between two readings says "No reading in this range" instead of "No reading yet".
5. The recorder keeps the 20 longest plans of a database. When the faster plan is not among them the card says "at least N times longer", or says that the two were not compared.
6. A job that runs for 2 hours or more is amber. The prototype shows 2 h 10 m in amber; the limit itself was not one of the decisions.
7. On Linux SQL Server does not report the shares of other programs and idle, so those lines are absent.
