// Offline tests for tools/release/rc-cadence.mjs (BL-1214, BL-1314): packet shape, the allow-list, every refusal of the steps, freeze and duplicates.
// Run: node --test tools/release/test-rc-cadence.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  activeRcPackets, buildPacket, freeze as freezeReal, gatePassFile, gatePassProblem, reconcileFreeze, nextRcVersion, packetIdFor, parseArgs, stepGates, stepPromote, stepRelease, stepSnapshot, stepVerify, tagNewer, Usage,
  buildVerifyAheadPacket, queueVerifyAhead, stepVerifyAhead, verifyAheadId, VERIFY_AHEAD_SCRIPT_MS, VERIFY_AHEAD_WAIT_MS, GATE_PASS_MAX_AGE_MS, realDeps, releaseDataDir, transientPreflightStop, jobWasCut,
} from './rc-cadence.mjs';
import { commandProblem, validatePacket } from '../factory/watchdog/lib/packets.mjs';

const G = 'a'.repeat(40);
const NEXT = 'b'.repeat(40);
const TAGC = 'c'.repeat(40);
const WT = path.resolve(os.tmpdir(), 'rc-cadence-wt');
const hasPwsh = spawnSync('pwsh', ['-NoProfile', '-Command', '1'], { windowsHide: true }).status === 0;
const tmp = () => fs.mkdtempSync(path.join(os.tmpdir(), 'rc-cadence-test-'));

/** A world of git and gh answers. Unknown calls throw, so a step that calls something new fails the test. */
function world(over = {}) {
  const w = {
    head: G, dirty: '', release: { tagName: 'v0.1.0-rc.97', isDraft: false, publishedAt: '2026-12-19T12:00:00Z', url: 'https://x/r' }, releaseCode: 0,
    gatePass: 'ok', compare: 'diverged', contains: true, later: NEXT, laterInTag: false, state: null, pwshCode: 0, fetchCode: 0, onMaster: true, scriptsDiffer: false, laterOnMaster: false, tagged: false, ...over,
  };
  const calls = []; const logs = [];
  const deps = {
    git: (args) => {
      calls.push(['git', ...args]); const j = args.join(' ');
      if (j === 'rev-parse HEAD') return { code: 0, out: w.head };
      if (j === `show -s --format=%cI ${G}`) return { code: 0, out: '2026-12-22T09:00:00+04:00' };
      if (j === 'rev-parse HEAD^{tree}') return { code: 0, out: 'f'.repeat(40) };
      if (j === 'status --porcelain --untracked-files=all') return { code: 0, out: w.dirty };
      if (j.startsWith('fetch ')) return { code: w.fetchCode, out: '' };
      if (j === `merge-base --is-ancestor ${G} origin/master`) return { code: w.onMaster ? 0 : 1, out: '' };
      if (j.startsWith(`diff --quiet ${G} origin/master -- `)) return { code: w.scriptsDiffer ? 1 : 0, out: '' };
      if (j === `rev-list -n 1 v0.1.0-rc.97`) return { code: 0, out: TAGC };
      if (j === `merge-base --is-ancestor ${G} ${TAGC}`) return { code: w.otherRun ? 1 : 0, out: '' };
      if (j === `merge-base --is-ancestor ${G} v0.1.0-rc.97`) return { code: w.contains ? 0 : 1, out: '' };
      if (j === `rev-list --first-parent --reverse ${G}..origin/develop`) return { code: 0, out: w.later ? `${w.later}\n${'d'.repeat(40)}` : '' };
      if (j === `merge-base --is-ancestor ${NEXT} v0.1.0-rc.97`) return { code: w.laterInTag ? 0 : 1, out: '' };
      if (j === `merge-base --is-ancestor ${NEXT} origin/master`) return { code: w.laterOnMaster ? 0 : 1, out: '' };
      if (j === 'ls-remote --tags origin refs/tags/v0.1.0-rc.97') return { code: 0, out: w.tagged ? `${TAGC}\trefs/tags/v0.1.0-rc.97` : '' };
      throw new Error(`unexpected git ${j}`);
    },
    gh: (args) => {
      calls.push(['gh', ...args]);
      if (args[0] === 'release' && args[1] === 'view') return { code: w.releaseCode, out: w.releaseCode === 0 ? JSON.stringify(w.release) : '' };
      if (args[0] === 'api' && args.at(-1) === `repos/o/r/compare/${G}...master`) return w.compare ? { code: 0, out: JSON.stringify({ status: w.compare }) } : { code: 1, out: '', err: 'HTTP 502' };
      if (args[0] === 'run' && args[1] === 'view' && args[2] === '51425043871') { const r = w.runs?.length > 1 ? w.runs.shift() : w.runs?.[0]; return r ? { code: 0, out: typeof r === 'string' ? r : JSON.stringify(r) } : { code: 1, out: '' }; }
      if (args[0] === 'run' && args[1] === 'rerun') return { code: w.rerunCode ?? 0, out: '' };
      if (args[0] === 'api' && /^repos\/o\/r\/check-runs\/\d+\/annotations$/u.test(args[1])) return w.notes ? { code: 0, out: JSON.stringify(w.notes) } : { code: 1, out: '' };
      throw new Error(`unexpected gh ${args.join(' ')}`);
    },
    pwsh: (script, args, from = 'tree') => { calls.push(['pwsh', script, ...args]); (w.froms ??= []).push(from); return { code: w.pwshCode, out: '' }; },
    pwshWithin: async (script, args, limitMs, workTree) => { calls.push(['pwsh', script, ...args]); w.within = { limitMs, workTree }; return { code: w.pwshCode, timedOut: Boolean(w.timedOut), stopped: true }; },
    verifyAheadTree: 'VA-TREE',
    cwd: WT, toolingRoot: path.resolve(os.tmpdir(), 'rc-tooling'), now: () => Date.parse('2026-12-22T10:00:00Z'), toolingRevision: () => 'e'.repeat(40),
    readGatePass: (sha) => (w.gatePass === 'ok' ? { schema: 1, sha, tree: 'f'.repeat(40), repo: 'o/r', passedAt: '2026-12-22T09:00:00Z' } : w.gatePass),
    writeGatePass: (rec) => { (w.written ??= []).push(rec); },
    readState: () => w.state,
    readAudit: () => w.audit ?? null,
    recordPreflightRerun: (rec) => { if (w.recordFails) throw new Error('disk full'); if (w.rerun) return false; w.rerun = rec; return true; },
    log: (line) => logs.push(line), sleep: () => { w.slept = (w.slept ?? 0) + 1; },
  };
  return { w, deps, calls, logs };
}

test('versions: next rc, stable restart, ordering', () => {
  assert.equal(nextRcVersion('v0.1.0-rc.96'), '0.1.0-rc.97');
  assert.equal(nextRcVersion('v0.1.0'), '0.1.1-rc.1');
  assert.throws(() => nextRcVersion('0.1.0-rc.96'), Usage);
  assert.throws(() => nextRcVersion('v0.1.0-rc.96; rm'), Usage);
  assert.ok(tagNewer('v0.1.0-rc.10', 'v0.1.0-rc.9'));
  assert.ok(!tagNewer('v0.1.0-rc.99', 'v0.1.0'));
  assert.ok(tagNewer('v0.1.1-rc.1', 'v0.1.0'));
  assert.equal(packetIdFor('0.1.0-rc.97', G), 'rc-0-1-0-rc-97-aaaaaaa');
});

test('packet: valid under the BL-1212 rules, every command passes the unchanged allow-list, promote never re-runs by itself', () => {
  const p = buildPacket({ sha: G, previous: 'v0.1.0-rc.96', workTree: WT });
  assert.deepEqual(validatePacket(p), []);
  assert.deepEqual(p.steps.map((s) => s.name), ['snapshot', 'gates', 'promote', 'release', 'verify']);
  assert.equal(p.tooling, 'runtime', 'the packet runs the factory runtime\'s current tooling on the frozen tree');
  for (const s of p.steps) assert.equal(commandProblem(s.command, p.cwd), null, s.name);
  for (const s of p.steps) assert.deepEqual(s.command.slice(0, 2), ['node', 'tools/release/rc-cadence.mjs']);
  assert.equal(p.steps.find((s) => s.name === 'promote').mutates, true);
  assert.equal(p.steps.find((s) => s.name === 'promote').maxAttempts, 1);
  assert.ok(p.steps.every((s) => (s.maxAttempts ?? 1) <= 3), 'bounded retries');
  const g = p.steps.find((s) => s.name === 'gates');
  assert.equal(g.mutates, undefined, 'the gates step changes nothing, so the factory may retry it');
  assert.equal(g.maxAttempts, 3);
  assert.deepEqual(g.refusalExitCodes, [7]);
  assert.ok(p.steps.findIndex((x) => x.name === 'gates') < p.steps.findIndex((x) => x.name === 'promote'), 'gates run before promote');
  assert.equal(p.rcCadence.version, '0.1.0-rc.97');
  assert.equal(p.id, 'rc-0-1-0-rc-97-aaaaaaa');
  const ro = buildPacket({ sha: G, previous: 'v0.1.0-rc.96', workTree: WT, releaseOnly: true });
  assert.deepEqual(ro.steps.map((s) => s.name), ['snapshot', 'release', 'verify']);
  assert.throws(() => buildPacket({ sha: 'abc', previous: 'v0.1.0-rc.96', workTree: WT }), Usage);
  assert.throws(() => buildPacket({ sha: G, previous: 'v0.1.0-rc.96', workTree: 'relative' }), Usage);
});

