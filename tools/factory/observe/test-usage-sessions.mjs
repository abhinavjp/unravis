import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { readUsage } from './usage.mjs';
import { readSessions } from './sessions.mjs';

function fixture(t) {
  const stateDir = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-observe-'));
  t.after(() => fs.rmSync(stateDir, { recursive: true, force: true }));
  return { stateDir, write: (name, value) => fs.writeFileSync(path.join(stateDir, name), JSON.stringify(value)) };
}
const state = { schema: 1, subjects: {}, history: [] };
const report = (open) => ({ schema: 1, open, unknown: [] });

test('usage-labelled-proxy', async () => {
  const result = await readUsage({ reader: async () => ({ fiveHourPct: 23, sevenDayPct: 46 }) });
  assert.deepEqual(result.value, { pct5h: 23, pct7d: 46, label: 'proxy' });
});

test('usage-unreadable-unknown', async () => {
  assert.equal((await readUsage({ reader: async () => { throw new Error('unreadable'); } })).unknown, true);
  assert.equal((await readUsage({ reader: async () => ({ fiveHourPct: null, sevenDayPct: null }) })).unknown, true);
});

test('usage-partial-and-out-of-range', async () => {
  for (const invalid of [-1, 101, NaN, null, undefined]) {
    assert.deepEqual((await readUsage({ reader: async () => ({ fiveHourPct: invalid, sevenDayPct: 42 }) })).value, { pct5h: null, pct7d: 42, label: 'proxy' });
    assert.deepEqual((await readUsage({ reader: async () => ({ fiveHourPct: 24, sevenDayPct: invalid }) })).value, { pct5h: 24, pct7d: null, label: 'proxy' });
    assert.equal((await readUsage({ reader: async () => ({ fiveHourPct: invalid, sevenDayPct: invalid }) })).unknown, true);
  }
});

test('session-freshness-and-unknown-timestamp', (t) => {
  const f = fixture(t);
  const now = Date.now();
  for (const [name, value, key] of [['watchdog.json', state, 'episodes'], ['escalation.json', report([]), 'escalation']]) {
    f.write(name, { ...value, generatedAt: new Date(now - 1000).toISOString() });
    let result = readSessions({ ...f, now: () => now, staleAfterMs: 2000 })[key];
    assert.equal(result.stale, false);
    assert.equal(result.ageMs, 1000);
    f.write(name, { ...value, generatedAt: new Date(now - 3000).toISOString() });
    result = readSessions({ ...f, now: () => now, staleAfterMs: 2000 })[key];
    assert.equal(result.unknown, true);
    assert.equal(result.stale, true);
    assert.equal(result.ageMs, 3000);
    assert.equal(result.value, undefined);
    f.write(name, { ...value, generatedAt: null });
    result = readSessions({ ...f, now: () => now })[key];
    assert.equal(result.unknown, true);
    assert.match(result.reason, /timestamp/u);
    f.write(name, value);
    fs.utimesSync(path.join(f.stateDir, name), new Date(now - 5000), new Date(now - 5000));
    result = readSessions({ ...f, now: () => now, staleAfterMs: 2000 })[key];
    assert.equal(result.stale, true);
    assert.ok(Math.abs(result.ageMs - 5000) < 5, `ageMs from file mtime is ${result.ageMs}`); // mtime has sub-ms precision on Linux
  }
});

test('watchdog-corrupt-subject-unknown', (t) => {
  const f = fixture(t);
  for (const entry of [null, [], { class: 3 }, { class: 'stalled', attempts: 'many' }]) {
    f.write('watchdog.json', { ...state, subjects: { subject: entry } });
    const result = readSessions(f).episodes;
    assert.equal(result.unknown, true);
    assert.match(result.reason, /watchdog\.json/u);
  }
});

test('escalation-open-episode', (t) => {
  const f = fixture(t);
  const episode = { id: 'session:one', class: 'stalled' };
  f.write('watchdog.json', { ...state, subjects: { 'session:one': episode } });
  f.write('escalation.json', report([episode]));
  const result = readSessions(f);
  assert.deepEqual(result.episodes.value.subjects['session:one'], episode);
  assert.deepEqual(result.escalation.value.open, [episode]);
});

test('escalation-missing-unknown', (t) => {
  const f = fixture(t);
  const result = readSessions(f);
  assert.equal(result.escalation.unknown, true);
  assert.match(result.escalation.reason, /escalation\.json/u);
  assert.equal(result.episodes.unknown, true);
  assert.match(result.episodes.reason, /watchdog\.json/u);
});

test('escalation-empty-list-real', (t) => {
  const f = fixture(t);
  f.write('watchdog.json', state);
  f.write('escalation.json', report([]));
  const result = readSessions(f);
  assert.deepEqual(result.escalation.value.open, []);
  assert.deepEqual(result.episodes.value.history, []);
});

test('corrupt-file-unknown-not-quarantined', (t) => {
  const f = fixture(t);
  for (const name of ['watchdog.json', 'escalation.json']) fs.writeFileSync(path.join(f.stateDir, name), '{broken');
  const result = readSessions(f);
  for (const [key, name] of [['episodes', 'watchdog.json'], ['escalation', 'escalation.json']]) {
    assert.equal(result[key].unknown, true);
    assert.match(result[key].reason, new RegExp(name.replace('.', '\\.')));
    assert.equal(fs.readFileSync(path.join(f.stateDir, name), 'utf8'), '{broken');
    assert.equal(fs.existsSync(path.join(f.stateDir, name + '.bad')), false);
  }
});
