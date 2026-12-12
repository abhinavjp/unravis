#!/usr/bin/env node
// Instant impact matrix: build, check, explain.
//   node tools/instant/matrix/cli.mjs build [--out file]          the matrix as JSON (byte-stable)
//   node tools/instant/matrix/cli.mjs check [--json] [--write-baseline] [--against <ref>]   exit 0 ok, 1 problems, 2 usage
//   node tools/instant/matrix/cli.mjs why <file> ... | --base <ref> [--head <ref>]   the chain for changed files
// Reads the Go index (tools/instant/goidx, cached in the Instant state folder), entrypoints.json, impact-map.json, the e2e specs and
// risk-map.json. Self-test: node tools/instant/test-instant.mjs.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { indexTree, git, root } from '../lib/index.mjs';
import { buildMatrix, checkMatrix, explain, loadInputs } from './matrix.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const baselinePath = path.join(here, 'baseline.json');

export function build() {
  const idx = indexTree();
  const mod = (fs.readFileSync(path.join(root, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m) || [])[1];
  const inputs = loadInputs(root, idx.files, mod);
  const m = buildMatrix(inputs);
  return { m, inputs, idx };
}

const strip = ({ _graph, ...rest }) => rest;

function main() {
  const a = process.argv.slice(2);
  const cmd = a[0];
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  if (!['build', 'check', 'why'].includes(cmd)) { console.error('usage: cli.mjs build|check|why'); process.exit(2); }
  const t0 = Date.now();
  const { m, inputs, idx } = build();
  if (cmd === 'build') {
    const out = JSON.stringify(strip(m), null, 1) + '\n';
    const o = opt('--out', '');
    if (o) fs.writeFileSync(o, out); else process.stdout.write(out);
    console.error(`matrix: ${m.counts.packages} packages, ${m.counts.goTests} Go tests, ${m.counts.features} features, ${m.counts.journeys} journeys (index ${idx.parsed} of ${idx.total} files parsed, ${(Date.now() - t0) / 1000}s)`);
    return;
  }
  if (cmd === 'why') {
    let files = a.slice(1).filter((x) => !x.startsWith('--') && a[a.indexOf(x) - 1] !== '--base' && a[a.indexOf(x) - 1] !== '--head');
    const base = opt('--base', '');
    if (base) files = git(['diff', '--no-renames', '--name-only', base, opt('--head', 'HEAD')]).split('\n').filter(Boolean);
    console.log(JSON.stringify(explain(m, files, idx.files), null, 1));
    return;
  }
  const res = checkMatrix(m, { map: inputs.map, risk: inputs.risk, root });
  const base = fs.existsSync(baselinePath) ? JSON.parse(fs.readFileSync(baselinePath, 'utf8')) : null;
  if (a.includes('--write-baseline')) {
    if (res.hard.length) { console.error('refusing to write a baseline while hard failures exist:\n' + res.hard.join('\n')); process.exit(1); }
    if (base) { console.error('baseline.json already exists: edit it by hand only to REMOVE entries'); process.exit(1); }
    fs.writeFileSync(baselinePath, JSON.stringify({ about: 'Known gaps of the Instant impact matrix. This list may only shrink: a new gap fails the check, a gap that is gone must be removed from here.', gaps: res.gaps }, null, 1) + '\n');
    console.log(`wrote ${path.relative(root, baselinePath)} with ${res.gaps.length} gaps`);
    return;
  }
  const known = new Set(base?.gaps || []);
  const fresh = res.gaps.filter((g) => !known.has(g));
  const gone = [...known].filter((g) => !res.gaps.includes(g));
  // The baseline may only shrink. --against <ref> compares it with the one at a base revision, so a hand edit that ADDS a known gap
  // (instead of a test or a mapping) fails in review.
  const against = opt('--against', '');
  let grew = [];
  if (against) {
    try {
      const old = JSON.parse(git(['show', `${against}:tools/instant/matrix/baseline.json`]));
      const oldSet = new Set(old.gaps || []);
      grew = [...known].filter((g) => !oldSet.has(g));
    } catch { /* no baseline at that revision yet: this change creates it */ }
  }
  const problems = [...grew.map((g) => `FAIL baseline grew against ${against}: ${g} (a baseline entry may only be removed)`), ...res.hard.map((h) => `FAIL ${h}`), ...fresh.map((g) => `FAIL new gap ${g}: add a test or map it; do not add it to baseline.json`), ...gone.map((g) => `FAIL gap fixed, remove it from tools/instant/matrix/baseline.json: ${g}`)];
  if (a.includes('--json')) console.log(JSON.stringify({ hard: res.hard, newGaps: fresh, fixedGaps: gone, knownGaps: res.gaps.length }, null, 1));
  else { for (const p of problems) console.error(p); console.log(`matrix check: ${problems.length ? 'PROBLEMS' : 'ok'} (${res.hard.length} hard, ${fresh.length} new gaps, ${gone.length} fixed gaps, ${res.gaps.length} known gaps; ${m.counts.packages} packages, ${m.counts.features} features)`); }
  process.exit(problems.length ? 1 : 0);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
