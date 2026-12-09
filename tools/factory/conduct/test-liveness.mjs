import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { readLiveness, recordLiveness } from './liveness.mjs';

const SHA = 'a'.repeat(40);
const NEXT = 'b'.repeat(40);
const start = Date.parse('2026-12-09T12:00:00.000Z');
const ok = (stdout) => ({ status: 0, stdout });

function fixture(t) {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-liveness-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  const directory = path.join(local, 'Unravis', 'factory');
  const file = path.join(directory, 'liveness.json');
  const writes = [];
  const calls = [];
  const statuses = new Map();
  const faults = {};
  let time = start;
  let head = SHA;
  function run(command, args, root) {
    calls.push({ command, args, root });
    assert.equal(command, 'gh');
    assert.equal(root, local);
    assert.equal(args[0], 'api');
    if (args[1] === 'repos/{owner}/{repo}/commits/develop') {
      assert.deepEqual(args.slice(2), ['--jq', '{sha: .sha, html_url: .html_url}']);
      if (faults.head) return { status: 1, stderr: 'secret diagnostic' };
      return ok(JSON.stringify({ sha: head, html_url: `https://github.com/example/project/commit/${head}` }));
    }
    const read = /^repos\/\{owner\}\/\{repo\}\/commits\/([a-f0-9]+)\/statuses\?per_page=100$/u.exec(args[1]);
    if (read) {
      if (faults.read) return { status: 1, stderr: 'secret diagnostic' };
      return ok(JSON.stringify([statuses.get(read[1]) ?? []]));
    }
    const write = /^repos\/\{owner\}\/\{repo\}\/statuses\/([a-f0-9]+)$/u.exec(args[1]);
    assert.ok(write);
    assert.deepEqual(args.slice(2, 4), ['--method', 'POST']);
    const fields = {};
    for (let i = 4; i < args.length; i += 2) {
      assert.equal(args[i], '-f');
      const index = args[i + 1].indexOf('=');
      fields[args[i + 1].slice(0, index)] = args[i + 1].slice(index + 1);
    }
    if (faults.write) return { status: 1, stderr: 'secret diagnostic' };
    writes.push({ sha: write[1], ...fields });
    statuses.set(write[1], [fields, ...(statuses.get(write[1]) ?? [])]);
    return ok('{}');
  }
  const pass = (options = {}) => recordLiveness({ root: local, env, run, now: () => time, ...options });
  const read = () => JSON.parse(fs.readFileSync(file, 'utf8'));
  const pause = () => {
    fs.mkdirSync(directory, { recursive: true });
    fs.writeFileSync(path.join(directory, 'PAUSE'), '');
  };
  return { pass, read, pause, writes, calls, faults, file, env,
    at: (value) => { time = value; }, head: (value) => { head = value; } };
}

test('status-set-each-pass', (t) => {
  const f = fixture(t);
  assert.equal(f.pass().result, 'written');
  f.at(start + 600_000);
  assert.equal(f.pass().result, 'written');
  f.head(NEXT);
  assert.equal(f.pass().result, 'written');
  assert.deepEqual(f.writes.map((entry) => entry.sha), [SHA, SHA, NEXT]);
  assert.ok(f.writes.every((entry) => entry.context === 'factory/conductor' && entry.state === 'success'));
  assert.notEqual(f.writes[0].target_url, f.writes[1].target_url);
  assert.match(f.writes[2].target_url, new RegExp(`/commit/${NEXT}#factory-conductor-`));
});

test('set-failure-recorded', (t) => {
  const f = fixture(t);
  f.pass();
  f.at(start + 600_000);
  f.faults.write = true;
  const result = f.pass();
  assert.equal(result.result, 'unknown');
  assert.equal(result.reason, 'could not write commit status');
  assert.equal(result.heartbeatAgeSeconds, 600);
  assert.equal(f.read().lastSuccessfulAt, new Date(start).toISOString());
  assert.equal(f.read().since, new Date(start + 600_000).toISOString());
  f.at(start + 610_000);
  assert.equal(f.pass().since, new Date(start + 600_000).toISOString());
  assert.doesNotMatch(JSON.stringify(f.read()), /secret diagnostic/u);
  f.faults.write = false;
  f.at(start + 620_000);
  assert.equal(f.pass().result, 'written');
  assert.equal(f.read().lastSuccessfulAt, new Date(start + 620_000).toISOString());
  assert.equal(f.read().since, undefined);
});

test('age-computed-fake-clock', (t) => {
  const f = fixture(t);
  f.at(start - 60_000);
  const first = f.pass();
  assert.equal(first.ageSeconds, null);
  assert.equal(first.heartbeatAgeSeconds, null);
  assert.equal(f.writes[0].description, 'last pass unknown');
  f.at(start + 65_900);
  const second = f.pass();
  assert.equal(second.ageSeconds, 125);
  assert.equal(second.heartbeatAgeSeconds, 125);
  assert.equal(f.read().ageSeconds, 125);
  assert.equal(f.writes[1].description, 'last pass 125s ago');
  f.at(start - 1);
  assert.equal(f.pass().ageSeconds, null);
});

test('paused-reports-paused', (t) => {
  const f = fixture(t);
  f.pause();
  assert.equal(f.pass().result, 'written');
  assert.equal(f.pass({ failureReason: 'observation failed' }).result, 'written');
  f.at(start + 600_000);
  assert.equal(f.pass({ failureReason: 'observation failed' }).result, 'written');
  assert.deepEqual(f.writes.map((entry) => entry.description), ['paused', 'paused', 'paused']);
  assert.deepEqual(f.writes.map((entry) => entry.state), ['success', 'failure', 'failure']);
  assert.equal(f.read().paused, true);
});

