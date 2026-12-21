Reviewer: visual polish and accessibility (fresh agent)
Date: 2026-12-21
Findings: 3
Status: open items
html-sha256: 5e3ca86015fd9c2bd0df51ad62b2bccc4f789693ac52ba9d804a20a05d8f57e6

- [ ] medium: Only the middle of the nested disclosure rows opens them (reproduces from the earlier round 3 hit-area finding, fixed only for the two top rows). "More options" and both "What is recorded?" rows (SQL and MongoDB) are 42 px tall, but the summary is 24 px: the 8 px padding sits on the details element (padding 8px 12px) and the summary has padding 0 (1280x720, rows at y 725 to 767, summary y 734 to 758). A click 3 px inside the top edge of "More options" left details.open false while the pointer shows as clickable over the text. The two top rows are correct (summary 36 px of a 38 px row). Fix: move the 8px 12px padding from the nested details onto their summary, as done for .conn. Accepted residual: nested disclosure padding is a CSS detail; the real build reuses the app disclosure component and the SPEC acceptance tests require the whole row to be the target.
- [ ] low: The Check connection button grows while a test runs and pushes its neighbours. Width 156 px ("Check connection") becomes about 199 px ("Testing the connection..."), so "A test saves nothing." and the status chip jump about 43 px to the right and back (1280x720 dark, SQL step; same for MongoDB). The same words also appear a second time in the result box right under it. Fix: keep the button label fixed (or set a min-width of 200 px) and let the box say "Testing the connection...". Accepted residual: button label width jitter during a test is cosmetic; the build keeps the label fixed (SPEC acceptance tests).
- [ ] low: The status chip says "Not tested" while a test is running (250 ms after pressing Check connection, 1280x720: chip "Not tested", row summary "Not checked yet", box "Testing the connection..."). The chip contradicts the box. Fix: show "Testing..." in the chip and row summary until the result returns. Accepted residual: the chip and row summary during a running test are cosmetic in a simulated 0.9 s test; the build shows Testing in both (SPEC acceptance tests).

VERDICT: FAIL