test('allow-list: a packet still cannot run pwsh, powershell or a release script directly (BL-1214 did not widen it)', () => {
  const cwd = WT;
  for (const command of [
    ['pwsh', '-NoProfile', '-File', 'tools/release/Release.ps1', '-Channel', 'rc', '-Yes'],
    ['pwsh', '-Command', 'Remove-Item x'],
    ['powershell.exe', '-File', 'tools/release/Promote-Develop.ps1'],
    ['pwsh.exe', '-File', 'tools/release/Promote-Develop.ps1', '-UpTo', G],
    ['cmd', '/c', 'tools/release/Release.ps1'],
    ['node', '-e', 'require("child_process").execSync("pwsh")'],
    ['node', '../outside/rc-cadence.mjs', 'release'],
    ['node', path.resolve(cwd, 'tools/release/rc-cadence.mjs'), 'release'],
    ['node', 'tools/release/Release.ps1'],
  ]) assert.notEqual(commandProblem(command, cwd), null, command.join(' '));
});

test('arguments: only fixed shapes; a person\'s flags and free text are refused', () => {
  const bad = [
    ['release', '--sha', G, '--version', '0.1.0-rc.97', '--no-user-visible-change', 'x'],
    ['release', '--sha', G, '--version', '0.1.0-rc.97', '-Again'],
    ['release', '--sha', G, '--version', '0.1.0'],
    ['release', '--sha', G, '--version', '0.1.0-rc.97 -From Tag'],
    ['release', '--sha', 'A'.repeat(40), '--version', '0.1.0-rc.97'],
    ['promote', '--sha', 'abc1234'],
    ['promote', '--sha', G, '--repo', 'x/y; rm -rf'],
    ['promote', '--sha', G, '--sha', G],
    ['promote', '--sha'],
    ['verify', '--sha', G, '--version', '0.1.0-rc.97', '--previous', 'latest'],
    ['deploy', '--sha', G],
  ];
  for (const argv of bad) assert.throws(() => parseArgs(argv), Usage, argv.join(' '));
  const ok = parseArgs(['release', '--sha', G, '--version', '0.1.0-rc.97']);
  assert.equal(ok.repo, 'abhinavjp/unravis');
});

test('snapshot: refuses a tree that is not exactly G or has changes', () => {
  let t = world({ head: NEXT });
  assert.equal(stepSnapshot({ '--sha': G }, t.deps), 1);
  assert.match(t.logs.join('\n'), /not the frozen snapshot/u);
  t = world({ dirty: ' M a.go' });
  assert.equal(stepSnapshot({ '--sha': G }, t.deps), 1);
  t = world();
  assert.equal(stepSnapshot({ '--sha': G }, t.deps), 0);
});

test('promote: only Promote-Develop.ps1 -UpTo G with fixed arguments, from the frozen tree', () => {
  let t = world({ head: NEXT });
  assert.equal(stepPromote({ '--sha': G, repo: 'o/r' }, t.deps), 1);
  assert.ok(!t.calls.some((c) => c[0] === 'pwsh'), 'no promotion from a moved tree');
  t = world({ pwshCode: 7 });
  assert.equal(stepPromote({ '--sha': G, repo: 'o/r' }, t.deps), 7, 'a refusal is passed through (the packet is superseded)');
  assert.deepEqual(t.calls.find((c) => c[0] === 'pwsh'), ['pwsh', 'tools/release/Promote-Develop.ps1', '-UpTo', G, '-CiWaitMinutes', '60', '-Repo', 'o/r']);
  assert.deepEqual(t.w.froms, ['tree'], 'the mutating promotion runs the frozen tree\'s own script');
});

test('promote: a commit master already contains is done, also with a stale gate pass; an unreadable answer changes nothing (BL-1302)', () => {
  const o = { '--sha': G, repo: 'o/r' };
  const done = world({ compare: 'ahead', gatePass: null });
  assert.equal(stepPromote(o, done.deps), 0);
  assert.ok(!done.calls.some((c) => c[0] === 'pwsh'), 'nothing is promoted a second time');
  assert.equal(stepPromote(o, world({ compare: null, gatePass: null }).deps), 7, 'the gate pass is still demanded');
  assert.equal(stepPromote(o, world({ compare: null }).deps), 0);
  assert.equal(stepPromote(o, world({ compare: 'ahead', head: NEXT }).deps), 1, 'a moved tree is still refused first');
  assert.throws(() => parseArgs(['promote-state', '--sha', G]), Usage);
  assert.equal(parseArgs(['promote-close', '--sha', G]).verb, 'promote-close');
  assert.throws(() => parseArgs(['promote-state', '--sha', G, '--tag', 'x;y']), Usage);
});

test('gates: the same gate set as a promotion, non-mutating, current tooling on the frozen tree; a pass is recorded only on exit 0', async () => {
  let t = world({ head: NEXT });
  assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), 1);
  assert.ok(!t.calls.some((c) => c[0] === 'pwsh'), 'no gates against a moved tree');
  t = world({ dirty: ' M a.go' });
  assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), 1);
  t = world();
  assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), 0);
  assert.deepEqual(t.calls.find((c) => c[0] === 'pwsh'), ['pwsh', 'tools/release/Promote-Develop.ps1', '-UpTo', G, '-GatesOnly', '-CiWaitMinutes', '60', '-Repo', 'o/r', '-TreeRoot', WT]);
  assert.deepEqual(t.w.froms, ['tooling'], 'the gate runner is the current tooling, the tree is only the content');
  assert.equal(t.w.written.length, 1);
  assert.deepEqual({ ...t.w.written[0], passedAt: undefined }, { schema: 1, sha: G, tree: 'f'.repeat(40), repo: 'o/r', passedAt: undefined, tooling: 'e'.repeat(40) });
  for (const code of [7, 1, 2]) {
    t = world({ pwshCode: code });
    assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), code, `exit ${code} is passed through`);
    assert.equal(t.w.written, undefined, `exit ${code}: no pass recorded`);
  }
  assert.ok(!/-NoUserVisibleChange|-DryRun|-SkipNotesCheck|-NoMerge/u.test(JSON.stringify(t.calls)), 'no way to loosen a gate');
});

