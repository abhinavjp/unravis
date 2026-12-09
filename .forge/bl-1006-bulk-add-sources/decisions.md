# BL-1006 decisions for you

These are the questions only you can answer: they change what you see or can do, or are hard to undo. Layout, wording, where the button sits and the empty and error looks wait for the prototype (BL-1011) and are listed at the end. The recommendations are mine; none is decided until you say so.

**How to answer.** Reply in chat, for example `BL-1006 D-1 A`, or `BL-1006 all recommended`. You do not need a message id or a date: the step called Forge clarify copies your answer into this file and records the time. Until you answer, `Status: open` stays and the work is built for my recommendation (what that means for each question is in its last line).

**Two kinds of question.** `Kind: Choice` changes what you see or can do, or is hard to undo. `Kind: Confirm` is a technical default you can accept with "go ahead".

**Words used here.** **RC Agent** = the AI agent that investigates the Live servers. **The requirements document** = the RC Agent team's requirements document (a PDF); it numbers its requirements R1, R2 and so on, and "R6" is requirement 6 (connect about 30 Live audit databases). **BL-1011** = the one meeting where you look at every new screen prototype and approve it. **Source** = one database and collection. **Saved connection** = a saved login to a MongoDB server (limit 40). **Saved source** = a source kept in the list but not open yet (limit 64; at most 8 are open at once). **JSON** = a plain text file with braces and quotes; the command line reads only that. **The key keeper** = the Unravis service that holds saved passwords.

## D-1: What "requirement 6 done" means when only 8 sources can be open

Kind: Choice
Status: answered (2026-12-08), custom answer.

**Question (as asked).** Requirement 6 says "the RC Agent's list of sources shows every Live database". About 30 sources will be saved, but Unravis keeps at most 8 open at once, and a bulk Save opens none. Option A said "30 saved, 8 open at a time" and rewrote requirement 6 as "saved and readable by the agent". Option B was a "Choose the 8 to open" step on the screen.

Your answer: CUSTOM (not A, not B) Status: answered (2026-12-08).
Owner answer (2026-12-08): The RC Agent must be able to read ALL the saved sources it needs. Unravis manages the "8 open at a time" cap itself, and the CLI, MCP and Code mode help text must explain it. The "8" is the number of saved database sources that can be open at once (a source count).
Owner's words: "If 8 means sources, then no... Let RC agent read all the sources it needs but you need to manage it smartly and also add proper help in cli, mcp and code mode. If it is something else, then explain t..." (the rest of his sentence was cut off in the copy we have; it asks for an explanation if 8 means something other than sources).
What changed: Option A's wording ("30 saved, 8 open at a time" as the meaning of requirement 6) is dropped, and so is B. New packets P-09 to P-12 build a source manager and its help; P-01, P-02, P-03, P-04 and P-07 wording changed. See REPLAN-2026-12-08.md.

