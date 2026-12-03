// Release gate: the Blackbox click matrix (backlog item BBMX-1) must exist and pass. See docs/ci/THREAD-GATE.md, "Every button is clicked".
// It reuses the completeness R4 runner (lib/specs.mjs): the spec must exist, its test titles must carry the id, and Playwright must pass it.
// Fail closed: a missing spec, a spec with no BBMX-1 test, a runner that cannot start (Playwright missing) and a red run all refuse.
//
//   node tools/completeness/check-click-matrix.mjs [--root <repo>] [--json]
//   exit 0 passed, 1 refused (message says why), 2 could not run at all
import { readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { runNamedSpec, specEvidence } from './lib/specs.mjs';

export const MATRIX_ID = 'BBMX-1';
export const MATRIX_SPEC = 'tools/e2e/specs/bb-click-matrix.spec.ts';

/** Pure enough to test: `runner` stands in for runNamedSpec. Returns {ok, message}. */
export function judge(root, { runner = runNamedSpec } = {}) {
  const read = (file) => { try { return readFileSync(join(root, file), 'utf8'); } catch { return undefined; } };
  const plan = specEvidence({ id: MATRIX_ID, fields: { Test: MATRIX_SPEC } }, read);
  if (plan.problem) return { ok: false, message: `Click matrix (${MATRIX_ID}): ${plan.problem}. A release is refused until ${MATRIX_SPEC} exists and has a test whose title carries ${MATRIX_ID}.` };
  const verdict = runner(plan, root);
  if (verdict === 'passed') return { ok: true, message: `Click matrix (${MATRIX_ID}): ${MATRIX_SPEC} passed.` };
  return { ok: false, message: `Click matrix (${MATRIX_ID}): ${MATRIX_SPEC} ${verdict}. A release is refused while the click matrix is not green (a runner that cannot start counts as not green).` };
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
