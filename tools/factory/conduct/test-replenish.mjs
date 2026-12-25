// Product replenishment (BL-1236): selection, claims, capacity, usage, effort share, and one claim-to-PR cycle in a temporary repository.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { buildQueue } from '../queue.mjs';
import { actorAllowed, LEVEL_TWO_ACTORS } from '../lib/control.mjs';
import { branchOf, copyWorkerFile, DEFAULTS, usageGate, measureEffort, packetFor, packetIdOf, planReplenish, publishIsolated, readConfig, readLevelTwo, replenish, runGit, tokensOf } from './replenish.mjs';
import { submit as submitIsolated } from '../isolation/isolation.mjs';
import { launchOne } from '../isolation/launcher.mjs';
import { validatePacket } from '../watchdog/lib/packets.mjs';

const NOW = Date.parse('2026-12-20T10:00:00Z');
const config = { ...DEFAULTS, enabled: true, maxActive: 2, maxStartsPer5h: 2, maxStartsPerDay: 4 };
const usageAt = (pct5h, pct7d, at = NOW) => ({ value: { pct5h, pct7d, label: 'proxy' }, observedAt: new Date(at).toISOString(), source: 'hub usage' });
const freshUsage = async () => usageAt(10, 20);
const none = { product: { ms: 0, tokens: 0 }, enablement: { ms: 0, tokens: 0 } };
const BACKLOG = [
  '## Planned now (owner wants these built)',
  '- [ ] **BL-10** Parse the recorder timestamps in UTC in `internal/recorder/clock.go` and keep the offset.',
  '- [ ] **BL-11** [Must] Recorder keeps its queue across restarts in `internal/importer/nlog`. Moved: rc.90 -> rc.91',
  '- [ ] **BL-12** [Must, factory] Watchdog names the stalled job. Moved: rc.90 -> rc.91; Moved: rc.91 -> rc.92',
  '- [ ] **BL-13** [Must, UI] Status screen says stopped.',
  '- [ ] **BL-14** Collector retries in `internal/collect`; needs an owner decision on the limit.',
  '- [ ] **BL-15** Export keeps the column order of `internal/export` when a column is hidden.',
  '- [ ] **BL-18** Inline fixes still owed.',
  '- [ ] **BL-16** Import dedupes rows. Merged: #900',
  '- [ ] **BL-17** Depends on BL-99. Something blocked.',
  '- [ ] **BL-21** Reader for `internal/x`. Verified LIVE on 2026-11-25 against the real store.',
  '- [ ] **BL-19** Deep sampler in `internal/bbsql/x.go`, written and unit-tested, NOT live-verified.',
  '## Side work (branch `claude/side-stream`)',
  '- [ ] **BL-20** Side stream item in `internal/side`.',
].join('\n');
const ready = () => buildQueue({ backlogText: BACKLOG, limit: 100 }).ready;
const plan = (over = {}) => planReplenish({ ready: ready(), refs: ['develop', 'claude/side-stream'], pulls: [], pullsComplete: true,
  packets: [], claims: [], effort: none, config, now: NOW, ...over });
const skipped = (out, id) => Object.entries(out.skipped).find(([, ids]) => ids.includes(id))?.[0];

// A temp folder left behind is harmless; git can still be writing .git when the test ends.
const cleanUp = (dir) => { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }); } catch { /* leave it */ } };

test('queue order is kept: the starving Must comes first, enablement waits for measured product effort', () => {
  const out = plan();
  // BL-12 (moved twice, factory) leads the queue, but nothing measured yet means product first.
  assert.deepEqual(out.picks.map((p) => [p.id, p.lane]), [['BL-11', 'product'], ['BL-10', 'product']]);
});

test('approval boundaries, completion evidence, dependencies and another workstream are skipped', () => {
  const out = plan({ config: { ...config, maxActive: 4, maxStartsPer5h: 4 } });
  assert.match(skipped(out, 'BL-13'), /UI/u);
  assert.equal(skipped(out, 'BL-14'), 'needs the owner');
  assert.equal(skipped(out, 'BL-16'), 'built or merged, awaiting its live check');
  assert.equal(skipped(out, 'BL-19'), 'built or merged, awaiting its live check');
  assert.equal(skipped(out, 'BL-21'), 'verified, awaiting its tick');
  assert.equal(skipped(out, 'BL-20'), 'its section belongs to an existing branch');
  assert.ok(!out.picks.some((p) => p.id === 'BL-17'), 'open dependency is not ready');
  assert.equal(skipped(out, 'BL-18'), 'too vague to act on unattended');
});

