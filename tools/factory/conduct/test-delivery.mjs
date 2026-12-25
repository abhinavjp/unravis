import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { deliverySections, nextVersion, pastDurations, readDelivery, releaseState, tierProgress } from './delivery.mjs';

const H = 3600000;
const now = Date.parse('2026-12-23T12:00:00Z');
const at = (hours) => new Date(now + hours * H).toISOString();
const sha = 'a'.repeat(40);
const slot = (outcome, hours, reason = 'started') => ({ status: { outcome, at: at(hours), reason, gSha: sha } });
const packet = (extra = {}) => ({ id: 'rc-x', version: '0.1.0-rc.100', step: 'gates', status: 'running', reason: null, stopped: false, completed: false, frozenAt: now - H, supersededAt: null, ...extra });
const state = (extra) => releaseState({ tag: 'v0.1.0-rc.99', slot: null, packets: [], durations: [2 * H, 3 * H], nextRun: now + H, now, ...extra });
const empty = { release: null, progress: null, coverage: null, workers: null, fixes: null, idle: null };
const said = (d) => Object.values(deliverySections({ ...empty, ...d }, now)).flat().map(([l, t]) => `[${l}] ${t}`).join('\n');

test('the next version follows the last tag, and an odd tag gives none', () => {
  assert.equal(nextVersion('v0.1.0-rc.99'), '0.1.0-rc.100');
  assert.equal(nextVersion('v1.0.0'), null);
  assert.equal(nextVersion(null), null);
});

test('a frozen release gives its step and an estimate from its freeze time', () => {
  const r = state({ packets: [packet()] });
  assert.equal(r.frozen, true);
  assert.match(r.stage, /^frozen at 15:00, now running the release checks$/u);
  assert.deepEqual([r.eta.from, r.eta.to, r.eta.firm, r.eta.late], [now + H, now + 2 * H, true, false]);
  assert.equal(state({ packets: [packet({ frozenAt: now - 4 * H })] }).eta.late, true);
});

test('a stopped release names the step and gives no estimate', () => {
  const r = state({ packets: [packet({ status: 'escalated', step: 'promote', reason: 'checks were red' })] });
  assert.deepEqual(r.blockers, ['the promote step stopped: checks were red']);
  assert.equal(r.eta, null);
  assert.match(said({ release: r }), /no estimate while it is held/u);
});

test('finished, replaced and older releases are not the next one', () => {
  for (const extra of [{ completed: true }, { supersededAt: now }, { version: '0.1.0-rc.99' }]) assert.equal(state({ packets: [packet(extra)] }).frozen, false);
});

test('before the freeze the estimate is only a lower bound', () => {
  const r = state({ slot: slot('running', -1), notesPr: '7' });
  assert.match(r.stage, /^preparing since 15:00.*pull request #7$/u);
  assert.match(said({ release: r }), /not before 18:00 UAE/u);
});

test('a failed attempt is what holds the release', () => {
  const r = state({ slot: slot('failed', -2, 'a check timed out') });
  assert.match(r.stage, /ended as failed/u);
  assert.deepEqual(r.blockers, ['a check timed out']);
  assert.equal(r.eta.from, now + 3 * H);
});

test('a frozen release is read from its own packet, not from a later slot run', () => {
  const own = 'b'.repeat(40);
  assert.equal(state({ slot: slot('skipped', -1), packets: [packet({ sha: own })] }).sha, own);
  assert.equal(state({ slot: slot('skipped', -1), packets: [packet()] }).sha, null);
});

test('right after a release, the slot that froze it neither holds the next one nor gives its contents', () => {
  for (const outcome of ['frozen', 'released']) {
    const r = state({ slot: slot(outcome, -1, 'froze it as v0.1.0-rc.99') });
    assert.deepEqual([r.sha, r.frozen, r.blockers], [null, false, []]);
    assert.match(r.stage, /^not started/u);
  }
});

test('an attempt that has said running for hours is not believed', () => {
  const r = state({ slot: slot('running', -5) });
  assert.equal(r.stage, 'unknown');
  assert.equal(r.blockers.length, 1);
});

test('without finished releases there is no estimate', () => assert.equal(state({ durations: [], packets: [packet()] }).eta, null));

const backlog = (ticked) => ['## Blackbox collectors', '', `- [${ticked ? 'x' : ' '}] **BL-1** [Must][verified: test] Records CPU.`, '- [ ] **BL-2** [Must][originalRc: rc.90][moved: 4] Records disks. Depends on: BL-3', '- [ ] **BL-3** [Must] Reads disks.',
  '- [ ] **BL-4** [Urgent] Data is lost.', '', '## Desktop app', '', '- [ ] **BL-5** [Should] A nicer icon.', ''].join('\n');

test('progress by priority: finished, released, claimed, waiting', () => {
  const p = tierProgress({ text: backlog(true), released: backlog(false), claims: [{ id: 'BL-5', state: 'active', priorityReason: 'owner asked' }, { id: 'BL-3', state: 'done' }] });
  const [one, two, three] = p.rows;
  assert.deepEqual([one.open, one.done], [1, 0]);
  assert.deepEqual([two.open, two.done, two.released, two.waiting, two.claimed.length], [2, 1, 0, 1, 0]);
  assert.deepEqual(three.claimed, ['BL-5']);
  assert.deepEqual(p.sinceRelease, ['BL-1']);
  assert.deepEqual(p.urgent.map((u) => u.id), ['BL-4']);
  assert.deepEqual(p.lower, [{ id: 'BL-5', reason: 'owner asked' }]);
});

test('an unreadable release or claims store is unknown, not zero', () => {
  const p = tierProgress({ text: backlog(true), released: null, claims: null });
  assert.equal(p.rows[1].released, null);
  assert.equal(p.rows[1].claimed, null);
  assert.equal(p.sinceRelease, null);
  assert.match(said({ progress: p }), /work in progress unknown.*unknown released/u);
});

test('every source missing: each part says unknown and nothing is called healthy', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'delivery-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const d = await readDelivery({ root, factory: path.join(root, 'factory'), now, tag: null, run: async () => { throw new Error('no'); } });
  const text = said(d);
  for (const part of [/next release could not/u, /backlog could not/u, /coverage: no reading/u, /workers could not/u]) assert.match(text, part);
  assert.doesNotMatch(text, /\[verified\]/u);
});

