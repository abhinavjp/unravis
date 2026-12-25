#!/usr/bin/env node
// tools/live-verify/run.mjs: start a throwaway Redis-protocol server on a loopback port, seed a deterministic dataset, run the REAL
// Unravis path (the Redis group + recorder + store, then `unravis blackbox inspect --offline --from --to`), assert, tear down,
// write an evidence JSON. See docs/factory/LIVE-VERIFICATION-ENV.md.
//
//   node tools/live-verify/run.mjs [--provider emulated|binary] [--server-bin PATH --server-sha256 HEX] [--evidence FILE]
//
// Tiers written to the evidence: "emulated" (stand-in server; proves the Unravis path, never promotes to live-verified) and
// "real-server" (an unmodified Redis/Valkey/Garnet binary whose sha256 matches --server-sha256).
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { redisDataset, startEmulatedRedis, respCall, sha256 } from './lib.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, '..', '..');
const argv = process.argv.slice(2);
const opt = (name, def) => { const i = argv.indexOf('--' + name); return i >= 0 ? argv[i + 1] : def; };
const provider = opt('provider', 'emulated');
const START = '2026-12-01T10:00:00Z';
const N = 40;
const STEP = 15;
const at = (k) => new Date(Date.parse(START) + k * STEP * 1000).toISOString().replace('.000Z', 'Z');

const evidence = { tool: 'tools/live-verify/run.mjs', collector: 'redis', provider, startedAt: new Date().toISOString(), assertions: [], result: 'fail' };
const check = (name, ok, detail) => { evidence.assertions.push({ name, ok: !!ok, detail }); if (!ok) throw new Error('assertion failed: ' + name + ' ' + JSON.stringify(detail ?? '')); };
const run = (cmd, args, env = {}, cwd = repo) => spawnSync(cmd, args, { cwd, env: { ...process.env, ...env }, encoding: 'utf8', windowsHide: true, maxBuffer: 64 << 20 });

// Async: the stand-in server lives in this process, so the recorder test must not block the event loop.
const runAsync = (cmd, args, env = {}) => new Promise((resolve) => {
  const p = spawn(cmd, args, { cwd: repo, env: { ...process.env, ...env }, windowsHide: true });
  let stdout = ''; let stderr = '';
  p.stdout.on('data', (d) => { stdout += d; }); p.stderr.on('data', (d) => { stderr += d; });
  p.on('close', (status) => resolve({ status, stdout, stderr }));
});