test('promote refuses (exit 7, nothing changed) without a gate pass for exactly this commit, tree, repository and age', () => {
  const o = { '--sha': G, repo: 'o/r' };
  const cases = {
    'no pass at all': null,
    'a pass for another commit': { schema: 1, sha: NEXT, tree: 'f'.repeat(40), repo: 'o/r', passedAt: '2026-12-22T09:00:00Z' },
    'a pass for another tree': { schema: 1, sha: G, tree: '1'.repeat(40), repo: 'o/r', passedAt: '2026-12-22T09:00:00Z' },
    'a pass for another repository': { schema: 1, sha: G, tree: 'f'.repeat(40), repo: 'x/y', passedAt: '2026-12-22T09:00:00Z' },
    'a stale pass': { schema: 1, sha: G, tree: 'f'.repeat(40), repo: 'o/r', passedAt: '2026-12-20T09:00:00Z' },
    'an unreadable time': { schema: 1, sha: G, tree: 'f'.repeat(40), repo: 'o/r', passedAt: 'yesterday' },
  };
  for (const [name, gatePass] of Object.entries(cases)) {
    const t = world({ gatePass });
    assert.equal(stepPromote(o, t.deps), 7, name);
    assert.ok(!t.calls.some((c) => c[0] === 'pwsh'), `${name}: Promote-Develop.ps1 is not started`);
    assert.match(t.logs.join('\n'), /promote refused/u, name);
  }
  const ok = world();
  assert.equal(stepPromote(o, ok.deps), 0);
  assert.ok(ok.calls.some((c) => c[0] === 'pwsh'), 'a matching pass lets the promotion (with every gate again) run');
  assert.ok(GATE_PASS_MAX_AGE_MS <= 24 * 60 * 60_000);
  const dir = tmp();
  try {
    const env = { UNRAVIS_RELEASE_DATA: dir };
    assert.notEqual(gatePassFile(G, env), gatePassFile(NEXT, env), 'one file per commit: another commit\'s pass is never read for this one');
    assert.equal(gatePassProblem({ schema: 1, sha: NEXT, tree: 'f'.repeat(40), repo: 'o/r', passedAt: new Date().toISOString() }, { sha: G, tree: 'f'.repeat(40), repo: 'o/r' }) !== null, true);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('release: a Preflight stop older than the frozen commit belongs to an earlier candidate; anything else stays a person\'s', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' };
  const run = (over) => {
    const t = world({ state: { version: '0.1.0-rc.97', status: 'stopped', stage: '', updated: '2026-12-22T04:00:00Z', ...over } });
    return [stepRelease(o, t.deps), t.calls.some((c) => c[0] === 'pwsh')];
  };
  assert.deepEqual(run({}), [0, true], 'stopped before the commit existed (05:00Z): the fixed candidate runs');
  for (const over of [{ stage: 'Build' }, { status: 'withdrawn' }, { status: 'withdraw-pending' }]) {
    assert.deepEqual(run(over), [9, false], JSON.stringify(over));
  }
});

// The text Release.ps1 recorded for rc.99 on 2026-12-23.
const TIMEOUT_STOP = 'Completeness check: 1 open question(s). A feature is done only when a person reaches it. Answer each one or fix it, then run this again: 1. Which passing test proves BBST-1? [R4:BBST-1] Why: tools/e2e/specs/blackbox-status-flows.spec.ts timed out after 90 seconds To close: Name an existing spec that contains the item ID and make its targeted run pass.';

test('release: only a plainly transient Preflight stop counts as one; every other reason is a person\'s', () => {
  const second = ' 2. Which passing test proves BL-7? [R4:BL-7] Why: tools/e2e/specs/a.spec.ts ';
  const two = TIMEOUT_STOP.replace('1 open', '2 open');
  for (const yes of [TIMEOUT_STOP, `${two}${second}timed out after 90 seconds To close: x`,
    'git fetch of origin/master failed (network?), so it cannot be checked that the pinned commit is still part of it.',
    'git could not ask GitHub whether the tag v0.1.0-rc.97 exists (network?). Nothing was done; run the same command again.']) assert.equal(transientPreflightStop(yes), true, yes);
  for (const no of ['', undefined, 'spec timed out after 90 seconds', two, `${two}${second}failed: Error: expected 1 To close: x`,
    `${two}${second}failed: it timed out after 90 seconds To close: x`,
    'Preflight-Release.ps1 failed (exit 1). See table above.',
    'A local tag v0.1.0-rc.97 points at another commit (network?).',
    "These commits on master since v0.1.0-rc.96 did not come through a merged pull request: abc. Find out who pushed them before releasing.",
    'This PC could log the passphrase: timed out after 90 seconds', 'Someone else\'s key; do not release.']) assert.equal(transientPreflightStop(no), false, String(no));
});

test('release: a transient Preflight stop of this candidate runs once more with every check, recorded first; the second is a person\'s', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' };
  const stop = { version: '0.1.0-rc.97', status: 'stopped', stage: '', updated: '2026-12-22T06:00:00Z', reason: TIMEOUT_STOP };
  const start = { event: 'run-start', version: stop.version, head: TAGC }; const stopped = { event: 'stopped', version: stop.version, reason: stop.reason };
  const audit = [{ event: 'stopped', version: '0.1.0-rc.96', reason: 'x' }, start, stopped];
  const ran = (t) => t.calls.filter((c) => c[0] === 'pwsh').length;
  const t = world({ state: stop, audit });
  assert.equal(stepRelease(o, t.deps), 0);
  assert.equal(ran(t), 1);
  assert.equal(t.calls.find((c) => c[0] === 'pwsh').includes('-From'), false, 'nothing is skipped');
  assert.deepEqual([t.w.rerun.sha, t.w.rerun.reason], [G, stop.reason.slice(0, 500)]);
  assert.equal(stepRelease(o, t.deps), 9, 'stopped again: a person');
  assert.equal(ran(t), 1);
  for (const over of [{ recordFails: true }, { state: { ...stop, stage: 'Preflight' } }, { state: { ...stop, updated: undefined } },
    { state: { ...stop, reason: 'Preflight-Release.ps1 failed (exit 1). See table above.' } },
    { audit: null }, { audit: [] }, { audit: [stopped] }, { audit: [start, { ...stopped, reason: 'another stop' }] }, { audit: [start, stopped, start] },
    { audit: [{ ...start, head: '' }, stopped] }, { otherRun: true }]) {
    const n = world({ state: stop, audit, ...over });
    assert.equal(stepRelease(o, n.deps), 9, JSON.stringify(over));
    assert.equal(ran(n), 0);
  }
});

const EXIT_NOTE = { annotation_level: 'failure', message: 'Process completed with exit code 1.' };
const LIMIT_NOTE = { annotation_level: 'failure', message: 'The job running on runner GitHub Actions 7 has exceeded the maximum execution time of 30 minutes.' };
const CUT_NOTE = { annotation_level: 'failure', message: 'The hosted runner lost communication with the server. Anything in your workflow' };

test('release: a job counts as cut off only in GitHub\'s own words and never beside a failed step', () => {
  assert.equal(jobWasCut([CUT_NOTE]), true);
  for (const no of [null, [], [EXIT_NOTE], [LIMIT_NOTE], [LIMIT_NOTE, CUT_NOTE], [CUT_NOTE, EXIT_NOTE], [{ ...CUT_NOTE, annotation_level: 'warning' }], [{ annotation_level: 'failure', message: `test said: ${CUT_NOTE.message}` }]]) assert.equal(jobWasCut(no), false, JSON.stringify(no));
});

test('release: a stop while GitHub builds goes on when that very run turned green; a failed check stays a person\'s', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' };
  // The text Release.ps1 recorded for rc.100 on 2026-12-23, with this test's repository.
  const stop = { version: '0.1.0-rc.97', status: 'stopped', stage: 'Tag', updated: '2026-12-22T06:00:00Z', reason: 'release.yml run 51425043871 failed (failure): https://github.com/o/r/actions/runs/51425043871' };
  const audit = [{ event: 'run-start', version: stop.version, head: TAGC }, { event: 'stopped', version: stop.version, reason: stop.reason }];
  const job = (name, conclusion, databaseId) => ({ name, conclusion, databaseId, steps: [{ name: 'Set up job', conclusion: 'success' }] });
  const green = { status: 'completed', conclusion: 'success', attempt: 2, headSha: TAGC, workflowName: 'Release', event: 'push', jobs: [] };
  const red = { ...green, conclusion: 'failure', attempt: 1, jobs: [job('build', 'success', 1), job('smoke (windows-2022)', 'success', 2), job('smoke (windows-2025)', 'failure', 3), job('draft', 'skipped', 4)] };
  const base = { state: stop, audit, tagged: true };
  const count = (t, what) => t.calls.filter((c) => c[0] === what[0] && what.slice(1).every((x, i) => c[i + 1] === x)).length;
  for (const run of [green, { ...green, status: 'in_progress', conclusion: '' }]) {
    const t = world({ ...base, runs: [run] });
    assert.equal(stepRelease(o, t.deps), 0);
    assert.deepEqual([count(t, ['pwsh']), count(t, ['gh', 'run', 'rerun'])], [1, 0]);
    assert.equal(t.calls.find((c) => c[0] === 'pwsh').includes('-From'), false, 'Release.ps1 finds its own place');
  }
  const again = world({ ...base, runs: [red, red, { ...red, status: 'queued', attempt: 2 }], notes: [CUT_NOTE] });
  assert.equal(stepRelease(o, again.deps), 0);
  assert.deepEqual([count(again, ['gh', 'run', 'rerun']), again.w.slept, count(again, ['pwsh'])], [1, 2, 1], 'the old attempt is not read as the answer');
  for (const [over, reruns] of [[{ runs: [red], notes: [EXIT_NOTE] }, 0], [{ runs: [red], notes: [LIMIT_NOTE] }, 0], [{ runs: [red] }, 0],
    [{ runs: [{ ...red, jobs: [{ ...job('smoke (windows-2025)', 'failure', 3), steps: [{ name: 'Smoke', conclusion: 'failure' }] }] }], notes: [CUT_NOTE] }, 0],
    [{ runs: [{ ...red, jobs: [{ ...job('smoke (windows-2025)', 'failure', 3), steps: undefined }] }], notes: [CUT_NOTE] }, 0], [{ runs: [{ ...red, attempt: 2 }], notes: [CUT_NOTE] }, 0],
    [{ runs: [{ ...red, jobs: [job('build', 'failure', 1), job('smoke (windows-2025)', 'skipped', 3)] }], notes: [CUT_NOTE] }, 0], [{ runs: [{ ...red, jobs: [] }], notes: [CUT_NOTE] }, 0],
    [{ runs: [red], notes: [CUT_NOTE], rerunCode: 1 }, 1], [{ runs: [red], notes: [CUT_NOTE] }, 1],
    [{ runs: [] }, 0], [{ runs: ['not json'] }, 0], [{ runs: [{ ...green, headSha: G }] }, 0], [{ runs: [{ ...green, workflowName: 'CI' }] }, 0], [{ runs: [{ ...green, event: 'workflow_dispatch' }] }, 0],
    [{ runs: [green], state: { ...stop, stage: 'Wait' } }, 0], [{ runs: [green], state: { ...stop, status: 'withdrawn' } }, 0], [{ runs: [green], audit: null }, 0], [{ runs: [green], otherRun: true }, 0],
    [{ runs: [green], state: { ...stop, reason: `${stop.reason} and more` } }, 0], [{ runs: [green], state: { ...stop, reason: stop.reason.replace('/o/r/', '/x/r/') } }, 0]]) {
    const t = world({ ...base, ...over });
    assert.equal(stepRelease(o, t.deps), 9, JSON.stringify(over));
    assert.deepEqual([count(t, ['pwsh']), count(t, ['gh', 'run', 'rerun'])], [0, reruns], JSON.stringify(over));
  }
});

