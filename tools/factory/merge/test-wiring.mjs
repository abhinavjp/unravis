import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { conduct } from '../conduct/conduct.mjs';
import { readGithub } from '../observe/github.mjs';
import { comparePlans, readPlans, recordPlan } from './shadow.mjs';

const head = 'a'.repeat(40), base = 'b'.repeat(40), tree = 'c'.repeat(40);
const time = Date.UTC(2027, 0, 1);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch',
  'tools/factory/attest', 'tools/factory/merge'];
const gates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const hash = (text) => createHash('sha256').update(text).digest('hex');
const ok = (stdout = '') => ({ status: 0, stdout });

function fixture(t, { level = 0, evidence = true, files = ['docs/notes/a.md'] } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'merge-wiring-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const directory = path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'shadow');
  const dryDirectory = path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'merge-shadow');
  const stored = new Map([['tools/factory/autonomy.json', JSON.stringify({ level })]]);
  const subject = (n) => ({ paths: paths.slice(0, n),
    treeHash: Object.fromEntries(paths.slice(0, n).map((name) => [name, tree])) });
  const put = (name, value) => stored.set(name, typeof value === 'string' ? value : JSON.stringify(value));
  const reference = (name, value) => {
    const file = `docs/factory/vision/evidence/${name}`;
    const text = typeof value === 'string' ? value : JSON.stringify(value);
    put(file, text);
    return { path: file, sha256: hash(text) };
  };
  if (evidence) {
    const round = JSON.parse(fs.readFileSync(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url)));
    round.item = 'factory-complete';
    round.roundId = 'R1';
    round.revision = 1;
    round.idOrder = round.idOrder.map((id) => id === 'FAC-Q3' ? 'FAC-L1' : id);
    const question = round.questions.find((entry) => entry.id === 'q-autonomy');
    question.ids = ['FAC-L1'];
    question.choices.find((choice) => choice.id === 'l3').out = 'APPROVED';
    put('.forge/factory-complete/decisions/R1.round.json', round);
    put('.forge/factory-complete/decisions/R1.answers.json',
      makeAnswers(round, { 'q-autonomy': { status: 'answered', selected: ['l3'] } }));
    const shadow = Array.from({ length: 100 }, (_, i) => JSON.stringify({
      timestamp: new Date(Date.UTC(2026, 0, 1) + i * 7200000).toISOString(), falseAdvances: 0,
    })).join('\n') + '\n';
    put('docs/factory/vision/evidence/shadow-log.jsonl', shadow);
    put('docs/factory/vision/evidence/shadow-week-report.md', 'report');
    put('docs/factory/vision/evidence/autonomy-l1.json', { subject: subject(2), ownerRound: 'R1', shadowLogSha256: hash(shadow) });
    put('docs/factory/vision/evidence/autonomy-l2.json', { subject: subject(4),
      dispatcherResult: { ...reference('dispatch.tap', `TAP version 13\ntree: ${tree}\nok 1 - dispatch\n# pass 1\n# fail 0\n`), treeHash: tree } });
    put('docs/factory/vision/evidence/autonomy-l3.json', { subject: subject(5),
      mergePlans: reference('plans.json', Array.from({ length: 10 }, (_, i) => ({ pr: i + 1, head, plan: 'merge', matched: true }))),
      opusReview: reference('review.json', { reviewer: 'opus', status: 'approved', treeHash: subject(5).treeHash }) });
  }
  const pulls = files.map((file, i) => ({ number: i + 42, state: 'open', merged_at: null, closed_at: null,
    user: { login: 'owner' }, head: { sha: head, ref: 'claude/work', repo: { full_name: 'owner/repo' } },
    base: { sha: base, ref: 'develop', repo: { full_name: 'owner/repo' } }, file }));
  const policy = { owner: 'owner', factory: 'factory-bot[bot]', requiredGates: gates };
  const observations = (entries) => ({ head, complete: true, entries });
  const input = (pr, file) => ({ level: 2,
    pr: { number: pr, head, baseSha: base, state: 'open', mergedAt: null, closedAt: null,
      changedFiles: 1, headBranch: 'claude/work', draft: false, mergeable: true,
      author: 'owner', headRepo: 'owner/repo', baseRepo: 'owner/repo', base: 'develop' },
    files: observations([{ filename: file, status: 'modified' }]), labels: observations([]),
    blockers: observations([]), risk: observations([{ path: file, risky: false }]),
    statuses: observations(gates.map((gate, i) => ({ id: i + 1, context: `factory/${gate}`, state: 'success', rev: head, baseSha: base }))),
  });
  const contexts = Object.fromEntries(pulls.map((pr) => [pr.number, {
    input: input(pr.number, pr.file), policy, repository: 'owner/repo',
  }]));
  const calls = [];
  const run = (command, args) => {
    calls.push([command, ...args]);
    if (command === 'git' && args[0] === 'show') {
      const text = stored.get(args[1].replace(/^origin\/develop:/u, ''));
      return text === undefined ? { status: 1, stdout: '' } : ok(text);
    }
    if (command === 'git' && args[0] === 'status') return ok();
    if (command === 'git' && args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return ok(tree);
    if (command === 'gh' && args[0] === 'api') {
      const detail = /^repos\/\{owner\}\/\{repo\}\/pulls\/(\d+)$/u.exec(args[1]);
      const list = /^repos\/\{owner\}\/\{repo\}\/pulls\/(\d+)\/files\?/u.exec(args[1]);
      const pr = pulls.find((entry) => entry.number === Number(detail?.[1] ?? list?.[1]));
      if (detail && pr) return ok(JSON.stringify({ ...pr, changed_files: 1, draft: false, mergeable: true, labels: [] }));
      if (list && pr) return ok(JSON.stringify([{ filename: pr.file, status: 'modified' }]));
    }
    return { status: 1, stdout: '' };
  };
  const githubRunner = { gh: async ([, endpoint]) => {
    if (endpoint.startsWith('repos/{owner}/{repo}/pulls?')) {
      const query = new URL(`https://example.test/${endpoint}`).searchParams;
      const page = Number(query.get('page'));
      const size = Number(query.get('per_page') ?? 20);
      // The observer lists open and closed pulls separately; every fixture pull is open.
      const rows = query.get('state') === 'closed' ? [] : pulls;
      return { value: JSON.stringify(rows.slice((page - 1) * size, page * size)) };
    }
    if (endpoint.includes('/check-runs?')) return { value: JSON.stringify({ check_runs: [] }) };
    if (endpoint.includes('/statuses?')) return { value: '[]' };
    if (endpoint.includes('/actions/workflows?')) return { value: JSON.stringify({ workflows: [] }) };
    throw new Error(`unexpected fake GitHub request: ${endpoint}`);
  } };
  let trusted = true;
  const getFacts = async () => ({ generatedAt: new Date(time).toISOString(),
    github: await readGithub({ runner: githubRunner, requiredChecks: [] }),
    git: { snapshots: [{ ref: 'origin/develop', items: {} }], links: [], divergences: [] },
    ...(trusted ? { mergeInputs: structuredClone(contexts) } : {}) });
  const options = { root, env, run, now: () => time, getFacts, getLedger: async () => [],
    getRequests: async () => [], getRounds: async () => [], getStarter: async () => ({ items: [], findings: [] }),
    getFailureHistory: async () => null, touches: async () => ({ unknown: true }),
    runActions: (actions) => actions.map((action) => ({ action, result: 'wait' })),
    recordShadow: () => ({ recorded: true }), heartbeat: () => ({ result: 'written' }) };
  return { root, env, directory, dryDirectory, calls, contexts, options, input, policy, pulls,
    untrusted: () => { trusted = false; },
    pause: () => { fs.mkdirSync(path.join(env.LOCALAPPDATA, 'Unravis', 'factory'), { recursive: true });
      fs.writeFileSync(path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE'), ''); } };
}

const mergeRows = (result) => result.plan.filter((entry) => entry.key.startsWith('["merge",'));

test('guard-verdict-in-plan-for-every-open-pr', async (t) => {
  const f = fixture(t, { level: 2, files: ['docs/notes/a.md', 'tools/factory/conduct/planner.mjs'] });
  const result = await conduct(f.options);
  const plans = mergeRows(result);
  assert.equal(plans.length, 2);
  assert.equal(plans.find((row) => JSON.parse(row.key)[1] === 42).guard.verdict.decision, 'merge');
  assert.match(plans.find((row) => JSON.parse(row.key)[1] === 43).guard.verdict.reasons.join(' '), /excluded path/u);
  assert.ok(plans.every((row) => row.kind === 'wait'));
  assert.equal(readPlans({ directory: f.dryDirectory }).length, 2);
});

test('comparator-records-plan', async (t) => {
  const f = fixture(t, { level: 2 });
  await conduct(f.options);
  const plans = readPlans({ directory: f.dryDirectory });
  assert.equal(plans[0].plan, 'merge');
  const later = new Date(time + 2000).toISOString();
  const report = comparePlans({ plans, asOf: later, completeThrough: later, outcomes: [
    { pr: 42, head, at: new Date(time + 1000).toISOString(), result: 'merged', actor: 'owner', evidence: 'human merge' },
  ] });
  assert.equal(report.comparisons[0].result, 'correct');
  assert.equal(report.eligible, false);
});

test('level-2-never-merges', async (t) => {
  const f = fixture(t, { level: 2 });
  const result = await conduct({ ...f.options, act: true });
  assert.equal(mergeRows(result)[0].guard.verdict.decision, 'merge');
  assert.equal(mergeRows(result)[0].guard.level, 3);
  assert.equal(readPlans({ directory: f.directory })[0].plan, 'merge');
  assert.equal(f.calls.some((call) => call.includes('PUT') || call.includes('push')), false);
  assert.equal(result.results.some((row) => row.action?.command?.type === 'merge'), false);
});

test('level-3-without-evidence-never-merges', async (t) => {
  const f = fixture(t, { level: 3, evidence: false });
  const result = await conduct({ ...f.options, act: true });
  assert.equal(mergeRows(result)[0].guard.verdict.decision, 'hold');
  assert.match(mergeRows(result)[0].guard.verdict.reasons.join(' '), /level below 2/u);
  assert.equal(readPlans({ directory: f.directory })[0].plan, 'hold');
  assert.equal(f.calls.some((call) => call.includes('PUT') || call.includes('push')), false);
});

test('excluded-pr-never-reaches-executor', async (t) => {
  const f = fixture(t, { level: 3, files: ['tools/factory/merge/guard.mjs'] });
  const result = await conduct({ ...f.options, act: true });
  assert.match(mergeRows(result)[0].guard.verdict.reasons.join(' '), /excluded path/u);
  assert.equal(readPlans({ directory: f.directory })[0].plan, 'hold');
  assert.equal(result.results.some((row) => row.action?.command?.type === 'merge'), false);
  assert.equal(f.calls.some((call) => call.includes('PUT')), false);
});

test('ordinary-observer-preserves-unknown-provenance', async (t) => {
  const f = fixture(t, { level: 2, files: ['tools/factory/merge/guard.mjs'] });
  f.untrusted();
  const result = await conduct(f.options);
  const verdict = mergeRows(result)[0].guard.verdict;
  assert.equal(verdict.decision, 'hold');
  assert.match(verdict.reasons.join(' '), /excluded path/u);
  assert.match(verdict.reasons.join(' '), /Gate statuses are unknown/u);
  assert.equal(readPlans({ directory: f.dryDirectory })[0].plan, 'hold');
});

test('failed-or-stale-detail-read-never-records-a-plan', async (t) => {
  for (const trusted of [false, true]) for (const detail of [
    null,
    { state: 'closed', closed_at: new Date(time - 1).toISOString() },
    { state: 'closed', merged_at: new Date(time - 1).toISOString() },
    { merged_at: new Date(time - 1).toISOString() },
    { head: { sha: 'd'.repeat(40) } },
    { base: { sha: 'e'.repeat(40) } },
  ]) {
    const f = fixture(t);
    if (!trusted) f.untrusted();
    const run = (command, args, cwd) => {
      if (command === 'gh' && args[0] === 'api' && args[1] === 'repos/{owner}/{repo}/pulls/42') {
        if (!detail) return { status: 1, stdout: '' };
        return ok(JSON.stringify({ ...f.pulls[0], changed_files: 1, draft: false, mergeable: true, labels: [], ...detail }));
      }
      return f.options.run(command, args, cwd);
    };
    const result = await conduct({ ...f.options, run });
    assert.match(mergeRows(result)[0].why, /merge plan skipped: read failed/u);
    assert.equal(mergeRows(result)[0].guard.recorded, false);
    assert.deepEqual(readPlans({ directory: f.dryDirectory }), []);
  }
});

test('unknown-detail-fields-never-become-empty-guard-inputs', async (t) => {
  const f = fixture(t);
  f.untrusted();
  const run = (command, args, cwd) => {
    if (command === 'gh' && args[0] === 'api' && args[1] === 'repos/{owner}/{repo}/pulls/42') {
      return ok(JSON.stringify({ ...f.pulls[0], changed_files: null, draft: null, mergeable: null }));
    }
    return f.options.run(command, args, cwd);
  };
  const result = await conduct({ ...f.options, run });
  assert.equal(mergeRows(result)[0].guard.recorded, false);
  assert.deepEqual(readPlans({ directory: f.dryDirectory }), []);
});

test('paused-pass-records-only-a-hold', async (t) => {
  const f = fixture(t, { level: 3 });
  f.pause();
  const result = await conduct({ ...f.options, act: true });
  assert.equal(mergeRows(result)[0].guard.verdict.decision, 'hold');
  assert.equal(readPlans({ directory: f.directory })[0].plan, 'hold');
  assert.equal(f.calls.some((call) => call.includes('PUT')), false);
});

test('unrecordable-plan-refuses-a-forged-merge-action', async (t) => {
  const f = fixture(t, { level: 3 });
  const run = (command, args, cwd) => command === 'git' && args[0] === 'status' && args.includes('tools/factory/merge')
    ? ok(' M tools/factory/merge/guard.mjs\n') : f.options.run(command, args, cwd);
  let visible;
  const makePlan = (facts) => {
    visible = facts.mergePlans[0];
    return [{ kind: 'auto', command: { type: 'merge', pr: 42, head }, key: 'forged' }];
  };
  const result = await conduct({ ...f.options, run, makePlan, act: true });
  assert.equal(visible.recorded, false);
  assert.equal(visible.eligible, false);
  assert.deepEqual(result.results, []);
  assert.equal(f.calls.some((call) => call.includes('PUT')), false);
});

test('unknown-observation-time-still-shows-the-guard', async (t) => {
  const f = fixture(t);
  const getFacts = async () => ({ ...await f.options.getFacts(), generatedAt: 'unknown' });
  const result = await conduct({ ...f.options, getFacts });
  assert.equal(mergeRows(result).length, 1);
  assert.equal(mergeRows(result)[0].guard.verdict.decision, 'hold');
  assert.equal(mergeRows(result)[0].kind, 'wait');
  assert.equal(readPlans({ directory: f.dryDirectory }).length, 1);
});

test('pending-current-plan-invalidates-the-shadow-streak', async (t) => {
  const f = fixture(t, { level: 3 });
  for (let pr = 1; pr <= 10; pr++) {
    recordPlan({ pr, input: f.input(pr, 'docs/notes/a.md'), policy: f.policy },
      { directory: f.directory, root: f.root, run: f.options.run, now: () => time - 3000 });
  }
  const outcomes = Array.from({ length: 10 }, (_, i) => ({ pr: i + 1, head,
    at: new Date(time - 2000).toISOString(), result: 'merged', actor: 'owner', evidence: 'human merge' }));
  const asOf = new Date(time).toISOString();
  assert.equal(comparePlans({ plans: readPlans({ directory: f.directory }), outcomes, asOf, completeThrough: asOf }).eligible, true);
  const getFacts = async () => ({ ...await f.options.getFacts(), mergeReality: { asOf, completeThrough: asOf, outcomes } });
  const result = await conduct({ ...f.options, getFacts, act: true });
  assert.equal(mergeRows(result)[0].guard.eligible, false);
  assert.equal(readPlans({ directory: f.directory }).length, 11);
  assert.equal(f.calls.some((call) => call.includes('PUT')), false);
});

test('eligibility-requires-readable-merge-log-and-excludes-factory-merges', async (t) => {
  const f = fixture(t, { level: 3 });
  for (let pr = 1; pr <= 10; pr++) {
    recordPlan({ pr, input: f.input(pr, 'docs/notes/a.md'), policy: f.policy },
      { directory: f.directory, root: f.root, run: f.options.run, now: () => time - 3000 });
  }
  const outcomes = Array.from({ length: 10 }, (_, i) => ({ pr: i + 1, head,
    at: new Date(time - 2000).toISOString(), result: 'merged', actor: 'owner', evidence: 'observed merge' }));
  const asOf = new Date(time).toISOString();
  const getFacts = async () => ({ ...await f.options.getFacts(), mergeReality: { asOf, completeThrough: asOf, outcomes } });
  const run = (command, args, cwd) => command === 'gh' && args[1] === 'repos/{owner}/{repo}/pulls/42'
    ? { status: 1, stdout: '' } : f.options.run(command, args, cwd);
  let visible;
  const makePlan = (facts) => { visible = facts.mergePlans[0]; return []; };
  const pass = async () => { await conduct({ ...f.options, getFacts, run, makePlan, act: true }); return visible.eligible; };
  const directory = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor');
  const log = path.join(directory, 'merges.jsonl');
  fs.mkdirSync(directory, { recursive: true });
  assert.equal(await pass(), false, 'missing log');
  fs.mkdirSync(log);
  assert.equal(await pass(), false, 'unreadable log');
  fs.rmdirSync(log);
  fs.writeFileSync(log, '');
  assert.equal(await pass(), true, 'readable empty log');
  const common = { invocation: 'one', pr: 1, head };
  const intent = `${JSON.stringify({ event: 'intent', ...common })}\n`;
  fs.writeFileSync(log, intent);
  assert.equal(await pass(), false, 'unfinished intent');
  fs.writeFileSync(log, `${intent}${JSON.stringify({ event: 'outcome', result: 'unknown', ...common })}\n`);
  assert.equal(await pass(), false, 'unknown result');
  fs.writeFileSync(log, `${intent}${JSON.stringify({ event: 'outcome', result: 'refused', ...common })}\n`);
  assert.equal(await pass(), true, 'refusal is not a merge');
  const other = { ...common, head: 'b'.repeat(40) };
  fs.writeFileSync(log, `${JSON.stringify({ event: 'intent', ...other })}\n${JSON.stringify({ event: 'outcome', result: 'merged', ...other })}\n`);
  assert.equal(await pass(), true, 'different head is not the observed merge');
  fs.writeFileSync(log, `${intent}${JSON.stringify({ event: 'outcome', result: 'merged', ...common })}\n`);
  assert.equal(await pass(), false, 'factory merge');
  fs.writeFileSync(log, `${intent}${JSON.stringify({ event: 'outcome', result: 'merged-unlogged', ...common })}\n`);
  assert.equal(await pass(), false, 'unlogged factory merge');
  fs.writeFileSync(log, intent + '{"event":"outcome"');
  assert.equal(await pass(), false, 'truncated log');
  fs.writeFileSync(log, '{bad json}\n');
  assert.equal(await pass(), false, 'corrupt log');
  fs.writeFileSync(log, '');
  fs.mkdirSync(path.join(directory, 'merges.lock'));
  assert.equal(await pass(), false, 'merge in progress');
  fs.rmdirSync(path.join(directory, 'merges.lock'));
  fs.writeFileSync(path.join(directory, 'merges-unlogged.jsonl'), '');
  assert.equal(await pass(), false, 'unresolved emergency marker');
});

test('sixty-open-pulls-stay-within-idle-budget', async (t) => {
  const f = fixture(t, { files: Array.from({ length: 60 }, (_, i) => `docs/notes/${i}.md`) });
  f.untrusted();
  const started = performance.now();
  const result = await conduct(f.options);
  assert.equal(mergeRows(result).length, 60);
  assert.equal(readPlans({ directory: f.dryDirectory }).length, 60);
  const elapsed = performance.now() - started;
  const peak = process.resourceUsage().maxRSS * 1024;
  t.diagnostic(`pass ${elapsed.toFixed(1)} ms, peak ${peak} bytes`);
  assert.ok(elapsed < 120000);
  assert.ok(peak < 100 * 1024 * 1024);
  assert.equal(f.calls.filter((call) => call[0] === 'gh').length, 120);
});