test('coverage and stopped workers are told with their numbers', () => {
  const text = said({ coverage: { rows: 93, implemented: 63, released: 63, releasedTag: 'v0.1.0-rc.99', verified: 10, blocked: Array(53), missing: Array(30), stageGaps: [1, 2] },
    workers: { at: now, running: 0, waiting: 1, escalated: 1, stopped: ['rc-x'] }, idle: ['BL-9'],
    fixes: [{ title: 'Fixed it', pr: 5, mergedAt: at(-2) }, { title: 'Old', pr: 4, mergedAt: at(-30) }, { title: 'Not merged' }] });
  assert.match(text, /93 collections: 63 built, 63 released in v0\.1\.0-rc\.99, 10 verified on a real recording, 53 .* 30 missing/u);
  assert.match(text, /1 stopped \(rc-x\)/u);
  assert.match(text, /no commit for 3 days: BL-9/u);
  assert.match(text, /Fixed it \(#5\)\./u);
  assert.doesNotMatch(text, /Old|Not merged/u);
});

test('a refused freeze is told as refused, not as finished', () => {
  const r = state({ slot: slot('frozen', -1), packets: [packet({ supersededAt: now })] });
  assert.match(r.stage, /last freeze was refused/u);
  assert.match(r.blockers[0], /was refused/u);
});

test('only finished releases count for the usual duration', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'packets-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  for (const [name, done, refused] of [['rc-1', at(-1)], ['rc-2', null], ['rc-3', at(-2), at(-2)]]) {
    fs.mkdirSync(path.join(dir, name));
    fs.writeFileSync(path.join(dir, name, 'packet.json'), JSON.stringify({ rcCadence: { frozenAt: at(-4) } }));
    fs.writeFileSync(path.join(dir, name, 'progress.json'), JSON.stringify({ completedAt: done, supersededAt: refused }));
  }
  assert.deepEqual(pastDurations(dir), [3 * H]);
});

test('ended and kept reservations are told, with the command that frees a kept one', () => {
  const text = said({ idle: [], abandoned: { released: [{ id: 'BL-1', branch: 'x' }], kept: [{ id: 'BL-2', branch: 'y', why: 'its branch has commits that develop lacks' }] } });
  assert.match(text, /Reservations ended.*: BL-1\. They can be taken again/u);
  assert.match(text, /BL-2 is reserved by y.*commits that develop lacks.*claim release --bl BL-2/u);
  assert.match(said({ idle: [], abandoned: { released: [], kept: [], failed: 'gh is down' } }), /\[unknown\] Quiet reservations could not be checked: gh is down/u);
  assert.doesNotMatch(said({ idle: [] }), /eservations/u);
});
