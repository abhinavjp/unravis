# Contract: homestretch-polish-v8

Prototype file: docs/prototypes/homestretch-polish-v8/homestretch-polish-v8-prototype.html
Approved by nachi: 2026-11-28 ("Approved", includes the 197-of-120-word first-screen trade)

Container: page (hash routes #/overview, #/runs, #/run/<id>, #/releases, #/machines, #/queue, #/holds, #/activity)
Layout regions: top bar (nav, Appearance, shortcuts), page head, main column. Overview main column, top to bottom: verdict, Needs you, Main branches, Pull requests, Releases fold, other folds.

| Component | Widget type | Notes |
|---|---|---|
| Verdict | banner with icon + title | "A main branch failed its last full check"; feed line lives in the Releases fold summary |
| Main branches | table | Last full check, Branch, Now, Checks. "Failing for X" only when the streak start is in the window, else "No pass in the last N checks" |
| Pull requests | open section, table | Result, Pull request, Where it failed, GitHub agrees?, Started; caption "Merge state and release membership are not recorded here yet." |
| Change search `#cq` | text input | PR number, author, branch, commit, result; survives the 10 s refresh and keeps the caret; `.cq-none` empty row |
| Needs you | rows linking into the PR table | short summaries |
| Releases / Queue folds | `details.disclosure` | queue: Recently finished, Queue order and commands |
| Queue counts | text line | "N running · N waiting", spinner only while something runs |
| Appearance panel | popover | Light or dark first; close button; Escape closes |
| Activity | table | no word filter; empty state "No recorded changes yet." |
| Withdraw dialog | modal | takes the lane (stable or rc) and says "from stable" or "from rc" |
| Release feed cell | text | Yes / No / "Unknown (<channel> feed not reachable)" |

Key states (fidelity.mjs): initial (Overview); queue=`a[href="#/queue"]`; runs=`a[href="#/runs"]`; releases=`a[href="#/releases"]`; activity=`a[href="#/activity"]`.

Primary buttons: unchanged from the real UI (Pause/Resume queue, Cancel, Retry, Move to top, Withdraw).
Reuse allowed: all existing real components (tables, `details.disclosure`, status chips, themes, tokens, fonts).
Deviations: none intended. The builder lists any in the PR under "Deviations". The data differs by design: the prototype shows a captured snapshot, the build shows live data.
