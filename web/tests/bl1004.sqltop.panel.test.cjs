const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1004 P-05 to P-07: the model behind the Top statements panel and the deadlock marks, over the golden series answer the
// command line and the AI tools are tested against.

const m = loadTypeScript('src/lib/blackboxSqlTop.ts');
const { SQL_TOP_TEXT: T } = loadTypeScript('src/lib/copy/blackboxSqlTopCopy.ts');
const H = loadTypeScript('src/lib/blackboxHappened.ts');
const golden = JSON.parse(fs.readFileSync(path.join(__dirname, '../../internal/server/testdata/bl1004-series.golden.json'), 'utf8'));

test('the golden answer is read with the server ranking and figures', () => {
  const s = m.readSqlTop(golden.sql);
  assert.equal(s.topStatementsState, 'cut');
  assert.equal(s.topStatements[0].rank, 1);
  assert.equal(s.topStatements[0].qHash, '0x1A2B3C4D5E6F7081');
  assert.equal(m.topMs(s.topStatements[0].cpuUs), '2 ms');
  assert.equal(s.deadlocksTotal, 3);
  assert.deepEqual(m.topNotes(s), [T.cut, T.noText]);
});

test('anything that is not a statement code is dropped, so text can never reach the screen', () => {
  const s = m.readSqlTop({ topStatementsState: 'rows', topStatements: [{ qHash: 'SELECT secret FROM t', cpuUs: 1 }, { qHash: '0x1A2B3C4D5E6F7081', plans: [{ qPlanHash: 'DROP TABLE x' }], text: 'SELECT 1' }] });
  assert.equal(s.topStatements.length, 1);
  assert.deepEqual(s.topStatements[0].plans, []);
  assert.ok(!JSON.stringify(s).includes('SELECT'));
});

test('parts of one range are summed, ranked again and never claim more than was read', () => {
  const row = (qHash, cpuUs) => ({ rank: 1, qHash, cpuUs, elapsedUs: 1, reads: 1, execs: 1, plans: [], plansMore: 0, planSeen: false });
  const a = { topStatementsState: 'rows', topStatements: [row('0x0000000000000001', 5)], deadlocksState: 'rows', deadlocksCut: 2, deadlocksTotal: 52 };
  const b = { topStatementsState: 'not-recorded', topStatements: [], deadlocksState: 'not-recorded', deadlocksCut: 0, deadlocksTotal: 0 };
  const j = m.joinSqlTop(a, b);
  assert.equal(j.topStatementsState, 'partly');
  assert.equal(j.deadlocksState, 'partly');
  assert.ok(m.deadlockLine(j, []).includes('Showing 50 of 52 deadlocks.'));
  const k = m.joinSqlTop(a, { topStatementsState: 'rows', topStatements: [row('0x0000000000000002', 9), row('0x0000000000000001', 7)] });
  assert.deepEqual(k.topStatements.map((r) => [r.rank, r.qHash.slice(-1), r.cpuUs]), [[1, '1', 12], [2, '2', 9]]);
});

test('deadlock marks have their own words, and the counter kind says its time is approximate', () => {
  const exact = H.noteItem({ t: '2026-11-23T10:01:12Z', kind: 'deadlock' }, 0);
  const seen = H.noteItem({ t: '2026-11-23T10:09:00Z', kind: 'deadlock-seen' }, 1);
  assert.equal(exact.detail, T.markDetail);
  assert.equal(seen.detail, T.markSeenDetail);
  assert.equal(seen.approx, true);
  assert.ok(!exact.title.startsWith('Recorder note'));
  assert.equal(m.deadlockLine({ deadlocksState: 'rows', deadlocksCut: 0, deadlocksTotal: 2 }, golden.markers.slice(0, 3)), T.deadlockRows(1, 1));
});

test('BL-1004 D-2: a counter mark says about how many deadlocks it stands for, and the line adds them up', () => {
  const three = H.noteItem({ t: '2026-11-23T10:09:00Z', kind: 'deadlock-seen', about: 3 }, 0);
  assert.equal(three.detail, T.markSeenDetailAbout(3));
  for (const bad of [0, -1, 1.5, '2', 2000000]) assert.equal(H.noteItem({ t: '2026-11-23T10:09:00Z', kind: 'deadlock-seen', about: bad }, 0).detail, T.markSeenDetail);
  const marks = [{ kind: 'deadlock' }, { kind: 'deadlock-seen', about: 3 }, { kind: 'deadlock-seen' }, { kind: 'deadlock', about: 9 }];
  assert.equal(m.deadlockLine({ deadlocksState: 'rows', deadlocksCut: 0, deadlocksTotal: 4 }, marks), T.deadlockRows(2, 4));
});
