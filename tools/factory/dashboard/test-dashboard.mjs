// Offline tests for the Unravis Factory status page (tools/factory/dashboard). Fixtures only: no gh, no git, no PowerShell, no network.
// Five scenarios (healthy, stale source, source unavailable, interrupted release, gate in progress), the server's request checks, and
// a real interruption: a stub release process is killed while the collector and the HTTP server run, the panel goes STALE and then recovers.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';
import { SOURCES, createCollector, decisionRank, executorOf, harnessOf, healthOf, median, parseGateLog, rcWarning, workKindOf } from './collect.mjs';
import { EXIT_CHANGED, EXIT_PORT_IN_USE, createDashboard, headCommit, supervise } from './server.mjs';
import { EventEmitter } from 'node:events';
import { probeDashboard } from '../watchdog/lib/deps.mjs';
import { recoveryFor } from '../watchdog/lib/actions.mjs';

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
  write(path.join(factoryDir, 'status.json'), { generatedAt: iso(NOW - 4 * MIN), items: { total: 10, byStage: { implement: 3, review: 1, done: 6 }, blocked: [], stale: [{ item: 'old-one', stage: 'implement', days: 9 }] },
    usage: { freshness: 'current', observedAt: iso(NOW - 5 * MIN), source: 'runner-hub /api/usage', scope: 'hub lanes', fiveHourPct: 40, sevenDayPct: 60, fiveHourLane: 'a', sevenDayLane: 'b', limitFlag: null, lanes: { reported: 3, current: 3 } } });
  write(path.join(factoryDir, 'conductor.json'), { passTime: iso(NOW - 3 * MIN), seconds: 30, peakMemoryBytes: 100 * 1048576, overBudget: false, health: [] });
  const report = path.join(factoryDir, 'board', 'reports', 'report-2026-12-20T10.json');
  write(report, { schema: 1, delivery: { headline: 'Next rc.98: preparing', release: [['verified', 'Next release: 0.1.0-rc.98.']], priorities: [['unknown', 'Blackbox coverage: no reading yet.']], workers: [] } });
  fs.utimesSync(report, new Date(NOW - 20 * MIN), new Date(NOW - 20 * MIN));
  write(path.join(factoryDir, 'liveness.json'), { schema: 1, passAt: iso(NOW - 3 * MIN), state: 'success', status: 'written', paused: false });
  write(path.join(factoryDir, 'escalation.json'), { generatedAt: iso(NOW - 5 * MIN), open: [], unknown: [], deadRecords: 0 });
  write(path.join(factoryDir, 'watchdog.json'), { schema: 1, history: [{ id: 'hub', class: 'hub-unreachable', firstSeen: NOW - 9e6, closedAt: NOW - 8e6, escalations: 2, attempts: 0 }] });
  write(path.join(factoryDir, 'resource', 'state.json'), { ts: iso(NOW - 2 * MIN), level: 'ok', recommendedParallel: 6, cpuPct: 20, commitPct: 30 });
  const ciStore = path.join(root, 'ci'); const rcslotDir = path.join(root, 'rcslot'); fs.mkdirSync(rcslotDir, { recursive: true });
  write(path.join(ciStore, 'agents', 'local.json'), { name: 'local', state: 'ready', slots: 2, jobs: [], lastSeen: iso(NOW - 10_000), started: iso(NOW - 99 * MIN), pausedBy: '', buildHold: 'none' });
  write(path.join(roundsDir, 'r1.json'), { title: 'Waiting round', decisions: [{}, {}] });
  write(path.join(roundsDir, 'r2.json'), { title: 'Answered round', decisions: [] });
  write(path.join(roundsDir, 'r2.answers.json'), {});
  const runtimeDir = path.join(factoryDir, 'runtime');
  for (const [item, stage, updated, blockers] of [['item-a', 'implement', NOW - 9 * 24 * 60 * MIN, [{ id: 'B1', text: 'waits for the runner change', since: iso(NOW - 2e8), resolvedAt: null }]],
    ['item-b', 'discover', NOW - 60 * MIN, []], ['item-c', 'implement', NOW - 30 * MIN, []]]) write(path.join(runtimeDir, '.forge', item, 'state.json'), forgeState(item, stage, updated, blockers));
  write(path.join(factoryDir, 'closed.json'), { schema: 1, items: { 'item-c': { pr: 9, mergeSha: 'a'.repeat(40), mergedAt: iso(NOW - 20 * MIN), verifiedAt: iso(NOW - 10 * MIN) } } });
  const procs = over.procs ?? [
    { pid: 111, name: 'node.exe', started: iso(NOW - 50 * MIN), cmd: 'node D:\\x\\tools\\factory\\sweep\\sweep.mjs --token ghp_abcdefghijklmnopqrstuvwxyz0123456789', rss: 80 * 1048576, cpuSeconds: 12 },
    { pid: 112, name: 'unravis-ci.exe', started: iso(NOW - 600 * MIN), cmd: 'unravis-ci serve', rss: 40 * 1048576, cpuSeconds: 300 },
    { pid: 113, name: 'homestretch.exe', path: path.join(root, 'hs', 'homestretch.exe'), started: iso(NOW - 300 * MIN), cmd: 'homestretch.exe -port 50882 -print-link', rss: 30 * 1048576, cpuSeconds: 20 },
  ];
  const hsDir = path.join(root, 'hs');
  write(path.join(hsDir, 'homestretch.exe'), 'MZ\0\npath\tapi-audit-explorer/cmd/unravis-releases\nbuild\tvcs.revision=8c67a8c33deb4a79a80bf08b2f190b410b1e881a\nbuild\tvcs.time=2026-12-02T09:57:02Z\nbuild\tvcs.modified=false\n');
  const ctx = {
    hsDir, httpProbe: async () => ({ status: 401, auth: true }),
    now: () => NOW, factoryDir, releaseData, roundsDir, repo: 'o/r', gateLog: null, diskPath: 'D:\\', ciStore, rcslotDir,
    runtimeDir, closedFile: path.join(factoryDir, 'closed.json'), runtimeShas: async () => ({ head: 'abc123456', develop: 'abc123456' }),
    // The launcher's log names 50882; the process really listens on 63009 (the 19 Dec finding).
    listeningPorts: async (pids) => (pids.includes(113) ? [{ pid: 113, port: 63009, address: '127.0.0.1' }] : []),
    lockHeld: () => false, pidAlive: () => false,
    mem: () => ({ total: 64 * 2 ** 30, free: 30 * 2 ** 30 }), statfs: () => ({ free: 150 * 2 ** 30, total: 500 * 2 ** 30 }),
    git: async (args) => {
      const key = args.join(' ');
      if (key.startsWith('worktree list')) return 'worktree D:/main\nHEAD aaaaaaa1\nbranch refs/heads/master\n\nworktree D:/wt/a\nHEAD bbbbbbb2\nbranch refs/heads/claude/bl1210-dashboard\n\nworktree D:/wt/runtime\nHEAD ccccccc3\ndetached\n';
      if (key.startsWith('for-each-ref')) return `claude/bl1210-dashboard|${Math.floor((NOW - 20 * MIN) / 1000)}\nmaster|${Math.floor((NOW - 9e8) / 1000)}\n`;
      if (key === 'show origin/develop:docs/BACKLOG.md') return BACKLOG;
      if (key.startsWith('log -1 --format=%h|%ct origin/develop')) return `abc1234|${Math.floor((NOW - 30 * MIN) / 1000)}\n`;
      if (key.startsWith('log origin/develop -E --grep=BL-[0-9]')) return 'BL-2: build the second thing\nMerge pull request #9 BL-12 \n';
      if (key === 'diff --name-only origin/develop...claude/bl1210-dashboard') return 'tools/factory/dashboard/home.js\ndocs/BACKLOG.md\n';
      if (key.startsWith('show origin/develop:docs/factory/reservations.json')) return JSON.stringify({ schema: 1, reservations: [{ package: 'ext-a', executor: 'external', items: ['BL-1'], expiresAt: '2027-01-01' }] });
      throw new Error('unexpected git ' + key);
    },
    gh: async (args) => ghStub(args),
    listProcesses: async () => procs,
    developFetchedAt: async () => NOW - 5 * MIN,
    listTasks: async () => [{ name: 'Unravis-FactoryWatchdog', state: 'Ready', lastRun: iso(NOW - 6 * MIN), lastResult: 0, nextRun: iso(NOW + 4 * MIN) },
      { name: 'Unravis rc slot', state: 'Disabled', lastRun: iso(NOW - 9 * 24 * 60 * MIN), lastResult: 1, nextRun: iso(NOW + 60 * MIN) }],
    ...over.ctx,
  };
  return { ctx, root, factoryDir, releaseData, roundsDir };
}
// A work item state in the format tools/factory/lib/state.mjs validates.
function forgeState(item, stage, updated, blockers) {
  const order = ['discover', 'prototype', 'clarify', 'spec', 'plan', 'implement', 'review', 'merge'];
  const at = iso(updated);
  return { schema: 1, item, title: `Title of ${item}`, stage,
    stages: Object.fromEntries(order.map((s) => [s, { status: s === stage ? 'active' : order.indexOf(s) < order.indexOf(stage) ? 'skipped' : 'pending', gates: [], updatedAt: at }])),
    handoff: null, blockers, decisions: [], history: [{ at, event: 'initialized', stage: 'discover', detail: `Title of ${item}` }] };
}
// A small backlog in the real format: two Must (one ticked, one open and built), one Should open, one deferred Must, one blocked Must.
const BACKLOG = ['# Backlog', '## Planned now',
  '- [x] **BL-1** [Must, ui] First thing.', '- [ ] **BL-2** [Must, ui, rc.9] Second thing.; Moved: rc.7 -> rc.8; not merged at the rc.7 freeze; Moved: rc.8 -> rc.9; not merged at the rc.8 freeze', '- [ ] **BL-3** [Must, ci] Third thing, blocked on the runner change.', '- [ ] **BL-7** [Must, security] Urgent thing, last in the file.',
  '- [ ] **BL-4** [Should] Nice to have.', '- [~] **BL-5** [Should] Half done.', '## Backlog (deferred)', '- [ ] **BL-6** [Must] Needs a collector.'].join('\n');
