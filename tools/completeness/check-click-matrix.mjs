// Release gate: the Blackbox click matrix (backlog item BBMX-1) must exist and pass. See docs/ci/THREAD-GATE.md, "Every button is clicked".
// Each matrix spec must exist, have a test with a BBMX-1 group id, and pass in Playwright.
// A missing spec, no matching tests, an unavailable runner or a failed run blocks release.
//
//   node tools/completeness/check-click-matrix.mjs [--root <repo>] [--json]
//   exit 0 passed, 1 refused (message says why), 2 could not run at all
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { specEvidence } from './lib/specs.mjs';

export const MATRIX_ID = 'BBMX-1';
export const MATRIX_SPECS = [
  'tools/e2e/specs/bb-click-matrix-this-pc.spec.ts',
  'tools/e2e/specs/bb-click-matrix-status.spec.ts',
  'tools/e2e/specs/bb-click-matrix-flows.spec.ts',
];

function runMatrixSpec(plan, root) {
  const cwd = join(root, 'tools/e2e');
  const require = createRequire(join(cwd, 'package.json'));
  let playwright;
  try {
    playwright = require.resolve('@playwright/test/package.json');
  } catch (error) {
    if (error.code === 'MODULE_NOT_FOUND') return 'runner unavailable (local Playwright is missing)';
    throw error;
  }
  const cli = join(dirname(playwright), JSON.parse(readFileSync(playwright, 'utf8')).bin.playwright);
  // Playwright enforces each test's timeout throughout these multi-minute specs.
  const result = spawnSync(process.execPath, [cli, ...plan.args], { cwd, stdio: 'ignore', windowsHide: true });
  if (result.error) return 'runner unavailable (' + result.error.code + ')';
  return result.status === 0 ? 'passed' : 'failed';
}

export function judge(root, { runner = runMatrixSpec } = {}) {
  const read = (file) => { try { return readFileSync(join(root, file), 'utf8'); } catch { return undefined; } };
  const plans = MATRIX_SPECS.map(file => ({ file, plan: specEvidence({ id: MATRIX_ID, fields: { Test: file } }, read) }));
  for (const { file, plan } of plans) {
    if (plan.problem) return { ok: false, message: `Click matrix (${MATRIX_ID}): ${plan.problem}. A release is refused until ${file} exists and has a test with a ${MATRIX_ID} group id.` };
  }
  for (const { file, plan } of plans) {
    // Matrix titles end their id with a group letter, such as BBMX-1a.
    plan.args[plan.args.length - 1] = '\\b' + MATRIX_ID + '[a-i]:';
    const verdict = runner(plan, root);
    if (verdict !== 'passed') return { ok: false, message: `Click matrix (${MATRIX_ID}): ${file} ${verdict}. A release is refused while the click matrix is not green.` };
  }
  return { ok: true, message: `Click matrix (${MATRIX_ID}): all ${MATRIX_SPECS.length} specs passed.` };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const argv = process.argv.slice(2);
  const i = argv.indexOf('--root');
  const root = i >= 0 ? resolve(argv[i + 1]) : resolve(fileURLToPath(new URL('../..', import.meta.url)));
  let r;
  try { r = judge(root); } catch (error) { console.error(`Click matrix could not run: ${error.message}`); process.exit(2); }
  if (argv.includes('--json')) console.log(JSON.stringify(r)); else (r.ok ? console.log : console.error)(r.message);
  process.exit(r.ok ? 0 : 1);
}
