// Usage reading from the claude CLI's rate_limit_event (BL-1236): parser, stream scan, rate-limited probe, and the replenish gate on it.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import net from 'node:net';
import { envelopeOf, listenForUsage, MAX_WIRE, parseCliRateLimit, readCache, readCliUsage, usageRequest } from './cli-usage.mjs';
import { captureUsage, JOB_ID, requestProblem, runRequest, sendUsage, usageArgv } from '../isolation/launcher.mjs';
import { usageGate } from './replenish.mjs';

const NOW = Date.parse('2026-12-21T15:00:00Z');
const AT = new Date(NOW - 60_000).toISOString();
// The shape observed on the owner's installed claude: fractions 0..1, resetsAt in epoch seconds.
const REAL = JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { status: 'allowed', unifiedWindows: {
  five_hour: { utilization: 0.23, resetsAt: 1766336400 }, seven_day: { utilization: 0.01, resetsAt: 1766800000 } } } });
const event = (five, seven) => JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { unifiedWindows: { five_hour: { utilization: five }, seven_day: { utilization: seven } } } });

test('a reading that allows paid extra usage is never used', () => {
  const withExtra = (extra) => { const e = JSON.parse(REAL); Object.assign(e.rate_limit_info, extra); return JSON.stringify(e); };
  const read = (...lines) => envelopeOf(parseCliRateLimit(lines, { observedAt: AT }));
  assert.ok(read(withExtra({ overageStatus: 'rejected', isUsingOverage: false })));
  assert.equal(read(withExtra({ overageStatus: 'allowed', isUsingOverage: false })), null);
  assert.equal(read(withExtra({ overageStatus: 'rejected', isUsingOverage: true })), null);
  assert.equal(read(withExtra({ overageStatus: 'allowed_warning' }), REAL), null, 'a later event does not clear it');
});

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
  // the worker's own timestamp is never trusted
  assert.equal(parseCliRateLimit([JSON.stringify({ ...JSON.parse(REAL), timestamp: '2030-01-01T00:00:00Z' })], { observedAt: AT }).observedAt, AT);
  assert.equal(parseCliRateLimit([JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { unifiedWindows: { __proto__: { five_hour: { utilization: 0.5 } } } } })], { observedAt: AT }).pct5h, null);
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


const send = (port, text, { end = true } = {}) => new Promise((resolve) => {
  const socket = net.connect({ host: '127.0.0.1', port });
  socket.on('error', () => resolve(false));
  socket.on('close', () => resolve(true));
  socket.on('connect', () => (end ? socket.end(text) : socket.write(text)));
});

test('owner socket: right nonce gives lines; wrong nonce, oversize, nothing and timeout give null', async () => {
  for (const [name, make, expect] of [
    ['good', (n) => `${n}\n${REAL}\n`, [REAL, '']],
    ['wrong nonce', () => `${'0'.repeat(32)}\n${REAL}\n`, null],
    ['oversize', (n) => `${n}\n${'x'.repeat(MAX_WIRE + 10)}\n`, null],
    ['empty', () => '', null]]) {
    const l = await listenForUsage({ timeoutMs: 3000 });
    await send(l.port, make(l.nonce));
    assert.deepEqual(await l.result, expect, name);
  }
  const l = await listenForUsage({ timeoutMs: 100 });
  assert.equal(await l.result, null); // timeout
});

test('hostile worker output over the socket: garbage, forged values, many events; only numbers in 0..1 survive', async () => {
  const run = async (text) => {
    const l = await listenForUsage({ timeoutMs: 3000 });
    await send(l.port, `${l.nonce}\n${text}`);
    const lines = await l.result;
    return lines && envelopeOf(parseCliRateLimit(lines.slice(0, 200), { observedAt: AT }));
  };
  assert.equal(await run('not json\n{"type":"rate_limit_event"\n\u0000\u0001\n'), null);
  assert.equal(await run(`${event(7, 0.1)}\n`), null); // forged percent, not a fraction
  assert.equal(await run(`${event(-1, 0.1)}\n`), null);
  assert.equal(await run(`${event('0.1', 0.1)}\n`), null);
  assert.equal(await run(`${REAL}\n${event(99, 99)}\n`), null, 'newest event is unverified: fail closed');
  assert.equal((await run(`${event(0.9, 0.9)}\n${REAL}\n`)).value.pct5h, 23, 'newest event wins');
  const many = `${Array.from({ length: 5000 }, () => event(0.5, 0.5)).join('\n')}\n${REAL}\n`;
  await run(many.slice(0, MAX_WIRE - 100)); // bounded and never throws
});

