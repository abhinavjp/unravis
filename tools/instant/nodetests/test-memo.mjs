// Self-test of the tool-test memo: a pass is skipped only while every traced input is identical.   node tools/instant/nodetests/test-memo.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { runTests } from '../../ci/run-tool-tests.mjs';
import { Memo } from './memo.mjs';

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'memo-test-'));
const root = path.join(dir, 'tree');
fs.mkdirSync(root);
const W = (f, s) => { fs.mkdirSync(path.dirname(path.join(root, f)), { recursive: true }); fs.writeFileSync(path.join(root, f), s); };
const q = (p) => "'" + p.replaceAll('\\', '/') + "'";
const script = path.join(root, 'probe.mjs'); // inside the traced tree, like a real test file: its own bytes are one of its inputs
fs.writeFileSync(script, `import fs from 'node:fs';
const [root, mode] = process.argv.slice(2);
const read = (f) => fs.readFileSync(root + '/' + f, 'utf8');
if (mode === 'file') { if (read('a.txt') !== 'one') process.exit(3); }
if (mode === 'dir') { if (fs.readdirSync(root + '/d').length > 1) process.exit(3); }
if (mode === 'env') { if (process.env.MEMO_FLAG === 'bad') process.exit(3); }
if (mode === 'copy') { const e = { ...process.env }; void e; }
if (mode === 'missing') { if (fs.existsSync(root + '/flag')) process.exit(3); }
if (mode === 'self-write') { fs.writeFileSync(root + '/w.txt', String(Date.now())); read('w.txt'); }
if (mode === 'fail') process.exit(3);
`);
const cmd = (mode) => `node ${q(script)} ${q(root)} ${mode}`;
const entries = (...modes) => modes.map((m, i) => ({ command: cmd(m), weight: 0, serial: false, index: i }));
W('a.txt', 'one'); W('d/x', ''); 
const memoFile = path.join(dir, 'memo.json');
const run = async (modes, env = {}) => {
  const saved = { ...process.env }; Object.assign(process.env, env);
  const memo = new Memo({ root, file: memoFile });
  const out = [];
  try { const code = await runTests(entries(...modes), 2, (b) => out.push(b), false, false, false, memo); return { code, text: out.join(''), memo }; }
  finally { for (const k of Object.keys(env)) delete process.env[k]; Object.assign(process.env, saved); memo.close(); }
};
const skipped = (r, mode) => r.text.includes(`[skipped] ${cmd(mode)}`);

let n = 0;
const ok = async (name, fn) => { await fn(); n++; console.log(`ok ${name}`); };

try {
  await ok('first run executes, second run with identical inputs is skipped', async () => {
    const a = await run(['file', 'dir', 'env', 'missing']);
    assert.equal(a.code, 0, a.text);
    assert.ok(!a.text.includes('[skipped]'));
    const b = await run(['file', 'dir', 'env', 'missing']);
    for (const m of ['file', 'dir', 'env', 'missing']) assert.ok(skipped(b, m), `${m}: ${b.text}`);
  });
  await ok('a changed read file runs it again, and an unrelated file does not', async () => {
    W('unrelated.txt', 'x');
    assert.ok(skipped(await run(['file']), 'file'));
    W('a.txt', 'two');
    const r = await run(['file']);
    assert.ok(!skipped(r, 'file'));
    assert.equal(r.code, 1, 'a.txt was changed to something the test rejects: it must fail, not be skipped');
    W('a.txt', 'one');
    const again = await run(['file']);
    assert.equal(again.code, 0, again.text);
    assert.ok(!skipped(again, 'file'), 'a failure is never recorded as a pass');
    assert.ok(skipped(await run(['file']), 'file'));
  });
  await ok('a new file in a listed directory runs it again', async () => {
    assert.ok(skipped(await run(['dir']), 'dir'));
    W('d/y', '');
    const r = await run(['dir']);
    assert.ok(!skipped(r, 'dir'));
    assert.equal(r.code, 1);
    fs.rmSync(path.join(root, 'd/y'));
  });
  await ok('an environment variable the test looks at is part of the key; copying the environment is not', async () => {
    assert.ok(skipped(await run(['env']), 'env'));
    assert.ok(!skipped(await run(['env'], { MEMO_FLAG: 'good' }), 'env'));
    assert.ok(skipped(await run(['env'], { MEMO_FLAG: 'good' }), 'env'));
    const a = await run(['copy']);
    const b = await run(['copy'], { UNRELATED_VAR: '1' });
    assert.ok(skipped(b, 'copy'), a.text + b.text);
  });
  await ok('creating a file the test looked for (and did not find) runs it again', async () => {
    assert.ok(skipped(await run(['missing']), 'missing'));
    W('flag', '');
    const r = await run(['missing']);
    assert.ok(!skipped(r, 'missing'));
    assert.equal(r.code, 1);
    fs.rmSync(path.join(root, 'flag'));
  });
  await ok('a command that writes what it reads is never recorded', async () => {
    await run(['self-write']);
    assert.ok(!skipped(await run(['self-write']), 'self-write'));
  });
  await ok('a command that starts a non-Node tool in the repository is never skipped', async () => {
    const opaque = path.join(root, 'opaque.mjs');
    fs.writeFileSync(opaque, `import { spawnSync } from 'node:child_process'; import fs from 'node:fs'; fs.readFileSync(process.argv[2] + '/a.txt'); spawnSync('git', ['--version'], { cwd: process.argv[2] });`);
    const c = `node ${q(opaque)} ${q(root)}`;
    const e = [{ command: c, weight: 0, serial: false, index: 0 }];
    for (let i = 0; i < 2; i++) {
      const memo = new Memo({ root, file: memoFile }); const out = [];
      await runTests(e, 1, (b) => out.push(b), false, false, false, memo);
      assert.ok(!out.join('').includes('[skipped]'), 'run ' + i);
      memo.close();
    }
  });
  await ok('a corrupt or missing memo file means "run everything", never an error', async () => {
    fs.writeFileSync(memoFile, '{not json');
    const r = await run(['file']);
    assert.equal(r.code, 0, r.text);
    assert.ok(!skipped(r, 'file'));
  });
} finally {
  fs.rmSync(dir, { recursive: true, force: true });
}
console.log(`${n} checks passed`);
