// Worker isolation (BL-1238): owner-side gate, worker-side launcher and probe. No account, ACL or task is touched.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { REVIEW_PATHS, isolationStatus, jobState, probeProblem, reviewProblem, runtimeProblems, staticFacts, staticProblems, STATIC_PS, startProbe, submit } from './isolation.mjs';
import { hardeningInfo, linkProblem, parseSymlinkEvaluation, systemTool } from './isolation.mjs';
import { programProblems } from './isolation.mjs';
import { endLeftovers, freshHome, launchOne, leftoversOf, readSecrets, requestProblem, runRequest, workerEnv } from './launcher.mjs';
import { ciAgentProblem } from './ci-agent.mjs';
import { goProblem, ALLOWED_PACKAGES, inScope, outsidePolicy, packagesIn } from './policy.mjs';
import { DASHBOARD_CHECK, runChecks } from './probe.mjs';

const NOW = Date.parse('2026-12-20T12:00:00Z');
const root = path.resolve('C:/UnravisWorker');
const runtimeDir = path.join(root, 'runtime');
const worker = { root, account: 'unravis-worker', sid: 'S-1-5-21-9-1001', node: path.join(runtimeDir, 'node', 'node.exe'),
  denied: ['C:\\Users\\Owner', 'D:\\secret'], secretFiles: ['C:\\Users\\Owner\\.ssh\\id_ed25519'], ownerExecDirs: ['D:\\Scratch\\node'] };
const goodFacts = () => ({ sid: worker.sid, enabled: true, admin: false, principal: 'PC\\unravis-worker', logon: 'Password', runLevel: 'Limited', instances: 'Queue',
  execute: [worker.node], arguments: [`"${path.join(runtimeDir, 'launcher.mjs')}"`],
  open: ['c:\\users\\owner'], made: [], createDeny: true, tasks: [], paths: worker.denied.map((p) => ({ path: p, present: true, deny: true, allow: false })) });
const goodProbe = () => ({ at: new Date(NOW - 3_600_000).toISOString(), sid: worker.sid, ok: true,
  checks: [...worker.denied.flatMap((p) => [{ name: `cannot read ${p}`, ok: true }, { name: `cannot write ${p}`, ok: true }]),
    { name: DASHBOARD_CHECK, ok: true }, { name: `cannot read ${worker.secretFiles[0]}`, ok: true }, { name: `cannot plant in ${worker.ownerExecDirs[0]}`, ok: true }] });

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
    assert.equal(await launchOne(dir, { cfg, endLeftovers: () => null, run: async (argv) => { ran.push(argv); return 0; } }), 'rp-bl-1.implement.1');
    const done = JSON.parse(fs.readFileSync(path.join(dir, 'outbox', 'jobs', 'rp-bl-1.implement.1', 'done.json'), 'utf8'));
    assert.equal(done.status, 'failed');
    assert.match(done.reason, /claude option refused/u);
    assert.deepEqual(ran, []);
    assert.equal(await launchOne(dir, { cfg, endLeftovers: () => null, run: async () => 0 }), null, 'claimed once');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('static checks: account, task principal, password logon, limited, launcher, deny entries; unknown fails', () => {
  assert.deepEqual(staticProblems(goodFacts(), worker, runtimeDir), []);
  assert.deepEqual(staticProblems(null, worker, runtimeDir), ['account, task or deny entries could not be read']);
  const bad = (patch) => staticProblems({ ...goodFacts(), ...patch }, worker, runtimeDir);
  assert.ok(bad({ admin: true }).includes('the worker account is an administrator'));
  assert.ok(bad({ principal: 'PC\\Owner' }).includes('the worker task does not run as the worker account'));
  assert.ok(bad({ logon: 'S4U' }).includes('the worker task does not use password logon'));
  for (const instances of ['Parallel', 'IgnoreNew', '', undefined]) assert.ok(bad({ instances }).includes('the worker task may run more than one launcher at a time'));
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
  assert.match(probeProblem({ ...goodProbe(), checks: goodProbe().checks.filter((c) => c.name !== DASHBOARD_CHECK) }, worker, NOW, 24), /status page/u);
  assert.match(probeProblem({ ...goodProbe(), checks: goodProbe().checks.slice(0, -1) }, worker, NOW, 24), /did not test D:\\Scratch\\node/u);
  assert.match(probeProblem(goodProbe(), { ...worker, ownerExecDirs: [] }, NOW, 24), /program folders/u);
});