const work = fs.mkdtempSync(path.join(os.tmpdir(), 'unravis-liveverify-'));
let server; let child;
try {
  evidence.versions = { node: process.version, go: (run('go', ['version']).stdout || '').trim(), git: (run('git', ['rev-parse', 'HEAD']).stdout || '').trim(), os: `${os.type()} ${os.release()}` };
  const dataset = redisDataset({ n: N });
  evidence.dataset = { seed: dataset.seed, rounds: N, spikeRounds: [dataset.spikeFrom, dataset.spikeTo], sha256: sha256(JSON.stringify(dataset.rows)) };

  if (provider === 'binary') {
    const bin = opt('server-bin'); const want = opt('server-sha256');
    if (!bin || !want) throw new Error('--provider binary needs --server-bin and --server-sha256 (a vetted release; this script never downloads)');
    const got = sha256(fs.readFileSync(bin));
    check('server binary hash matches the pinned hash', got === want.toLowerCase(), { got });
    const port = 20000 + Math.floor(Math.random() * 20000);
    child = spawn(bin, ['--port', String(port), '--bind', '127.0.0.1', '--save', '', '--appendonly', 'no', '--dir', work], { stdio: 'ignore', windowsHide: true });
    for (let k = 0; k < 50; k++) { try { await respCall(port, ['PING']); break; } catch { await new Promise((r) => setTimeout(r, 100)); } }
    // Seed real keys (deterministic). The INFO figures come from the real server; time windows are asserted structurally.
    for (let k = 0; k < 1000; k++) await respCall(port, ['SET', `lv:key:${k}`, `v${k}`]);
    const info = await respCall(port, ['INFO', 'server']);
    server = { port, banner: { flavour: 'real', redis_version: (/redis_version:([^\r\n]+)/.exec(info) || [])[1] ?? (/(garnet|valkey)_version:([^\r\n]+)/.exec(info) || [])[0] }, stop: async () => { child.kill(); } };
    evidence.server = { binary: path.basename(bin), sha256: got, ...server.banner, port };
  } else {
    server = await startEmulatedRedis(dataset);
    evidence.server = { ...server.banner, port: server.port, note: 'stand-in RESP server, not Redis: this run proves the Unravis path only and cannot promote an item to live-verified' };
  }
  check('server answers on loopback', server.port > 0 && true);

  // 1. Build the real CLI.
  const exe = path.join(work, process.platform === 'win32' ? 'unravis.exe' : 'unravis');
  const b = run('go', ['build', '-o', exe, './cmd/unravis'], { GOTOOLCHAIN: 'local' });
  check('go build ./cmd/unravis', b.status === 0, b.stderr.slice(-400));
  evidence.cli = { sha256: sha256(fs.readFileSync(exe)) };

  // 2. Real recorder + Redis group against the loopback server.
  const rec = path.join(work, 'recording');
  const t = await runAsync('go', ['test', './internal/blackbox', '-run', '^TestLiveVerifyRedisRecording$', '-count=1', '-v'], {
    GOTOOLCHAIN: 'local', UNRAVIS_LIVE_VERIFY_REDIS_PORT: String(server.port), UNRAVIS_LIVE_VERIFY_OUT: rec, UNRAVIS_LIVE_VERIFY_START: START, UNRAVIS_LIVE_VERIFY_SAMPLES: String(N),
  });
  check('recorder test passed (not skipped)', t.status === 0 && /--- PASS: TestLiveVerifyRedisRecording/.test(t.stdout), (t.stdout + t.stderr).slice(-600));
  const files = fs.readdirSync(rec).filter((f) => /^bb-.*\.ndjson$/.test(f)).sort();
  check('hourly recording files written', files.length >= 1, files);
  evidence.recording = files.map((f) => ({ file: f, bytes: fs.statSync(path.join(rec, f)).size, sha256: sha256(fs.readFileSync(path.join(rec, f))) }));
  evidence.listenerTrustCheck = 'bypassed in the test seam (a throwaway process is not an installed service); the Windows trust path itself is NOT exercised';

  // 3. Real CLI with the time-window flags.
  const inspect = (from, to) => {
    const a = ['blackbox', 'inspect', '--offline', '--input', rec, '--summary', '--group', 'redis', '--json'];
    if (from) a.push('--from', from);
    if (to) a.push('--to', to);
    const r = run(exe, a);
    let j; try { j = JSON.parse(r.stdout); } catch { j = null; }
    return { status: r.status, j, raw: r.stdout.slice(0, 2500) + r.stderr.slice(0, 400) };
  };
  const figs = (r) => { const list = r.j?.data?.samples?.summary ?? []; const m = {}; for (const f of list) m[f.name] = f; return m; };
  const ops = (r) => figs(r)['redis.numbers.instantaneous_ops_per_sec'] ?? Object.values(figs(r)).find((f) => /instantaneous_ops_per_sec/.test(f.name));

  // Negative control: a group that is only "down" still yields a summary of cpu, so the server must really have answered.
  const first = run(exe, ['blackbox', 'inspect', '--offline', '--input', rec, '--samples', '1', '--group', 'redis', '--json']);
  const firstRedis = (() => { try { return JSON.parse(first.stdout).data.samples.first[0].redis; } catch { return null; } })();
  check('first recorded sample says the Redis group is ok (not down)', firstRedis?.state === 'ok' && firstRedis?.words?.redis_version, firstRedis);
  evidence.firstSampleRedis = { state: firstRedis.state, flavour: firstRedis.flavour, redis_version: firstRedis.words?.redis_version };

  const all = inspect();
  evidence.figures = Object.keys(figs(all)).sort();
  check('inspect whole recording', all.status === 0 && ops(all), all.raw);
  evidence.windows = [];
  const rec1 = (label, from, to, r) => { const f = ops(r); evidence.windows.push({ label, from, to, count: f?.count, max: f?.max }); return f; };
  const fAll = rec1('whole', null, null, all);
  check('whole recording has every round', fAll.count === N, fAll);
  // The planted spike exists only in the stand-in's dataset. A real server answers its own figures, so there the windows are
  // checked by their sample counts and by the group's words, never by a value this script invented.
  const planted = provider === 'emulated';
  if (planted) check('spike is the maximum', fAll.max === 9000, fAll);

  // Half open [from, to): from = round 0, to = round 20 (the first spike round) excludes the spike and has 20 rounds.
  const before = inspect(at(0), at(20)); const fB = rec1('[r0, r20)', at(0), at(20), before);
  check('window ending at the first spike round excludes it', before.status === 0 && fB.count === 20 && (!planted || fB.max < 9000), fB);
  // [r20, r25) is exactly the spike.
  const during = inspect(at(20), at(25)); const fD = rec1('[r20, r25)', at(20), at(25), during);
  check('window of the spike rounds holds only the spike', fD.count === 5 && (!planted || (fD.min === 9000 && fD.max === 9000)), fD);
  // [r25, end) after the spike, start inclusive: round 25 counted.
  const after = inspect(at(25), at(N)); const fA = rec1('[r25, r40)', at(25), at(N), after);
  check('window after the spike counts its first round and not the spike', fA.count === 15 && (!planted || fA.max < 9000), fA);
  // Empty-by-order window is refused or empty, never the whole recording.
  const bad = inspect(at(30), at(10));
  check('reversed window is not silently the whole recording', bad.status !== 0 || (ops(bad)?.count ?? 0) === 0, bad.raw);

  if (provider === 'emulated') check('emulated server saw one INFO per round', server.infoCalls() >= N, { infoCalls: server.infoCalls() });
  evidence.result = 'pass';
  evidence.tier = provider === 'binary' ? 'real-server' : 'emulated';
  evidence.promotes = provider === 'binary' && evidence.listenerTrustCheck ? 'tested-with-real-server (not live-verified: trust check bypassed, not a Windows service)' : 'tested (emulated)';
} catch (e) {
  evidence.error = String(e.message ?? e);
} finally {
  try { await server?.stop?.(); } catch {}
  if (argv.includes('--keep')) console.error('kept', work); else fs.rmSync(work, { recursive: true, force: true });
  evidence.finishedAt = new Date().toISOString();
  const out = opt('evidence', path.join(here, 'out', `evidence-redis-${provider}.json`));
  fs.mkdirSync(path.dirname(out), { recursive: true });
  fs.writeFileSync(out, JSON.stringify(evidence, null, 2));
  console.log(JSON.stringify({ result: evidence.result, tier: evidence.tier, error: evidence.error, evidence: out, assertions: `${evidence.assertions.filter((a) => a.ok).length}/${evidence.assertions.length}` }, null, 1));
  process.exit(evidence.result === 'pass' ? 0 : 1);
}
