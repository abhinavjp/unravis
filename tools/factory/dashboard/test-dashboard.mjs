// Offline tests for the Unravis Factory status page (tools/factory/dashboard). Fixtures only: no gh, no git, no PowerShell, no network.
// Five scenarios (healthy, stale source, source unavailable, interrupted release, gate in progress), the server's request checks, and
// a real interruption: a stub release process is killed while the collector and the HTTP server run, the panel goes STALE and then recovers.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';
import { createCollector, parseGateLog } from './collect.mjs';
import { createDashboard } from './server.mjs';

const NOW = Date.parse('2026-12-18T18:00:00Z');
const MIN = 60_000;
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dash-test-'));
let counter = 0;
const write = (file, value) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, typeof value === 'string' ? value : JSON.stringify(value)); };
const iso = (t) => new Date(t).toISOString();
const touch = (file, t) => fs.utimesSync(file, new Date(t), new Date(t));

function fixture(over = {}) {
  const root = path.join(tmp, `case${++counter}`);
  const factoryDir = path.join(root, 'factory'); const releaseData = path.join(root, 'release'); const roundsDir = path.join(root, 'rounds');
  fs.mkdirSync(releaseData, { recursive: true }); fs.mkdirSync(roundsDir, { recursive: true });
  write(path.join(factoryDir, 'status.json'), { generatedAt: iso(NOW - 4 * MIN), items: { total: 10, byStage: { implement: 3, review: 1, done: 6 }, blocked: [], stale: [{ item: 'old-one', stage: 'implement', days: 9 }] } });
  write(path.join(factoryDir, 'conductor.json'), { passTime: iso(NOW - 3 * MIN), seconds: 30, peakMemoryBytes: 100 * 1048576, overBudget: false, health: [] });
  write(path.join(factoryDir, 'liveness.json'), { schema: 1, passAt: iso(NOW - 3 * MIN), state: 'success', status: 'written', paused: false });
  write(path.join(factoryDir, 'escalation.json'), { generatedAt: iso(NOW - 5 * MIN), open: [], unknown: [], deadRecords: 0 });
  write(path.join(factoryDir, 'watchdog.json'), { schema: 1, history: [{ id: 'hub', class: 'hub-unreachable', firstSeen: NOW - 9e6, closedAt: NOW - 8e6, escalations: 2, attempts: 0 }] });
  write(path.join(factoryDir, 'resource', 'state.json'), { ts: iso(NOW - 2 * MIN), level: 'ok', recommendedParallel: 6, cpuPct: 20, commitPct: 30 });
  write(path.join(roundsDir, 'r1.json'), { title: 'Waiting round', decisions: [{}, {}] });
  write(path.join(roundsDir, 'r2.json'), { title: 'Answered round', decisions: [] });
  write(path.join(roundsDir, 'r2.answers.json'), {});
  const procs = over.procs ?? [
    { pid: 111, name: 'node.exe', started: iso(NOW - 50 * MIN), cmd: 'node D:\\x\\tools\\factory\\sweep\\sweep.mjs --token ghp_abcdefghijklmnopqrstuvwxyz0123456789', rss: 80 * 1048576, cpuSeconds: 12 },
    { pid: 112, name: 'unravis-ci.exe', started: iso(NOW - 600 * MIN), cmd: 'unravis-ci serve', rss: 40 * 1048576, cpuSeconds: 300 },
  ];
  const ctx = {
    now: () => NOW, factoryDir, releaseData, roundsDir, repo: 'o/r', gateLog: null, diskPath: 'D:\\',
    lockHeld: () => false, pidAlive: () => false,
    mem: () => ({ total: 64 * 2 ** 30, free: 30 * 2 ** 30 }), statfs: () => ({ free: 150 * 2 ** 30, total: 500 * 2 ** 30 }),
    git: async (args) => {
      const key = args.join(' ');
      if (key.startsWith('worktree list')) return 'worktree D:/main\nHEAD aaaaaaa1\nbranch refs/heads/master\n\nworktree D:/wt/a\nHEAD bbbbbbb2\nbranch refs/heads/claude/bl1210-dashboard\n\nworktree D:/wt/runtime\nHEAD ccccccc3\ndetached\n';
      if (key.startsWith('for-each-ref')) return `claude/bl1210-dashboard|${Math.floor((NOW - 20 * MIN) / 1000)}\nmaster|${Math.floor((NOW - 9e8) / 1000)}\n`;
      if (key.startsWith('show origin/develop:docs/factory/reservations.json')) return JSON.stringify({ schema: 1, reservations: [{ package: 'ext-a', executor: 'external', items: ['BL-1'], expiresAt: '2027-01-01' }] });
      throw new Error('unexpected git ' + key);
    },
    gh: async () => JSON.stringify([{ number: 7, title: 'A change', headRefName: 'b', baseRefName: 'master', isDraft: false, updatedAt: iso(NOW - MIN),
      statusCheckRollup: [{ name: 'build', status: 'COMPLETED', conclusion: 'SUCCESS' }, { name: 'linux-gates', status: 'COMPLETED', conclusion: 'FAILURE' }] }]),
    listProcesses: async () => procs,
    listTasks: async () => [{ name: 'Unravis-FactoryWatchdog', state: 'Ready', lastRun: iso(NOW - 6 * MIN), lastResult: 0, nextRun: iso(NOW + 4 * MIN) }],
    ...over.ctx,
  };
  return { ctx, root, factoryDir, releaseData, roundsDir };
}
const run = (ctx) => createCollector(ctx)();
const panel = (snap, id) => snap.panels.find((p) => p.id === id);

