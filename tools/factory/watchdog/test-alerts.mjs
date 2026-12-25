// Owner alerts of the watchdog (BL-1254, docs/factory/RELEASE-STALL.md): the real pass with real files; `gh` and the notification are replaced.
// Run: node --test tools/factory/watchdog/test-alerts.mjs
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { bundle, claimedThreads, episodeAlerts, isOver, keepShown, keepUnshown, openPulls, planAlerts, redPullAlerts, showToast, slotAlerts, withdrawToast } from './lib/alerts.mjs';
import { claim } from '../lib/claims.mjs';
import { withWatchdogLock } from './lib/episodes.mjs';
import { addPacket } from './lib/packets.mjs';
import { buildPaths } from './lib/paths.mjs';
import { runWatchdog } from './watchdog.mjs';

const MIN = 60_000; const HOUR = 60 * MIN;
const T0 = Date.parse('2026-12-23T03:00:00Z');
const iso = (ms) => new Date(ms).toISOString();
const slot = (fields = {}) => ({ at: iso(T0 - 5 * MIN), outcome: 'failed', reason: 'promote check: Requirements chain failed', gSha: 'a'.repeat(40), ...fields });
const check = (conclusion, at, status = 'COMPLETED') => ({ name: 'fast-build', status, conclusion, completedAt: iso(at) });
const pull = (fields = {}) => ({ number: 7, title: 'Add a thing', headRefName: 'claude/x', headRefOid: 'b'.repeat(40), isDraft: false, url: 'https://github.com/abhinavjp/unravis/pull/7',
  statusCheckRollup: [{ context: 'other' }, check('FAILURE', T0 - HOUR)], ...fields });
const gh = (pulls) => async () => ({ code: 0, out: JSON.stringify(pulls) });

test('one failed slot is told once, not at every pass, and again for another reason or after a release got through', () => {
  let state = planAlerts(null, [], T0).state;
  const tell = (status) => { const plan = planAlerts(state, slotAlerts(status, T0), T0); state = plan.state; return plan.send.length; };
  assert.equal(tell(slot()), 1);
  assert.equal(tell(slot({ at: iso(T0) })), 0, 'the same failure at the next slot');
  assert.equal(tell(slot({ reason: 'no green run' })), 1);
  assert.equal(tell(slot({ gSha: 'c'.repeat(40), reason: 'no green run' })), 0, 'the same reason for a newer commit');
  assert.equal(tell(slot({ reason: 'stopped in D:/x/abcdef1' })), 1);
  assert.equal(tell(slot({ reason: 'stopped in D:/x/1234567' })), 0, 'only the commit id differs');
  state = planAlerts(state, [], T0, { slotPassed: true }).state;
  assert.equal(tell(slot()), 1, 'the same reason after a release got through');
  assert.equal(tell(slot({ outcome: 'skipped' })), 0);
  assert.equal(tell(slot({ reason: 'old', at: iso(T0 - 25 * HOUR) })), 0, 'nothing older than a day');
  assert.deepEqual(slotAlerts(null, T0), []);
});