test('one claim per item: packet, branch, worktree branch, open or merged PR', () => {
  const out = plan({ config: { ...config, maxActive: 4, maxStartsPer5h: 4 },
    packets: [{ id: packetIdOf('BL-11'), lane: 'product', inFlight: false }], refs: ['fix/bl-10-utc', 'claude/side-stream'],
    pulls: [{ head: { ref: 'x' }, title: 'BL-15: export order', body: '', state: 'closed', merged_at: '2026-12-01T00:00:00Z' }] });
  assert.equal(skipped(out, 'BL-11'), 'already has a packet');
  assert.equal(skipped(out, 'BL-10'), 'a branch or worktree names it');
  assert.equal(skipped(out, 'BL-15'), 'an open or merged PR names it');
  const closed = plan({ pulls: [{ head: { ref: 'x' }, title: 'BL-15', body: '', state: 'closed', merged_at: null }], config: { ...config, maxActive: 4, maxStartsPer5h: 4 } });
  assert.ok(closed.picks.some((p) => p.id === 'BL-15'), 'a closed unmerged PR is not a claim');
});

test('unknown observations stop the pass', () => {
  assert.equal(plan({ pullsComplete: false }).stop, 'pull request list unknown or incomplete');
  assert.equal(plan({ refs: null }).stop, 'branch list unknown');
  assert.equal(plan({ ready: null }).stop, 'backlog queue unknown');
  assert.match(plan({ effort: null }).stop, /unknown/u);
  assert.equal(plan({ ready: null }).picks.length, 0);
});

test('capacity, start budget and usage stop new starts', () => {
  const busy = plan({ packets: [{ id: 'rp-a', lane: 'product', inFlight: true }, { id: 'rp-b', lane: 'product', inFlight: true }] });
  assert.equal(busy.stop, 'all replenish slots are in flight');
  const at = new Date(NOW - HOUR()).toISOString();
  const spent = plan({ claims: [{ id: 'X-1', lane: 'product', at }, { id: 'X-2', lane: 'product', at }] });
  assert.equal(spent.stop, 'start budget used');
  assert.match(plan({ packets: [{ id: 'p', lane: 'product', inFlight: false, blockedForUsage: true }] }).stop, /usage limit/u);
  assert.equal(plan({ usageStop: 'hub usage reading is at its reserve' }).picks.length, 0);
});
function HOUR() { return 3_600_000; }

test('usage reserve guard fails closed: fresh under reserve starts; stale, missing, partial or over reserve does not', () => {
  assert.equal(usageGate(usageAt(10, 20), NOW), null);
  assert.equal(usageGate(usageAt(84, 89), NOW), null);
  assert.match(usageGate(usageAt(10, 20, NOW - 11 * 60_000), NOW), /stale/u);
  assert.equal(usageGate(usageAt(10, 20, NOW - 9 * 60_000), NOW), null);
  assert.match(usageGate(null, NOW), /no usage reading/u);
  assert.match(usageGate({ unknown: true, reason: 'x' }, NOW), /no usage reading/u);
  assert.match(usageGate({ value: { pct5h: 10, pct7d: 20 } }, NOW), /no valid time/u);
  assert.match(usageGate({ ...usageAt(10, null) }, NOW), /lacks a verified/u);
  assert.match(usageGate({ ...usageAt(10, 20), value: { pct5h: 10, pct7d: 20, unverified: ['pct7d'] } }, NOW), /lacks a verified/u);
  assert.match(usageGate(usageAt(10, 90), NOW), /weekly usage 90% .* 90% reserve/u);
  assert.match(usageGate(usageAt(85, 20), NOW), /5-hour usage 85% .* 85% reserve/u);
  assert.match(usageGate(usageAt(50, 50), NOW, { weeklyPct: 40, fiveHourPct: 85 }), /weekly/u);
});

