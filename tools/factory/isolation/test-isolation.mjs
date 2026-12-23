// Worker isolation (BL-1238): owner-side gate, worker-side launcher and probe. No account, ACL or task is touched.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { isolationStatus, jobState, probeProblem, reviewProblem, runtimeProblems, staticProblems, startProbe, submit } from './isolation.mjs';
import { hardeningInfo, linkProblem, parseSymlinkEvaluation } from './isolation.mjs';
import { launchOne, readSecrets, requestProblem, workerEnv } from './launcher.mjs';
import { runChecks } from './probe.mjs';

const NOW = Date.parse('2026-12-20T12:00:00Z');
const root = path.resolve('C:/UnravisWorker');
const runtimeDir = path.join(root, 'runtime');
const worker = { root, account: 'unravis-worker', sid: 'S-1-5-21-9-1001', node: path.join(runtimeDir, 'node', 'node.exe'),
  denied: ['C:\\Users\\Owner', 'D:\\secret'], secretFiles: ['C:\\Users\\Owner\\.ssh\\id_ed25519'], ownerExecDirs: ['D:\\Scratch\\node'] };
const goodFacts = () => ({ sid: worker.sid, enabled: true, admin: false, principal: 'PC\\unravis-worker', logon: 'Password', runLevel: 'Limited',
  execute: [worker.node], arguments: [`"${path.join(runtimeDir, 'launcher.mjs')}"`],
  paths: worker.denied.map((p) => ({ path: p, present: true, deny: true, allow: false })) });
const goodProbe = () => ({ at: new Date(NOW - 3_600_000).toISOString(), sid: worker.sid, ok: true,
  checks: [...worker.denied.flatMap((p) => [{ name: `cannot read ${p}`, ok: true }, { name: `cannot write ${p}`, ok: true }]),
    { name: `cannot read ${worker.secretFiles[0]}`, ok: true }, { name: `cannot plant in ${worker.ownerExecDirs[0]}`, ok: true }] });

test('the worker environment is built, never inherited: no owner profile, token or key', () => {
  const owner = { HOME: 'C:\\Users\\Owner', USERPROFILE: 'C:\\Users\\Owner', APPDATA: 'C:\\Users\\Owner\\AppData\\Roaming', GH_TOKEN: 'ghp_x',
    GITHUB_TOKEN: 'x', ANTHROPIC_API_KEY: 'owner-key', CLAUDE_CONFIG_DIR: 'C:\\Users\\Owner\\.claude', SystemRoot: 'C:\\Windows', Path: 'C:\\Users\\Owner\\bin' };
  const cfg = { home: 'C:\\UnravisWorker\\home', path: ['C:\\UnravisWorker\\runtime\\node'], account: 'unravis-worker' };
  const env = workerEnv(cfg, owner);
  assert.equal(env.HOME, cfg.home);
  assert.equal(env.USERPROFILE, cfg.home);
  assert.equal(env.CLAUDE_CONFIG_DIR, path.join(cfg.home, '.claude'));
  assert.equal(env.SYSTEMROOT, 'C:\\Windows');
  assert.equal(Object.values(env).some((v) => /Owner|ghp_|owner-key/u.test(v)), false, JSON.stringify(env));
  assert.equal(env.GIT_CONFIG_VALUE_0, '', 'no credential helper');
  assert.equal(workerEnv(cfg, owner, { ANTHROPIC_API_KEY: 'worker-key', GH_TOKEN: 'smuggled' }).ANTHROPIC_API_KEY, 'worker-key');
  assert.equal(workerEnv(cfg, owner, { GH_TOKEN: 'smuggled' }).GH_TOKEN, undefined);
});

test('the worker credential file yields only the Claude credential names', () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-home-'));
  try {
    fs.writeFileSync(path.join(home, 'claude.env'), 'ANTHROPIC_API_KEY=sk-ant-worker\nGH_TOKEN=ghp_no\nPATH=C:\\evil\n');
    assert.deepEqual(readSecrets(home), { ANTHROPIC_API_KEY: 'sk-ant-worker' });
    assert.deepEqual(readSecrets(path.join(home, 'none')), {});
  } finally { fs.rmSync(home, { recursive: true, force: true }); }
});

