// The release gate for the click matrix (check-click-matrix.mjs): missing spec, no BBMX-1 test, runner failures and a pass; then the real CLI.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { MATRIX_ID, MATRIX_SPECS, describeFailure, judge } from './check-click-matrix.mjs';

const cli = fileURLToPath(new URL('./check-click-matrix.mjs', import.meta.url));
const dir = mkdtempSync(join(tmpdir(), 'unravis-click-matrix-'));
const put = (file, text) => {
  mkdirSync(dirname(join(dir, file)), { recursive: true });
  writeFileSync(join(dir, file), text);
};
const lastSpec = MATRIX_SPECS.at(-1);
try {
  let r = await judge(dir, { runner: () => assert.fail('the runner must not start when the spec is missing') });
  assert.equal(r.ok, false); assert.match(r.message, /existing Playwright spec/);

  for (const file of MATRIX_SPECS) put(file, `// ${MATRIX_ID}\ntest('${MATRIX_ID}a: every Blackbox control is clicked', async () => {});\n`);
  put(lastSpec, "test('something else', async () => {});\n");
  r = await judge(dir, { runner: () => assert.fail('the runner must not start when the spec has no id') });
  assert.equal(r.ok, false); assert.match(r.message, new RegExp('must contain ' + MATRIX_ID));

  put(lastSpec, `// ${MATRIX_ID}\ntest('${MATRIX_ID}i: every Blackbox control is clicked', async () => {});\n`);
  const ran = [];
  r = await judge(dir, { runner: (plan) => {
    ran.push(plan.file);
    assert.equal(plan.kind, 'e2e');
    assert.ok(new RegExp(plan.args[3]).test(plan.file.slice('tools/e2e/'.length)));
    assert.match('BBMX-1a: a status row', new RegExp(plan.args.at(-1)));
    assert.match('What to record › BBMX-1i: a picker', new RegExp(plan.args.at(-1)));
    return 'passed';
  } });
  assert.equal(r.ok, true);
  assert.deepEqual(ran, MATRIX_SPECS);
  for (const bad of ['failed', 'runner unavailable (local Playwright is missing)']) {
    r = await judge(dir, { runner: (plan) => plan.file === lastSpec ? bad : 'passed' });
    assert.equal(r.ok, false, bad); assert.ok(r.message.includes(bad)); assert.match(r.message, /refused/);
    assert.ok(r.message.includes(lastSpec));
  }

  // Reasons pass through; a pass only on a second run alone is ok and says so.
  const noExe = 'runner unavailable (UNRAVIS_EXE is not set or the file is missing: build the app from this same tree and set UNRAVIS_EXE)';
  r = await judge(dir, { runner: () => noExe });
  assert.equal(r.ok, false); assert.ok(r.message.includes(noExe)); assert.ok(r.message.includes(MATRIX_SPECS[0]));
  r = await judge(dir, { runner: (plan) => plan.file === MATRIX_SPECS[1] ? 'passed-after-retry' : 'passed' });
  assert.equal(r.ok, true); assert.ok(r.message.includes(MATRIX_SPECS[1])); assert.match(r.message, /only on a second run alone \(first run failed, probably load\)/);
  assert.ok(!r.message.includes(MATRIX_SPECS[0]));
  const why = 'failed (BBMX-1d: the picker opens, and 2 more)';
  r = await judge(dir, { runner: (plan) => plan.file === lastSpec ? why : 'passed' });
  assert.equal(r.ok, false); assert.ok(r.message.includes(why)); assert.ok(r.message.includes(lastSpec)); assert.match(r.message, /refused/);

  // The specs run at the same time; a spec that failed under that load is run again ALONE, after the others finished, and must then pass.
  let running = 0; let peak = 0; let aloneRetry = false; const calls = new Map();
  r = await judge(dir, { runner: async (plan) => {
    const n = (calls.get(plan.file) ?? 0) + 1; calls.set(plan.file, n);
    running += 1; peak = Math.max(peak, running);
    if (n === 2) aloneRetry = running === 1;
    await new Promise((resolve) => setTimeout(resolve, 20));
    running -= 1;
    return plan.file === MATRIX_SPECS[1] && n === 1 ? 'failed (load)' : 'passed';
  } });
  assert.equal(r.ok, true); assert.equal(peak, MATRIX_SPECS.length, 'all specs started together'); assert.equal(aloneRetry, true, 'the retry ran with nothing else running');
  assert.ok(r.message.includes(MATRIX_SPECS[1])); assert.equal(calls.get(MATRIX_SPECS[1]), 2); assert.equal(calls.get(MATRIX_SPECS[0]), 1);
  // A second failure alone is a failure, with its own reason.
  r = await judge(dir, { runner: async (plan) => plan.file === MATRIX_SPECS[1] ? 'failed (BBMX-1b: real bug)' : 'passed' });
  assert.equal(r.ok, false); assert.ok(r.message.includes('BBMX-1b: real bug'));
  // An unavailable runner is not retried.
  let tries = 0;
  r = await judge(dir, { runner: async () => { tries += 1; return 'runner unavailable (x)'; } });
  assert.equal(r.ok, false); assert.equal(tries, MATRIX_SPECS.length);

  // Parsing Playwright's line reporter output; anything unparsable stays plain 'failed'.
  const out = '\u001b[31m  1) [chromium] › specs/x.spec.ts:12:5 › Status › BBMX-1d: the picker opens ────\u001b[39m\n  2) [chromium] › specs/x.spec.ts:40:5 › BBMX-1e: a row\n  3) [chromium] › specs/x.spec.ts:60:5 › BBMX-1f: flow\n  2) [chromium] › specs/x.spec.ts:40:5 › BBMX-1e: a row\n';
  assert.equal(describeFailure(out), 'failed (BBMX-1d: the picker opens, and 2 more)');
  assert.equal(describeFailure('  1) [chromium] › a.spec.ts:1:1 › BBMX-1a: only one'), 'failed (BBMX-1a: only one)');
  for (const junk of ['', 'boom', '  1) no separator', undefined, null]) assert.equal(describeFailure(junk), 'failed');

  // The CLI: exit 1 and the reason when the runner cannot start here (no Playwright in the temp root), exit 1 when the spec is missing.
  let c = spawnSync(process.execPath, [cli, '--root', dir, '--json'], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.equal(JSON.parse(c.stdout).ok, false);
  rmSync(join(dir, lastSpec));
  c = spawnSync(process.execPath, [cli, '--root', dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.match(c.stderr, /BBMX-1/);
  console.log('test-click-matrix ok');
} finally { rmSync(dir, { recursive: true, force: true }); }
