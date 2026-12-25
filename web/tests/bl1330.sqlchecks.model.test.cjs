const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1330: the five SQL Server cards of Open charts. The sentences are the approved prototype's own
// (web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html), made from cards shaped like internal/blackbox/sqlcheckcards.go sends them.
const m = loadTypeScript('src/lib/blackboxSqlChecks.ts');
const { mergeAnswers } = loadTypeScript('src/lib/blackboxRange.ts');
const { readSeriesAnswer } = loadTypeScript('src/lib/blackboxSeries.ts');

const when = (ms) => new Date(ms).toISOString().slice(11, 16);
const view = (c) => m.sqlCardView(c, when);
const texts = (v) => v.rows.map((r) => r.map((c) => c.text + (c.tone ? '/' + c.tone : '')));
const cpu = (o = {}) => ({ readings: 60, avgPct: 22.2, maxPct: 30, maxAt: '2026-12-24T13:20:00Z', otherAvgPct: 9.4, idleMinPct: 56, highSec: 0, headSec: 0, tailSec: 0, first: '2026-12-24T13:00:00Z', last: '2026-12-24T13:59:00Z', ...o });
const H = 60, D = 1440;

const problems = {
  cpu: { id: 'cpu', state: 'reading', tone: 'warn', cpu: cpu({ maxPct: 78, maxAt: '2026-12-24T13:41:00Z', highSec: 1020, otherAvgPct: 10.1 }) },
  backups: { id: 'backups', state: 'reading', tone: 'bad', backups: { databases: 5, noFull: 1, logLate: 1, withoutRecentBackup: 2, oldestFullMin: 3 * D, oldestLogMin: 26 * H, rows: [
    { db: 7, logMin: 12, needsLog: true, logLate: false }, { db: 9, fullMin: D, diffMin: 6 * H, logMin: 26 * H, needsLog: true, logLate: true }, { db: 5, fullMin: 9 * H, diffMin: 3 * H, logMin: 8, needsLog: true, logLate: false }] } },
  checks: { id: 'checks', state: 'reading', tone: 'bad', checks: { pagesRead: true, damagedPages: 2, repairedPages: 0, newestDamageMin: 190, checksRead: true, neverChecked: 1, late: 2, oldestHours: 21 * 24, rows: [
    { db: 9, never: true, late: true }, { db: 8, never: false, ageHours: 21 * 24, late: true }, { db: 5, never: false, ageHours: 48, late: false }] } },
  jobs: { id: 'jobs', state: 'reading', tone: 'warn', jobs: { failedLastDay: 3, running: 1, longestRunningSec: 7800, rows: [{ job: '7d2904ad', failedLastDay: 2 }, { job: '19aa03fe', failedLastDay: 1 }, { job: 'cb6f0406', failedLastDay: 0, runningSec: 7800 }] } },
  queryStore: { id: 'queryStore', state: 'reading', tone: 'warn', queryStore: { databases: 2, unread: 0, slowerQueries: 1, query: '0xB65B73F7BEFB0384', queryPlans: 2, ratio: 8.4, severalPlans: true, longestMs: 4200, rows: [
    { db: 5, plan: 214, query: '0xB65B73F7BEFB0384', longestMs: 4200, averageMs: 1900, runs: 312, plansOfQuery: 2, slower: true }, { db: 6, plan: 31, query: '0x0F2A91C3D4E5B677', longestMs: 1100, averageMs: 400, runs: 1204, plansOfQuery: 1, slower: false }] } }
};