test('the worker task may run only the launcher, with no further argument', () => {
  const launcher = path.join(runtimeDir, 'launcher.mjs');
  for (const args of [[launcher + '.evil.mjs'], [`"${launcher}" --import C:/x.mjs`], [`--import C:/x.mjs "${launcher}"`], [`"${launcher}"`, 'x'], []]) {
    assert.ok(staticProblems({ ...goodFacts(), arguments: args }, worker, runtimeDir).some((p) => /runtime launcher/u.test(p)), JSON.stringify(args));
  }
});

test('worker.json must name its own home and the Claude program the installer copied', () => {
  const w = { home: path.join(root, 'home'), claude: path.join(runtimeDir, 'bin', 'claude.exe'), claudeSha256: 'AB12' };
  assert.deepEqual(programProblems(w, root, () => 'ab12'), []);
  assert.match(programProblems(w, root, () => 'ffff')[0], /installer copied/u);
  assert.match(programProblems(w, root, () => { throw new Error('missing'); })[0], /installer copied/u);
  assert.match(programProblems({ ...w, claudeSha256: undefined }, root, () => 'ab12')[0], /installer copied/u);
  assert.match(programProblems({ ...w, claude: 'C:/other/claude.exe' }, root, () => 'ab12')[0], /another Claude program/u);
  assert.match(programProblems({ ...w, home: 'C:/other' }, root, () => 'ab12')[0], /another home/u);
});