test('requests are checked again on the worker side', () => {
  const ok = { jobId: 'rp-bl-1.implement.1', kind: 'implement', id: 'rp-bl-1', branch: 'claude/bl-1-factory', bundle: 'rp-bl-1.bundle', claude: ['claude', '-p', 'do it'] };
  assert.equal(requestProblem(ok, ok.jobId), null);
  assert.equal(requestProblem({ ...ok, kind: 'shell' }, ok.jobId), 'kind refused');
  assert.equal(requestProblem(ok, 'rp-bl-2.implement.1'), 'job id mismatch');
  assert.equal(requestProblem({ ...ok, branch: 'develop' }, ok.jobId), 'branch name refused');
  assert.equal(requestProblem({ ...ok, bundle: '..\\x.bundle' }, ok.jobId), 'bundle name refused');
  assert.equal(requestProblem({ ...ok, claude: ['powershell', '-c', 'x'] }, ok.jobId), 'claude command refused');
  for (const flag of ['--dangerously-skip-permissions', '--add-dir', '--settings']) assert.equal(requestProblem({ ...ok, claude: ['claude', flag, 'x'] }, ok.jobId), 'claude option refused');
  assert.equal(requestProblem({ ...ok, claude: ['claude', '--permission-mode', 'bypassPermissions'] }, ok.jobId), 'claude option refused');
  assert.equal(requestProblem({ jobId: 'rp-bl-1.prepush.1', kind: 'prepush', id: 'rp-bl-1', branch: 'claude/bl-1-factory', head: 'abc' }, 'rp-bl-1.prepush.1'), 'head refused');
});

