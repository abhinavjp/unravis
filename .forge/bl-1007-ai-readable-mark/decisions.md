# BL-1007 decisions for the owner

Only things that change what he sees or can do, what is stored, or are costly to reverse. Layout, wording, placement and state looks wait for the prototype (BL-1011), listed at the end.

## D-1 How "Let the AI agent read this" is switched on

**Question.** The backlog asks for "a clear switch". Only an administrator may turn it on, and the key keeper checks that (it refuses anyone whose Windows token is not elevated). The window is not elevated.

| Option | What he sees | Cost and risk |
|---|---|---|
| A (recommended) | The card shows the state. "Let the AI agent read this" opens a short panel: pick the database, the collection and the reads, then "Copy the command". Three plain steps: open a terminal as administrator, paste, press "I ran it" to check. The screen then shows the new state read from the keeper. There is no button in the window that changes the mark. | Smallest and safest. The AI cannot set it because no route in the window can. One paste in a terminal instead of a toggle. |
| B | A real switch: pressing it opens the Windows administrator prompt (UAC) and an elevated helper sets the mark. | New code that starts an elevated process from a web request; a person at the keyboard must still approve the prompt, but a stray prompt can be provoked by any process that has the window's token. Needs an Opus security review and a rewrite of the guard test that today forbids it. A separate item. |
| C | Run the whole window as administrator. | Rejected: every route and every button would carry administrator rights. |

**Recommendation.** A now; B only if, after using A, the owner still wants a toggle. **Blocks:** P-02 to P-06 (the design of the whole screen).

## D-2 Several databases on one saved connection

**Question.** A saved connection can have only one marked database and collection (marking again replaces it). The bulk add (BL-1006) lets many sources share one saved connection. About 30 AI-readable sources, each on its own database of the same server, would need 30 separate saved connections (limit 40).

| Option | What he sees | Cost |
|---|---|---|
| A (recommended now) | The screen says it plainly: "One saved connection can let the agent read one database and collection. To let it read another on the same server, save a second connection." The bulk add (BL-1006) names a separate saved connection per source. | None in code. Costs him 30 saved connections for 30 sources (limit 40). |
| B | The key keeper's policy allows several database and collection pairs per saved connection. | Changes the sealed policy format and the keeper operation, needs an Opus review, and an older build then sets the policy file aside. A separate item (BL-990 rework). |

**Recommendation.** A, and ask the owner to confirm his 30 sources are (or will be) on separate saved connections. `UNVERIFIED` today. **Blocks:** the wording of the card, and the live proof (P-08).

## D-3 Marking many sources at once

**Question.** With D-1 A each source needs one command in an administrator terminal. For 30 sources that is 30 pastes.

| Option | What he sees |
|---|---|
| A (recommended) | Tick several connections, then "Copy N commands": one block, one line per connection, pasted once into the administrator terminal. Each line is still one separate keeper call with its own audit line. No new door. |
| B | One at a time only. |

**Recommendation.** A. **Blocks:** the panel design and `UIT-BL1007-07`.

## D-4 What the audit line shows

**Question.** The backlog asks for "the audit line". The keeper writes who (a Windows account id) and which connection into its own log. The window can show only when and which change number, unless the keeper stores the name too.

| Option | What he sees |
|---|---|
| A (recommended) | "Allowed on 8 Dec 2026, 14:02 UTC (change 5)", and a plain line "The key keeper also logged which administrator did it." The unmark shows the same. No change to the keeper. |
| B | Also the administrator's name. Needs a new field in the sealed policy; an older build would then set the policy file aside (the file refuses unknown fields). Opus review. |

**Recommendation.** A. B later if he wants it. **Blocks:** nothing in W1 if A.

## D-5 What is ticked when the panel opens

**Question.** The eight typed reads: analyze, requests, slowest, activity, breakdown, coverage, stats, rollup.

| Option | What he sees |
|---|---|
| A (recommended) | Nothing ticked. A shortcut "All eight" and one plain sentence per read. The administrator chooses. |
| B | All eight ticked. Faster, but a grant that is wider than the person thought. |

**Recommendation.** A (least privilege; the MCP specification advises minimal scopes, `research/E-bulk-import-and-access-marks-primary.md` 3.4). Which reads the RC Agent needs is `UNVERIFIED` (status table not on this PC): the owner or the RC Agent team confirms before the live proof. **Blocks:** copy of the panel.

## Waits for prototype (BL-1011)

- Where the state sits (a chip on each saved connection card, a panel, the source popover) and the click path from home.
- Exact words for the eight reads, for "who may", for "what the agent can read", and for the stale and no-keeper states.
- How the three-step handoff looks, the "I ran it" check, and what the "Copy N commands" block looks like.
- What the list mark looks like (icon and word, never colour alone) and where else it appears (open sources list).
- Keyboard order, 390 px layout, long labels.
