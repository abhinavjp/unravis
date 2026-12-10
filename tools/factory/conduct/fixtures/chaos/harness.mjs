import fs from 'node:fs';
import path from 'node:path';
import { createStore } from '../../../dispatch/store.mjs';
import { main } from '../../conduct.mjs';

export const at = Date.parse('2026-12-09T12:00:00.000Z');
export const head = 'a'.repeat(40);
export const old = 'b'.repeat(40);
const ref = 'https://example.test/evidence';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name) => [name, head]));
const ok = (stdout = '') => ({ status: 0, stdout });
const repo = { full_name: 'example/repo' };

export function setup(root, { count = 2, failed = true } = {}) {
  const env = { LOCALAPPDATA: path.resolve(root, 'local') };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  const store = createStore({ env, now: () => at });
  const states = {}, pulls = [], heads = {}, grid = {}, items = {};
  for (let i = 1; i <= count; i++) {
    const item = `item-${i}`;
    const state = { item, stage: 'implement', stages: { implement: { updatedAt: new Date(at).toISOString() } },
      links: { pr: i, branch: item }, blockers: [] };
    const sha = String(i).repeat(40);
    const result = { schema: '1', head: sha, testedHead: sha, base: old, startedAt: new Date(at).toISOString(),
      runId: `run-${i}`, secs: 1, dirty: false, scope: 'full', verdict: failed ? 'fail' : 'pass',
      required: ['test'], steps: [{ id: 'test', status: failed ? 'failed' : 'ok', secs: 1, logFile: 'test.log' }],
      failing: failed ? { step: 'test', tail: ['assertion failed'], class: 'assertion' } : null,
      regression: { ratchet: 'pass', diffCover: 'pass' } };
    states[item] = { value: state };
    pulls.push({ number: i, state: 'open', title: item, body: null, merged_at: null,
      head: { sha, ref: item, repo }, base: { ref: 'develop', repo }, html_url: ref });
    heads[sha] = { checkRuns: [{ name: 'fast-build', status: 'completed', conclusion: 'success', html_url: ref }],
      statuses: [], requiredChecks: [{ name: 'fast-build' }] };
    grid[sha] = { checkRuns: false, statuses: false };
    items[item] = { packets: { state: 'pass', rev: sha, evidence: ref },
      prepush: { result, evidence: ref, logs: { 'test.log': 'assertion failed' } } };
  }
  const facts = { generatedAt: new Date(at).toISOString(),
    git: { snapshots: [{ ref: 'origin/develop', items: states },
      ...pulls.map((pr) => ({ ref: pr.head.sha, items: { [pr.head.ref]: states[pr.head.ref] } }))], links: [], divergences: [] },
    github: { value: { pulls, heads, truncated: { pulls: false, heads: grid } } },
    items, usage: { value: { label: 'proxy', pct5h: 10, pct7d: 10 }, observedAt: new Date(at).toISOString() } };
  const run = (command, args) => {
    if (command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok('{"level":2}');
    if (command === 'git' && args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) {
      return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    }
    if (command === 'git' && args[0] === 'status') return ok();
    if (command === 'git' && args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return ok(hashes[args[1].slice(5)]);
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--git-path') return ok('.git/factory/gate-result.json');
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--verify') return ok(head);
    if (command === 'git' && args[0] === 'for-each-ref') return ok();
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'list') return ok('\0');
    throw new Error(`Unexpected offline command: ${command} ${args.join(' ')}`);
  };
  const options = { env, run, now: () => at, getFacts: () => structuredClone(facts), getLedger: () => [],
    getRounds: () => [], heartbeat: () => ({ result: 'written' }), recordShadow: () => ({ recorded: true }) };
  const pass = (extra = {}, act = true) => main(['--root', root, ...(act ? ['--act'] : [])], { ...options, ...extra });
  return { root, env, local, store, facts, pass, options };
}