const PRS = [{ number: 7, title: 'A change', headRefName: 'b', baseRefName: 'master', isDraft: false, updatedAt: iso(NOW - MIN), author: { login: 'me' }, reviewDecision: '',
  statusCheckRollup: [{ name: 'build', status: 'COMPLETED', conclusion: 'SUCCESS' }, { name: 'linux-gates', status: 'COMPLETED', conclusion: 'FAILURE' }] },
{ number: 8, title: 'Other harness', headRefName: 'codex/x', baseRefName: 'develop', isDraft: false, updatedAt: iso(NOW - MIN), author: { login: 'me' }, reviewDecision: 'REVIEW_REQUIRED',
  statusCheckRollup: [{ name: 'fast-build', status: 'IN_PROGRESS', conclusion: '' }] }];
let ghOverride = {};
function ghStub(args) {
  const key = args.slice(0, 2).join(' ');
  if (ghOverride[key]) return ghOverride[key](args);
  if (key === 'pr list') return JSON.stringify(PRS);
  if (key === 'release list') return JSON.stringify([{ tagName: 'v0.1.0-rc.9', publishedAt: iso(NOW - 90 * MIN), isPrerelease: true, isDraft: false }, { tagName: 'v0.1.0-rc.8', publishedAt: iso(NOW - 900 * MIN), isPrerelease: true, isDraft: false }]);
  if (args[0] === 'api' && /compare\/v0\.1\.0-rc\.9\.\.\.develop$/u.test(args[1])) return '4\n';
  if (key === 'run list') return JSON.stringify([{ conclusion: 'success', status: 'completed', headSha: 'deadbeefcafe', createdAt: iso(NOW - 20 * MIN) }]);
  throw new Error('unexpected gh ' + args.join(' '));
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

// 1b. BL-1224, operational data for the drill-downs: items per stage, the Home Stretch port, release-holding rounds, stuck records, item refs.
{
  const f = fixture();
  write(path.join(f.roundsDir, 'r3.json'), { title: 'Holds the rc', project: 'unravis', holdsRelease: true, decisions: [{ title: 'Ship without BL-105?' }] });
  write(path.join(f.roundsDir, 'r3.html'), '<!doctype html><title>round r3</title>');
  touch(path.join(f.roundsDir, 'r3.json'), NOW - 60 * MIN); touch(path.join(f.roundsDir, 'r1.json'), NOW - 3 * 24 * 60 * MIN);
  const store = f.ctx.ciStore;
  write(path.join(store, 'queue', 'running', 'q-20261218-170000-1-a.json'), { id: 'q-20261218-170000-1-a', kind: 'pr', number: 5, base: 'develop', workflow: 'fast-gate.yml', sha: 'abcdef12', claimedAt: iso(NOW - 10 * MIN) });
  write(path.join(store, 'queue', 'progress', 'q-20261218-170000-1-a.json'), { request: 'q-20261218-170000-1-a', jobs: [{ key: 'go', label: 'go', status: 'running', start: iso(NOW - 8 * MIN) }] });
  write(path.join(store, 'queue', 'progress', 'q-20261126-095235-184-000d8b.json'), { request: 'q-20261126-095235-184-000d8b', jobs: [{ key: 'linux-gates', label: 'linux-gates', status: 'running', start: iso(NOW - 23 * 24 * 60 * MIN) }] });
  const snap = await run(f.ctx);
  const st = panel(snap, 'stages');
  assert.equal(st.status, 'OK', st.reason);
  assert.deepEqual(st.data.counts, { Build: 1, Discover: 1, Done: 1 }, 'closed.json moves a merged item to Done (the sweep rule)');
  const a = st.data.items.find((i) => i.item === 'item-a');
  assert.equal(a.group, 'Build'); assert.equal(a.idleDays, 9); assert.equal(a.blockers[0].text, 'waits for the runner change');
  assert.ok(snap.failures.some((x) => x.panel === 'stages' && x.ref === 'item-a'), 'a blocked item is listed with its own ref');
  const hs = panel(snap, 'homestretch');
  assert.equal(hs.data.url, 'http://127.0.0.1:63009/', 'the link is the port the process listens on, not the launcher\'s 50882');
  assert.ok(!JSON.stringify(hs).includes('?t='), 'no session code');
  const open = panel(snap, 'decisions').data.open;
  assert.deepEqual(open.map((o) => o.round), ['r3', 'r1'], 'a release-holding round comes first even when it waits less');
  assert.equal(open[0].holdsRelease, true); assert.equal(open[1].holdsRelease, false, 'never inferred');
  assert.deepEqual(open[0].asks, ['Ship without BL-105?']); assert.equal(open[0].page, true); assert.equal(open[1].page, false);
  assert.equal(open[1].project, null, 'a round without "project" says none; never guessed from the title');
  assert.equal(open[0].detail[0].title, 'Ship without BL-105?');
  // Projects (framework 1.3): holding the release or blocking Unravis, Unravis, its factory, other projects, not recorded. Another
  // project's or an unrecorded round never holds this release, even when its file says so.
  assert.deepEqual([{ holdsRelease: true, project: 'unravis' }, { project: 'Unravis' }, { project: 'Home Stretch' }, { project: 'home-stretch' }, { project: 'project-x' }, { project: null }, { project: 'unclassified' },
    { holdsRelease: true, project: 'project-y' }, { holdsRelease: true, project: null }, { blocksUnravis: true, project: 'factory' }].map(decisionRank), [0, 1, 2, 2, 3, 4, 4, 3, 4, 0]);
  write(path.join(f.roundsDir, 'r4.json'), { title: 'Unravis question', project: 'unravis', decisions: [{ title: 'Q', question: 'Which?', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], recommendation: { optionIds: ['b'] } }] });
  touch(path.join(f.roundsDir, 'r4.json'), NOW - 10 * MIN);
  write(path.join(f.roundsDir, 'r5.json'), { title: 'Other project', project: 'project-x', decisions: [{}] });
  touch(path.join(f.roundsDir, 'r5.json'), NOW - 9 * 24 * 60 * MIN);
  const dp = panel(await run(f.ctx), 'decisions'); const ranked = dp.data.open;
  assert.deepEqual(ranked.map((o) => o.round), ['r3', 'r4', 'r5', 'r1'], 'Unravis rounds first, another project next, a round without a project last');
  assert.equal(dp.data.own, 2, 'only the two Unravis rounds are this page\'s own'); assert.equal(dp.data.others, 2);
  assert.match(dp.summary, /^2 Unravis round\(s\) waiting for an answer, 1 holding a release; 2 from other projects or not classified, not counted$/u);
  assert.deepEqual(ranked[1].detail[0], { title: 'Q', question: 'Which?', options: ['A', 'B'], rec: ['B'] });
  // Work kind: from the files a recently committed branch changes, never from its name.
  assert.equal(panel(snap, 'claims').data.worktrees[0].kind, 'enablement');
  assert.equal(workKindOf(['internal/timeline/x.go', 'tools/ci/a.mjs']), 'product'); assert.equal(workKindOf(['cmd/homestretch/main.go']), 'enablement');
  assert.equal(workKindOf(['docs/BACKLOG.md']), 'unclassified'); assert.equal(workKindOf(['web/src/App.svelte']), 'product'); assert.equal(workKindOf([]), 'unclassified');
  // The full blocked Must list, not the first 20 open items.
  assert.deepEqual(panel(snap, 'backlog').data.mustBlocked.map((i) => i.id), ['BL-3']);
  // Release gates: what refuses a release, each with its state and the script that reads it.
  const gates = Object.fromEntries(panel(snap, 'rc').data.gates.map((g) => [g.id, g]));
  assert.deepEqual(Object.keys(gates), ['github-ci', 'slot-version', 'auto', 'slot', 'hold', 'packet']);
  assert.equal(gates['github-ci'].state, 'pass'); assert.match(gates['github-ci'].source, /Invoke-RcSlot\.ps1 step 4/);
  assert.equal(gates.auto.state, 'fail'); assert.equal(gates.slot.state, 'fail', 'the rc slot task is Disabled'); assert.equal(gates.hold.state, 'pass'); assert.equal(gates.packet.state, 'pass');
  write(path.join(f.ctx.ciStore, 'holds.json'), { version: 1, holds: [{ id: 'h1', project: 'all', reason: 'freeze for the demo', start: iso(NOW - MIN), end: iso(NOW + 60 * MIN) },
    { id: 'h2', project: 'unravis', reason: 'lifted', start: iso(NOW - MIN), end: iso(NOW + 60 * MIN), liftedAt: iso(NOW) }, { id: 'h3', project: 'other', reason: 'not ours', start: iso(NOW - MIN), end: iso(NOW + MIN) }] });
  const held = panel(await run(f.ctx), 'rc').data;
  assert.equal(held.gates.find((g) => g.id === 'hold').state, 'fail'); assert.deepEqual(held.holds.map((h) => h.id), ['h1'], 'a lifted hold and another project\'s hold do not count');
  write(path.join(f.ctx.ciStore, 'holds.json'), '{broken');
  assert.equal(panel(await run(f.ctx), 'rc').data.gates.find((g) => g.id === 'hold').state, 'unknown', 'an unreadable holds file proves nothing');
  fs.rmSync(path.join(f.ctx.ciStore, 'holds.json'));
  // RECOVERY-AUDIT F10: the slot's own outcome and the watchdog's release-stalled episodes decide health before any "ready to cut" wording.
  const statusFile = path.join(f.ctx.rcslotDir, 'status.json'); const escFile = path.join(f.factoryDir, 'escalation.json');
  assert.equal(panel(await run(f.ctx), 'rc').data.slotCheck.state, 'unknown', 'no status.json: unknown, not pass');
  write(statusFile, { at: iso(NOW - 30 * MIN), outcome: 'failed', reason: 'promote refused: pre-flight check failed', repeats: 4, since: iso(NOW - 8 * 60 * MIN) });
  let failing = panel(await run(f.ctx), 'rc');
  assert.equal(failing.data.slotCheck.state, 'fail'); assert.match(failing.data.readiness, /not ready: rc slot last said failed 4 times/); assert.notEqual(failing.health, 'healthy');
  write(statusFile, { at: iso(NOW - 30 * MIN), outcome: 'skipped', reason: 'waiting' });
  write(escFile, { generatedAt: iso(NOW - 5 * MIN), unknown: [], deadRecords: 0, open: [{ id: 'rcstall:age', class: 'release-stalled', since: iso(NOW - 60 * MIN), evidence: ['cause class: recoverable', 'v0.1.0-rc.97 was cut 20 h ago'], suggestedAction: 'read rc-slot.log', escalations: 1, attempts: 0 }] });
  failing = panel(await run(f.ctx), 'rc');
  assert.equal(failing.health, 'failed'); assert.match(failing.data.readiness, /^RELEASE STALLED \(1 watchdog episode\(s\): rcstall:age\)/); assert.equal(failing.data.slotCheck.state, 'fail');
  write(statusFile, { at: iso(NOW - 30 * MIN), outcome: 'released', reason: 'rc cut' });
  write(escFile, { generatedAt: iso(NOW - 5 * MIN), open: [], unknown: [], deadRecords: 0 });
  assert.equal(panel(await run(f.ctx), 'rc').data.slotCheck.state, 'pass');
  write(escFile, { generatedAt: iso(NOW - 45 * MIN), open: [], unknown: [], deadRecords: 0 });
  assert.equal(panel(await run(f.ctx), 'rc').data.slotCheck.state, 'unknown', 'a stale escalation.json proves no episode is absent');
  fs.rmSync(escFile); assert.equal(panel(await run(f.ctx), 'rc').data.slotCheck.state, 'unknown');
  write(escFile, { generatedAt: iso(NOW - 5 * MIN), open: [], unknown: [], deadRecords: 0 }); fs.rmSync(statusFile);
  const ci = panel(snap, 'ci').data;
  assert.equal(ci.slowestJobs.filter((j) => j.status === 'running').length, 1, 'only the job of a running request counts as running');
  assert.equal(ci.stuckRecords.length, 1); assert.equal(ci.stuckRecords[0].job, 'linux-gates'); assert.equal(ci.stuckRecords[0].days, 23);
  assert.ok(snap.failures.some((x) => x.ref === 'stuck-records' && x.label === 'stale'));
  assert.ok(snap.failures.some((x) => x.panel === 'prs' && x.ref === '#7'));
  // A fetch that did not move the checkout: the items are older than the fetch time, so the panel says stale with both commits.
  const lag = fixture(); lag.ctx.runtimeShas = async () => ({ head: 'aaa111222', develop: 'bbb333444' });
  const old = panel(await run(lag.ctx), 'stages');
  assert.equal(old.health, 'stale'); assert.match(old.summary, /checkout is at aaa111222 but develop was fetched at bbb333444/);
  // No Home Stretch process: said plainly, no link.
  const g = fixture({ procs: [] });
  const none = panel(await run(g.ctx), 'homestretch');
  assert.equal(none.data.url, null); assert.equal(none.health, 'blocked'); assert.match(none.summary, /not running/);
  // The round page route serves only a built round page from the rounds folder.
  const dash = createDashboard({ ctx: f.ctx, collector: async () => snap, stamp: () => 'x', sameAccount: async () => true });
  const { port } = await dash.listen(0);
  const get = (p) => new Promise((resolve) => http.get({ host: '127.0.0.1', port, path: p, headers: { Host: `127.0.0.1:${port}` } }, (res) => { let b = ''; res.on('data', (c) => { b += c; }); res.on('end', () => resolve({ status: res.statusCode, body: b, csp: res.headers['content-security-policy'] })); }));
  const page = await get('/round/r3'); assert.equal(page.status, 200); assert.match(page.body, /round r3/); assert.match(page.csp, /connect-src 'none'/);
  assert.equal((await get('/round/r1')).status, 404, 'no page built');
  assert.equal((await get('/round/..%2Fx')).status, 404);
  await dash.close();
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
  for (const id of ['watchdog', 'conductor', 'prs', 'rc']) { assert.equal(panel(snap, id).status, 'UNAVAILABLE', id); assert.equal(panel(snap, id).data, null); assert.equal(panel(snap, id).asOf, null); }
  assert.match(panel(snap, 'prs').reason, /gh unavailable/);
  assert.match(panel(snap, 'conductor').reason, /not valid JSON/);
  assert.equal(snap.failures.filter((x) => x.severity === 'unavailable').length, 4);
  assert.ok(snap.failures.filter((x) => x.severity === 'unavailable').every((x) => x.label === 'unavailable' && x.source && x.asOf === null), 'an unreadable source is labelled unavailable, with its source');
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
  f.ctx.gh = async (a) => { if (a[0] === 'pr') calls += 1; if (broken) throw new Error('network is unreachable'); return base(a); };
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
  const dash = createDashboard({ ctx: f.ctx, sameAccount: async () => true });
  const address = await dash.listen(0);
  assert.equal(address.address, '127.0.0.1');
  const get = (pathname, { method = 'GET', headers = {} } = {}) => new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: address.port, path: pathname, method, headers: { Host: `127.0.0.1:${address.port}`, ...headers } }, (res) => {
      let body = ''; res.on('data', (c) => { body += c; }); res.on('end', () => resolve({ status: res.statusCode, body, headers: res.headers }));
    });
    req.on('error', reject); req.end();
  });
  const page = await get('/status'); assert.equal(page.status, 200); assert.match(page.body, /Unravis Factory status/);
  assert.ok(!/innerHTML/.test(page.body), 'the status page never writes data as HTML');
  // The home page escapes every value it writes as HTML (test-home.mjs feeds it hostile text); its policy runs no inline script at all.
  const home = await get('/'); assert.equal(home.status, 200); assert.match(home.body, /<script src="\/home\.js" defer>/);
  assert.match(home.headers['content-security-policy'], /script-src 'self';/); assert.doesNotMatch(home.headers['content-security-policy'], /unsafe-inline'; connect/);
  assert.ok(!/<script>/.test(home.body), 'no inline script on the home page');
  assert.equal((await get('/home.js')).status, 200);
  assert.equal((await get('/fonts/font-plex-sans-400.woff2')).headers['content-type'], 'font/woff2');
  assert.equal((await get('/fonts/..%2Fserver.mjs')).status, 404); assert.equal((await get('/fonts/font-inter.woff2')).status, 404);
  const api = await get('/api/snapshot'); assert.equal(api.status, 200); assert.equal(JSON.parse(api.body).panels.length, SOURCES.length);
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
  const start = () => spawn(process.execPath, [stubFile, f.releaseData], { windowsHide: true, stdio: 'ignore' });
  // A busy PC starts the stub, or runs its next beat, seconds late: read again until the panel says so, instead of after a fixed wait.
  const until = async (read, status, why) => {
    const deadline = Date.now() + 60_000;
    for (;;) {
      const p = panel(await read(), 'release');
      if (p.status === status || Date.now() > deadline) { assert.equal(p.status, status, why); return p; }
      await new Promise((r) => setTimeout(r, 200));
    }
  };
  const exited = (child) => new Promise((resolve) => { if (child.exitCode !== null) resolve(); else child.once('exit', resolve); });
  const dash = createDashboard({ ctx, sameAccount: async () => true });
  const address = await dash.listen(0);
  const viaHttp = () => new Promise((resolve, reject) => {
    // The server caches for 4 s; take the collector straight from a fresh dashboard call by asking the collector, then confirm the page route works.
    http.get({ host: '127.0.0.1', port: address.port, path: '/api/snapshot', headers: { Host: `127.0.0.1:${address.port}` } }, (res) => { let b = ''; res.on('data', (c) => { b += c; }); res.on('end', () => resolve(JSON.parse(b))); }).on('error', reject);
  });
  let child = start();
  const collect = createCollector(ctx);
  const runs = async () => { const all = await collect(); return panel(all, 'release').data?.verdict === 'running' ? all : { panels: [{ id: 'release', status: 'not running yet' }] }; };
  let p = await until(runs, 'OK', 'a running release shows');
  assert.equal(p.data.verdict, 'running'); assert.equal(p.data.lockHolder.alive, true);
  await until(viaHttp, 'OK');
  child.kill(); await exited(child);
  p = await until(collect, 'STALE', 'a dead heartbeat turns the panel STALE'); assert.equal(p.data.verdict, 'INTERRUPTED'); assert.equal(p.data.lockHolder.alive, false);
  await until(viaHttp, 'STALE', 'and so does the page the browser reads');   // the server keeps its own snapshot for 4 s
  child = start();
  p = await until(runs, 'OK', 'a restarted release recovers the panel'); assert.equal(p.data.verdict, 'running');
  await until(viaHttp, 'OK');
  child.kill(); await exited(child);
  await dash.close();
}

