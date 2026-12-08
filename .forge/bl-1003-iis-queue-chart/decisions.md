# BL-1003 decisions for the owner

## D-1. What is "Waiting requests per pool", and what happens to the machine-wide numbers?

The item asks for a group named "Waiting requests per pool" with the app pool as the line name. Today the `http` group holds two kinds of lines: per-pool queue lines, and three machine-wide numbers (requests waiting inside ASP.NET, requests held by bandwidth limits now, and per second). Renaming the whole group would label the machine-wide numbers as pool queues, which they are not.

| Option | What it means |
|---|---|
| A. Two cards under the group: "Waiting requests per pool" (per-pool lines only) and "Waiting inside ASP.NET and held by limits" (the three machine-wide lines) | Honest names; the server's group key `http` stays, so the three doors do not change names |
| B. One card named "Waiting requests per pool" with everything | Matches the item text; the machine-wide lines look like a pool called nothing |
| C. Move the machine-wide lines to another group | Changes what CLI, MCP and Code mode return for `http` and for `aspnet`; costly to undo |

Recommendation: **A**. Blocks: P-02 label wording, the prototype, P-06 and P-08.

## D-2. Where does the "0 is normal in Integrated mode" note go?

Microsoft says that only the ASP.NET application queue counter is always 0 in Integrated mode (Microsoft Learn, 9 May 2020). The HTTP.sys pool queue is not: it queues in both modes. The backlog text puts the note on the per-pool group.

| Option | What it means |
|---|---|
| A. The note stays on the ASP.NET application queue line (it already is there). The pool lines say "0 means nothing was waiting." | Correct against Microsoft's page |
| B. The note also sits on the per-pool card, as the item says | A reader would think a pool at 0 is "Integrated mode", and miss a pool that is simply not busy; also wrong for a pool that is queueing |

Recommendation: **A**. The item text is corrected in the BACKLOG line by the first packet. Blocks: P-02 labels, the card captions, the lane copy.

## D-3. How does the "oldest waiting request" look when nothing is waiting?

The counter has no value while a queue is empty (windows_exporter source and doc; UK-01 not yet read). Your rule is that a gap is a gap and never a zero.

| Option | What it means |
|---|---|
| A. A gap, with the caption "No line here: nothing was waiting." shown when the pool's size is 0 at that time; "Not read" only when the size is also missing | Follows your rule; a healthy pool shows an empty age chart |
| B. A zero where the size is 0 | Easier to read, but it draws a number Windows did not give and breaks the rule |

Recommendation: **A**, as a caption tied to the size line, so a real "not read" still looks different. Blocks: P-02 label wording and the card.

## D-4. Lane picker: the busiest pool only, or one lane per pool?

The Investigation timeline has one lane "Web requests queued" that shows the busiest pool. The item asks for the app pool as the name.

| Option | What it means |
|---|---|
| A. Keep the busiest-pool lane, and name the busiest pool in its tooltip | Small; lanes stay at 10 max; no pool is chosen by hand |
| B. One lane per pool, chosen by name (up to 10 total lanes) | Exact; a 30-pool server cannot show them all; pools come and go, so a saved lane can point at a pool that is gone |

Recommendation: **A** now. B waits for a request to pick pools by name; the Open charts card already shows every pool. Blocks: P-07.

## Waits for the prototype (not asked now)

- Many pools: busiest 5 shown with a chooser, or all as thin lines; the colour rule for pools.
- Whether a "limit 1000 unless changed" help line shows next to the size.
- How a pool that appears or disappears (recycle, `#2` names) is drawn.
- Whether the quick question "Are web requests waiting?" becomes "Is a website queueing?" and picks per pool.
- The first-sentence caption of the card.