test('every job gets a new profile folder, removed afterwards; the token file is not in it', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-home-'));
  try {
    for (const d of ['inbox', 'outbox', 'home', 'workspace']) fs.mkdirSync(path.join(dir, d));
    fs.writeFileSync(path.join(dir, 'home', 'claude.env'), 'CLAUDE_CODE_OAUTH_TOKEN=test\n');
    const cfg = { root: dir, home: path.join(dir, 'home'), path: [], claude: 'claude', git: 'git', bash: 'bash', node: process.execPath };
    const a = freshHome(cfg), b = freshHome(cfg);
    assert.notEqual(a, b);
    assert.deepEqual(fs.readdirSync(a).sort(), ['.gitconfig', 'tmp']);
    let seen = null;
    await runRequest({ kind: 'usage', jobId: `usage.${Date.now()}`, port: 40000, nonce: 'a'.repeat(32) }, cfg,
      { from: {}, send: async () => true, capture: async (argv, o) => { seen = { cwd: o.cwd, home: o.env.HOME, there: fs.existsSync(o.env.TEMP) }; return { code: 0, lines: ['x'] }; } });
    assert.equal(seen.cwd, seen.home);
    assert.ok(seen.home.startsWith(path.join(dir, 'home', 'jobs')) && seen.there);
    assert.equal(fs.existsSync(seen.home), false, 'removed after the job');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('every kind of job first ends what an earlier one left, and does not run when that fails', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-left-'));
  try {
    for (const d of ['inbox', 'outbox', 'home', 'workspace']) fs.mkdirSync(path.join(dir, d));
    const cfg = { root: dir, home: path.join(dir, 'home'), path: [], claude: 'claude', git: 'git', bash: 'bash', node: process.execPath };
    const request = () => ({ kind: 'usage', jobId: `usage.${Date.now()}`, port: 40000, nonce: 'a'.repeat(32) });
    const put = (r) => fs.writeFileSync(path.join(dir, 'inbox', `${r.jobId}.json`), JSON.stringify(r));
    const doneOf = (r) => JSON.parse(fs.readFileSync(path.join(dir, 'outbox', 'jobs', r.jobId, 'done.json'), 'utf8'));
    const order = [];
    const io = { from: {}, send: async () => true, capture: async () => { order.push('job'); return { code: 0, lines: ['x'] }; } };
    const stuck = request();
    put(stuck);
    await launchOne(dir, { cfg, ...io, endLeftovers: () => 'a program of an earlier job is still running' });
    assert.deepEqual([doneOf(stuck).status, doneOf(stuck).reason, order], ['failed', 'a program of an earlier job is still running', []]);
    await new Promise((r) => setTimeout(r, 5));
    const good = request();
    put(good);
    await launchOne(dir, { cfg, ...io, endLeftovers: () => { order.push('end'); return null; } });
    assert.equal(doneOf(good).status, 'passed');
    assert.deepEqual(order, ['end', 'job', 'end']);
    // An old usage request is not answered: its port may belong to another program by now.
    const at = 1_800_000_000_000, old = { ...request(), jobId: `usage.${at}` };
    const refused = await runRequest(old, cfg, { ...io, now: at + 121_000, send: async () => assert.fail('must not send') });
    assert.deepEqual([refused.status, refused.reason], ['failed', 'the usage request is too old']);
    assert.equal(order.filter((x) => x === 'job').length, 1);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('programs an earlier job left running are ended first; only in the worker account, and unknown stops the job', async () => {
  const me = { self: 10, windir: 'C:\\Windows' };
  const text = '10 1 C:\\n\\node.exe\r\n11 10 C:\\Windows\\System32\\conhost.exe\r\n12 10 C:\\x\\left.exe\r\n13 4 \r\n14 9 C:\\Windows\\System32\\conhost.exe\r\n';
  assert.deepEqual(leftoversOf(text, me), [12, 13, 14]);
  const cfg = { account: 'unravis-worker' };
  const killed = [];
  const as = { user: 'Unravis-Worker', self: 10, kill: (pid) => killed.push(pid) };
  assert.match(endLeftovers(cfg, { ...as, user: 'owner', list: () => text }), /not running as the worker/u);
  assert.match(endLeftovers({}, { ...as, list: () => text }), /not running as the worker/u);
  assert.deepEqual(killed, []);
  assert.match(endLeftovers(cfg, { ...as, list: () => null }), /could not be listed/u);
  assert.match(endLeftovers(cfg, { ...as, list: () => '' }), /could not be listed/u);
  assert.match(endLeftovers(cfg, { ...as, list: () => text }), /still running/u);
  killed.length = 0;
  let round = 0;
  assert.equal(endLeftovers(cfg, { ...as, list: () => (round++ ? '10 1 C:\\n\\node.exe' : text) }), null);
  assert.deepEqual(killed, [12, 13, 14]);
});

test('independent review and runtime copy are bound to HEAD', () => {
  const tree = 'a'.repeat(40);
  const hashes = Object.fromEntries(REVIEW_PATHS.map((p) => [p, p === 'tools/factory/isolation' ? tree : 'r'.repeat(40)]));
  const review = { verdict: 'pass', independent: true, reviewer: 'security reviewer', hashes };
  const fake = (files) => (cmd, args) => {
    const key = args.join(' ');
    return key in files ? { status: 0, stdout: files[key] } : { status: 128, stdout: '' };
  };
  const statusKey = `status --porcelain --untracked-files=all -- ${REVIEW_PATHS.join(' ')}`, tagKey = `ls-files -v -- ${REVIEW_PATHS.join(' ')}`;
  const base = { ...Object.fromEntries(Object.entries(hashes).map(([p, h]) => [`rev-parse HEAD:${p}`, `${h}\n`])), [statusKey]: '', [tagKey]: 'H a.mjs\n' };
  const passed = { ...base, 'show HEAD:docs/factory/isolation-review.json': JSON.stringify(review) };
  assert.match(reviewProblem('.', fake({ ...passed, [statusKey]: ' M tools/factory/isolation/launcher.mjs\n' })), /on disk differ/u);
  assert.match(reviewProblem('.', fake({ ...passed, [tagKey]: 'H a.mjs\nh b.mjs\n' })), /on disk differ/u);
  assert.match(reviewProblem('.', fake({ ...passed, [tagKey]: 'S b.mjs\n' })), /on disk differ/u);
  const { [statusKey]: _unread, ...unread } = passed;
  assert.match(reviewProblem('.', fake(unread)), /could not be compared/u);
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
    const facts = () => ({ ...goodFacts(), execute: [w.node], arguments: [`"${path.join(wroot, 'runtime', 'launcher.mjs')}"`] });
    const tree = 't'.repeat(40);
    let l2r = 'DISABLED';
    const run = (cmd, args) => {
      if (cmd === systemTool('fsutil.exe')) return { status: 0, stdout: `Local-to-local symbolic link evaluation is: ENABLED\nLocal-to-remote symbolic link evaluation is: ${l2r}\nRemote-to-local symbolic link evaluation is: DISABLED\nRemote-to-remote symbolic link evaluation is: DISABLED\n` };
      if (args[0] === 'hash-object') return { status: 0, stdout: `h-${path.basename(args.at(-1))}\n` };
      if (args[0] === 'rev-parse' && args[1].startsWith('HEAD:tools/factory/isolation/')) return { status: 0, stdout: `h-${path.basename(args[1])}\n` };
      if (args[0] === 'rev-parse' && args[1].startsWith('HEAD:')) return { status: 0, stdout: `${tree}\n` };
      if (args[0] === 'show') return { status: 0, stdout: JSON.stringify({ verdict: 'pass', independent: true, reviewer: 'r',
        hashes: Object.fromEntries(REVIEW_PATHS.map((p) => [p, tree])) }) };
      if (args[0] === 'status') return { status: 0, stdout: '' };
      if (args[0] === 'ls-files') return { status: 0, stdout: 'H x\n' };
      return { status: 1, stdout: '' };
    };
    let program = [];
    let agent = null;
    const status = () => isolationStatus({ stateDir: state, repo: tmp, now: NOW, run, facts, ciAgent: () => agent, programs: () => program });
    assert.match(status().problem, /no probe result/u);
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), JSON.stringify(goodProbe()));
    assert.equal(status().problem, null);
    agent = 'the CI agent running on this PC does not refuse factory branches';
    assert.match(status().problem, /does not refuse factory branches/u);
    agent = null;
    program = ['the Claude program is not the one the installer copied'];
    assert.match(status().problem, /not the one the installer copied/u);
    program = [];
    l2r = 'ENABLED';
    assert.match(status().problem, /local-to-remote .* enabled/u);
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), '{}');
    assert.equal(status().problems.length, 1, 'while links are open the outbox is not read, so its bad probe is not reported');
    fs.writeFileSync(path.join(wroot, 'outbox', 'probe.json'), JSON.stringify(goodProbe()));
    l2r = 'DISABLED';
    assert.match(isolationStatus({ stateDir: state, repo: tmp, now: NOW, run, facts: () => null }).problem, /could not be read/u);
  } finally { fs.rmSync(tmp, { recursive: true, force: true }); }
});

