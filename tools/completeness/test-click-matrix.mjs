// The release gate for the click matrix (check-click-matrix.mjs): missing spec, no BBMX-1 test, runner failures and a pass; then the real CLI.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { MATRIX_ID, MATRIX_SPECS, judge } from './check-click-matrix.mjs';

const cli = fileURLToPath(new URL('./check-click-matrix.mjs', import.meta.url));
const dir = mkdtempSync(join(tmpdir(), 'unravis-click-matrix-'));
const put = (file, text) => {
  mkdirSync(dirname(join(dir, file)), { recursive: true });
  writeFileSync(join(dir, file), text);
};
const lastSpec = MATRIX_SPECS.at(-1);
try {
  let r = judge(dir, { runner: () => assert.fail('the runner must not start when the spec is missing') });
  assert.equal(r.ok, false); assert.match(r.message, /existing Playwright spec/);

  for (const file of MATRIX_SPECS) put(file, `// ${MATRIX_ID}\ntest('${MATRIX_ID}a: every Blackbox control is clicked', async () => {});\n`);
  put(lastSpec, "test('something else', async () => {});\n");
  r = judge(dir, { runner: () => assert.fail('the runner must not start when the spec has no id') });
  assert.equal(r.ok, false); assert.match(r.message, new RegExp('must contain ' + MATRIX_ID));

  put(lastSpec, `// ${MATRIX_ID}\ntest('${MATRIX_ID}i: every Blackbox control is clicked', async () => {});\n`);
  const ran = [];
  r = judge(dir, { runner: (plan) => {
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
    r = judge(dir, { runner: (plan) => plan.file === lastSpec ? bad : 'passed' });
    assert.equal(r.ok, false, bad); assert.ok(r.message.includes(bad)); assert.match(r.message, /refused/);
    assert.ok(r.message.includes(lastSpec));
  }

  // The CLI: exit 1 and the reason when the runner cannot start here (no Playwright in the temp root), exit 1 when the spec is missing.
  let c = spawnSync(process.execPath, [cli, '--root', dir, '--json'], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.equal(JSON.parse(c.stdout).ok, false);
  rmSync(join(dir, lastSpec));
  c = spawnSync(process.execPath, [cli, '--root', dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.match(c.stderr, /BBMX-1/);
  console.log('test-click-matrix ok');
} finally { rmSync(dir, { recursive: true, force: true }); }
