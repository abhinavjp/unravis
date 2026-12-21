# polish and accessibility (fresh Sonnet subagent, dark and light, 3 viewports)
Reviewer: polish and accessibility (fresh Sonnet subagent, dark and light, 3 viewports)
Date: 2026-12-21
Findings: 10
Status: open items
html-sha256: 902055b22f10e88128a170fdbef00b73bc1272810f984b899ba8d11d67888ab5

Hierarchy, spacing, focus, aria, contrast. Round 4 was the automated suite re-run after fixes: 0 failures (evidence/results.json, viewports.json).

- [x] Blocker: form space at 1280x720 (about 210 px). Fixed (about 380 px) with sticky actions.
- [x] Focus return after form open, Back and Leave dialog. Fixed and tested.
- [x] Next was a real disabled button with no reachable reason. Fixed: aria-disabled, described by the reason, pressing it shows the error and focuses the name box.
- [x] Stepper lacked aria-current and faded future steps. Fixed.
- [ ] Same error sentence in the field and the footer. Accepted residual: deferred-with-reason, footer is the live status, the field message is the alert; one repeat is intentional.
- [ ] More than one solid button while a form is open. Accepted residual: deferred-with-reason, form action and Next both solid; implementation may outline Next while a form is open (SPEC 9d).
- [ ] Leave the guide drawn like Back. Accepted residual: deferred-with-reason, matches the real app pattern, minor.
- [ ] Name step right column floats at tall viewports. Accepted residual: deferred-with-reason, minor, only at heights over 900 px.
- [x] Contrast measured AA in both themes, nothing to fix.
- [x] Help button target under 24 px. Fixed: 24 px minimum.
