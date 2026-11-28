# Homestretch v7 prototype: changes

Supersedes v6 (everything in v6 stays; v7 adds the items below). `src/` is a copy of `cmd/unravis-releases/ui/` and is ported file-for-file into the real app after approval. Data is a real captured snapshot (`capture/`).

## Why

nachi relayed a second external review, "Homestretch v6 Interactive UX Review" (V01 to V18, tests T01 to T26). Each finding was checked against the real UI code and the captured data, not the reviewer's guesses. Full table: `docs/prototypes/reviews/homestretch-polish-v7-review-mapping.md`.

Three findings are code defects that exist in the real UI too (V02, V03, V05). They are fixed in `src/`, so the port carries them.

## Changes by screen

| Screen | Problem | Fix |
|---|---|---|
| Releases, withdraw (V02) | Withdraw on a stable version showed the rc command. | The dialog takes the lane: `Set-Control.ps1 -Channel stable ... -Block <version>`, and the title says "from stable" or "from rc". |
| Overview feed cell (V03) | "No" when the feed could not be read. | "Yes" when listed, "No" only when the feed was read, "Unknown (<channel> feed not reachable)" otherwise. The channel comes from the release, not always rc. |
| Activity (V05) | Rows hidden because the reason had words like "test" or "demo". | The word filter is removed. Every recorded change is listed. Empty state: "No recorded changes yet." Skipped lines are still counted. |
| Overview branches (V04) | A newer workflow could hide a failed one for the same PR. | Latest result is kept per PR and workflow. Column label "Checks"; tooltip says recent checks, oldest first. |
| Releases lanes (V13) | Evidence of the selected release took extra clicks. | Each lane has a "View release" link that opens that version. |

## Not in v7

Deferred to the backlog (HS-09 to HS-14 in `docs/BACKLOG.md`) or already HS-01 to HS-08. Rejected: queue stage, progress or ETA (no stage field in `queue.json`), release activity not observed, invented readiness, all-projects UI, new themes, analytics, risk scores.

## Checks (run on this build)

- `node build.mjs`: OK (758,591 bytes).
- `precheck.mjs`: first screen 120 of 120 words, 0 FAIL, no console errors, no overflow at 390 and 1440. 1 WARN: contrast skipped (axe-core not installed).
- Screenshots: `screenshots/` (Overview, Activity, Releases).
- Fixture limit: the stable feed is unreachable in the capture, so the stable withdraw path is verified from code, not from the capture.

## UX-CHECKLIST (author pass)

Pass: next action visible; one focal point; state by icon and words; failing branch and age visible without opening; same pattern for same thing; first screen 120 words; real data; no new tiles or graphs.

Open / not fully met:
- Contrast not machine-checked (axe-core missing).
- "Needs you" rows still end in "Log" only (HS-06).
- Jargon remains (KNOWN-CONFUSIONS).
- Impeccable and AI Slop pass: one focal point, no gradient text, no side stripes, no nested cards, plain-words copy, no new tiles. No findings open.
- Goldfish: one round only (usage limit), `reviews/homestretch-polish-v7-r1.md` and its triage.
