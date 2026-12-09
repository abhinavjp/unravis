import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createHash } from 'node:crypto';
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

test('daily snapshot survives a pruning error', (t) => {
  const f = fixture(t);
  const original = fs.opendirSync;
  fs.opendirSync = () => { throw new Error('pruning failed'); };
  let result;
  try { result = writeDailySnapshot({ items: [], gates: [], health: [] }, f); }
  finally { fs.opendirSync = original; }
  assert.equal(result.written, true);
  assert.equal(result.pruneError, 'pruning failed');
  assert.equal(readDailySnapshot('2026-12-09', f).value.date, '2026-12-09');
});

test('session retention removes only old valid owned records', (t) => {
  const f = fixture(t);
  const day = 86400000;
  const time = Date.parse(at);
  const old = writeSessionRecord({ id: 'session:old' }, { ...f, now: () => time - 31 * day }).source;
  const boundary = writeSessionRecord({ id: 'session:boundary' }, { ...f, now: () => time - 30 * day }).source;
  const recent = writeSessionRecord({ id: 'session:recent' }, { ...f, now: () => time - 29 * day }).source;
  const dir = path.dirname(old);
  const foreign = path.join(dir, 'foreign.json');
  const invalid = path.join(dir, `${'f'.repeat(64)}.json`);
  const nullFile = path.join(dir, `${'d'.repeat(64)}.json`);
  const nullIdFile = path.join(dir, `${'c'.repeat(64)}.json`);
  const link = path.join(dir, `${'e'.repeat(64)}.json`);
  fs.writeFileSync(foreign, 'foreign');
  fs.writeFileSync(invalid, '{}');
  fs.writeFileSync(nullFile, 'null');
  fs.writeFileSync(nullIdFile, '{"id":null}');
  fs.utimesSync(foreign, new Date(time - 40 * day), new Date(time - 40 * day));
  fs.utimesSync(invalid, new Date(time - 40 * day), new Date(time - 40 * day));
  fs.utimesSync(nullFile, new Date(time - 40 * day), new Date(time - 40 * day));
  fs.utimesSync(nullIdFile, new Date(time - 40 * day), new Date(time - 40 * day));
  fs.symlinkSync(foreign, link);
  writeSessionRecord({ id: 'session:current' }, f);
  assert.equal(fs.existsSync(old), false);
  for (const file of [boundary, recent, foreign, invalid, nullFile, nullIdFile, link]) assert.equal(fs.existsSync(file), true);
});

test('watchdog counts writes, unchanged records and isolated failures', (t) => {
  const f = fixture(t);
  const input = { classifications: [
    { kind: 'session', id: 'session:one', owner: 'builder' },
    { kind: 'session', id: 'session:bad/id' },
    { kind: 'session', id: 'session:two' },
  ] };
  const first = recordWatchdogSessions(input, f);
  assert.deepEqual([first.written, first.skipped, first.failed], [2, 0, 1]);
  assert.deepEqual(first.value.map((value) => value.id), ['one', 'two']);
  const file = readSessionRecord('one', f).source;
  const before = fs.statSync(file);
  const second = recordWatchdogSessions(input, { ...f, now: clock('2026-12-10T12:00:00Z') });
  assert.deepEqual([second.written, second.skipped, second.failed], [0, 2, 1]);
  assert.equal(fs.statSync(file).mtimeMs, before.mtimeMs);
  assert.equal(fs.statSync(file).ino, before.ino);
  input.classifications[0].owner = 'reviewer';
  const third = recordWatchdogSessions(input, f);
  assert.deepEqual([third.written, third.skipped, third.failed], [1, 1, 1]);
  assert.equal(readSessionRecord('one', f).value.owner, 'reviewer');
});

test('watchdog leaves unchanged session files intact', (t) => {
  const f = fixture(t);
  const input = { classifications: [{ kind: 'session', id: 'session:one' }] };
  recordWatchdogSessions(input, f);
  const file = readSessionRecord('one', f).source;
  const before = fs.statSync(file);
  const result = recordWatchdogSessions(input, { ...f, now: clock('2026-12-10T12:00:00Z') });
  assert.equal(result.skipped, 1);
  assert.equal(fs.statSync(file).ino, before.ino);
  assert.equal(fs.statSync(file).mtimeMs, before.mtimeMs);
});

test('watchdog continues after an invalid session', (t) => {
  const f = fixture(t);
  const result = recordWatchdogSessions({ classifications: [
    { kind: 'session', id: 'session:bad/id' },
    { kind: 'session', id: 'session:good' },
  ] }, f);
  assert.equal(result.failed, 1);
  assert.equal(result.written, 1);
  assert.equal(readSessionRecord('good', f).value.id, 'good');
});

test('retention prunes an unchanged record past the age limit', (t) => {
  const f = fixture(t);
  const old = { ...f, now: () => Date.parse(at) - 31 * 86400000 };
  const file = writeSessionRecord({ id: 'session:one', owner: 'first' }, old).source;
  const result = recordWatchdogSessions({ classifications: [{ kind: 'session', id: 'session:one' }] }, f);
  assert.deepEqual([result.written, result.skipped, result.failed], [0, 1, 0]);
  assert.equal(fs.existsSync(file), false);
});

test('session inventory returns the newest 4096 records', (t) => {
  const f = fixture(t);
  const dir = path.join(f.factory, 'sessions');
  fs.mkdirSync(dir, { recursive: true });
  const base = Date.parse(at);
  for (let i = 0; i < 4100; i++) {
    const id = `session-${String(i).padStart(4, '0')}`;
    const name = `${createHash('sha256').update(id).digest('hex')}.json`;
    const file = path.join(dir, name);
    fs.writeFileSync(file, JSON.stringify({ id, start: at, end: at, itemsTouched: [], owner: 'owner' }));
    fs.utimesSync(file, new Date(base + i * 1000), new Date(base + i * 1000));
  }
  fs.writeFileSync(path.join(dir, 'foreign'), 'ignored');
  const result = readSessionRecords(f);
  assert.equal(result.truncated, true);
  assert.equal(result.value.length, 4096);
  assert.equal(result.value[0].id, 'session-0004');
  assert.equal(result.value.at(-1).id, 'session-4099');
  assert.equal(result.coverage.unknown, true);
});
