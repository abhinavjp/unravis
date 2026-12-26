// BL-1235 increment 1: operational truth and Home Stretch lifecycle. Deterministic, fixtures only (no gh, no PowerShell, no real
// process is started). Covers: the 20 Dec live finding (state.json said rc.96 done while rc.97 ran), missing and corrupt release data,
// reading labels (live, stale, last-known, missing), Home Stretch states, start with readiness verification, failed dependency
// (spawn error, never answers, port taken), concurrent clicks, consent, the cross-process lock, the sign-in link rule and the
// server's action guards (token, Origin, Content-Type).
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { auditTail, createCollector, reconcileRelease } from './collect.mjs';
import { createActions } from './actions.mjs';
import { hsState, sessionLink } from './homestretch.mjs';
import { createDashboard } from './server.mjs';

const NOW = Date.parse('2026-12-20T10:40:00Z');
const MIN = 60_000;
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'truth-test-'));
let n = 0;
const write = (file, value) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, typeof value === 'string' ? value : JSON.stringify(value)); };
const iso = (t) => new Date(t).toISOString();
const jsonl = (rows) => rows.map((r) => (typeof r === 'string' ? r : JSON.stringify(r))).join('\n') + '\n';
const EXE = 'MZ\0\npath\tapi-audit-explorer/cmd/unravis-releases\nbuild\tvcs.revision=8c67a8c33deb4a79a80bf08b2f190b410b1e881a\nbuild\tvcs.time=2026-12-02T09:57:02Z\nbuild\tvcs.modified=false\n';

// The real 20 Dec shape: rc.96 finished yesterday; rc.97 holds the lock and has pinned 95b8b316.
function releaseDir({ lockInfo = true, audit = 'running', state = true } = {}) {
  const dir = path.join(tmp, `rel${++n}`);
  fs.mkdirSync(path.join(dir, 'logs'), { recursive: true });
  if (state) write(path.join(dir, 'state.json'), { version: '0.1.0-rc.96', stage: 'Verify', status: 'done', reason: '', updated: iso(NOW - 23 * 60 * MIN) });
  if (lockInfo) write(path.join(dir, 'lock-info.json'), { id: 'b438', started: iso(NOW - 15 * MIN), pid: 54608, stage: 'Pinned', version: '0.1.0-rc.97' });
  const old = [{ ts: iso(NOW - 24 * 60 * MIN), event: 'lock-acquired', id: 'a1' }, { ts: iso(NOW - 24 * 60 * MIN + 1000), event: 'pinned', id: 'a1', commit: '1ab8d7f8693c0a238658bdc1688d4297a715bb50' },
    { ts: iso(NOW - 23 * 60 * MIN), event: 'done', version: '0.1.0-rc.96' }, { ts: iso(NOW - 23 * 60 * MIN + 1000), event: 'lock-released', id: 'a1' }];
  const now = [{ ts: iso(NOW - 15 * MIN), event: 'lock-acquired', id: 'b438' }, '{not json', { ts: iso(NOW - 14 * MIN), event: 'pinned', id: 'b438', commit: '95b8b31640d3b5225cf4c1b9aadce416bb95524f', why: 'master head has green CI' },
    { ts: iso(NOW - 14 * MIN), event: 'run-start', version: '0.1.0-rc.97', from: 'Preflight' }];
  if (audit === 'running') write(path.join(dir, 'audit.jsonl'), jsonl([...old, ...now]));
  if (audit === 'finished') write(path.join(dir, 'audit.jsonl'), jsonl(old));
  if (audit === 'corrupt') write(path.join(dir, 'audit.jsonl'), 'garbage\n{"no":"event"}\n');
  write(path.join(dir, 'logs', 'run-x.log'), 'Release checks: building the demo exe...');
  fs.utimesSync(path.join(dir, 'logs', 'run-x.log'), new Date(NOW - MIN), new Date(NOW - MIN));
  return dir;
}