// 1. Healthy.
{
  const f = fixture();
  write(path.join(f.releaseData, 'state.json'), { version: '0.1.0-rc.99', stage: 'Sign', status: 'running', updated: iso(NOW - 2 * MIN) });
  f.ctx.lockHeld = (file) => file.endsWith('run.lock');
  const snap = await run(f.ctx);
  for (const p of snap.panels) assert.equal(p.status, 'OK', `${p.id} should be OK: ${p.reason}`);
  assert.equal(panel(snap, 'release').data.verdict, 'running');
  assert.equal(panel(snap, 'release').data.lockHeld, true);
  assert.equal(panel(snap, 'claims').data.worktrees[0].backlog, 'BL-1210', 'backlog id read from the branch name');
  assert.equal(panel(snap, 'claims').data.worktrees.length, 1, 'main checkout and detached trees are not claims');
  assert.equal(panel(snap, 'decisions').data.open.length, 1, 'only the round without .answers.json is pending');
  assert.equal(panel(snap, 'prs').data.rows[0].required.find((c) => c.name === 'linux-gates').state, 'fail');
  assert.equal(panel(snap, 'prs').data.rows[0].required.find((c) => c.name === 'powershell-syntax').state, 'not reported');
  assert.equal(panel(snap, 'gate').data.verdict, 'idle');
  assert.equal(snap.overall.notOk, 0);
  assert.ok(snap.failures.some((x) => x.panel === 'prs'), 'a failing required check is listed as a failure');
  for (const p of snap.panels) { assert.ok(p.source && p.asOf && p.limitMs !== undefined, `${p.id} shows its source, as-of time and limit`); }
  const text = JSON.stringify(snap);
  assert.ok(!text.includes('ghp_abc') && !text.includes('--token'), 'no command line or token reaches the page data');
}

// 2. Stale source: status.json written 3 h ago is STALE, never OK, and the failure list says so.
{
  const f = fixture();
  write(path.join(f.factoryDir, 'status.json'), { generatedAt: iso(NOW - 180 * MIN), items: { total: 1, byStage: { done: 1 }, blocked: [], stale: [] } });
  const snap = await run(f.ctx);
  const p = panel(snap, 'pipeline');
  assert.equal(p.status, 'STALE'); assert.equal(p.level, 'bad'); assert.match(p.reason, /180 min old; limit is 30 min/);
  assert.ok(snap.failures.some((x) => x.panel === 'pipeline' && x.severity === 'stale'));
  assert.equal(snap.overall.healthy, false);
  assert.equal(panel(snap, 'conductor').status, 'OK', 'other panels are judged on their own time');
}

