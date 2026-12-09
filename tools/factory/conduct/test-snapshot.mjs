import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { readSessions } from '../observe/sessions.mjs';
import { classifySession } from '../watchdog/lib/classify.mjs';
import { escalation, updateEpisodes } from '../watchdog/lib/episodes.mjs';
import {
  readDailySnapshot, readSessionRecord, readSessionRecords, recordWatchdogSessions,
  writeDailySnapshot, writeSessionRecord,
} from './snapshot.mjs';

const at = '2026-12-09T12:00:00.000Z';
const run = promisify(execFile);
const clock = (value) => () => Date.parse(value);

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-snapshot-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  const factory = path.join(root, 'Unravis', 'factory');
  return { root, env, factory, now: clock(at) };
}

test('one-per-day', async (t) => {
  const f = fixture(t);
  const input = { items: [{ item: 'alpha', stage: 'review' }], gates: { alpha: { prepush: 'fail' } },
    health: [{ kind: 'advisory-red' }] };
  const first = writeDailySnapshot(input, f);
  assert.equal(first.written, true);
  assert.equal(first.file, path.join(f.factory, 'snapshots', '2026-12-09.json'));
  assert.deepEqual(readDailySnapshot('2026-12-09', f).value, { date: '2026-12-09', generatedAt: at, ...input });
  assert.equal(writeDailySnapshot({ items: [], gates: {}, health: [] }, {
    ...f, now: clock('2026-12-09T23:59:59.999Z'),
  }).written, false);
  assert.deepEqual(readDailySnapshot('2026-12-09', f).value.items, input.items);

  const script = `
    import { writeDailySnapshot } from ${JSON.stringify(new URL('./snapshot.mjs', import.meta.url).href)};
    const result = writeDailySnapshot({ items: [process.argv[2]], gates: {}, health: [] }, {
      env: { LOCALAPPDATA: process.argv[1] }, now: () => Date.parse('2026-12-10T00:00:00Z'),
    });
    process.stdout.write(JSON.stringify(result));
  `;
  const results = await Promise.all(Array.from({ length: 4 }, (_, i) =>
    run(process.execPath, ['--input-type=module', '-e', script, f.root, String(i)], { windowsHide: true })));
  assert.equal(results.filter(({ stdout }) => JSON.parse(stdout).written).length, 1);
  const second = readDailySnapshot('2026-12-10', f).value;
  assert.equal(second.date, '2026-12-10');
  assert.equal(second.items.length, 1);
  assert.ok(['0', '1', '2', '3'].includes(second.items[0]));
  assert.deepEqual(fs.readdirSync(path.join(f.factory, 'snapshots')).sort(), ['2026-12-09.json', '2026-12-10.json']);
  const missingInputs = writeDailySnapshot({}, { ...f, now: clock('2026-12-11T00:00:00Z') });
  assert.equal(missingInputs.written, true);
  const unknown = readDailySnapshot('2026-12-11', f).value;
  for (const key of ['items', 'gates', 'health']) assert.equal(unknown[key].unknown, true);
  assert.throws(() => writeDailySnapshot({ items: () => [] }, f), /invalid snapshot items/u);
});

test('retention-90-days', (t) => {
  const f = fixture(t);
  const dir = path.join(f.factory, 'snapshots');
  fs.mkdirSync(dir, { recursive: true });
  const day = 86400000;
  const date = (daysAgo) => new Date(Date.parse('2026-12-09T00:00:00Z') - daysAgo * day).toISOString().slice(0, 10);
  for (const daysAgo of [1, 89, 90, 91]) fs.writeFileSync(path.join(dir, `${date(daysAgo)}.json`), '{}');
  for (const name of ['2026-02-30.json', 'other.json', '2027-01-01.json']) fs.writeFileSync(path.join(dir, name), '{}');
  fs.mkdirSync(path.join(dir, '2020-01-01.json'));
  writeDailySnapshot({ items: [], gates: [], health: [] }, f);
  for (const daysAgo of [1, 89]) assert.equal(fs.existsSync(path.join(dir, `${date(daysAgo)}.json`)), true);
  for (const daysAgo of [90, 91]) assert.equal(fs.existsSync(path.join(dir, `${date(daysAgo)}.json`)), false);
  for (const name of ['2026-02-30.json', 'other.json', '2027-01-01.json', '2020-01-01.json']) {
    assert.equal(fs.existsSync(path.join(dir, name)), true);
  }
  fs.writeFileSync(path.join(dir, `${date(90)}.json`), '{}');
  assert.equal(writeDailySnapshot({ items: ['changed'] }, f).written, false);
  assert.equal(fs.existsSync(path.join(dir, `${date(90)}.json`)), false);
});