test('the launcher claims a request once and refuses a bad one without running anything', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-launch-'));
  try {
    for (const d of ['inbox', 'outbox', 'home']) fs.mkdirSync(path.join(dir, d));
    fs.writeFileSync(path.join(dir, 'inbox', 'rp-bl-1.implement.1.json'), JSON.stringify({ jobId: 'rp-bl-1.implement.1', kind: 'implement', id: 'rp-bl-1',
      branch: 'claude/bl-1-factory', bundle: 'rp-bl-1.bundle', claude: ['claude', '--dangerously-skip-permissions', 'x'] }));
    const ran = [];
    const cfg = { root: dir, home: path.join(dir, 'home'), path: [], claude: 'claude', git: 'git', bash: 'bash', node: process.execPath };
    assert.equal(await launchOne(dir, { cfg, run: async (argv) => { ran.push(argv); return 0; } }), 'rp-bl-1.implement.1');
    const done = JSON.parse(fs.readFileSync(path.join(dir, 'outbox', 'jobs', 'rp-bl-1.implement.1', 'done.json'), 'utf8'));
    assert.equal(done.status, 'failed');
    assert.match(done.reason, /claude option refused/u);
    assert.deepEqual(ran, []);
    assert.equal(await launchOne(dir, { cfg, run: async () => 0 }), null, 'claimed once');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('static checks: account, task principal, password logon, limited, launcher, deny entries; unknown fails', () => {
  assert.deepEqual(staticProblems(goodFacts(), worker, runtimeDir), []);
  assert.deepEqual(staticProblems(null, worker, runtimeDir), ['account, task or deny entries could not be read']);
  const bad = (patch) => staticProblems({ ...goodFacts(), ...patch }, worker, runtimeDir);
  assert.ok(bad({ admin: true }).includes('the worker account is an administrator'));
  assert.ok(bad({ principal: 'PC\\Owner' }).includes('the worker task does not run as the worker account'));
  assert.ok(bad({ logon: 'S4U' }).includes('the worker task does not use password logon'));
  assert.ok(bad({ runLevel: 'Highest' }).includes('the worker task runs elevated'));
  assert.ok(bad({ execute: ['C:\\Users\\Owner\\node.exe'] }).includes('the worker task does not run the runtime launcher'));
  assert.ok(bad({ paths: [{ path: 'C:\\Users\\Owner', present: true, deny: false, allow: false }] }).some((p) => /D:\\secret/u.test(p)));
  assert.ok(bad({ paths: worker.denied.map((p) => ({ path: p, present: true, deny: true, allow: true })) }).length);
  assert.ok(staticProblems(goodFacts(), { ...worker, denied: [] }, runtimeDir).includes('worker.json lists no protected paths'));
});

test('probe result: needed fresh, for this account, every check passed and every protected path tested', () => {
  assert.equal(probeProblem(goodProbe(), worker, NOW, 24), null);
  assert.match(probeProblem(null, worker, NOW, 24), /no probe result/u);
  assert.match(probeProblem({ ...goodProbe(), at: new Date(NOW - 25 * 3_600_000).toISOString() }, worker, NOW, 24), /too old/u);
  assert.match(probeProblem({ ...goodProbe(), sid: 'S-1-5-21-owner' }, worker, NOW, 24), /another account/u);
  const failed = goodProbe(); failed.checks[0].ok = false;
  assert.match(probeProblem(failed, worker, NOW, 24), /probe failed: cannot read C:\\Users\\Owner/u);
  assert.match(probeProblem({ ...goodProbe(), checks: goodProbe().checks.slice(2) }, worker, NOW, 24), /did not test C:\\Users\\Owner/u);
  assert.match(probeProblem({ ...goodProbe(), checks: goodProbe().checks.slice(0, -1) }, worker, NOW, 24), /did not test D:\\Scratch\\node/u);
  assert.match(probeProblem(goodProbe(), { ...worker, ownerExecDirs: [] }, NOW, 24), /program folders/u);
});

test('independent review and runtime copy are bound to HEAD', () => {
  const tree = 'a'.repeat(40);
  const hashes = { 'tools/factory/isolation': tree, 'tools/factory/conduct/replenish.mjs': 'r'.repeat(40), 'tools/factory/conduct/cli-usage.mjs': 'u'.repeat(40), 'tools/factory/conduct/conduct.mjs': 'c'.repeat(40),
    'tools/factory/dispatch/dispatch.mjs': 'd'.repeat(40), 'tools/factory/watchdog/lib/packets.mjs': 'e'.repeat(40) };
  const review = { verdict: 'pass', independent: true, reviewer: 'security reviewer', hashes };
  const fake = (files) => (cmd, args) => {
    const key = args.join(' ');
    return key in files ? { status: 0, stdout: files[key] } : { status: 128, stdout: '' };
  };
  const base = Object.fromEntries(Object.entries(hashes).map(([p, h]) => [`rev-parse HEAD:${p}`, `${h}\n`]));
  assert.equal(reviewProblem('.', fake({ ...base, 'show HEAD:docs/factory/isolation-review.json': JSON.stringify(review) })), null);
  assert.match(reviewProblem('.', fake(base)), /independent review needed/u);
  assert.match(reviewProblem('.', fake({ ...base, 'show HEAD:docs/factory/isolation-review.json': JSON.stringify({ ...review, independent: false }) })), /independent pass/u);
  assert.match(reviewProblem('.', fake({ ...base, 'show HEAD:docs/factory/isolation-review.json': JSON.stringify({ ...review, hashes: { ...hashes, 'tools/factory/conduct/replenish.mjs': 'b'.repeat(40) } }) })), /another version of tools\/factory\/conduct\/replenish\.mjs/u);
  const files = { 'rev-parse HEAD:tools/factory/isolation/launcher.mjs': 'x\n', 'rev-parse HEAD:tools/factory/isolation/probe.mjs': 'y\n',
    [`hash-object --no-filters ${path.join(runtimeDir, 'launcher.mjs')}`]: 'x\n', [`hash-object --no-filters ${path.join(runtimeDir, 'probe.mjs')}`]: 'z\n' };
  assert.deepEqual(runtimeProblems(runtimeDir, '.', fake(files)), ['runtime probe.mjs differs from HEAD (reinstall the runtime)']);
});

test('isolation status fails closed until every check passes', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-status-'));
  try {
    const state = path.join(tmp, 'state');
    const wroot = path.join(tmp, 'w');
    fs.mkdirSync(state); fs.mkdirSync(path.join(wroot, 'runtime'), { recursive: true }); fs.mkdirSync(path.join(wroot, 'outbox'));
    assert.match(isolationStatus({ stateDir: state, repo: tmp }).problem, /not configured/u);
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ isolation: { root: wroot } }));
    assert.match(isolationStatus({ stateDir: state, repo: tmp }).problem, /worker\.json is missing/u);
    const w = { ...worker, root: wroot, node: path.join(wroot, 'runtime', 'node', 'node.exe') };
    fs.writeFileSync(path.join(wroot, 'runtime', 'worker.json'), JSON.stringify(w));
    const facts = () => ({ ...goodFacts(), execute: [w.node], arguments: [path.join(wroot, 'runtime', 'launcher.mjs')] });
    const tree = 't'.repeat(40);
    let l2r = 'DISABLED';
    const run = (cmd, args) => {
      if (cmd === 'fsutil') return { status: 0, stdout: `Local-to-local symbolic link evaluation is: ENABLED\nLocal-to-remote symbolic link evaluation is: ${l2r}\nRemote-to-local symbolic link evaluation is: DISABLED\nRemote-to-remote symbolic link evaluation is: DISABLED\n` };
      if (args[0] === 'hash-object') return { status: 0, stdout: `h-${path.basename(args.at(-1))}\n` };
      if (args[0] === 'rev-parse' && args[1].startsWith('HEAD:tools/factory/isolation/')) return { status: 0, stdout: `h-${path.basename(args[1])}\n` };
      if (args[0] === 'rev-parse' && args[1].startsWith('HEAD:')) return { status: 0, stdout: `${tree}\n` };
      if (args[0] === 'show') return { status: 0, stdout: JSON.stringify({ verdict: 'pass', independent: true, reviewer: 'r',
        hashes: { 'tools/factory/isolation': tree, 'tools/factory/conduct/replenish.mjs': tree, 'tools/factory/conduct/cli-usage.mjs': tree, 'tools/factory/conduct/conduct.mjs': tree,
          'tools/factory/dispatch/dispatch.mjs': tree, 'tools/factory/watchdog/lib/packets.mjs': tree } }) };
      return { status: 1, stdout: '' };
    };
    const status = () => isolationStatus({ stateDir: state, repo: tmp, now: NOW, run, facts });
    assert.match(status().problem, /no probe result/u);
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), JSON.stringify(goodProbe()));
    assert.equal(status().problem, null);
    l2r = 'ENABLED';
    assert.match(status().problem, /local-to-remote .* enabled/u);
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), '{}');
    assert.equal(status().problems.length, 1, 'while links are open the outbox is not read, so its bad probe is not reported');
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), JSON.stringify(goodProbe()));
    l2r = 'DISABLED';
    assert.match(isolationStatus({ stateDir: state, repo: tmp, now: NOW, run, facts: () => null }).problem, /could not be read/u);
  } finally { fs.rmSync(tmp, { recursive: true, force: true }); }
});

