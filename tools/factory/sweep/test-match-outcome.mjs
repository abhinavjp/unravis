import test from 'node:test';
import assert from 'node:assert/strict';
import { matchOutcome, deriveEntry, checkMergedRange } from './match-outcome.mjs';
import { collectPagedJobs } from './sweep.mjs';
import { validateEntry } from '../lib/ledger.mjs';
import { jobToEntry } from './hub-jobs.mjs';

const patch = 'diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-old\n+new\n';
const merged = { pr: { merged: true }, patch, mergeDiff: patch };
test('accepted-unchanged', () => assert.deepEqual(matchOutcome(merged), { outcome: 'accepted', basis: 'patch-lines' }));
test('reworked-edited', () => assert.equal(matchOutcome({ ...merged, mergeDiff: patch.replace('+new', '+edited') }).outcome, 'reworked'));
test('rejected-closed', () => assert.deepEqual(matchOutcome({ pr: { closed: true, merged: false } }), { outcome: 'rejected', basis: 'pr-closed' }));
test('abandoned-7d', () => assert.equal(matchOutcome({ branchExists: false, noPrOrCommitFound: true, finished: 1, now: 1_000 + 7 * 86400000 }).outcome, 'abandoned'));
test('unmatched-stays-unreviewed', () => assert.equal(matchOutcome({ branchExists: true, finished: 1, now: 9 * 86400000 }).outcome, 'unreviewed'));
test('claude-verified-not-overwritten', () => {
  const entry = { outcome: 'rejected', basis: 'claude-verified' };
  assert.strictEqual(deriveEntry(entry, merged, Date.now()), entry);
});
test('150-jobs-paged', async () => {
  const routes = [];
  const jobs = Array.from({ length: 150 }, (_, id) => ({ id, status: 'done', finished: 100, owner: 'owner' }));
  const result = await collectPagedJobs({ owners: ['owner'] }, { since: 0, deadline: Infinity, get: async (_, route) => {
    routes.push(route); const offset = Number(/offset=(\d+)/u.exec(route)?.[1] ?? 0);
    return { ok: true, data: { items: jobs.slice(offset, offset + 60), total: 150 } };
  } });
  assert.equal(result.jobs.length, 150); assert.equal(routes.length, 3); assert.match(routes[2], /offset=120/u);
});
test('empty-patch-never-accepted', () => {
  for (const value of ['', 'diff --git a/a b/a\n--- a/a\n+++ b/a\n']) assert.deepEqual(matchOutcome({ ...merged, patch: value }), { outcome: 'unknown', basis: 'no-patch' });
});
test('basis-key-validates', () => {
  const entry = jobToEntry('remote', { id: 1, status: 'done', finished: 100 });
  assert.equal(validateEntry({ ...entry, basis: 'derived', outcomeBasis: 'patch-lines' }).basis, 'derived');
  assert.throws(() => validateEntry({ ...entry, basis: 'invented' }));
  assert.equal(validateEntry(deriveEntry(entry, { ...merged, patch: '' }, Date.now())).outcome, 'unknown');
});
test('unlinked-commit-reported', () => {
  const result = checkMergedRange('a..b', { run: () => ({ status: 0, stdout: 'abc\0message\0def\0Hub-Job: 42\0' }) });
  assert.deepEqual(result, ['abc']);
});
test('deleted-branch-with-unknown-pr-stays-unknown', () => {
  const gone = { branchExists: false, finished: 1, now: 1_000 + 8 * 86400000 };
  assert.equal(matchOutcome(gone).outcome, 'unknown');
  assert.equal(matchOutcome({ ...gone, pr: { closed: true } }).outcome, 'unknown');
  assert.equal(matchOutcome({ ...gone, pr: { closed: false, merged: false } }).outcome, 'unknown');
});
test('less-evidence-preserves-derived-outcome', () => {
  const now = 9 * 86400000;
  const accepted = deriveEntry(jobToEntry('remote', { id: 1, status: 'done', finished: 1 }), merged, now);
  for (const evidence of [
    { branchExists: false, finished: 1 },
    { branchExists: false, noPrOrCommitFound: true, finished: 1 },
    { pr: { merged: true }, patch: '' },
    { pr: { merged: true }, patch },
    { pr: { closed: true, merged: false } },
  ]) assert.strictEqual(deriveEntry(accepted, evidence, now), accepted);
});
test('additional-merge-lines-in-patch-file-mean-reworked', () => {
  const mergeDiff = patch.replace('@@ -1 +1 @@', '@@ -1 +1,2 @@') + '+human edit\n';
  assert.equal(matchOutcome({ ...merged, mergeDiff }).outcome, 'reworked');
  assert.equal(matchOutcome({ ...merged, mergeDiff: patch + mergeDiff.replaceAll('a/a', 'a/other').replaceAll('b/a', 'b/other') }).outcome, 'accepted');
});
test('trivial-only-patches-are-reworked', () => {
  for (const line of ['   ', '}', '// comment']) {
    const diff = patch.replace('+new', '+' + line);
    assert.equal(matchOutcome({ ...merged, patch: diff, mergeDiff: diff }).outcome, 'reworked');
  }
});
test('changed-file-paths-are-normalized', () => {
  const source = patch.replaceAll('a/a', 'a/C:/work/file name').replaceAll('b/a', 'b/C:/work/file name');
  const target = patch.replaceAll('a/a', 'c:/work/old name').replaceAll('b/a', 'c:/work/file name');
  assert.equal(matchOutcome({ ...merged, patch: source, mergeDiff: target }).outcome, 'accepted');
  assert.equal(matchOutcome({ ...merged, patch: source, mergeDiff: target.replaceAll('file name', 'different name') }).outcome, 'reworked');
});
test('known-job-and-watermark-stop-paging', async () => {
  const jobs = Array.from({ length: 60 }, (_, id) => ({ id, status: 'done', finished: 100, owner: 'owner' }));
  const hub = { owners: ['owner'] };
  const routes = [];
  const get = async (_, route) => {
    routes.push(route);
    return { ok: true, data: { items: jobs, total: 20_000 } };
  };
  const known = await collectPagedJobs(hub, { since: 0, deadline: Infinity, isKnown: (id) => id === '2', get });
  assert.deepEqual(known.jobs.map(({ id }) => id), [0, 1]);
  assert.equal(known.boundary.id, 2);
  assert.equal(routes.length, 1);
  const old = await collectPagedJobs(hub, { since: 101, deadline: Infinity, get });
  assert.deepEqual(old.jobs, []);
  assert.equal(routes.length, 2);
});
test('page-cap-returns-partial-jobs-instead-of-hub-failure', async () => {
  const total = 1200;
  const jobs = Array.from({ length: total }, (_, id) => ({ id: total - id, status: 'done', finished: total - id, owner: 'owner' }));
  const result = await collectPagedJobs({ owners: ['owner'] }, { since: 0, deadline: Infinity, get: async (_, route) => {
    const offset = Number(/offset=(\d+)/u.exec(route)?.[1] ?? 0);
    return { ok: true, data: { items: jobs.slice(offset, offset + 60), total } };
  } });
  assert.equal(result.ok, true);
  assert.equal(result.truncated, true);
  assert.equal(result.jobs.length, 1020);
  assert.equal(result.nextOffset, 1020);
});