test('replenish refuses to start without a fresh reading under the reserve, and the config can only tighten it', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-usage-'));
  try {
    const state = path.join(tmp, 'Unravis', 'factory');
    fs.mkdirSync(state, { recursive: true });
    fs.mkdirSync(path.join(tmp, 'docs'), { recursive: true });
    fs.writeFileSync(path.join(tmp, 'docs', 'BACKLOG.md'), BACKLOG);
    const write = (r) => fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ isolation: { claude: ['claude', '-p'] }, replenish: { enabled: true, ...r } }));
    write({ usageReserve: { weeklyPct: 99, fiveHourPct: 99 } });
    assert.equal(readConfig(state).reserveWeeklyPct, 90);
    assert.equal(readConfig(state).reserveFiveHourPct, 85);
    write({ usageReserve: { weeklyPct: 70, fiveHourPct: 60 } });
    assert.equal(readConfig(state).reserveWeeklyPct, 70);
    const run = (command, args) => (command === 'git' && args[0] === 'rev-parse' ? { status: 0, stdout: `${tmp}/.git\n` } : { status: 0, stdout: '' });
    const base = { root: tmp, env: { LOCALAPPDATA: tmp }, run, act: true, now: NOW, pulls: [], isolation: () => ({ problem: null, iso: { root: tmp } }), submit: () => assert.fail('must not submit') };
    for (const [name, reading, re] of [['missing', async () => ({ unknown: true, reason: 'x' }), /no usage reading/u],
      ['stale', async () => usageAt(1, 1, NOW - 20 * 60_000), /stale/u], ['over weekly', async () => usageAt(1, 70), /weekly/u], ['over 5h', async () => usageAt(60, 1), /5-hour/u]]) {
      const out = await replenish({ ...base, readUsageFacts: reading });
      assert.match(out.stop, re, name);
      assert.match(out.usageGate, re, name);
      assert.deepEqual(out.started ?? [], [], name);
    }
    // a fresh hub reading at the reserve is a real stop: the worker-written CLI reading cannot override it, only fill a missing one
    const forged = await replenish({ ...base, readUsageFacts: async () => usageAt(1, 70), cliUsage: async () => usageAt(1, 1) });
    assert.match(forged.stop, /weekly/u);
    const filled = await replenish({ ...base, readUsageFacts: async () => ({ unknown: true }), cliUsage: async () => usageAt(60, 1) });
    assert.match(filled.stop, /5-hour/u);
    const dry = await replenish({ ...base, act: false, readUsageFacts: async () => usageAt(1, 70) });
    assert.match(dry.usageGate, /weekly/u); // the dry run reports the gate and still shows what it would pick
  } finally { cleanUp(tmp); }
});

test('product share is measured worker effort, not counts', () => {
  const effort = (p, e) => ({ product: { ms: p, tokens: 0 }, enablement: { ms: e, tokens: 0 } });
  assert.equal(plan({ effort: effort(80, 20) }).picks[0].id, 'BL-12', 'product at 80%: the starving enablement Must may start');
  assert.deepEqual(plan({ effort: effort(80, 20) }).picks.map((p) => p.lane), ['enablement', 'product'], 'one enablement start per pass');
  assert.equal(plan({ effort: effort(50, 50) }).picks[0].lane, 'product');
  const onlyEnablement = planReplenish({ ready: ready().filter((r) => r.id === 'BL-12'), refs: [], pulls: [], pullsComplete: true, packets: [], claims: [],
    effort: effort(0, 100), config, now: NOW });
  assert.equal(onlyEnablement.picks[0].id, 'BL-12', 'no product row eligible: enablement is not starved');
});

test('effort and tokens come from the worker job records', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-effort-'));
  try {
    const packet = (id, lane) => { fs.mkdirSync(path.join(dir, 'packets', id), { recursive: true });
      fs.writeFileSync(path.join(dir, 'packets', id, 'packet.json'), JSON.stringify({ id, lane, steps: [{ name: 'implement', needs: 'ai' }, { name: 'push', needs: 'machine' }] })); };
    const job = (id, kind, start, end, log) => { fs.mkdirSync(path.join(dir, 'jobs', id), { recursive: true });
      fs.writeFileSync(path.join(dir, 'jobs', id, 'job.json'), JSON.stringify({ kind, createdAt: new Date(start).toISOString() }));
      fs.writeFileSync(path.join(dir, 'jobs', id, 'done.json'), JSON.stringify({ startedAt: new Date(start).toISOString(), finishedAt: new Date(end).toISOString() }));
      fs.writeFileSync(path.join(dir, 'jobs', id, 'log.txt'), log); };
    packet('rp-a', 'product'); packet('eb', 'enablement');
    job('rp-a.implement.1', 'packet:rp-a:implement', NOW - 3 * HOUR(), NOW - HOUR(), '{"type":"result","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100}}\n');
    job('rp-a.push.1', 'packet:rp-a:push', NOW - HOUR(), NOW, 'machine work is not AI capacity');
    job('eb.implement.1', 'packet:eb:implement', NOW - HOUR(), NOW - HOUR() / 2, 'no result line');
    job('old.implement.1', 'packet:rp-a:implement', NOW - 30 * 24 * HOUR(), NOW - 29 * 24 * HOUR(), '');
    const effort = measureEffort(dir, NOW, 7);
    assert.equal(effort.product.ms, 2 * HOUR());
    assert.equal(effort.product.tokens, 115);
    assert.equal(effort.enablement.ms, HOUR() / 2);
    assert.equal(effort.enablement.tokensUnknown, 1);
    assert.equal(tokensOf('{"type":"rate_limit_event"}'), null);
  } finally { cleanUp(dir); }
});