test('BL-1330 problems: the words, figures and rows of the approved prototype', () => {
  const c = view(problems.cpu);
  assert.equal(c.head, 'SQL Server used 70% or more for 17 minutes');
  assert.equal(c.text, 'Highest 78% at 13:41. Other programs stayed near 10%.');
  const b = view(problems.backups);
  assert.equal(b.head, '2 databases have no recent backup');
  assert.equal(b.text, 'Database 7 has no full backup in 35 days. Database 9 has not had a log backup for 26 hours.');
  assert.deepEqual(b.figures.map((f) => f.value + ' ' + f.label), ['5 databases read', '1 with no full backup in 35 days', '26 h oldest log backup', '3 days oldest full backup found']);
  assert.deepEqual(texts(b), [['number 7', 'none in 35 days/bad', 'none', '12 min'], ['number 9', '1 day', '6 h', '26 h/warn'], ['number 5', '9 h', '3 h', '8 min']]);
  const k = view(problems.checks);
  assert.equal(k.head, 'SQL Server has flagged 2 damaged pages');
  assert.equal(k.text, 'The newest was flagged 3 hours ago. Restore or repair needs your database administrator.');
  assert.deepEqual(k.figures.map((f) => f.value + ' ' + f.label), ['2 damaged pages', '0 repaired pages', '1 database never checked', '21 days oldest clean check']);
  assert.deepEqual(texts(k), [['number 9', 'never/warn'], ['number 8', '21 days ago/warn'], ['number 5', '2 days ago']]);
  const j = view(problems.jobs);
  assert.equal(j.head, '3 job runs failed in the last day');
  assert.equal(j.text, 'One job has been running for 2 hours 10 minutes.');
  assert.deepEqual(texts(j), [['7d2904ad', '2/bad', '-'], ['19aa03fe', '1/bad', '-'], ['cb6f0406', '0', '2 h 10 m/warn']]);
  const q = view(problems.queryStore);
  assert.equal(q.head, '1 query changed plan and became slower');
  assert.equal(q.text, 'Fingerprint 0xB65B73F7BEFB0384 has 2 plans. One runs 8 times longer than the other.');
  assert.deepEqual(texts(q), [['database 5, plan 214', '4.2 s/bad', '1.9 s', '312', '2/warn'], ['database 6, plan 31', '1.1 s', '0.4 s', '1,204', '1']]);
});

test('BL-1330 all fine: no table except the plans, and the fine sentences', () => {
  const c = view({ id: 'cpu', state: 'reading', tone: 'good', cpu: cpu() });
  assert.equal(c.head + '|' + c.text, 'Processor use was normal|SQL Server averaged 22%. Idle stayed above 55%.');
  const b = view({ id: 'backups', state: 'reading', tone: 'good', backups: { databases: 5, noFull: 0, logLate: 0, withoutRecentBackup: 0, oldestFullMin: 9 * H, oldestLogMin: 12, rows: [{ db: 5, fullMin: 540, logMin: 12, needsLog: true, logLate: false }] } });
  assert.equal(b.head + '|' + b.text, 'Every database has a recent backup|Oldest full backup 9 hours, oldest log backup 12 minutes.');
  assert.deepEqual(b.figures.map((f) => f.value + ' ' + f.label), ['5 databases read', '0 with no full backup in 35 days', '9 h oldest full backup', '12 min oldest log backup']);
  assert.equal(b.rows.length, 0);
  const j = view({ id: 'jobs', state: 'reading', tone: 'good', jobs: { failedLastDay: 0, running: 0, rows: [] } });
  assert.equal(j.head + '|' + j.text, 'No job failed in the last day|Nothing is running now.');
  assert.deepEqual(j.figures.map((f) => f.value + ' ' + f.label), ['0 running now', '0 failed in the last day']);
});

test('BL-1330 no reading: every state says why, and only a ticked box or a grant offers a button', () => {
  const off = view({ id: 'backups', state: 'notTicked', tone: 'idle' });
  assert.equal(off.head + '|' + off.text + '|' + off.action, 'Not recorded|Tick “Backup age” under What to record to start.|record');
  const store = view({ id: 'queryStore', state: 'notTicked', tone: 'idle' });
  assert.match(store.text, /unravis-blackbox config set sql\.queryStore on$/);
  assert.equal(store.action, undefined);
  const rights = view({ id: 'jobs', state: 'noPermission', tone: 'warn', fix: 'GRANT x' });
  assert.equal(rights.head + '|' + rights.action, 'The recorder may not read this|fix');
  assert.equal(view({ id: 'checks', state: 'noReading', tone: 'idle' }).text, 'This is read once an hour. The first reading appears within an hour.');
  for (const s of ['refused', 'off', 'failing', 'notSupported', 'noDatabases', 'unknown', 'aNewWord']) assert.ok(view({ id: 'cpu', state: s, tone: 'idle' }).text, s);
});

test('BL-1330 a check without a reading is named beside the ones that have one', () => {
  const v = view({ ...problems.checks, without: [{ check: 'suspect', state: 'notTicked' }, { check: 'secret', state: 'x' }] });
  assert.deepEqual(v.notes, ['“Damaged pages” is not ticked under What to record.']);
});