test('session-record-read', (t) => {
  const f = fixture(t);
  const row = { id: 'session:one', kind: 'session', subject: { sessionId: 'one', name: 'Session one' },
    class: 'stalled', evidence: ['last activity'], suggestedAction: 'check' };
  const first = updateEpisodes({ schema: 1, subjects: {}, history: [] }, [row], Date.parse(at));
  const second = updateEpisodes(first.state, [row], Date.parse(at) + 1000);
  fs.mkdirSync(f.factory, { recursive: true });
  fs.writeFileSync(path.join(f.factory, 'watchdog.json'), JSON.stringify(second.state));
  fs.writeFileSync(path.join(f.factory, 'escalation.json'), JSON.stringify({
    schema: 1, generatedAt: at, open: escalation(second.open), unknown: [],
  }));
  const observed = readSessions({ stateDir: f.factory, staleAfterMs: Infinity, now: f.now });
  const recorded = recordWatchdogSessions(observed, f);
  assert.equal(recorded.value.length, 1);
  assert.equal(recorded.coverage.unknown, true);
  const actual = readSessionRecord('one', f).value;
  assert.equal(actual.id, 'one');
  for (const key of ['start', 'end', 'itemsTouched', 'owner']) assert.equal(actual[key].unknown, true);
  assert.notEqual(actual.start, at);
  const closed = updateEpisodes(second.state, [], Date.parse(at) + 2000);
  const history = recordWatchdogSessions({ episodes: { value: closed.state }, escalation: { value: { open: [] } } }, f);
  assert.equal(history.value.length, 1);
  assert.equal(readSessionRecord('one', f).value.end.unknown, true);
  const updated = writeSessionRecord({ id: 'session:one', subject: { sessionId: 'one' },
    start: '2026-12-09T09:00:00Z', itemsTouched: ['alpha'], owner: 'builder' }, f).value;
  assert.equal(updated.start, '2026-12-09T09:00:00.000Z');
  assert.equal(updated.owner, 'builder');
  assert.deepEqual(updated.itemsTouched, ['alpha']);
  writeSessionRecord({ id: 'session:one', end: '2026-12-09T13:00:00Z', itemsTouched: ['beta', 'alpha'] }, f);
  const finished = readSessionRecord('one', f).value;
  assert.deepEqual(finished, { id: 'one', start: '2026-12-09T09:00:00.000Z', end: '2026-12-09T13:00:00.000Z',
    itemsTouched: ['alpha', 'beta'], owner: 'builder' });
  assert.equal(recordWatchdogSessions({ episodes: { value: closed.state }, escalation: { value: { open: [] } } }, f).value.length, 1);
  assert.deepEqual(readSessionRecords(f).value, [finished]);
  const healthy = classifySession({ session: { sessionId: 'healthy', status: 'busy' },
    dead: false, activity: { at: Date.parse(at), marker: null }, now: Date.parse(at) });
  assert.equal(healthy.class, 'healthy-long-run');
  const live = recordWatchdogSessions({ classifications: [healthy], unknown: [], invalidRegistry: 0 }, f);
  assert.deepEqual(live.value.map((entry) => entry.id), ['healthy']);
  assert.equal(live.value[0].start.unknown, true);
  assert.equal(live.coverage.unknown, true);
  assert.deepEqual(readSessionRecords(f).value.map((entry) => entry.id), ['healthy', 'one']);
  assert.equal(readSessionRecords(f).coverage.unknown, true);
  assert.throws(() => writeSessionRecord({ id: 'session:one', subject: { sessionId: 'other' } }, f), /invalid/u);
  assert.equal(readSessionRecord('../one', f).unknown, true);
  assert.equal(recordWatchdogSessions({ episodes: { unknown: true, reason: 'unreadable', since: at } }, f).reason, 'unreadable');
  fs.writeFileSync(readSessionRecord('one', f).source, '{bad');
  assert.equal(readSessionRecord('one', f).unknown, true);
  assert.equal(readSessionRecords(f).unknown, true);
  assert.throws(() => writeSessionRecord({ id: 'session:one' }, f), /unreadable/u);
});

test('missing-day-unknown', (t) => {
  const f = fixture(t);
  assert.deepEqual(readDailySnapshot('2026-12-09', f), { unknown: true, reason: 'snapshot missing', since: at });
  assert.equal(readDailySnapshot('../2026-12-09', f).reason, 'invalid snapshot date');
  assert.equal(readDailySnapshot('2026-02-30', f).reason, 'invalid snapshot date');
  assert.equal(readSessionRecord('missing', f).reason, 'session record missing');
  assert.equal(readSessionRecords(f).reason, 'session records missing');
  const dir = path.join(f.factory, 'snapshots');
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, '2026-12-09.json');
  for (const contents of ['{bad', JSON.stringify({ date: '2026-12-09', generatedAt: at, items: [], gates: [] })]) {
    fs.writeFileSync(file, contents);
    assert.equal(readDailySnapshot('2026-12-09', f).reason, 'snapshot unreadable or invalid');
  }
  fs.writeFileSync(file, Buffer.alloc(8 * 1024 * 1024 + 1));
  assert.equal(readDailySnapshot('2026-12-09', f).reason, 'snapshot unreadable or invalid');
});
