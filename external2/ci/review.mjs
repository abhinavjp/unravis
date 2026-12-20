// CI vehicle only. Records the verdicts of one fidelity run in the runner that holds its images (the gate checks every image's hash
// before it records a verdict). The control file lists what the reviewer opened: each sheet with the pair hash of every picture on it,
// as the evidence branch showed them. A sheet whose pictures differ from that list is not accepted. Then the structural verdicts under
// the gate's own approved review scope, then the readiness check. Usage: node review.mjs <slug> <out-dir> <control.json>
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import path from 'node:path';

const [slug, out, controlFile] = process.argv.slice(2);
const control = JSON.parse(readFileSync(controlFile, 'utf8'));
const plan = (control.review ?? []).find((r) => r.slug === slug);
if (!plan) throw new Error('no review entry for ' + slug);
const report = JSON.parse(readFileSync(path.join(out, 'report.json'), 'utf8'));
const gate = (...args) => {
  console.log('> fidelity-gate ' + args.join(' '));
  try {
    console.log(execFileSync('node', ['tools/prototypes/fidelity-gate.mjs', '--gate', slug, '--out', out, ...args], { encoding: 'utf8' }));
    return 0;
  } catch (error) {
    console.log(error.stdout ?? '', error.stderr ?? '');
    return error.status ?? 1;
  }
};
let refused = 0;
for (const sheet of plan.sheets ?? []) {
  const entries = report.sheets?.[sheet.screen]?.entries ?? [];
  const now = Object.fromEntries(entries.map((e) => [e.id + '|' + e.theme + '|' + e.viewport, e.pairHash]));
  const same = Object.keys(sheet.pairs).length === entries.length && Object.entries(sheet.pairs).every(([k, h]) => now[k] === h);
  if (!same) { console.log('NOT ACCEPTED: sheet ' + sheet.screen + ' shows other pictures than the ones reviewed'); refused++; continue; }
  gate('--accept-sheet', sheet.screen, '--note', sheet.note);
}
if (plan.deviationsNote) gate('--accept-deviations', '--note', plan.deviationsNote);
if (plan.structuralNote) gate('--accept-structural', '--note', plan.structuralNote);
const ready = gate('--check-verdicts');
console.log('review of ' + slug + ': ' + refused + ' sheets refused, check-verdicts exit ' + ready);