test('level-0-heartbeat-written', (t) => {
  const f = fixture(t);
  assert.equal(f.pass().result, 'written');
  assert.equal(f.writes[0].context, 'factory/conductor');
  assert.ok(f.calls.every((call) => call.command === 'gh'));
});

test('gate-status-never-written-here', (t) => {
  const f = fixture(t);
  f.pass({ failureReason: 'planner failed' });
  f.at(start + 1000);
  f.pass();
  assert.deepEqual(f.writes.map((entry) => entry.context), ['factory/conductor', 'factory/conductor']);
  assert.equal(f.writes[0].state, 'failure');
  assert.equal(f.writes[0].description, 'planner failed');
  assert.equal(f.writes[1].state, 'success');
});

test('head-and-status-read-failures-are-unknown', (t) => {
  const f = fixture(t);
  f.faults.head = true;
  assert.equal(f.pass().reason, 'develop head unavailable');
  assert.equal(f.read().status, 'unknown');
  assert.equal(f.writes.length, 0);
  f.faults.head = false;
  f.faults.read = true;
  assert.equal(f.pass().reason, 'could not read commit statuses');
  assert.equal(f.writes.length, 0);
  assert.doesNotMatch(JSON.stringify(f.read()), /secret diagnostic/u);
});

test('unreadable-local-state-never-invents-an-age', (t) => {
  const f = fixture(t);
  f.pass();
  fs.writeFileSync(f.file, 'x'.repeat(8193));
  f.at(start + 600_000);
  const result = f.pass();
  assert.equal(result.result, 'written');
  assert.equal(result.ageSeconds, null);
  assert.equal(result.heartbeatAgeSeconds, null);
  assert.equal(f.writes[1].description, 'last pass unknown');
});

test('failed-local-record-is-unknown', (t) => {
  const f = fixture(t);
  fs.mkdirSync(f.file, { recursive: true });
  const result = f.pass();
  assert.equal(result.result, 'unknown');
  assert.equal(result.status, 'unknown');
  assert.equal(result.reason, 'liveness record unavailable');
  assert.equal(f.writes.length, 1);
});

test('bucket deduplication uses local cache and recovers from lost local state', (t) => {
  const f = fixture(t);
  const readCount = () => f.calls.filter((call) => call.args[1].includes('/statuses?')).length;
  assert.equal(f.pass().result, 'written');
  assert.equal(readCount(), 1);
  f.at(start + 60_000);
  assert.equal(f.pass().result, 'unchanged');
  assert.equal(readCount(), 1);
  assert.equal(f.writes.length, 1);
  assert.deepEqual(f.read().lastStatus, { sha: SHA, bucket: Math.floor(start / 600_000), state: 'success' });
  fs.unlinkSync(f.file);
  assert.equal(f.pass().result, 'unchanged');
  assert.equal(readCount(), 2);
  assert.equal(f.writes.length, 1);
  assert.equal(f.pass({ failureReason: 'failed' }).result, 'written');
  assert.equal(readCount(), 3);
  assert.equal(f.pass({ failureReason: 'different failure' }).result, 'unchanged');
  f.at(start + 600_000);
  assert.equal(f.pass({ failureReason: 'failed' }).result, 'written');
  assert.equal(readCount(), 4);
  f.head(NEXT);
  assert.equal(f.pass({ failureReason: 'failed' }).result, 'written');
  assert.equal(readCount(), 5);
  assert.deepEqual(f.writes.map((row) => row.state), ['success', 'failure', 'failure', 'failure']);
});

test('liveness age is evaluated at read time with skew and expiry', (t) => {
  const f = fixture(t);
  const read = (time, maxAgeMs) => readLiveness({ file: f.file, now: () => time, maxAgeMs });
  assert.equal(read(start).state, 'unknown');
  f.pass();
  assert.deepEqual(read(start + 5000), { state: 'alive', ageSeconds: 5, passAt: new Date(start).toISOString() });
  assert.equal(read(start + 1_800_000).state, 'alive');
  assert.equal(read(start + 1_800_001).state, 'stale');
  assert.equal(read(start + 5001, 5000).state, 'stale');
  assert.equal(read(start - 60_000).state, 'alive');
  assert.equal(read(start - 60_001).state, 'unknown');
  const valid = f.read();
  fs.writeFileSync(f.file, '{broken');
  assert.equal(read(start).state, 'unknown');
  fs.writeFileSync(f.file, JSON.stringify({ schema: 1, passAt: new Date(start).toISOString(), lastSuccessfulAt: null }));
  assert.equal(read(start).state, 'unknown');
  fs.writeFileSync(f.file, JSON.stringify({ ...valid, passAt: new Date(start + 60_001).toISOString() }));
  assert.equal(read(start).state, 'unknown');
  fs.writeFileSync(f.file, JSON.stringify({ ...valid, lastSuccessfulAt: new Date(start + 60_001).toISOString() }));
  assert.equal(read(start).state, 'unknown');
  fs.writeFileSync(f.file, JSON.stringify({ schema: 1, passAt: valid.passAt, lastSuccessfulAt: valid.lastSuccessfulAt }));
  assert.equal(read(start).state, 'unknown');
});

test('failure descriptions retain only permitted characters', (t) => {
  const f = fixture(t);
  assert.equal(f.pass({ failureReason: 'bad\n🔑<>;/ A_z-9.:/'.repeat(30) }).result, 'written');
  const description = f.writes[0].description;
  assert.match(description, /^[A-Za-z0-9 .:_/-]+$/u);
  assert.equal(description.length, 140); // The status writer also enforces GitHub's limit.
  assert.equal(description, 'bad/ A_z-9.:/'.repeat(30).slice(0, 140));
});
