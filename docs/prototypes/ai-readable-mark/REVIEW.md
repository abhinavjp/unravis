# BL-1007 prototype review (28 Dec 2026, after the owner's "change something first")

Checked by clicking with Playwright (Chromium, headless): dark and light, 1440x900, 1280x720, 390x844; `tools/prototypes/precheck.mjs` 0 FAIL, 6 WARN. Screenshots were looked at (a sample, not every one). Invented data.

| Criterion (basis) | What was checked | Result |
|---|---|---|
| Status at a glance (Nielsen 1) | Summary number, bar, one "needs you" action; unknown states show "?" and no switch | Pass |
| Newbie | Three named steps; "?" for collection and key keeper; 116-120 first-screen words | Pass, not user-tested |
| Clumsy | Switch changes nothing until Windows says yes; Esc keeps ticks; empty choices refused with focus; focus returns | Pass |
| Non-technical | Plain labels; failures say what stayed and what to press | Pass |
| Power and bulk (36 databases, 40 connections) | Search, tick all shown, shift-click range, paste names with not-found list, show ticked, add/remove count, filters | Pass |
| Keyboard, screen reader (WCAG 2.2; APG switch) | Arrows and Space in the database list, Tab stays in dialog, switch role, labelled controls, live counts | Keyboard pass; no real screen reader |
| Contrast, target size (1.4.3, 2.5.8) | In-page script: text 4.5:1 (3:1 large), controls 24px, no sideways scroll; disabled controls exempt, border contrast not measured | Pass |
| Least privilege | Nothing pre-ticked; databases lacking the collection cannot be ticked; single-request questions grouped and labelled; new databases never added | Pass |
| Names as plain text | Markup and direction-override test names shown as text, no script ran | Pass |
| Privacy | No password, address, raw record or administrator name | Pass |
| States | off, on, partly, not allowed, service down, unreadable, older version, no key keeper, limit, busy, none, demo, list loading/failed, failed save, cancelled prompt | Pass |

Precheck warnings left: axe-core not installed (own contrast script used instead); gap/spread notes from hidden or wide-screen areas, nothing visible in the screenshots.

Patterns used, from general knowledge and not re-researched online: repository-picker multi-select, consent summary before a permission prompt, progressive disclosure.

## Unverified or open

- No real user, child, screen reader, Windows scaling or real PC test. The Windows prompt is pretend.
- "Several databases" needs a key keeper change and a security review: the mark holds one database and collection today. To decide there: databases per connection limit; whether 64 counts connections; the keeper re-checking every name; the audit line listing them.
- The Windows prompt does not list the databases; only our screen does. The keeper must store exactly the list shown.
- Listing databases and their collections needs a read with the saved sign-in; not checked that this window can do it.
- One collection name per connection. Databases without it cannot be ticked.
- "Change" and "Allow again" show the earlier ticks; only a new allowance starts empty.
- CLI parity for several databases (`sources ai-readable mark`) is not designed. MCP and Code mode stay closed.