test('one stuck release is one notification: the packet step, the slot and the standing-still episodes share it', () => {
  const id = 'rc-0-1-0-rc-100-9e61b81';
  const e = (eid, cls, since = iso(T0)) => ({ id: eid, class: cls, since, suggestedAction: 'x' });
  const packet = e(`packet:${id}:promote`, 'packet-escalated');
  const waits = slot({ reason: `rc packet ${id} (0.1.0-rc.100) needs a person at step promote: promote changes the repository and did not finish cleanly` });
  const stalls = [e('rcstall:repeat', 'release-stalled'), e(`rcstall:packet:${id}`, 'release-stalled'), e('rcstall:age', 'release-stalled')];
  let state = planAlerts(null, [], T0).state;
  const tell = (status, open) => { const plan = planAlerts(state, [...slotAlerts(status, T0), ...episodeAlerts(open, T0)], T0); state = plan.state; return plan.send.map((i) => i.id.split('@')[0]); };
  assert.deepEqual(tell(waits, [packet, ...stalls]), [`packet:${id}:promote`], 'all at once');
  state = planAlerts(null, [], T0).state;
  assert.equal(tell(null, [packet]).length, 1);
  for (const n of [0, 1, 2, 3]) assert.deepEqual(tell(waits, [packet, ...stalls.slice(0, n)]), [], 'one after the other');
  assert.deepEqual(tell(null, stalls), [], 'the packet went on and its symptoms are still closing');
  assert.deepEqual(tell(waits, [e(`packet:${id}:promote`, 'packet-escalated', iso(T0 + HOUR)), ...stalls]), [`packet:${id}:promote`], 'the same step stopped again later: new, although the old slot failure is still there');
  assert.equal(tell(waits, [e(`packet:${id}:release`, 'packet-escalated'), ...stalls]).length, 1, 'another step of the same release is another cause');
  state = planAlerts(null, [], T0).state;
  assert.deepEqual(tell(null, stalls), ['rcstall:repeat'], 'no known cause: told once');
  assert.deepEqual(tell(slot(), stalls), [`slot:${slot().reason}`], 'the cause, when it is found');
  assert.equal(tell(null, [e('packet:other:build', 'packet-escalated'), e('packet:third:build', 'packet-escalated')]).length, 2, 'independent jobs are not joined');
});

test('a standing-still episode behind a cause is told after all when it outlives that cause', () => {
  const stall = { id: 'rcstall:age', class: 'release-stalled', since: iso(T0), suggestedAction: 'x' };
  let state = planAlerts(null, [], T0).state;
  const tell = (status, at) => { const plan = planAlerts(state, [...slotAlerts(status, at), ...episodeAlerts([stall], at)], at); state = plan.state; return plan.send.map((i) => i.id.split('@')[0]); };
  assert.deepEqual(tell(slot(), T0), [`slot:${slot().reason}`]);
  assert.deepEqual(tell(null, T0 + HOUR), [], 'the cause just went away');
  assert.deepEqual(tell(null, T0 + 4 * HOUR), ['rcstall:age']);
  assert.deepEqual(tell(null, T0 + 5 * HOUR), [], 'once');
});

test('a second standing-still episode does not make a quiet one count as told, and a cause of more than a day does not lose it', () => {
  const stall = (id, at) => ({ id: `rcstall:${id}`, class: 'release-stalled', since: iso(at), suggestedAction: 'x' });
  for (const last of [HOUR, 30 * HOUR]) {
    let state = planAlerts(null, [], T0).state;
    const tell = (cause, open, at) => { const plan = planAlerts(state, [...(cause ? slotAlerts(slot(), T0) : []), ...episodeAlerts(open, at)], at); state = plan.state; return plan.send.map((i) => i.id.split('@')[0]); };
    const a = stall('age', T0); const b = stall('packet', T0 + last + HOUR);
    assert.equal(tell(true, [a], T0).length, 1);
    assert.deepEqual(tell(true, [a], T0 + last), [], 'behind its cause');
    assert.deepEqual(tell(false, [a, b], T0 + last + HOUR), [], 'the cause just went away');
    assert.deepEqual(tell(false, [b], T0 + last + 4 * HOUR), ['rcstall:packet'], 'also when the first one is gone');
    assert.deepEqual(tell(false, [b], T0 + last + 5 * HOUR), [], 'once');
  }
});

test('the first run remembers what is there and tells nothing; a broken state file does the same', () => {
  for (const state of [null, {}, { schema: 1, seen: [] }, { schema: 2, seen: {} }]) {
    const plan = planAlerts(state, slotAlerts(slot(), T0), T0);
    assert.deepEqual(plan.send, []);
    assert.equal(Object.keys(plan.state.seen).length, 1);
  }
});

