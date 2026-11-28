# Homestretch v8 prototype: changes

Supersedes v7 (everything in v7 stays; v8 adds the items below). Everything lives in `src/` (a copy of `cmd/unravis-releases/ui/`) and is ported file-for-file into the real app after approval, including the still-unported v5 spinner fix. Data is a real captured snapshot (`capture/`).

## Why

nachi relayed a role-based review of the v7 Overview (`Homestretch-v7-Role-Based-Overview-Review.md`). It says the v7 "collapse more" direction hid primary information: the main branches and the pull requests should stay visible. Each point was checked against the real UI and the captured data, not the review's assumptions. Full table: `docs/prototypes/reviews/homestretch-polish-v8-review-mapping.md`.

Rules kept: no invented ETA, owner, title, stage or release membership; unknown is never shown as missing; no UI-only release rules; visual identity unchanged; no new KPI tiles or graphs.

## Changes by screen

| Screen | Problem | Fix |
|---|---|---|
| Overview verdict | "A main branch is failing" read as the present state while a re-check ran. | Title says what is known: "A main branch failed its last full check". |
| Overview branches | The row mixed the last failure and the running re-check. | Columns: Last full check, Branch, Now, Checks. "Now" shows Idle or Re-checking. When no pass is in the window the row says "No pass in the last N checks", never a made-up duration; "Failing for X" only when the start of the streak is in the window. |
| Overview pull requests | Folded away behind a closed section. | Open section "Pull requests" with counts, author, branch, where it failed, GitHub agrees?, started. Needs-you rows link into it. |
| Overview change search | No way to find a change. | One search box (PR number, author, branch, commit, result). It survives the 10 s refresh and keeps the caret. A note says it covers only the latest run per PR shown; a link searches all PR runs. |
| Overview scope note | Merge and release status looked absent. | "Merge state and release membership are not recorded here yet." |
| Overview feed line | rc and stable state sat in the verdict. | Moved into the Releases fold summary; the "verified means the smoke test" note moved into its body. |

## Not in v8 (backlog HS-15 to HS-19, plus extensions to HS-03, HS-06, HS-11 to HS-14)

- PR titles and change-to-release membership (HS-15). The captured data has no PR title, no merge state and no source commit on a release, so a "Where is my change?" column would be invented. Needs the collector to record them (new collector field, owner's go).
- Release delta, receipt, what changed while away, blast-radius preview (HS-16).
- Recurring failure group, wait against run trend (HS-17).
- Multi-project capability model (HS-18).
- Persona task test script (HS-19).
- "My changes" filter: no identity mapping between GitHub and this PC exists; searching by author covers it.

## Checks (run on this build)

- `node build.mjs`: OK (761,080 bytes).
- `precheck.mjs`: first screen **197 of 120 words**. This is a deliberate trade-off: the review asks for the pull request table to be visible, and that table is the extra words. v7 sat exactly at 120. No overflow, no click-dead element and no console error at 390 and 1440.
- Search test (`srch8.mjs`): filters, empty state, refresh keeps text and caret.
- Mobile and dark: Overview at 390 and 1440, light and dark, no horizontal scroll, no page errors.
- Screenshots: `screenshots/` (Overview, Queue, light and dark at 390 and 1440).

## UX-CHECKLIST (author pass)

Pass: next action visible; one focal point; state shown by icon shape and words; last full check and current attempt apart; no invented data; same pattern for same thing; light and dark readable; real data.

Open / not fully met:
- First-screen word budget (197 of 120) broken on purpose; nachi to confirm the trade.
- PR rows show number, author and branch only; no title exists in the data (HS-15).
- Contrast not machine-checked (axe-core missing).
- One Codex goldfish round (`reviews/homestretch-polish-v8-r1.md`, triage `-triage-r1.md`).