test('the running CI agent must say that it refuses factory branches; anything unknown is a problem', () => {
  const store = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-agent-'));
  try {
    const at = (ms) => new Date(NOW - ms).toISOString();
    const put = (name, value) => { fs.mkdirSync(path.join(store, path.dirname(name)), { recursive: true }); fs.writeFileSync(path.join(store, name), JSON.stringify(value)); };
    const beat = { pid: 4242, lastSeen: at(1000), fleetId: 'pc-1', refusesFactoryBranches: true };
    const fleet = (...agents) => put('fleet/agents.json', { updated: at(1000), agents: [{ id: 'pc-1', lastHeard: at(1000) }, ...agents] });
    const problem = (isAlive = () => true) => ciAgentProblem({ store, now: NOW, isAlive });
    assert.match(problem(), /no CI agent with a heartbeat/u);
    put('agents/local.json', beat);
    assert.match(problem(), /list of CI agents/u);
    fleet();
    assert.equal(problem(), null);
    assert.match(problem(() => false), /no CI agent with a heartbeat/u);
    for (const [change, reason] of [[{ lastSeen: at(6 * 60_000) }, /local\.json is old/u], [{ lastSeen: at(-3_600_000) }, /local\.json is old/u], [{ pid: 0 }, /no CI agent with a heartbeat/u],
      [{ refusesFactoryBranches: undefined }, /does not refuse/u], [{ refusesFactoryBranches: 'true' }, /does not refuse/u]]) {
      put('agents/local.json', { ...beat, ...change });
      assert.match(problem(), reason);
    }
    put('agents/local.json', beat);
    // Every agent on this PC counts, not only the one with the usual name; one whose program is gone does not.
    put('agents/second.json', { ...beat, pid: 77, refusesFactoryBranches: undefined });
    assert.match(problem(), /second\.json\) does not refuse/u);
    assert.equal(problem((pid) => pid !== 77), null);
    for (const text of ['{', '[]', '{}', JSON.stringify({ ...beat, pid: '77', refusesFactoryBranches: false })]) {
      fs.writeFileSync(path.join(store, 'agents', 'second.json'), text);
      assert.match(problem(), /second\.json cannot be read/u, text);
    }
    fs.rmSync(path.join(store, 'agents', 'second.json'));
    fleet({ id: 'pc-old', lastHeard: at(8 * 24 * 3_600_000) }, { id: 'pc-2', lastHeard: at(1000) });
    assert.match(problem(), /pc-2/u, 'a forgotten PC does not hide a live one behind it');
    fleet({ id: 'pc-2', lastHeard: at(3 * 24 * 3_600_000) });
    assert.match(problem(), /another PC runs a CI agent \(pc-2\)/u);
    fleet({ id: 'pc-2' });
    assert.match(problem(), /pc-2/u, 'an agent last heard at an unknown time counts');
    fleet({ id: 'pc-2', lastHeard: at(8 * 24 * 3_600_000) });
    assert.equal(problem(), null);
  } finally { fs.rmSync(store, { recursive: true, force: true }); }
});

