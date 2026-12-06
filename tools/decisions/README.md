# Decision rounds

One reusable page asks a person a round of 3 to 5 questions, each with a reasoned
recommendation, and routes the answers back to the work item. No dependencies, Node 22.

Files: `template.html` (the page), `round.schema.json` / `answers.schema.json` (shapes),
`lib/round.mjs` / `lib/answers.mjs` (validators), `decisions.mjs` (CLI), `fixtures/` (examples).

## Flow for an agent
1. Write a round JSON (see `fixtures/round-basic.json`). Every question needs a `recommendation`.
   Widgets: `image` (kind `screenshot`/`mockup`/`diagram`; a mockup is badged "Mockup (not built)"),
   `table`, `callout`. `allowCustom` / `allowNotSure` default to true.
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
   Nothing is gated automatically. Unanswered and not-sure answers are never approvals
   (`NOT ANSWERED (not approved)` / `NOT SURE ...`).

`status [item]` lists rounds, revision, answered/total and the unanswered questions.
Stale answers (older revision) are refused with exit 1; the person must answer the new page.

## Chat fallback
`... chat <item> R1` prints numbered questions, lettered options, the recommendation and the
reply format. The person replies, then:

    ... from-chat <item> R1 "Q1=B; Q2=A,C; Q3=custom: free text; Q4=notsure; note Q1: why"

Ids and letters are case-insensitive; `Q3=OUT-A:B, OUT-B:C` for per-item questions;
`Q5=B except ITEM-2` for bulk exceptions. Custom text ends at `;` or a newline. Anything not
understood is printed to stderr and the question stays unanswered, never guessed.

## Checks
`node tools/decisions/test-decisions.mjs` (offline). `test-decisions-e2e.mjs` is manual and needs
`PLAYWRIGHT_DIR`. Exit codes: 0 ok, 1 refused by a rule, 2 usage or invalid input.

The older hand-built wizards (per-choice `ratings` stars, `visual` HTML, numeric round ids) are valid
rounds and render with this template. `lib/render.mjs` `renderRound(round)` is the one place that turns
round data into a page, so other generators should emit round JSON and call it, not copy the template.
