import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { hubBatchActions } from './hub-batch.mjs';
import { readHubJobs } from '../observe/hub.mjs';
import { jobToEntry } from '../sweep/hub-jobs.mjs';

const now = Date.parse('2026-12-10T12:00:00.000Z');
const day = 86400000;
const job = (id, changes = {}) => ({
  id, status: 'done', owner: 'claude-code',
  created: (now - 2 * day) / 1000, finished: (now - day) / 1000, ...changes,
});
const jobs = (count) => Array.from({ length: count }, (_, i) => job(i + 1));
const ledgerEntry = (entry, changes = {}) => ({ ...jobToEntry('remote', entry), ...changes });

// Use the observer's actual envelope and job projection without network access.
async function facts(entries, at = now) {
  const hub = await readHubJobs({ name: 'remote' }, {
    now: () => at, get: async () => ({ ok: true, data: { items: entries, total: entries.length } }),
  });
  return { generatedAt: new Date(at).toISOString(), hub: { remote: hub } };
}

test('four-jobs-no-action', async () => {
  assert.deepEqual(hubBatchActions(await facts(jobs(4)), []), []);
});

test('five-jobs-one-action', async () => {
  const raw = jobs(5);
  const input = await facts(raw);
  const ledger = raw.map((entry) => ledgerEntry(entry));
  const before = structuredClone({ input, ledger });
  const actions = hubBatchActions(input, ledger);
  assert.equal(actions.length, 1);
  const [entry] = actions;
  const ids = raw.map(({ id }) => `hub-remote-${id}`).sort();
  assert.equal(entry.key, `hub-batch-${createHash('sha256').update(JSON.stringify(ids)).digest('hex')}`);
  assert.equal(entry.id, createHash('sha256').update(entry.key).digest('hex'));
  assert.equal(entry.kind, 'claude');
  assert.equal(entry.item, null);
  assert.equal(entry.requestTemplate.kind, 'judge');
  assert.deepEqual(entry.requestTemplate.context.jobs, ids);
  assert.equal(entry.guard.level, 2);
  assert.equal(entry.since, new Date(now - 2 * day).toISOString());
  assert.deepEqual({ input, ledger }, before);
});

test('twenty-jobs-still-one', async () => {
  const [entry, ...extra] = hubBatchActions(await facts(jobs(20)), []);
  assert.deepEqual(extra, []);
  assert.equal(entry.requestTemplate.context.jobs.length, 20);
  assert.match(entry.why, /20 hub jobs/u);
});

test('same-jobs-same-key-across-days', async () => {
  const raw = jobs(5);
  const first = hubBatchActions(await facts(raw), []);
  const next = hubBatchActions(await facts([...raw].reverse(), now + day), []);
  assert.equal(first.length, 1);
  assert.equal(next.length, 1);
  assert.equal(first[0].key, next[0].key);
  assert.equal(first[0].id, next[0].id);
  assert.deepEqual(first[0].requestTemplate.context.jobs, next[0].requestTemplate.context.jobs);
});

test('new-job-new-key', async () => {
  const raw = jobs(5);
  const first = hubBatchActions(await facts(raw), [])[0];
  const next = hubBatchActions(await facts([...raw, job(6)]), [])[0];
  assert.notEqual(first.key, next.key);
  assert.equal(next.requestTemplate.context.jobs.length, 6);
});

test('age-outcomes-and-status-are-filtered', async () => {
  const raw = [
    ...jobs(5), job('boundary', { created: (now - day) / 1000, finished: now / 1000 }),
    job('young', { created: (now - day + 1000) / 1000, finished: now / 1000 }),
    job('running', { status: 'running', finished: null }),
    job('future', { created: now / 1000 + 1, finished: now / 1000 + 2 }),
    job('bad-time', { created: null }),
    job('failed', { status: 'failed' }),
  ];
  const ledger = [ledgerEntry(raw[0], { outcome: 'accepted' }), ledgerEntry(raw[1], { outcome: 'unknown' }),
    ledgerEntry(raw[2], { outcome: 'pending' })];
  const [entry] = hubBatchActions(await facts(raw), ledger);
  assert.deepEqual(entry.requestTemplate.context.jobs, ['hub-remote-2', 'hub-remote-3', 'hub-remote-4', 'hub-remote-5', 'hub-remote-failed']);
  assert.deepEqual(hubBatchActions(await facts(raw.slice(0, 5)), ledger), []);
  const justOlder = job('older', { created: (now - day - 1000) / 1000, finished: now / 1000 });
  assert.equal(hubBatchActions(await facts([...raw.slice(0, 5), justOlder]), ledger).length, 1);
});