test('readCliUsage: cache first (owner-written), one probe per 5 minutes, fail closed, nothing read from the worker folders', async () => {
  const state = fs.mkdtempSync(path.join(os.tmpdir(), 'cli-usage-state-'));
  const iso = { root: path.join(os.tmpdir(), 'cli-usage-no-such-worker-root') }; // never touched: the owner reads no worker file
  const queued = [];
  const fakeWorker = (lines) => (cfg, request) => { queued.push(request); send(request.port, `${request.nonce}\n${lines.join('\n')}\n`); };
  try {
    const bad = await readCliUsage({ stateDir: state, iso, now: NOW, waitMs: 2000, submit: fakeWorker(['garbage']) });
    assert.equal(bad, null);
    assert.equal(queued.length, 1);
    assert.equal(await readCliUsage({ stateDir: state, iso, now: NOW + 60_000, waitMs: 2000, submit: fakeWorker([REAL]) }), null); // rate limited
    assert.equal(queued.length, 1);
    const e = await readCliUsage({ stateDir: state, iso, now: NOW + 6 * 60_000, waitMs: 2000, submit: fakeWorker([REAL]) });
    assert.deepEqual([e.value.pct5h, e.value.pct7d, e.source], [23, 1, 'claude cli rate_limit_event']);
    assert.equal(queued.length, 2);
    assert.equal(queued[1].kind, 'usage');
    assert.deepEqual(Object.keys(queued[1]).sort(), ['jobId', 'kind', 'nonce', 'port']);
    // the cache answers without a probe while under ten minutes old, and expires after
    assert.equal((await readCliUsage({ stateDir: state, iso, now: NOW + 9 * 60_000, submit: () => assert.fail('no probe') })).value.pct5h, 23);
    assert.equal(readCache(state, NOW + 6 * 60_000 + 11 * 60_000), null);
    assert.equal(await readCliUsage({ stateDir: state, iso, now: NOW + 30 * 60_000, probe: false, submit: () => assert.fail('no probe') }), null);
    // worker never answers: timeout, null
    assert.equal(await readCliUsage({ stateDir: state, iso, now: NOW + 60 * 60_000, waitMs: 200, submit: () => {} }), null);
    // a corrupt or forged cache is not a reading
    fs.writeFileSync(path.join(state, 'replenish', 'usage-reading.json'), '{"pct5h":5,"pct7d":5,"observedAt":"2030-01-01T00:00:00Z"}');
    assert.equal(readCache(state, NOW + 60 * 60_000), null);
  } finally { fs.rmSync(state, { recursive: true, force: true }); }
});

test('launcher usage kind: fixed command, request carries only a port and a nonce, stdout captured on a pipe and bounded', async () => {
  assert.equal(requestProblem(usageRequest(40000, 'a'.repeat(32), 1), 'usage.1'), null);
  assert.ok(JOB_ID.test('usage.123'));
  for (const bad of [{ ...usageRequest(40000, 'a'.repeat(32), 1), port: 80 }, { ...usageRequest(40000, 'a'.repeat(32), 1), port: '40000' }, { ...usageRequest(40000, 'zz', 1) },
    { ...usageRequest(40000, 'a'.repeat(32), 1), jobId: 'probe.1' }]) assert.notEqual(requestProblem(bad, bad.jobId === 'probe.1' ? 'probe.1' : 'usage.1'), null);
  const cfg = { claude: 'C:\\claude.exe', root: 'C:\\W', home: 'C:\\W\\home', git: 'g', bash: 'b', node: 'n', path: ['C:\\bin'] };
  const argv = usageArgv(cfg);
  assert.ok(argv.includes('--max-turns') && argv.includes('--strict-mcp-config') && argv.includes('plan') && !argv.includes('--dangerously-skip-permissions'));
  // hostile child: 5 MiB of noise, non-JSON, a forged line, and one event; only event lines, capped, reach the wire
  const script = "const big='x'.repeat(1024);for(let i=0;i<5000;i++)process.stdout.write(big+'\\n');"
    + "process.stdout.write('{\"type\":\"rate_limit_event\",\"rate_limit_info\":{\"unifiedWindows\":{\"five_hour\":{\"utilization\":0.3},\"seven_day\":{\"utilization\":0.4}}}}\\n');";
  const got = await captureUsage([process.execPath, '-e', script], { cwd: os.tmpdir(), env: process.env, timeoutMs: 20_000 });
  assert.ok(got.lines.every((l) => l.includes('rate_limit_event')));
  assert.ok(got.lines.join('\n').length <= 64 * 1024);
  const noisy = await captureUsage([process.execPath, '-e', "for(let i=0;i<3000;i++)console.log(JSON.stringify({type:'rate_limit_event',pad:'y'.repeat(100)}))"],
    { cwd: os.tmpdir(), env: process.env, timeoutMs: 20_000 });
  assert.ok(noisy.lines.join('\n').length <= 64 * 1024, 'wire cap');
  // runRequest: sends what was captured, writes nothing for the owner to read, and fails when nothing was captured
  const sent = [];
  const req = usageRequest(40000, 'a'.repeat(32), Date.now());
  const ok = await runRequest(req, cfg, { capture: async () => ({ code: 0, lines: [REAL] }), send: async (p, n, l) => { sent.push([p, n, l]); return true; }, from: {} });
  assert.equal(ok.status, 'passed');
  assert.deepEqual(sent[0], [40000, 'a'.repeat(32), [REAL]]);
  const none = await runRequest(req, cfg, { capture: async () => ({ code: 0, lines: [] }), send: async () => assert.fail('nothing to send'), from: {} });
  assert.equal(none.status, 'failed');
  assert.equal(await sendUsage(1, 'n', ['x'], { timeoutMs: 500 }), false); // unreachable socket: false, no throw
});
