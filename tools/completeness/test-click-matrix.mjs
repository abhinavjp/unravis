// The release gate for the click matrix (check-click-matrix.mjs): missing spec, no BBMX-1 test, runner failures and a pass; then the real CLI.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { MATRIX_ID, MATRIX_SPEC, judge } from './check-click-matrix.mjs';

const cli = fileURLToPath(new URL('./check-click-matrix.mjs', import.meta.url));
const dir = mkdtempSync(join(tmpdir(), 'unravis-click-matrix-'));
const put = (text) => { mkdirSync(dirname(join(dir, MATRIX_SPEC)), { recursive: true }); writeFileSync(join(dir, MATRIX_SPEC), text); };
try {
  let r = judge(dir, { runner: () => assert.fail('the runner must not start when the spec is missing') });
  assert.equal(r.ok, false); assert.match(r.message, /existing Playwright spec/);

  put("test('something else', async () => {});\n");
  r = judge(dir, { runner: () => assert.fail('the runner must not start when the spec has no id') });
  assert.equal(r.ok, false); assert.match(r.message, new RegExp('must contain ' + MATRIX_ID));

  put(`test('${MATRIX_ID} every Blackbox control is clicked', async () => {});\n`);
  r = judge(dir, { runner: (plan) => { assert.equal(plan.kind, 'e2e'); assert.ok(plan.args.includes(MATRIX_ID.replace('-', '-')) || plan.args.some((a) => a.includes(MATRIX_ID))); return 'passed'; } });
  assert.equal(r.ok, true);
  for (const bad of ['failed', 'timed out after 90 seconds', 'runner unavailable (local Playwright is missing)']) {
    r = judge(dir, { runner: () => bad });
    assert.equal(r.ok, false, bad); assert.ok(r.message.includes(bad)); assert.match(r.message, /refused/);
  }

  // The CLI: exit 1 and the reason when the runner cannot start here (no Playwright in the temp root), exit 1 when the spec is missing.
  let c = spawnSync(process.execPath, [cli, '--root', dir, '--json'], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.equal(JSON.parse(c.stdout).ok, false);
  rmSync(join(dir, MATRIX_SPEC));
  c = spawnSync(process.execPath, [cli, '--root', dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(c.status, 1); assert.match(c.stderr, /BBMX-1/);
  console.log('test-click-matrix ok');
} finally { rmSync(dir, { recursive: true, force: true }); }
