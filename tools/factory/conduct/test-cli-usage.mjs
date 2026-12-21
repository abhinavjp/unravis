// Usage reading from the claude CLI's rate_limit_event (BL-1236): parser, stream scan, rate-limited probe, and the replenish gate on it.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { envelopeOf, parseCliRateLimit, PROBE_ID, probeRequest, readCliUsage, readStreams } from './cli-usage.mjs';
import { usageGate } from './replenish.mjs';

const NOW = Date.parse('2026-12-21T15:00:00Z');
const AT = new Date(NOW - 60_000).toISOString();
// The shape observed on the owner's installed claude: fractions 0..1, resetsAt in epoch seconds.
const REAL = JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { status: 'allowed', unifiedWindows: {
  five_hour: { utilization: 0.23, resetsAt: 1766336400 }, seven_day: { utilization: 0.01, resetsAt: 1766800000 } } } });
const event = (five, seven) => JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { unifiedWindows: { five_hour: { utilization: five }, seven_day: { utilization: seven } } } });

test('parser: fractions become percent; newest event wins; corrupt lines ignored; anything else is unverified', () => {
  const r = parseCliRateLimit(['{"type":"system"}', '{broken', REAL, 'plain text'], { observedAt: AT });
  assert.deepEqual([r.pct5h, r.pct7d, r.observedAt, r.resetsAt.pct5h], [23, 1, AT, 1766336400]);
  assert.equal(parseCliRateLimit([REAL, event(0.5, 0.6)], { observedAt: AT }).pct5h, 50);
  assert.equal(parseCliRateLimit([event(0.5, 0.6), REAL], { observedAt: AT }).pct5h, 23);
  const flat = JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { rateLimitType: 'five_hour', utilization: 0.4 } });
  assert.equal(parseCliRateLimit([flat], { observedAt: AT }).pct5h, 40);
  assert.equal(parseCliRateLimit([flat], { observedAt: AT }).pct7d, null);
  for (const bad of [23, 1.5, -0.1, '0.2', null, NaN]) assert.equal(parseCliRateLimit([event(bad, 0.1)], { observedAt: AT }).pct5h, null, String(bad));
  assert.equal(parseCliRateLimit(['{broken', '{"type":"result"}']), null);
  assert.equal(parseCliRateLimit([], {}), null);
  assert.equal(parseCliRateLimit([REAL]).observedAt, null);
  assert.equal(parseCliRateLimit([JSON.stringify({ ...JSON.parse(REAL), timestamp: AT })]).observedAt, AT);
});

test('envelope and gate: fresh under reserve starts; stale, partial, missing or over reserve does not', () => {
  const at = (iso) => envelopeOf(parseCliRateLimit([REAL], { observedAt: iso }));
  assert.equal(usageGate(at(AT), NOW), null);
  assert.match(usageGate(at(new Date(NOW - 11 * 60_000).toISOString()), NOW), /stale/u);
  assert.equal(envelopeOf(parseCliRateLimit([event(0.1, 7)], { observedAt: AT })), null);
  assert.equal(envelopeOf(parseCliRateLimit([REAL])), null);
  assert.equal(envelopeOf(null), null);
  assert.match(usageGate(envelopeOf(parseCliRateLimit([event(0.1, 0.9)], { observedAt: AT })), NOW), /weekly usage 90%/u);
  assert.match(usageGate(envelopeOf(parseCliRateLimit([event(0.85, 0.1)], { observedAt: AT })), NOW), /5-hour usage 85%/u);
  assert.match(usageGate(envelopeOf(null), NOW), /no usage reading/u);
});

function worker(logs) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'cli-usage-'));
  for (const [job, { startedAt, log }] of Object.entries(logs)) {
    const dir = path.join(root, 'outbox', 'jobs', job);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'job.json'), JSON.stringify({ jobId: job, startedAt }));
    fs.writeFileSync(path.join(dir, 'log.txt'), log);
    fs.mkdirSync(path.join(root, 'inbox'), { recursive: true }); // the owner queued it: the inbox file time bounds the worker's own times
    const q = path.join(root, 'inbox', `${job}.json`);
    fs.writeFileSync(q, '{}'); fs.utimesSync(q, new Date(startedAt), new Date(startedAt));
  }
  return root;
}

test('streams: newest job log with an event within ten minutes; older or event-less logs give nothing', () => {
  const root = worker({ a: { startedAt: AT, log: `${REAL}\n` }, b: { startedAt: new Date(NOW - 30_000).toISOString(), log: 'no event here\n' },
    old: { startedAt: new Date(NOW - 3_600_000).toISOString(), log: `${event(0.9, 0.9)}\n` } });
  try {
    const e = readStreams({ root }, NOW);
    assert.deepEqual([e.value.pct5h, e.value.pct7d, e.observedAt], [23, 1, AT]);
    assert.equal(readStreams({ root }, NOW + 20 * 60_000), null);
    assert.equal(readStreams({ root: path.join(root, 'nope') }, NOW), null);
  } finally { fs.rmSync(root, { recursive: true, force: true }); }
});

test('probe: one fixed one-word request, rate limited to once per 5 minutes, fails closed', async () => {
  const root = worker({}), state = fs.mkdtempSync(path.join(os.tmpdir(), 'cli-usage-state-'));
  const ai = { command: ['claude', '-p'] };
  const sent = [];
  const submit = (iso, request) => { sent.push(request); };
  const doneWith = (log) => (iso, jobId) => {
    const dir = path.join(root, 'outbox', 'jobs', jobId);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'log.txt'), log);
    return { state: 'done', done: { startedAt: AT } };
  };
  try {
    const req = probeRequest(ai, 1);
    assert.equal(req.id, PROBE_ID);
    assert.ok(req.claude.includes('--max-turns') && req.claude.includes('stream-json') && req.claude.includes('--strict-mcp-config'));
    assert.throws(() => probeRequest({ command: ['node'] }, 1), /by name/u);
    const common = { stateDir: state, iso: { root }, ai, now: NOW, submit, sleep: async () => {}, makeBundle: () => true };
    assert.equal(await readCliUsage({ ...common, jobState: doneWith('garbage\n') }), null); // no event: fail closed
    assert.equal(sent.length, 1);
    assert.equal(await readCliUsage({ ...common, now: NOW + 60_000, jobState: doneWith(`${REAL}\n`) }), null); // within 5 min: no second probe
    assert.equal(sent.length, 1);
    const e = await readCliUsage({ ...common, now: NOW + 6 * 60_000, jobState: doneWith(`${REAL}\n`) });
    assert.equal(sent.length, 2);
    assert.deepEqual([e.value.pct5h, e.value.pct7d], [23, 1]);
    assert.equal(await readCliUsage({ ...common, now: NOW + 12 * 60_000, jobState: () => ({ state: 'running' }) }), null);
    assert.equal(await readCliUsage({ ...common, now: NOW + 20 * 60_000, probe: false, jobState: () => assert.fail('no probe') }), null);
    assert.equal(await readCliUsage({ ...common, now: NOW + 30 * 60_000, makeBundle: () => false, jobState: () => ({ state: 'missing' }) }), null);
    assert.equal(sent.length, 2);
  } finally { fs.rmSync(root, { recursive: true, force: true }); fs.rmSync(state, { recursive: true, force: true }); }
});