function collectorCtx(over = {}) {
  const root = path.join(tmp, `c${++n}`);
  const ctx = {
    now: () => NOW, factoryDir: path.join(root, 'factory'), roundsDir: path.join(root, 'rounds'), ciStore: path.join(root, 'ci'), rcslotDir: path.join(root, 'rcslot'),
    runtimeDir: path.join(root, 'rt'), closedFile: path.join(root, 'closed.json'), repo: 'o/r', diskPath: 'D:\\', hsDir: path.join(root, 'hs'),
    lockHeld: () => false, pidAlive: (pid) => pid === 54608, mem: () => ({ total: 1, free: 1 }), statfs: () => ({ free: 1, total: 1 }),
    listProcesses: async () => [], listeningPorts: async () => [], httpProbe: async () => ({ error: 'connection refused' }),
    git: async () => { throw new Error('no git in this test'); }, developFetchedAt: async () => null, runtimeShas: async () => null,
    listTasks: async () => [{ name: 'Unravis rc slot', state: 'Disabled', lastRun: null, lastResult: 0, nextRun: null }],
    gh: async (args) => {
      const key = args.slice(0, 2).join(' ');
      if (key === 'release list') return JSON.stringify([{ tagName: 'v0.1.0-rc.96', publishedAt: iso(NOW - 23 * 60 * MIN), isPrerelease: true, isDraft: false }]);
      if (key === 'api repos/o/r/compare/v0.1.0-rc.96...develop') return '102\n';
      if (key === 'run list') return JSON.stringify([{ conclusion: 'success', status: 'completed', headSha: '8c9c3cda9cc7', createdAt: iso(NOW - 60 * MIN) }]);
      throw new Error('unexpected gh ' + args.join(' '));
    },
    ...over,
  };
  return ctx;
}
const panel = (snap, id) => snap.panels.find((p) => p.id === id);

test('a run that state.json does not show yet is the current execution, with its frozen candidate', async () => {
  const snap = await createCollector(collectorCtx({ releaseData: releaseDir() }))();
  const rel = panel(snap, 'release');
  assert.equal(rel.data.verdict, 'running');
  assert.equal(rel.data.execution.version, '0.1.0-rc.97'); assert.equal(rel.data.execution.stage, 'run-start from Preflight', 'the newest audit event, not the stage the lock was taken at');
  assert.equal(rel.data.execution.candidate, '95b8b31640d3', 'the audit pinned commit of this run, not the last run\'s');
  assert.equal(rel.data.recordLags, true); assert.equal(rel.data.record.version, '0.1.0-rc.96');
  assert.match(rel.summary, /^0\.1\.0-rc\.97: running, at run-start from Preflight, candidate 95b8b3164, .*state\.json still shows the last finished run, 0\.1\.0-rc\.96 done/u);
  assert.equal(rel.data.audit.unparsable, 1, 'a bad audit line is counted, not guessed');
  const T = snap.releaseTruth;
  assert.equal(T.latestPublished.tag, 'v0.1.0-rc.96'); assert.equal(T.latestPublished.reading, 'live');
  assert.equal(T.currentExecution.state, 'running'); assert.equal(T.frozenCandidate.commit, '95b8b31640d3');
  assert.equal(T.nextScheduled.at, null); assert.match(T.nextScheduled.text, /automatic release is OFF/u);
  // The switch and slot gates block the next scheduled release only; readiness names the run, not "ready to cut".
  assert.deepEqual(T.mandatory.map((g) => [g.id, g.blocks]), [['auto', 'next scheduled release'], ['slot', 'next scheduled release']]);
  assert.equal(panel(snap, 'rc').data.slotCheck.state, 'unknown', 'no slot status.json in this fixture: unknown, never pass');
  const rc = panel(snap, 'rc');
  assert.match(rc.data.readiness, /^0\.1\.0-rc\.97 is being released now \(run-start from Preflight, candidate 95b8b3164\)$/u);
  assert.equal(rc.data.cadence, null); assert.equal(rc.health, 'healthy');
  assert.ok(!snap.failures.some((f) => f.panel === 'rc'), 'a release in progress is not listed as a release problem');
});

test('the current stage: state.json when it runs this version, else the newest audit event, lock-info last', async () => {
  const dir = releaseDir();
  fs.appendFileSync(path.join(dir, 'audit.jsonl'), jsonl([{ ts: iso(NOW - 2 * MIN), event: 'tagged', version: '0.1.0-rc.97' }]));
  assert.equal(panel(await createCollector(collectorCtx({ releaseData: dir }))(), 'release').data.execution.stage, 'tagged');
  write(path.join(dir, 'state.json'), { version: '0.1.0-rc.97', stage: 'Tag', status: 'running', updated: iso(NOW - MIN) });
  const p = panel(await createCollector(collectorCtx({ releaseData: dir }))(), 'release');
  assert.equal(p.data.execution.stage, 'Tag'); assert.equal(p.data.recordLags, false);
  const only = releaseDir({ audit: 'none' });
  assert.equal(panel(await createCollector(collectorCtx({ releaseData: only }))(), 'release').data.execution.stage, 'Pinned', 'lock-info only when nothing newer says');
});

