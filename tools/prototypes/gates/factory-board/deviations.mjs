// Differences from the approved prototype that the owner accepted on 10 Dec 2026.
// Each accepted deviation is a masked region, never a blanket ignore: the
// `mask` selectors are hidden from the comparison on BOTH sides (see index.mjs),
// so only those regions stop being compared and no picture check is skipped.
// An entry deliberately carries no `kinds`/`pattern`, so coverDeviations never
// marks a real difference as a deviation: every difference outside the masks
// still fails, and a drift inside a mask's wording is invisible by design.
export const deviations = [
  {
    id: 'DEV-1', approved: true,
    note: 'Live wording, accepted by nachi on 10 Dec 2026 (owner decision, quoted: "live (Say what is true)"): the live board says what is true - no "prototype" badge next to the brand name, no "Frozen copy ... Nothing is sent" snapshot banner (the header reads "Live, read <time> UTC" instead), no "Preview a state" control (the scenario toolbar is not part of the live screen; it is already hidden on both sides), and a truthful read-only footer replaces the prototype\'s "Saved in this browser only. Reset prototype state" footer. Recorded in docs/prototypes/contracts/factory-board.md under "Deviations accepted by the owner".',
    mask: ['#brand .tag', '#banner', '.foot-bar'],
  },
  {
    id: 'DEV-2', approved: true,
    note: 'Buttons connected to the action backend, accepted by nachi on 10 Dec 2026 (owner decision, quoted: "It should be connected with Claude automatically"): the action row of a work item or detail pane shows the current plan\'s live actions (Ask Claude / Run / Answer, POSTing to the local board action server at /api/actions/*) instead of the prototype\'s browser-local save buttons, and the buttons are enabled, not disabled. The Ask Claude control in the header opens the live composer, which posts Tell and ask requests to the same backend. Recorded in docs/prototypes/contracts/factory-board.md under "Deviations accepted by the owner".',
    mask: ['.pane .foot', '.pscroll .foot'],
  },
  {
    id: 'DEV-3', approved: true, routes: ['overview'],
    note: 'Headline figures stay "unknown" when the collector cannot establish them, accepted by nachi on 11 Dec 2026 (question FAC-A3, owner decision, quoted: "FAC-A3: unknown"): the overview prints "unknown" in the lane counts, "Delivered checks: unknown.", Proven and Hands-off, and the state line carries the collector\'s sentence, instead of the prototype\'s derived figures and count-based sentence. Masked on the overview route only, on both sides. Recorded in docs/prototypes/contracts/factory-board.md under "Deviations accepted by the owner".',
    mask: ['[data-testid^="col-n-"]', '[data-testid="delivered-line"]', '[data-testid="three-verified"] .big', '[data-testid="three-hands"] .big', '[data-testid="state-sentence"]', '.drows [data-showall]'],
  },
  {
    id: 'DEV-4', approved: true, routes: ['decisions'],
    note: 'Recorded answers on the Decisions page, accepted by nachi on 12 Dec 2026 (question FAC-P7, owner decision, quoted: "FAC-P7: ACCEPT-LIVE"): the answered round lists what the owner actually recorded, including the free-text note, where the prototype prints the option label. Only the answer line is masked; the question titles, the status line and the rest of the page are still compared.',
    mask: ['.qa .ans'],
  },
];
