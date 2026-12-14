// Puts the parsed inputs together into the evidence object (what evidence.json holds and index.html shows).
import { buildInventory, specRows } from './inventory.mjs';
import { loadFidelity } from './fidelity.mjs';
import { loadE2e } from './e2e.mjs';
import { loadUiaudit } from './uiaudit.mjs';

const isImage = (a) => a.contentType.startsWith('image/');
const count = (tests, status) => tests.filter((t) => t.status === status).length;

function totalsOf({ tests, shards, runErrors }) {
  const times = shards.map((s) => s.durationMs).filter((d) => d !== null);
  return {
    tests: tests.length, passed: count(tests, 'passed'), failed: count(tests, 'failed'), skipped: count(tests, 'skipped'),
    flaky: count(tests, 'flaky'), unknown: count(tests, 'unknown'), shards: shards.length, runErrors,
    wallMs: times.length ? Math.max(...times) : null, summedMs: times.length ? times.reduce((a, b) => a + b, 0) : null
  };
}

function notVerified(e) {
  const list = ['Whether the app looks like the approved prototype: this report has no baseline images and compares no pixels. Only attestation files are listed, as recorded.',
    'Anything no test or audit exercised: the inventory only knows screens that the matrix or the uiaudit data name.'];
  if (!e.haveE2e) list.push('No e2e results were given: pass/fail/skip, durations and failures are unknown.');
  else {
    if (!e.passedShots.some((p) => p.attachments.some((a) => a.state !== 'missing'))) list.push('No screenshots of passing tests: the e2e run was probably not made with E2E_EVIDENCE=1.');
    const missing = e.tests.flatMap((t) => t.attachments).filter((a) => a.state === 'missing').length;
    if (missing) list.push(`${missing} attachment file(s) listed in the e2e results were not found on disk (see "missing screenshot" entries; is --e2e-root right?).`);
    if (e.totals.unknown) list.push(`${e.totals.unknown} test(s) have a status this tool does not know.`);
    if (e.totals.runErrors) list.push(`Playwright reported ${e.totals.runErrors} run-level error(s) outside any test; they are not shown here.`);
    if (e.shards.some((s) => s.durationMs === null)) list.push('Some or all shard files have no stats.duration: wall time is unknown or partial.');
  }
  if (!e.uiaudit) list.push('No uiaudit folder was given: looks captured and uiaudit results are unknown.');
  if (!e.matrix) list.push('No matrix was given: the inventory has no area, backlog or linked-spec columns and cannot flag screens without an e2e spec.');
  else list.push('Matrix spec paths are matched to e2e spec files by path ending, not by test content.');
  if (!e.fidelity.registry) list.push('docs/prototypes/registry.json was not found: no design fidelity information.');
  return list;
}

/** o: parsed CLI options plus `matrix` (parsed JSON or null) and `files` (e2e result files). */
export function buildEvidence(o) {
  const shotCtx = { outDir: o.out, copy: o.copyShots, e2eRoot: o.e2eRoot };
  const haveE2e = o.files.length > 0;
  const e2e = haveE2e ? loadE2e(o.files, shotCtx) : { tests: [], shards: [], runErrors: 0 };
  const uiaudit = o.uiaudit ? loadUiaudit(o.uiaudit, shotCtx) : null;
  const specs = specRows(e2e.tests, o.matrix);
  const passedShots = e2e.tests.filter((t) => t.status === 'passed' && t.attachments.some(isImage));
  const fidelity = loadFidelity(o.root);
  const totals = totalsOf(e2e);
  const evidence = {
    schemaVersion: 1,
    generatedAt: o.generatedAt,
    revision: { sha: o.sha, branch: o.branch },
    scope: o.scope,
    inputs: { e2e: o.files.length ? o.files.map((f) => f.split(/[\\/]/).pop()).sort() : [], uiaudit: o.uiaudit ?? null, matrix: o.matrixFile ?? null },
    totals,
    shards: e2e.shards.map(({ shard, file, durationMs }) => ({ shard, file: file.split(/[\\/]/).pop(), durationMs })),
    tests: e2e.tests,
    specs,
    uiauditVerdict: uiaudit?.verdict ?? null,
    inventory: buildInventory({ matrix: o.matrix, uiaudit, specs, tests: e2e.tests, haveE2e }),
    passingTestScreenshots: passedShots.length,
    fidelity
  };
  evidence.notVerified = notVerified({ ...evidence, haveE2e, passedShots, uiaudit, matrix: o.matrix });
  return evidence;
}