test('the packet is valid, has one AI step and no merge, push or PR step', () => {
  const [pick] = plan().picks;
  const packet = packetFor(pick, path.resolve(os.tmpdir(), 'wt'));
  assert.deepEqual(validatePacket(packet), []);
  assert.deepEqual(packet.steps.map((s) => s.needs), ['ai']);
  assert.match(packet.steps[0].prompt, /Never push, merge or open a pull request/u);
  assert.equal(packet.lane, 'product');
});

test('off by default: the conductor pays nothing (no git, no gh)', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-off-'));
  try {
    let calls = 0;
    const out = await replenish({ env: { LOCALAPPDATA: dir }, act: true, run: () => { calls++; return { status: 1 }; } });
    assert.equal(calls, 0);
    assert.equal(out.enabled, false);
    assert.equal(fs.existsSync(path.join(dir, 'Unravis', 'factory', 'replenish')), false);
  } finally { cleanUp(dir); }
});

// A real repository, a real worktree, real git push to a local bare origin; gh and the prepush job are stand-ins.
test('isolation absent or unverified: nothing is published or started, and nothing runs as the owner', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-closed-'));
  try {
    const state = path.join(tmp, 'Unravis', 'factory');
    fs.mkdirSync(state, { recursive: true });
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ isolation: { claude: ['claude', '-p'] }, replenish: { enabled: true } }));
    const calls = [];
    const run = (command, args) => { calls.push([command, ...args].join(' ')); return command === 'git' && args[0] === 'rev-parse' ? { status: 0, stdout: `${tmp}/.git\n` } : { status: 0, stdout: '' }; };
    const submitted = [];
    const out = await replenish({ root: tmp, env: { LOCALAPPDATA: tmp }, run, act: true, now: NOW, pulls: [], submit: (iso, r) => submitted.push(r) });
    assert.match(out.stop, /^worker isolation: worker isolation is not configured/u);
    assert.deepEqual(submitted, []);
    assert.equal(calls.some((c) => /worktree add|bundle create|push|pr create/u.test(c)), false, `no start, no publish: ${calls.join('; ')}`);
    const unverified = await replenish({ root: tmp, env: { LOCALAPPDATA: tmp }, run, act: true, now: NOW, pulls: [],
      isolation: () => ({ problem: 'the probe failed: cannot read D:\\secret', iso: { root: tmp } }), submit: (iso, r) => submitted.push(r) });
    assert.equal(unverified.stop, 'worker isolation: the probe failed: cannot read D:\\secret');
    assert.deepEqual(submitted, []);
  } finally { cleanUp(tmp); }
});