test('release: the real rerun record is written once per version and commit, and a broken audit file reads as nothing known', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rc-rerun-'));
  try {
    const env = { ...process.env, LOCALAPPDATA: dir, UNRAVIS_RELEASE_DATA: '' };
    const deps = realDeps({ cwd: dir, env });
    const file = path.join(releaseDataDir(env), 'audit.jsonl');
    assert.ok(file.startsWith(dir), 'never the real release folder');
    assert.equal(deps.readAudit(), null);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, '{"event":"run-start"}\r\n{"event":"stopped"}\n');
    assert.deepEqual(deps.readAudit().map((e) => e.event), ['run-start', 'stopped']);
    fs.appendFileSync(file, '{"event":');
    assert.equal(deps.readAudit(), null);
    const rec = { version: '0.1.0-rc.97', sha: G };
    assert.deepEqual([deps.recordPreflightRerun(rec), deps.recordPreflightRerun(rec), deps.recordPreflightRerun({ ...rec, sha: NEXT })], [true, false, true]);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('release: only Release.ps1\'s done state skips it; stopped/withdrawn is a person\'s; a later promotion on master is refused', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' };
  const ran = (t) => t.calls.some((c) => c[0] === 'pwsh');
  for (const status of ['stopped', 'withdrawn', 'withdraw-pending']) {
    const t = world({ state: { version: '0.1.0-rc.97', status, reason: 'passphrase' } });
    assert.equal(stepRelease(o, t.deps), 9, status);
    assert.ok(!ran(t), `${status}: not run again`);
  }
  let t = world({ state: { version: '0.1.0-rc.97', status: 'done' } });
  assert.equal(stepRelease(o, t.deps), 0);
  assert.ok(!ran(t), 'done: Release.ps1 not run');
  // Cut off after Publish: GitHub shows a public release, but Feed and Verify (which withdraws a bad rc) never ran. It must be resumed.
  t = world({ tagged: true, state: { version: '0.1.0-rc.97', status: 'running', stage: 'Publish' } });
  assert.equal(stepRelease(o, t.deps), 0);
  assert.ok(ran(t), 'published but not done: Release.ps1 resumes (Feed, Verify)');
  assert.ok(!t.calls.some((c) => c[0] === 'gh'), 'a public GitHub release is not taken as done');
  t = world();
  assert.equal(stepRelease(o, t.deps), 0);
  assert.deepEqual(t.calls.find((c) => c[0] === 'pwsh'), ['pwsh', 'tools/release/Release.ps1', '-Channel', 'rc', '-Version', '0.1.0-rc.97', '-Yes',
    '-Requester', 'rc-cadence', '-WaitMinutes', '30', '-CiWaitMinutes', '60', '-Repo', 'o/r']);
  t = world({ pwshCode: 1, state: { version: '0.1.0-rc.96', status: 'stopped' } });
  assert.equal(stepRelease(o, t.deps), 1, 'an older version\'s stop does not block; a failure is passed through');
  for (const [over, why] of [[{ onMaster: false }, /does not contain the frozen snapshot/u], [{ scriptsDiffer: true }, /differ from the frozen snapshot/u],
    [{ fetchCode: 1 }, /fetch of master and develop failed/u], [{ laterOnMaster: true }, /develop merge after the frozen snapshot \(a later promotion\)/u]]) {
    t = world(over);
    assert.equal(stepRelease(o, t.deps), 1);
    assert.match(t.logs.join('\n'), why);
    assert.ok(!ran(t), `${why}: Release.ps1 not started`);
  }
  // Once tagged, Release.ps1 pins the tag's own commit: a later promotion no longer matters and the resume goes on.
  t = world({ laterOnMaster: true, tagged: true });
  assert.equal(stepRelease(o, t.deps), 0);
  assert.ok(ran(t));
  t = world({ laterOnMaster: true, later: '' });
  assert.equal(stepRelease(o, t.deps), 0, 'develop did not move: nothing later to leak');
  t = world({ head: NEXT });
  assert.equal(stepRelease(o, t.deps), 1);
  const joined = t.calls.flat().join(' ');
  assert.doesNotMatch(joined, /NoUserVisibleChange|Again|LastGreen|KeyFile|Passphrase|SkipVerify|-From/u);
});

test('verify: the published rc is the frozen G; develop moving on does not leak in', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', '--previous': 'v0.1.0-rc.96', repo: 'o/r' };
  let t = world();
  assert.equal(stepVerify(o, t.deps), 0);
  const ev = JSON.parse(t.logs.at(-1));
  assert.equal(ev.verified, 'v0.1.0-rc.97');
  assert.equal(ev.developMovedPastSnapshot, true);
  assert.equal(ev.laterMergesInRc, false);
  t = world({ later: '' });
  assert.equal(stepVerify(o, t.deps), 0, 'develop did not move');
  t = world({ laterInTag: true });
  assert.equal(stepVerify(o, t.deps), 1);
  assert.match(t.logs.join('\n'), /after the frozen snapshot/u);
  t = world({ contains: false });
  assert.equal(stepVerify(o, t.deps), 1);
  t = world({ release: { tagName: 'v0.1.0-rc.97', isDraft: true } });
  assert.equal(stepVerify(o, t.deps), 1);
  t = world({ releaseCode: 1 });
  assert.equal(stepVerify(o, t.deps), 1);
  t = world();
  assert.equal(stepVerify({ ...o, '--previous': 'v0.1.0-rc.97' }, t.deps), 1, 'not newer than the previous release');
  t = world({ fetchCode: 1 });
  assert.equal(stepVerify(o, t.deps), 1);
});

