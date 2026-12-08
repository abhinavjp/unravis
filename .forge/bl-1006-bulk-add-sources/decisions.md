# BL-1006 decisions for the owner

Only things that change what he sees or can do, or are costly to reverse. Layout, wording, where the button sits and the empty and error looks wait for the prototype (BL-1011), listed at the end.

## D-1 What "R6 done" means when only 8 sources can be open

**Question.** R6 says "Done when: `audit_list_sources` returns every Live environment". About 30 sources will be saved, but the app holds at most 8 open at once (`internal/audit/models.go:13`, `internal/keeper/auditrepo.go:219`), and a bulk save opens nothing. So after the bulk add, the open-source list shows at most 8 (list tool behaviour `UNVERIFIED`, see context finding 2).

| Option | What he sees | Cost |
|---|---|---|
| A (recommended) | The screen says "30 saved, 8 open at a time". The RC Agent reaches all 30 through `ops_live` after each source is marked AI-readable (BL-1007), which does not need the source open. R6's wording in the status table is changed to "saved and AI-readable", agreed with the RC Agent team. | None in code. Needs his agreement and the RC Agent team's. 30 marks are needed (see BL-1007 D-3). |
| B | A "Choose the 8 to open" step on the same screen after Save. | New screen work; the cap stays. Does not help the RC Agent, which reads unattended. |
| C | Raise the 8-open cap. | Touches the audit repository, the keeper seat limit and every chart that fans out per source. High risk, high footprint, a different item. Not recommended now. |

**Recommendation.** A, and say the sentence on the screen. B can be asked for later. **Blocks:** the Done-when line of R6 in the refreshed status table; the live-proof step in P-06 (what to check). Does not block the build.

## D-2 List format and starting point

**Question.** The CLI takes JSON only. A first-time investigator may not write JSON.

| Option | What he sees | Cost |
|---|---|---|
| A (recommended) | JSON only (same as the CLI). The screen offers "Download an example" and "Start from my saved connections", which writes a valid starter file with each saved connection's name filled in. | Small. Keeps one format and one parser; the CLI twin stays exact. |
| B | Also paste a spreadsheet table or CSV. | New parser, and a CLI twin (`--format csv`) is needed for parity, or the screen does something the CLI cannot. Header cells like `password` would need the same whole-file refusal. Separate item. |

**Recommendation.** A. **Blocks:** P-02 request shape and P-03 (no CSV code). Layout of "paste or choose a file" waits for the prototype.

## D-3 When some rows are refused, may Save still go ahead?

**Question.** The CLI saves the valid entries and reports the rest ("one bad entry never stops the others"). Some products stop until every row is fixed (Entra: "you must fix them before you can submit the job"; Bitwarden rejects the whole import).

| Option | What he sees |
|---|---|
| A (recommended) | Save is on whenever at least one row would be saved. The button says the numbers: "Save 27, skip 3". Skipped rows stay listed with their reason. Same as the CLI, so the screen and the command never disagree. |
| B | Save stays off until every row passes. Safer feeling, but one typo among 30 blocks all and the CLI behaves differently. |

**Recommendation.** A. The whole-file refusals (secret-like field, not valid JSON, empty, over 100 entries, over 256 KiB) are not a choice: they stay. **Blocks:** copy of the Save button and the e2e title `UIT-BL1006-03`.

## Waits for prototype (BL-1011)

- Where the entry point lives (Connections page button, Connections drawer, Add data tab) and the click path from home.
- Paste box and file picker together or one first; size of the box; drag-and-drop.
- Result table design at 30 rows (grouping by status, sticky counts line, filter "show only problems").
- Exact wording of the 8-open sentence, of each status, and of the secret-refusal message (first-time reader, `docs/prototypes/KNOWN-CONFUSIONS.md`).
- What happens after Save (stay on the table; a "Start tracing" button or not).
- Keyboard order and the 390 px layout.