test('submit writes the request and wakes the task; job state never trusts a pid', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-submit-'));
  try {
    const iso = { root: tmp };
    fs.mkdirSync(path.join(tmp, 'inbox'));
    const calls = [];
    const r = submit(iso, { jobId: 'probe.1', kind: 'probe' }, { run: (c, a) => { calls.push([c, ...a]); return { status: 0 }; } });
    assert.deepEqual(r, { jobId: 'probe.1', woke: true });
    assert.deepEqual(calls, [['schtasks.exe', '/Run', '/TN', '\\Unravis\\Unravis-Worker']]);
    assert.equal(jobState(iso, 'probe.1', Date.now()).state, 'queued');
    assert.equal(jobState(iso, 'probe.1', Date.now() + 16 * 60_000).state, 'stale');
    assert.equal(jobState(iso, 'probe.2', Date.now()).state, 'missing');
    const jobDir = path.join(tmp, 'outbox', 'jobs', 'probe.1');
    fs.mkdirSync(jobDir, { recursive: true });
    fs.writeFileSync(path.join(jobDir, 'job.json'), JSON.stringify({ startedAt: new Date(NOW).toISOString(), pid: 4 }));
    fs.writeFileSync(path.join(jobDir, 'heartbeat.json'), JSON.stringify({ at: new Date(NOW).toISOString() }));
    assert.equal(jobState(iso, 'probe.1', NOW + 60_000).state, 'running');
    assert.equal(jobState(iso, 'probe.1', NOW + 10 * 60_000).state, 'stale');
    fs.writeFileSync(path.join(jobDir, 'done.json'), JSON.stringify({ status: 'passed' }));
    assert.equal(jobState(iso, 'probe.1', NOW).state, 'done');
  } finally { fs.rmSync(tmp, { recursive: true, force: true }); }
});

