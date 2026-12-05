// Self-test for fidelity.mjs. Run: node tools/prototypes/test-fidelity.mjs
// Needs Playwright + Chromium; on this PC set PRECHECK_NODE_MODULES=D:\Projects\api-audit-explorer\tools\e2e\node_modules
// Exits 0 on pass, 1 on assertion failure, 2 if the browser/Playwright cannot be found (never a silent pass).
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'fidelity-test-'));
const fixture = (n) => path.join(here, 'testdata', n);
const run = (tag, proto, built) => {
  const r = spawnSync(process.execPath, [path.join(here, 'fidelity.mjs'), '--proto', fixture(proto), '--built', fixture(built), '--state', 'more=#more', '--out', path.join(tmp, tag)], { encoding: 'utf8', timeout: 180000 });
  return { status: r.status, text: `${r.stdout}\n${r.stderr}` };
};
const driven = (proto, built) => {
  const r = spawnSync(process.execPath, [path.join(here, 'fidelity.mjs'), '--proto', fixture(proto), '--built', fixture(built), '--drive', fixture('fid-drive.mjs'), '--out', path.join(tmp, 'drive')], { encoding: 'utf8', timeout: 180000 });
  return { status: r.status, text: `${r.stdout}
${r.stderr}` };
};
let code = 0;
try {
  const diff = run('diff', 'fid-proto.html', 'fid-built.html');
  const same = run('same', 'fid-proto.html', 'fid-proto.html');
  for (const [n, r] of [['diff', diff], ['same', same]]) {
    if (r.status === 2) { console.error(`test-fidelity: tooling problem running ${n} (no Playwright/browser?):\n${r.text}`); code = 2; }
  }
  if (!code) {
    assert.equal(diff.status, 1, `proto vs built should exit 1\n${diff.text}`);
    assert.match(diff.text, /^FAIL .*container/m, `missing container FAIL\n${diff.text}`);
    assert.match(diff.text, /^FAIL .*radio/m, `missing radio FAIL\n${diff.text}`);
    assert.equal(same.status, 0, `proto vs proto should exit 0\n${same.text}`);
    assert.doesNotMatch(same.text, /^FAIL /m, `proto vs proto should have no FAIL\n${same.text}`);
    for (const f of ['initial-proto-1440.png', 'initial-built-390.png', 'initial-1440-side-by-side.png', 'more-390-side-by-side.png']) {
      assert.ok(fs.existsSync(path.join(tmp, 'same', f)), `missing output ${f}`);
    }
    const dr = driven('fid-proto.html', 'fid-proto.html');
    assert.equal(dr.status, 0, `--drive proto vs proto should exit 0
${dr.text}`);
    assert.ok(fs.existsSync(path.join(tmp, 'drive', 'more-1440-side-by-side.png')), 'missing --drive output');
    console.log('test-fidelity: OK');
  }
} catch (e) {
  console.error(e.message || e);
  code = 1;
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
process.exit(code);
