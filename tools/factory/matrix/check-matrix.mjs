// node tools/factory/matrix/check-matrix.mjs [--root R] [--json] [--write-baseline]
// Exit 0 ok, 1 problems, 2 usage. Hard failures are never baselined; the ratchet gaps are compared with baseline.json. See README.md.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildMatrix, fsIo } from './lib/matrix.mjs';
import { defaultRoot, parseArgs } from './build-matrix.mjs';

export const BASELINE = 'tools/factory/matrix/baseline.json';
const BASELINE_NOTE = 'initial baseline 2026-12-06';

/** The gaps that are compared with the baseline, keyed "<kind>:<name>". */
export function ratchetGaps(m) {
  return [...m.gaps.areaScreensNoSpec.map((a) => `areaScreensNoSpec:${a}`), ...m.gaps.specNoBacklog.map((s) => `specNoBacklog:${s}`)].sort();
}

/** Hard failures: [{kind, item, question}]. Unticked backlog items only warn (second list). */
export function hardFailures(m) {
  const fails = [];
  const add = (kind, item, question) => fails.push({ kind, item, question });
  for (const s of m.gaps.specUnmapped) add('specUnmapped', s, `Spec ${s} is in no area: which journey does it test? Add it to tools/ci/impact-map.json e2e.specs.`);
  for (const x of m.gaps.specUnknownArea) {
    const [s, a] = x.split(':');
    add('specUnknownArea', x, `Spec ${s} maps to area "${a}", which e2e.areas does not define: fix the name, or define the area (with its web paths) in tools/ci/impact-map.json.`);
  }
  for (const id of m.gaps.screenUnmapped) add('screenUnmapped', id, `Screen ${id} matches no uiaudit glob: which area shows it? Add a glob to tools/ci/impact-map.json uiaudit.areas (use no-e2e if no browser test is needed).`);
  for (const s of m.gaps.mapStaleSpec) add('mapStaleSpec', s, `The map names spec ${s} but the file does not exist: was it renamed or deleted? Fix or remove it in tools/ci/impact-map.json e2e.specs.`);
  const warnings = [];
  for (const b of m.backlog) for (const t of b.testsMissing) {
    if (b.ticked) add('backlogTestMissing', `${b.id}:${t}`, `${b.id} is ticked but its Test: file ${t} does not exist: fix the path in docs/BACKLOG.md or restore the test.`);
    else warnings.push(`${b.id} (not ticked) cites a missing test file ${t}`);
  }
  return { fails, warnings };
}

const RATCHET_QUESTION = {
  areaScreensNoSpec: (n) => `Area ${n} has screens but no spec: add a spec for it to tools/ci/impact-map.json e2e.specs, or move its screens to no-e2e in uiaudit.areas.`,
  specNoBacklog: (n) => `Spec ${n} is cited by no backlog item: add it as the Test: of the item it proves in docs/BACKLOG.md.`,
};

/** Compares the ratchet gaps with the baseline object; returns problems [{kind, item, question}]. */
export function ratchetProblems(m, baseline) {
  const current = new Set(ratchetGaps(m));
  const known = new Set(Object.keys(baseline.gaps || {}));
  const out = [];
  for (const k of [...current].sort()) if (!known.has(k)) {
    const [kind, ...rest] = k.split(':');
    out.push({ kind: `new ${kind}`, item: k, question: RATCHET_QUESTION[kind](rest.join(':')) });
  }
  for (const k of [...known].sort()) if (!current.has(k)) out.push({ kind: 'staleBaseline', item: k, question: `The gap ${k} no longer exists: good, remove it from baseline.json so the ratchet tightens.` });
  return out;
}

export function check(m, baselineText) {
  const { fails, warnings } = hardFailures(m);
  const problems = [...fails];
  if (baselineText === null) problems.push({ kind: 'baselineMissing', item: BASELINE, question: `${BASELINE} is missing: fix the hard failures, then create it once with --write-baseline.` });
  else {
    let baseline;
    try { baseline = JSON.parse(baselineText); } catch { baseline = null; }
    if (!baseline || baseline.schema !== 1 || typeof baseline.gaps !== 'object') problems.push({ kind: 'baselineInvalid', item: BASELINE, question: `${BASELINE} is not {schema:1, gaps:{...}}.` });
    else problems.push(...ratchetProblems(m, baseline));
  }
  return { problems, warnings };
}

function summary(m, problems, warnings) {
  const rows = [['areas', m.areas.length], ['specs', m.specs.length], ['screens', m.screens.length], ['backlog items with Test:', m.backlog.length],
    ...Object.entries(m.gaps).map(([k, v]) => [`gap ${k}`, v.length]), ['problems', problems.length], ['warnings', warnings.length]];
  return rows.map(([k, v]) => `  ${k.padEnd(28)} ${String(v).padStart(5)}`).join('\n');
}

function main(argv) {
  const args = parseArgs(argv, ['--root'], ['--json', '--write-baseline']);
  if (!args) { console.error('usage: node tools/factory/matrix/check-matrix.mjs [--root R] [--json] [--write-baseline]'); return 2; }
  const root = path.resolve(args.root || defaultRoot);
  const m = buildMatrix(root, fsIo(root));
  const file = path.join(root, BASELINE);
  const baselineText = fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : null;

  if (args['write-baseline']) {
    const { fails } = hardFailures(m);
    if (fails.length) { for (const f of fails) console.error(`${f.kind}: ${f.question}`); console.error('Refusing to write baseline.json while hard failures exist.'); return 1; }
    if (baselineText !== null) { console.error(`${BASELINE} already exists: edit it by hand (the ratchet only tightens).`); return 1; }
    const gaps = Object.fromEntries(ratchetGaps(m).map((k) => [k, BASELINE_NOTE]));
    fs.writeFileSync(file, JSON.stringify({ schema: 1, gaps }, null, 2) + '\n');
    console.log(`wrote ${BASELINE} with ${Object.keys(gaps).length} gaps`);
    return 0;
  }

  const { problems, warnings } = check(m, baselineText);
  if (args.json) console.log(JSON.stringify({ ok: problems.length === 0, problems, warnings, gaps: m.gaps }, null, 2));
  else {
    console.log(summary(m, problems, warnings));
    for (const w of warnings) console.log(`warning: ${w}`);
    for (const p of problems) console.log(`FAIL ${p.kind} ${p.item}\n  ${p.question}`);
    console.log(problems.length ? 'check-matrix: FAILED' : 'check-matrix ok');
  }
  return problems.length ? 1 : 0;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) process.exit(main(process.argv.slice(2)));
