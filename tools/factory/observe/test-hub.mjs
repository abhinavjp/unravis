import test from 'node:test';
import assert from 'node:assert/strict';
import { readHubJobs } from './hub.mjs';
import { Budget } from './lib.mjs';

const hub = { name: 'fixture' };
const makeJobs = (count) => Array.from({ length: count }, (_, id) => ({ id, status: 'done', created: 100 }));
const jobs = makeJobs(150);
const pager = (jobs, routes = []) => async (_hub, route) => {
  routes.push(route);
  const query = new URL(route, 'http://fixture').searchParams;
  const offset = Number(query.get('offset'));
  return { ok: true, data: { items: jobs.slice(offset, offset + Number(query.get('limit'))), total: jobs.length } };
};

test('150-jobs-paged', async () => {
  const routes = [];
  const result = await readHubJobs(hub, { get: pager(jobs, routes), now: () => 200000 });
  assert.equal(result.value.jobs.length, 150);
  assert.equal(result.value.jobs[149].id, 149);
  assert.equal(result.value.jobs[0].status, 'done');
  assert.equal(result.value.jobs[0].ageMs, 100000);
  assert.equal(result.value.truncated, false);
  assert.equal(result.value.duplicates, 0);
  assert.deepEqual(routes, ['/api/jobs?limit=60&offset=0', '/api/jobs?limit=60&offset=60', '/api/jobs?limit=60&offset=120']);
});

test('cap-truncated-flag', async () => {
  const result = await readHubJobs(hub, { get: pager(jobs), cap: 70 });
  assert.equal(result.value.jobs.length, 70);
  assert.equal(result.value.truncated, true);
  const capped = await readHubJobs(hub, { get: pager(makeJobs(1200)), cap: 1200 });
  assert.equal(capped.value.jobs.length, 1000);
  assert.equal(capped.value.truncated, true);
});

test('total-completes-full-page', async () => {
  const routes = [];
  const result = await readHubJobs(hub, { get: pager(jobs, routes), cap: 150 });
  assert.equal(result.value.jobs.length, 150);
  assert.equal(result.value.truncated, false);
  assert.equal(routes.length, 3);

  routes.length = 0;
  const fullPage = await readHubJobs(hub, { get: pager(jobs.slice(0, 60), routes) });
  assert.equal(fullPage.value.jobs.length, 60);
  assert.equal(fullPage.value.truncated, false);
  assert.equal(routes.length, 1);
});

test('missing-total-falls-back-to-one-page', async () => {
  const routes = [];
  const unverified = await readHubJobs(hub, {
    get: async (_hub, route) => {
      routes.push(route);
      return { ok: true, data: jobs.slice(0, 60) };
    },
  });
  assert.equal(unverified.value.jobs.length, 60);
  assert.equal(unverified.value.truncated, true);
  assert.deepEqual(routes, ['/api/jobs?limit=60&offset=0']);
});

test('duplicates-across-pages-are-skipped', async () => {
  const routes = [];
  const shifted = [...jobs.slice(0, 60), { ...jobs[59], status: 'failed' }, ...jobs.slice(60)];
  const result = await readHubJobs(hub, { get: pager(shifted, routes) });
  assert.deepEqual(result.value.jobs.map(({ id }) => id), jobs.map(({ id }) => id));
  assert.equal(result.value.jobs[59].status, 'done');
  assert.equal(result.value.duplicates, 1);
  assert.equal(result.value.truncated, false);
  assert.deepEqual(routes, ['/api/jobs?limit=60&offset=0', '/api/jobs?limit=60&offset=60', '/api/jobs?limit=60&offset=120']);
});

test('job-record-only-contains-observer-fields', async () => {
  const job = {
    id: 'a', status: 'failed', created: 100, started: 110, finished: 120, lane: 'test', owner: 'fixture',
    title: 'Example', error_class: 'timeout', text: 'body', stderr_tail: 'stderr', partial_output: 'output',
    history: [], run_args: {}, notify_url: 'https://fixture.invalid', context_meta: {}, error: 'raw error', extra: true,
  };
  const result = await readHubJobs(hub, { get: pager([job, { id: 'b', status: 'queued' }]), now: () => 200000 });
  assert.deepEqual(result.value.jobs, [
    {
      id: 'a', status: 'failed', created: 100, started: 110, finished: 120, lane: 'test', owner: 'fixture',
      title: 'Example', error_class: 'timeout', ageMs: 100000,
    },
    {
      id: 'b', status: 'queued', created: null, started: null, finished: null, lane: null, owner: null,
      error_class: null, ageMs: null,
    },
  ]);
});

test('expired-budget-returns-unknown', async () => {
  let time = 200000;
  const now = () => time;
  const budget = new Budget(1000, now);
  const routes = [];
  const deadlines = [];
  const getPage = pager(jobs, routes);
  const result = await readHubJobs(hub, {
    budget,
    now,
    get: async (hub, route, { deadline }) => {
      deadlines.push(deadline);
      const response = await getPage(hub, route);
      if (routes.length === 2) time = 201000;
      return response;
    },
  });
  assert.deepEqual(deadlines, [201000, 201000]);
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'budget');
  assert.ok(Number.isFinite(Date.parse(result.since)));
  assert.equal('value' in result, false);
  assert.equal(routes.length, 2);

  const expired = await readHubJobs(hub, { budget, now, get: getPage });
  assert.equal(expired.unknown, true);
  assert.equal(expired.reason, 'budget');
  assert.equal(routes.length, 2);
});

test('hub-down-unknown', async () => {
  const result = await readHubJobs(hub, { get: async () => ({ ok: false, reason: 'network ECONNREFUSED' }) });
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'network ECONNREFUSED');
  assert.ok(Number.isFinite(Date.parse(result.since)));
  const timeout = await readHubJobs(hub, { get: () => new Promise(() => {}), timeoutMs: 5 });
  assert.equal(timeout.reason, 'timeout');
});

test('auth-unknown', async () => {
  const result = await readHubJobs(hub, { get: async () => ({ ok: false, reason: 'http 401' }) });
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'http 401');
});

test('malformed-page-unknown', async () => {
  const result = await readHubJobs(hub, { get: async () => ({ ok: true, data: { items: 'bad' } }) });
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'malformed page');
  const badJob = await readHubJobs(hub, { get: pager([{ id: 1 }]) });
  assert.equal(badJob.unknown, true);
  assert.equal(badJob.reason, 'malformed page');
  const badTotal = await readHubJobs(hub, { get: async () => ({ ok: true, data: { items: [], total: -1 } }) });
  assert.equal(badTotal.unknown, true);
  assert.equal(badTotal.reason, 'malformed page');
});