test('the cached rc reading is not changed by the reconciliation', async () => {
  const ctx = collectorCtx({ releaseData: releaseDir() });
  const collect = createCollector(ctx);
  await collect();
  fs.rmSync(path.join(ctx.releaseData, 'lock-info.json'));
  fs.writeFileSync(path.join(ctx.releaseData, 'audit.jsonl'), jsonl([{ ts: iso(NOW - MIN), event: 'lock-released' }]));
  const snap = await collect();
  assert.equal(panel(snap, 'release').data.verdict, 'done');
  assert.match(panel(snap, 'rc').data.readiness, /^ready to cut/u, 'once the run ends, the rc reading is its own again');
});

test('missing or corrupt release data is never shown as a finished release', async () => {
  const none = panel(await createCollector(collectorCtx({ releaseData: releaseDir({ lockInfo: false, audit: 'none', state: false }) }))(), 'release');
  assert.equal(none.data.verdict, 'idle'); assert.equal(none.data.execution, null);
  const corrupt = panel(await createCollector(collectorCtx({ releaseData: releaseDir({ lockInfo: false, audit: 'corrupt' }) }))(), 'release');
  assert.equal(corrupt.data.verdict, 'done'); assert.equal(corrupt.data.audit.unparsable, 2); assert.equal(corrupt.data.execution, null);
  // The lock holder is gone, nothing holds the lock, the audit run never released: interrupted, not "done".
  const dead = await createCollector(collectorCtx({ releaseData: releaseDir(), pidAlive: () => false }))();
  assert.equal(panel(dead, 'release').data.verdict, 'INTERRUPTED'); assert.equal(dead.releaseTruth.currentExecution.state, 'interrupted');
  assert.ok(dead.failures.some((f) => f.panel === 'release'));
  assert.equal(auditTail(path.join(tmp, 'no-such-file.jsonl')), null);
});

test('readings say live, stale, last-known or missing', async () => {
  let ghUp = true;
  const ctx = collectorCtx({ releaseData: releaseDir() });
  const gh = ctx.gh; ctx.gh = async (a) => { if (!ghUp) throw new Error('gh: network down'); return gh(a); };
  let t = NOW; ctx.now = () => t;
  const collect = createCollector(ctx);
  assert.equal(panel(await collect(), 'rc').reading, 'live');
  ghUp = false; t += 2 * MIN;   // past the 60 s cache: the refresh fails, the older good read is shown
  const s2 = await collect();
  assert.equal(panel(s2, 'rc').reading, 'last-known'); assert.equal(s2.releaseTruth.latestPublished.reading, 'last-known');
  const fresh = await createCollector({ ...ctx, gh: async () => { throw new Error('gh: network down'); } })();
  assert.equal(panel(fresh, 'rc').reading, 'missing'); assert.equal(fresh.releaseTruth.latestPublished.tag, null);
  assert.equal(fresh.releaseTruth.latestPublished.reading, 'missing');
  assert.equal(panel(fresh, 'usage').reading, 'missing', 'a source that cannot be read at all is missing');
  assert.deepEqual(reconcileRelease({}).currentExecution.state, 'unknown', 'no release reading: unknown, never "none"');
});

test('a reused holder pid is not a running release', async () => {
  // rc.97 crashed: lock-info.json stayed, nothing holds the lock, and Windows gave pid 54608 to a pwsh started later.
  const procs = [{ pid: 54608, name: 'pwsh.exe', started: iso(NOW - 3 * MIN), cmd: 'pwsh' }];
  const p = panel(await createCollector(collectorCtx({ releaseData: releaseDir(), listProcesses: async () => procs }))(), 'release');
  assert.equal(p.data.verdict, 'INTERRUPTED', p.summary); assert.equal(p.data.lockHolder.reused, true);
  // The real holder (started before it took the lock) is still running.
  const same = [{ pid: 54608, name: 'pwsh.exe', started: iso(NOW - 16 * MIN), cmd: 'pwsh' }];
  assert.equal(panel(await createCollector(collectorCtx({ releaseData: releaseDir(), listProcesses: async () => same }))(), 'release').data.verdict, 'running');
});