// 9. Delivery views (BL-1210 visibility): scope, jobs and packets, Home Stretch CI, release readiness and next rc, AI usage, and the
//    five labels. Every number below is derived from the fixture files and stubbed git/gh answers, nothing else.
{
  // The one label rule.
  assert.equal(healthOf({ status: 'UNAVAILABLE', level: 'ok', health: 'healthy' }), 'unavailable');
  assert.equal(healthOf({ status: 'STALE', level: 'ok', health: 'healthy' }), 'stale');
  assert.equal(healthOf({ status: 'OK', level: 'ok', health: 'blocked' }), 'blocked');
  assert.equal(healthOf({ status: 'OK', level: 'bad' }), 'failed');
  assert.equal(healthOf({ status: 'OK', level: 'warn' }), 'blocked');
  assert.equal(healthOf({ status: 'OK', level: 'idle' }), 'healthy');
  assert.equal(harnessOf('codex/thing'), 'codex'); assert.equal(harnessOf('main'), 'other');
  assert.equal(median([3, 1, 2]), 2); assert.equal(median([1, 2, 3, 4]), 2.5); assert.equal(median([]), null);

  const f = fixture();
  // Jobs: one passed 30 min ago, one failed, one running with a fresh heartbeat, one silent for 10 min, one abandoned weeks ago.
  const job = (id, extra) => { write(path.join(f.factoryDir, 'jobs', id, 'job.json'), { schema: 1, id, heartbeatMs: 10_000 }); for (const [k, v] of Object.entries(extra)) write(path.join(f.factoryDir, 'jobs', id, k), v); };
  job('passed-one', { 'done.json': { status: 'passed', startedAt: iso(NOW - 75 * MIN), finishedAt: iso(NOW - 30 * MIN) } });
  job('failed-one', { 'done.json': { status: 'failed', startedAt: iso(NOW - 20 * MIN), finishedAt: iso(NOW - 10 * MIN) } });
  job('live-one', { 'heartbeat.json': { at: iso(NOW - 5_000) } });
  job('silent-one', { 'heartbeat.json': { at: iso(NOW - 10 * MIN) } });
  job('ancient-one', { 'heartbeat.json': { at: iso(NOW - 30 * 24 * 60 * MIN) } });
  // Packets: one escalated, one waiting for the owner, one completed long ago (hidden), one rc packet in progress.
  const packet = (id, steps, progress) => { write(path.join(f.factoryDir, 'packets', id, 'packet.json'), { schema: 1, id, title: id, steps }); write(path.join(f.factoryDir, 'packets', id, 'progress.json'), progress); };
  packet('stuck', [{ name: 'build', needs: 'machine', requires: ['docker'] }], { steps: { build: { status: 'escalated', reason: 'failed 3 times' } } });
  packet('ask-owner', [{ name: 'a', needs: 'machine' }, { name: 'b', needs: 'owner' }], { steps: { a: { status: 'done' }, b: { status: 'pending' } } });
  packet('refused-fresh', [{ name: 'promote', needs: 'machine' }], { supersededAt: iso(NOW - 30 * MIN), superseded: { by: 'factory', step: 'promote', exitCode: 7, tail: 'completeness check failed' }, steps: { promote: { status: 'refused' } } });
  packet('refused-old', [{ name: 'promote', needs: 'machine' }], { supersededAt: iso(NOW - 3 * 24 * 60 * MIN), superseded: { by: 'factory', step: 'promote', exitCode: 7, tail: 'x' }, steps: { promote: { status: 'refused' } } });
  packet('old-done', [{ name: 'a', needs: 'machine' }], { completedAt: iso(NOW - 3 * 24 * 60 * MIN), steps: { a: { status: 'done' } } });
  write(path.join(f.factoryDir, 'packets', 'rc-0-1-0-rc-10-abcdef1', 'packet.json'), { schema: 1, id: 'rc-0-1-0-rc-10-abcdef1', rcCadence: { version: '0.1.0-rc.10', sha: 'abcdef1234' }, steps: [{ name: 'snapshot', needs: 'machine' }, { name: 'promote', needs: 'machine' }] });
  write(path.join(f.factoryDir, 'packets', 'rc-0-1-0-rc-10-abcdef1', 'progress.json'), { steps: { snapshot: { status: 'done' }, promote: { status: 'running' } } });
  // Home Stretch: one running PR item, one queued push, finished items in the last day (develop fast-gate red, ci green), one too old.
  const q = (sub, rec) => write(path.join(f.root, 'ci', 'queue', sub, `${rec.id}.json`), rec);
  const qid = (minsAgo, n) => { const d = new Date(NOW - minsAgo * MIN); const p = (x) => String(x).padStart(2, '0'); return `q-${d.getUTCFullYear()}${p(d.getUTCMonth() + 1)}${p(d.getUTCDate())}-${p(d.getUTCHours())}${p(d.getUTCMinutes())}${p(d.getUTCSeconds())}-000-${n}`; };
  q('running', { id: qid(12, 'r1'), kind: 'pr', number: 42, base: 'develop', ref: 'claude/x', sha: '1234567890', workflow: 'fast-gate.yml', enqueuedAt: iso(NOW - 12 * MIN), claimedAt: iso(NOW - 11 * MIN) });
  q('queued', { id: qid(5, 'q1'), kind: 'push', ref: 'develop', sha: 'abcdef0123', workflow: 'ci.yml', enqueuedAt: iso(NOW - 5 * MIN) });
  const fin = (minsAgo, n, workflow, conclusion, waitMin, runMin, extra = {}) => q('done', { id: qid(minsAgo + runMin + waitMin, n), kind: 'push', ref: 'develop', sha: `sha${n}aaaaa`, workflow, conclusion,
    enqueuedAt: iso(NOW - (minsAgo + runMin + waitMin) * MIN), claimedAt: iso(NOW - (minsAgo + runMin) * MIN), finishedAt: iso(NOW - minsAgo * MIN), ...extra });
  fin(30, 'a', 'fast-gate.yml', 'failure', 4, 20, { reason: 'job ci-tools, step 9: 1 failed' });
  fin(90, 'b', 'fast-gate.yml', 'success', 2, 18);
  fin(60, 'c', 'ci.yml', 'success', 10, 40);
  fin(70, 'd', 'ci.yml', 'superseded', 0, 0);
  fin(3 * 24 * 60, 'e', 'ci.yml', 'failure', 1, 1);
  write(path.join(f.root, 'ci', 'queue', 'progress', 'p.json'), { request: qid(12, 'r1'), jobs: [{ label: 'go-tests (1/4)', status: 'success', start: iso(NOW - 40 * MIN), end: iso(NOW - 10 * MIN) }, { label: 'lint', status: 'skipped', start: iso(NOW), end: iso(NOW) }, { label: 'web', status: 'running', start: iso(NOW - 3 * MIN), end: '0001-01-01T00:00:00Z' }] });
  f.ctx.listTasks = async () => [{ name: 'Unravis rc slot', state: 'Disabled', lastRun: iso(NOW - 9 * 24 * 60 * MIN), lastResult: 1, nextRun: iso(NOW + 60 * MIN) },
    { name: 'Homestretch-AutoRedeploy', state: 'Running', lastRun: iso(NOW - 2 * MIN), lastResult: 2147946720, nextRun: iso(NOW + 3 * MIN) }];
  let snap = await run(f.ctx);

  const b = panel(snap, 'backlog');
  assert.equal(b.status, 'OK'); assert.equal(b.health, 'healthy');
  assert.deepEqual(b.data.tally.Must, { total: 5, done: 1, partial: 0, open: 4, built: 1, deferred: 1, blocked: 1 });
  assert.deepEqual(b.data.tally.Should, { total: 2, done: 0, partial: 1, open: 1, built: 0, deferred: 0, blocked: 0 });
  assert.deepEqual(b.data.open.Must.map((i) => i.id), ['BL-7', 'BL-3', 'BL-2'], 'remaining work first, the most urgent tier first whatever its place in the file (BL-1269), built items after, deferred items left out');
  assert.equal(b.data.open.Must[0].tier, 1);
  assert.equal(b.data.open.Must[1].health, 'blocked'); assert.equal(b.data.open.Must[2].built, true);
  assert.ok(snap.failures.some((x) => x.panel === 'backlog' && x.label === 'blocked'));
  // Ageing and repeated deferrals for the drill-down: original rc kept, moves counted, never counted as done.
  assert.deepEqual(b.data.deferrals.map((d) => [d.id, d.moved, d.since, d.now]), [['BL-2', 2, 'rc.7', 'rc.9']]);
  assert.deepEqual(b.data.deferralCounts, { total: 1, repeat: 1, must: 1 });

  const w = panel(snap, 'work');
  const jobBy = Object.fromEntries(w.data.jobs.map((j) => [j.id, j]));
  assert.equal(jobBy['passed-one'].health, 'healthy'); assert.equal(jobBy['passed-one'].minutes, 45);
  assert.equal(jobBy['failed-one'].health, 'failed'); assert.equal(jobBy['live-one'].state, 'running');
  assert.equal(jobBy['silent-one'].health, 'stale', 'a job whose heartbeat stopped is stale, not running');
  assert.equal(jobBy['ancient-one'], undefined); assert.equal(w.data.abandoned, 1);
  const packBy = Object.fromEntries(w.data.packets.map((p) => [p.id, p]));
  assert.equal(packBy.stuck.health, 'failed'); assert.deepEqual(packBy.stuck.requires, ['docker']);
  assert.equal(packBy['ask-owner'].health, 'blocked'); assert.equal(packBy['ask-owner'].step, 'b'); assert.equal(packBy['ask-owner'].needs, 'owner');
  assert.equal(packBy['old-done'], undefined, 'a packet completed days ago is history');
  assert.equal(packBy['refused-fresh'].status, 'superseded', 'a refused rc packet says what happened, not healthy or pending');
  assert.equal(packBy['refused-fresh'].health, 'blocked'); assert.match(packBy['refused-fresh'].reason, /promote refused with exit 7: completeness check failed/u);
  assert.equal(packBy['refused-old'], undefined, 'a superseded packet a day old is history');
  assert.equal(w.level, 'bad'); assert.equal(w.health, 'failed');

  const c = panel(snap, 'ci');
  assert.equal(c.status, 'OK'); assert.equal(c.asOf, NOW - 10_000, 'as of the agent record');
  assert.equal(c.data.running[0].what, 'pr 42 into develop'); assert.equal(c.data.running[0].minutes, 11);
  assert.equal(c.data.queued[0].minutes, 5);
  const fg = c.data.workflows.find((x) => x.workflow === 'fast-gate.yml');
  assert.deepEqual([fg.runs, fg.success, fg.failure, fg.medianWaitMin, fg.medianRunMin, fg.longestRunMin], [2, 1, 1, 3, 19, 20]);
  assert.equal(c.data.workflows.find((x) => x.workflow === 'ci.yml').runs, 2, 'the item from 3 days ago is outside the 24 h window');
  assert.equal(c.data.develop.find((x) => x.workflow === 'fast-gate.yml').conclusion, 'failure');
  assert.equal(c.data.develop.find((x) => x.workflow === 'ci.yml').conclusion, 'success', 'a superseded item is not a result');
  assert.equal(c.health, 'failed'); assert.match(c.summary, /develop RED on fast-gate\.yml/);
  assert.deepEqual(c.data.slowestJobs.map((j) => j.job), ['go-tests (1/4)', 'web'], 'skipped jobs are not durations');

  const r = panel(snap, 'rc');
  assert.equal(r.data.latest.tag, 'v0.1.0-rc.9'); assert.equal(r.data.ahead, 4); assert.equal(r.data.auto.enabled, false);
  assert.match(r.data.next, /^not scheduled: automatic release is OFF \(rc-auto\.json does not exist; task "Unravis rc slot" is Disabled\)/);
  assert.equal(r.data.nextAt, null, 'no time is shown when nothing would act');
  assert.match(r.data.readiness, /rc packet rc-0-1-0-rc-10-abcdef1 in progress \(step promote, running\)/);
  // The tasks panel: the disabled rc slot's old failure is history; a refused trigger because the last run never ended is blocked.
  const t = Object.fromEntries(panel(snap, 'tasks').data.rows.map((x) => [x.name, x]));
  assert.equal(t['Unravis rc slot'].health, 'healthy'); assert.match(t['Unravis rc slot'].meaning, /^disabled; last result 1/);
  assert.equal(t['Homestretch-AutoRedeploy'].health, 'blocked'); assert.match(t['Homestretch-AutoRedeploy'].meaning, /previous run has not ended/);
  // PRs: harness, review and running checks.
  const pr8 = panel(snap, 'prs').data.rows.find((x) => x.number === 8);
  assert.equal(pr8.harness, 'codex'); assert.equal(pr8.review, 'review required'); assert.deepEqual(pr8.running, ['fast-build']); assert.equal(pr8.health, 'healthy');
  assert.equal(panel(snap, 'prs').data.rows.find((x) => x.number === 7).health, 'failed');
  // Every failure line names its label, source and time.
  for (const x of snap.failures) { assert.ok(['healthy', 'failed', 'blocked', 'stale', 'unavailable'].includes(x.label), x.text); assert.ok(x.source, x.text); }
  assert.ok(Object.values(snap.overall.health).reduce((a, n) => a + n, 0) === SOURCES.length);

  // Automatic release switched on, task enabled: a real next slot time. Develop CI red and no packet: not ready, blocked.
  write(path.join(f.rcslot ?? f.ctx.rcslotDir, 'rc-auto.json'), { enabled: true });
  fs.rmSync(path.join(f.factoryDir, 'packets', 'rc-0-1-0-rc-10-abcdef1'), { recursive: true });
  f.ctx.listTasks = async () => [{ name: 'Unravis rc slot', state: 'Ready', lastRun: iso(NOW - 60 * MIN), lastResult: 0, nextRun: iso(NOW + 60 * MIN) }];
  ghOverride = { 'run list': () => JSON.stringify([{ conclusion: 'failure', status: 'completed', headSha: 'feedface00', createdAt: iso(NOW - 15 * MIN) }]) };
  snap = await run(f.ctx);
  const r2 = panel(snap, 'rc');
  assert.equal(r2.data.auto.enabled, true); assert.equal(r2.data.nextAt, NOW + 60 * MIN);
  assert.match(r2.data.readiness, /^not ready: newest finished develop push run of GitHub Actions ci\.yml is failure \(feedface\)/); assert.equal(r2.health, 'blocked');
  write(path.join(f.ctx.rcslotDir, 'rc-auto.json'), { enabled: 'yes' });
  assert.equal(panel(await run(f.ctx), 'rc').data.auto.enabled, false, 'anything but "enabled": true is off, as in Invoke-RcSlot.ps1');
  // Green, 4 commits waiting, 15 h since the last rc and automatic release off: the cadence objective is missed, said plainly.
  fs.rmSync(path.join(f.ctx.rcslotDir, 'rc-auto.json'));
  ghOverride = { 'release list': () => JSON.stringify([{ tagName: 'v0.1.0-rc.9', publishedAt: iso(NOW - 900 * MIN), isPrerelease: true, isDraft: false }]) };
  const r3 = panel(await run(f.ctx), 'rc');
  assert.equal(r3.health, 'blocked'); assert.match(r3.data.cadence, /cadence objective is missed: 15 h since v0\.1\.0-rc\.9 with 4 commit\(s\) waiting/);
  ghOverride = {};

  // The installed slot script predates rc-auto.json: the switch is not read, the task state decides, and the page says so.
  write(path.join(f.ctx.rcslotDir, 'Invoke-RcSlot.ps1'), '# old slot, inline promote and release');
  f.ctx.listTasks = async () => [{ name: 'Unravis rc slot', state: 'Disabled', lastRun: iso(NOW - 60 * MIN), lastResult: 1, nextRun: null }];
  let r4 = await run(f.ctx);
  assert.equal(panel(r4, 'rc').data.auto.enabled, false); assert.equal(panel(r4, 'rc').health, 'blocked');
  assert.ok(r4.failures.some((x) => x.panel === 'rc' && /predates rc-auto\.json/.test(x.text)));
  f.ctx.listTasks = async () => [{ name: 'Unravis rc slot', state: 'Ready', lastRun: iso(NOW - 60 * MIN), lastResult: 0, nextRun: iso(NOW + 30 * MIN) }];
  r4 = await run(f.ctx);
  assert.equal(panel(r4, 'rc').data.auto.enabled, true, 'an old slot acts whenever its task is enabled, file or not');
  // A slot that reads rc-auto.json but not supersededAt would keep a refused packet open as 'busy': the page says reinstall.
  write(path.join(f.ctx.rcslotDir, 'Invoke-RcSlot.ps1'), '# slot with rc-auto.json handling only');
  let r5 = await run(f.ctx);
  const gate = (r) => panel(r, 'rc').data.gates.find((g) => g.id === 'slot-version');
  assert.equal(gate(r5).state, 'fail'); assert.match(gate(r5).detail, /reinstall needed/);
  write(path.join(f.ctx.rcslotDir, 'Invoke-RcSlot.ps1'), '# slot with rc-auto.json and supersededAt handling');
  r5 = await run(f.ctx);
  assert.equal(gate(r5).state, 'pass');
  fs.rmSync(path.join(f.ctx.rcslotDir, 'Invoke-RcSlot.ps1'));
  // Backlog freshness is the last fetch of develop: an hour-old fetch is STALE.
  f.ctx.developFetchedAt = async () => NOW - 60 * MIN;
  assert.equal(panel(await run(f.ctx), 'backlog').status, 'STALE');
  f.ctx.developFetchedAt = async () => null;
  assert.equal(panel(await run(f.ctx), 'backlog').status, 'UNAVAILABLE');
  f.ctx.developFetchedAt = async () => NOW - 5 * MIN;

  // AI usage: a stale reading is unavailable, with its source named; no number from it is shown.
  const status = JSON.parse(fs.readFileSync(path.join(f.factoryDir, 'status.json'), 'utf8'));
  status.usage = { freshness: 'stale', observedAt: null, source: 'runner-hub /api/usage', scope: 'hub lanes', fiveHourPct: 96, lastReading: null };
  write(path.join(f.factoryDir, 'status.json'), status);
  const u = panel(await run(f.ctx), 'usage');
  assert.equal(u.health, 'unavailable'); assert.match(u.reason, /runner-hub \/api\/usage .* reports stale, no reading at all/); assert.ok(!JSON.stringify(u).includes('96'));
}

