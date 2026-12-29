// The five differences from the prototype that the owner approved in decision round 2026-12-29-unravis-bl1007-release
// (Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcAdaF89P3ZhBBJCieiLcjCd; docs/prototypes/contracts/ai-readable-mark.md). It covers these
// differences only. Each mask is hidden on BOTH sides; everything outside the masks is compared and still fails. An entry carries no
// `kinds` or `pattern`, so no real difference is ever marked as a deviation. DEV-3, DEV-4 and DEV-5 have nothing to mask.
const cite = 'Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcAdaF89P3ZhBBJCieiLcjCd';
export const deviations = [
  { id: 'DEV-1', approved: true, note: `Added "Close" link above the heading (${cite}).`, mask: ['[data-ai-close]'] },
  {
    id: 'DEV-2', approved: true,
    note: `A card and the "done" step say "N databases", not "N of M databases" (${cite}).`,
    // The first two are the built elements; the last two are the prototype's.
    mask: ['[data-ai-scope]', '.row .meta > .sub', '#dlg .big[role="status"] p:has(+ p.note):not(:has(b))'],
  },
];
export const confirmed = [
  { id: 'DEV-3', cite, note: "The app's own header replaces the prototype's; the marks are on the Connections saved list. Outside the compared containers; tools/e2e/specs/ai-readable.spec.ts UIT-AIR-10 checks the marks." },
  { id: 'DEV-4', cite, note: 'The administrator helper shows its own Yes/No list after the Windows prompt. Not a screen of the web app.' },
  { id: 'DEV-5', cite, note: 'A change refused because things changed meanwhile says so in "Not saved". The prototype has no such state.' },
];