// ---- Home Stretch -----------------------------------------------------------------------------------------------------------------
function hsWorld({ copies = [], installed = true, portTaken = false } = {}) {
  const root = path.join(tmp, `hs${++n}`);
  const hsDir = path.join(root, 'hs');
  fs.mkdirSync(hsDir, { recursive: true });
  if (installed) write(path.join(hsDir, 'homestretch.exe'), EXE);
  const t0 = Date.now() - MIN;   // a copy's start time is fixed, as the real process list reports it
  const world = { copies: copies.map((c) => ({ started: t0, ...c })), spawned: 0, killed: [], portTaken };
  const ctx = {
    now: Date.now, hsDir, factoryDir: path.join(root, 'factory'), pidAlive: (pid) => pid === process.pid || pid === 4242,
    listProcesses: async () => world.copies.map((c) => ({ pid: c.pid, name: 'homestretch.exe', started: c.started == null ? null : iso(c.started), path: c.path ?? path.join(hsDir, 'homestretch.exe') })),
    listeningPorts: async (pids) => world.copies.filter((c) => pids.includes(c.pid) && c.port).map((c) => ({ pid: c.pid, port: c.port, address: '127.0.0.1' })),
    httpProbe: async (port) => { const c = world.copies.find((x) => x.port === port); return c?.answers === false ? { error: 'no answer in 2500 ms' } : { status: 401, auth: true }; },
  };
  const fakeSpawn = (behaviour) => (exe, args, opts) => {
    world.spawned += 1; world.lastSpawn = { exe, args, cwd: opts.cwd };
    const child = new EventEmitter(); child.unref = () => {};
    setImmediate(() => {
      if (behaviour === 'error') return child.emit('error', Object.assign(new Error('spawn failed'), { code: 'ENOENT' }));
      child.emit('spawn');
      if (behaviour === 'ok') setTimeout(() => world.copies.push({ pid: 7000 + world.spawned, port: Number(args[1]), started: Date.now() }), 30);
      if (behaviour === 'silent') world.copies.push({ pid: 7000 + world.spawned, port: null, started: Date.now() });
    });
    return child;
  };
  const actions = (behaviour = 'ok', extra = {}) => createActions(ctx, { spawn: fakeSpawn(behaviour), sleep: (ms) => new Promise((r) => setTimeout(r, Math.min(ms, 20))), kill: (pid) => { world.killed.push(pid); world.copies = world.copies.filter((c) => c.pid !== pid); },
    isFree: async () => !world.portTaken, freePort: async () => (world.noPort ? null : 61999), readyWaitMs: 400, pollMs: 20, ...extra });
  const audit = () => { try { return fs.readFileSync(path.join(ctx.factoryDir, 'actions', 'audit.jsonl'), 'utf8').trim().split('\n').map(JSON.parse); } catch { return []; } };
  return { ctx, world, actions, audit };
}

test('Home Stretch state: installed build, endpoint, readiness and the actions that fit', async () => {
  const stopped = await hsState(hsWorld().ctx);
  assert.equal(stopped.state, 'stopped'); assert.equal(stopped.install.build.revision, '8c67a8c33'); assert.equal(stopped.install.build.time, '2026-12-02T09:57:02Z');
  assert.deepEqual(stopped.actions.filter((a) => a.enabled).map((a) => a.id), ['homestretch.start', 'homestretch.diagnose']);
  const ready = await hsState(hsWorld({ copies: [{ pid: 11, port: 63009 }] }).ctx);
  assert.equal(ready.state, 'ready'); assert.equal(ready.url, 'http://127.0.0.1:63009/'); assert.match(ready.why, /401 asks for its session link/u);
  assert.deepEqual(ready.actions.filter((a) => a.enabled).map((a) => a.id), ['homestretch.open', 'homestretch.diagnose']);
  assert.equal((await hsState(hsWorld({ copies: [{ pid: 11, port: 63009, answers: false }] }).ctx)).state, 'unhealthy', 'a port that does not answer is not ready');
  assert.equal((await hsState(hsWorld({ copies: [{ pid: 11, port: null }] }).ctx)).state, 'unhealthy');
  assert.equal((await hsState(hsWorld({ copies: [{ pid: 11, port: 1 }, { pid: 12, port: 2 }] }).ctx)).state, 'conflict');
  assert.equal((await hsState(hsWorld({ installed: false }).ctx)).state, 'not-installed');
});