// The supervisor restarts a changed or crashed build, and gives up when the port is taken.
{
  const codes = [EXIT_CHANGED, 1, EXIT_PORT_IN_USE]; const waits = []; let started = 0;
  const code = await supervise(['--port', '1'], { wait: async (ms) => { waits.push(ms); }, start: () => {
    const child = new EventEmitter(); const c = codes[started++]; queueMicrotask(() => child.emit('exit', c)); return child;
  } });
  assert.deepEqual([code, started, waits], [EXIT_PORT_IN_USE, 3, [5000]]);
}
// /api/version says whether the loaded build is still the one on disk; the watchdog refuses a page without it and starts the task.
{
  let stamp = 'a';
  const dash = createDashboard({ collector: async () => ({}), stamp: () => stamp, sameAccount: async () => true });
  const { port } = await dash.listen(0);
  const get = () => new Promise((resolve, reject) => http.get(`http://127.0.0.1:${port}/api/version`, (res) => {
    let body = ''; res.on('data', (d) => { body += d; }); res.on('end', () => resolve(JSON.parse(body)));
  }).on('error', reject));
  assert.equal((await get()).current, true); assert.equal(dash.changed(), false);
  stamp = 'b';
  assert.equal((await get()).current, false); assert.equal(dash.changed(), true);
  assert.equal((await probeDashboard({ env: { UNRAVIS_DASHBOARD_PORT: String(port) } })).ok, true);
  await dash.close();
  const old = await probeDashboard({ env: {}, mine: async () => true, http: async (url) => ({ ok: url.endsWith('/healthz'), reason: url }) });
  const foreign = await probeDashboard({ env: {}, mine: async () => false, http: async () => ({ ok: true }) });
  assert.equal(foreign.ok, false); assert.match(foreign.reason, /not started by this Windows account/);
  assert.equal(old.ok, false); assert.match(old.reason, /older status page/);
  assert.deepEqual(recoveryFor({ class: 'dependency-down', recoveryTask: 'Unravis-FactoryDashboard' }), ['Start-ScheduledTask', ['-TaskName', 'Unravis-FactoryDashboard']]);
  // a linked worktree on a detached head, and one on a branch
  const gitDir = path.join(tmp, 'repo.git', 'worktrees', 'w'); const work = path.join(tmp, 'work');
  write(path.join(work, '.git'), `gitdir: ${gitDir}\n`); write(path.join(gitDir, 'HEAD'), `${'a'.repeat(40)}\n`); write(path.join(gitDir, 'commondir'), '../..\n');
  assert.equal(headCommit(work), 'a'.repeat(40));
  write(path.join(gitDir, 'HEAD'), 'ref: refs/heads/b\n'); write(path.join(tmp, 'repo.git', 'packed-refs'), `${'b'.repeat(40)} refs/heads/b\n`);
  assert.equal(headCommit(work), 'b'.repeat(40));
}

