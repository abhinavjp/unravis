// The differences from the Coverage prototype that the owner accepted (BL-1186), decision round
// 2027-01-01-unravis-coverage-screen-differences, answer "Keep the app's version". DEV-1 and DEV-2 are that answer and cover those two only.
// DEV-3 is under the owner's standing authority of 26 Dec 2026 for minor reversible additions that complete existing capabilities.
const cite = "decision round 2027-01-01-unravis-coverage-screen-differences (keep)";
export const deviations = [
  {
    id: 'DEV-1', approved: true, note: `The app opens Coverage as a pop-up, so its title is a level 2 heading; the prototype draws a page (${cite}).`,
    kinds: ['container type', 'headings in order'], pattern: /^(\["page","dialog"\]|\{"text":"Coverage","level":[12]\})$/
  },
  {
    id: 'DEV-2', approved: true,
    note: `The dates are the app's shared date button; the prototype writes them as text with a Change button (${cite}).`,
    // The first two are the prototype's elements, the last is the app's. Both are hidden from the comparison.
    mask: ['#win-incident-text', '#win-incident-change', '.cov-windows .pkwrap']
  },
  {
    id: 'DEV-3', approved: true,
    note: 'Redis and MongoDB rows, added with those collectors (BL-1324) after the prototype was approved (owner standing authority, 26 Dec 2026).',
    mask: ['tr[data-type="redis"]', 'tr[data-type="mongo"]']
  }
];
