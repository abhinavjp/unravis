# BL-1007 decisions for you

These are the questions only you can answer: they change what you see or can do, what is stored, or are hard to undo. Layout, wording, placement and state looks wait for the prototype (BL-1011) and are listed at the end. The recommendations are mine; none is decided until you say so.

**How to answer.** Reply in chat, for example `BL-1007 D-1 A`, or `BL-1007 all recommended`. You do not need a message id or a date: the step called Forge clarify copies your answer into this file and records the time. Until you answer, `Status: open` stays and the work is built for my recommendation (what that means for each question is in its last line).

**Two kinds of question.** `Kind: Choice` changes what you see or can do, or is hard to undo. `Kind: Confirm` is a technical default you can accept with "go ahead".

**Answer together.** BL-1006 D-1 relies on D-2 and D-3 here (about 30 allow steps for about 30 sources), so answer those three together. D-3 only matters if you answer A on D-1.

**Words used here.** *Saved connection* = a saved login to a MongoDB server. *Allowed for the AI agent* = a setting kept by the key keeper that says one saved connection, one database and collection, and a chosen list of reads may be used by the AI agent. *Key keeper* = the Unravis background service on this PC that holds saved passwords and decides what the AI agent may read. *Administrator* = a Windows user who opened a terminal with "Run as administrator". *UAC* = the Windows pop-up "Do you want to allow this app to make changes?". *Change number* = a counter the key keeper adds one to each time its list of allowed connections changes. *RC Agent* = the AI agent that investigates the Live servers. *BL-1011* = the one meeting where you look at every new screen prototype and approve it.

## D-1: How "Let the AI agent read this" is switched on

Kind: Choice

**Question.** The backlog asks for "a clear switch". Only an administrator may turn it on, and the key keeper checks that (it refuses anyone whose terminal does not have administrator rights). The Unravis window does not have administrator rights. How should the window let you turn it on?

| Option | What you see | Cost and risk |
|---|---|---|
| A (recommended) | The card shows the state. "Let the AI agent read this" opens a short panel: pick the database, the collection and the reads, then "Copy the command". Three plain steps: open a terminal as administrator, paste, press "I ran it" to check. The screen then shows the new state read from the key keeper. There is no button in the window that changes the setting. | Smallest and safest. The AI agent cannot set it because nothing in the window can. One paste in a terminal instead of a switch. |
| B | A real switch: pressing it opens the Windows administrator prompt (UAC) and a helper with administrator rights changes the setting. | New code that starts a helper with administrator rights from a web request. A person at the keyboard must still approve the prompt, but any program that holds the window's session token could trigger a stray prompt. Needs an Opus security review and a rewrite of the test that today forbids it. A separate item. |

Considered and ruled out: running the whole window as administrator, because every route and every button would then carry administrator rights.

**Recommendation: A** now; B only if, after using A, you still want a switch.

Blocks: the design of the whole screen and everything built on it (P-02 to P-07).
You will need to (at the live proof, with A): open a terminal with "Run as administrator", paste the command the screen shows, and press "I ran it". Only you do this step; no AI and no builder runs it.
Your answer: B Status: answered (2026-12-08).
Owner answer (2026-12-08): B. A real switch: pressing it opens the Windows administrator prompt (UAC) and a helper with administrator rights changes the setting.
What changed: Per this file ("this plan is replaced, not edited, because B needs its own spec and an Opus security review"): the A-based packets P-01 to P-09 are held (superseded, not deleted), and new packets P-10 to P-20 build B: spec and helper design (P-10), Opus design review (P-11), new prototype (P-12), keeper read and read route (P-13), administrator helper (P-14), switch route and guard rewrite (P-15), web library and copy (P-16), screen (P-17), tests (P-18), Opus code review (P-19), live proof (P-20). Release rc.85 or later, never rc.84.
If you do not answer: A is built (a prepared command, no switch in the window). If you later choose B, this plan is replaced, not edited, because B needs its own spec and an Opus security review.

## D-2: Several databases on one saved connection
Note (2026-12-08): still open. It was written with BL-1006 D-1 A in mind (about 30 allow steps for 30 sources). BL-1006 D-1 is now answered differently, so the B spec packet (P-10) re-asks this if it still matters.

