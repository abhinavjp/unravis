# Homestretch v5 prototype: changes

Supersedes v4. Everything lives in `src/` (a copy of `cmd/unravis-releases/ui/`) and is ported file-for-file into the real app after approval. Data is a real captured snapshot (`capture/`).

## Why

nachi's report: Overview has too many things and no focal point; the running circles do not spin except in one place on the run page; the Activity page makes no sense. The app exists so a technical person can answer three things fast: is master safe to ship, what is blocked, what needs me.

## Changes by screen

| Screen | Problem | Fix |
|---|---|---|
| Overview | Headline, counts row, queue card and tables all said the same thing; ten blocks competed. | One verdict block ("Not safe to ship" plus the failing branch and step as links). Then "Needs you" (failed PRs with failing job and step, local-vs-GitHub disagreement, who passed). Then a compact Main branches table. Everything else (Pull requests, Releases, Local checks, Machines, Queue) is a closed fold with a one-line summary. Duplicated facts removed. |
| Run page | Only the expanded job header spun; verdict, tiles and step rows used a static icon. Story unclear. | One shared running indicator used everywhere. Verdict banner is one sentence ("Running: 2 of 12 jobs running, none failed yet, 4 min 31 s so far." / "Failed: go-tests-2-3 failed at step 5 Go - tests (shard 2 of 3)."). "What failed" cards on failed runs with "First failure in this run" and "See the log". Count tiles smaller and secondary. Live elapsed timers on running jobs and steps. |
| Activity | No stated purpose, raw action codes, test/demo rows mixed with real ones, literal `<name>` placeholder. | Purpose line. Rows read as sentences ("Abhinav drained machine local"), From as a small tag. Refused entries say "Refused" with the reason. Test and demo entries sit in a closed group "Test and demo entries (N)". Placeholder owner hidden on Activity and Holds. |
| Runs, Queue, Machines, Releases, Holds | No stated purpose; running counts worded differently. | One-line purpose under each heading; same count words ("2 running · 0 waiting"); same running indicator. |
| Everywhere | `animation:none` under reduced motion made running look dead. | `status-pulse` opacity pulse under `prefers-reduced-motion`. |

Answer to "is the static circle intended?": no. It was a bug (the spin class was added in two helpers but not where the run page draws its icons).

## Checks (run on this build)

- `node build.mjs`: OK.
- `precheck.mjs`: first screen 118 of 120 words, 0 FAIL, 33 clicks and 0 inert, no console errors, no overflow at 390 and 1440. 1 WARN: contrast skipped (axe-core not installed).
- Animation proof (Web Animations API, `no-preference` and `reduce`): run page 8 of 8 running indicators animate, Overview 8 of 8, Queue 4 of 4, Machines 4 of 4, Runs 3 of 3. Under reduce, all use the pulse. 0 running icons without the spin class. Zero-count tiles (failed 0, waiting 0, passed 0) correctly do not spin.
- Screenshots, 10 routes, light and dark, 390 and 1440: no horizontal scroll, no page errors.

## UX-CHECKLIST (author pass)

Pass: next action visible (Needs you, See the log); failure state action is about the failure; state shown with icon shape and words; failing step visible without opening; "is everything fine" answerable from the top; one focal point; at most 3 competing things; detail collapsed by default; same pattern for same thing; counts not repeated; first screen 120 words; light and dark readable; real data.

Open / not fully met:
- Contrast not machine-checked (axe-core missing); eyeballed only.
- Branch and step names (`go-tests-2-3`) still appear in primary text. Audience is technical; they are real names and link to the log.
- Activity "Why" column is empty for the real rows (the data has no reason).
- PR 485 (dependabot) item links to "Log"; the refusal is CI-owned and handed to the CI thread.
- Goldfish reviews: two rounds (reviews/homestretch-polish-v5-r1.md, -r2.md, triage-r1/r2). Fixed: banner wording, dual failure tags, group labels, passed-bar colour, elapsed text, Pushes legend, cause tag, release-vs-commit label. Rest deferred or prototype-only.
- Impeccable and AI Slop pass: one focal point (verdict), no gradient text, no side-stripe borders, no nested cards, plain-words copy; folds closed by default. No findings left open.