// 1c. Cross-project isolation (framework 1.3). The shared rounds folder holds every project's rounds; on 20 Dec two PMS/DSR rounds
// showed in the Unravis inbox because they recorded no project. Shapes below are the migrated real files.
{
  const f = fixture();
  for (const n of fs.readdirSync(f.roundsDir)) fs.rmSync(path.join(f.roundsDir, n));
  const dsr = (id, title) => ({ schemaVersion: 1, roundId: id, project: 'unclassified', projectEvidence: 'about DSR entries written to the BTL PMS (not Unravis)', createdAt: iso(NOW - 2 * 24 * 60 * MIN), revision: 1, title, decisions: [{ id: 'W-1', title: 'Which day?' }] });
  write(path.join(f.roundsDir, '2026-12-18-dsr-reminder.json'), dsr('2026-12-18-dsr-reminder', 'DSR reminder: two choices before I build'));
  write(path.join(f.roundsDir, '2026-12-18-dsr-reminder-2.json'), dsr('2026-12-18-dsr-reminder-2', 'DSR reminder, part 2'));
  // Another project's round claiming to hold "the release" holds its own release, not Unravis's.
  write(path.join(f.roundsDir, '2026-12-19-pms-scope.json'), { project: 'pms', title: 'PMS release scope', holdsRelease: true, blocks: [{ project: 'pms', ref: 'v2' }], decisions: [{}] });
  // A legacy round with no project at all, an answered Unravis round, a withdrawn Factory round and an open Factory round.
  write(path.join(f.roundsDir, '2026-12-10-legacy.json'), { title: 'Unravis-looking legacy title', decisions: [{}] });
  write(path.join(f.roundsDir, '2026-12-17-unravis-overnight.json'), { project: 'unravis', title: 'Unravis: answered', decisions: [{}] });
  write(path.join(f.roundsDir, '2026-12-17-unravis-overnight.answers.json'), { roundId: '2026-12-17-unravis-overnight', answers: [] });
  write(path.join(f.roundsDir, '2026-12-19-factory-old.json'), { project: 'factory', status: 'withdrawn', title: 'Withdrawn', decisions: [{}] });
  write(path.join(f.roundsDir, '2026-12-20-factory-x.json'), { project: 'factory', createdAt: iso(NOW - 6 * 60 * MIN), title: 'Factory choice', blocks: [{ project: 'unravis', ref: 'rc.98', reason: 'scope' }], decisions: [{}] });
  touch(path.join(f.roundsDir, '2026-12-20-factory-x.json'), NOW - MIN); // rewritten a minute ago: the wait still counts from createdAt
  const dp = panel(await run(f.ctx), 'decisions');
  const by = Object.fromEntries(dp.data.open.map((o) => [o.round, o]));
  assert.deepEqual(Object.keys(by).sort(), ['2026-12-10-legacy', '2026-12-18-dsr-reminder', '2026-12-18-dsr-reminder-2', '2026-12-19-pms-scope', '2026-12-20-factory-x'], 'answered and withdrawn rounds wait for nobody');
  assert.equal(dp.data.own, 1, 'only the Factory round is this page\'s own'); assert.equal(dp.data.others, 4);
  for (const r of ['2026-12-18-dsr-reminder', '2026-12-18-dsr-reminder-2', '2026-12-10-legacy']) assert.equal(by[r].rank, 4, `${r} is not classified, never Unravis's`);
  assert.equal(by['2026-12-19-pms-scope'].rank, 3); assert.equal(by['2026-12-19-pms-scope'].holdsRelease, false, 'another project never holds the Unravis release');
  assert.equal(by['2026-12-20-factory-x'].rank, 0, 'an explicit block on Unravis ranks first'); assert.equal(by['2026-12-20-factory-x'].blocksUnravis, true);
  assert.equal(by['2026-12-20-factory-x'].waitingDays, 0.3, 'waiting counts from createdAt, not the file time');
  assert.equal(by['2026-12-10-legacy'].project, null, 'never guessed from an Unravis-looking title');
  assert.match(dp.summary, /^1 Unravis round\(s\) waiting for an answer; 4 from other projects or not classified, not counted$/u);
  assert.equal(dp.level, 'warn');
  for (const n of ['2026-12-20-factory-x.json']) fs.rmSync(path.join(f.roundsDir, n));
  const only = panel(await run(f.ctx), 'decisions');
  assert.equal(only.level, 'ok', 'other projects\' rounds alone never raise a warning here'); assert.equal(only.data.own, 0);
}

