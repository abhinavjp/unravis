// The seven differences of docs/prototypes/contracts/blackbox-charts-sqlchecks.md, in its order. The owner is deciding them: none is approved
// (set `approved: true` only after his answer, with its message id in the note). The gate keeps every one of them in the report, and while one
// is open the run cannot be attested. DEV-3 and DEV-5 to DEV-7 are about readings the prototype has no state for, so no state shows them and they
// cover nothing. Contract item 2 is two entries, so that the larger cards are only accepted once its button is pressed.
const pressedFix = (state) => state.path?.some((step) => step.name === 'Show how to fix it');

export const deviations = [
  {
    id: 'DEV-1', approved: false,
    note: '"Open What to record" is hidden on another server: that server\'s settings cannot be opened from here. The four cards are shorter by the button.',
    scope: (state) => state.fixture.who === 'other' && state.fixture.state === 'off',
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: /"name":"Open What to record"|^"Open What to record"$|^"section\.card\[[0-3]\] size: \d+x\d+"$/
  },
  {
    id: 'DEV-2', approved: false,
    note: '"Show how to fix it" opens a script box in the card with Copy, and the button then reads "Hide how to fix it". The prototype button does nothing, so it also does not say that it opens something.',
    scope: (state) => state.fixture.state === 'rights',
    kinds: ['controls in order'],
    pattern: /"name":"(Show|Hide) how to fix it"/
  },
  {
    id: 'DEV-2-OPEN', approved: false,
    note: '"Show how to fix it" opens a script box in the card with Copy, and the button then reads "Hide how to fix it". The prototype button does nothing, so it also does not say that it opens something.',
    scope: (state) => state.fixture.state === 'rights' && pressedFix(state),
    kinds: ['controls in order', 'visible text lines', 'element styles'],
    pattern: /"name":"Copy"|^"(Show how to fix it|Hide how to fix it|Copy|-- Run in SSMS as an admin\. The Blackbox never runs this for you\.)"$|^"(section\.card|button\.btn)\[\d\] size: \d+x\d+"$/
  },
  { id: 'DEV-3', approved: false, note: 'States the prototype does not have: SQL Server refused the sign-in; stopped after 10 failures; failing and trying again; not available on this SQL Server; Query Store on in no database; nothing known (an older recorder); no user database.' },
  {
    id: 'DEV-4', approved: false,
    note: 'A range shorter than the hour between two readings says "No reading in this range" instead of "No reading yet". The prototype shows the last hour, so its own state "No reading yet" reads this way for the two cards that are read once an hour.',
    scope: (state) => state.fixture.state === 'empty',
    kinds: ['headings in order', 'visible text lines', 'element styles'],
    pattern: /No reading (yet|in this range)|This is read once an hour\. (The first reading appears within an hour|Choose a range of # hours or more to see the last reading)\.|^"(section\.card|div\.idle\.status)\[[12]\] size: \d+x\d+"$/
  },
  { id: 'DEV-5', approved: false, note: 'The recorder keeps the 20 longest plans of a database. When the faster plan is not among them the card says "at least N times longer", or says that the two were not compared.' },
  { id: 'DEV-6', approved: false, note: 'A job that runs for 2 hours or more is amber. The prototype shows 2 h 10 m in amber; the limit itself was not one of the decisions.' },
  { id: 'DEV-7', approved: false, note: 'On Linux SQL Server does not report the shares of other programs and idle, so those lines are absent.' }
];
