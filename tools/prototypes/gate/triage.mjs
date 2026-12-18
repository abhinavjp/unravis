// What of a fidelity-gate run really needs a person (or an AI) to look at, worked out by code only. Read-only: it never writes a verdict.
//
// A gate run has thousands of states but far fewer distinct picture pairs (two states with the same prototype and built picture share a
// pairHash). Each distinct pair lands in exactly one class, tested in this order:
//   carry     byte-identical to a pair of the last attested run (same pairHash): it was judged then, nothing changed.
//   clean     the gate's own checks found nothing: status PASS, only INFO differences, no deviation used, and the picture compared with
//             no changed block (or within the screen's measured limit).
//   unchecked a state the test cannot reach (an approved "LIM" limitation): listed, never judged here.
//   look      everything else: a deviation is in play, a non-INFO difference, a size change, a picture not compared, or a status other than PASS
//             (a picture with more changed blocks than the screen's limit already makes the gate say FAIL).
// `look` pairs are grouped by a fingerprint (screen, size, theme, the non-INFO differences, the changed picture blocks): the same change on
// the same screen shape is looked at once. Nothing is judged equal by a tolerance here; each class only uses what the gate already decided,
// so the number of looks can drop without a difference ever being called fine. test-triage.mjs injects defects to prove it.
import { readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const isInfo = (d) => d.severity === 'INFO';

/** The class of one state of a gate report, given the pair hashes of the last attested run. */
export function classify(state, carried = new Set()) {
  if (carried.has(state.pairHash)) return 'carry';
  const picture = state.picture ?? {};
  if ((state.deviations ?? []).some((d) => /^LIM-/.test(d))) return 'unchecked';
  const clean = state.status === 'PASS' && (state.diffs ?? []).every(isInfo) && !(state.deviations ?? []).length;
  if (clean && picture.checked && !picture.sizeDiffers) return 'clean';
  return 'look';
}

/** The fingerprint of a `look` pair: what a reviewer would see differ. */
export function fingerprint(state) {
  const picture = state.picture ?? {};
  return JSON.stringify([state.screenId, state.viewport, state.theme, state.status, (state.diffs ?? []).filter((d) => !isInfo(d)),
    state.deviations ?? [], picture.checked ? [picture.changed, picture.changedBox, !!picture.sizeDiffers] : picture.reason ?? null]);
}

/** Numbers and the groups to look at, for a report object and the report of the last attested run (or none). */
export function triageReport(report, previous = null) {
  const carried = new Set((previous?.states ?? []).map((s) => s.pairHash));
  const pairs = new Map();
  for (const state of report.states) if (!pairs.has(state.pairHash)) pairs.set(state.pairHash, state);
  const counts = { states: report.states.length, notPass: report.states.filter((s) => s.status !== 'PASS').length, pairs: pairs.size, carry: 0, clean: 0, unchecked: 0, look: 0 };
  const groups = new Map();
  for (const [hash, state] of pairs) {
    const cls = classify(state, carried);
    counts[cls]++;
    if (cls !== 'look') continue;
    const key = fingerprint(state);
    const group = groups.get(key) ?? { screen: state.screenId, viewport: state.viewport, theme: state.theme, pairs: [] };
    group.pairs.push(hash);
    groups.set(key, group);
  }
  return { ...counts, needsLook: groups.size, groups: [...groups.values()].sort((a, b) => b.pairs.length - a.pairs.length) };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [dir, ...flags] = process.argv.slice(2);
  const at = (flag) => flags.indexOf(flag) >= 0 ? flags[flags.indexOf(flag) + 1] : '';
  if (!dir) { console.error('usage: node tools/prototypes/gate/triage.mjs <gate report folder> [--previous <folder of the last attested run>] [--out <file.json>]'); process.exit(2); }
  const read = async (folder) => JSON.parse(await readFile(path.join(folder, 'report.json'), 'utf8'));
  const result = triageReport(await read(dir), at('--previous') ? await read(at('--previous')) : null);
  if (at('--out')) await writeFile(at('--out'), JSON.stringify(result));
  console.log(`states ${result.states} (${result.notPass} not PASS), distinct pairs ${result.pairs}: carry ${result.carry}, clean ${result.clean}, ` +
    `not exercised ${result.unchecked}, to look at ${result.look} pairs in ${result.needsLook} groups`);
  process.exit(result.notPass ? 1 : 0);
}
