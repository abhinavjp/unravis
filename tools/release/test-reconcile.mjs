// Offline tests for tools/release/reconcile.mjs with a stubbed GitHub. Run: node --test tools/release/test-reconcile.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { main, openPrState, sortTags } from './reconcile.mjs';

const NOW = Date.parse('2026-12-19T12:00:00Z');
const sha = (c) => c.repeat(40);
const TAG = 'v0.1.0-rc.95';
const [A, B, D, P, E] = ['a', 'b', 'd', '1', 'e'].map(sha); // merge of PR 1, direct commit, merge after freeze, PR-inner commit, merge tip
const tree = (s) => s.replace(/./g, (ch) => (ch === 'a' ? 'f' : ch));
const BASE = sha('0');
const commit = (id, parents, message) => ({ sha: id, parents: parents.map((p) => ({ sha: p })), commit: { message, author: { name: 'someone' }, tree: { sha: tree(id) } }, author: { login: 'codex' } });
const merged = (number, mergeSha, title, ref) => ({ number, title, body: 'also see BL-900', user: { login: 'cursor' }, head: { ref }, base: { ref: 'develop' }, merged_at: '2026-12-18T00:00:00Z', merge_commit_sha: mergeSha });
const compare = (commits, status = 'ahead') => ({ status, total_commits: commits.length, merge_base_commit: { sha: BASE }, commits });
const openPr = (number, extra) => ({ number, title: `pr ${number}`, isDraft: false, labels: [], mergeable: 'MERGEABLE', mergeStateStatus: 'CLEAN', reviewDecision: '', statusCheckRollup: [{ status: 'COMPLETED', conclusion: 'SUCCESS' }], author: { login: 'x' }, headRefName: `b${number}`, headRefOid: sha('9'), baseRefName: 'develop', ...extra });

/** A GitHub that knows only these routes: any other call (a write would be one) throws. */
function stub({ tip = B, proofTree = tree(B), fail = null, truncate = false } = {}) {
  const line = [commit(A, [BASE, P], 'Merge pull request #1'), commit(B, [A], 'quick fix BL-7 pushed straight')];
  const inner = commit(P, [BASE], 'BL-6 work');
  const routes = [
    [/^git\/matching-refs\/tags\/v/, () => [{ ref: 'refs/tags/v0.1.0-rc.9' }, { ref: `refs/tags/${TAG}` }]],
    [/^git\/ref\/heads\/develop$/, () => ({ object: { sha: tip } })],
    [/^git\/commits\/(\w+)$/, (m) => ({ tree: { sha: tree(m[1]) } })],
    [new RegExp(`^compare/${TAG}\\.\\.\\.${B}`), () => (truncate ? { ...compare([inner, ...line]), total_commits: 9 } : compare([inner, ...line]))],
    [new RegExp(`^compare/${B}\\.\\.\\.${D}`), () => compare([commit(D, [B], 'Merge pull request #2')])],
    [/^compare\/v0\.1\.0-rc\.95\.\.\.master/, () => compare([])],
    [new RegExp(`^commits/${A}/pulls`), () => [merged(1, A, 'BL-5 first', 'claude/bl1205-x')]],
    [new RegExp(`^commits/${D}/pulls`), () => [merged(2, D, 'later', 'codex/later')]],
    [/^commits\/\w+\/pulls/, () => []],
    [/^commits\/(\w{40})$/, (m) => ({ sha: m[1] })],
    [/^commits\/\w+\/check-runs/, () => ({ total_count: 2, check_runs: [{ name: 'build', status: 'completed', conclusion: 'success' }, { name: 'fast', status: 'completed', conclusion: 'failure' }] })],
    [/^actions\/runs\?/, () => ({ workflow_runs: [{ id: 50, name: 'CI', event: 'push', head_sha: E, status: 'completed', conclusion: 'success', head_commit: { tree_id: tree(E) } }] })],
    [/^actions\/artifacts\?name=tree-proof/, () => ({ artifacts: [{ expired: false, created_at: '2026-12-19T00:00:00Z', workflow_run: { id: 77 } }] })],
    [/^actions\/runs\/50\/artifacts/, () => ({ total_count: 0, artifacts: [] })],
    [/^actions\/runs\/77$/, () => ({ conclusion: 'success', html_url: 'u' })],
    [/^contents\//, () => ({ content: Buffer.from('{"FM-1":"pass"}').toString('base64') })],
    [/^actions\/workflows\/blackbox-reliability\.yml\/runs/, () => ({ workflow_runs: [] })],
    [/^releases\?/, () => []],
  ];
  return {
    api: async (route) => {
      if (fail && fail.test(route)) throw new Error('gh api failed: HTTP 502');
      const hit = routes.find(([re]) => re.test(route));
      if (!hit) throw new Error(`unexpected call ${route}`);
      return hit[1](hit[0].exec(route));
    },
    openPrs: async () => [
      openPr(10, { isDraft: true }),
      openPr(11, { title: 'BL-1176: unsigned reader, held', mergeable: 'CONFLICTING' }),
      openPr(12, { statusCheckRollup: [{ status: 'COMPLETED', conclusion: 'FAILURE' }] }),
      openPr(13, {}),
    ],
    runFile: async (runId, name) => { assert.equal(name, 'tree-proof'); return JSON.stringify({ tree: proofTree, full: true }); },
  };
}

const temp = (t) => { const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'reconcile-test-')); t.after(() => fs.rmSync(dir, { recursive: true, force: true })); return dir; };
const run = async (dir, client, extra = []) => {
  const lines = [];
  const code = await main(['--out', dir, ...extra], { client, log: (l) => lines.push(l), now: NOW });
  return { code, lines, snapshot: code === 0 ? JSON.parse(fs.readFileSync(path.join(dir, 'snapshot.json'), 'utf8')) : null };
};

