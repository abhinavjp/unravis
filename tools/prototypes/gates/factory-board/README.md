# Factory board fidelity gate

The gate loads by slug without a loader registration. Start the board server
on loopback, then run:

```
node tools/prototypes/fidelity-gate.mjs --gate factory-board --built http://127.0.0.1:<port>/ --viewports 1440 --out <directory>
```

The gate supplies the captured prototype snapshot through the production
collector's board schema, signed with the same revision header the production
server sends (the action library's own revision function). `capture-inputs.mjs`
feeds the collector the capture's own facts (its decision round with questions
and answers, the To-do desk as the conductor's plan, the health finding and the
hub usage), so the live views render what the capture holds; observations the
capture does not hold stay unknown. The prototype preview selector is hidden on
both sides; the page, banner, panels and dialogs are compared. Routes, preview
states, work filters and panels are fixtures, and the ordinary gate crawler
explores their controls. External links are not followed and remain uncovered
rather than being counted as exercised.

Two deviations are accepted by the owner (nachi, 10 Dec 2026) and are recorded
in `docs/prototypes/contracts/factory-board.md`: DEV-1, the live wording (no
"prototype" badge, a "Live, read <time> UTC" header, a truthful read-only
footer) and DEV-2, buttons connected to the action backend. Each accepted
deviation is a masked region: its selectors are hidden on both sides for the
structural snapshot and the screenshot, nothing outside the masks is accepted,
and no picture check is skipped. Any other difference still fails: after run 6
(`docs/factory/vision/evidence/board-fidelity-run-6.json`) the capture's facts
reach the live views, and what still differs is the live renderers' simpler
structures (the To-do cards without the prototype's time hints and Ask button,
the decisions, health, activity and approval pages' shorter layouts), listed
with file:line in `docs/factory/vision/RESIDUAL-RISKS.md`; no verdicts have
been written. A desktop-only
run is marked incomplete by the shared judge, which also requires its phone
coverage for attestation.

`node tools/prototypes/test-factory-board-gate.mjs` checks every fixture root
in both desktop themes and a depth-one overview crawl, including repeat
captures within the shared judge's image-noise limit. It does not replace a
full interactive gate run or establish exhaustive path coverage.