test('stopped jobs and standing releases are told; other episodes are not; one that comes back is told again', () => {
  const e = (cls, since = iso(T0)) => ({ id: 'packet:rc-99', class: cls, since, evidence: ['cause class: x', 'step run failed: exit 1; look at C:\\Users\\x\\rc-99, then: node tools/x/packet.mjs retry rc-99 run'], suggestedAction: 'node packet.mjs status rc-99' });
  assert.equal(episodeAlerts([e('packet-escalated'), e('release-stalled'), e('release-needs-person'), e('stalled-suspect')], T0).length, 3);
  const release = episodeAlerts([{ ...e('release-needs-person'), id: 'release:0.1.0-rc.99' }], T0)[0];
  assert.equal(release.title, 'An Unravis release needs a person');
  assert.match(release.text, /^0\.1\.0-rc\.99: /u);
  const text = (id) => episodeAlerts([{ ...e('packet-escalated'), id }], T0)[0].text;
  assert.equal(text('packet:rc-0-1-0-rc-100-9e61b81:release'), 'RC 100, step release: step run failed: exit 1; look at a folder on this PC. You have nothing to run: a Claude session has to look at it.');
  assert.match(text('packet:merge-pr-1402-d82e49a28:green'), /^Merging pull request 1402, step green: /u);
  for (const command of ['Look at it, then packet.mjs retry rc-1 release', 'not continued by itself. To continue: packet.mjs retry rc-1 release', 'sign in, then run packet.mjs retry rc-1 release (or set x)']) {
    assert.doesNotMatch(episodeAlerts([{ ...e('packet-escalated'), evidence: [`The step stopped. ${command}`] }], T0)[0].text, /packet\.mjs|retry|To continue/u, command);
  }
  const slotText = (reason) => slotAlerts(slot({ reason }), T0)[0].text;
  assert.match(slotText('release lock held by pid 4 (stuck?): run Release.ps1 -Status'), /release lock held by pid 4 \(stuck\?\)(?!.*(?:Release\.ps1|-Status))/u);
  assert.match(slotText('Release.ps1 failed: exit 1'), /Release\.ps1 failed: exit 1/u);
  assert.doesNotMatch(slotAlerts(slot({ reason: 'promote refused; run: pwsh tools/release/Release.ps1 -Status' }), T0)[0].text, /pwsh|Release\.ps1/u);
  assert.notEqual(episodeAlerts([e('packet-escalated')], T0)[0].id, episodeAlerts([e('packet-escalated', iso(T0 - HOUR))], T0)[0].id);
});

test('a red pull request is told after the grace time, with its thread; drafts, green, running and old ones are not', async () => {
  const claims = [{ branch: 'claude/x', thread: 'Add things' }];
  const [one] = redPullAlerts({ now: T0, pulls: [pull()], claims });
  assert.equal(one.id, `pr:7:${'b'.repeat(40)}`);
  assert.match(one.text, /Add a thing\. Being built in: Add things\./u);
  for (const [why, fields] of Object.entries({
    draft: { isDraft: true }, green: { statusCheckRollup: [check('SUCCESS', T0 - HOUR)] }, none: { statusCheckRollup: null },
    fresh: { statusCheckRollup: [check('FAILURE', T0 - 5 * MIN)] }, old: { statusCheckRollup: [check('FAILURE', T0 - 25 * HOUR)] },
    cancelled: { statusCheckRollup: [check('CANCELLED', T0 - HOUR)] },
    running: { statusCheckRollup: [check('FAILURE', T0 - HOUR), check('', 0, 'IN_PROGRESS')] },
    fixed: { statusCheckRollup: [check('FAILURE', T0 - 2 * HOUR), check('SUCCESS', T0 - HOUR)] },
  })) assert.deepEqual(redPullAlerts({ now: T0, pulls: [pull(fields)] }), [], why);
  assert.deepEqual(redPullAlerts({ now: T0, pulls: null }), []);
  assert.equal((await openPulls(gh([pull()]))).length, 1);
  assert.equal(await openPulls(async () => ({ code: 1, out: '' })), null);
  assert.equal(await openPulls(async () => ({ code: -1, out: '[]' })), null);
});