Kind: Choice

**Question.** One saved connection can allow only one database and collection (allowing again replaces the earlier choice). The bulk add (BL-1006) lets many sources share one saved connection. About 30 sources the AI agent may read, each on its own database of the same server, would need 30 separate saved connections (the limit is 40). Do you accept that?

| Option | What you see | Cost |
|---|---|---|
| A (recommended now) | The screen says it plainly: "One saved connection can let the agent read one database and collection. To let it read another on the same server, save a second connection." The bulk add (BL-1006) names a separate saved connection per source. | None in code. It costs you 30 saved connections for 30 sources (limit 40). |
| B | The key keeper's list lets each saved connection allow several database and collection pairs. | Changes how the key keeper stores the list (an older build then sets the stored list aside and allows nothing), and needs an Opus review. A separate later item (a rework of BL-990, the key keeper's read feature). |

**Recommendation: A.**

Blocks: the wording of the card and the live proof on your real connections (P-05, P-08).
You will need to: tell me whether your 30 sources are, or will be, on separate saved connections. I cannot see your saved list from here, so I cannot check this myself. If they are not, you save one connection per source before the live proof.
Your answer: ____ (type A or B in chat, plus the answer about your saved connections) . Status: open
If you do not answer: A is built (the card says one connection allows one database and collection); the live proof (P-08) is held until you tell me which saved connection and source to try.

## D-3: Allowing many connections at once
Note (2026-12-08): still open and no longer applies as written: it asked about a pasted block of commands, which is the A design. The B spec packet (P-10) asks the replacement question (one switch press for several connections or one at a time).

Kind: Confirm

**Question.** Only if you answered A on D-1: tick several saved connections and copy one block of commands to paste once into the administrator terminal (A, recommended; each line is still its own key keeper call with its own log line), or copy one connection at a time (B)?

Blocks: the panel design only (P-04, P-05).
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; ticking several is offered.

## D-4: What the audit line shows

Kind: Confirm

**Question.** Show "Allowed on 8 Dec 2026, 14:02 UTC (change 5)" and say the key keeper also logged which administrator did it (A, recommended), or also show the administrator's name (B, which needs a key keeper change and an Opus review)?

Blocks: nothing in the first wave.
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; the date and change number only, and the key keeper is not changed.

## D-5: What is ticked when the panel opens
Note (2026-12-08): still open and still applies (which of the eight reads are ticked when the panel opens).

Kind: Choice

**Question.** The eight reads the AI agent can be given are: analyze, requests, slowest, activity, breakdown, coverage, stats, rollup. Which are ticked when the panel opens?

| Option | What you see |
|---|---|
| A (recommended) | Nothing ticked. A shortcut "All eight" and one plain sentence per read. The administrator chooses. |
| B | All eight ticked. Faster, but a grant that is wider than the person thought. |

**Recommendation: A** (least privilege; the MCP specification advises minimal scopes, `research/E-bulk-import-and-access-marks-primary.md` 3.4).

Blocks: the words on the panel (P-04, P-05).
You will need to: before the live proof, tell me which of the eight reads the RC Agent needs, or ask the RC Agent team. I could not check this: their status table is not on this PC.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built (nothing ticked); the live proof (P-08) uses the reads you pick on the day.

## Waits for prototype (BL-1011)

- Where the state sits (a chip on each saved connection card, a panel, the source popover) and the click path from home.
- Exact words for the eight reads, for "who may", for "what the agent can read", and for the out-of-date and no-key-keeper states.
- How the three-step handoff looks, the "I ran it" check, and what the "Copy N commands" block looks like.
- What the list mark looks like (icon and word, never colour alone) and where else it appears (open sources list).
- Keyboard order, 390 px layout, long labels.

## Prototype approval (BL-1011)

This is a step, not a question with options. The factory records your approval; the build packets check it.

You will need to: in the BL-1011 meeting, look at the AI-readable prototype (made by P-01) and say "approved" or what to change. Until you do, the screen packets and the route packets (P-02 to P-09) are not built, and nothing in this item ships in rc.85.

If you do not answer: nothing from this item beyond the prototype is built; the AI-readable setting stays command-line only.