// 3. Source unavailable: a missing file, a corrupt file and gh failing with no earlier good read. No data is invented.
{
  const f = fixture();
  fs.rmSync(path.join(f.factoryDir, 'escalation.json'));
  write(path.join(f.factoryDir, 'conductor.json'), '{not json');
  f.ctx.gh = async () => { throw new Error('gh: not logged in'); };
  const snap = await run(f.ctx);
  for (const id of ['watchdog', 'conductor', 'prs']) { assert.equal(panel(snap, id).status, 'UNAVAILABLE', id); assert.equal(panel(snap, id).data, null); assert.equal(panel(snap, id).asOf, null); }
  assert.match(panel(snap, 'prs').reason, /gh unavailable/);
  assert.match(panel(snap, 'conductor').reason, /not valid JSON/);
  assert.equal(snap.failures.filter((x) => x.severity === 'unavailable').length, 3);
  // Process list down: the gate panel must not claim "no gate running".
  const g = fixture({ ctx: { listProcesses: async () => { throw new Error('powershell timed out'); } } });
  const snap2 = await run(g.ctx);
  assert.equal(panel(snap2, 'processes').status, 'UNAVAILABLE');
  assert.equal(panel(snap2, 'gate').status, 'UNAVAILABLE'); assert.match(panel(snap2, 'gate').reason, /cannot tell whether a gate is running/);
}

// 4. Interrupted release: state says running, nothing holds the locks, no sign of life for 40 min.
{
  const f = fixture();
  const file = path.join(f.releaseData, 'state.json');
  write(file, { version: '0.1.0-rc.99', stage: 'Wait', status: 'running', updated: iso(NOW - 40 * MIN) });
  touch(file, NOW - 40 * MIN);
  const snap = await run(f.ctx);
  const p = panel(snap, 'release');
  assert.equal(p.data.verdict, 'INTERRUPTED'); assert.equal(p.status, 'STALE'); assert.equal(p.level, 'bad');
  assert.equal(p.data.lockHeld, false);
  assert.ok(snap.failures.some((x) => x.panel === 'release' && x.severity === 'stale'));
  // A release that stopped by itself is a bad record, and a done one is idle; neither ages into STALE.
  write(file, { version: '0.1.0-rc.99', stage: 'Sign', status: 'stopped', reason: 'signing failed', updated: iso(NOW - 3 * 24 * 60 * MIN) });
  const s2 = await run(f.ctx);
  assert.equal(panel(s2, 'release').status, 'OK'); assert.match(panel(s2, 'release').data.verdict, /^stopped/); assert.equal(panel(s2, 'release').level, 'bad');
  write(file, { version: '0.1.0-rc.99', stage: 'Verify', status: 'done', updated: iso(NOW - 3 * 24 * 60 * MIN) });
  assert.equal(panel(await run(f.ctx), 'release').data.verdict, 'done');
  // No state.json at all is idle, stated as such.
  fs.rmSync(file);
  assert.equal(panel(await run(f.ctx), 'release').data.verdict, 'idle');
}