**What the answer means in plain words.**
- The RC Agent asks for any saved source it is allowed to read. If that source is closed, Unravis opens it when the agent asks.
- At most 8 stay open. When a ninth is needed, Unravis closes the one used longest ago, then opens the new one. An agent read is never refused because of the cap.
- If a source is slow to open or to read, the agent's read waits in a queue. There is no time limit that fails it (`docs/blackbox/LOAD-NOT-DURATION.md`: limit our own load, not server time).
- The agent can see which saved sources exist, whether each is open now or opens when read, and the CLI, MCP and Code mode help text says all this in plain words.
- Raising the 8-open cap itself stays out (it touches the audit store, the key keeper's seat limit and every chart that fans out per source).

**Still to explain to the owner (his own request).** What exactly does the cap protect? The code has two uses of the same number 8: how many sources may be open at once (`internal/audit/models.go:13` and `internal/keeper/auditrepo.go:219`), and how many sources one question may name (`internal/audit/query.go:11`, `rollup.go:71`, `patterns_run.go:39`). The manager deals only with the first. Why the cap was set to 8 is UNVERIFIED (no comment gives a reason; `grep -rn "MaxSources" internal/audit/models.go` shows the constant only). Answer to be written in plain words in the replan note; see "Questions for the owner".

Blocks: the new packets P-09 to P-12 and the wording of requirement 6 in the refreshed status table. Nothing waits for another answer.
You will need to: tell the RC Agent team that requirement 6 now means "the agent can read every saved Live database it needs; Unravis opens and closes them as needed". Unravis does not send this message for you.
If you do not answer: not applicable, answered.

## D-2: List format and starting point

Kind: Confirm
Status: answered (2026-12-08), moot.
Owner answer (2026-12-08): Moot: the screen is dropped (D-5, answer C). The command line and the route read JSON only.
What changed: nothing to build for the screen; the route and text mode (P-02) stay JSON only, as built for option A.

**Question.** Take only JSON, the same plain text file the command line reads, with "Download an example" and "Start from my saved connections" on the screen (A, recommended), or also accept pasted CSV from a spreadsheet (B, which needs a second reader, a command-line twin and its own item)?

Blocks: what the screen accepts as a list; with A no CSV code is written (P-02, P-03). Where "paste or choose a file" sits waits for the prototype.
You will need to: nothing.
Your answer: (none needed, moot since 2026-12-08)
If you do not answer: A is built; JSON only.

## D-3: When some rows are refused, may Save still go ahead?

Kind: Choice
Status: answered (2026-12-08), moot.
Owner answer (2026-12-08): Moot: there is no Save button (D-5, answer C). The command line keeps saving the valid entries and reporting the rest.
What changed: no screen wording or screen test to write (P-03, P-05 are held).

**Question.** The command line already saves the valid entries and reports the rest ("one bad entry never stops the others"). Should the screen do the same?

| Option | What you see |
|---|---|
| A (recommended) | Save is on whenever at least one row would be saved. The button says the numbers: "Save 27, skip 3". Skipped rows stay listed with their reason. Same as the command line, so the screen and the command never disagree. |
| B | Save stays off until every row passes. Safer feeling, but one typo among 30 blocks all and the command line behaves differently. |

**Recommendation: A.** The whole-file refusals (a password-like field, not valid JSON, an empty list, over 100 entries, over 256 KiB) are not a choice: they stay.

Blocks: the words on the Save button and one screen test (P-03, P-05).
You will need to: nothing.
Your answer: (none needed, moot since 2026-12-08)
If you do not answer: A is built; changing to B later is a small screen change.

## D-4: Taking a whole Save back

Kind: Choice
Status: answered (2026-12-08), moot.
Owner answer (2026-12-08): Moot: there is no screen sentence to word (D-5, answer C). Removing saved sources stays out of this item, as in option A.
What changed: no screen copy to write (P-03 is held).

**Question.** Today a saved source that is not open yet has no remove button. If you press Save on a wrong list of 27 rows, you can take the sources away only by starting tracing and removing each open source with its cross (at most 8 open at once), or by forgetting the saved connection (that removes all its sources). Do we build a way to remove saved sources one by one or all at once?

| Option | What you see | Cost |
|---|---|---|
| A (recommended) | No new control now. After Save the screen says plainly how a source is taken away today and that a second Save of the same list changes nothing; "Copy results" lists exactly what was saved. | None in code. A wrong Save of 27 is slow to undo. |
| B | A new "Remove saved source" control (and a command-line twin). | A new write door: new route, review and tests. A separate item; it is not built in this one. |

**Recommendation: A** now; ask for B as its own item if a wrong Save happens in real use.

Blocks: only the wording of the sentence shown after Save (P-03 copy).
You will need to: nothing.
Your answer: (none needed, moot since 2026-12-08)
If you do not answer: A is built; there is no remove control and the screen says how a source is taken away today.

## D-5: Is there a Bulk add screen? (wizard id BL1006-USE)

Kind: Choice
Status: answered (2026-12-08).

**Question (as asked in wizard round 4).** Build a Bulk add screen for adding about 30 sources, or is the command line (`unravis sources import-list`) enough?

Owner answer (2026-12-08): C. No Bulk add screen: the command line is enough. (nachi, own message, 8 Dec 2026 18:23 UTC, wizard round 4.) The "where does the screen live" question is moot.
What changed: the Bulk add screen and its prototype are dropped: P-01, P-03, P-04 and P-05 are held and not built. Kept: the route and text mode (P-02), the file error detail (P-08), the source manager with the smart 8-open handling (P-09), the agent listing saved sources (P-10), the help for the open cap in CLI, MCP and Code Mode (P-11), the evals (P-12), the Opus security review (P-06, no longer covering a screen) and the live proof on the owner PC (P-07, now the command line path). D-2, D-3 and D-4 are moot.

Blocks: nothing.
You will need to: nothing.
If you do not answer: not applicable, answered.

## Prototype approval (BL-1011)

**Moot since 2026-12-08 (D-5, answer C): the Bulk add screen and its prototype (P-01) are dropped. Nothing of this item goes to the BL-1011 round.** The text below is kept for reference.

This is a step, not a question with options. The factory records your approval; the build packets check it.

You will need to: in the BL-1011 meeting, look at the bulk add prototype (made by P-01) and say "approved" or what to change. Until you do, the route and screen packets (P-08, P-02 to P-05) are not built, and nothing in this item ships in rc.85.

If you do not answer: nothing from this item beyond the prototype is built; bulk add stays command-line only (`unravis sources import-list`).

## Waits for prototype (BL-1011)

**Moot since 2026-12-08 (D-5, answer C): there is no screen.** The list below is kept for reference.

- Where the entry point lives (Connections page button, Connections drawer, Add data tab) and the click path from home.
- Paste box and file picker together or one first; size of the box; drag-and-drop.
- Result table design at 30 rows (grouping by status, sticky counts line, filter "show only problems").
- Exact wording of the 8-open sentence, of each status, of the secret-refusal message (with its line number), of the too-long-list message (with the count), of the "could not tell if it saved" message, and of the "how to take a saved source away" sentence (first-time reader, `docs/prototypes/KNOWN-CONFUSIONS.md`).
- What happens after Save (stay on the table; a "Start tracing" button or not).
- Keyboard order and the 390 px layout.