test('BL-1330 the parts of a long range: the newest reading wins, and a busy stretch is joined across the edge', () => {
  const a = [{ id: 'cpu', state: 'reading', tone: 'good', cpu: cpu({ highSec: 360, tailSec: 360, last: '2026-12-24T12:00:00Z', first: '2026-12-24T00:00:00Z' }) }, problems.jobs];
  const b = [{ id: 'cpu', state: 'reading', tone: 'good', cpu: cpu({ highSec: 300, headSec: 300, first: '2026-12-24T12:01:00Z', last: '2026-12-24T14:00:00Z', maxPct: 90 }) }, { id: 'jobs', state: 'noPermission', tone: 'warn' }];
  const [c, j] = m.joinSqlCards([a, b]);
  assert.equal(c.cpu.highSec, 660);
  assert.equal(c.tone, 'warn');
  assert.equal(c.cpu.maxPct, 90);
  assert.equal(j.state, 'noPermission');
  assert.equal(m.joinSqlCards([a, [{ id: 'jobs', state: 'noReading', tone: 'idle' }]]).find((x) => x.id === 'jobs').state, 'reading');
  assert.equal(m.joinSqlCards([undefined, undefined]), undefined);
});

test('BL-1330 the answer reader keeps good cards and drops half ones; two parts join', () => {
  const answer = (start, end, checks, cpuPoints) => readSeriesAnswer({ start, end, bucketSeconds: 60, intervalSeconds: 15, samples: 1, lines: [], groups: [], gaps: [], sql: { files: 1, samples: 1, checks, cpuPoints } });
  const good = answer('2026-12-24T12:00:00Z', '2026-12-24T13:00:00Z', [problems.jobs, { id: 'cpu', state: 'reading', tone: 'good' }, { id: 'nope', state: 'x', tone: 'idle' }, 7], [{ t: 1, sql: 2 }, { t: 'x' }]);
  assert.deepEqual(good.sql.checks.map((c) => c.id), ['jobs']);
  assert.equal(good.sql.cpuPoints.length, 1);
  const two = mergeAnswers([{ chunk: { startMs: 1, endMs: 2, points: 1 }, answer: good }, { chunk: { startMs: 0, endMs: 1, points: 1 }, answer: answer('2026-12-24T11:00:00Z', '2026-12-24T12:00:00Z', [problems.backups], [{ t: 0, sql: 1 }]) }]);
  assert.deepEqual(two.sql.checks.map((c) => c.id), ['backups', 'jobs']);
  assert.deepEqual(two.sql.cpuPoints.map((p) => p.t), [0, 1]);
});

test('BL-1330 a hole breaks the processor line', () => {
  const p = [0, 60, 120, 600, 660].map((s) => ({ t: s * 1000, sql: 5 }));
  assert.deepEqual(m.cpuPieces(p, 'sql', 6000).map((x) => x.length), [3, 2]);
  assert.deepEqual(m.cpuPieces(p, 'idle', 6000), []);
});

test('BL-1330 a short range says so instead of promising a first reading', () => {
  const none = (id) => ({ id, state: 'noReading', tone: 'idle' });
  assert.equal(m.sqlCardView(none('backups'), when, false, 30 * 60_000).head, 'No reading in this range');
  assert.equal(m.sqlCardView(none('backups'), when, false, 6 * 3_600_000).head, 'No reading yet');
  assert.equal(m.sqlCardView(none('jobs'), when, false, 30 * 60_000).head, 'No reading yet');
});

test('BL-1330 a fast plan outside the recorded list is a lower bound, or said to be not compared', () => {
  const store = (o) => view({ id: 'queryStore', state: 'reading', tone: 'warn', queryStore: { databases: 1, unread: 0, slowerQueries: 0, severalPlans: true, longestMs: 900, rows: [], ...o } }).text;
  assert.match(store({ slowerQueries: 1, query: '0xAA', queryPlans: 2, ratio: 8.4, ratioAtLeast: true }), /One runs at least 8 times longer than the other\./);
  assert.match(store({ notCompared: 2 }), /2 queries have a faster plan that is not in the recorded list, so it was not compared\./);
});