test('start: needs consent, verifies readiness, is audited, and a second start is a no-op', async () => {
  const w = hsWorld();
  const act = w.actions('ok');
  const refused = await act('homestretch.start', {});
  assert.equal(refused.status, 409); assert.equal(refused.body.outcome, 'needs-consent'); assert.equal(w.world.spawned, 0);
  const r = await act('homestretch.start', { confirm: true, key: 'k1' });
  assert.equal(r.body.outcome, 'ready', r.body.detail); assert.match(r.body.detail, /verified ready, answers on port 50882/u);
  assert.deepEqual(w.world.lastSpawn.args, ['-port', '50882', '-print-link']); assert.equal(w.world.lastSpawn.cwd, w.ctx.hsDir);
  const again = await act('homestretch.start', { confirm: true });
  assert.equal(again.body.outcome, 'noop'); assert.equal(w.world.spawned, 1);
  assert.deepEqual(w.audit().map((a) => a.outcome), ['needs-consent', 'ready', 'noop']);
  assert.equal(w.audit()[1].key, 'k1');
  assert.ok(!fs.existsSync(path.join(w.ctx.factoryDir, 'actions', 'homestretch.lock')), 'the lock is released');
});

test('concurrent clicks start one process', async () => {
  const w = hsWorld();
  const act = w.actions('ok');
  const results = await Promise.all(Array.from({ length: 5 }, (_, i) => act('homestretch.start', { confirm: true, key: `c${i}` })));
  assert.equal(w.world.spawned, 1, 'five clicks, one start');
  assert.ok(results.every((r) => r.body.outcome === 'ready'));
  assert.equal(results.filter((r) => r.body.joined).length, 4);
  assert.deepEqual(w.audit().map((x) => x.outcome).sort(), ['joined', 'joined', 'joined', 'joined', 'ready'], 'every click is audited');
  // Another dashboard process holds the lock (live pid, recent): this one answers busy and starts nothing.
  const v = hsWorld();
  write(path.join(v.ctx.factoryDir, 'actions', 'homestretch.lock'), { pid: 4242, at: Date.now() });
  const busy = await v.actions('ok')('homestretch.start', { confirm: true });
  assert.equal(busy.status, 409); assert.equal(busy.body.outcome, 'busy'); assert.equal(v.world.spawned, 0);
  // A lock left by a dead process is taken over.
  write(path.join(v.ctx.factoryDir, 'actions', 'homestretch.lock'), { pid: 999999, at: Date.now() });
  assert.equal((await v.actions('ok')('homestretch.start', { confirm: true })).body.outcome, 'ready');
});

test('start and recover exclude each other; recover refuses a stopped app; a run without a version is not the last one', async () => {
  const w = hsWorld();
  const act = w.actions('ok');
  const [s, r] = await Promise.all([act('homestretch.start', { confirm: true }), act('homestretch.recover', { confirm: true })]);
  assert.equal(s.body.outcome, 'ready'); assert.equal(r.body.outcome, 'busy'); assert.equal(w.world.spawned, 1);
  const v = hsWorld();
  assert.equal((await v.actions('ok')('homestretch.recover', { confirm: true })).body.outcome, 'refused'); assert.equal(v.world.spawned, 0);
  const dir = releaseDir({ audit: 'none' });
  write(path.join(dir, 'lock-info.json'), { started: iso(NOW - 2 * MIN), pid: 54608, stage: 'Pinned', version: '' });
  const p = panel(await createCollector(collectorCtx({ releaseData: dir }))(), 'release');
  assert.equal(p.data.verdict, 'running'); assert.equal(p.data.execution.version, 'version not chosen yet');
  const dead = panel(await createCollector(collectorCtx({ releaseData: releaseDir(), pidAlive: () => false }))(), 'release');
  assert.equal(dead.data.execution.version, '0.1.0-rc.97', 'an interrupted run keeps its own version');
});

