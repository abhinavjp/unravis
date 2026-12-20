// Product replenishment (BL-1236): selection, claims, capacity, usage, effort share, and one claim-to-PR cycle in a temporary repository.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { buildQueue } from '../queue.mjs';
import { branchOf, DEFAULTS, measureEffort, packetFor, packetIdOf, planReplenish, publishPacket, replenish, runGit, tokensOf } from './replenish.mjs';
import { validatePacket } from '../watchdog/lib/packets.mjs';

const NOW = Date.parse('2026-12-20T10:00:00Z');
const config = { ...DEFAULTS, enabled: true, maxActive: 2, maxStartsPer5h: 2, maxStartsPerDay: 4 };
const none = { product: { ms: 0, tokens: 0 }, enablement: { ms: 0, tokens: 0 } };
const BACKLOG = [
  '## Planned now (owner wants these built)',
  '- [ ] **BL-10** Parse the recorder timestamps in UTC in `internal/recorder/clock.go` and keep the offset.',
  '- [ ] **BL-11** [Must] Recorder keeps its queue across restarts. Moved: rc.90 -> rc.91',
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
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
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
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

// A real repository, a real worktree, real git push to a local bare origin; gh and the prepush job are stand-ins.
test('select, claim, dispatch (packet), no duplicate, then verify and open one PR', async () => {
  const tmp = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'replenish-e2e-')));
  const sh = (cwd, ...args) => { const r = runGit('git', args, cwd); assert.equal(r.status, 0, `${args.join(' ')}: ${r.stderr}`); return r.stdout.trim(); };
  try {
    const origin = path.join(tmp, 'origin.git');
    const repo = path.join(tmp, 'repo');
    const local = path.join(tmp, 'local');
    const state = path.join(local, 'Unravis', 'factory');
    const roots = path.join(tmp, 'workers');
    fs.mkdirSync(roots, { recursive: true });
    sh(tmp, 'init', '--bare', '-b', 'develop', origin);
    sh(tmp, 'init', '-b', 'develop', repo);
    for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'test'], ['commit.gpgsign', 'false']]) sh(repo, 'config', k, v);
    fs.mkdirSync(path.join(repo, 'docs'));
    fs.writeFileSync(path.join(repo, 'docs', 'BACKLOG.md'), BACKLOG);
    sh(repo, 'add', '.'); sh(repo, 'commit', '-m', 'init');
    sh(repo, 'remote', 'add', 'origin', origin); sh(repo, 'push', 'origin', 'develop'); sh(repo, 'fetch', 'origin');
    fs.mkdirSync(state, { recursive: true });
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ ai: { command: ['node', 'worker.mjs'], allowedRoots: [roots] },
      replenish: { enabled: true } }));
    const prs = [];
    const run = (command, args, cwd) => {
      if (command !== 'gh') return runGit(command, args, cwd);
      if (args[1] === 'list') return { status: 0, stdout: JSON.stringify(prs) };
      prs.push({ url: 'https://github.com/o/r/pull/1', headRefOid: sh(repo, 'rev-parse', `refs/remotes/origin/${args[args.indexOf('--head') + 1]}`) });
      return { status: 0, stdout: 'https://github.com/o/r/pull/1\n' };
    };
    const env = { LOCALAPPDATA: local };
    const first = await replenish({ root: repo, env, run, act: true, now: NOW, pulls: [] });
    assert.deepEqual(first.started, [{ id: 'BL-11', lane: 'product', result: 'packet added' }]);
    const id = packetIdOf('BL-11');
    const worktree = path.join(roots, id);
    assert.equal(sh(worktree, 'rev-parse', '--abbrev-ref', 'HEAD'), branchOf('BL-11'));
    const second = await replenish({ root: repo, env, run, act: true, now: NOW + 60_000, pulls: [] });
    // A failed worktree add leaves no branch or claim behind (it would claim the item for good).
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ ai: { command: ['node', 'worker.mjs'], allowedRoots: [roots] },
      replenish: { enabled: true, maxActive: 2, maxStartsPer5h: 2 } }));
    const failed = await replenish({ root: repo, env, run, act: true, now: NOW + 120_000, pulls: [],
      addRun: (c, a, cwd) => { runGit(c, ['branch', branchOf('BL-10'), 'origin/develop'], cwd); return { status: 128, stdout: '' }; } });
    assert.deepEqual(failed.started, [{ id: 'BL-10', result: 'worktree could not be created' }]);
    assert.equal(runGit('git', ['rev-parse', '--verify', '--quiet', `refs/heads/${branchOf('BL-10')}`], repo).status, 1);
    assert.equal(fs.existsSync(path.join(state, 'replenish', 'claims', packetIdOf('BL-10'), 'owner')), false);
    fs.writeFileSync(path.join(state, 'continuity.json'), JSON.stringify({ ai: { command: ['node', 'worker.mjs'], allowedRoots: [roots] },
      replenish: { enabled: true } }));
    assert.equal(second.stop, 'all replenish slots are in flight');
    assert.equal(fs.readFileSync(path.join(state, 'replenish', 'claims.jsonl'), 'utf8').trim().split('\n').length, 1);

    // The worker's turn: it commits on its branch and the packet runner marks the packet complete.
    fs.mkdirSync(path.join(worktree, 'internal'));
    fs.writeFileSync(path.join(worktree, 'internal', 'queue.go'), 'package internal\n');
    for (const [k, v] of [['user.email', 't@example.invalid'], ['user.name', 'test']]) sh(worktree, 'config', k, v);
    sh(worktree, 'add', '.'); sh(worktree, 'commit', '-m', 'BL-11: keep the queue');
    fs.writeFileSync(path.join(state, 'packets', id, 'progress.json'), JSON.stringify({ schema: 1, id, steps: { implement: { status: 'done' } }, history: [], completedAt: new Date(NOW).toISOString() }));

    const entry = { id, item: 'BL-11', ours: true, packet: JSON.parse(fs.readFileSync(path.join(state, 'packets', id, 'packet.json'), 'utf8')) };
    const started = [];
    const opts = { repo, stateDir: state, dir: path.join(state, 'replenish'), run, now: NOW,
      start: async (job) => { started.push(job); }, status: () => ({ state: 'done', done: { status: 'passed' } }) };
    assert.equal(await publishPacket(entry, opts), 'prepush');
    assert.equal(started.length, 1);
    assert.equal(started[0].inheritEnv, false, 'the worktree\'s prepush runs without credentials');
    entry.publish = JSON.parse(fs.readFileSync(path.join(state, 'replenish', `${id}.json`), 'utf8'));
    assert.equal(await publishPacket(entry, opts), 'pr');
    assert.equal(sh(repo, 'ls-remote', 'origin', `refs/heads/${branchOf('BL-11')}`).split('\t')[0], sh(worktree, 'rev-parse', 'HEAD'));
    assert.equal(prs.length, 1);
    assert.equal(sh(origin, 'rev-parse', 'develop'), sh(repo, 'rev-parse', 'develop'), 'develop is untouched: nothing merged');

    // Denied paths are refused before any check runs.
    const bad = { ...entry, publish: undefined };
    fs.mkdirSync(path.join(worktree, 'tools', 'factory'), { recursive: true });
    fs.writeFileSync(path.join(worktree, 'tools', 'factory', 'x.mjs'), '');
    sh(worktree, 'add', '.'); sh(worktree, 'commit', '-m', 'BL-11: touch factory');
    fs.rmSync(path.join(state, 'replenish', `${id}.json`));
    assert.equal(await publishPacket(bad, opts), 'failed');
    assert.match(JSON.parse(fs.readFileSync(path.join(state, 'replenish', `${id}.json`), 'utf8')).reason, /denied path/u);

    // Every pushed commit is checked: a secret or denied path added and then removed again still fails.
    const reason = () => JSON.parse(fs.readFileSync(path.join(state, 'replenish', `${id}.json`), 'utf8')).reason;
    sh(worktree, 'reset', '--hard', entry.publish.head);
    fs.writeFileSync(path.join(worktree, 'internal', 'conf.go'), 'package internal\nconst apiKey = "sk-abcdefghijklmnop1234"\n');
    sh(worktree, 'add', '.'); sh(worktree, 'commit', '-m', 'BL-11: add');
    fs.writeFileSync(path.join(worktree, 'internal', 'conf.go'), 'package internal\n');
    sh(worktree, 'add', '.'); sh(worktree, 'commit', '-m', 'BL-11: remove');
    fs.rmSync(path.join(state, 'replenish', `${id}.json`));
    assert.equal(await publishPacket(bad, opts), 'failed');
    assert.match(reason(), /secret/u);
    sh(worktree, 'reset', '--hard', entry.publish.head);
    fs.mkdirSync(path.join(worktree, '.github'));
    fs.writeFileSync(path.join(worktree, '.github', 'x.yml'), 'a: 1\n');
    sh(worktree, 'add', '.'); sh(worktree, 'commit', '-m', 'BL-11: add workflow');
    sh(worktree, 'rm', '-q', '.github/x.yml'); sh(worktree, 'commit', '-m', 'BL-11: drop workflow');
    fs.rmSync(path.join(state, 'replenish', `${id}.json`));
    assert.equal(await publishPacket(bad, opts), 'failed');
    assert.match(reason(), /denied path \(\.github\/x\.yml\)/u);

    // A worktree whose .git points at a git folder the worker wrote is refused before git runs there.
    sh(worktree, 'reset', '--hard', entry.publish.head);
    const fake = path.join(tmp, 'fake-repo');
    sh(tmp, 'init', '-b', 'develop', fake);
    const dotgit = path.join(worktree, '.git');
    const original = fs.readFileSync(dotgit, 'utf8');
    // Git marks .git hidden on Windows, where a plain write is refused: rewrite it in place.
    const rewrite = (text) => { const fd = fs.openSync(dotgit, 'r+'); fs.ftruncateSync(fd, 0); fs.writeSync(fd, text, 0); fs.closeSync(fd); };
    rewrite(`gitdir: ${path.join(fake, '.git')}\n`);
    fs.rmSync(path.join(state, 'replenish', `${id}.json`));
    assert.equal(await publishPacket(bad, opts), 'failed');
    assert.match(reason(), /git folder is not this repository's/u);
    rewrite(original);
  } finally { fs.rmSync(tmp, { recursive: true, force: true }); }
});
