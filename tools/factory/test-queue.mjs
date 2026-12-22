// Offline test for queue.mjs: pure-function cases plus one CLI run in a temp root.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildQueue, deferralOf, formatText, parseDependencies } from './queue.mjs';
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
  assert.deepEqual(json.counts, { ready: 7, workItems: 2, verify: 2, starving: 0 });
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

// Backlog starvation (owner, 20 Dec 2026): deferred Musts first, their blockers next, the rest keeps its order and still flows.
const STARVE = `# Backlog

## Planned now
- [ ] BL-10 [P0] planned now, never moved
- [ ] BL-11 [Should, rc.98] should, moved; Moved: rc.96 -> rc.97; reason one here; Moved: rc.97 -> rc.98; reason two here

## Later work
- [ ] BL-20 [Must, rc.98] must moved once; Moved: rc.97 -> rc.98; not merged at the freeze
- [ ] BL-21 [Must, rc.98] must moved three times; Moved: rc.95 -> rc.96; a; Moved: rc.96 -> rc.97; b; Moved: rc.97 -> rc.98; reason three
- [ ] BL-22 [Must, rc.98] must moved three times but older; Moved: rc.92 -> rc.96; a; Moved: rc.96 -> rc.97; b; Moved: rc.97 -> rc.98; c
- [ ] BL-23 [Must, rc.98] must moved twice, waits; depends on BL-30; Moved: rc.96 -> rc.97; a; Moved: rc.97 -> rc.98; b
- [ ] BL-30 [Could] the blocker of BL-23
- [ ] BL-31 [Must] never moved must
- [x] BL-40 [Must, rc.97] done; Moved: rc.96 -> rc.97; done after a move

## Deferred (owner's go)
- [ ] BL-50 [Must, rc.98] parked by the owner; Moved: rc.90 -> rc.98; owner parked
`;

test('deferralOf keeps the original rc and counts every move', () => {
  assert.deepEqual(deferralOf('[Must, rc.98] x; Moved: rc.92 -> rc.96; a; Moved: rc.96 -> rc.98; b'), { must: true, moved: 2, originalRc: 92, rc: 98 });
  assert.deepEqual(deferralOf('[Should, rc.97] x'), { must: false, moved: 0, originalRc: 97, rc: 97 });
  assert.equal(deferralOf('[Mustard] x').must, false);
});

test('starving Musts lead the ready list, most moves and oldest first; their blockers next; the rest keeps its order', () => {
  const q = buildQueue({ backlogText: STARVE, limit: 50 });
  assert.deepEqual(q.ready.map((r) => r.id), ['BL-22', 'BL-21', 'BL-20', 'BL-30', 'BL-10', 'BL-11', 'BL-31']);
  assert.match(q.ready[0].why, /starving Must: moved 3 time\(s\) since rc\.92/);
  assert.match(q.ready[3].why, /unblocks BL-23/);
  assert.equal(q.ready[4].why, undefined);
  // BL-23 cannot start (its dependency is open): it holds nothing up and is listed with what it waits for.
  assert.deepEqual(q.starving.map((s) => s.id), ['BL-22', 'BL-21', 'BL-23', 'BL-20']);
  assert.deepEqual(q.starving.find((s) => s.id === 'BL-23').waitsFor, ['BL-30']);
  assert.ok(!q.starving.some((s) => ['BL-40', 'BL-50', 'BL-11', 'BL-31'].includes(s.id)), 'done, owner-deferred, Should and never-moved items are not starving');
  assert.equal(q.counts.starving, 4);
  assert.match(formatText(q, { limit: 50 }), /BL-23 {2}moved 2x since rc\.96; waits for BL-30/);
});

test('a reserved starving Must lets the next work through', () => {
  const q = buildQueue({ backlogText: STARVE, limit: 50, reserved: new Map([['BL-22', {}]]) });
  assert.equal(q.ready[0].id, 'BL-21');
  assert.equal(q.starving.find((s) => s.id === 'BL-22').reserved, true);
});

test('once the blocker is done the waiting Must moves into the first tier', () => {
  const q = buildQueue({ backlogText: STARVE.replace('- [ ] BL-30', '- [x] BL-30'), limit: 50 });
  assert.deepEqual(q.ready.slice(0, 4).map((r) => r.id), ['BL-22', 'BL-21', 'BL-23', 'BL-20']);
});

try {
  for (const [name, fn] of tests) { fn(); console.log(`ok ${name}`); }
} finally {
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
}
