# BL-1006 decisions for you

These are the questions only you can answer: they change what you see or can do, or are hard to undo. Layout, wording, where the button sits and the empty and error looks wait for the prototype (BL-1011) and are listed at the end. The recommendations are mine; none is decided until you say so.

**How to answer.** Reply in chat, for example `BL-1006 D-1 A`, or `BL-1006 all recommended`. You do not need a message id or a date: the step called Forge clarify copies your answer into this file and records the time. Until you answer, `Status: open` stays and the work is built for my recommendation (what that means for each question is in its last line).

**Two kinds of question.** `Kind: Choice` changes what you see or can do, or is hard to undo. `Kind: Confirm` is a technical default you can accept with "go ahead".

**Words used here.** **RC Agent** = the AI agent that investigates the Live servers. **The requirements document** = the RC Agent team's requirements document (a PDF); it numbers its requirements R1, R2 and so on, and "R6" is requirement 6 (connect about 30 Live audit databases). **BL-1011** = the one meeting where you look at every new screen prototype and approve it. **Source** = one database and collection. **Saved connection** = a saved login to a MongoDB server (limit 40). **Saved source** = a source kept in the list but not open yet (limit 64; at most 8 are open at once). **JSON** = a plain text file with braces and quotes; the command line reads only that. **The key keeper** = the Unravis service that holds saved passwords.

## D-1: What "requirement 6 done" means when only 8 sources can be open

Kind: Choice

**Question.** Requirement 6 says "the RC Agent's list of sources shows every Live database". About 30 sources will be saved, but Unravis keeps at most 8 open at once, and a bulk Save opens none. So that list shows at most 8, and requirement 6 cannot be true as written. Not checked yet: whether the agent's list tool also shows saved but closed sources; I check that by reading the code before the live proof.

| Option | What you see | Cost |
|---|---|---|
| A (recommended) | The screen says "30 saved, 8 open at a time". The RC Agent reaches all 30 once each is allowed for the AI agent (BL-1007: the "AI-readable" setting an administrator turns on per saved connection), which does not need the source open. The wording of requirement 6 in the status table becomes "saved and readable by the agent". | None in code. 30 allow steps are needed (see BL-1007 D-2 and D-3). |
| B | A "Choose the 8 to open" step on the same screen after Save. | New screen work; the cap stays. Does not help the RC Agent, which reads unattended. |

Considered and ruled out: raising the 8-open cap (it touches the audit store, the key keeper's seat limit and every chart that fans out per source: high risk, a different item).

**Recommendation: A**, and say the sentence on the screen. B can be asked for later.

Blocks: only the wording of requirement 6 in the refreshed status table and one live-proof check (P-07 step 7). The build is not held.
You will need to: tell the RC Agent team that requirement 6 now means "every Live database is saved and the agent may read it", not "every Live database is in the agent's list of open sources". Unravis does not send this message for you. Answer this together with BL-1007 D-2 and D-3, because the 30 allow steps are part of A.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built (the screen shows "30 saved, 8 open at a time"); the wording of requirement 6 stays as the RC Agent team wrote it, and the live-proof check of that sentence is held until you answer.

## D-2: List format and starting point

Kind: Confirm

**Question.** Take only JSON, the same plain text file the command line reads, with "Download an example" and "Start from my saved connections" on the screen (A, recommended), or also accept pasted CSV from a spreadsheet (B, which needs a second reader, a command-line twin and its own item)?

Blocks: what the screen accepts as a list; with A no CSV code is written (P-02, P-03). Where "paste or choose a file" sits waits for the prototype.
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; JSON only.

## D-3: When some rows are refused, may Save still go ahead?

Kind: Choice

**Question.** The command line already saves the valid entries and reports the rest ("one bad entry never stops the others"). Should the screen do the same?

| Option | What you see |
|---|---|
| A (recommended) | Save is on whenever at least one row would be saved. The button says the numbers: "Save 27, skip 3". Skipped rows stay listed with their reason. Same as the command line, so the screen and the command never disagree. |
| B | Save stays off until every row passes. Safer feeling, but one typo among 30 blocks all and the command line behaves differently. |

**Recommendation: A.** The whole-file refusals (a password-like field, not valid JSON, an empty list, over 100 entries, over 256 KiB) are not a choice: they stay.

Blocks: the words on the Save button and one screen test (P-03, P-05).
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; changing to B later is a small screen change.

## D-4: Taking a whole Save back

Kind: Choice

**Question.** Today a saved source that is not open yet has no remove button. If you press Save on a wrong list of 27 rows, you can take the sources away only by starting tracing and removing each open source with its cross (at most 8 open at once), or by forgetting the saved connection (that removes all its sources). Do we build a way to remove saved sources one by one or all at once?

| Option | What you see | Cost |
|---|---|---|
| A (recommended) | No new control now. After Save the screen says plainly how a source is taken away today and that a second Save of the same list changes nothing; "Copy results" lists exactly what was saved. | None in code. A wrong Save of 27 is slow to undo. |
| B | A new "Remove saved source" control (and a command-line twin). | A new write door: new route, review and tests. A separate item; it is not built in this one. |

**Recommendation: A** now; ask for B as its own item if a wrong Save happens in real use.

Blocks: only the wording of the sentence shown after Save (P-03 copy).
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; there is no remove control and the screen says how a source is taken away today.

## Prototype approval (BL-1011)

This is a step, not a question with options. The factory records your approval; the build packets check it.

You will need to: in the BL-1011 meeting, look at the bulk add prototype (made by P-01) and say "approved" or what to change. Until you do, the route and screen packets (P-08, P-02 to P-05) are not built, and nothing in this item ships in rc.85.

If you do not answer: nothing from this item beyond the prototype is built; bulk add stays command-line only (`unravis sources import-list`).

## Waits for prototype (BL-1011)

- Where the entry point lives (Connections page button, Connections drawer, Add data tab) and the click path from home.
- Paste box and file picker together or one first; size of the box; drag-and-drop.
- Result table design at 30 rows (grouping by status, sticky counts line, filter "show only problems").
- Exact wording of the 8-open sentence, of each status, of the secret-refusal message (with its line number), of the too-long-list message (with the count), of the "could not tell if it saved" message, and of the "how to take a saved source away" sentence (first-time reader, `docs/prototypes/KNOWN-CONFUSIONS.md`).
- What happens after Save (stay on the table; a "Start tracing" button or not).
- Keyboard order and the 390 px layout.
