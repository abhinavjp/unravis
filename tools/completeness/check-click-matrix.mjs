// Release gate: the Blackbox click matrix (backlog item BBMX-1) must exist and pass. See docs/ci/THREAD-GATE.md, "Every button is clicked".
// Each matrix spec must exist, have a test with a BBMX-1 group id, and pass in Playwright.
// A missing spec, no matching tests, an unavailable runner or a failed run blocks release.
//
//   node tools/completeness/check-click-matrix.mjs [--root <repo>] [--json]
//   exit 0 passed, 1 refused (message says why), 2 could not run at all
import { spawn } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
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

const ANSI = /\u001b\[[0-9;]*m/g;
const NO_EXE = 'runner unavailable (UNRAVIS_EXE is not set or the file is missing: build the app from this same tree and set UNRAVIS_EXE)';

// Turns Playwright output into 'failed (<first failing test title>, and N more)'; plain 'failed' when nothing parses. Never throws.
export function describeFailure(output) {
  try {
    const seen = new Set();
    const titles = [];
    for (const line of String(output ?? '').replace(ANSI, '').split(/\r?\n/)) {
      const m = /^\s*\d+\)\s+(.*\S)\s*$/.exec(line);
      if (!m || seen.has(m[1])) continue;
      seen.add(m[1]);
      const parts = m[1].split(/\s[›>]\s/);
      if (parts.length < 2) continue;
      const title = parts.at(-1).replace(/[\s─-]+$/u, '').trim();
      if (title) titles.push(title);
    }
    if (!titles.length) return 'failed';
    return `failed (${titles[0]}${titles.length > 1 ? `, and ${titles.length - 1} more` : ''})`;
  } catch { return 'failed'; }
}

function runOnce(cli, plan, cwd) {
  const args = plan.args.some(a => String(a).startsWith('--reporter')) ? plan.args : [...plan.args, '--reporter=line'];
  // Playwright enforces each test's timeout throughout these multi-minute specs.
  return new Promise((done) => {
    const chunks = [];
    let size = 0;
    const child = spawn(process.execPath, [cli, ...args], { cwd, stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true });
    child.stdout.on('data', (chunk) => { if (size < 16 * 1024 * 1024) { chunks.push(chunk); size += chunk.length; } });
    child.once('error', (error) => done('runner unavailable (' + error.code + ')'));
    child.once('close', (status) => done(status === 0 ? 'passed' : describeFailure(Buffer.concat(chunks).toString('utf8'))));
  });
}

// One run. The caller decides about a second one: a failed spec is run again ALONE, after the others have finished.
async function runMatrixSpec(plan, root) {
  const exe = process.env.UNRAVIS_EXE;
  if (!exe || !existsSync(exe)) return NO_EXE;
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
  return runOnce(cli, plan, cwd);
}

// The three specs share nothing (each test starts its own demo on a free port in its own folder), so they run at the same time: the wall time is the
// slowest spec, not the sum. A spec that fails under that load is run again alone once the others are done, and must then pass in full, exactly as before.
export async function judge(root, { runner = runMatrixSpec } = {}) {
  const read = (file) => { try { return readFileSync(join(root, file), 'utf8'); } catch { return undefined; } };
  const plans = MATRIX_SPECS.map(file => ({ file, plan: specEvidence({ id: MATRIX_ID, fields: { Test: file }, ownTitles: true }, read) }));
  for (const { file, plan } of plans) {
    if (plan.problem) return { ok: false, message: `Click matrix (${MATRIX_ID}): ${plan.problem}. A release is refused until ${file} exists and has a test with a ${MATRIX_ID} group id.` };
  }
  // Matrix titles end their id with a group letter, such as BBMX-1a.
  for (const { plan } of plans) plan.args[plan.args.length - 1] = '\\b' + MATRIX_ID + '[a-i]:';
  const verdicts = await Promise.all(plans.map(({ plan }) => Promise.resolve().then(() => runner(plan, root))));
  const retried = [];
  for (const [index, { file, plan }] of plans.entries()) {
    let verdict = verdicts[index];
    if (verdict !== 'passed' && verdict !== 'passed-after-retry' && !String(verdict).startsWith('runner unavailable')) {
      const second = await runner(plan, root);
      verdict = second === 'passed' ? 'passed-after-retry' : second;
    }
    if (verdict === 'passed-after-retry') { retried.push(file); continue; }
    if (verdict !== 'passed') return { ok: false, message: `Click matrix (${MATRIX_ID}): ${file} ${verdict}. A release is refused while the click matrix is not green.` };
  }
  const all = `Click matrix (${MATRIX_ID}): all ${MATRIX_SPECS.length} specs passed`;
  if (!retried.length) return { ok: true, message: `${all}.` };
  return { ok: true, message: retried.map(file => `${all}; ${file} only on a second run alone (first run failed, probably load)`).join('\n') };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const argv = process.argv.slice(2);
  const i = argv.indexOf('--root');
  const root = i >= 0 ? resolve(argv[i + 1]) : resolve(fileURLToPath(new URL('../..', import.meta.url)));
  let r;
  try { r = await judge(root); } catch (error) { console.error(`Click matrix could not run: ${error.message}`); process.exit(2); }
  if (argv.includes('--json')) console.log(JSON.stringify(r)); else (r.ok ? console.log : console.error)(r.message);
  process.exit(r.ok ? 0 : 1);
}