test('resolved-legacy-and-conflicting-records-are-not-rejudged', async () => {
  const raw = jobs(5);
  const unresolved = ledgerEntry(raw[0]);
  const verified = { ...ledgerEntry(raw[0]), id: '2026-12-08-hub-1', notes: 'Hub job 1.', outcome: 'reworked', basis: 'claude-verified' };
  assert.deepEqual(hubBatchActions(await facts(raw), [unresolved, verified]), []);
  for (const outcome of ['accepted', 'rejected', 'reworked', 'abandoned']) {
    assert.deepEqual(hubBatchActions(await facts(raw), [ledgerEntry(raw[0], { outcome })]), []);
  }
});

test('unknown-and-incomplete-inputs-fail-closed', async () => {
  const input = await facts(jobs(5));
  assert.deepEqual(hubBatchActions(input, null), []);
  assert.deepEqual(hubBatchActions(input, [{}]), []);
  for (const change of [
    { generatedAt: 'not a clock' }, { generatedAt: '2026-12-10' },
    { hub: { unknown: true } }, { hub: { remote: { unknown: true } } },
    { hub: { remote: { value: { ...input.hub.remote.value, truncated: true } } } },
    { hub: { remote: { value: { ...input.hub.remote.value, duplicates: 1 } } } },
    { hub: { remote: input.hub.remote, local: { unknown: true } } },
  ]) assert.deepEqual(hubBatchActions({ ...input, ...change }, []), []);
});

test('sources-distinguish-job-ids-and-no-collision', async () => {
  const remote = await facts(jobs(4));
  const local = await readHubJobs({ name: 'local' }, {
    now: () => now, get: async () => ({ ok: true, data: { items: [job(1)], total: 1 } }),
  });
  const [entry] = hubBatchActions({ ...remote, hub: { remote: remote.hub.remote, local } }, []);
  assert.deepEqual(entry.requestTemplate.context.jobs, ['hub-local-1', 'hub-remote-1', 'hub-remote-2', 'hub-remote-3', 'hub-remote-4']);
  assert.deepEqual(hubBatchActions({ ...remote, hub: { remote: remote.hub.remote, local } }, [
    ledgerEntry(job(1), { outcome: 'accepted' }),
  ]), []);
});

test('paged-hub-and-later-outcome-change-the-batch', async () => {
  const raw = jobs(150);
  let calls = 0;
  const hub = await readHubJobs({ name: 'remote' }, {
    now: () => now,
    get: async (_hub, route) => {
      calls++;
      const offset = Number(new URL(route, 'https://example.test').searchParams.get('offset'));
      return { ok: true, data: { items: raw.slice(offset, offset + 60), total: raw.length } };
    },
  });
  const input = { generatedAt: new Date(now).toISOString(), hub: { remote: hub } };
  const first = hubBatchActions(input, []);
  assert.equal(calls, 3);
  assert.equal(first.length, 1);
  assert.equal(first[0].requestTemplate.context.jobs.length, 150);
  const next = hubBatchActions(input, [ledgerEntry(raw[149], { outcome: 'accepted' })]);
  assert.equal(next.length, 1);
  assert.equal(next[0].requestTemplate.context.jobs.length, 149);
  assert.notEqual(first[0].key, next[0].key);
  assert.ok(!next[0].requestTemplate.context.jobs.includes('hub-remote-150'));
});