test('freeze: writes the packet once; a duplicate snapshot and a second open rc packet are refused', async () => {
  const state = tmp();
  try {
    const opts = (sha, previous = 'v0.1.0-rc.96') => parseArgs(['freeze', '--sha', sha, '--previous', previous, '--work-tree', WT, '--state-dir', state, '--no-advance']);
    const logs = [];
    const freeze = (o, d) => freezeReal(o, { reconcile: fakeReconcile(), ...d });
    assert.equal(await freeze(opts(G), { log: (l) => logs.push(l) }), 0);
    const first = JSON.parse(logs.at(-1));
    assert.equal(first.frozen, true);
    assert.equal(first.packet, 'rc-0-1-0-rc-97-aaaaaaa');
    const written = JSON.parse(fs.readFileSync(path.join(state, 'packets', first.packet, 'packet.json'), 'utf8'));
    assert.equal(written.rcCadence.reconcile, path.join(state, 'release-reconcile', first.packet, 'report.md'), 'the packet names its reconciliation');
    assert.ok(fs.existsSync(path.join(state, 'packets', first.packet, 'packet.json')));
    assert.equal(await freeze(opts(G), { log: (l) => logs.push(l) }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /still open/u);
    assert.equal(await freeze(opts(NEXT), { log: (l) => logs.push(l) }), 1, 'one release at a time');
    const open = activeRcPackets(path.join(state, 'packets'));
    assert.equal(open.length, 1);
    assert.equal(open[0].step, 'snapshot');
    // Finished: the next snapshot may be frozen; the same one cannot (packets are written once).
    fs.writeFileSync(path.join(state, 'packets', first.packet, 'progress.json'), JSON.stringify({ schema: 1, id: first.packet, steps: {}, history: [], completedAt: '2026-12-19T13:00:00Z' }));
    assert.equal(activeRcPackets(path.join(state, 'packets')).length, 0);
    assert.equal(await freeze(opts(G), { log: (l) => logs.push(l) }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /exists; packets are written once/u);
    assert.equal(await freeze(opts(NEXT, 'v0.1.0-rc.97'), { log: (l) => logs.push(l) }), 0);
    // Escalated: reported as needing a person.
    const id = JSON.parse(logs.at(-1)).packet;
    fs.writeFileSync(path.join(state, 'packets', id, 'progress.json'), JSON.stringify({ schema: 1, id, history: [],
      steps: { snapshot: { status: 'done' }, promote: { status: 'escalated', reason: 'promote changes the repository and did not finish cleanly' } } }));
    const stuck = activeRcPackets(path.join(state, 'packets'));
    assert.equal(stuck[0].needsPerson, true);
    assert.equal(stuck[0].step, 'promote');
    // An owner stop ends it.
    fs.writeFileSync(path.join(state, 'packets', id, 'stop'), 'owner');
    assert.equal(activeRcPackets(path.join(state, 'packets')).length, 0);
  } finally { fs.rmSync(state, { recursive: true, force: true }); }
});

test('source: no passphrase or key is read or passed by this script', () => {
  const src = fs.readFileSync(new URL('./rc-cadence.mjs', import.meta.url), 'utf8');
  const code = src.split('\n').filter((l) => !l.trim().startsWith('//')).join('\n');
  assert.doesNotMatch(code, /ProtonPass(?!\.ps1)|passref|\.key\.json|D:\\\\secret|PASSPHRASE/iu);
  assert.doesNotMatch(code, /'-(?:NoUserVisibleChange|Again|LastGreen|KeyFile|KeyDir|PassphraseFromProtonPass|SkipVerify|From)'/u);
});

// The reconciliation stand-in: writes snapshot.json the way reconcile.mjs does (frozen at --head, or at `frozenAt`), or fails with `code`.
function fakeReconcile({ code = 0, frozenAt = null, calls = [] } = {}) {
  return async (argv, log) => {
    calls.push(argv);
    const at = (n) => argv[argv.indexOf(n) + 1];
    if (code !== 0) { log('reconcile: refused, nothing written: open pull request list is truncated or unreadable'); return code; }
    fs.mkdirSync(at('--out'), { recursive: true });
    fs.writeFileSync(path.join(at('--out'), 'snapshot.json'), JSON.stringify({ from: at('--from'), frozen: { sha: frozenAt ?? at('--head'), tree: 't' } }));
    log('reconcile: ok');
    return 0;
  };
}

test('freeze: the release reconciliation runs first, per packet, and a refusal or another frozen commit writes no packet', async () => {
  const state = tmp();
  try {
    const opts = parseArgs(['freeze', '--sha', G, '--previous', 'v0.1.0-rc.96', '--work-tree', WT, '--state-dir', state, '--no-advance']);
    const logs = []; const calls = [];
    assert.equal(await freezeReal(opts, { log: (l) => logs.push(l), reconcile: fakeReconcile({ code: 2 }) }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /reconciliation refused \(exit 2\).*truncated/u);
    assert.equal(fs.existsSync(path.join(state, 'packets')), false, 'no packet when GitHub cannot be read');
    assert.equal(await freezeReal(opts, { log: (l) => logs.push(l), reconcile: fakeReconcile({ frozenAt: NEXT }) }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /froze bbbbbbb, not aaaaaaa/u);
    assert.equal(await freezeReal(opts, { log: (l) => logs.push(l), reconcile: async () => { throw new Error('gh missing'); } }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /gh missing/u);
    assert.equal(await freezeReal(opts, { log: (l) => logs.push(l), reconcile: fakeReconcile({ calls }) }), 0);
    assert.deepEqual(calls[0].slice(0, 4), ['--from', 'v0.1.0-rc.96', '--head', G]);
    assert.equal(calls[0][5], path.join(state, 'release-reconcile', 'rc-0-1-0-rc-97-aaaaaaa'), 'one folder per packet');
    assert.equal(await reconcileFreeze({ sha: G, previous: 'v0.1.0-rc.95', repo: 'a/b', out: path.join(state, 'release-reconcile', 'rc-0-1-0-rc-97-aaaaaaa') }, async () => 0), 'release reconciliation counted from v0.1.0-rc.96, not v0.1.0-rc.95');
  } finally { fs.rmSync(state, { recursive: true, force: true }); }
});

// ---- pre-change refusal recovery (rc.98: promote exit 7 left the packet for a person for hours) -----------------------------------

import { spawnSync, execFileSync } from 'node:child_process';
import { advancePackets } from '../factory/watchdog/lib/packets.mjs';
import { withWatchdogLock } from '../factory/watchdog/lib/episodes.mjs';
import { MAX_SUPERSEDED_REFUSALS, PROMOTE_PRE_MUTATION_EXITS, main } from './rc-cadence.mjs';

test('contract: Promote-Develop.ps1 raises a declared refusal code only above its PRE-MUTATION LINE', () => {
  const lines = fs.readFileSync(new URL('./Promote-Develop.ps1', import.meta.url), 'utf8').split('\n');
  const marker = lines.findIndex((l) => l.startsWith('# --- PRE-MUTATION LINE'));
  assert.ok(marker > 0, 'the script marks where it starts changing GitHub');
  // The marker sits right after the dry-run exit and before the first thing that creates anything (the promote branch).
  const create = lines.findIndex((l) => /^\$branch = "promote\//u.test(l));
  assert.ok(marker < create && lines.slice(marker, create).some((l) => /^\s*#/u.test(l)));
  assert.ok(lines.slice(0, marker).some((l) => /^if \(\$DryRun\) \{ Write-Host 'Dry run: nothing created\.'; exit 0 \}/u.test(l)));
  const mutating = lines.findIndex((l) => /(?:pr create|gh api "repos\/\$Repo\/merges"|pr merge|git\/refs)/u.test(l) && !l.trim().startsWith('#'));
  assert.ok(mutating > marker, 'nothing that creates or merges is above the marker');
  const codeIn = (line) => {
    if (line.trim().startsWith('#')) return [];
    const out = [];
    for (const m of line.matchAll(/\bexit\s+(\d+)\b/gu)) out.push(Number(m[1]));
    // Stop-Here <message> <code> }  : the code is the last word before the closing brace (digits inside the message text do not count).
    for (const m of line.matchAll(/Stop-Here\b.*\s(\d+) \}\s*$/gu)) out.push(Number(m[1]));
    for (const m of line.matchAll(/\{ (\d+) \} else \{ (\d+) \}/gu)) out.push(Number(m[1]), Number(m[2]));
    // Backstop forms, on the line with quoted text blanked (digits inside messages do not count): `Stop-Here ... 7`, `{ ... 7}`, `$c = 7`.
    const bare = line.replace(/"[^"]*"/gu, '""').replace(/'[^']*'/gu, "''");
    for (const m of bare.matchAll(/Stop-Here\b[^\n]*?\s(\d+)\s*(?:\)|$)/gu)) out.push(Number(m[1]));
    for (const m of bare.matchAll(/\{[^{}]*\s(\d+)\s*\}/gu)) if (/\b(?:exit|Stop-Here|Code)\b/u.test(bare)) out.push(Number(m[1]));
    for (const m of bare.matchAll(/\$(?:c|code|exitCode)\s*=\s*(\d+)\b/giu)) out.push(Number(m[1]));
    return out;
  };
  for (const code of PROMOTE_PRE_MUTATION_EXITS) {
    const above = lines.slice(0, marker).filter((l) => codeIn(l).includes(code));
    const below = lines.slice(marker).filter((l) => codeIn(l).includes(code));
    assert.ok(above.length >= 3, `exit ${code} is raised by the pre-change gates (${above.length} places)`);
    assert.deepEqual(below, [], `exit ${code} must not be raised after the PRE-MUTATION LINE`);
    assert.match(lines.join('\n'), new RegExp(`REFUSAL CONTRACT[\\s\\S]{0,900}exit ${code}`, 'u'));
  }
  const after = new Set(lines.slice(marker).flatMap(codeIn));
  assert.deepEqual([...after].filter((c) => ![0, 1, 5].includes(c)), [], 'after the line the script exits only 0, 1 or 5; a new code needs this test and the contract updated');
  assert.ok(!PROMOTE_PRE_MUTATION_EXITS.includes(1) && !PROMOTE_PRE_MUTATION_EXITS.includes(5), '1 and 5 are shared with post-change failures');
});

test('plan: the promote step declares exit 7 as its refusal and the packet may supersede, nothing else changes', () => {
  const packet = buildPacket({ sha: G, previous: 'v0.1.0-rc.97', workTree: WT });
  const promote = packet.steps.find((s) => s.name === 'promote');
  assert.deepEqual(promote.refusalExitCodes, [7]);
  assert.equal(promote.mutates, true);
  assert.equal(promote.maxAttempts, 1);
  assert.deepEqual(packet.supersede, { group: 'rc-cadence', maxConsecutive: MAX_SUPERSEDED_REFUSALS });
  assert.deepEqual(validatePacket(packet), []);
  assert.deepEqual(packet.steps.filter((s) => s.refusalExitCodes).map((s) => s.name), ['gates', 'promote'], 'release and verify are not refusals');
  assert.equal(buildPacket({ sha: G, previous: 'v0.1.0-rc.97', workTree: WT, releaseOnly: true }).steps.some((s) => s.refusalExitCodes), false);
});

const sh = (cwd, ...args) => execFileSync('git', args, { cwd, encoding: 'utf8', windowsHide: true }).trim();

// The factory runtime (the current tooling): a real copy of rc-cadence.mjs and a stand-in Promote-Develop.ps1 whose -GatesOnly exit codes the test scripts
// (one code per run from gates.txt, the last repeats). A frozen work tree: a real git commit with the OLD tooling (rc-cadence.mjs that fails loudly,
// so a step that ran the frozen copy would be seen) and a stand-in Promote-Develop.ps1 whose exit code the test chooses.
function runtimeRoot(root, gatesFile) {
  const dir = path.join(root, 'state', 'runtime');
  fs.mkdirSync(path.join(dir, 'tools', 'release'), { recursive: true });
  // A job started by the factory does not inherit this process's environment on Windows (Win32_Process.Create), so the runtime copy keeps its gate passes in a folder of
  // this test instead of the real release data folder; the code under test is otherwise the real file.
  const src = fs.readFileSync(new URL('./rc-cadence.mjs', import.meta.url), 'utf8');
  const hook = 'export function releaseDataDir(env = process.env) {';
  assert.ok(src.includes(hook));
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'rc-cadence.mjs'), src.replace(hook, `${hook} return ${JSON.stringify(path.join(root, 'release-data'))};`));
  // GitHub's answer comes from github.json in the test folder ({ contains, verdict, reason }); without it nothing can be read. No test asks the real GitHub.
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'promote-state.mjs'), [
    "import fs from 'node:fs';",
    `const read = () => { try { return JSON.parse(fs.readFileSync(${JSON.stringify(path.join(root, 'github.json'))}, 'utf8')); } catch { return {}; } };`,
    'export const masterContains = () => read().contains ?? null;',
    'export const closePromotion = () => ({ closed: [] });',
    "export const promoteState = () => ({ verdict: read().verdict ?? 'unreadable', reason: read().reason ?? 'no answer' });", ''].join('\n'));
  const g = gatesFile.replace(/\\/gu, '/');
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'Promote-Develop.ps1'), [
    'param([string]$UpTo, [switch]$GatesOnly, [string]$TreeRoot, [int]$CiWaitMinutes, [string]$Repo)',
    "if (-not $GatesOnly) { Write-Host 'the runtime copy must only be used for the gates'; exit 99 }",
    `$plan = @((Get-Content -LiteralPath '${g}' -Raw).Trim() -split ',')`,
    `$count = 0; if (Test-Path '${g}.count') { $count = [int](Get-Content -LiteralPath '${g}.count' -Raw) }`,
    `Set-Content -LiteralPath '${g}.count' -Value ($count + 1)`,
    "$code = [int]$plan[[Math]::Min($count, $plan.Count - 1)]",
    "Write-Host \"gates run $($count + 1) on tree $TreeRoot at $($UpTo.Substring(0,7)) exit $code\"",
    "if ($code -eq 7) { Write-Host 'Promote refused: completeness check failed (2 questions)' }",
    'exit $code', ''].join('\n'));
  return dir;
}
function frozenTree(root, name, modeFile) {
  const dir = path.join(root, name);
  fs.mkdirSync(path.join(dir, 'tools', 'release'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'rc-cadence.mjs'), "console.log('FROZEN OLD TOOLING RAN'); process.exit(42);\n");
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'Promote-Develop.ps1'), [
    'param([string]$UpTo, [int]$CiWaitMinutes, [string]$Repo)',
    `$mode = (Get-Content -LiteralPath '${modeFile.replace(/\\/gu, '/')}' -Raw).Trim()`,
    "if ($mode -eq '7') { Write-Host \"Promote refused: completeness check failed at $($UpTo.Substring(0,7)) (2 questions)\"; exit 7 }",
    "Write-Host 'Promoted'; exit 0", ''].join('\n'));
  sh(dir, 'init', '-q'); sh(dir, 'config', 'user.email', 't@example.com'); sh(dir, 'config', 'user.name', 't');
  sh(dir, 'add', '-A'); sh(dir, 'commit', '-q', '-m', `frozen ${name}`);
  return { dir, sha: sh(dir, 'rev-parse', 'HEAD') };
}

