# Factory board fidelity gate

The gate loads by slug without a loader registration. Start the board server
on loopback, then run:

```
node tools/prototypes/fidelity-gate.mjs --gate factory-board --built http://127.0.0.1:<port>/ --viewports 1440 --out <directory>
```

The gate supplies the captured prototype snapshot through the production
collector's board schema. Missing observations stay unknown. The prototype
preview selector is hidden on both sides; the page, banner, panels and dialogs
are compared. Routes, preview states, work filters and panels are fixtures,
and the ordinary gate crawler explores their controls. External links are not
followed and remain uncovered rather than being counted as exercised.

Failures and missing built controls are expected. No deviations or review
verdicts have been approved. A desktop-only run is marked incomplete by the
shared judge, which also requires its phone coverage for attestation.

`node tools/prototypes/test-factory-board-gate.mjs` checks every fixture root
in both desktop themes and a depth-one overview crawl, including repeat
captures within the shared judge's image-noise limit. It does not replace a
full interactive gate run or establish exhaustive path coverage.