test('isolated: select, claim, queue for the worker, bundle across, check, prepush as worker, one PR, nothing merged', async () => {
  const tmp = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-e2e-')));
  const sh = (cwd, ...args) => { const r = runGit('git', args, cwd); assert.equal(r.status, 0, `${args.join(' ')}: ${r.stderr}`); return r.stdout.trim(); };
  try {
    const origin = path.join(tmp, 'origin.git');
    const repo = path.join(tmp, 'repo');
    const local = path.join(tmp, 'local');
    const state = path.join(local, 'Unravis', 'factory');
    const root = path.join(tmp, 'UnravisWorker');
    for (const d of ['inbox', 'outbox', 'workspace', 'runtime', 'home']) fs.mkdirSync(path.join(root, d), { recursive: true });
    sh(tmp, 'init', '--bare', '-b', 'develop', origin);
    sh(tmp, 'init', '-b', 'develop', repo);
    for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'test'], ['commit.gpgsign', 'false']]) sh(repo, 'config', k, v);
    fs.mkdirSync(path.join(repo, 'docs'));
    fs.writeFileSync(path.join(repo, 'docs', 'BACKLOG.md'), BACKLOG);
    fs.mkdirSync(path.join(repo, 'internal', 'importer', 'nlog'), { recursive: true });
    fs.writeFileSync(path.join(repo, 'internal', 'importer', 'nlog', 'nlog.go'), 'package nlog\n');
    sh(repo, 'add', '.'); sh(repo, 'commit', '-m', 'init');
    sh(repo, 'remote', 'add', 'origin', origin); sh(repo, 'push', 'origin', 'develop'); sh(repo, 'fetch', 'origin');
    fs.mkdirSync(state, { recursive: true });
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ replenish: { enabled: true }, isolation: { root, claude: ['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Read,Edit'] } }));
    const prs = [];
    const run = (command, args, cwd) => {
      if (command !== 'gh') return runGit(command, args, cwd);
      if (args[1] === 'list') return { status: 0, stdout: JSON.stringify(prs) };
      prs.push({ url: 'https://github.com/o/r/pull/1', headRefOid: sh(repo, 'rev-parse', `refs/remotes/origin/${args[args.indexOf('--head') + 1]}`) });
      return { status: 0, stdout: 'https://github.com/o/r/pull/1\n' };
    };
    const iso = { root, maxProbeAgeHours: 24 };
    const isolation = () => ({ problem: null, iso });
    const wakes = [];
    const submit = (i, request) => { const r = submitIsolated(i, request, { run: () => { wakes.push(request.jobId); return { status: 0 }; } }); return r; };
    const env = { LOCALAPPDATA: local };
    let agent = null;
    const ciAgent = () => agent;
    const first = await replenish({ root: repo, env, run, act: true, now: NOW, pulls: [], isolation, submit, ciAgent, readUsageFacts: freshUsage });
    assert.deepEqual(first.started, [{ id: 'BL-11', lane: 'product', result: 'queued for the isolated worker' }]);
    const id = packetIdOf('BL-11');
    const request = JSON.parse(fs.readFileSync(path.join(root, 'inbox', `${id}.implement.1.json`), 'utf8'));
    assert.equal(request.claude[0], 'claude');
    assert.ok(request.claude.includes('Bash(git push:*)'), 'the runner\'s deny list goes with the request');
    assert.deepEqual(wakes, [`${id}.implement.1`]);
    assert.equal(fs.existsSync(path.join(state, 'packets')), false, 'no owner-run packet, no owner worktree');
    const second = await replenish({ root: repo, env, run, act: true, now: NOW + 60_000, pulls: [], isolation, submit, ciAgent, readUsageFacts: freshUsage });
    assert.equal(second.stop, 'all replenish slots are in flight');

    // The worker's turn, through the real launcher: it clones from the inbox bundle into its own workspace, "claude" commits there.
    const cfg = { root, home: path.join(root, 'home'), account: 'unravis-worker', sid: 'S-1-5-21-1', path: [], claude: 'claude', git: 'git', bash: 'bash', node: process.execPath };
    const exec = async (argv, { cwd, log }) => {
      if (argv[0] === 'claude') {
        fs.writeFileSync(path.join(cwd, 'internal', 'importer', 'nlog', 'queue.go'), 'package nlog\n');
        for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'w'], ['commit.gpgsign', 'false']]) sh(cwd, 'config', k, v);
        sh(cwd, 'add', '.'); sh(cwd, 'commit', '-q', '-m', 'BL-11: keep the queue');
        return 0;
      }
      if (argv[0] === 'bash') return 0;
      const r = runGit(argv[0], argv.slice(1), cwd); fs.writeSync(log, r.stderr ?? ''); return r.status;
    };
    const read = (argv, cwd) => { const r = runGit(argv[0], argv.slice(1), cwd); return r.status === 0 ? r.stdout.trim() : null; };
    assert.equal(await launchOne(path.join(root, 'runtime'), { cfg, endLeftovers: () => null, run: exec, read }), `${id}.implement.1`);
    const workHead = sh(path.join(root, 'workspace', id), 'rev-parse', 'HEAD');

    // Owner side: the bundle is fetched into quarantine and checked; prepush is queued for the worker at that head.
    const third = await replenish({ root: repo, env, run, act: true, now: NOW + 120_000, pulls: [], isolation, submit, ciAgent, readUsageFacts: freshUsage });
    assert.deepEqual(third.published, [{ id, stage: 'prepush' }]);
    assert.equal(sh(repo, 'rev-parse', `refs/factory/quarantine/${id}`), workHead);
    assert.equal(await launchOne(path.join(root, 'runtime'), { cfg, endLeftovers: () => null, run: exec, read }), `${id}.prepush.1`);
    // The PC's CI agent stopped refusing the worker's branches while prepush ran: nothing is pushed until it does again.
    agent = 'the CI agent on this PC does not refuse';
    await replenish({ root: repo, env, run, act: true, now: NOW + 150_000, pulls: [], isolation, submit, ciAgent, readUsageFacts: freshUsage });
    assert.equal(sh(repo, 'ls-remote', 'origin', `refs/heads/${branchOf('BL-11')}`), '');
    assert.equal(prs.length, 0);
    agent = null;
    const fourth = await replenish({ root: repo, env, run, act: true, now: NOW + 180_000, pulls: [], isolation, submit, ciAgent, readUsageFacts: freshUsage });
    assert.deepEqual(fourth.published, [{ id, stage: 'pr' }]);
    assert.equal(sh(repo, 'ls-remote', 'origin', `refs/heads/${branchOf('BL-11')}`).split('\t')[0], workHead);
    assert.equal(prs.length, 1);
    assert.equal(sh(origin, 'rev-parse', 'develop'), sh(repo, 'rev-parse', 'develop'), 'develop is untouched: nothing merged');
    const effort = measureEffort(state, NOW + 180_000, 7, iso);
    assert.equal(effort.product.jobs, 1, 'the isolated implement job counts as product effort');
    // A dry run does no full isolation check, so it looks at the links itself before it reads the worker's records.
    const dry = (links) => replenish({ root: repo, env, run, now: NOW + 180_000, pulls: [], links, submit, readUsageFacts: freshUsage });
    assert.equal((await dry(() => null)).share.product?.jobs, 1);
    assert.notEqual((await dry(() => 'links are open')).share?.product?.jobs, 1, 'the outbox is not read while links are open');
  } finally { cleanUp(tmp); }
});