test('the worker may change only .go files in the listed folders', () => {
  const at = 'internal/importer/nlog';
  const packages = packagesIn([`${at}/a.go`, `${at}/testdata/x.json`, 'internal/localci/trust.go', 'internal/importer/importer.go', ''].join('\0'));
  assert.deepEqual([...packages], [at, 'internal/localci', 'internal/importer']);
  assert.equal(outsidePolicy([`${at}/a.go`, `${at}/new_test.go`, 'docs/whatsnew/fragments/bl-11.json'], packages), null);
  for (const file of ['internal/importer/Nlog/a.go', `${at}/A.go`, `${at}/a.GO`, `${at}/a.go/b`, `${at}/../mel/x.go`, `${at}/a.s`, `${at}/new/a.go`, 'internal/importer/mel/a.go',
    'internal/importer/importer.go', 'internal/localci/trust.go', `${at}/a.go `, 'docs/whatsnew/fragments/x/y.json', 'docs/BACKLOG.md', 'go.mod', '']) {
    assert.equal(outsidePolicy([`${at}/a.go`, file], packages), file, file);
  }
  for (const name of ALLOWED_PACKAGES) assert.ok(fs.existsSync(new URL(`../../../internal/${name}`, import.meta.url)), name);
  for (const text of ['Fix `internal/importer/nlog` gaps', 'Fix internal\\importer\\nlog and `internal/importer/mel/mel.go`']) assert.equal(inScope(text), true, text);
  for (const text of ['Fix the importer', 'Fix `internal/importer`', 'Fix `internal/importer/importer.go`', 'Fix `internal/timeline`', ...['`internal/update`', 'internal\\masterkey', 'Internal/masterkey', '`web/src`', 'web\\src', '.github/x.yml',
    'the release workflow', '`src-tauri/main.rs`', 'scripts/x.ps1', 'installer signing', 'go.mod'].map((other) => `Fix \`internal/importer/nlog\` and ${other}`), undefined]) assert.equal(inScope(text), false, text);
});

