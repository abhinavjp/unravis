# BL-1012 Ranked answers: decisions for you

How to answer: type in chat, for example `BL-1012 D-1 A`, or `BL-1012 all recommended`, or `BL-1012 go ahead` for every decision marked "Kind: Confirm" (technical defaults you can accept with one word). You do not need a message id or a date; Forge clarify (the step that writes your answer into this file) records the time. If you do not answer, the recommended answer is built; the last line of each decision says what that means and what changing your mind later costs.

Nothing on a screen changes in this item. It changes the order and content of a list the AI agent reads when it asks Unravis for a window of recordings. The charts screen is not touched.

The RC Agent team's requirements document (a PDF) numbers its requirements R1, R2 and so on; "R10" is requirement 10 (an upgrade must not change what existing tools return).

Words used here (one line each):
- **The agent:** the AI that investigates through the Unravis tools (the RC Agent).
- **Blackbox:** the recording of one server (the small recorder program writes one file per hour).
- **A figure:** one measured number over time, for example "disk queue length".
- **The doors:** the ways to reach the same answer: the command line (CLI), the MCP tools, Code mode, and the Salt module on a server.
- **Saved example answers:** files that the tests compare the code's output with (builders call them golden files).
- **Forge clarify:** the step where your chat answer is written into this file.

## D-1 What does the list put first?

Kind: Choice.

The requirements document asks for "what moved first". The backlog item says "biggest changes first". They are not the same: a small figure can start rising ten minutes before the big one.

| Option | What the agent sees first |
|---|---|
| A. The figure that started changing earliest (recommended) | Only figures that changed by a meaningful amount are listed, so a tiny early wobble is not shown first. Each item also says where it ranks by how much it changed. |
| B. The figure that changed most against its own normal | Each item also says where it ranks by when it started. |
| C. Two lists | "Changed first" and "changed most", each up to 10 items. A longer answer with two things to read. |

Recommendation: A. It is what the requirements document says, and it matches how the investigation engine already orders suspects (earliest first). Both numbers stay in every item, so switching to B or C later is small.
Blocks: the order of the list and the saved example answers ([REQ-004], the example answers the tests compare with). Nothing else.
Your answer: C Status: answered (2026-12-08).
Owner answer (2026-12-08): C. Two lists: "changed first" and "changed most", each with up to 10 items.
What changed: BL-1012 spec REQ-004, REQ-011, REQ-013 and REQ-015, the plan, and packets P-01 to P-06 and P-08 now describe two lists (changedFirst and changedMost) and the saved example answers (golden files) change: 19 pairs instead of 17.
If you do not answer: A is built. Changing later costs a new build and new saved example answers; nothing on a Live server changes.

## D-2 What counts as "normal" for a figure?

Kind: Confirm.

The first quarter of the same window (at least 10 minutes) is treated as normal and the rest as the part that may have changed (recommended; if an incident starts at the very start of the window the list says "no quiet start to compare with" for that figure instead of guessing), rather than a second window you give or the same length of time just before.
Blocks: how a figure's change is measured ([REQ-003], [REQ-005]).
Your answer: Changed (C with B): normal is the same length of time just before the window, or a comparison window the caller gives; the first quarter only when nothing was recorded before, and the answer says so. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
If you do not answer: A is built. Changing later costs a new build and one new input on every door.

## D-3 Which figures may appear in the list?

Kind: Confirm.

Every figure the answer holds, and for the file reader on a server only the groups the caller asked for (recommended; a figure from a group the caller did not ask for still shows with its group name, so one more call fetches the line), rather than only the groups the caller asked for everywhere, which makes the agent guess what to ask for.
Blocks: which figures the list may hold ([REQ-002]).
Your answer: Changed for the file reader: the dashboard route ranks every figure it returns; the file reader ranks every group of machine figures when rank is asked, SQL groups only when asked, and lists the groups not looked at. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
If you do not answer: A is built. Changing later costs a new build.

## D-4 Always on, or only when asked?

Kind: Confirm.

The list appears only when the agent asks for it, with a "rank" switch in its call (recommended; existing callers see no change, which the requirements document asks for, and the tool text tells the agent to ask), rather than always, which adds up to about 4 KB to every answer.
Blocks: the tool text and the contract wording ([REQ-010], [REQ-011]).
Your answer: A: ranked lists appear only when the caller sets the rank switch. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for).
If you do not answer: A is built. Changing later costs a new build and a new contract section.

## D-5 Should a percentage be judged by its step alone?

Kind: Choice.

The rule says that a figure changed when it is at least twice its normal level, or at most half of it, and has also moved by at least the step for its unit (10 points for a percentage). A percentage cannot pass 100. So memory in use that is normally 60% can never be "twice as high", even when it goes to 99%, and one that is normally 15% can never fall enough to count. An independent review found this on 2026-12-26. Today such a figure is in neither list; the answer counts it and says that it could not be judged by this rule.

| Option | What the agent sees |
|---|---|
| A. Judge a percentage that cannot pass 100 by its step alone (recommended) | A rise from 60% to 99% is listed, and so is a fall from 15% to 2%. A percentage that often swings by 10 points can appear in the lists more often. |
| B. Keep the rule | Such a figure is never listed. The answer says how many there were and names up to 20 figures it could not judge. |

Recommendation: A. A full processor or full memory is often the first thing to look for, and a step of 10 points already keeps small swings out. The step can be tuned on real data with the others (P-08).
Blocks: how a percentage is measured ([REQ-005]) and the saved example answers. Nothing else waits for it.
Your answer: "D2 percentage-point changes" (2026-12-26 23:58 UTC, cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H; D2 was the number of this question in that round). Status: answered, A, built 2026-12-27 for every percentage, also one that can pass 100.

## I will proceed on these unless you object

These were decided in the spec because each is an obvious default. Reply "object" with the item if you want to discuss one.

- The list holds at most 10 items.
- The words are "changed first" and "changed most". The list never says "caused by".
- Both rises and falls count (free memory falling is a change).
- No screen is added; the charts screen is not changed.