test('failed dependency: spawn error, never answers, port taken', async () => {
  const a = hsWorld();
  const e = await a.actions('error')('homestretch.start', { confirm: true });
  assert.equal(e.body.outcome, 'failed'); assert.match(e.body.detail, /did not start: ENOENT/u);
  const b = hsWorld();
  const t0 = Date.now();
  const s = await b.actions('silent')('homestretch.start', { confirm: true });
  assert.equal(s.body.outcome, 'failed'); assert.match(s.body.detail, /not ready after 0 s: .*listens on no loopback port/u);
  assert.ok(Date.now() - t0 < 3000, 'bounded wait, no retry loop'); assert.equal(b.world.spawned, 1);
  assert.equal(b.audit().at(-1).outcome, 'failed');
  // 50882 cannot be bound (the real 20 Dec case: a Windows excluded port range): a free port is used and verified.
  const c = hsWorld({ portTaken: true });
  const p = await c.actions('ok')('homestretch.start', { confirm: true });
  assert.equal(p.body.outcome, 'ready', p.body.detail); assert.deepEqual(c.world.lastSpawn.args, ['-port', '61999', '-print-link']);
  assert.match(p.body.detail, /port 50882 cannot be bound here/u);
  const d = hsWorld({ portTaken: true }); d.world.noPort = true;
  const q = await d.actions('ok')('homestretch.start', { confirm: true });
  assert.equal(q.body.outcome, 'failed'); assert.equal(d.world.spawned, 0);
});

test('recover stops only the installed exe\'s extra copies, then verifies', async () => {
  const w = hsWorld({ copies: [{ pid: 21, port: 50882 }, { pid: 22, port: null }, { pid: 23, port: null, path: 'C:\\Other\\homestretch.exe' }] });
  const r = await w.actions('ok')('homestretch.recover', { confirm: true });
  assert.deepEqual(w.world.killed, [22]); assert.equal(w.world.spawned, 0);
  assert.match(r.body.detail, /stopped pid 22; left 1 copy\(ies\) not started from/u);
  const dead = hsWorld({ copies: [{ pid: 31, port: 1234, answers: false }] });
  const r2 = await dead.actions('ok')('homestretch.recover', { confirm: true });
  assert.deepEqual(dead.world.killed, [31]); assert.equal(dead.world.spawned, 1); assert.equal(r2.body.outcome, 'ready', r2.body.detail);
});

test('recover never kills a pid that now belongs to another process, or one it cannot identify', async () => {
  // pid 22 exits while the state is read (the HTTP probe of the serving copy takes up to 2.5 s) and Windows hands its pid to a new
  // process of the same name: a later start time. Recover must not kill it.
  const w = hsWorld({ copies: [{ pid: 21, port: 50882 }, { pid: 22, port: null }] });
  const probe = w.ctx.httpProbe;
  w.ctx.httpProbe = async (port) => { const c = w.world.copies.find((x) => x.pid === 22); if (c) c.started = Date.now() + 5000; return probe(port); };
  const r = await w.actions('ok')('homestretch.recover', { confirm: true });
  assert.deepEqual(w.world.killed, [], r.body.detail); assert.match(r.body.detail, /left pid 22: not provably the copy that was read/u);
  // The same pid, now another program's exe.
  const v = hsWorld({ copies: [{ pid: 21, port: 50882 }, { pid: 22, port: null }] });
  const probe2 = v.ctx.httpProbe;
  v.ctx.httpProbe = async (port) => { const c = v.world.copies.find((x) => x.pid === 22); if (c) c.path = 'C:\\Other\\homestretch.exe'; return probe2(port); };
  await v.actions('ok')('homestretch.recover', { confirm: true });
  assert.deepEqual(v.world.killed, []);
  // No start time: identity cannot be proven, so nothing is killed and no second copy is started beside it.
  const u = hsWorld({ copies: [{ pid: 31, port: 1234, answers: false, started: null }] });
  const r3 = await u.actions('ok')('homestretch.recover', { confirm: true });
  assert.deepEqual(u.world.killed, []); assert.equal(u.world.spawned, 0); assert.equal(r3.body.outcome, 'failed', r3.body.detail);
});

test('open gives the sign-in link only when hs.log belongs to the serving copy', async () => {
  const started = Date.now() - 10 * MIN;
  const w = hsWorld({ copies: [{ pid: 41, port: 50882, started }] });
  const log = path.join(w.ctx.hsDir, 'hs.log');
  write(log, 'Homestretch. Link:\n  http://127.0.0.1:50882/?t=AbCdEf_-123#a=ab12\n');
  const r = await w.actions()('homestretch.open', {});
  assert.equal(r.body.open, 'http://127.0.0.1:50882/?t=AbCdEf_-123#a=ab12');
  assert.ok(!JSON.stringify(w.audit()).includes('?t='), 'the link is never audited');
  fs.utimesSync(log, new Date(started - 60_000), new Date(started - 60_000));
  assert.equal(sessionLink(w.ctx.hsDir, { port: 50882, started }).link, null, 'an older log is another run\'s link');
  write(log, 'http://127.0.0.1:61000/?t=x\n');
  assert.match(sessionLink(w.ctx.hsDir, { port: 50882, started }).why, /names port 61000/u);
  const r2 = await w.actions()('homestretch.open', {});
  assert.equal(r2.body.open, 'http://127.0.0.1:50882/', 'without a matching link it opens the bare port');
  assert.equal((await hsWorld().actions()('homestretch.open', {})).body.outcome, 'refused', 'not offered when not ready');
});