// a decision answered in a later round is closed; unsure, unoffered, other-project and older answers close nothing.
{
  const f = fixture();
  for (const n of fs.readdirSync(f.roundsDir)) fs.unlinkSync(path.join(f.roundsDir, n));
  const made = new Date(NOW - 24 * 60 * MIN);
  const round = (name, ids) => {
    const file = path.join(f.roundsDir, name);
    write(file, { project: 'unravis', createdAt: made.toISOString(), title: name, decisions: ids.map((id) => ({ id, title: id, question: `${id}?`, options: [{ id: 'yes' }] })) });
    fs.utimesSync(file, made, made);
  };
  // The later round that asked: its text is what an answer answers.
  const asking = (name, ids, text = (id) => `${id}?`) => write(path.join(f.roundsDir, `${name}.json`), { project: 'unravis', decisions: ids.map((id) => ({ id, question: text(id) })) });
  round('closed.json', ['a']); round('partly.json', ['a', 'b']); round('unsure.json', ['u']); round('unoffered.json', ['o']); round('stale.json', ['s']); round('other.json', ['p']); round('reworded.json', ['r']); round('orphan.json', ['n']);
  asking('later', ['a', 'u', 'o', 'r'], (id) => id === 'r' ? 'something else?' : `${id}?`); asking('before', ['s']); asking('elsewhere', ['p']);
  const answers = (name, project, at, list) => write(path.join(f.roundsDir, name), { project, submittedAt: at, answers: list });
  answers('later.answers.json', 'unravis', iso(NOW - MIN), [{ decisionId: 'a', selected: ['yes'] }, { decisionId: 'u', selected: ['yes'], unsure: true }, { decisionId: 'o', selected: ['gone'] }, { decisionId: 'r', selected: ['yes'] }]);
  answers('gone.answers.json', 'unravis', iso(NOW - MIN), [{ decisionId: 'n', selected: ['yes'] }]);
  answers('before.answers.json', 'unravis', iso(NOW - 48 * 60 * MIN), [{ decisionId: 's', selected: ['yes'] }]);
  answers('elsewhere.answers.json', 'pms', iso(NOW - MIN), [{ decisionId: 'p', selected: ['yes'] }]);
  const open = panel(await run(f.ctx), 'decisions').data.open;
  assert.deepEqual(open.map((o) => o.round).sort(), ['orphan', 'other', 'partly', 'reworded', 'stale', 'unoffered', 'unsure']);
  assert.deepEqual(open.find((o) => o.round === 'partly').asks, ['b']);
}

