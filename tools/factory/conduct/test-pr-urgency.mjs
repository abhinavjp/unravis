import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { tierOfPull, writeUrgency } from './pr-urgency.mjs';

const tiers = new Map([['BL-1', { tier: 1 }], ['BL-2', { tier: 2 }], ['BL-3', { tier: 3 }]]);
const pr = (over) => ({ number: 5, title: 'Work', body: '', baseRefName: 'develop', headRefName: 'claude/x', ...over });

test('BL-1272 the most urgent item of a pull request decides its tier', () => {
  assert.equal(tierOfPull(pr({ title: 'A and B (BL-3, BL-2)' }), { tiers }), 2);
  assert.equal(tierOfPull(pr({}), { tiers }), 3);
  assert.equal(tierOfPull(pr({ title: 'Unknown (BL-999)' }), { tiers }), 3);
  assert.equal(tierOfPull(pr({ baseRefName: 'master' }), { tiers }), 1);
  assert.equal(tierOfPull(pr({ body: 'x\nDevelop-red: the build is broken' }), { tiers }), 1);
  assert.equal(tierOfPull(pr({ body: 'mentions BL-1 only' }), { tiers }), 3);
  const claims = [{ id: 'BL-1', pr: '5', state: 'active' }];
  assert.equal(tierOfPull(pr({}), { tiers, claims }), 1);
  assert.equal(tierOfPull(pr({}), { tiers, claims: [{ id: 'BL-2', branch: 'claude/x', state: 'stale' }] }), 2);
  assert.equal(tierOfPull(pr({}), { tiers, claims: [{ ...claims[0], state: 'done' }] }), 3);
});

test('BL-1272 the file is written for the queue, and a failed read leaves the last one', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'urgency-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: dir };
  const run = async () => JSON.stringify([pr({ baseRefName: 'master' }), pr({ number: 6 })]);
  fs.mkdirSync(path.join(dir, 'docs'));
  fs.writeFileSync(path.join(dir, 'docs', 'BACKLOG.md'), '# Backlog\n');
  assert.equal((await writeUrgency({ root: dir, env, run, claims: [] })).written, false);
  const store = path.join(dir, 'Unravis', 'ci', 'store');
  fs.mkdirSync(store, { recursive: true });
  const now = Date.parse('2026-12-23T12:00:00Z');
  await writeUrgency({ root: dir, env, run, now, claims: [] });
  const read = () => JSON.parse(fs.readFileSync(path.join(store, 'urgency.json'), 'utf8'));
  assert.deepEqual(read(), { version: 1, repo: 'abhinavjp/unravis', at: '2026-12-23T12:00:00.000Z', pulls: { 5: 1, 6: 3 } });
  await assert.rejects(writeUrgency({ root: dir, env, run: async () => { throw new Error('offline'); }, claims: [] }));
  assert.equal(read().at, '2026-12-23T12:00:00.000Z');
  assert.deepEqual(fs.readdirSync(store), ['urgency.json']);
});
