// Differences from the approved prototype that the owner accepted on 26 Dec 2026
// (Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H; docs/prototypes/contracts/blackbox-investigate.md, "Deviations approved by the owner").
// Each accepted deviation is a masked region, never a blanket ignore: the `mask` selectors are hidden from the comparison on BOTH
// sides (see index.mjs, maskAcceptedRegions), so only the new element stops being compared and no picture check is skipped.
// An entry carries no `kinds` or `pattern`, so coverDeviations never marks a real difference as a deviation: every difference outside
// the masks still fails. Add an entry only with the owner's approval, written down with its message id.
export const deviations = [
  {
    id: 'DEV-1', approved: true,
    note: 'Coverage sentence, accepted by the owner on 26 Dec 2026 (decision D3c, quoted: "D3c shorten with transparent coverage indication"; Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H): when the time range the person chose starts before the first reading, the check starts at the first reading and one sentence under the title says what was checked ("The recording starts at <time>, so this check covers <from> to <to>."). The prototype has no such sentence. Only that sentence is masked.',
    mask: ['[data-cause-coverage]'],
  },
  {
    id: 'DEV-2', approved: true,
    note: 'Crash file name, accepted by the owner on 26 Dec 2026 (decision D3d, quoted: "D3d restore filename safely"; Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H): Details of the finding "A crash file was saved" has one line with the file\'s name ("Crash file: <name>"): the name only (no folder), plain text, cut to 80 characters. The prototype has no such line. Only that line is masked.',
    mask: ['[data-cause-file]'],
  },
];

// Confirmed by the owner in the same message, with nothing to mask because nothing differs from what the gate compares:
// D3a ("only while Find the cause is open"): a drag across a chart picks the slow time only while Find the cause is open.
// D3b ("keep"): the chart area stays today's (which charts, the scale, zoom and coverage); it is not compared (README.md, "Not compared").
export const confirmed = [
  { id: 'D3a', cite: 'cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H', note: 'A drag on a chart picks the time only while Find the cause is open.' },
  { id: 'D3b', cite: 'cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H', note: 'The chart area stays as it is today.' },
];