// 5. Gate in progress: progress and ETA come from the log and the process start time; an old log turns it STALE.
{
  const outDir = path.join(tmp, 'gate-out'); fs.mkdirSync(outDir, { recursive: true });
  const log = path.join(tmp, 'gate-out.log');
  write(log, ['Capture plan: 600 baseline + 400 additional comparisons', 'Captured 100 of 1000 in this phase', 'Retried 1 time(s): s1 -> ok', 'Captured 400 of 1000 in this phase', 'Crawling {"token":"abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGH"}'].join('\n'));
  touch(log, NOW - 2 * MIN);
  const gateProc = { pid: 900, name: 'node.exe', started: iso(NOW - 22 * MIN), cmd: `node tools/prototypes/fidelity-gate.mjs --gate blackbox-status --built http://127.0.0.1:1 --out ${outDir}`, rss: 500 * 1048576, cpuSeconds: 900 };
  const f = fixture({ procs: [gateProc] });
  const snap = await run(f.ctx);
  const g = panel(snap, 'gate');
  assert.equal(g.status, 'OK'); assert.equal(g.data.running, true); assert.equal(g.data.captured, 400); assert.equal(g.data.total, 1000);
  assert.deepEqual(g.data.plan, { baseline: 600, additional: 400 }); assert.equal(g.data.retries, 1);
  assert.equal(g.data.ratePerMinute, 20); assert.equal(g.data.etaMinutes, 30);   // 400 captured in the 20 min up to the last log write
  assert.ok(!g.data.lastLogLine.includes('abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGH'), 'a long token-like string in the log is hidden');
  assert.equal(panel(snap, 'processes').data.rows.find((r) => r.pid === 900).role, 'gate: fidelity');
  // A log that has not moved for 15 min while the process lives is STALE, not progress.
  touch(log, NOW - 15 * MIN);
  const stalled = panel(await run(f.ctx), 'gate');
  assert.equal(stalled.status, 'STALE'); assert.match(stalled.reason, /limit is 10 min/);
  // Process gone, log without a final report: interrupted. With a report: finished.
  const f2 = fixture({ procs: [] }); f2.ctx.gateLog = log;
  assert.equal(panel(await run(f2.ctx), 'gate').data.verdict, 'INTERRUPTED');
  write(log, 'Captured 1000 of 1000 in this phase\n1000 states | PASS 1000 | FAIL 0\nReport: x');
  touch(log, NOW - 2 * MIN);
  assert.equal(panel(await run(f2.ctx), 'gate').data.verdict, 'finished');
  // Process alive but no log anywhere: UNAVAILABLE with the reason.
  const lonely = fixture({ procs: [{ ...gateProc, cmd: 'node fidelity-gate.mjs --gate x --out ' + path.join(tmp, 'nowhere', 'run') }] });
  assert.equal(panel(await run(lonely.ctx), 'gate').status, 'UNAVAILABLE');
  assert.deepEqual(parseGateLog(path.join(tmp, 'no-such.log')).progress.captured, null);
}

// 6. gh cache and interruption: within 60 s gh is not called again; when it fails later the panel shows the old read as STALE, then recovers.
{
  let clock = NOW; let calls = 0; let broken = false;
  const f = fixture();
  f.ctx.now = () => clock;
  const base = f.ctx.gh;
  f.ctx.gh = async (a) => { calls += 1; if (broken) throw new Error('network is unreachable'); return base(a); };
  const collect = createCollector(f.ctx);
  assert.equal(panel(await collect(), 'prs').status, 'OK'); assert.equal(calls, 1);
  clock += 30_000; await collect(); assert.equal(calls, 1, 'cached for 60 s');
  broken = true; clock += 61_000;
  let p = panel(await collect(), 'prs');
  assert.equal(p.status, 'STALE'); assert.match(p.reason, /refresh failed: gh unavailable/); assert.equal(p.asOf, NOW, 'shows when the data was good');
  broken = false; clock += 61_000;
  p = panel(await collect(), 'prs');
  assert.equal(p.status, 'OK'); assert.equal(p.asOf, clock);
}

// 7. Server: loopback only, Host and Origin checked, read-only.
{
  const f = fixture();
  write(path.join(f.releaseData, 'state.json'), { version: '0.1.0-rc.99', stage: 'Verify', status: 'done', updated: iso(NOW - MIN) });
  const dash = createDashboard({ ctx: f.ctx });
  const address = await dash.listen(0);
  assert.equal(address.address, '127.0.0.1');
  const get = (pathname, { method = 'GET', headers = {} } = {}) => new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: address.port, path: pathname, method, headers: { Host: `127.0.0.1:${address.port}`, ...headers } }, (res) => {
      let body = ''; res.on('data', (c) => { body += c; }); res.on('end', () => resolve({ status: res.statusCode, body, headers: res.headers }));
    });
    req.on('error', reject); req.end();
  });
  const page = await get('/'); assert.equal(page.status, 200); assert.match(page.body, /Unravis Factory status/);
  assert.ok(!/innerHTML/.test(page.body), 'the page never writes data as HTML');
  const api = await get('/api/snapshot'); assert.equal(api.status, 200); assert.equal(JSON.parse(api.body).panels.length, 11);
  assert.equal((await get('/api/snapshot', { headers: { Host: 'evil.example:80' } })).status, 403);
  assert.equal((await get('/api/snapshot', { headers: { Origin: 'http://evil.example' } })).status, 403);
  assert.equal((await get('/api/snapshot', { headers: { 'Sec-Fetch-Site': 'cross-site' } })).status, 403);
  assert.equal((await get('/api/snapshot', { method: 'POST' })).status, 405);
  assert.equal((await get('/nope')).status, 404);
  await dash.close();
}