test('threads come from the claim files the factory writes; no store is no thread', (t) => {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'alerts-claims-'));
  t.after(() => fs.rmSync(repo, { recursive: true, force: true }));
  assert.deepEqual([claimedThreads(repo), claimedThreads(null)], [[], []]);
  const git = (...args) => assert.equal(spawnSync('git', ['-C', repo, ...args], { windowsHide: true }).status, 0);
  git('init', '-q'); git('checkout', '-q', '-b', 'claude/x');
  claim(repo, ['BL-1'], { branch: 'claude/x', thread: 'Add things' });
  assert.deepEqual(claimedThreads(repo).map((c) => [c.branch, c.thread]), [['claude/x', 'Add things']]);
});

test('more than three at once become one notification', () => {
  const items = [1, 2, 3, 4].map((n) => ({ id: String(n), title: `Unravis pull request ${n} is red`, text: '', url: null }));
  assert.equal(bundle(items.slice(1)).length, 3);
  assert.equal(bundle(items).length, 1);
  assert.match(bundle(items)[0].title, /^4 things/u);
  assert.deepEqual(bundle(items)[0].covers, items);
});

test('an alert Windows did not show is tried again, three times in all, unless its problem is over', () => {
  let state = planAlerts(null, [], T0).state; const sent = [];
  for (let pass = 0; pass < 5; pass += 1) {
    const plan = planAlerts(state, pass === 0 ? slotAlerts(slot(), T0) : [], T0);
    sent.push(plan.send.length);
    state = plan.send.length ? keepUnshown(plan.state, plan.send) : plan.state;
  }
  assert.deepEqual(sent, [1, 1, 1, 0, 0]);
  state = keepUnshown(planAlerts(null, [], T0).state, slotAlerts(slot(), T0));
  assert.equal(planAlerts(state, [], T0, { over: () => true }).send.length, 0);
});

test('a notification is over only when a fact says so', () => {
  const at = iso(T0); const none = { status: slot({ outcome: 'running' }), subjects: {}, pulls: null };
  const id = slotAlerts(slot(), T0)[0].id;
  for (const [outcome, over] of [['released', true], ['frozen', true], ['skipped', true], ['off', true], ['running', false], ['busy', false], ['failed', false]]) assert.equal(isOver(id, { ...none, status: slot({ outcome }) }), over, outcome);
  assert.equal(isOver(id, { ...none, status: null }), false, 'no slot status');
  assert.equal(isOver(id, { ...none, status: slot({ reason: 'another' }) }), true);
  const waits = (step, why) => slot({ reason: `rc packet rc-0-1-0-rc-100-9e61b81 (0.1.0-rc.100) needs a person at step ${step}: ${why}` });
  const stuck = slotAlerts(waits('promote', 'a'), T0)[0].id;
  assert.equal(isOver(stuck, { ...none, status: waits('promote', 'b') }), false, 'other words for the same stopped step');
  assert.equal(isOver(stuck, { ...none, status: waits('release', 'a') }), true);

  const packet = { id: 'packet:rc-0-1-0-rc-100-9e61b81:release', since: at }; const subjects = { [packet.id]: { firstSeen: T0 } };
  assert.equal(isOver(`${packet.id}@${at}`, { ...none, subjects }), false, 'still remembered, open or unreadable');
  assert.equal(isOver(`${packet.id}@${at}`, { ...none, subjects: { [packet.id]: { firstSeen: T0 + HOUR } } }), true, 'ended and came back: another event');
  assert.equal(isOver(`${packet.id}@${at}`, none), true, 'the step went on');
  assert.equal(isOver(`${packet.id}@${at}`, { ...none, subjects, latest: 'v0.1.0-rc.100' }), false, 'its own release may still need the later steps');
  assert.equal(isOver(`${packet.id}@${at}`, { ...none, subjects, latest: 'v0.1.0-rc.101' }), true, 'a newer release is out');
  assert.deepEqual(episodeAlerts([{ ...packet, class: 'packet-escalated' }], T0, 'v0.1.0-rc.101'), [], 'and it is not told any more');
  assert.equal(episodeAlerts([{ ...packet, id: 'packet:merge-pr-1-abc:green', class: 'packet-escalated' }], T0, 'v0.1.0-rc.101').length, 1);

  const red = `pr:7:${'b'.repeat(40)}`; const pr = (pulls) => isOver(red, { ...none, pulls });
  assert.equal(pr(null), false, 'GitHub could not be read');
  assert.equal(pr([]), true, 'merged or closed');
  assert.equal(pr(Array.from({ length: 100 }, (_, n) => pull({ number: 100 + n }))), false, 'a full page may leave it out');
  assert.equal(pr([pull()]), false);
  assert.equal(pr([pull({ headRefOid: 'c'.repeat(40) })]), true, 'a newer commit');
  assert.equal(pr([pull({ statusCheckRollup: [check('FAILURE', T0 - HOUR), check('', 0, 'IN_PROGRESS')] })]), false, 'running again');
  assert.equal(pr([pull({ statusCheckRollup: [check('FAILURE', T0 - HOUR), check('SUCCESS', T0)] })]), true);
});