// a release stall is an alert beside the gates, not a refused gate; a stopped rc packet is not open work.
{
  const f = fixture();
  write(path.join(f.ctx.rcslotDir, 'status.json'), { at: iso(NOW - 5 * MIN), outcome: 'skipped', reason: 'notes merged' });
  write(path.join(f.factoryDir, 'escalation.json'), { generatedAt: iso(NOW - MIN), unknown: [], open: [
    { id: 'rcstall:age', class: 'release-stalled', evidence: ['cause class: transient'], suggestedAction: 'No action' },
    { id: 'task:watchdog-budget', class: 'resource-budget', suggestedAction: 'Investigate the scheduled task resource budget.' }] });
  const dir = path.join(f.factoryDir, 'packets', 'rc-0-1-0-rc-9-abc');
  write(path.join(dir, 'packet.json'), { title: 'rc 9', rcCadence: { version: '0.1.0-rc.9' }, steps: [{ name: 'promote', needs: 'machine' }] });
  write(path.join(dir, 'progress.json'), { steps: { promote: { status: 'escalated', reason: 'exit 1' } } });
  write(path.join(dir, 'stop'), {});
  fs.utimesSync(path.join(dir, 'stop'), new Date(NOW - MIN), new Date(NOW - MIN));
  const snap = await run(f.ctx);
  assert.ok(!panel(snap, 'rc').data.gates.some((g) => g.id === 'slot-outcome'));
  assert.equal(panel(snap, 'rc').data.slotCheck.state, 'fail');
  assert.deepEqual(panel(snap, 'watchdog').data.open.map((e) => e.executor), ['rc-slot', null]);
  const packet = panel(snap, 'work').data.packets.find((p) => p.id === 'rc-0-1-0-rc-9-abc');
  assert.deepEqual([packet.ended, packet.needs, packet.health], [true, null, 'blocked']);
  write(path.join(f.factoryDir, 'escalation.json'), { generatedAt: iso(NOW - MIN), unknown: [], open: [{ id: 'rcstall:age', class: 'release-stalled', evidence: ['cause class: permanent'], suggestedAction: 'No action' }] });
  assert.equal(panel(await run(f.ctx), 'watchdog').data.open[0].executor, null, 'a permanent stall has nobody acting on it');
  assert.ok(!JSON.stringify(snap.releaseTruth.advisory ?? snap).includes('Packet rc-0-1-0-rc-9-abc'), 'an ended packet raises no warning');
  const running = rcWarning({ executing: { version: '1' }, gates: [{ state: 'pass' }], stalls: [{ id: 'rcstall:age' }], readiness: 'release 1 is running' });
  assert.equal(running, 'Release: release 1 is running; open release stall: rcstall:age');
  assert.match(rcWarning({ executing: {}, gates: [{ name: 'CI', state: 'fail' }] }), /held by CI/);
  const who = (id, cause, extra = {}) => executorOf({ id, evidence: [`cause class: ${cause}`], suggestedAction: 'No action', ...extra });
  assert.deepEqual([who('rcstall:age', 'recoverable'), who('rcstall:age', 'approval-dependent'), who('rcstall:repeat', 'permanent'), who('rcstall:packet:rc-1', 'recoverable'), who('rcstall:packet:rc-1', 'permanent')], ['rc-slot', null, null, null, null]);
  // After an attempt the episode's action is the attempt's result; the watchdog still owns it until its three tries are used.
  const tried = (attempts) => executorOf({ id: 'dep:agent', attempts, suggestedAction: 'schtasks /run X failed' });
  assert.deepEqual([tried(1), tried(2), tried(3)], ['watchdog', 'watchdog', null]);
  fs.utimesSync(path.join(dir, 'stop'), new Date(NOW - 48 * 60 * MIN), new Date(NOW - 48 * 60 * MIN));
  assert.ok(!panel(await run(f.ctx), 'work').data.packets.some((p) => p.id === 'rc-0-1-0-rc-9-abc'));
}