// 8. A real interruption. A stub release process writes its heartbeat; the collector and the HTTP server read it; the stub is killed
//    mid-run: the panel turns INTERRUPTED and STALE after the (shortened) heartbeat limit; a new stub makes it recover.
{
  const f = fixture();
  const ctx = { ...f.ctx, now: Date.now, heartbeatStaleMs: 1500, pidAlive: (pid) => { try { process.kill(pid, 0); return true; } catch { return false; } } };
  const stubFile = path.join(tmp, 'stub-release.mjs');
  write(stubFile, `import fs from 'node:fs'; import path from 'node:path';
const dir = process.argv[2];
const beat = () => { const now = new Date().toISOString();
  fs.writeFileSync(path.join(dir, 'state.json'), JSON.stringify({ version: '0.1.0-rc.99', stage: 'Wait', status: 'running', updated: now }));
  fs.writeFileSync(path.join(dir, 'lock-info.json'), JSON.stringify({ pid: process.pid, started: now })); };
beat(); setInterval(beat, 250);`);
  const start = () => new Promise((resolve) => { const child = spawn(process.execPath, [stubFile, f.releaseData], { windowsHide: true, stdio: 'ignore' }); setTimeout(() => resolve(child), 700); });
  const exited = (child) => new Promise((resolve) => { if (child.exitCode !== null) resolve(); else child.once('exit', resolve); });
  const dash = createDashboard({ ctx });
  const address = await dash.listen(0);
  const viaHttp = () => new Promise((resolve, reject) => {
    // The server caches for 4 s; take the collector straight from a fresh dashboard call by asking the collector, then confirm the page route works.
    http.get({ host: '127.0.0.1', port: address.port, path: '/api/snapshot', headers: { Host: `127.0.0.1:${address.port}` } }, (res) => { let b = ''; res.on('data', (c) => { b += c; }); res.on('end', () => resolve(JSON.parse(b))); }).on('error', reject);
  });
  let child = await start();
  const collect = createCollector(ctx);
  let p = panel(await collect(), 'release');
  assert.equal(p.status, 'OK'); assert.equal(p.data.verdict, 'running'); assert.equal(p.data.lockHolder.alive, true);
  assert.equal(panel(await viaHttp(), 'release').status, 'OK');
  child.kill(); await exited(child);
  await new Promise((r) => setTimeout(r, 2300));
  p = panel(await collect(), 'release');
  assert.equal(p.status, 'STALE', 'a dead heartbeat turns the panel STALE'); assert.equal(p.data.verdict, 'INTERRUPTED'); assert.equal(p.data.lockHolder.alive, false);
  await new Promise((r) => setTimeout(r, 4200));   // the server's own 4 s snapshot cache
  assert.equal(panel(await viaHttp(), 'release').status, 'STALE', 'and so does the page the browser reads');
  child = await start();
  p = panel(await collect(), 'release');
  assert.equal(p.status, 'OK', 'a restarted release recovers the panel'); assert.equal(p.data.verdict, 'running');
  await new Promise((r) => setTimeout(r, 4200));
  assert.equal(panel(await viaHttp(), 'release').status, 'OK');
  child.kill(); await exited(child);
  await dash.close();
}

fs.rmSync(tmp, { recursive: true, force: true });
console.log('test-dashboard: ok');
