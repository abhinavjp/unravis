// Offline tests for tools/release/rc-cadence.mjs (BL-1214): packet shape, the allow-list, every refusal of the steps, freeze and duplicates.
// Run: node --test tools/release/test-rc-cadence.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  activeRcPackets, buildPacket, freeze as freezeReal, reconcileFreeze, nextRcVersion, packetIdFor, parseArgs, stepPromote, stepRelease, stepSnapshot, stepVerify, tagNewer, Usage,
} from './rc-cadence.mjs';
import { commandProblem, validatePacket } from '../factory/watchdog/lib/packets.mjs';

const G = 'a'.repeat(40);
const NEXT = 'b'.repeat(40);
const TAGC = 'c'.repeat(40);
const WT = path.resolve(os.tmpdir(), 'rc-cadence-wt');
const tmp = () => fs.mkdtempSync(path.join(os.tmpdir(), 'rc-cadence-test-'));

/** A world of git and gh answers. Unknown calls throw, so a step that calls something new fails the test. */
function world(over = {}) {
  const w = {
    head: G, dirty: '', release: { tagName: 'v0.1.0-rc.97', isDraft: false, publishedAt: '2026-12-19T12:00:00Z', url: 'https://x/r' }, releaseCode: 0,
    contains: true, later: NEXT, laterInTag: false, state: null, pwshCode: 0, fetchCode: 0, onMaster: true, scriptsDiffer: false, laterOnMaster: false, tagged: false, ...over,
  };
  const calls = []; const logs = [];
  const deps = {
    git: (args) => {
      calls.push(['git', ...args]); const j = args.join(' ');
      if (j === 'rev-parse HEAD') return { code: 0, out: w.head };
      if (j === 'rev-parse HEAD^{tree}') return { code: 0, out: 'f'.repeat(40) };
      if (j === 'status --porcelain --untracked-files=all') return { code: 0, out: w.dirty };
      if (j.startsWith('fetch ')) return { code: w.fetchCode, out: '' };
      if (j === `merge-base --is-ancestor ${G} origin/master`) return { code: w.onMaster ? 0 : 1, out: '' };
      if (j.startsWith(`diff --quiet ${G} origin/master -- `)) return { code: w.scriptsDiffer ? 1 : 0, out: '' };
      if (j === `rev-list -n 1 v0.1.0-rc.97`) return { code: 0, out: TAGC };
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
      throw new Error(`unexpected gh ${args.join(' ')}`);
    },
    pwsh: (script, args) => { calls.push(['pwsh', script, ...args]); return { code: w.pwshCode, out: '' }; },
    readState: () => w.state,
    log: (line) => logs.push(line),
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
  assert.deepEqual(p.steps.map((s) => s.name), ['snapshot', 'promote', 'release', 'verify']);
  for (const s of p.steps) assert.equal(commandProblem(s.command, p.cwd), null, s.name);
  for (const s of p.steps) assert.deepEqual(s.command.slice(0, 2), ['node', 'tools/release/rc-cadence.mjs']);
  assert.equal(p.steps.find((s) => s.name === 'promote').mutates, true);
  assert.equal(p.steps.find((s) => s.name === 'promote').maxAttempts, 1);
  assert.ok(p.steps.every((s) => (s.maxAttempts ?? 1) <= 2), 'bounded retries');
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
  assert.equal(stepPromote({ '--sha': G, repo: 'o/r' }, t.deps), 7, 'a refusal is passed through (the packet escalates)');
  assert.deepEqual(t.calls.find((c) => c[0] === 'pwsh'), ['pwsh', 'tools/release/Promote-Develop.ps1', '-UpTo', G, '-CiWaitMinutes', '60', '-Repo', 'o/r']);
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
