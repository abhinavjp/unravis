// CI vehicle only (external2/fidelity-ci-win, never merged into develop). Records the verdicts of one Windows capture where its images
// are kept, then checks readiness and, when the run is ready, writes the attestation with the repository's own attest.mjs.
// The review is given as JSON (the workflow's "review" input): { "sheets": { "<screenId>": "<digest>" or { "digest", "note" } }, "sheetNote": "...",
// "structuralNote": "..." }. A sheet's digest is the sha256 of its entries "id|theme|viewport=pairHash", sorted and joined by "\n",
// as the reviewer computed it from the report.json of the evidence branch. A sheet whose pictures differ is refused and keeps no verdict.
// Usage: node review-win.mjs <slug> <out-dir> <review.json>
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import path from 'node:path';

const [slug, out, reviewFile] = process.argv.slice(2);
const review = JSON.parse(readFileSync(reviewFile, 'utf8'));
const report = JSON.parse(readFileSync(path.join(out, 'report.json'), 'utf8'));
const run = (script, args) => {
  console.log('> ' + script + ' ' + args.join(' '));
  try {
    console.log(execFileSync('node', [script, ...args], { encoding: 'utf8', maxBuffer: 256 * 1024 * 1024 }));
    return 0;
  } catch (error) {
    console.log(error.stdout ?? '', error.stderr ?? '');
    return error.status ?? 1;
  }
};
const gate = (...args) => run('tools/prototypes/fidelity-gate.mjs', ['--gate', slug, '--out', out, ...args]);
export const sheetDigest = (entries) => createHash('sha256')
  .update(entries.map((e) => e.id + '|' + e.theme + '|' + e.viewport + '=' + e.pairHash).sort().join('\n')).digest('hex');

let refused = 0;
let accepted = 0;
for (const [screen, value] of Object.entries(review.sheets ?? {})) {
  const digest = typeof value === 'string' ? value : value?.digest;
  const note = typeof value === 'string' ? review.sheetNote : [review.sheetNote, value?.note].filter(Boolean).join(' ');
  const entries = report.sheets?.[screen]?.entries ?? [];
  if (!entries.length || sheetDigest(entries) !== digest) { console.log('NOT ACCEPTED: sheet ' + screen + ' shows other pictures than the ones reviewed'); refused++; continue; }
  if (gate('--accept-sheet', screen, '--note', note) === 0) accepted++;
}
if (review.structuralNote) gate('--accept-structural', '--note', review.structuralNote);
const ready = gate('--check-verdicts');
console.log('review of ' + slug + ': ' + accepted + ' sheets accepted, ' + refused + ' refused, check-verdicts exit ' + ready);
if (ready === 0) {
  const attested = run('tools/prototypes/attest.mjs', ['--slug', slug, '--report-dir', out]);
  console.log('attest exit ' + attested);
  process.exitCode = attested;
} else {
  process.exitCode = 1;
}
