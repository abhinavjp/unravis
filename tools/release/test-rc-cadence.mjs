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

// ---- pre-change refusal recovery (rc.98: promote exit 7 left the packet for a person for hours) -----------------------------------

import { spawnSync, execFileSync } from 'node:child_process';
import { advancePackets } from '../factory/watchdog/lib/packets.mjs';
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
  assert.equal(packet.steps.filter((s) => s.refusalExitCodes).length, 1, 'release and verify are not refusals');
  assert.equal(buildPacket({ sha: G, previous: 'v0.1.0-rc.97', workTree: WT, releaseOnly: true }).steps.some((s) => s.refusalExitCodes), false);
});

const sh = (cwd, ...args) => execFileSync('git', args, { cwd, encoding: 'utf8', windowsHide: true }).trim();
const hasPwsh = spawnSync('pwsh', ['-NoProfile', '-Command', '1'], { windowsHide: true }).status === 0;

// A frozen work tree: a real git commit that holds rc-cadence.mjs and a stand-in Promote-Develop.ps1 whose exit code the test chooses.
function frozenTree(root, name, modeFile) {
  const dir = path.join(root, name);
  fs.mkdirSync(path.join(dir, 'tools', 'release'), { recursive: true });
  fs.copyFileSync(new URL('./rc-cadence.mjs', import.meta.url), path.join(dir, 'tools', 'release', 'rc-cadence.mjs'));
  fs.writeFileSync(path.join(dir, 'tools', 'release', 'Promote-Develop.ps1'), [
    'param([string]$UpTo, [int]$CiWaitMinutes, [string]$Repo)',
    `$mode = (Get-Content -LiteralPath '${modeFile.replace(/\\/gu, '/')}' -Raw).Trim()`,
    "if ($mode -eq '7') { Write-Host \"Promote refused: completeness check failed at $($UpTo.Substring(0,7)) (2 questions)\"; exit 7 }",
    "Write-Host 'Promoted'; exit 0", ''].join('\n'));
  sh(dir, 'init', '-q'); sh(dir, 'config', 'user.email', 't@example.com'); sh(dir, 'config', 'user.name', 't');
  sh(dir, 'add', '-A'); sh(dir, 'commit', '-q', '-m', `frozen ${name}`);
  return { dir, sha: sh(dir, 'rev-parse', 'HEAD') };
}

test('scenario: promote exit 7 -> superseded -> the slot freezes a newer packet -> promote exit 0 -> release proceeds; the same commit is not frozen again',
  { skip: !hasPwsh && 'pwsh is not available', timeout: 180_000 }, async () => {
    const root = tmp();
    const state = path.join(root, 'state'); const packetsDir = path.join(state, 'packets'); const jobsDir = path.join(state, 'jobs');
    const mode = path.join(root, 'mode.txt');
    fs.writeFileSync(mode, '7');
    try {
      const old = frozenTree(root, 'old', mode);
      const fresh = frozenTree(root, 'fresh', mode);
      const logs = [];
      const advance = (only) => advancePackets({ packetsDir, jobsDir, now: Date.now(), act: true, starts: new Map(), only, delays: [0, 0, 0], staleMs: 1500, startGraceMs: 20_000 });
      const progressOf = (id) => JSON.parse(fs.readFileSync(path.join(packetsDir, id, 'progress.json'), 'utf8'));
      const settle = async (id, jobId) => {
        const file = path.join(jobsDir, jobId, 'done.json');
        for (let i = 0; i < 400 && !fs.existsSync(file); i++) await new Promise((r) => setTimeout(r, 100));
        assert.ok(fs.existsSync(file), `${jobId} finished`);
        return advance(id);
      };
      // 1. The slot freezes the old commit (the real freeze; the factory advance is run by this test with the real job runner).
      const freezeAt = (tree, previous = 'v0.1.0-rc.97') => freezeReal(parseArgs(['freeze', '--sha', tree.sha, '--previous', previous, '--work-tree', tree.dir, '--state-dir', state, '--no-advance']),
        { log: (l) => logs.push(l), reconcile: fakeReconcile() });
      assert.equal(await freezeAt(old), 0);
      const oldId = JSON.parse(logs.at(-1)).packet;
      await advance(oldId); await settle(oldId, `${oldId}.snapshot.1`);
      await settle(oldId, `${oldId}.promote.1`);
      // 2. Exit 7: superseded, not escalated; the slot's open-packet check no longer sees it.
      let p = progressOf(oldId);
      assert.equal(p.steps.promote.status, 'refused');
      assert.equal(p.superseded.sha, old.sha);
      assert.match(p.superseded.tail, /completeness check failed/u);
      assert.equal(activeRcPackets(packetsDir).length, 0, 'the refused packet no longer blocks the slot');
      // 3. Same commit again: not frozen (it would be refused the same way), and said as waiting, not as a failure to freeze.
      assert.equal(await freezeAt(old), 1);
      const waiting = JSON.parse(logs.at(-1));
      assert.equal(waiting.waiting, true);
      assert.match(waiting.reason, /trying it again after .* or a newer green develop commit sooner/u);
      // 4. A newer commit is frozen; its tree has the fix (promote now exits 0).
      fs.writeFileSync(mode, '0');
      assert.equal(await freezeAt(fresh), 0);
      const freshId = JSON.parse(logs.at(-1)).packet;
      assert.notEqual(freshId, oldId);
      await advance(freshId); await settle(freshId, `${freshId}.snapshot.1`);
      await settle(freshId, `${freshId}.promote.1`);
      p = progressOf(freshId);
      assert.equal(p.steps.promote.status, 'done', 'promote passed in the new packet');
      assert.equal(p.steps.promote.evidence.exitCode, 0);
      // 5. The release step starts (its own command runs from the fresh tree; here it ends refused because nothing was merged to a real master).
      await advance(freshId);
      p = progressOf(freshId);
      assert.ok(p.steps.release.jobId, 'the release step was started in the new packet');
      assert.equal(progressOf(oldId).steps.release?.jobId ?? null, null, 'the old packet never reached release');
      assert.equal(fs.readdirSync(jobsDir).filter((j) => j.startsWith(`${oldId}.promote`)).length, 1, 'the old promote ran exactly once');
      // Let the release job end (its cwd is the fresh tree) before the folders are removed.
      const rel = path.join(jobsDir, p.steps.release.jobId, 'done.json');
      for (let i = 0; i < 300 && !fs.existsSync(rel); i++) await new Promise((r) => setTimeout(r, 100));
    } finally { await new Promise((r) => setTimeout(r, 500)); try { fs.rmSync(root, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 }); } catch { /* a temp folder left behind is harmless */ } }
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