test('isolated publish refuses denied paths and secrets in any pushed commit, before prepush', async () => {
  const tmp = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-deny-')));
  const sh = (cwd, ...args) => { const r = runGit('git', args, cwd); assert.equal(r.status, 0, `${args.join(' ')}: ${r.stderr}`); return r.stdout.trim(); };
  try {
    const repo = path.join(tmp, 'repo');
    const root = path.join(tmp, 'w');
    const dir = path.join(tmp, 'state');
    fs.mkdirSync(dir);
    sh(tmp, 'init', '-b', 'develop', repo);
    for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'test'], ['commit.gpgsign', 'false']]) sh(repo, 'config', k, v);
    // Every case below clones this repo. A background repack (git's own, after a commit or a push) deletes the pack a clone is
    // copying, and the clone then fails with "failed to copy file" (seen on CI, 25 Dec 2026).
    for (const [k, v] of [['gc.auto', '0'], ['maintenance.auto', 'false'], ['receive.autogc', 'false']]) sh(repo, 'config', k, v);
    fs.mkdirSync(path.join(repo, 'internal', 'importer', 'nlog'), { recursive: true });
    fs.writeFileSync(path.join(repo, 'internal', 'importer', 'nlog', 'nlog.go'), 'package nlog\n');
    fs.writeFileSync(path.join(repo, 'a.txt'), 'a\n'); sh(repo, 'add', '.'); sh(repo, 'commit', '-q', '-m', 'init');
    sh(repo, 'update-ref', 'refs/remotes/origin/develop', 'HEAD');
    const iso = { root };
    const cases = [
      [(ws) => { fs.mkdirSync(path.join(ws, '.github')); fs.writeFileSync(path.join(ws, '.github', 'x.yml'), 'a: 1\n'); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'add');
        sh(ws, 'rm', '-q', '.github/x.yml'); sh(ws, 'commit', '-q', '-m', 'drop'); }, /denied path \(\.github\/x\.yml\)/u],
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/conf.go'), 'const apiKey = "sk-abcdefghijklmnop1234"\n'); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'add');
        fs.writeFileSync(path.join(ws, 'internal/importer/nlog/conf.go'), 'package x\n'); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'rm'); }, /secret/u],
      // Git lists no files and no patch for a merge commit, so what one adds was invisible to both checks (review of 24 Dec 2026).
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/b.go'), 'b\n'); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'harmless');
        fs.mkdirSync(path.join(ws, '.github')); fs.writeFileSync(path.join(ws, '.github', 'x.yml'), 'a: 1\n'); sh(ws, 'add', '.');
        const tree = sh(ws, 'write-tree');
        sh(ws, 'reset', '-q', '--hard', sh(ws, 'commit-tree', tree, '-p', 'HEAD', '-p', 'origin/develop', '-m', 'merge')); }, /merge commit/u],
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/conf.go'), '++ apiKey = "sk-abcdefghijklmnop1234"\n'); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'plus'); }, /secret/u],
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/x.go'), Buffer.from([0, 1, 2, 0])); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'bin'); }, /binary file/u],
      // Second review of 24 Dec 2026: other names for a blocked path, text the pattern cannot read, and what travels besides the files.
      [(ws) => { const blob = sh(ws, 'hash-object', '-w', 'a.txt'); sh(ws, '-c', 'core.protectNTFS=false', 'update-index', '--add', '--cacheinfo', `100644,${blob},CLAUDE~1/settings.local.json`); sh(ws, 'commit', '-q', '-m', 'add'); }, /denied path \(CLAUDE~1/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'web/.claude/settings.json')), { recursive: true }); fs.writeFileSync(path.join(ws, 'web/.claude/settings.json'), '{}\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /denied path \(web\/\.claude/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'web/CLAUDE.md')), { recursive: true }); fs.writeFileSync(path.join(ws, 'web/CLAUDE.md'), 'x\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /denied path \(web\/CLAUDE\.md/u],
      // Files that make git-lfs or another AI tool act when somebody checks the branch out (third review).
      ...['.lfsconfig', 'web/.codex/config.toml', '.cursor/rules/a.mdc', '.vscode/tasks.json', '.husky/pre-commit', 'docs/GEMINI.md'].map((name) => [(ws) => {
        fs.mkdirSync(path.dirname(path.join(ws, name)), { recursive: true }); fs.writeFileSync(path.join(ws, name), 'x\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /denied path/u]),
      // Git shows a commit in the encoding it names; the pushed bytes still hold the plain value.
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/b.go'), 'x\n'); sh(ws, 'add', '.'); sh(ws, '-c', 'i18n.commitEncoding=IBM037', 'commit', '-q', '-m', `x ghp_${'a1'.repeat(18)}`); }, /secret-like/u],
      [(ws) => { fs.writeFileSync(path.join(ws, 'internal/importer/nlog/b.go'), 'x\n'); fs.writeFileSync(path.join(ws, '.git', 'msg'), Buffer.from([0x61, 0xe9, 0x62, 0x0a])); sh(ws, 'add', '.'); sh(ws, '-c', 'i18n.commitEncoding=ISO-8859-1', 'commit', '-q', '-F', '.git/msg'); }, /not plain UTF-8/u],
      [(ws) => { const blob = sh(ws, 'hash-object', '-w', 'a.txt'); sh(ws, '-c', 'core.protectNTFS=false', 'update-index', '--add', '--cacheinfo', `120000,${blob},internal/importer/nlog/link.go`); sh(ws, 'commit', '-q', '-m', 'add'); }, /link or a submodule/u],
      [(ws) => { const blob = sh(ws, 'hash-object', '-w', 'a.txt'); sh(ws, '-c', 'core.protectNTFS=false', 'update-index', '--add', '--cacheinfo', `160000,${sh(ws, 'rev-parse', 'HEAD')},internal/importer/nlog/sub.go`); sh(ws, 'commit', '-q', '-m', 'add'); }, /link or a submodule/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'internal/importer/nlog/u16.go')), { recursive: true }); fs.writeFileSync(path.join(ws, 'internal/importer/nlog/u16.go'), Buffer.concat([Buffer.from('x\n'.repeat(5000)), Buffer.from('sk-abcdefghijklmnop1234\n', 'utf16le')])); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /binary file/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'internal/importer/nlog/long.go')), { recursive: true }); fs.writeFileSync(path.join(ws, 'internal/importer/nlog/long.go'), 'eyJ-'.repeat(20_000)); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /line too long/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'internal/importer/nlog/big.go')), { recursive: true }); fs.writeFileSync(path.join(ws, 'internal/importer/nlog/big.go'), 'plain text\n'.repeat(110_000)); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /over 1 MiB/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'internal/importer/nlog/b.go')), { recursive: true }); fs.writeFileSync(path.join(ws, 'internal/importer/nlog/b.go'), 'b\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'use sk-abcdefghijklmnop1234'); }, /secret/u],
      [(ws) => { fs.mkdirSync(path.dirname(path.join(ws, 'docs/whatsnew/fragments/sk-abcdefghijklmnop1234.json')), { recursive: true }); fs.writeFileSync(path.join(ws, 'docs/whatsnew/fragments/sk-abcdefghijklmnop1234.json'), 'b\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /secret/u],
      // What the review of 24 Dec 2026 got through: code that runs elevated, builds, installs, updates or checks Unravis, or runs on merge.
      ...['web/src/App.svelte', 'web/package.json', 'desktop/src-tauri/src/main.rs', 'internal/masterkey/x.go', 'internal/authenticode/x.go', 'internal/update/x.go',
        'cmd/unravis-setup/main.go', 'cmd/unravis-releases/main.go', 'build.ps1', 'run.ps1', 'go.mod', 'cmd/unravis-ci/main.go', 'internal/localci/trust.go', '.gitattributes',
        'internal/evil/evil_test.go', 'internal/importer/nlog/testdata/x.json', 'internal/importer/nlog/new/x.go', 'internal/importer/nlog/x.s', 'internal/importer/nlog.go', 'internal/importer/x.go', 'internal/timeline/x.go', '.forge/x/state.json'].map((name) => [(ws) => {
        fs.mkdirSync(path.dirname(path.join(ws, name)), { recursive: true }); fs.writeFileSync(path.join(ws, name), 'x\n'); sh(ws, 'add', '-f', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, /denied path|may not change/u]),
      // Second review of 24 Dec 2026: Go code that acts as soon as the program that holds it starts, and a check that is taken away.
      ...[['package nlog\n\nfunc init() {}\n', /init function/u], ['package nlog\n\nimport "os/exec"\n', /imports os\/exec/u]].map(([text, why]) => [(ws) => {
        fs.writeFileSync(path.join(ws, 'internal/importer/nlog/x.go'), text); sh(ws, 'add', '.'); sh(ws, 'commit', '-q', '-m', 'add'); }, why]),
      [(ws) => { sh(ws, 'rm', '-q', 'internal/importer/nlog/nlog.go'); sh(ws, 'commit', '-q', '-m', 'drop'); }, /deletes a file/u],
    ];
    let n = 0;
    for (const [work, reason] of cases) {
      n++;
      const ws = path.join(tmp, `ws${n}`);
      sh(tmp, 'clone', '-q', '-b', 'develop', repo, ws);
      for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'w'], ['commit.gpgsign', 'false']]) sh(ws, 'config', k, v);
      sh(ws, 'switch', '-q', '-c', branchOf('BL-11'));
      work(ws);
      const jobId = `rp-bl-11.implement.${n}`;
      fs.mkdirSync(path.join(root, 'outbox', 'jobs', jobId), { recursive: true });
      sh(ws, 'bundle', 'create', path.join(root, 'outbox', 'jobs', jobId, 'work.bundle'), `origin/develop..${branchOf('BL-11')}`);
      const entry = { id: 'rp-bl-11', publish: { id: 'rp-bl-11', isolated: true, item: 'BL-11', branch: branchOf('BL-11'), stage: 'implement', jobId } };
      const submitted = [];
      const stage = await publishIsolated(entry, { repo, dir, run: runGit, now: NOW, iso, submit: (i, r) => submitted.push(r),
        state: () => ({ state: 'done', done: { status: 'passed' } }) });
      assert.equal(stage, 'failed');
      assert.match(JSON.parse(fs.readFileSync(path.join(dir, 'rp-bl-11.json'), 'utf8')).reason, reason);
      assert.deepEqual(submitted, [], 'no prepush for refused work');
    }
  } finally { cleanUp(tmp); }
});