// The real packet machinery (freeze, job runner, backoff, supersede) with stand-in PowerShell scripts: nothing is released, no repository is changed.
function pipeline(root, gates, mode = '0') {
  const state = path.join(root, 'state'); const packetsDir = path.join(state, 'packets'); const jobsDir = path.join(state, 'jobs');
  const modeFile = path.join(root, 'mode.txt'); const gatesFile = path.join(root, 'gates.txt');
  fs.writeFileSync(modeFile, mode); fs.writeFileSync(gatesFile, gates);
  const runtime = runtimeRoot(root, gatesFile);
  // The job supervisor and the freeze advance the packet too (advanceNow): they find the runtime in <state>/runtime and read the same retry waits, so they never race this test's own advance with other settings.
  fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ retryDelayMinutes: [0, 0, 0] }));
  const logs = [];
  const advance = (only) => advancePackets({ packetsDir, jobsDir, now: Date.now(), act: true, starts: new Map(), only, delays: [0, 0, 0], staleMs: 1500, startGraceMs: 20_000 });
  const progressOf = (id) => JSON.parse(fs.readFileSync(path.join(packetsDir, id, 'progress.json'), 'utf8'));
  const settle = async (id, jobId) => {
    const file = path.join(jobsDir, jobId, 'done.json');
    for (let i = 0; i < 400 && !fs.existsSync(file); i++) await new Promise((r) => setTimeout(r, 100));
    assert.ok(fs.existsSync(file), `${jobId} finished`);
    return advance(id);
  };
  const freezeAt = (tree, previous = 'v0.1.0-rc.97') => freezeReal(parseArgs(['freeze', '--sha', tree.sha, '--previous', previous, '--work-tree', tree.dir, '--state-dir', state, '--no-advance']),
    { log: (l) => logs.push(l), reconcile: fakeReconcile() });
  const jobsOf = (prefix) => (fs.existsSync(jobsDir) ? fs.readdirSync(jobsDir).filter((j) => j.startsWith(prefix)) : []);
  const logOf = (jobId) => { try { return fs.readFileSync(path.join(jobsDir, jobId, 'log.txt'), 'utf8'); } catch { return ''; } };
  return { state, packetsDir, jobsDir, modeFile, gatesFile, runtime, logs, advance, progressOf, settle, freezeAt, jobsOf, logOf };
}
const dataEnv = (root) => ({ UNRAVIS_RELEASE_DATA: path.join(root, 'release-data') });
const cleanup = async (root) => { await new Promise((r) => setTimeout(r, 500)); try { fs.rmSync(root, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 }); } catch { /* a temp folder left behind is harmless */ } };
// Runs a frozen packet through snapshot and `gates` attempts until the gates step stops retrying (done, refused, or escalated).
async function runGates(h, id, limit = 5) {
  await h.advance(id); await h.settle(id, `${id}.snapshot.1`);
  for (let n = 1; n <= limit; n++) {
    if (!h.jobsOf(`${id}.gates.${n}`).length) break;
    await h.settle(id, `${id}.gates.${n}`);
    const st = h.progressOf(id).steps.gates.status;
    if (st === 'done' || st === 'refused' || st === 'escalated') break;
    await h.advance(id);
  }
  return h.progressOf(id);
}

test('scenario: the gates refuse 3 times (exit 7) -> retried, then superseded before any promote -> a newer commit passes the gates, promote runs once, release proceeds',
  { skip: !hasPwsh && 'pwsh is not available', timeout: 240_000 }, async () => {
    const root = tmp();
    const h = pipeline(root, '7');
    try {
      const old = frozenTree(root, 'old', h.modeFile);
      const fresh = frozenTree(root, 'fresh', h.modeFile);
      assert.equal(await h.freezeAt(old), 0);
      const oldId = JSON.parse(h.logs.at(-1)).packet;
      let p = await runGates(h, oldId);
      assert.equal(h.jobsOf(`${oldId}.gates`).length, 3, 'the gates were retried to the bound (3 tries) before giving up');
      assert.match(h.logOf(`${oldId}.gates.1`), /gates run 1 on tree .*old/u, 'the CURRENT tooling ran the gates, with the frozen tree as the content');
      assert.doesNotMatch(h.logOf(`${oldId}.snapshot.1`), /FROZEN OLD TOOLING/u, 'no step ran the frozen commit\'s own rc-cadence.mjs');
      assert.equal(p.steps.gates.status, 'refused');
      assert.equal(p.superseded.step, 'gates');
      assert.equal(p.superseded.sha, old.sha);
      assert.match(p.superseded.tail, /completeness check failed/u);
      assert.equal(h.jobsOf(`${oldId}.promote`).length, 0, 'promote never started');
      assert.equal(activeRcPackets(h.packetsDir).length, 0, 'the refused packet no longer blocks the slot');
      // Same commit again: not frozen (cooldown), said as waiting.
      assert.equal(await h.freezeAt(old), 1);
      assert.equal(JSON.parse(h.logs.at(-1)).waiting, true);
      // A newer commit: the gates now pass on the first try, a pass is recorded for it, promote runs once, release starts.
      fs.writeFileSync(h.gatesFile, '0'); fs.rmSync(`${h.gatesFile}.count`);
      assert.equal(await h.freezeAt(fresh), 0);
      const freshId = JSON.parse(h.logs.at(-1)).packet;
      p = await runGates(h, freshId);
      assert.equal(p.steps.gates.status, 'done');
      assert.ok(fs.existsSync(gatePassFile(fresh.sha, dataEnv(root))), 'a pass bound to this commit was recorded');
      assert.equal(JSON.parse(fs.readFileSync(gatePassFile(fresh.sha, dataEnv(root)), 'utf8')).tree, sh(fresh.dir, 'rev-parse', 'HEAD^{tree}'));
      assert.equal(fs.existsSync(gatePassFile(old.sha, dataEnv(root))), false, 'the refused commit has no pass');
      await h.advance(freshId); await h.settle(freshId, `${freshId}.promote.1`);
      p = h.progressOf(freshId);
      assert.equal(p.steps.promote.status, 'done', 'promote passed in the new packet');
      assert.equal(h.jobsOf(`${freshId}.promote`).length, 1, 'promote ran exactly once');
      await h.advance(freshId);
      p = h.progressOf(freshId);
      assert.ok(p.steps.release.jobId, 'the release step was started in the new packet');
      const rel = path.join(h.jobsDir, p.steps.release.jobId, 'done.json');
      for (let i = 0; i < 300 && !fs.existsSync(rel); i++) await new Promise((r) => setTimeout(r, 100));
    } finally { await cleanup(root); }
  });

test('scenario: the gates fail transiently twice (exit 1) then pass -> three gate runs, exactly one promote, nothing superseded or escalated',
  { skip: !hasPwsh && 'pwsh is not available', timeout: 240_000 }, async () => {
    const root = tmp();
    const h = pipeline(root, '1,1,0');
    try {
      const tree = frozenTree(root, 'one', h.modeFile);
      assert.equal(await h.freezeAt(tree), 0);
      const id = JSON.parse(h.logs.at(-1)).packet;
      const p = await runGates(h, id);
      assert.equal(p.steps.gates.status, 'done');
      assert.equal(p.steps.gates.attempts, 3);
      assert.equal(p.supersededAt, undefined);
      assert.ok(Date.parse(p.steps.gates.evidence.finishedAt) <= Date.parse(h.progressOf(id).steps.promote.startedAt ?? new Date(Date.now() + 1e6)), 'promote starts only after the third gates run passed');
      await h.advance(id); await h.settle(id, `${id}.promote.1`);
      assert.equal(h.progressOf(id).steps.promote.status, 'done');
      assert.equal(h.jobsOf(`${id}.promote`).length, 1, 'exactly one promote');
      await h.advance(id);
      const rel = path.join(h.jobsDir, h.progressOf(id).steps.release.jobId, 'done.json');
      for (let i = 0; i < 300 && !fs.existsSync(rel); i++) await new Promise((r) => setTimeout(r, 100));
    } finally { await cleanup(root); }
  });

test('scenario: the gates fail all three tries with an ordinary failure (exit 1) -> escalated once for a person, promote never started',
  { skip: !hasPwsh && 'pwsh is not available', timeout: 240_000 }, async () => {
    const root = tmp();
    const h = pipeline(root, '1');
    try {
      const tree = frozenTree(root, 'two', h.modeFile);
      assert.equal(await h.freezeAt(tree), 0);
      const id = JSON.parse(h.logs.at(-1)).packet;
      const p = await runGates(h, id);
      assert.equal(p.steps.gates.status, 'escalated');
      assert.equal(p.steps.gates.attempts, 3);
      assert.match(p.steps.gates.reason, /failed 3 time/u);
      assert.equal(p.supersededAt, undefined, 'not a declared refusal: a person looks');
      assert.equal(h.jobsOf(`${id}.promote`).length, 0, 'promote never started');
      await h.advance(id); await h.advance(id);
      assert.equal(h.jobsOf(`${id}.gates`).length, 3, 'no fourth try by itself');
      assert.equal(activeRcPackets(h.packetsDir).filter((o) => o.needsPerson).length, 1);
    } finally { await cleanup(root); }
  });

