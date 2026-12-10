import assert from 'node:assert/strict';
import { fork, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { once } from 'node:events';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { readHubJobs } from '../observe/hub.mjs';
import { at, old, setup } from './fixtures/chaos/harness.mjs';

const childFile = fileURLToPath(new URL('./fixtures/chaos/child.mjs', import.meta.url));
const diagnoses = (plan) => plan.filter((entry) => entry.kind === 'claude' && entry.requestTemplate?.promptRef === 'diagnose');
const advances = (plan) => plan.filter((entry) => entry.command?.type === 'advance');

function fixture(t, options) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-chaos-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  const git = spawnSync('git', ['init', '-q', root], { encoding: 'utf8', windowsHide: true });
  assert.equal(git.status, 0, git.stderr);
  fs.mkdirSync(path.join(root, '.forge'));
  fs.mkdirSync(path.join(root, 'docs'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), '## Planned now\n');
  return setup(root, options);
}

async function uninterrupted(t, options) {
  const f = fixture(t, options);
  const first = await f.pass();
  const next = await f.pass();
  return { f, first, next, requests: await f.store.listRequests() };
}

test('kill-between-actions-converges', async (t) => {
  const baseline = await uninterrupted(t);
  assert.equal(diagnoses(baseline.first.plan).length, 2);
  assert.equal(baseline.requests.length, 2);
  const f = fixture(t);
  const child = fork(childFile, [f.root], { stdio: ['ignore', 'ignore', 'pipe', 'ipc'], windowsHide: true });
  t.after(() => { if (child.exitCode === null && child.signalCode === null) child.kill(); });
  const closed = once(child, 'close');
  const [message] = await once(child, 'message');
  assert.deepEqual(message, { event: 'between', requests: 1 });
  const before = await f.store.listRequests();
  assert.equal(before.length, 1);
  await assert.rejects(f.pass(), (error) => error.code === 'CONDUCTOR_RUNNING');
  assert.equal(child.kill(), true);
  await closed;
  const replay = await f.pass({ now: () => at + 11 * 60_000 });
  assert.equal(diagnoses(replay.plan).length, 1);
  const after = await f.store.listRequests();
  assert.deepEqual(after.map((row) => row.id).sort(), baseline.requests.map((row) => row.id).sort());
  assert.deepEqual(after.find((row) => row.id === before[0].id), before[0]);
  assert.deepEqual((await f.pass()).plan, baseline.next.plan);
});

test('twice-no-duplicate', async (t) => {
  const baseline = await uninterrupted(t);
  const f = fixture(t);
  const first = await f.pass();
  assert.equal(diagnoses(first.plan).length, 2);
  const before = await f.store.listRequests();
  assert.equal(before.length, 2);
  const second = await f.pass();
  assert.equal(diagnoses(second.plan).length, 0);
  assert.deepEqual(await f.store.listRequests(), before);
  assert.deepEqual(second.plan, baseline.next.plan);
  assert.deepEqual(before.map((row) => row.id).sort(), baseline.requests.map((row) => row.id).sort());
  assert.deepEqual((await f.pass()).plan, second.plan);
});

test('two-at-once-one-runs', async (t) => {
  const baseline = await uninterrupted(t);
  const f = fixture(t);
  let enter, release;
  const entered = new Promise((resolve) => { enter = resolve; });
  const blocked = new Promise((resolve) => { release = resolve; });
  const first = f.pass({ getFacts: async () => { enter(); await blocked; return structuredClone(f.facts); } });
  await entered;
  try {
    await assert.rejects(f.pass(), (error) => error.code === 'CONDUCTOR_RUNNING');
  } finally { release(); }
  assert.equal(diagnoses((await first).plan).length, 2);
  assert.deepEqual((await f.store.listRequests()).map((row) => row.id).sort(),
    baseline.requests.map((row) => row.id).sort());
  assert.deepEqual((await f.pass()).plan, baseline.next.plan);
});

test('stale-evidence-not-counted', async (t) => {
  const f = fixture(t, { count: 1, failed: false });
  const baseline = await f.pass({}, false);
  assert.equal(advances(baseline.plan).length, 1);
  f.facts.items['item-1'].packets.rev = old;
  const stale = await f.pass();
  assert.equal(advances(stale.plan).length, 0);
  assert.ok(stale.plan.some((entry) => entry.why === 'packets-verified is unknown'));
  assert.equal(stale.results.some((entry) => entry.result === 'committed-local'), false);
  f.facts.items['item-1'].packets.rev = f.facts.github.value.pulls[0].head.sha;
  assert.deepEqual((await f.pass({}, false)).plan, baseline.plan);
});