test('the server guards actions: token, Origin, Content-Type; reads are unchanged', async () => {
  const w = hsWorld();
  const calls = [];
  const dash = createDashboard({ sameAccount: async () => true, ctx: w.ctx, collector: async () => ({ panels: [] }), stamp: () => 'x', actions: async (id, o) => { calls.push([id, o.confirm]); return { status: 200, body: { outcome: 'done' } }; } });
  const { port } = await dash.listen(0);
  const origin = `http://127.0.0.1:${port}`;
  const req = (method, p, headers = {}, body = null) => new Promise((resolve) => {
    const r = http.request({ host: '127.0.0.1', port, path: p, method, headers: Object.fromEntries(Object.entries({ Host: `127.0.0.1:${port}`, ...headers }).filter(([, v]) => v !== undefined)) }, (res) => { let b = ''; res.on('data', (c) => { b += c; }); res.on('end', () => resolve({ status: res.statusCode, body: b })); });
    if (body) r.write(body); r.end();
  });
  try {
    const { token } = JSON.parse((await req('GET', '/api/session')).body);
    assert.match(token, /^[0-9a-f]{48}$/u);
    const good = { Origin: origin, 'Sec-Fetch-Site': 'same-origin', 'Content-Type': 'application/json', 'X-Factory-Token': token };
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, 'X-Factory-Token': 'x'.repeat(48) }, '{}')).status, 403);
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, 'X-Factory-Token': '\u00e9'.repeat(48) }, '{}')).status, 403, 'a non-ASCII token is refused, not an error');
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, Origin: 'http://evil.example' }, '{}')).status, 403);
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, Origin: undefined }, '{}')).status, 403, 'Origin is required');
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, 'Sec-Fetch-Site': 'cross-site' }, '{}')).status, 403);
    assert.equal((await req('POST', '/api/action/homestretch.start', { ...good, 'Content-Type': 'text/plain' }, '{}')).status, 415, 'a form post cannot reach it');
    assert.equal((await req('GET', '/api/session', { 'Sec-Fetch-Site': 'cross-site' })).status, 403, 'another site cannot read the token');
    assert.equal(calls.length, 0);
    const ok = await req('POST', '/api/action/homestretch.start', good, JSON.stringify({ confirm: true, key: 'abc' }));
    assert.equal(ok.status, 200); assert.deepEqual(calls, [['homestretch.start', true]]);
    assert.equal((await req('POST', '/api/snapshot', good, '{}')).status, 405);
  } finally { await dash.close(); }
});

test('a program that only calls itself homestretch.exe is listed, never ready, linked or opened', async () => {
  const other = { pid: 21, port: 50882, path: 'C:\\elsewhere\\homestretch.exe' };
  const alone = await hsState(hsWorld({ copies: [other] }).ctx);
  assert.deepEqual([alone.state, alone.ready, alone.url, alone.port], ['stopped', false, null, null]);
  assert.match(alone.why, /pid 21/u);
  assert.equal(alone.copies[0].installed, false);
  const both = await hsState(hsWorld({ copies: [other, { pid: 11, port: 63009 }] }).ctx);
  assert.deepEqual([both.state, both.port], ['ready', 63009]);
  const broken = await hsState(hsWorld({ copies: [other, { pid: 11, port: 63009, answers: false }] }).ctx);
  assert.deepEqual([broken.state, broken.url], ['unhealthy', null]);
  const hidden = hsWorld({ copies: [{ pid: 22, port: 50882 }] }).ctx;
  const unknown = await hsState({ ...hidden, listProcesses: async () => [{ pid: 22, name: 'homestretch.exe', started: null, path: null }] });
  assert.deepEqual([unknown.state, unknown.url], ['stopped', null]);
});
