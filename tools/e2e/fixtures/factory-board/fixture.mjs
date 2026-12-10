import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { collect } from '../../../factory/board/collect.mjs';
import { createBoardServer } from '../../../factory/board/server.mjs';
import { createStore } from '../../../factory/dispatch/store.mjs';
import { readRounds } from '../../../factory/rounds/read.mjs';
import { attest, resultPath } from '../../../factory/attest/attest.mjs';
import { signResult } from '../../../factory/attest/sign.mjs';
import { init } from '../../../factory/lib/state.mjs';

const at = '2026-12-10T12:00:00.000Z';
const commit = 'a'.repeat(40);
const html = '<html>the shown build</html>';
const build = createHash('sha256').update(html).digest('hex');
const hashes = Object.fromEntries(['tools/factory/lib', 'tools/factory/conduct',
  'tools/factory/dispatch', 'tools/factory/attest'].map((v, i) => [v, String(i + 1).repeat(40)]));
const roundSource = fileURLToPath(new URL('../../../../docs/factory/vision/decisions/R1.round.json', import.meta.url));

// Real HTTP server and action handlers; only observations, git, and GitHub are
// replaced. All writable files belong to this disposable fixture root.
export async function startBoard({ scenario = 'normal', level = 2 } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-e2e-'));
  const env = { LOCALAPPDATA: root, HOME: root };
  const dir = path.join(root, '.forge/factory-complete/decisions');
  fs.mkdirSync(dir, { recursive: true });
  init(root, 'factory-complete', 'Finished factory');
  const round = { ...JSON.parse(fs.readFileSync(roundSource, 'utf8')),
    item: 'factory-complete', roundId: 'R1', revision: 1 };
  fs.writeFileSync(path.join(dir, 'R1.round.json'), JSON.stringify(round));
  const store = createStore({ env });
  let owner = await store.createRequest({ actionKey: 'owner-approval', kind: 'judge',
    context: { item: 'factory-complete', gate: 'owner-approved', rev: commit } });
  owner = await store.claim(owner.id, 60000);
  await store.markSubmitting(owner.id, owner.lease.token);
  owner = await store.recordSubmission(owner.id, owner.lease.token, 'job-1');
  const resultFile = resultPath(owner.id, env);
  fs.mkdirSync(path.dirname(resultFile), { recursive: true });
  fs.writeFileSync(path.join(path.dirname(resultFile), 'prototype.html'), html);
  fs.writeFileSync(resultFile, JSON.stringify(signResult({ requestId: owner.id, gate: 'owner-approved',
    rev: commit, status: 'done', attests: ['owner-approved'],
    artifacts: [{ path: 'prototype.html', sha256: build }], transport: 'hub', lane: 'review',
    model: 'opus', hubJobId: 'job-1' }, store.sign)));
  const runCalls = [];
  const run = (command, args) => {
    runCalls.push([command, args]);
    const ok = (stdout = '') => ({ status: 0, stdout });
    if (command === 'gh') return ok(args.includes('POST') ? '{}' : '[[]]');
    if (command === 'schtasks') return ok();
    if (command !== 'git') return { status: 1, stdout: '' };
    if (args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') return ok(JSON.stringify({ level }));
    if (args[0] === 'show' && /^origin\/develop:docs\/factory\/vision\/evidence\/autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    if (args[0] === 'show' && args[1] === `${commit}:docs/prototypes/example.html`) return ok(html);
    if (args[0] === 'show' && args[1] === `${commit}:docs/prototypes/reviews/report.md`) return ok('Review report');
    if (args[0] === 'status') return ok();
    if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)] ?? ''}\n`);
    return { status: 1, stdout: '' };
  };
  const approval = { id: 'approve', key: 'approval', kind: 'you', item: 'factory-complete',
    title: 'Approve the build', why: 'Review the build before approval.',
    requestTemplate: { kind: 'approve-prototype', commit, path: 'docs/prototypes/example.html', build, requestId: owner.id } };
  const judge = { id: 'ask', key: 'judge-key', kind: 'claude', item: 'alpha', why: 'Investigate the failed check',
    requestTemplate: { kind: 'judge', promptRef: 'spec', context: { item: 'alpha', rev: commit, evidence: 'fixture',
      cause: { kind: 'failed-gate', evidence: 'fixture' } } } };
  const auto = { id: 'run', key: 'restart', kind: 'auto', item: null, why: 'Restart housekeeping',
    command: { type: 'restart-allowed-task', task: 'Unravis-Housekeeping' } };
  const state = { item: 'alpha', title: 'Repair the failed check', stage: 'implement',
    stages: { implement: { status: 'active', gates: [{ name: 'prepush', result: 'fail', at,
      note: 'Tests failed: expected 200, got 500' }] } },
    links: {}, blockers: [{ text: 'Waiting for the failed test', since: at }], history: [], decisions: [] };
  const facts = { generatedAt: at, git: { snapshots: [{ ref: 'origin/develop', items: { alpha: { value: state } } }] },
    github: { value: { pulls: [], truncated: { pulls: false } } },
    usage: { observedAt: at, value: { pct5h: 20, pct7d: 30 } },
    hub: { local: { value: { jobs: [], truncated: false } } },
    sessions: { episodes: { value: {} }, escalation: { value: { unknown: [], open: [] } } } };
  let approved = false, changed = false, clock = Date.parse(at);
  const getSnapshot = () => {
    if (scenario === 'unavailable') throw new Error('fixture source unavailable');
    const empty = ['empty', 'healthy', 'stale', 'usage', 'watchdog', 'cloud', 'recovery', 'advisory'].includes(scenario);
    const unknown = scenario === 'unknown';
    const rows = empty || unknown ? [] : readRounds({ root });
    const plan = empty || unknown ? [] : [auto, judge, ...(approved ? [] : [approval])];
    const source = unknown ? undefined : structuredClone(facts);
    if (empty) source.git.snapshots[0].items = {};
    if (scenario === 'hub') source.hub = { unknown: true, reason: 'unreachable' };
    const speed = { observedAt: at, pr: { n: 7, p90: 240 }, ci: { n: 8, p90: 840 },
      ...(unknown ? { unknown: true, reason: 'timeout' } : {}) };
    const findings = {
      usage: 'Usage limit reached; waiting for capacity.',
      watchdog: 'The watchdog is stale and sessions may be silent.',
      cloud: 'Cloud threads are not visible from this PC.',
      recovery: 'Recovery underway: restarting housekeeping.',
      advisory: 'Advisory workflow is red.',
    };
    const snapshot = collect({ now: () => Date.parse(at), facts: source,
      conductor: unknown ? undefined : { plan, passTime: scenario === 'stale' ? '2026-12-10T09:00:00.000Z' : at,
        health: findings[scenario] ? [{ title: findings[scenario] }] : [] },
      rounds: unknown ? undefined : rows,
      metrics: { speed } });
    if (scenario === 'jobs') snapshot.facts.ledger = { entries: 1, recent: [
      { id: 'job-42', outcome: 'accepted', item: 'alpha', summary: 'Fixed the failed test' },
    ] };
    if (scenario === 'review') snapshot.items.push({ ...structuredClone(snapshot.items[0]),
      item: 'factory-complete', title: 'Finished factory', stage: 'prototype', gates: [
        { stage: 'prototype', name: 'goldfish-review', result: 'pass', status: 'proven', label: 'Passed',
          rev: commit, evidence: ['docs/prototypes/reviews/report.md'], manual: false, sample: false },
      ] });
    if (scenario === 'hub') snapshot.sources.hub = { unknown: true, reason: 'unreachable' };
    if (changed) snapshot.state.sentence = 'The board has changed.';
    return snapshot;
  };
  const board = createBoardServer({ root, getSnapshot: scenario === 'loading'
    ? async () => { await new Promise((resolve) => setTimeout(resolve, 1500)); return getSnapshot(); } : getSnapshot,
    now: () => clock,
    actionOptions: { env, store, run, getFacts: async () => ({}),
      attestFn: async (id, options) => {
        const result = await attest(id, options);
        if (['written', 'unchanged'].includes(result.result)) approved = true;
        return result;
      } } });
  const address = await board.listen();
  let closed = false;
  const shutdown = async () => { if (!closed) { closed = true; await board.close(); } };
  return {
    root, env, store, runCalls, build, base: `http://127.0.0.1:${address.port}`,
    change: () => { changed = true; },
    expire: () => { clock += 21000; },
    shutdown,
    pause: () => { const p = path.join(root, 'Unravis/factory/PAUSE'); fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, ''); },
    close: async () => { await shutdown(); fs.rmSync(root, { recursive: true, force: true }); },
  };
}
