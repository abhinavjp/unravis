// Offline test for queue.mjs: pure-function cases plus one CLI run in a temp root.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildQueue, parseDependencies } from './queue.mjs';
import { block, init } from './lib/state.mjs';
import { closedFile, writeClosed } from './lib/derived-done.mjs';

const script = resolve(dirname(fileURLToPath(import.meta.url)), 'queue.mjs');
const BACKLOG = `# Backlog

## Later work
- [ ] BL-1 plain item in later work
- [ ] BL-2 [P0] urgent in later work
- [x] BL-3 done item
- [ ] BL-4 needs BL-3 and BL-9
- [ ] BL-5 depends on BL-3
- [ ] BL-6 after BL-1
- [ ] BL-7 needs BL-404

## Deferred ideas
- [ ] BL-20 should not show

## Planned now
- [ ] BL-30 planned plain
- [ ] BL-31 P1: planned tagged
- [ ] BL-32 [P3] planned low

## Owner asks
- [ ] BL-40 owner wants this

## Built
- [ ] BL-50 built, awaiting live check of the thing
- [x] BL-51 shipped, awaiting live check too
`;
const ids = (q) => q.ready.map((r) => r.id);
const dirs = [];
const tests = [];
const test = (name, fn) => tests.push([name, fn]);

test('parseDependencies', () => {
  assert.deepEqual(parseDependencies('Needs BL-1, BL-2 and BL-3. after BL-4'), ['BL-1', 'BL-2', 'BL-3', 'BL-4']);
  assert.deepEqual(parseDependencies('nothing here BL-9'), []);
});
test('ticked and deferred excluded, verify items not ready', () => {
  const q = buildQueue({ backlogText: BACKLOG });
  assert.ok(!ids(q).includes('BL-3'));
  assert.ok(!ids(q).includes('BL-20'));
  assert.ok(!ids(q).includes('BL-50'));
});
test('dependencies: satisfied, unsatisfied, unknown', () => {
  const q = ids(buildQueue({ backlogText: BACKLOG }));
  assert.ok(q.includes('BL-5'));
  assert.ok(!q.includes('BL-4'));
  assert.ok(!q.includes('BL-6'));
  assert.ok(!q.includes('BL-7'));
});
test('priority order', () => {
  const q = ids(buildQueue({ backlogText: BACKLOG }));
  assert.deepEqual(q.slice(0, 4), ['BL-31', 'BL-32', 'BL-30', 'BL-40']);
  assert.ok(q.indexOf('BL-2') < q.indexOf('BL-1'));
  assert.ok(q.indexOf('BL-40') < q.indexOf('BL-2'));
});
test('verify list', () => {
  const q = buildQueue({ backlogText: BACKLOG });
  assert.deepEqual(q.verify.map((v) => v.id), ['BL-50', 'BL-51']);
});
test('limit and counts', () => {
  const q = buildQueue({ backlogText: BACKLOG, limit: 2 });
  assert.equal(q.ready.length, 2);
  assert.equal(q.counts.ready, 7);
  assert.equal(q.counts.verify, 2);
  assert.equal(q.counts.workItems, 0);
  assert.deepEqual(ids(buildQueue({ backlogText: BACKLOG, section: 'planned' })), ['BL-31', 'BL-32', 'BL-30']);
});
test('CLI text and json', () => {
  const root = mkdtempSync(join(tmpdir(), 'queue-'));
  dirs.push(root);
  mkdirSync(join(root, 'docs'));
  writeFileSync(join(root, 'docs', 'BACKLOG.md'), BACKLOG);
  init(root, 'foo-bar', 'Foo', { stage: 'implement' });
  init(root, 'pr-123-x', 'Pr');
  block(root, 'pr-123-x', 'waiting for owner');
  const env = { ...process.env, LOCALAPPDATA: join(root, 'local') };
  const run = (...a) => spawnSync(process.execPath, [script, '--root', root, ...a], { encoding: 'utf8', timeout: 120000, env });
  const text = run();
  assert.equal(text.status, 0, text.stderr);
  assert.match(text.stdout, /Work items \(2 open\)/);
  assert.match(text.stdout, /blocked\s+pr-123-x\s+stage discover: open blocker B1: waiting for owner/);
  assert.match(text.stdout, /foo-bar\s+stage implement, next gate: packets-verified/);
  assert.match(text.stdout, /Ready backlog \(top 7 of 7\)/);
  assert.match(text.stdout, /Needs a live check \(2\)/);
  const json = JSON.parse(run('--json', '--limit', '3').stdout);
  assert.deepEqual(json.counts, { ready: 7, workItems: 2, verify: 2 });
  assert.equal(json.ready.length, 3);
  assert.equal(json.workItems[0].state, 'blocked');
  assert.equal(json.workItems[0].blockers[0].id, 'B1');
  assert.equal(run('--limit', 'x').status, 2);
  assert.equal(run('--bogus').status, 2);
});

test('CLI hides overlaid items and keeps the old output with a missing overlay', () => {
  const root = mkdtempSync(join(tmpdir(), 'queue-closed-'));
  dirs.push(root);
  const env = { ...process.env, LOCALAPPDATA: join(root, 'local') };
  init(root, 'merged', 'Merged', { stage: 'implement' });
  init(root, 'open', 'Open');
  const run = () => {
    const result = spawnSync(process.execPath, [script, '--root', root, '--json'], { encoding: 'utf8', env });
    assert.equal(result.status, 0, result.stderr);
    return JSON.parse(result.stdout);
  };
  const before = run();
  assert.equal(before.counts.workItems, 2);
  assert.deepEqual(before.workItems.map((item) => item.item).sort(), ['merged', 'open']);
  const at = '2026-12-16T12:00:00Z';
  writeClosed(closedFile(env), { schema: 1, items: { merged: { pr: 42, mergeSha: 'a'.repeat(40), mergedAt: at, verifiedAt: at } } });
  const after = run();
  assert.deepEqual(after.workItems, before.workItems.filter((item) => item.item === 'open'));
  assert.equal(after.counts.workItems, 1);
});

try {
  for (const [name, fn] of tests) { fn(); console.log(`ok ${name}`); }
} finally {
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
}