test('scenario: promote reached with no matching gate pass (the record is for another commit) is refused with exit 7 and superseded, and never runs',
  { skip: !hasPwsh && 'pwsh is not available', timeout: 240_000 }, async () => {
    const root = tmp();
    const h = pipeline(root, '1');
    try {
      const tree = frozenTree(root, 'three', h.modeFile);
      assert.equal(await h.freezeAt(tree), 0);
      const id = JSON.parse(h.logs.at(-1)).packet;
      await h.advance(id); await h.settle(id, `${id}.snapshot.1`);
      for (let i = 0; i < 300 && !fs.existsSync(path.join(h.jobsDir, `${id}.gates.1`, 'done.json')); i++) await new Promise((r) => setTimeout(r, 100));
      // Something old is on disk: a pass for another commit. The gates step is marked done by hand (as if its record had been lost).
      const file = gatePassFile('a'.repeat(40), dataEnv(root));
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, JSON.stringify({ schema: 1, sha: 'a'.repeat(40), tree: 'f'.repeat(40), repo: 'abhinavjp/unravis', passedAt: new Date().toISOString() }));
      const progressFile = path.join(h.packetsDir, id, 'progress.json');
      // Under the packet's lock: the supervisor of the finished gates job advances the packet at this moment, and its write would undo this edit.
      let edited = null;
      for (let i = 0; i < 300 && !edited; i++) {
        edited = await withWatchdogLock(progressFile, async () => {
          const prog = h.progressOf(id);
          prog.steps.gates = { ...prog.steps.snapshot, jobId: 'by-hand', evidence: { ...prog.steps.snapshot.evidence, jobId: 'by-hand' } };
          fs.writeFileSync(progressFile, JSON.stringify(prog));
          return true;
        });
        if (!edited) await new Promise((r) => setTimeout(r, 100));
      }
      assert.ok(edited, 'the packet lock was free within 30 s');
      await h.advance(id); await h.settle(id, `${id}.promote.1`);
      const p = h.progressOf(id);
      assert.equal(p.steps.promote.status, 'refused');
      assert.match(p.steps.promote.refusal.tail, /promote refused: no gate pass is recorded for/u);
      assert.doesNotMatch(h.logOf(`${id}.promote.1`), /Promoted/u, 'Promote-Develop.ps1 never ran');
      assert.equal(activeRcPackets(h.packetsDir).length, 0, 'superseded, so the slot freezes a fresh packet that runs the gates');
    } finally { await cleanup(root); }
  });

test('three refused rc packets for the same reason in a row: the third is left for a person, and the slot then stops freezing', async () => {
  const state = tmp(); const packetsDir = path.join(state, 'packets');
  try {
    const mk = (n, status) => {
      const sha = String(n).repeat(40);
      const packet = buildPacket({ sha, previous: 'v0.1.0-rc.97', workTree: WT });
      fs.mkdirSync(path.join(packetsDir, packet.id), { recursive: true });
      fs.writeFileSync(path.join(packetsDir, packet.id, 'packet.json'), JSON.stringify(packet));
      const progress = { schema: 1, id: packet.id, history: [], steps: { snapshot: { status: 'done' }, promote: { status, reason: 'x' } } };
      if (status === 'refused') { progress.supersededAt = new Date(Date.now() - (4 - n) * 60_000).toISOString(); progress.superseded = { by: 'factory', step: 'promote', exitCode: 7, fingerprint: 'f', sha, tail: 't' }; }
      fs.writeFileSync(path.join(packetsDir, packet.id, 'progress.json'), JSON.stringify(progress));
      return packet.id;
    };
    mk(1, 'refused'); mk(2, 'refused');
    assert.equal(activeRcPackets(packetsDir).length, 0);
    const third = mk(3, 'escalated');
    const open = activeRcPackets(packetsDir);
    assert.deepEqual(open.map((o) => [o.id, o.needsPerson]), [[third, true]]);
    const logs = [];
    assert.equal(await freezeReal(parseArgs(['freeze', '--sha', 'd'.repeat(40), '--previous', 'v0.1.0-rc.97', '--work-tree', WT, '--state-dir', state, '--no-advance']), { log: (l) => logs.push(l), reconcile: fakeReconcile() }), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /is still open/u, 'no fourth packet while a person has not looked');
  } finally { fs.rmSync(state, { recursive: true, force: true }); }
});

