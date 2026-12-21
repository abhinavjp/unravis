# adversarial interaction and responsiveness (fresh Sonnet subagent, 4 viewports, light)
Reviewer: adversarial interaction and responsiveness (fresh Sonnet subagent, 4 viewports, light)
Date: 2026-12-21
Findings: 9
Status: open items
html-sha256: 902055b22f10e88128a170fdbef00b73bc1272810f984b899ba8d11d67888ab5

Tried to break the page: resize mid-flow, long content, 16 sources, double clicks, odd connection strings, keyboard.

- [x] Leave dialog did not take or trap focus. Fixed and tested by evidence/verify.mjs.
- [x] Focus lost to the page after a redraw. Fixed: focus restored, moved into a form when it opens, returned to the tile when it closes.
- [x] Pasted password silently dropped. Fixed: message now says the Password box keeps what was typed there.
- [x] Long pasted string made a sideways scroll. Fixed: wrap anywhere, min-width 0.
- [x] Content area small at short viewports. Fixed: heading, step count and nutshell hide while a form is open; sticky form actions.
- [x] Empty-server Test only quiet inline text. Fixed by the focused field and the existing error line; role=status on the reason line.
- [ ] Duplicate Server keys keep the last silently. Accepted residual: deferred-with-reason, minor, planned as a Not applied row in the implementation.
- [x] Old password present in value attribute after redraw. Fixed: never serialised, set as a property; tested.
- [x] Paste box had no label and spell-check on. Fixed: aria-label, spellcheck off, autocomplete off.