// BL-1269: the release plan panel shows the newest hourly report as written, and is unknown or stale rather than old news.
{
  const f = fixture();
  const dir = path.join(f.factoryDir, 'board', 'reports');
  const p = panel(await run(f.ctx), 'delivery');
  assert.equal(p.asOf, NOW - 20 * MIN);
  assert.deepEqual(p.data.release, [{ label: 'verified', text: 'Next release: 0.1.0-rc.98.' }]);
  assert.deepEqual(p.data.priorities, [{ label: 'unknown', text: 'Blackbox coverage: no reading yet.' }]);
  fs.utimesSync(path.join(dir, 'report-2026-12-20T10.json'), new Date(NOW - 3 * 60 * MIN), new Date(NOW - 3 * 60 * MIN));
  assert.equal(panel(await run(f.ctx), 'delivery').status, 'STALE', 'a report that stopped coming is said');
  write(path.join(dir, 'report-2026-12-20T11.json'), { schema: 1 });
  const older = panel(await run(f.ctx), 'delivery');
  assert.equal(older.status, 'UNAVAILABLE'); assert.match(older.reason, /without these lines/);
  fs.rmSync(dir, { recursive: true });
  assert.match(panel(await run(f.ctx), 'delivery').reason, /no hourly report/);
}

fs.rmSync(tmp, { recursive: true, force: true });
console.log('test-dashboard: ok');
