# Prototype pipeline

Owner rule (nachi, 27 Nov 2026): nachi must never be the one who finds the confusing parts of a prototype. A prototype reaches him only after research, the auto gate, a self-check and a first-time-user review.

Docs and process only. This file changes no app UI. UI rule from the project still holds: prototype first, nachi approves, then real UI.

## Steps (all mandatory, in order)

| # | Step | Who / model | Output |
|---|------|-------------|--------|
| 0 | Brief: one line goal. Read [KNOWN-CONFUSIONS.md](KNOWN-CONFUSIONS.md) and treat every line as a must-check. Look for a saved research note for this screen type. | author | the goal line |
| 1 | Research, ONE pass per SCREEN TYPE | author, Sonnet, medium effort | `docs/prototypes/research/<screen-type>.md` (max 1 page), e.g. `ci-run-page.md`; the prototype gets a one-line "Visual style" note |
| 2 | Build the prototype (Prototype skill, real data; design with Impeccable and AI Slop Detector) | author, Sonnet | the HTML file |
| 3 | Auto gate (cheap, deterministic, before any model reviewer): (a) `node tools/prototypes/precheck.mjs <file>`, (b) Impeccable, (c) AI Slop Detector. Loop until nothing is open. | author, on the PC | `docs/prototypes/reviews/<slug>-design-gate.md`, one section per run |
| 4 | Self-check: the [UX-CHECKLIST.md](UX-CHECKLIST.md) boxes not marked [auto] | author | fixed prototype, boxes ticked in the review file |
| 5 | Goldfish round 1: ONE combined reviewer (newbie story, text budget, scan test, ADHD scan, balance) | a fresh agent, Sonnet, medium effort, no context | `docs/prototypes/reviews/<slug>-r1.md`, header line "Cost: N tokens, M min" |
| 6 | Triage and fix (fixed, or rejected with a one-line reason; one in, one out), then rerun step 3 on what changed | author | triage table, updated design-gate file |
| 7 | Goldfish round 2, ONLY IF round 1 had at least one blocker or 3 or more majors, or the fixes changed more than about a third of the screen. Otherwise skip it and say so in the delivery note. | a NEW fresh agent, medium effort | `docs/prototypes/reviews/<slug>-r2.md` |
| 8 | Final auto gate (step 3 once more, so late edits cannot break the budget or add dead buttons), then deliver (see "Step 8: delivery") | author | final prototype shown to nachi |
| 9 | Build fidelity, after nachi approves (see "Step 9: build fidelity"): contract, builder rules, fidelity check, one comparison reviewer | author, builder, Sonnet | `docs/prototypes/contracts/<slug>.md`, fidelity report, "Deviations" in the PR |
| 11 | Reachable: final gate. The built feature is reached by clicks from the home screen, proven by a Playwright test that starts there (see "Step 11: reachable"). Without it the feature is not done, not ticked and not announced | builder | the click path and the test, in the PR and in the BACKLOG item |
| 13 | BUILD-FIDELITY GATE (hard gate, 2026-12-05): enumerate every flow, hidden and expandable area of the approved prototype; Playwright run with a screenshot and pass/fail per state; the builder opens EVERY pair and writes a verdict; fix and re-run to zero differences; only then show the owner (see "Step 13") | builder, on the PC | `docs/prototypes/fidelity/<slug>.attest.json`, report with screenshots |

Stop rule: no third review round without asking. After round 2 fix what is left. If a blocker or major finding cannot be fixed, say so in the delivery message.

Cost rules: Sonnet everywhere, no Opus. One research pass per screen type. One reviewer per round. Max 8 screenshots per reviewer run. Skip no step because the prototype is small; a small prototype just makes each step short.

## Step 1: research

Save the note per screen type, not per prototype. If `docs/prototypes/research/<screen-type>.md` exists and is under 30 days old, reuse it and research only what is new. Otherwise do the one pass.

Search the web for 5 to 8 similar apps, screens or published redesigns for the same job. For a release manager or CI screen: Buildkite, GitHub Actions, GitLab, CircleCI, Vercel, Octopus, Azure DevOps, Argo CD, TeamCity. For other screens pick the closest products.