test('one that stands for several is withdrawn when all of them are over, and nothing is remembered after three days', () => {
  const items = [1, 2, 3, 4].map((n) => ({ id: String(n), title: 'x', text: '', url: null }));
  const [many] = bundle(items);
  const state = keepShown(planAlerts(null, [], T0).state, [many], T0);
  const plan = (over, now = T0) => planAlerts(state, [], now, { over });
  assert.deepEqual(plan((id) => id !== '3').withdraw, []);
  assert.deepEqual(plan(() => true).withdraw, [many.id]);
  assert.deepEqual([plan(() => true, T0 + 73 * HOUR).withdraw, plan(() => false, T0 + 73 * HOUR).state.shown], [[], {}]);
  assert.deepEqual(planAlerts({ schema: 1, seen: {} }, [], T0).withdraw, [], 'a state file from before this');
});

test('the same problem after it ended is told again, also with nothing published in between', () => {
  const failed = slotAlerts(slot(), T0); let state = planAlerts(null, [], T0).state; const sent = []; const gone = [];
  for (const [status, items] of [[slot(), failed], [slot(), failed], [slot({ outcome: 'skipped' }), []], [slot(), failed]]) {
    const plan = planAlerts(state, items, T0, { over: (id) => isOver(id, { status, subjects: {}, pulls: null }) });
    sent.push(plan.send.length); gone.push(plan.withdraw.length);
    state = keepShown(plan.state, plan.send, T0);
    for (const id of plan.withdraw) delete state.shown[id];
  }
  assert.deepEqual([sent, gone], [[1, 0, 0, 1], [0, 0, 1, 0]]);
});

test('a standing-still release that is told for one reason is still told when that reason ends and another stays', () => {
  const e = (kind, at) => ({ id: `rcstall:${kind}`, class: 'release-stalled', since: iso(at), evidence: ['x'] });
  const repeat = e('repeat', T0); const age = e('age', T0 + HOUR);
  let state = planAlerts(null, [], T0).state; const told = []; const gone = [];
  for (const [hours, open] of [[0, [repeat]], [1, [repeat, age]], [2, [age]], [4, [age]], [5, [age]]]) {
    const now = T0 + hours * HOUR; const subjects = Object.fromEntries(open.map((x) => [x.id, { firstSeen: Date.parse(x.since) }]));
    const plan = planAlerts(state, episodeAlerts(open, now), now, { over: (id) => isOver(id, { status: null, subjects, pulls: null }) });
    told.push(plan.send.map((i) => i.id.split('@')[0]).join()); gone.push(plan.withdraw.length);
    state = keepShown(plan.state, plan.send, now);
    for (const id of plan.withdraw) delete state.shown[id];
  }
  assert.deepEqual(told, ['rcstall:repeat', '', '', 'rcstall:age', '']);
  assert.deepEqual(gone, [0, 0, 1, 0, 0]);
});