test('level-two switches narrow, never raise: absent keys keep today\'s behaviour, an unreadable file switches all off', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-l2-'));
  const all = (v) => Object.fromEntries(LEVEL_TWO_ACTORS.map((k) => [k, v]));
  try {
    assert.deepEqual(readLevelTwo({ LOCALAPPDATA: tmp }), all(true));
    const state = path.join(tmp, 'Unravis', 'factory');
    fs.mkdirSync(state, { recursive: true });
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ levelTwo: all(false), replenish: { enabled: true } }));
    assert.deepEqual(readLevelTwo({ LOCALAPPDATA: tmp }), all(false), 'only replenishment on: every other L2 actor asleep');
    for (const actor of ['check', 'verify', 'implement', 'dispatch', 'merge']) assert.equal(actorAllowed({ LOCALAPPDATA: tmp }, actor), false);
    fs.writeFileSync(path.join(state, 'continuity.json'), '{ broken');
    assert.deepEqual(readLevelTwo({ LOCALAPPDATA: tmp }), all(false));
  } finally { cleanUp(tmp); }
});

test('the worker\'s bundle is copied only as the plain file lstat saw, never followed', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-copy-'));
  try {
    const src = path.join(tmp, 'work.bundle');
    fs.writeFileSync(src, 'bundle bytes');
    const out = copyWorkerFile(src, path.join(tmp, 'q', 'x.bundle'));
    assert.equal(fs.readFileSync(out, 'utf8'), 'bundle bytes');
    fs.mkdirSync(path.join(tmp, 'dir.bundle'));
    assert.throws(() => copyWorkerFile(path.join(tmp, 'dir.bundle'), path.join(tmp, 'q', 'y')), /not a plain file/u);
    const link = path.join(tmp, 'link.bundle');
    let linked = true;
    try { fs.symlinkSync(src, link, 'file'); } catch { linked = false; } // creating links may need a privilege on Windows
    if (linked) assert.throws(() => copyWorkerFile(link, path.join(tmp, 'q', 'z')), /not a plain file/u);
    const junction = path.join(tmp, 'j.bundle');
    fs.symlinkSync(path.join(tmp, 'q'), junction, 'junction');
    assert.throws(() => copyWorkerFile(junction, path.join(tmp, 'q', 'w')), /not a plain file/u);
  } finally { cleanUp(tmp); }
});
