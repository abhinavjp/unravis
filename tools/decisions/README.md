# Decision rounds

One reusable page asks a person a round of 3 to 5 questions, each with a reasoned
recommendation, and routes the answers back to the work item. No dependencies, Node 22.

The engine (page, shapes, validators, chat form) is [tools/decide](../decide/README.md), which any project can use on its own.
Here is what ties it to the factory: `decisions.mjs` (CLI), `lib/store.mjs` and `lib/serve.mjs` (`.forge/<item>/decisions`),
`fixtures/` (examples). `lib/round.mjs` and its neighbours only pass the engine on under their old names.

## Which questions to ask, and how
The person's attention is the scarce part. Do the hard thinking first.
- Look before you ask: code, open PRs, the item's `decisions.md`, earlier rounds. Ask only what needs the person's
  judgment, authority or taste. Settle technical choices by research and report the result. If one or two small
  questions are left, ask them in chat instead of filling a round.
- For a technical choice, let a fresh reviewer research it without seeing your pick, before you recommend. Put what was
  checked, and what you are not sure about, in `basis`.
- One decision per question. If the person says a question is not clear, split it or rewrite it; never send it again as it was.
- Plain words that work on the first read: what is decided, why it matters here (`context`), a real example (`example`),
  what each option changes (`means`). A name from the code or an item id is not an explanation.
- Options that are really different, each with its drawback. No filler option, nothing picked beforehand.
- Show it when looking is quicker than reading: a picture on each option (`image`), real screenshots first, mock-ups
  marked as such. Changing the words in a screenshot of the real screen is a cheap, honest mock-up.
- Only an answer that starts with `APPROVE` approves, and only what it says. Not sure, custom, decide later, silence and
  a liked recommendation do not. Reopen a decided question only when the facts have changed, and say which.

## Flow for an agent
1. Write a round JSON (see `fixtures/round-basic.json`). Every question needs a `recommendation`.
   Widgets: `image` (kind `screenshot`/`mockup`/`diagram`; a mockup is badged "Mockup (not built)"),
   `table`, `callout`. `allowCustom` / `allowNotSure` / `allowLater` default to true.
   A question that only matters after some answers has `showIf`; one worked out from an earlier answer has
   `dependsOn`, and is marked Check again when that answer changes (see `fixtures/round-branch.json`).
2. `node tools/decisions/decisions.mjs validate round.json`
3. `... publish <item> round.json` writes `.forge/<item>/decisions/R<n>.round.json`
   (`--roundId R1` publishes revision 2 and keeps `R1.r1.round.json`). The item folder must exist.
4. Show it: `... serve <item> R1` (127.0.0.1 only, prints the URL, stops after the first saved
   answer; `--keep`, `--port N`, `--timeout-min N`, exit 1 on timeout) or
   `... build <item> R1 [--out page.html]` for a standalone file (build output, keep out of git).
5. The person clicks through and presses "Save answers". Served page: stored directly.
   Opened as a file: downloads `R1.answers.json`, then run `... submit <item> that-file.json`.
6. Storing (serve or submit) validates against the latest revision, writes
   `.forge/<item>/decisions/R1.answers.json` (an older file is kept as `R1.answers.<timestamp>.json`)
   and records a decision on the work item (`state.json` decisions + history).
7. The agent reads the answers, then, only if they are good enough, runs
   `node tools/factory/factory.mjs gate <item> decisions-recorded pass --evidence <answers path>`.
   Nothing is gated automatically. Unanswered, not-sure, later and check-again answers are never approvals
   (`NOT ANSWERED (not approved)`, `NOT SURE ...`, `DECIDE LATER ...`, `CHECK AGAIN ...`). `NOT ASKED` means the
   question depends on an earlier answer that was not given. A round with a decide-later answer stays open. When the
   earlier answer is custom, read it and ask the follow-up yourself if it is still needed.

`status [item]` lists rounds, revision, answered/total and the unanswered questions.
Stale answers (older revision) are refused with exit 1; the person must answer the new page.

## Chat fallback
`... chat <item> R1` prints numbered questions, lettered options, the recommendation and the
reply format. The person replies, then:

    ... from-chat <item> R1 "Q1=B; Q2=A,C; Q3=custom: free text; Q4=notsure; Q5=later; note Q1: why"

Ids and letters are case-insensitive; `Q3=OUT-A:B, OUT-B:C` for per-item questions;
`Q5=B except ITEM-2` for bulk exceptions. Custom text ends at `;` or a newline. Anything not
understood is printed to stderr and the question stays unanswered, never guessed.

## Checks
`node tools/decisions/test-decisions.mjs` (offline). `test-decisions-e2e.mjs` is manual and needs
`PLAYWRIGHT_DIR` (`PW_CHROMIUM` names a Chromium to use). Exit codes: 0 ok, 1 refused by a rule, 2 usage or invalid input.

The older hand-built wizards (per-choice `ratings` stars, `visual` HTML, numeric round ids) are valid
rounds and render with this template. `lib/render.mjs` `renderRound(round)` is the one place that turns
round data into a page, so other generators should emit round JSON and call it, not copy the template.