test('a standing-still release that was told keeps speaking while its source cannot be read', () => {
  const e = (kind, at) => ({ id: `rcstall:${kind}`, class: 'release-stalled', since: iso(at), evidence: ['x'] });
  const age = e('age', T0); const repeat = e('repeat', T0 + HOUR);
  const subjects = Object.fromEntries([age, repeat].map((x) => [x.id, { firstSeen: Date.parse(x.since) }]));
  let state = planAlerts(null, [], T0).state; const told = [];
  for (const [hours, open] of [[0, [age]], [1, [age, repeat]], [5, [repeat]], [6, [age, repeat]]]) {
    const now = T0 + hours * HOUR;
    const plan = planAlerts(state, episodeAlerts(open, now), now, { over: (id) => isOver(id, { status: null, subjects, pulls: null }) });
    told.push(plan.send.map((i) => i.id.split('@')[0]).join()); assert.deepEqual(plan.withdraw, []);
    state = keepShown(plan.state, plan.send, now);
  }
  assert.deepEqual(told, ['rcstall:age', '', '', '']);
});

test('control characters never reach the notification', () => {
  assert.equal(slotAlerts(slot({ reason: 'a\u001b[31mb\u0000c' }), T0)[0].text, 'a [31mb c');
});

test('the notification gets its words as data, never as script, and only a GitHub link', async () => {
  const calls = [];
  const exec = async (cmd, args, options) => { calls.push({ cmd, args, options }); return { code: 0, out: 'shown' }; };
  const title = `$(calc)'; <x>&`;
  assert.equal(await showToast({ title, text: 't', url: 'file:///c:/x.exe' }, exec), 'shown');
  assert.equal(calls[0].options.env.UNRAVIS_ALERT_TITLE, title);
  assert.equal(calls[0].options.env.UNRAVIS_ALERT_URL, '');
  assert.ok(!calls[0].args.join(' ').includes('calc') && !Buffer.from(calls[0].args.at(-1), 'base64').toString('utf16le').includes('calc'));
  await showToast({ id: 'a$(calc)', title, text: 't' }, exec); await withdrawToast('a$(calc)', exec);
  const [show, remove] = calls.slice(-2);
  assert.match(show.options.env.UNRAVIS_ALERT_TAG, /^[0-9a-f]{16}$/u);
  assert.equal(remove.options.env.UNRAVIS_ALERT_TAG, show.options.env.UNRAVIS_ALERT_TAG, 'found again by the same id');
  assert.match(Buffer.from(show.args.at(-1), 'base64').toString('utf16le'), /\$t\.Group=\$g/u, 'Windows only removes one that has a group');
  assert.equal(await withdrawToast('a', async () => ({ code: 0, out: 'withdrawn' })), 'withdrawn');
  assert.match(await withdrawToast('a', async () => ({ code: 4, out: 'still there' })), /^not withdrawn \(still there\)$/u);
  assert.match(await showToast({ title: 'a', text: 'b' }, async () => ({ code: 3, out: 'off: DisabledForUser' })), /^not shown \(off: DisabledForUser\)$/u);
});