test('dependency-unmerged-blocks', async (t) => {
  const f = fixture(t, { count: 0 });
  const backlog = path.join(f.root, 'docs', 'BACKLOG.md');
  const write = (done) => fs.writeFileSync(backlog, `## Planned now
- [${done ? 'x' : ' '}] BL-1 Dependency
- [ ] BL-2 Improve documentation depends on BL-1; Write scope: docs/example.md; Definition of done: Document the command; Proof: node --test
`);
  write(false);
  f.facts.github.value.pulls.push({ number: 9, state: 'open', title: 'BL-1', body: null, merged_at: null,
    head: { ref: 'dependency', sha: old } });
  const blocked = await f.pass();
  assert.equal(blocked.plan.some((entry) => entry.item === 'bl-2'), false);
  assert.deepEqual(await f.store.listRequests(), []);
  // A checked backlog line alone is not proof that the dependency merged.
  write(true);
  const premature = await f.pass();
  assert.equal(premature.plan.some((entry) => entry.item === 'bl-2' && entry.kind === 'claude'), false);
  assert.deepEqual(await f.store.listRequests(), []);
  f.facts.github.value.pulls[0].state = 'closed';
  f.facts.github.value.pulls[0].merged_at = new Date(at).toISOString();
  const recovered = await f.pass();
  assert.ok(recovered.plan.some((entry) => entry.item === 'bl-2' && entry.kind === 'claude'));
  assert.equal((await f.store.listRequests()).length, 1);
  const reference = fixture(t, { count: 0 });
  fs.writeFileSync(path.join(reference.root, 'docs', 'BACKLOG.md'), fs.readFileSync(backlog));
  reference.facts.github = structuredClone(f.facts.github);
  await reference.pass();
  assert.deepEqual((await f.pass()).plan, (await reference.pass()).plan);
});

test('hub-down-unknown-not-advance', async (t) => {
  const f = fixture(t, { count: 0 });
  const jobs = Array.from({ length: 61 }, (_, i) => ({
    id: String(i), status: 'done', created: Math.floor(at / 1000) - 100000,
    finished: Math.floor(at / 1000) - 90000,
  }));
  let offline = true, pages = 0;
  const get = async (_hub, route) => {
    pages++;
    if (route.includes('offset=60') && offline) return { ok: false, reason: 'hub unavailable' };
    return { ok: true, data: { items: route.includes('offset=60') ? jobs.slice(60) : jobs.slice(0, 60), total: jobs.length } };
  };
  const getFacts = async () => ({ ...structuredClone(f.facts),
    hub: { remote: await readHubJobs({ name: 'remote' }, { get, now: () => at }) } });
  const failed = await f.pass({ getFacts });
  assert.equal(pages, 2);
  assert.equal(failed.plan.some((entry) => entry.requestTemplate?.promptRef === 'hub-outcomes'), false);
  assert.equal(advances(failed.plan).length, 0);
  assert.ok(failed.plan.some((entry) => entry.command?.content?.health.some((row) => row.kind === 'hub-unknown')));
  assert.deepEqual(await f.store.listRequests(), []);
  offline = false;
  const recovered = await f.pass({ getFacts });
  assert.ok(recovered.plan.some((entry) => entry.requestTemplate?.promptRef === 'hub-outcomes'));
  const reference = fixture(t, { count: 0 });
  const uninterrupted = await reference.pass({ getFacts: async () => ({ ...structuredClone(reference.facts),
    hub: { remote: await readHubJobs({ name: 'remote' }, { get, now: () => at }) } }) });
  assert.deepEqual(recovered.plan, uninterrupted.plan);
  assert.deepEqual((await f.pass({ getFacts })).plan, recovered.plan);
});

test('corrupt-state-refused', async (t) => {
  const baseline = await uninterrupted(t);
  const f = fixture(t);
  const dir = path.join(f.local, 'requests');
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, `${createHash('sha256').update('damaged').digest('hex')}.json`);
  fs.writeFileSync(file, '{broken');
  const refused = await f.pass();
  assert.equal(diagnoses(refused.plan).length, 0);
  assert.ok(refused.plan.some((entry) => entry.why === 'Running jobs are unknown'));
  assert.equal(fs.readFileSync(file, 'utf8'), '{broken');
  fs.unlinkSync(file);
  assert.equal(diagnoses((await f.pass()).plan).length, 2);
  assert.deepEqual((await f.pass()).plan, baseline.next.plan);
  assert.deepEqual((await f.store.listRequests()).map((row) => row.id).sort(),
    baseline.requests.map((row) => row.id).sort());
});

test('pause-midway-stops', async (t) => {
  const baseline = await uninterrupted(t);
  const f = fixture(t);
  let reads = 0;
  const partial = await f.pass({ getRequests: async () => {
    const requests = await f.store.listRequests();
    if (++reads === 3) fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
    return requests;
  } });
  assert.equal(diagnoses(partial.plan).length, 2);
  const before = await f.store.listRequests();
  assert.equal(before.length, 1);
  assert.equal(partial.results.filter((entry) => entry.result === 'queued').length, 1);
  assert.equal((await f.pass()).results.filter((entry) => entry.result === 'queued').length, 0);
  assert.deepEqual(await f.store.listRequests(), before);
  fs.unlinkSync(path.join(f.local, 'PAUSE'));
  assert.equal(diagnoses((await f.pass()).plan).length, 1);
  assert.deepEqual((await f.pass()).plan, baseline.next.plan);
  assert.deepEqual((await f.store.listRequests()).map((row) => row.id).sort(),
    baseline.requests.map((row) => row.id).sort());
});
