# Writing the questions

## What makes a question easy
- **One decision each.** If the title needs "and", split it. If they say it isn't clear, rewrite or split it; never send the same words again.
- **Title**: the choice itself, short: "How long should we keep recordings?"
- **context**: one or two sentences a newcomer would follow: what exists today, why it comes up now, what changes. Say where they can see the thing in question.
- **example**: something real from this project, with its real names and numbers.
- **choices**: genuinely different, 2 to 4. `means` says what happens if they pick it. Give each its `pros` and `cons`: an option with no drawback isn't finished. No filler option to make the pick look good.
- **risk**: anything that could cost money, data, trust or time that can't be undone. It is always shown on the option.
- **recommended** and **why**: your pick and the one reason that would sway them. **recommendation**: the longer reasoning. **basis**: what you checked, and what you are not sure of. Never claim a check you didn't do.
- **explain**: for "Not sure, explain more". Write it now, simpler than the question, with a comparison from daily life.
- **ratings**: only when the options really differ on the same few points, as `["Effort", 2]`, 0 to 5, scored from evidence.

Words: short sentences, everyday English, no item ids or code names as explanation. No pressure, no praise for one option in its own label.

## Show it when looking is quicker
- A real screenshot, with `marks` (in percent of the picture) on what matters. A drawing of something not built is `kind: "mockup"`.
  `"widgets": [{ "type": "image", "src": "img/list.png", "alt": "The recordings list today", "kind": "screenshot", "marks": [{ "x": 70, "y": 28, "w": 26, "h": 60, "label": "No date here today" }] }]`
- A picture on each option when they differ in looks: the same fields as `"image": { ... }` on the choice, without `type`.
- Something to try, when it has to be tried to be judged: one self-contained .html file, scripts inline, no network.
  `"widgets": [{ "type": "prototype", "src": "proto/reminder.html", "title": "Reminder you can try", "height": 150 }]`, or `"prototype": { ... }` on a choice.
- Figures side by side: `{ "type": "table", "headers": [...], "rows": [[...]] }`. A warning that matters: `{ "type": "callout", "tone": "warn", "text": "..." }`.
- Parts of variants that can be combined: one `perItem` question with the parts as `items` (layout, colour, wording) and the variants as `choices`.

## Order and paths
- `showIf`: ask only after certain answers. `dependsOn`: the answer rests on an earlier one and is checked again when that changes.
- Decisions about a change others can see or that is hard to undo: put the exact scope into `out`, starting with APPROVE. The person reads it as "You approve: ...", so write words that follow that: no "Dana approves", no question ids. A condition belongs in it, and in `means` too. Preferences don't start with APPROVE.
- One approval that only holds together with another: `"needs": ["which-night"]` on the option. The page says so, and `approved` refuses until that line is approved as well.

## The file
Pictures and prototypes sit beside it, named by relative path. Every other field is in the format file that `decide help` names.

```json
{
  "title": "Recordings: how long and where",
  "purposeLine": "Two choices before the storage update goes in.",
  "minutes": 2,
  "questions": [
    {
      "id": "keep-days", "kind": "single",
      "title": "How long should recordings be kept?",
      "context": "They are kept for ever today, and the disk on the test server is 84% full. This sets when old ones are removed.",
      "example": "The outage of 3 June was looked into 19 days later.",
      "why": "It covers every look-back so far and frees about 40 GB.",
      "recommendation": "30 days covers the longest gap I found between an incident and someone opening its recording (19 days).",
      "basis": { "checked": ["Incident list, January to June", "Disk use on the test server today"], "unsure": ["Whether an audit needs more"] },
      "explain": "<p>Like clearing out old CCTV tapes: keep them long enough to look back, not so long that the shelf is full.</p>",
      "choices": [
        { "id": "d30", "label": "30 days", "means": "Older recordings are deleted every night.", "recommended": true,
          "pros": ["Frees about 40 GB"], "cons": ["Nothing to look at after a month"], "risk": "Deleted recordings can't be brought back.",
          "out": "APPROVE deleting recordings older than 30 days, nightly, on the test server only" },
        { "id": "d90", "label": "90 days", "means": "Same, three months back.", "pros": ["Covers a quarter"], "cons": ["Disk is full again by autumn"],
          "out": "APPROVE deleting recordings older than 90 days, nightly, on the test server only" },
        { "id": "keep", "label": "Keep everything", "means": "Nothing changes.", "cons": ["Disk full in about 5 weeks"], "out": "Keep all recordings" }
      ]
    },
    {
      "id": "where-shown", "kind": "single", "showIf": { "question": "keep-days", "choices": ["d30", "d90"] },
      "title": "Where should people see when a recording goes?",
      "context": "The recordings list doesn't say today that anything will be deleted.",
      "example": "Priya opens a recording from 28 days ago.",
      "why": "It is where people already look.",
      "recommendation": "A date in the list needs no extra click.",
      "basis": { "checked": ["The recordings list in the app"] },
      "choices": [
        { "id": "list", "label": "A date in the list", "recommended": true, "pros": ["Seen without a click"], "cons": ["One more column"] },
        { "id": "detail", "label": "Inside each recording", "pros": ["List stays short"], "cons": ["Easy to miss"] }
      ]
    }
  ]
}
```

`kind`: `single`, `multi` (options that go together; `exclusive: true` for "none of these"), `perItem` (one pick for each of several items), `bulk` (approve a list, `items`, in one go; every option says `"bulk": "all"`, `"except"` or `"none"`). Answer lines are named after the question id, or after the item ids for the last two; no two questions may share one.