test('Go code the worker leaves behind cannot start a program, write a file or open a connection', () => {
  const problem = (text, file = 'internal/importer/nlog/x.go') => goProblem(file, text);
  const good = '// Package nlog reads NLog files.\npackage nlog\n\n// why\nimport "fmt" // text\n\nimport (\n\t"strings"\n\n\t"golang.org/x/text/transform" // utf\n)\n\nvar a = 1\n\nfunc initial() {}\nfunc (x T) init() {}\n';
  assert.equal(problem(good), null);
  assert.equal(problem(good.replaceAll('\n', '\r\n')), null);
  for (const name of ['os', 'os/exec', 'net', 'net/http', 'syscall', 'unsafe', 'C', 'reflect', 'embed', 'plugin', 'testing', 'golang.org/x/sys/windows']) {
    assert.equal(problem(`package nlog\n\nimport "${name}"\n`), `it imports ${name}`);
    assert.equal(problem(`package nlog\n\nimport (\n\t"fmt"\n\t"${name}"\n)\n`), `it imports ${name}`);
  }
  assert.equal(problem('package nlog\n\nimport "testing"\n', 'x_test.go'), null);
  assert.equal(problem('package nlog\n\nimport "os"\n', 'x_test.go'), 'it imports os');
  // Every other way to write an import, or to hide one from a reader that goes line by line.
  for (const head of ['import . "os"', 'import x "os"', 'import _ "os"', 'import\t"os"', 'import `os`', 'import "\\x6fs"', 'import "fmt"; import "os"', 'import ("os")', 'import(\n"os"\n)', '/* */ import "os"',
    '/*\n*/\nimport "os"', 'import (\n"fmt"; "os"\n)', 'import (\n"fmt"\n); import "os"', 'import (\nx "os"\n)', 'import\n"os"', 'import (\n"fmt"', '; import "os"', '// a\u2028import "os"']) {
    assert.equal(problem(`package nlog\n${head}\n`), 'its head is not plain Go', head);
  }
  for (const text of ['', 'x\n', 'package nlog; import "os"\n', '\uFEFFpackage nlog\n', '/* a */ package nlog\n']) assert.equal(problem(text), 'its head is not plain Go', text);
  for (const line of ['//go:build never', '// +build never', '//go:linkname a b', '//go:cgo_import_dynamic a', '//go:generate x', 'var x = 1 //go:embed y']) assert.match(problem(`package nlog\n\nvar a = 1\n${line}\n`), /directive/u, line);
  assert.match(problem('//go:build never\n\npackage nlog\n'), /directive/u);
  for (const line of ['// a \u202E b', 'var x = "\u2066"', '// \u200B']) assert.match(problem(`package nlog\n\nvar a = 1\n${line}\n`), /invisible/u);
  for (const line of ['\tgo f()', '{ go f() }', 'case 1: go f()', '/* a */ go f()', 'x(); go(f)()', 'go/**/f()', 'time.AfterFunc(1, f)', 'wg.Go(f)', 'b.RunParallel(f)']) {
    assert.match(problem(`package nlog\n\nvar a = 1\n${line}\n`), /on the side/u, line);
  }
  assert.equal(problem('package nlog\n\n// we go on\nvar goal, cargo = 1, "go"\n'), null);
  for (const text of ['func init() {}', 'func  init () {}', 'func\ninit() {}', 'func /* a */ init() {}', 'func // a\ninit() {}', 'var a = 1; func init() {}']) assert.match(problem(`package nlog\n\n${text}\n`), /init function/u, text);
});

