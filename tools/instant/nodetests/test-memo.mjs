// Self-test of the tool-test memo: a pass is skipped only while every traced input is identical.   node tools/instant/nodetests/test-memo.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { runTests } from '../../ci/run-tool-tests.mjs';
import { Memo, keyOf, rootClass } from './memo.mjs';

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
if (mode === 'envwrite') { process.env.MEMO_SET = 'x'; if (process.env.MEMO_SET !== 'x') process.exit(3); delete process.env.MEMO_SET; Object.assign(process.env, { MEMO_B: '1' }); if (process.env.MEMO_B !== '1') process.exit(3); }
if (mode === 'promisified') { const { promisify } = await import('node:util'); const cp = await import('node:child_process'); const { stdout } = await promisify(cp.execFile)(process.execPath, ['-e', 'process.stdout.write("hi")'], { env: { PATH: process.env.PATH } }); if (stdout !== 'hi') process.exit(3); }
if (mode === 'copy') { const e = { ...process.env }; void e; }
if (mode === 'missing') { if (fs.existsSync(root + '/flag')) process.exit(3); }
if (mode === 'self-write') { fs.writeFileSync(root + '/w.txt', String(Date.now())); read('w.txt'); }
if (mode === 'fail') process.exit(3);
if (mode === 'deep') { if (fs.readdirSync(root + '/d', { recursive: true }).length > 4) process.exit(3); }
if (mode === 'native') { fs.realpathSync.native(root + '/d/native'); }
if (mode === 'untraced') { const cp = await import('node:child_process'); cp.spawnSync(process.execPath, [root + '/child.mjs', root], { env: { PATH: process.env.PATH } }); }
if (mode === 'fork') { const cp = await import('node:child_process'); await new Promise((r) => cp.fork(root + '/child.mjs', [root], { env: { PATH: process.env.PATH } }).on('exit', r)); }
if (mode === 'killed') { const cp = await import('node:child_process'); const c = cp.spawn(process.execPath, [root + '/child.mjs', root, 'hang']); await new Promise((r) => setTimeout(r, 1500)); c.kill('SIGKILL'); }
`);
const cmd = (mode) => `node ${q(script)} ${q(root)} ${mode}`;
const entries = (...modes) => modes.map((m, i) => ({ command: cmd(m), weight: 0, serial: false, index: i }));
W('a.txt', 'one'); W('d/x', ''); W('child.mjs', `import fs from 'node:fs'; const [root, m] = process.argv.slice(2); fs.readFileSync(root + '/a.txt'); fs.readFileSync(root + '/hidden.txt'); if (m === 'hang') setInterval(() => {}, 1000);`); W('hidden.txt', 'h');

const memoFile = path.join(dir, 'memo.json');
const run = async (modes, env = {}) => {
  await new Promise((r) => setTimeout(r, 40)); // inputs written less than a clock tick before a run are (rightly) not trusted; the test must not depend on that window
  const saved = { ...process.env }; Object.assign(process.env, env);
  const memo = new Memo({ root, file: memoFile });
  const out = [];
  try { const code = await runTests(entries(...modes), 2, (b) => out.push(b), false, false, false, memo); return { code, text: out.join(''), memo }; }
  finally { for (const k of Object.keys(env)) delete process.env[k]; Object.assign(process.env, saved); memo.close(); }
};
const skipped = (r, mode) => { const yes = r.text.includes(`[skipped] ${cmd(mode)}`); if (!yes) lastWhy = `${mode}: ${new Memo({ root, file: memoFile }).decide(cmd(mode))}`; return yes; };
let lastWhy = '';
process.on('exit', (c) => { if (c) console.error('last memo decision: ' + lastWhy); });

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
  await ok('util.promisify(execFile) keeps its { stdout, stderr } result and an untraced child still blocks the skip', async () => {
    const a = await run(['promisified']);
    assert.equal(a.code, 0, a.text);
    assert.ok(!skipped(await run(['promisified']), 'promisified'), 'a child with its own environment is opaque: the test must run again');
  });
  await ok('a pass is evidence across worktrees of the same kind, not across a very long or oddly named folder', async () => {
    const rec = { reads: ['a.txt'], dirs: [], trees: [], opaque: [], env: [], ext: [] };
    const copy = (to) => { fs.mkdirSync(to, { recursive: true }); fs.writeFileSync(path.join(to, 'a.txt'), fs.readFileSync(path.join(root, 'a.txt'))); return to; };
    const sibling = copy(path.join(dir, 'twin'));
    const deep = copy(path.join(dir, 'x'.repeat(90)));
    const odd = copy(path.join(dir, 'a folder'));
    const key = (r) => keyOf(r, 'node t.mjs', rec);
    assert.equal(key(sibling), key(root), 'identical inputs in another worktree of the same kind');
    // The temp folder may itself be long (PR runs) or oddly named, so the kinds are asserted on the
    // class function, which is the only place the folder name enters the key, not against `root`.
    assert.match(rootClass(deep), /^long-/, 'a very long path is a different kind');
    assert.match(rootClass(odd), /-odd$/, 'a path with a space is a different kind');
    assert.equal(rootClass('/a/b'), 'short-plain');
    assert.notEqual(rootClass('/a/b'), rootClass(deep));
    assert.notEqual(rootClass('/a/b'), rootClass('/a b'));
    fs.writeFileSync(path.join(sibling, 'a.txt'), 'changed');
    assert.notEqual(key(sibling), key(root), 'a changed input is never shared');
    assert.equal(rootClass('C:\\a\\b'), rootClass('D:\\Scratch\\other'));
  });
  await ok('a test may write and delete environment variables under the tracer', async () => {
    const r = await run(['envwrite']);
    assert.equal(r.code, 0, r.text);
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
  await ok('a Node child with its own environment, a fork, or a killed child cannot hide an input', async () => {
    for (const m of ['untraced', 'fork', 'killed']) {
      await run([m]); await run([m]);
      assert.ok(!skipped(await run([m]), m), `${m} must not be skipped`);
    }
  });
  await ok('fs.realpathSync.native works under the trace and its path is an input', async () => {
    W('d/native', 'x');
    assert.equal((await run(['native'])).code, 0);
    assert.ok(skipped(await run(['native']), 'native'));
    W('d/native', 'y');
    assert.ok(!skipped(await run(['native']), 'native'));
    fs.rmSync(path.join(root, 'd/native'));
  });
  await ok('a file added deep inside a recursively listed directory runs it again', async () => {
    W('d/sub/deeper/z', '');
    await run(['deep']);
    assert.ok(skipped(await run(['deep']), 'deep'));
    W('d/sub/deeper/z2', '');
    assert.ok(!skipped(await run(['deep']), 'deep'));
    fs.rmSync(path.join(root, 'd/sub'), { recursive: true });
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