The same pass also covers low-cognitive-load and ADHD-friendly design principles (see [Default visual style](#default-visual-style-adhd-friendly)). Do not run a second search for this.

The note has five short parts:

1. Goal and real data.
2. What similar screens do, with links. One line each.
3. Patterns to copy, and why they fit our user.
4. Patterns to avoid, and why.
5. Visual style: one line saying how the prototype applies the ADHD-friendly defaults below.

Keep the note under one page. It guides the build; it is not shown to the reviewer.

Research basis for this pipeline itself (why the steps look like this):

- [Krug's trunk test](https://concepts.dsebastien.net/concept/trunk-test/): a person dropped on any page should answer: what site is this, what page, what are the main sections, where am I, what can I do here. This is where our six story questions come from.
- [Cognitive walkthrough](https://ixdf.org/literature/article/how-to-conduct-a-cognitive-walkthrough) ([four questions](https://medium.com/@userfocus/the-4-questions-to-ask-in-a-cognitive-walkthrough-55d547a0644a)): will the user try the right thing, notice it, connect it to their goal, and see progress after. This is where "what do I do next" comes from.
- [UXAgent](https://arxiv.org/html/2504.09407v3) and [Synthetic Cognitive Walkthrough](https://arxiv.org/html/2512.03568): LLM agents acting as a persona can find real usability problems cheaply, but they miss some and invent some. So the reviewer is a filter before nachi, not a replacement for him.
- [Buildkite build page redesign notes](https://buildkite.com/resources/changelog/290-the-next-phase-of-the-build-page-experience): CI run pages work best when the failing step and its first error come first.

## Step 3: auto gate

Run, in this order, and fix until nothing is open:

1. `node tools/prototypes/precheck.mjs <file.html> [--out <dir>]`. Plain node and Playwright, no network. It prints PASS, WARN or FAIL with the exact element text and exits 1 on any FAIL. It checks: visible words on the first screen at 1440x900, label length, sentence length, console and page errors, horizontal overflow at 390x844 and 1440x900, every button and link (dead ones fail; changes outside the viewport warn "hidden-state"), and contrast when axe-core is installed. Mark a deliberately inert element with `data-proto-inert`. Pass `--route <hash>` (repeatable, for example `--route "#/machines"`) to sweep a page of a multi-page prototype; every route is swept at 390x844 and 1440x900 and its dialogs and dropdowns are opened. Per-route layout checks: text collision (two text runs overlapping, for example a name run into its repo), icon-far (an icon more than 24px from its label is a FAIL), space-between with a lone left item, and large empty gaps inside a panel or dialog. Screenshots of each visited state go to `states/NN-*.png`. Git Bash on Windows rewrites an argument like `#/machines` into a path; the precheck repairs it (`normRoute`), but prefer `MSYS_NO_PATHCONV=1`. It also writes first-screen screenshots and `visible-text.txt` for the author.
2. Impeccable (`~/.claude/skills/impeccable`, on the PC): design critique and audit of the rendered page (its `critique` and `audit` references). Its `impeccable detect` command is a bundled rule checker; the installed copy has no launcher (`scripts/impeccable`), so `detect` cannot run offline here. Do not fetch one with `npx` unreviewed. Use the critique and audit read-through instead, and run `detect` only if nachi installs the launcher.
3. AI Slop Detector = the `audit-ai-design-slop` skill (`~/.claude/skills/audit-ai-design-slop`, MengTo/Skills, text only: no scripts, no downloads, read-only). Run it on the rendered page at 1440 and 390 and keep its P0 and P1 findings in the design-gate file. This is the named detector; to swap it for another, change this line and the skill file together. The Impeccable `detect` rules are NOT this detector. The `the-antislop` skill checks writing, not UI, so it is not used here.

If a skill is not installed, search for it, read every file in it, install it only if it is text only (no scripts, no network), then use it. Do not skip a skill because it is missing.

Write the findings and what was done about each (fixed, or rejected with one line) in ONE file per prototype, `docs/prototypes/reviews/<slug>-design-gate.md`, with one section per run of the gate. Run the gate after the build, again after every fix round, and once more before delivery (step 8). A goldfish review does not start while the gate has open findings.

## Step 4: self-check

Run [UX-CHECKLIST.md](UX-CHECKLIST.md), including its "Text budget" and "Visual style" sections. Boxes marked [auto] are covered by the precheck; do not re-check them by hand. Fix everything the rest catches. The goldfish should spend its time on what you could not see.

## Steps 5 and 7: the goldfish review

Use [GOLDFISH-REVIEW-PROMPT.md](GOLDFISH-REVIEW-PROMPT.md). One combined reviewer covers the newbie story, text budget, scan test, ADHD scan and balance. Rules:

- Spawn a separate agent (Agent tool, Sonnet, medium effort, not a fork). Never review in your own context.
- Give it ONLY the filled prompt: the file path, and the three user questions for this screen. Do not give it the research note, the brief, earlier reviews, the conversation, or an explanation of the product. Any extra sentence makes it less of a goldfish. In round 2 the author may add only the NAMES of the states that changed, so the reviewer spends its effort there; it must still follow the whole story.
- The reviewer reads the rendered text (innerText) and uses screenshots sparingly: the first screen at 1440 and 390, plus failure states, 8 at most.
- The reviewer judges balance, not only clarity: "does this scan visually, or read as a wall of text?" (the scan test in the prompt).
- Reviewing is read-only and may run in the cloud or on the PC. Building and fixing run on the PC (project rule: delegate and hub-delegate).
- Save the reviewer's reply unchanged as the review file. Add one header line above it: "Cost: N tokens, M min" (from the agent's completion note) so we can calibrate. Do not edit findings you dislike. Reject them in the triage table instead.
- Triage table at the bottom of each review file: finding id, fixed / rejected, one line what changed or why not.

Why a new agent in round 2: a reviewer that already saw the screen remembers it. Round 2 checks that the fixes work for someone seeing it fresh.

## Balance: clear, not wordy

Reviews that only ask for clarity push authors to explain everything inline, and the screen turns into a wall of text (this happened on the Homestretch run page). Clear and short must hold together.

- **One in, one out.** A fix may not add text without removing or shortening text elsewhere.
- **Fix order for a confusing item:** (1) remove or rename it; (2) show it as an icon, a number or a short chip; (3) put the explanation behind a "?" (tooltip or small popover) or in a collapsed section; (4) add inline text only as the last resort.
- **Jargon help always goes behind a "?"**, never inline.
- **Text budget** (starting values; adjust with experience and record each change here):
  - First screen at 1440x900: at most 120 visible words.
  - A card or row label: at most 8 words.
  - A banner: one sentence, at most 20 words.
  - Every sentence over 20 words is cut or collapsed.
- **Count after each fix round.** The precheck prints the visible words of the first screen; the author writes "words on first screen: N" in the triage of the review file. It must not grow versus the previous round without a reason.

## Default visual style (ADHD-friendly)

Every prototype uses this style unless nachi says otherwise (nachi, 27 Nov 2026: not a monotonous wall of text).

- One focal point per screen.
- At most 1 to 3 attention items at once.
- Icons and shapes plus colour, never colour alone.
- Progress bars, step flows and diagrams over sentences.
- Numbers over words.
- Chunked cards with generous space.
- Progressive disclosure: detail collapsed, one click away.
- Consistent patterns: the same thing looks and sits the same everywhere.
- Calm: no monotone block of same-weight text.

The reviewer judges "does this scan visually, or read as a wall of text?". The checklist section "Visual style" is the self-check.

## Honest limits

A model is not a real newbie. It knows what CI and release managers are, even when told to forget. Two guards:

- The prompt makes it flag every time it understood something only because of outside knowledge.
- nachi stays the final judge. When he finds a confusion the reviewer missed, add one line to [KNOWN-CONFUSIONS.md](KNOWN-CONFUSIONS.md) and, if it was a missing check, add it to the checklist or the prompt. The pipeline improves from his corrections.

## Step 8: delivery

0. For an enhancement of existing functionality, run `node tools/prototypes/spec-check.mjs docs/prototypes/<slug>`. It must print OK before the prototype is shown or approval is requested (Step 14, evidence gate). Its UX evidence part applies to every prototype with a SPEC.md: run `node tools/prototypes/viewport-run.mjs <proto>.html --steps <steps.mjs>` first (writes `evidence/viewports.json` and `keyboard.json`), write the three review files, and fix until spec-check prints OK. A prototype with no OK is not shown.
1. Run the final auto gate (step 3) and record it in the design-gate file.
2. Open the final HTML in Chrome on nachi's main screen (open it yourself; never tell him to run a command).
3. Keep a copy on his Desktop (clickable).
4. Copy to `/mnt/project-files/prototypes/<slug>/` and attach it to the reply.
5. In the reply give the full file path, then a short summary: what research changed, what the reviews found and what was fixed, what is still open, and whether round 2 was skipped and why. No more than 100 words, then the link.
6. Keep the research note and review files in the repo under `docs/prototypes/`.

## Step 9: build fidelity (prototype to built screen)

> Superseded for registered screens by the hard gate in Step 13 (2026-12-05). Step 9 below still describes the contract and the Deviations rules; its sampled check is no longer enough.

All implementation work is done by hub jobs. Brief each packet from `docs/prototypes/fidelity/PACKET-TEMPLATE.md` and record it in the screen's packets ledger (`docs/prototypes/fidelity/<slug>.packets.json`).
`tools/prototypes/attest.mjs` runs `checkPackets` before writing the attestation: a row without `hubJob`, or without `lapse` (an existing drift strike) plus `hubReviewJob`, blocks it.
Start the ledger with the gate module: a pull request that adds `tools/prototypes/gates/<slug>/` without a valid ledger fails (`tools/ci/check-fidelity-attest.mjs`, in the pre-push and the fast gate).

Why: the Servers prototype was approved as a full page with a two-button toggle and route cards, and was built as a modal right-side drawer with radio buttons (23 differences, none reported). The builder reused existing app parts and nobody compared the two. See [drift/servers-and-blackbox-wizard.md](drift/servers-and-blackbox-wizard.md). Approval of a prototype is approval of its container, widgets and layout, not only of its words.

1. **Build contract.** When nachi approves, the author writes `docs/prototypes/contracts/<slug>.md`, one page at most: the container type (page, modal, popover or drawer); the layout regions; each key component with its widget type (radio, segmented, select, chips, toggle ...); the key states to reproduce (list them); the exact prototype file path; one screenshot per state (saved next to the contract or in the review folder). The contract goes to the builder together with the prototype file, never a text summary alone.
2. **Builder rules.** The builder brief must contain the prototype file path and the contract. Reuse real app components only where they match the contract. Every deviation is listed up front in the PR description under "Deviations", with a reason, and needs nachi's OK or a stated reason that makes it as good or better. A deviation nobody listed is a bug.
3. **After the build.** Do this before the PR is called done, and show nachi the pair first.
   1. Run `node tools/prototypes/fidelity.mjs --proto <prototype.html> --built <url-or-html> [--state "<name>=<selector>" ...] --out <dir>` at the same states (same step, same choices, same data). It writes side-by-side screenshots at 1440x900 and 390x844. It FAILs on a container mismatch (page, pop-up or drawer) or a widget type that is in one and not the other, and WARNs on large count or pixel differences. No FAIL may stay unexplained.
   2. ONE fresh reviewer (Sonnet, medium effort, no context) gets the two screenshot sets side by side and answers only: "does the build match the prototype, and where does it differ in container, widgets, layout and state?"
   3. List every real difference. For each one write a reason from this fixed list: **older component** (an existing component was reused and not updated); **not buildable as drawn** (the data or backend does not exist yet; name the backlog item); **our decision** (we chose it on purpose; name the ruling or test); **not noticed** (nobody caught it; fix it).
   4. Fix the build to match the prototype. Never edit the prototype to match the build.
   5. Anything that stays different goes into `docs/BACKLOG.md` with its reason, and under "Deviations" in the PR description.
   6. A copy-lint or beginner-hint test that rejects prototype wording is an "our decision". Record it; do not weaken the test.
   7. Run the tools in "Using it for the real UI" on the built screens.
4. **PR template.** `.github/PULL_REQUEST_TEMPLATE.md` has a checkbox: "UI change: matches the approved prototype, or deviations are listed and approved".
5. **Builder brief for a UI task (required inputs).** Prototype file path; contract path; the list of states; "container and widget types are fixed by the contract"; "report deviations in the PR under Deviations before you build them". Delegate and hub-delegate briefs for UI work include these five lines.

## Definition of done

- Reachable (step 11): the built feature is reached by clicks from the home screen and a Playwright test that starts at the home screen follows that path. A prototype, an endpoint or a component nobody can open is not done.
- The precheck is clean.
- Impeccable and AI Slop Detector have no open findings.
- The last review's findings are all triaged.
- No blocker is open.
- Text-budget numbers are recorded ("words on first screen: N" per round).
- Delivered per step 8.
- Built UI: contract written, builder brief carried the prototype path and the contract, fidelity check has no FAIL, the comparison reviewer's differences are fixed or listed under "Deviations" in the PR (step 9).
- Every variant or state-set of a screen (for example the live run and the release run) gets its own design gate and goldfish review, not only the first one.
- KNOWN-CONFUSIONS.md was read at step 0 and is updated if nachi finds something.

## What it costs

| Part | Cost per prototype |
|------|--------------------|
| Research | once per screen type; reused for 30 days |
| Precheck, Impeccable, AI Slop Detector | about free (a script plus two skills) |
| Goldfish round 1 | one reviewer run: measured about 80k subagent tokens and 3 minutes on the run page (effort low then) |
| Goldfish round 2 | only when needed (see step 7) |
| Build fidelity (step 9) | the fidelity script is free; one comparison reviewer run (Sonnet, medium) per built screen |

All other numbers are unmeasured until the "Cost:" header lines in the review files fill in.

## What we cut (and why)

- Separate agents for story, text and ADHD checks: one combined reviewer does it.
- A fixed second round: now conditional.
- A research note per prototype: now per screen type.
- Handing the reviewer the whole HTML: it renders the page instead.
- Per-round design-gate files: one file per prototype.

Kept: a fresh agent each round, the goldfish isolation rules, Sonnet only.

## Using it for the real UI

After nachi approves a prototype and the real UI is built, run the same goldfish prompt on real screenshots (see `tools/uiaudit`) before the PR is called done. Same rules.

## Skill

The skill form is [skill/SKILL.md](skill/SKILL.md). Install it by copying it to `.claude/skills/prototype-pipeline/SKILL.md` (that folder is gitignored, so it is not tracked).

## Step 10: UI test gate for every UI-touching PR (standing rule, nachi 2026-12-01)

No pull request that changes what people see in the app merges without all four of these. A prototype review does not replace them: prototypes are reviewed as standalone HTML, the real screen is tested in the real app.

1. **Playwright flows.** A spec in `tools/e2e/specs/` (ids `UIT-...`) for every screen, state and flow the PR adds or touches: first visit, seen again, new item, reset; empty, loading, error, long text, many items; wrong input and no access; keyboard (Tab order, focus visible, focus returns, Escape). Each at 1440 and 390 wide, and in dark and light where the app has both. Flows that need an answer the demo app cannot give use `page.route` for that one route, with a `MOCK:` comment at the top of the test.
2. **Screenshot report.** The flows save full-page screenshots to `tools/e2e/report/ui-shots/`. Run `node tile-shots.cjs` from `tools/e2e` to cut the tall 390 wide ones into readable tiles in `report/ui-tiles/` (a reviewer cannot read a 6000 px tall image). Where a screen can be added to `tools/uiaudit/extra-screens.json`, do that too, so `node run-audit.mjs --only <ids>` adds its layout checks.
3. **Fresh reviewer reads the report AND the screenshots** (a new Sonnet `claude -p` or Agent, read-only, medium effort; give it the shot folder and the audit REPORT.md, nothing else). It looks for collisions, misalignment, congestion, clipped text, contrast, jargon and anything a first-time investigator would not understand. Save its answer unchanged as `docs/prototypes/reviews/<slug>-ui-r1.md`.
4. **Findings fixed or rejected with a reason, then the flows and the audit run again.** At most two rounds without asking.
5. **Flow continuity** (owner finding 2026-12-04, missed by an earlier Playwright pass): the flow specs count clicks. After every save, connect or change, the next step must show what happens next and let the person finish without going back to the card list. For each area the spec asserts: after Save the card list is not shown, the next choice is visible with 0 extra clicks, and Done finishes in 1 click. For first-time setup the spec asserts the same after the first connect. A spec that has to return to the list to continue fails. The final report after the Playwright run states these click counts per area.

The PR body says plainly which data is mock (routes answered by the test) and which is live (the demo app's own data, or a real recorder), and what was NOT run on a real server. The checkbox is in `.github/PULL_REQUEST_TEMPLATE.md`; a UI PR without it ticked, or without the review file, is not merged.

## Step 11: reachable (final gate, owner rule 2026-12-02)

rc.78 shipped the Blackbox "Check connection" endpoint and a prototype. Nobody could find the button, and the notes read as a feature. Every other gate in this file runs on a prototype or on a screen that exists; none asks whether the feature can be reached. This one does.

1. **Write the click path** from the home screen, for example `Home > More > Blackbox > Check connection`. A feature with no screen (a CLI command, an MCP tool) names the command or tool instead.
2. **Prove it with a Playwright test that starts at the home screen** (`tools/e2e/specs/`, `page.goto('/')`, then clicks; no deep link to the screen under test). A CLI or MCP item: the test that makes that call.
3. **Record both in the BACKLOG item** as `Path:` and `Test:`, and in the PR ("Click path from the home screen" in `.github/PULL_REQUEST_TEMPLATE.md`). `tools/ci/check-backlog-reach.mjs` refuses a newly ticked UI or backend item without them.
4. **Map the entry point** in `docs/ui/entrypoints.json` (a route, MCP tool, capability or collector with no entry fails `go test ./internal/server`). A backend slice whose UI is not built is `backend-only` there, with its BACKLOG id, and is listed in `docs/ui/BACKEND-ONLY.md`.
5. **Split features:** every part carries the same `Group:` in the BACKLOG. The backend and the UI reach an rc together, or the backend waits behind an off-by-default flag with no What's new note (`tools/release/check-feature-groups.mjs`, run by `Promote-Develop.ps1`).
6. **Before the owner is told to test an rc:** run the real-build journeys (`docs/prototypes/REAL-BUILD-JOURNEYS.md`, `docs/ci/RC-CADENCE.md`).

## Every button is clicked (final gate, 2026-12-03)

The owner found Blackbox "Fix" and "Set it up" buttons that led to the wrong place (a Servers screen, a drawer hidden behind a modal). The screen rendered, so every older gate was green. A button nobody clicked in a test can be wrong and nobody finds out. This gate makes that impossible to ship.

**The rule:** every button, link and clickable element in the watched screens needs (1) a stable `data-*` hook and (2) a Playwright spec that clicks it and then checks what happened.

**What is watched.** `WATCHED` at the top of `tools/ci/check-button-coverage.mjs`: `Blackbox*.svelte`, `blackboxCheck/`, `ConnectionsDrawer.svelte`, `sources/` and `wizard/`. To watch more screens, add a folder, a file or a file-name prefix there, run `node tools/ci/check-button-coverage.mjs`, and put what it lists on the allow list in the same change.

**The hook convention.** Give the control one of: `data-testid="bb-place-open"`, `data-check-fix`, `data-card-action="fix"`, `data-fix-kind`, `data-act="open"` (any `data-*` that names the control; `data-tone`, `data-state`, `data-tour` and the other state attributes do not count, the full list is `NON_HOOK_ATTRS`). A control with no hook is "unaddressable": the gate fails it by name (`file::tag text`).

**What counts as "clicked".** A file in `tools/e2e/specs/` that names the hook next to a `.click(`, with an `expect(` within 12 lines after it. Or a manifest line the click-matrix spec carries: `// covers: data-check-fix, data-testid=bb-place-open` (use it only where a loop clicks controls the text search cannot see; the line is checked, a name that no control has fails). Looking at a control (`toBeVisible`) is not clicking it.

**The allow list** is `tools/ci/button-coverage-allow.json`: `{hook, reason, backlogId}` for every gap known when the gate landed (backlog item BBMX-1). It may only shrink. CI compares it with the develop tip (`--check-allow --base HEAD^1`); an added entry fails unless the pull request has the label `gate-change`. The way to make a red control green is a hook and a click test, never a new entry. When a control gets covered its entry is stale and the gate prints a note; remove it with `node tools/ci/check-button-coverage.mjs --prune-allow`.
Note: the entry for a control with no hook is named after its text (`file::button Cancel`). Changing that text looks like a new entry, which counts as growth. Give the control a hook instead; that is the fix the gate wants anyway.

**How to add a control.**
1. Put a `data-testid` (or a `data-*` from the list above) on it.
2. In a spec, click it and `expect` what the person sees next: `await page.getByTestId('bb-place-open').click(); await expect(page.getByTestId('bb-place-panel')).toBeVisible();`. The check must be about where the button leads, not that the button exists.
3. Run `node tools/ci/check-button-coverage.mjs`. `--list` prints every control with its hook; `--json` prints the full result.

**Run-time half.** `tools/e2e/support/enumerateControls.ts` lists the visible controls on a real page and keeps score (`ClickTally`), so the click-matrix specs (`tools/e2e/specs/bb-click-matrix-this-pc.spec.ts`, `tools/e2e/specs/bb-click-matrix-status.spec.ts` and `tools/e2e/specs/bb-click-matrix-flows.spec.ts`) fail when they see a control in some state and never click it.

**Release gate.** The click matrix is backlog item BBMX-1, run by the completeness R4 mechanism (the spec must contain the id `BBMX-1` in its test titles and pass). `Promote-Develop.ps1` and the `Release.ps1` preflight run it (`Get-ClickMatrixVerdict`) and refuse when the spec is missing, has no `BBMX-1` test, cannot run, or is red (exit 7 from promote). `-CheckOnly` and a dry run report it and go on.

CI: `test-button-coverage.mjs` (self-test) and the "Every button is clicked" step of the Fast gate's `ci-tools` job; `prepush.sh` step 13 runs both checks.

## Step 12: parity (standing rule, owner 2026-12-03)

Every new UI feature has its CLI, MCP and Code mode equivalent, or a written reason. The RC Agent and other tools drive Unravis through those three.

1. **Prototype:** the prototype notes carry a "Parity" line: the CLI command, MCP tool and Code mode binding that do what this screen does (names are enough; real ones come in step 9). A screen with no equivalent says why. The goldfish reviewer is not asked about this; the owner decides it.
2. **Build brief:** the brief to the builder lists the same three, so the CLI, MCP and Code mode parts are built with the screen, in the same pull request or in one named in the backlog (`Group:` items; the UI part stays off by default until all parts are ready).
3. **Pull request:** the body has the "## Parity" section. CI fails a web UI change without it (`tools/ci/check-parity-answer.mjs`). A new `/api` route has its line in `internal/server/testdata/parity-routes.txt`.
4. **Help:** each CLI command, MCP tool and Code mode function named in the Parity answer is self-documenting (help text, example, tool and input descriptions); the tests in `docs/ci/COMPLETENESS-GATES.md` ("Help an AI can read") enforce it.
5. **Review:** the fresh reviewer checks the answer is true (THREAD-GATE section 4, "Parity"). A reason such as "not needed" is rejected.

## Step 13: BUILD-FIDELITY GATE (hard gate, owner rule 2026-12-05)

Why: the owner found, again, a built screen that did not match its approved prototype. The 4 Dec 2026 Open-status build kept the old Ready, Connections, Why-you-see and Collect-SQL-data blocks around the eight cards, where the prototype is a drill-down with an overview, one detail screen per card and sub-screens. The fidelity run had reported 43 FAIL and 60 WARN and was filed as "deviations" instead of fixed. Step 9 was advisory, sampled 13 states, never entered a hidden or expandable area, and nobody opened the screenshots.

**Consequence rule.** Each screen shown to the owner that differs from its approved prototype is a logged defect with a cause: a strike in `docs/prototypes/drift/` (format and rules in [drift/README.md](drift/README.md)). The next rc is BLOCKED until the matching check exists: `tools/release/drift-gate.mjs` reads the drift log, `Promote-Develop.ps1` and the rc slot run it first, and an open strike without a "check added" reference stops the promote. Two strikes on one cause need a process-fix PR (a check that would have caught it), not another patch.

**Before showing ANY build of an approved-prototype screen to the owner (all four, in order):**
1. **Enumerate** every flow, hidden area and expandable area of the approved prototype: every screen, card, fold (`details`), help box, form step, validation error, confirm, banner, This PC and Another server, dark and light, 1440 and 390, every fixture the prototype's toolbar offers. `node tools/prototypes/fidelity-gate.mjs --gate <slug> --enumerate-only --out <dir>` crawls the prototype and writes `enumerated.json` and `uncoveredControls`; a control that no state reaches is a gate failure. A new screen type adds its module under `tools/prototypes/gates/<slug>/` and registers in `docs/prototypes/registry.json`.
2. **Run** the Playwright gate on the built app: the same role-and-name click path on both sides, one screenshot per state and viewport and theme, a structural diff (headings, controls in order, folds, form fields, normalized visible text, container type) and a pixel score. A picture check then crops each state, on each side, to the union of its snapshot regions, masks the text (every visible text box, grown by 2 px) and tolerates a vertical scroll offset (the best shift is found once; each 8-row band is compared at the same prototype rows against the built rows at offset 0 and at +-shift with a tolerance of +-1 px around the estimate (offset 0 only when there is no shift), and takes the smallest changed-block count; the gate also resets the inner scroll positions of the open dialog to the top on both sides before the screenshot). Each band is split into 8x8 blocks and a block counts as changed when the summed R, G, B difference of the two block MEANS exceeds `pictureLimit.blockDelta` (70). Block means, not single pixels, because 1 px anti-aliasing and sub-pixel edge differences of form controls, borders and rounded corners change many pixels in every good state (measured p50 179, p99 21171 changed pixels over 735 good states) but barely move a block's mean, while a missing tick or chevron still moves several blocks. The state is a FAIL when more than the screen's limit of blocks outside the text changed: the default `pictureLimit.blocks` is 2, and a gate can set measured per-screen baselines in `gates/<gate>/picture-baselines.mjs` (exported as `pictureLimitFor(screenId, base)`; entries match the screenId by prefix, because it has a short hash suffix). To re-measure, run a known-good gate slice and read `picture.changed` per screen in `report.json`; the baseline is the maximum seen. A screen with a baseline can hide a drift smaller than its baseline. A gate can also name `covers` (a selector in a container) for things that sit over the screen and not in it, such as a sticky footer, a pinned side card or an open modal: the snapshot records their boxes and the picture check hides the same crop-relative areas on both sides, whichever side they came from (the blackbox-status gate covers `dialog[open]`, `.cw-foot`, `footer.bar` and `.rail` on the New case Sources step, and puts that page back to its top on both sides before the screenshot). A cover hides the same area on both sides, so a real drift under a cover is not seen: keep the selectors narrow, and judge what a modal says by its own states. A baseline entry ending in `$` matches the whole screenId. The failure message names the limit that applied, and adds "(measured baseline for this screen)" when it is a baseline; the message gives the count and the prototype-side box (x y w h) around them. The limits are in `gate/region.mjs` (a gate can set `pictureLimit`); the report shows `changed / total` blocks. It catches colour, icon shape, border, clipping and overlap; text content, colour and size stay with the structural diff, and a pure scroll offset of the whole scrolled area is not a picture failure. States covered by an approved deviation, a documented limit or a missing step are not picture-checked and are counted as skipped; the whole-frame `pixel` number stays informational. Output: `report.json`, `report.html` and `report.md` with the prototype, built and pair image for every state.
3. **Look.** The builder opens EVERY pair, compares it with the prototype and writes a verdict per state in `verdicts.json`: `matches`, or `differs: <what>`. Reading the diff list is not looking. A state the builder did not open has no verdict and the gate is not ready.
4. **Fix and re-run** until zero unexplained differences: fail 0, missing 0, unreproducible 0, uncovered controls 0, caps hit 0, every verdict `matches`. Only then `node tools/prototypes/attest.mjs --slug <slug> --report-dir <dir>` writes the committed attestation `docs/prototypes/fidelity/<slug>.attest.json`, and the owner is shown the build with the report.

**Release gate (CI).** A PR that changes a registered built file or the prototype fails `tools/ci/check-fidelity-attest.mjs` unless the attestation is committed with it, is clean, and its tree hash equals the built files at the PR head. A waiver is a `Fidelity-Waiver: <slug> <reason>` line in the PR body and is printed in the check.

**A waiver never covers a release** (owner decision, 24 Dec 2026). The release runs the same check without waivers, so before you ask the owner for one, the question must say: "A waiver only lets this pull request merge. The next release still waits for a full screen check, and that check starts by itself after the merge." The factory starts it: every 10 minutes `tools/prototypes/screen-check.mjs detect` compares develop with the newest release tag the way the release does, and starts one work packet (`screen-check-<slug>-<hash>`) for a screen whose attestation is missing, stale or not clean. The packet waits for a running release and for a heavy-work slot (and gives the slot back if a release started meanwhile), runs the full gate and `gate/triage.mjs`, and the hourly report names the folder and how many groups of differences need a look. It never attests: someone still opens the pictures, writes the verdicts and runs `attest.mjs`. When a run finishes, older runs of the same screen beside it lose their pictures (reports, verdicts and contact sheets stay); the run it was compared with keeps its own.

**An allowed difference** is a numbered Deviation (DEV-n) in the PR with a reason from step 9 and the owner's approval written down; "the prototype never showed it" is not a reason. If the screen has features the prototype does not show, ask for a prototype update first; until it is approved, the feature lives outside the screen and is listed as a Deviation.

**Incremental gate.** A full run captures every state and takes about 50 minutes on a quiet PC and 2 hours on a busy one, so a typical change is gated incrementally. `--cache <dir>` (default `.fidelity-cache/<slug>`, git-ignored) keeps the prototype side (the crawl and every prototype screenshot and snapshot) keyed by the prototype bytes, the prototype-side gate code and the fixture list; a changed prototype byte or gate file invalidates all of it. `--baseline <runDir>` (with `--changed-files <file>`, or else `git diff` from the baseline's `builtCommit`, plus anything uncommitted) reuses the baseline's states for screens that `gates/<slug>/deps.mjs` proves untouched, marked `reused: true`; the report still holds every state, so readiness and attest are unchanged. **Soundness rule: a changed file the gate does not recognise means a full run**, and so does a baseline that is incomplete, unclean (any FAIL, MISSING, tooling error, uncovered control or cap), dirty-built, or made with a different prototype or gate code. A recaptured state keeps its baseline verdict only when its structural result is the same and its pair differs by pixel noise at most (`verdict.carried = 'noise'`); everything else has an empty verdict and is read in `delta.html`. **Carrying verdicts is a separate, looser question from skipping a capture (FID-25).** Skipping a capture needs the strict baseline above. Carrying a reviewed verdict onto a new picture needs only a baseline that is a complete, clean comparison of this gate (no FAIL, MISSING, UNREPRODUCIBLE, tooling error, uncovered control or cap) made with this same prototype; the gate code hash and a dirty build do not matter, because a carry never skips a capture. When only that looser check passes (for example the gate code changed since the attested run), the whole run is captured again (the prototype side may come from `--cache`, whose key already includes the prototype-side gate code) and each state is carried only if the new run's own result is PASS, the baseline's state was PASS, the diff shape is identical, and the pair is byte-identical or differs by noise within the existing limit (24 summed colour levels per pixel, at most 0.02 percent of pixels). Also required: the baseline verdict names the very baseline pair it sits on (both hashes equal), the baseline picture lies inside the baseline folder and its bytes hash to that pair hash, and the new picture hashes to the new pair hash. Never carried: a state whose pair differs more than the limit or changed size, a different diff shape, any FAIL, a state missing from the baseline, a baseline state with no verdict, a verdict written for another pair, a verdict that was itself carried by noise (a noise carry is one step from a picture a person read, so drift cannot add up over several runs; an identical picture still carries), and anything at all when the prototype changed. The new gate code captured and diffed every state afresh, so a difference that code reports (a changed diff shape, any FAIL, a picture beyond the noise limit) means no carry and the state stays empty for a person to read in `delta.html`. What it cannot see is a change in the wording of a diff that keeps its kind, severity and deviation ids; that is the cost of this rule, and it is why a verdict that crossed a gate-code change says so (`carriedAcrossGateCode`). The owner approved this loosening of "a person opened every pair" on 7 Dec 2026 (the limits are the existing ones: 24 summed colour levels per pixel, at most 0.02 percent of the pair's pixels). Carried verdicts get `carried: 'noise'` (none when exact) and `carriedAcrossGateCode: true` when the gate code differed; `report.incremental.carry` records the baseline, the counts and, when refused, the reason. No new verdict is ever written for a pair nobody opened; an existing verdict only moves onto a picture that is byte-identical to the one it was written for or one noise step away from it. `--check-verdicts` stays the single readiness gate. The automatic pre-release check passes `--baseline` with the newest finished run of the same screen, only while that screen's last full run is under 24 hours old (owner, 25 Dec 2026); otherwise it captures everything. The nightly regression run stays full.

**A check you start by hand writes its `--out` to a data drive, not to a temp folder on the system drive:** one full run leaves 5 to 8 GB of pictures, and a full system drive stops the recorder. Delete the pictures of a clean run once it is attested and a newer run replaces it; keep the reports and the pictures of failing states.

**A run that breaks off is continued, not repeated.** Every clean state is written to `journal.jsonl` in the output folder as soon as its pictures are saved. Running the same command into the same folder takes those states from the journal (checked against the picture hashes, marked `resumed: true`) and captures only the rest, including every state that was not a clean PASS. The journal is ignored when the gate, the prototype, the capture code, the built app (the bytes of `--built-exe`), the commit or the browser changed, and a served `--built` URL is never resumed. Delete the file to force a full recapture. One state that cannot be captured is tried twice and then recorded as a TOOLING-ERROR, which blocks readiness; 20 such states in a row end the run. Before capturing, the run stops if less than 5 GB is free or the built app answers with a server error. The automatic check (BL-1323) stays on the commit of the broken-off try when develop moved, unless the check's own code changed, and does not count a run with a TOOLING-ERROR state as a result.

**Which pairs need a look (BL-1206, 18 Dec 2026).** Before anyone or any AI opens a picture pair, run `node tools/prototypes/gate/triage.mjs <report folder> --previous <folder of the last attested run>`. It sorts the run's distinct pairs by what the gate already decided: byte-identical to the last attested run (carry), clean (PASS, only INFO differences, no deviation, picture compared), not exercised (a LIM state), and look (everything else, grouped by screen, size, theme, differences and changed blocks). Only `look` groups are opened. It uses no tolerance of its own: a state with a non-INFO difference, a deviation, a size change, a failed status or an uncompared picture is always `look`, and `test-triage.mjs` injects each of those to prove it. On the 17 Dec status-screen run it turned 4,537 distinct pairs (10,780 states) into 351 pairs in 126 groups to look at; the owner-approved review that day opened 348 pairs with Haiku reviewers and found no defect. The tolerances of the gate are unchanged.

**Time budget (owner rule 5 Dec 2026: a full gate run takes at most 15 minutes, a partial one at most 5).** Stage budgets for one change: build 2 min, capture 6 min, structural and consistency diff 1 min, review of the delta 4 min, PR and merge 2 min. Measured on nachi's PC (32 threads, 19 workers, 7,270 states): the old full run took 49 min; the incremental code takes 31 min cold (lane seconds: built capture 24,470 = 86%, prototype capture 2,590, diff 1,570, crawl 58); a slice of 562 states (`--fixture who=other`) takes 2 min, so a partial run stays under 5 min up to about 1,400 states. A warm prototype cache saves about 9% (the prototype side is only 2,590 of 28,600 lane seconds), so the prototype cache alone does not reach 15 min. What still has to be built to reach 15 min, in order of saving (design and measurements: `docs/prototypes/fidelity/gate-lim-and-speed-design.md`): variant sharing (one replay, then switch theme and width in place, checked against fresh replays), event-driven waits instead of the fixed 150 ms and 1.5 s waits, leaf replay, browser context reuse per lane. Quality rules do not change: every changed state still has a pair, a structural diff, the consistency rules (`gate/consistency.mjs`, which also catch a card that contradicts its own screen) and a written verdict; an unchanged state is proven unchanged by hash and changed-file classification, never assumed.

**Not covered by the gate, so say so every time:** data from the live recorder (the gate uses stubbed API answers shaped like the prototype's snapshot); behaviours that need a real server, real database or a real second machine; motion and timing; screen readers beyond the accessible names the paths click. Report these as "not verified on live data" next to the gate result.

## Step 14: an approved prototype is the definitive UX specification (standing rule, owner 2026-12-21)

A prototype is shown for approval only as a **versioned implementation spec** next to its HTML: `docs/prototypes/<slug>/SPEC.md`. It holds:

1. **Version and status**: `v1`, date, `draft-awaiting-approval`, then `approved <date> (owner message id)`. A change after approval is a new version (`v2`) and needs a new approval.
2. **Baseline**: `BASELINE.md` beside it lists the real current screens, fields, flags, states and messages with `file:line`, and what the prototype keeps, changes and adds, each change with its reason. Supported functionality and approved decisions are never dropped silently; a security-relevant setting is shown, kept or blocked with a plain reason, never discarded.
3. **Exact wording**: one copy table with every label, button, tooltip, instruction, warning and message. Natural, short, consistent, readable by non-native English speakers.
4. **States and interactions**: every state (empty, validation, loading, success, error, remote and local) and every interaction, with a 1440x900 screenshot per state in `screens/`.
5. **Decisions**: the ids of the decision rounds that apply. Routine decisions are made by the author and listed; only genuine preference or trade-off decisions go to the owner, once, in one round.
6. **Acceptance**: the visual and behavioural checks the build must pass (the Step 13 fidelity gate states plus the Step 10 UI flows).

Once the owner approves it, the spec is the contract (Step 9) and the build must match it, word for word and state for state. A material deviation needs the owner's approval **before** the build, as in Step 9; an unreported difference is a drift strike (Step 13). An unanswered question is never approval.

**Evidence gate (2026-12-21).** Why: two prototypes were shown as verified on 28 Oct screenshots and an unread backend; nothing checked the evidence, only the pictures. `tools/prototypes/spec-check.mjs` (proved by `test-spec-check.mjs`, run with the other tool tests) refuses approval unless `BASELINE.md` has: `Baseline commit: <sha>` that is on origin/develop; every cited `web/src` or `internal` file unchanged since that sha (else it lists the changed files); a `## Baseline verified` section with `Render set:`; `Backend: yes|no` and, for yes, file:line entries under `## Backend trace` or a non-empty `## Unverified`; and a `## Delta` table where every change has a reason, unless `Scope: redesign (owner approval <message id>)` is declared. Decision answers are not prototype approval.

**UX and responsiveness evidence gate (owner 2026-12-21).** Why: prototypes were approved on desktop screenshots at one size, with scrolling, clipping and hidden actions found only in the build. `spec-check.mjs` now also refuses unless `<slug>/` holds, for the HTML named in SPEC.md (`HTML: file.html`) and every bullet under `## States`:
1. `evidence/viewports.json` from `tools/prototypes/viewport-run.mjs`: every state at 1920x1080, 1536x864, 1366x768 and 1280x720, dark and light. It fails on sideways page scroll, more than one nested scroll area, clipped or overflowing elements, a primary action (`data-primary` or `.primary`) or navigation not visible without scrolling, no focus ring, text below AA contrast, console errors, and layout jumps over 80px on expand/collapse. The runner measures; the author still looks (Step 5 and 7).
2. `evidence/keyboard.json`: tab order is non-empty and focus returns to the opener after each dialog closes.
3. `evidence/review-round-1-first-time.md`, `-2-adversarial.md`, `-3-polish-accessibility.md`. Each starts with `Reviewer:`, `Date:`, `Findings: <n>`, `Status: all fixed|open items` and `html-sha256:`, then one `- [x]` or `- [ ]` line per finding. An open item fails the gate unless the line says `Accepted residual: <reason>`.
4. SPEC.md sections `## Simulated vs Verified` (non-empty: what is real, what is only faked) and `## Acceptance tests` (one line per state).
5. `BEFORE-AFTER.md` when SPEC.md says `Changes existing screen: yes`.
Evidence carries the sha256 of the HTML; any edit to the HTML makes it stale and it must be re-run. Windows display scaling: 125% and 150% are tested as 1536x864 and 1280x720 CSS px.