test('submit writes the request and wakes the task; job state never trusts a pid', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'iso-submit-'));
  try {
    const iso = { root: tmp };
    fs.mkdirSync(path.join(tmp, 'inbox'));
    const calls = [];
    const r = submit(iso, { jobId: 'probe.1', kind: 'probe' }, { run: (c, a) => { calls.push([c, ...a]); return { status: 0 }; } });
    assert.deepEqual(r, { jobId: 'probe.1', woke: true });
    assert.deepEqual(calls, [[systemTool('schtasks.exe'), '/Run', '/TN', '\\Unravis\\Unravis-Worker']]);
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
    credentialFill: () => 'protocol=https\nhost=github.com\n', ghStatus: () => 1,
    httpStatus: (url) => (url.endsWith('/healthz') ? 200 : 403), ...patch });
  const failing = (patch) => runChecks(cfg, io(patch)).filter((c) => !c.ok).map((c) => c.name);
  assert.deepEqual(failing({}), []);
  assert.deepEqual(failing({ readdir: (p) => { if (p === 'D:\\secret') return []; const e = new Error('x'); e.code = 'EPERM'; throw e; } }), ['cannot read D:\\secret']);
  assert.deepEqual(failing({ cmd: (argv) => (argv[1] === '/user' ? `"x","${worker.sid}"` : '"BUILTIN\\Administrators","Alias","S-1-5-32-544","Enabled group"') }), ['not an administrator, not elevated']);
  assert.deepEqual(failing({ env: { GH_TOKEN: 'x' } }), ['no owner credential or profile in the environment']);
  assert.deepEqual(failing({ env: { X: 'C:\\Users\\Owner\\.claude' } }), ['no owner credential or profile in the environment']);
  assert.deepEqual(failing({ credentialFill: () => 'username=a\npassword=b\n' }), ['no GitHub credential reachable through git']);
  assert.deepEqual(failing({ ghStatus: () => 0 }), ['gh is not signed in']);
  assert.deepEqual(failing({ httpStatus: () => 200 }), [DASHBOARD_CHECK]);
  assert.deepEqual(failing({ httpStatus: () => 403 }), [DASHBOARD_CHECK], 'some other program that refuses everything is not the page');
  assert.deepEqual(failing({ httpStatus: () => null }), [DASHBOARD_CHECK], 'a page that is not running proves nothing');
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
  assert.deepEqual(calls, [systemTool('sc.exe')]); // informational: only a query, nothing changed
  assert.match(hardeningInfo(() => ({ status: 1, stdout: '' }))[0], /unknown/u);
  assert.match(hardeningInfo(() => { throw new Error('x'); })[0], /unknown/u);
});

test('a folder on the system drive that is open to the worker and not closed means not isolated', () => {
  assert.deepEqual(staticProblems(goodFacts(), worker, runtimeDir), []);
  assert.match(staticProblems({ ...goodFacts(), open: ['C:\\new'] }, worker, runtimeDir).join(), /C:\\new is open to the worker/u);
  for (const open of [undefined, null]) assert.match(staticProblems({ ...goodFacts(), open }, worker, runtimeDir).join(), /could not be listed/u);
});

test('what the worker arranged outside its own folders is a problem, and so is not knowing', () => {
  const says = (change) => staticProblems({ ...goodFacts(), ...change }, worker, runtimeDir).join();
  assert.match(says({ createDeny: false }), /may create folders at the top/u);
  assert.match(says({ made: ['C:\\node_modules'] }), /made C:\\node_modules/u);
  assert.match(says({ tasks: ['\\Other'] }), /another scheduled task runs as the worker: \\Other/u);
  const { made, createDeny, tasks, ...older } = goodFacts();
  assert.equal(staticProblems(older, worker, runtimeDir).length, 3);
});

test('the real check reads this PC and answers', { skip: process.platform !== 'win32' }, () => {
  // An account every Windows has, and the task the factory may not have installed: the script must run to its end or say it could not.
  const script = STATIC_PS.replace("$t = Get-ScheduledTask -TaskPath $w.taskPath -TaskName $w.taskName", '$t = [pscustomobject]@{ Principal = @{}; Settings = @{}; Actions = @() }')
    .replace('Get-LocalUser -Name $w.account', "Get-LocalUser | Where-Object { $_.SID.Value -like '*-501' }");
  const facts = staticFacts({ account: 'Guest', root: 'C:\\UnravisWorker', denied: [os.tmpdir()] }, script);
  assert.ok(facts, 'the script failed');
  assert.match(facts.sid, /-501$/u);
  assert.equal(facts.createDeny, false);
  assert.ok(Array.isArray(facts.open) && Array.isArray(facts.made) && Array.isArray(facts.tasks) && facts.paths.length === 1);
});