test('contract (backstop): Stop-Here turns 7 into 1 after the marker, and the sourced library cannot exit', () => {
  const text = fs.readFileSync(new URL('./Promote-Develop.ps1', import.meta.url), 'utf8');
  const lines = text.split('\n');
  const marker = lines.findIndex((l) => l.startsWith('# --- PRE-MUTATION LINE'));
  assert.equal(lines[marker + 1].trim(), '$script:PastPreMutation = $true', 'the flag is set right at the marker');
  assert.equal(lines.filter((l) => l.includes('$script:PastPreMutation = $true')).length, 1);
  const fn = lines.find((l) => l.startsWith('function Stop-Here'));
  assert.match(fn, /\$script:PastPreMutation -and \$Code -eq 7\) \{ \$Code = 1 \}/u);
  // ReleaseLib.ps1 is dot-sourced by the promotion: an exit there would end the process with a code of its own.
  const lib = fs.readFileSync(new URL('./ReleaseLib.ps1', import.meta.url), 'utf8').split('\n').filter((l) => !l.trim().startsWith('#'));
  const exits = lib.filter((l) => /(?:^|[;{(]\s*)exit\b/iu.test(l.replace(/"[^"]*"/gu, '""').replace(/'[^']*'/gu, "''")) || /\[Environment\]::Exit/iu.test(l));
  assert.deepEqual(exits, [], 'ReleaseLib.ps1 has no exit statement');
  if (hasPwsh) {
    const run = (past) => spawnSync('pwsh', ['-NoProfile', '-Command', `$script:PastPreMutation = $${past}; ${fn}; Stop-Here 'x' 7`], { windowsHide: true }).status;
    assert.equal(run('true'), 1, 'after the line a 7 becomes 1');
    assert.equal(run('false'), 7, 'before the line 7 stays 7');
  }
});

test('freeze: the same commit is tried again under a suffixed id after the cooldown, never before, and the earlier reconcile evidence is untouched', async () => {
  const state = tmp(); const packetsDir = path.join(state, 'packets');
  try {
    const base = packetIdFor('0.1.0-rc.97', G);
    const supersede = (id, at) => {
      fs.mkdirSync(path.join(packetsDir, id), { recursive: true });
      fs.writeFileSync(path.join(packetsDir, id, 'packet.json'), JSON.stringify(buildPacket({ sha: G, previous: 'v0.1.0-rc.96', workTree: WT, attempt: id === base ? 1 : Number(id.slice(-1)) })));
      fs.writeFileSync(path.join(packetsDir, id, 'progress.json'), JSON.stringify({ schema: 1, id, history: [], steps: {}, completedAt: at, supersededAt: at,
        superseded: { by: 'factory', step: 'promote', exitCode: 7, tail: 'check could not run', fingerprint: 'f', sha: G } }));
    };
    const t0 = Date.parse('2026-12-22T00:00:00Z');
    supersede(base, new Date(t0).toISOString());
    const evidence = path.join(state, 'release-reconcile', base, 'report.md');
    fs.mkdirSync(path.dirname(evidence), { recursive: true }); fs.writeFileSync(evidence, 'original evidence');
    const calls = []; const logs = [];
    const go = (nowMs) => freezeReal(parseArgs(['freeze', '--sha', G, '--previous', 'v0.1.0-rc.96', '--work-tree', WT, '--state-dir', state, '--no-advance']),
      { log: (l) => logs.push(l), reconcile: fakeReconcile({ calls }), nowMs });
    assert.equal(activeRcPackets(packetsDir).length, 0);
    assert.equal(await go(t0 + 10 * 60_000), 1, 'inside the cooldown');
    assert.equal(JSON.parse(logs.at(-1)).waiting, true);
    assert.equal(calls.length, 0, 'the reconciliation did not even run');
    assert.equal(fs.readFileSync(evidence, 'utf8'), 'original evidence');
    assert.equal(await go(t0 + 61 * 60_000), 0, 'after the cooldown');
    const second = JSON.parse(logs.at(-1)).packet;
    assert.equal(second, base + '-r2');
    assert.equal(fs.readFileSync(evidence, 'utf8'), 'original evidence', 'the first packet keeps its own evidence folder');
    assert.ok(fs.existsSync(path.join(state, 'release-reconcile', second, 'snapshot.json')));
    // The cheap pre-check the slot runs before its expensive dry run says the same.
    const out = []; const d = { log: (l) => out.push(l) };
    assert.equal(await main(['refused', '--sha', G, '--previous', 'v0.1.0-rc.96', '--state-dir', state], d), 0, 'the -r2 packet is open: not a refusal wait (freeze says still open)');
    // A third and later tries stop at the bound of tries.
    fs.rmSync(path.join(packetsDir, second), { recursive: true });
    for (const n of [2, 3, 4, 5, 6]) supersede(base + '-r' + n, new Date(t0).toISOString());
    assert.equal(await go(t0 + 999 * 60_000), 1);
    assert.match(JSON.parse(logs.at(-1)).reason, /tries are enough/u);
    assert.equal(await main(['refused', '--sha', G, '--previous', 'v0.1.0-rc.96', '--state-dir', state], d), 1);
    assert.equal(JSON.parse(out.at(-1)).refused, true);
  } finally { fs.rmSync(state, { recursive: true, force: true }); }
});

test('an old installed slot cannot read a superseded packet as open: it is also completed, and every new reader shows superseded', () => {
  const dir = tmp();
  try {
    const id = 'rc-0-1-0-rc-97-aaaaaaa';
    fs.mkdirSync(path.join(dir, id), { recursive: true });
    fs.writeFileSync(path.join(dir, id, 'packet.json'), JSON.stringify(buildPacket({ sha: G, previous: 'v0.1.0-rc.96', workTree: WT })));
    fs.writeFileSync(path.join(dir, id, 'progress.json'), JSON.stringify({ schema: 1, id, history: [], steps: { snapshot: { status: 'done' }, promote: { status: 'refused' } },
      completedAt: '2026-12-22T00:00:00Z', supersededAt: '2026-12-22T00:00:00Z', superseded: { step: 'promote', exitCode: 7 } }));
    assert.deepEqual(activeRcPackets(dir), []);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('verify-ahead packet: valid for the factory, one try, not an rc packet (BL-1314)', () => {
  const packet = buildVerifyAheadPacket({ sha: G, repo: 'o/r', workTree: WT });
  assert.deepEqual(validatePacket(packet), []);
  assert.equal(packet.tooling, 'runtime', 'the current tooling runs it, as it does the gates');
  assert.equal(packet.steps[0].maxAttempts, 1);
  assert.equal(parseArgs(packet.steps[0].command.slice(2)).verb, 'verify-ahead');
  const dir = tmp();
  try {
    fs.mkdirSync(path.join(dir, packet.id));
    fs.writeFileSync(path.join(dir, packet.id, 'packet.json'), JSON.stringify(packet));
    assert.deepEqual(activeRcPackets(dir), [], 'an open pass never counts as an open release');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('verify-ahead: queued only after the gates pass is recorded, and no failure of it fails the gates', async () => {
  const t = world(); const seen = [];
  t.deps.queueVerifyAhead = async (o) => { seen.push([o, t.w.written?.length]); return 'started'; };
  assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), 0);
  assert.deepEqual(seen, [[{ sha: G, repo: 'o/r' }, 1]]);
  t.deps.queueVerifyAhead = async () => { throw new Error('disk full'); };
  assert.equal(await stepGates({ '--sha': G, repo: 'o/r' }, t.deps), 0);
  assert.match(t.logs.at(-1), /not queued \(disk full\)/u);
  for (const over of [{ pwshCode: 7 }, { dirty: ' M a.go' }]) {
    const f = world(over); let n = 0;
    f.deps.queueVerifyAhead = async () => { n++; };
    assert.notEqual(await stepGates({ '--sha': G, repo: 'o/r' }, f.deps), 0);
    assert.equal(n, 0, 'no pass, no head start');
  }
});

test('verify-ahead: the packet is added once per commit; a start that fails is left to the pulse', async () => {
  const stateDir = tmp();
  try {
    const added = [];
    const lib = (start) => async () => ({ addPacket: (dir, p) => { added.push(p.id); fs.mkdirSync(path.join(dir, p.id), { recursive: true }); }, advanceNow: start });
    const o = { sha: G, repo: 'o/r', workTree: WT, stateDir };
    assert.match(await queueVerifyAhead(o, lib(async () => { throw new Error('lock'); })), /not started yet \(lock\)/u);
    assert.match(await queueVerifyAhead(o, lib(async () => ({}))), /already there/u);
    assert.deepEqual(added, [verifyAheadId(G)]);
  } finally { fs.rmSync(stateDir, { recursive: true, force: true }); }
});

test('verify-ahead step: only the record of this commit with both checks ok is a pass; exit 0 of the script is not', async () => {
  const ok = { g: G, finalTree: 'f'.repeat(40), completeness: { ok: true }, click: { ok: true }, totalSeconds: 1500 };
  const run = async (record, pwshCode = 0, timedOut = false) => {
    const t = world({ pwshCode, timedOut }); t.deps.readVerifyAhead = () => record;
    assert.equal(await stepVerifyAhead({ '--sha': G, repo: 'o/r' }, t.deps), 0, 'never a failed step');
    return { said: JSON.parse(t.logs.at(-1)), t };
  };
  const good = await run(ok);
  assert.equal(good.said.verifyAhead, 'ran-pass');
  assert.deepEqual(good.t.calls[0], ['pwsh', 'tools/release/Invoke-VerifyAhead.ps1', '-Repo', 'o/r', '-RepoFolder', good.t.deps.toolingRoot, '-Commit', G, '-WorkTree', 'VA-TREE']);
  assert.deepEqual(good.t.w.within, { limitMs: VERIFY_AHEAD_SCRIPT_MS, workTree: 'VA-TREE' }, 'the folder removed at the limit is the one the script uses');
  assert.equal((await run(null)).said.verifyAhead, 'not-run');
  assert.equal((await run({ ...ok, g: NEXT })).said.verifyAhead, 'not-run', 'another commit\'s pass says nothing about this one');
  const bad = (await run({ ...ok, click: { ok: false, message: 'button X' } }, 1)).said;
  assert.deepEqual([bad.verifyAhead, bad.message], ['ran-fail', 'button X']);
  const late = await run(null, 1, true);
  assert.match(late.t.logs.at(-2), /stopped at its limit of 105 minutes/u);
  assert.equal(late.said.verifyAhead, 'not-run');
});

test('verify-ahead limit: everything the script started ends with it, and its work tree is removed', { skip: !hasPwsh && 'pwsh is not available', timeout: 120_000 }, async () => {
  const script = `tools/release/.test-within-${process.pid}.ps1`;
  const dir = tmp(); let pid = 0;
  const deps = realDeps({ cwd: dir });
  const file = path.join(deps.toolingRoot, script);
  const alive = (p) => { try { process.kill(p, 0); return true; } catch { return false; } };
  try {
    const wt = path.join(dir, 'wt'); const pidFile = path.join(dir, 'pid');
    fs.writeFileSync(path.join(dir, 'child.mjs'), 'import fs from "node:fs"; fs.mkdirSync(process.argv[2]); fs.writeFileSync(process.argv[2] + "/x", ""); fs.writeFileSync(process.argv[3], String(process.pid)); setInterval(() => {}, 1000);');
    // The grandchild is started as npm and the checks are: a console program pwsh waits for.
    fs.writeFileSync(file, 'param([string]$Js, [string]$Wt, [string]$PidFile)\n& node $Js $Wt $PidFile\n');
    const r = await deps.pwshWithin(script, ['-Js', path.join(dir, 'child.mjs'), '-Wt', wt, '-PidFile', pidFile], 15_000, wt);
    pid = Number(fs.readFileSync(pidFile, 'utf8'));
    assert.deepEqual([r.timedOut, r.stopped], [true, true]);
    for (let i = 0; i < 50 && alive(pid); i++) await new Promise((done) => { setTimeout(done, 100); });
    assert.equal(alive(pid), false, 'the grandchild ended too');
    assert.equal(fs.existsSync(wt), false);
    fs.writeFileSync(file, 'exit 3\n');
    assert.deepEqual(await deps.pwshWithin(script, [], 60_000, dir), { code: 3, timedOut: false, stopped: true });
    assert.equal(fs.existsSync(dir), true, 'a script that ends by itself cleans up itself');
  } finally {
    if (pid && alive(pid)) process.kill(pid, 'SIGKILL');
    fs.rmSync(file, { force: true }); fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('release: waits for a running verify-ahead of its commit, within a limit, and for nothing else', () => {
  const o = { '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' };
  const run = (step) => {
    const t = world(); let clock = 0; let slept = 0;
    t.deps.now = () => clock;
    t.deps.sleep = (ms) => { clock += ms; slept++; };
    t.deps.verifyAheadStep = (sha) => { assert.equal(sha, G); return step(slept); };
    assert.equal(stepRelease(o, t.deps), 0);
    assert.ok(t.calls.some((c) => c[0] === 'pwsh' && c[1] === 'tools/release/Release.ps1'), 'the release always runs');
    return { slept, clock };
  };
  assert.equal(run(() => null).slept, 0);
  for (const status of ['pending', 'done', 'escalated']) assert.equal(run(() => ({ status })).slept, 0, status);
  assert.equal(run((n) => ({ status: n < 3 ? 'running' : 'done' })).slept, 3);
  assert.equal(run(() => ({ status: 'running' })).clock, VERIFY_AHEAD_WAIT_MS);
});

test('release: master is read after the wait, so a promotion that lands during it is still seen', () => {
  const t = world(); let waiting = true; let callsAtWait = null;
  t.deps.now = () => 0;
  t.deps.sleep = () => { callsAtWait = t.calls.map((c) => c.join(' ')); waiting = false; };
  t.deps.verifyAheadStep = () => ({ status: waiting ? 'running' : 'done' });
  assert.equal(stepRelease({ '--sha': G, '--version': '0.1.0-rc.97', repo: 'o/r' }, t.deps), 0);
  assert.ok(callsAtWait, 'it waited');
  assert.ok(!callsAtWait.some((c) => /fetch|ls-remote|merge-base/u.test(c)), callsAtWait.join('\n'));
  assert.ok(t.calls.some((c) => c.includes('fetch')), 'and fetched afterwards');
});