test('the real pass: nothing without --act, one notification per event, and a failing notifier or gh never fails the pass', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'alerts-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const p = (...x) => path.join(root, ...x);
  for (const d of ['state', 'claude', 'desktop', 'rcslot', 'ci', 'repo', 'release']) fs.mkdirSync(p(d));
  const status = (s) => fs.writeFileSync(p('rcslot', 'status.json'), JSON.stringify(s));
  let now = T0; let pulls = []; const shown = []; const gone = [];
  const pass = ({ act = true, ...more } = {}) => runWatchdog(buildPaths([...(act ? ['--act'] : []), '--state-dir', p('state'), '--claude-home', p('claude'), '--desktop-root', p('desktop'),
    '--temp-root', root, '--release-repo', p('repo'), '--release-data', p('release'), '--rcslot-dir', p('rcslot'), '--ci-store', p('ci')], {}, () => now), {
    checkHub: () => ({ status: 'ok', jobs: [] }), lookupWindows: () => ({ starts: new Map(), tasks: [] }), rcFacts: async () => null, slotLockHeld: () => false,
    execute: () => {}, allow: undefined, alertExec: (...a) => gh(pulls)(...a), notify: async (i) => { shown.push(i.id); return 'shown'; }, withdraw: async (id) => { gone.push(id); return 'withdrawn'; }, ...more });
  status(slot());
  await pass({ act: false });
  assert.equal(fs.existsSync(p('state', 'alerts.json')), false, 'a dry run remembers and shows nothing');
  await pass();
  assert.deepEqual(shown, [], 'the first run only remembers');
  now += 10 * MIN; status(slot({ reason: 'new failure', at: iso(now) })); pulls = [pull()];
  const r = await pass();
  assert.equal(shown.length, 2);
  assert.equal(r.actions.filter((a) => a.command.startsWith('alert ') && a.result === 'shown').length, 2, 'written to the log');
  now += 10 * MIN; await pass();
  assert.equal(shown.length, 2, 'told once');
  status(slot({ reason: 'third', at: iso(now) }));
  const broken = await pass({ notify: async () => { throw new Error('x'); }, alertExec: async () => ({ code: 1, out: '' }) });
  assert.ok(broken.unknown.includes('unknown: open pull requests could not be read'));
  assert.ok(broken.actions.some((a) => a.command.startsWith('alert slot:') && a.result === 'not shown (failed)'));
  // The next slot run already replaced that failure, and it is still told; the pass that starts a slot reads the failure before the start.
  status(slot({ outcome: 'running', at: iso(now) })); now += 10 * MIN; await pass();
  assert.equal(shown.length, 3); assert.match(shown[2], /third$/u);
  now += 10 * MIN; await pass();
  assert.equal(shown.length, 3, 'shown once, then done');
  status(slot({ reason: 'fourth', at: iso(now) }));
  await pass({ slotLockHeld: () => { status(slot({ outcome: 'running', at: iso(now) })); return true; } });
  assert.match(shown.at(-1), /fourth$/u);
  gone.length = 0; pulls = []; now += 10 * MIN; status(slot({ outcome: 'released', rc: 'v0.1.0-rc.1', at: iso(now) }));
  const stuck = await pass({ withdraw: async () => { throw new Error('x'); } });
  assert.equal(stuck.actions.filter((a) => a.command.startsWith('withdraw alert ') && a.result === 'not withdrawn (failed)').length, 2);
  await pass();
  assert.deepEqual(gone.map((id) => id.split(':')[0]).sort(), ['pr', 'slot'], 'tried again, for the merged pull request and the slot that went through');
  await pass();
  assert.equal(gone.length, 2, 'withdrawn once');

  // A packet step that gave up: a pass that could not read the packet changes nothing, new alerts go before withdrawals, and a newer release ends it.
  const id = 'rc-0-1-0-rc-2-abcdef0'; const dir = p('state', 'packets', id); const progress = path.join(dir, 'progress.json');
  addPacket(p('state', 'packets'), { schema: 1, id, cwd: root, inputs: [], steps: [{ name: 'verify', needs: 'machine', command: ['node', 'check.mjs'], maxAttempts: 1 }] });
  fs.writeFileSync(progress, JSON.stringify({ schema: 1, id, steps: { verify: { status: 'escalated', reason: 'the check failed', attempts: 1 } }, history: [] }));
  shown.length = 0; gone.length = 0; now += 10 * MIN; await pass();
  assert.match(shown.join(), new RegExp(`^packet:${id}:verify@`, 'u'));
  now += 10 * MIN;
  const busy = await withWatchdogLock(progress, () => pass({ packets: { lockWaitMs: 0 } }));
  assert.ok(busy.actions.some((a) => /held the lock/u.test(a.result)), 'the packet was not read');
  now += 10 * MIN; await pass();
  assert.deepEqual([shown.length, gone.length], [1, 0], 'neither withdrawn nor told again');
  const order = [];
  now += 10 * MIN; status(slot({ outcome: 'failed', reason: 'fifth', previous: 'v0.1.0-rc.3', at: iso(now) }));
  await pass({ notify: async (i) => { order.push(i.id.split(':')[0]); return 'shown'; }, withdraw: async (x) => { order.push(`-${x.split(':')[0]}`); return 'withdrawn'; } });
  assert.deepEqual(order, ['slot', '-packet']);
  now += 10 * MIN; status(slot({ outcome: 'busy', previous: '', at: iso(now) })); await pass();
  assert.deepEqual([shown.length, gone.length], [1, 0], 'the newer release is still known when the slot names none');
});