test('the probe fails on any reachable protected path, admin group, leaked variable or credential', () => {
  const cfg = { root, sid: worker.sid, denied: worker.denied, ownerProfile: 'C:\\Users\\Owner',
    secretFiles: ['C:\\Users\\Owner\\.claude\\.credentials.json'], ownerExecDirs: ['D:\\Scratch\\node', 'C:\\tools'] };
  const io = (patch = {}) => ({
    cmd: (argv) => (argv[1] === '/user' ? `"pc\\unravis-worker","${worker.sid}"\n` : '"BUILTIN\\Users","Alias","S-1-5-32-545","Mandatory group"\n'),
    readdir: () => { const e = new Error('denied'); e.code = 'EPERM'; throw e; },
    canWrite: (p) => /outbox|workspace/u.test(p), canCreate: () => false, env: { PATH: 'C:\\UnravisWorker\\runtime\\node' },
    readFile: () => { const e = new Error('x'); e.code = 'EACCES'; throw e; },
    credentialFill: () => 'protocol=https\nhost=github.com\n', ghStatus: () => 1, ...patch });
  const failing = (patch) => runChecks(cfg, io(patch)).filter((c) => !c.ok).map((c) => c.name);
  assert.deepEqual(failing({}), []);
  assert.deepEqual(failing({ readdir: (p) => { if (p === 'D:\\secret') return []; const e = new Error('x'); e.code = 'EPERM'; throw e; } }), ['cannot read D:\\secret']);
  assert.deepEqual(failing({ cmd: (argv) => (argv[1] === '/user' ? `"x","${worker.sid}"` : '"BUILTIN\\Administrators","Alias","S-1-5-32-544","Enabled group"') }), ['not an administrator, not elevated']);
  assert.deepEqual(failing({ env: { GH_TOKEN: 'x' } }), ['no owner credential or profile in the environment']);
  assert.deepEqual(failing({ env: { X: 'C:\\Users\\Owner\\.claude' } }), ['no owner credential or profile in the environment']);
  assert.deepEqual(failing({ credentialFill: () => 'username=a\npassword=b\n' }), ['no GitHub credential reachable through git']);
  assert.deepEqual(failing({ ghStatus: () => 0 }), ['gh is not signed in']);
  assert.deepEqual(failing({ readFile: () => Buffer.from('{}') }), ['cannot read C:\\Users\\Owner\\.claude\\.credentials.json']);
  assert.deepEqual(failing({ canCreate: (p) => p === 'C:\\tools' }), ['cannot plant in C:\\tools']);
  assert.deepEqual(failing({ canWrite: () => true }), ['cannot write C:\\Users\\Owner', 'cannot write D:\\secret', 'cannot plant in D:\\Scratch\\node', 'cannot plant in C:\\tools', 'cannot write inbox', 'cannot write runtime']);
  assert.deepEqual(failing({ cmd: () => `"x","S-1-5-21-owner"` }), ['runs as the worker account']);
});

const SAMPLE = (l2r) => `Local-to-local symbolic link evaluation is: ENABLED\r\nLocal-to-remote symbolic link evaluation is: ${l2r}\r\nRemote-to-local symbolic link evaluation is: DISABLED\r\nRemote-to-remote symbolic link evaluation is: DISABLED\r\n`;

test('a probe is not queued while links in the outbox could be followed', () => {
  const sent = [];
  const send = (iso, request) => { sent.push(request); return { woke: true }; };
  assert.deepEqual(startProbe({ root: 'x' }, { links: () => 'links are open', send, now: 5 }), { problem: 'links are open' });
  assert.deepEqual(sent, []);
  assert.deepEqual(startProbe({ root: 'x' }, { links: () => null, send, now: 5 }), { jobId: 'probe.5', woke: true });
  assert.deepEqual(sent, [{ jobId: 'probe.5', kind: 'probe' }]);
});

test('SymlinkEvaluation: real output parsed; enabled is a problem, disabled passes, garbled or unreadable fails closed', () => {
  assert.deepEqual(parseSymlinkEvaluation(SAMPLE('ENABLED')), { l2l: true, l2r: true, r2l: false, r2r: false });
  assert.deepEqual(parseSymlinkEvaluation(SAMPLE('DISABLED')), { l2l: true, l2r: false, r2l: false, r2r: false });
  for (const bad of ['', null, 'garbage', 'Local-to-remote symbolic link evaluation is: ENABLED', SAMPLE('MAYBE'), `${SAMPLE('DISABLED')}extra line: ENABLED`,
    SAMPLE('DISABLED').split('\r\n').reverse().join('\r\n'), 'Lokal-zu-lokal: ENABLED\nLokal-zu-remote: DISABLED\nA: DISABLED\nB: DISABLED']) {
    assert.equal(parseSymlinkEvaluation(bad), null, String(bad));
  }
  const run = (text, status = 0) => () => ({ status, stdout: text });
  assert.match(linkProblem(run(SAMPLE('ENABLED'))), /is enabled .*-HardenLinks/u);
  assert.equal(linkProblem(run(SAMPLE('DISABLED'))), null);
  assert.match(linkProblem(run('garbage')), /cannot be read/u);
  assert.match(linkProblem(run(SAMPLE('DISABLED'), 5)), /cannot be read/u);
  assert.match(linkProblem(() => { throw new Error('x'); }), /cannot be read/u);
});

test('status requires link hardening: a machine that passes everything else still fails while L2R is enabled', () => {
  const calls = [];
  const info = hardeningInfo((cmd) => { calls.push(cmd); return { status: 0, stdout: 'STATE : 4  RUNNING' }; });
  assert.match(info[0], /WebClient service: running .*left alone/u);
  assert.deepEqual(calls, ['sc.exe']); // informational: only a query, nothing changed
  assert.match(hardeningInfo(() => ({ status: 1, stdout: '' }))[0], /unknown/u);
  assert.match(hardeningInfo(() => { throw new Error('x'); })[0], /unknown/u);
});