test('merged PRs, a direct commit, open PR states and matching evidence', async (t) => {
  const { code, lines, snapshot: s } = await run(temp(t), stub());
  assert.equal(code, 0, lines.join('\n'));
  assert.equal(s.from, TAG);
  assert.deepEqual(s.merged.map((p) => [p.number, p.author, p.commits, p.backlog, p.mentioned]), [[1, 'cursor', 1, ['BL-1205', 'BL-5', 'BL-6'], ['BL-900']]]);
  assert.deepEqual(s.direct.map((c) => c.sha), [B]);
  assert.deepEqual(s.open.map((p) => p.states), [['draft'], ['held', 'conflicting'], ['failing'], ['ready']]);
  assert.deepEqual(s.evidence.valid.map((e) => e.gate), ['full-ci']);
  assert.deepEqual(s.evidence.mustRun.map((m) => m.split(' ')[0]), ['blackbox-reliability', 'release']);
  assert.deepEqual(s.checks[0].failing, ['fast']);
  assert.deepEqual(s.traceability['BL-7'], [B.slice(0, 9)]);
});

test('evidence recorded for another tree is refused, and runs of another tree are not listed', async (t) => {
  const { snapshot: s } = await run(temp(t), stub({ proofTree: tree(E) }));
  assert.deepEqual(s.evidence.valid, []);
  assert.deepEqual(s.evidence.workflows, []);
  assert.match(s.evidence.refused.join(), /other trees/);
  assert.match(s.evidence.mustRun[0], /^full CI/);
});

test('a merge after the freeze is carried; the frozen commit stays', async (t) => {
  const dir = temp(t);
  const first = await run(dir, stub());
  const again = await run(dir, stub());
  assert.deepEqual(again.snapshot, first.snapshot);
  const later = await run(dir, stub({ tip: D }));
  assert.equal(later.code, 0, later.lines.join('\n'));
  assert.equal(later.snapshot.frozen.sha, B);
  assert.deepEqual(later.snapshot.carried.prs.map((p) => p.number), [2]);
  assert.deepEqual(later.snapshot.merged.map((p) => p.number), [1]);
  const moved = await run(dir, stub({ tip: D }), ['--head', D]);
  assert.equal(moved.code, 2);
  assert.match(moved.lines[0], /already frozen/);
});

test('fails closed: an unreadable or truncated answer writes nothing', async (t) => {
  for (const options of [{ fail: /^git\/ref/ }, { fail: /check-runs/ }, { fail: /tree-proof/ }, { truncate: true }]) {
    const dir = temp(t);
    const { code, lines } = await run(dir, stub(options));
    assert.equal(code, 2);
    assert.match(lines[0], /nothing written/);
    assert.deepEqual(fs.readdirSync(dir), []);
  }
});

test('the release commit tree is judged on its own: evidence for the frozen tree does not carry over', async (t) => {
  const { code, lines, snapshot: s } = await run(temp(t), stub(), ['--release-head', E]);
  assert.equal(code, 0, lines.join('\n'));
  assert.deepEqual(s.release.evidence.valid, []);
  assert.match(s.release.evidence.mustRun[0], /^full CI/);
});

test('tag order and held titles', () => {
  assert.deepEqual(sortTags(['v0.1.0-rc.10', 'v0.1.0', 'v0.1.0-rc.9', 'latest']), ['v0.1.0-rc.9', 'v0.1.0-rc.10', 'v0.1.0']);
  assert.deepEqual(openPrState(openPr(1, { title: 'fix the hold check' })), ['ready']);
  assert.deepEqual(openPrState(openPr(1, { mergeable: 'UNKNOWN' })), ['unknown']);
});
