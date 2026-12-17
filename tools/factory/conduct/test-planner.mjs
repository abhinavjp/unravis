import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { plan } from './planner.mjs';
import { capture } from './fixtures/planner/capture.mjs';

const json = (url) => JSON.parse(readFileSync(url, 'utf8'));
const fixture = json(new URL('./fixtures/planner/real-run.json', import.meta.url));
const golden = json(new URL('./fixtures/planner/nine-advances.json', import.meta.url));
const root = new URL('../../../', import.meta.url);
const capturedBytes = readFileSync(new URL(fixture.source, root));
const captured = JSON.parse(capturedBytes);
const snapshot = json(new URL('./fixtures/planner/snapshot.json', import.meta.url));
const now = Date.parse('2026-12-09T12:00:00.000Z');
const head = 'a'.repeat(40);
const old = 'b'.repeat(40);
const ref = 'https://example.test/evidence';
const repo = { full_name: 'owner/repo' };

function scenario() {
  const item = { item: 'demo', stage: 'implement', stages: { implement: { updatedAt: new Date(now).toISOString() } },
    links: { pr: 42, branch: 'demo', thread: null, backlog: [] }, blockers: [] };
  const pr = { number: 42, state: 'open', head: { sha: head, ref: 'demo', repo }, base: { ref: 'develop', repo }, html_url: ref };
  const run = { schema: '1', head, testedHead: head, base: old, startedAt: 'now', runId: 'run', secs: 1,
    dirty: false, scope: 'full', verdict: 'fail', required: ['test'],
    steps: [{ id: 'test', status: 'failed', secs: 1, logFile: 'log' }],
    failing: { step: 'test', tail: ['failed'], class: 'assertion' } };
  const facts = { generatedAt: new Date(now).toISOString(), github: { value: {
    pulls: [pr], heads: { [head]: { checkRuns: [], statuses: [] } },
    truncated: { pulls: false, heads: { [head]: { checkRuns: false, statuses: false } } },
  } }, items: { demo: { prepush: { result: run, evidence: ref }, packets: { state: 'pass', rev: head, evidence: ref },
    requiredChecks: ['fast-build'] } } };
  const usage = { value: { label: 'proxy', pct5h: 10, pct7d: 20 }, observedAt: facts.generatedAt };
  return { facts, item, pr, usage };
}

const run = ({ facts, item, usage }, ledger = [], requests = []) => plan(facts, [item], ledger, requests, usage);
const diagnose = (actions) => actions.find((entry) => entry.kind === 'claude');

test('nine-advances-golden', () => {
  assert.equal(createHash('sha256').update(capturedBytes).digest('hex'), fixture.sha256);
  assert.equal(captured.generatedAt, fixture.generatedAt);
  assert.equal(Object.keys(captured.git.snapshots[0].items).length, fixture.developItems);
  assert.equal(captured.github.value.truncated.pulls, fixture.pullsTruncated);
  assert.deepEqual(snapshot, JSON.parse(JSON.stringify(capture(captured))));
  assert.deepEqual(plan(snapshot), plan(captured));
  const reconciliation = readFileSync(new URL('docs/factory/vision/RECONCILIATION.md', root), 'utf8');
  const row = reconciliation.split('\n').find((line) => line.startsWith('| 9 items have every gate'));
  assert.ok(row, 'reconciliation advance list is missing');
  const named = row.match(/next gate: advance"\):\s*([^|]+)/u)?.[1].trim().split(/,\s*/u);
  assert.ok(named, 'reconciliation advance names are missing');
  assert.deepEqual(golden, named);
  // The nine were true on 2026-12-08, but that snapshot was never captured. Their pull requests
  // have since merged, and the real capture reads only the newest 60 pull requests
  // (truncated), so none of the nine is visible in it. The planner must answer wait, never
  // advance, for facts it cannot verify. Follow-up: the observer should look pull requests
  // up by branch for open items. The advance outcome is covered by the next case.
  const actions = plan(snapshot);
  const states = snapshot.git.snapshots[0].items;
  assert.deepEqual(actions.filter((entry) => entry.command?.type === 'advance' && golden.includes(entry.item)), []);
  for (const name of golden.filter((entry) => states[entry]?.value)) {
    const mine = actions.filter((entry) => entry.item === name);
    assert.equal(mine.length, 1, name);
    assert.equal(mine[0].kind, 'wait', name);
    assert.equal(mine[0].why, 'No verified open pull request branch', name);
  }
});

// Real state entries for the nine items (ops-lint-windows has none on develop) with synthetic
// pull requests and gate inputs, so every gate is current for its own head.
function nine(pr) {
  const names = golden.filter((name) => snapshot.git.snapshots[0].items[name]?.value);
  const states = names.map((name) => structuredClone(snapshot.git.snapshots[0].items[name].value));
  const base = scenario();
  const pulls = [], items = {}, heads = {}, grid = {};
  states.forEach((state, index) => {
    const sha40 = (index + 1).toString(16).padStart(2, '0').repeat(20);
    const result = structuredClone(base.facts.items.demo.prepush.result);
    Object.assign(result, { head: sha40, testedHead: sha40, verdict: 'pass', failing: null });
    result.steps[0].status = 'ok';
    pulls.push({ number: 1000 + index, html_url: `${ref}/${state.item}`, head: { sha: sha40, ref: state.links.branch, repo }, base: { ref: 'develop', repo }, ...pr(sha40, state, index) });
    heads[sha40] = { checkRuns: [], statuses: [] };
    grid[sha40] = { checkRuns: false, statuses: false };
    items[state.item] = { prepush: { result, evidence: ref }, packets: { state: 'pass', rev: sha40, evidence: ref }, requiredChecks: ['fast-build'] };
  });
  const facts = { ...base.facts, items, github: { value: { pulls, heads, truncated: { pulls: false, heads: grid } } } };
  return { facts, states, names, pulls, usage: base.usage };
}

test('nine-advances-when-prs-visible', () => {
  const x = nine(() => ({ state: 'open' }));
  assert.ok(x.names.length >= 8);
  const advances = plan(x.facts, x.states, [], [], x.usage).filter((entry) => entry.command?.type === 'advance');
  assert.deepEqual(advances.map((entry) => entry.item).sort(), [...x.names].sort());
  for (const entry of advances) {
    assert.equal(entry.kind, 'auto');
    assert.equal(entry.command.from, 'implement');
    assert.equal(entry.command.head, x.pulls[x.names.indexOf(entry.item)].head.sha);
  }
});

test('merged-prs-visible-close-on-merge', () => {
  const merged = (sha40, state, index) => ({ state: 'closed', merged_at: new Date(now).toISOString(), merge_commit_sha: 'f'.repeat(38) + (index + 16).toString(16) });
  const x = nine(merged);
  const run = () => plan(x.facts, x.states, [], [], x.usage);
  const first = run();
  assert.equal(first.some((entry) => entry.command?.type === 'close-on-merge'), false);
  assert.deepEqual(first.filter((entry) => entry.command?.type === 'link').map((entry) => entry.item).sort(), [...x.names].sort());
  assert.equal(first.length, x.names.length);
  for (const entry of first) assert.equal(entry.command.pr, x.pulls[x.names.indexOf(entry.item)].number);
  x.states.forEach((state, index) => { state.links.pr = x.pulls[index].number; });
  const closes = run();
  assert.deepEqual(closes.map((entry) => entry.command.type), x.names.map(() => 'close-on-merge'));
  assert.deepEqual(closes.map((entry) => entry.item).sort(), [...x.names].sort());
  for (const entry of closes) {
    const pr = x.pulls[x.names.indexOf(entry.item)];
    assert.equal(entry.command.pr, pr.number);
    assert.equal(entry.command.mergeSha, pr.merge_commit_sha);
    assert.equal(entry.guard.verifyMerge, true);
  }
});

test('same-input-same-output', () => {
  const x = scenario();
  const before = structuredClone(x);
  assert.deepEqual(run(x), run(x));
  assert.deepEqual(x, before);
  const actions = run(x);
  assert.equal(actions.length, 1);
  for (const field of ['id', 'key', 'kind', 'item', 'why', 'since', 'requestTemplate', 'guard', 'evidence']) assert.ok(Object.hasOwn(actions[0], field), field);
});

test('diagnosis-key-stable-across-sha', () => {
  const x = scenario();
  const first = diagnose(run(x));
  assert.ok(first);
  const next = 'c'.repeat(40);
  x.pr.head.sha = next;
  x.facts.items.demo.prepush.result.head = next;
  x.facts.items.demo.prepush.result.testedHead = next;
  x.facts.items.demo.packets.rev = next;
  const second = diagnose(run(x));
  assert.ok(second);
  assert.equal(first.key, second.key);
  assert.equal(first.id, second.id);
  assert.notEqual(first.requestTemplate.context.rev, second.requestTemplate.context.rev);
});

test('active evidence-bound diagnosis suppresses its logical action key', () => {
  const x = scenario();
  const selected = diagnose(run(x));
  assert.ok(selected);
  for (const status of ['Queued', 'Working', 'Needs you', 'Waiting for usage']) {
    const request = { id: 'retry', actionKey: 'distinct-retry-key', status,
      createdAt: new Date(now - 20 * 60_000).toISOString(),
      context: { item: 'demo', gate: 'prepush', diagnoseActionKey: selected.key } };
    assert.equal(diagnose(run(x, [], [request])), undefined, status);
  }
  for (const status of ['Done', 'Failed']) {
    const request = { id: 'retry', actionKey: 'distinct-retry-key', status,
      createdAt: new Date(now - 20 * 60_000).toISOString(),
      context: { item: 'demo', gate: 'prepush', diagnoseActionKey: selected.key } };
    assert.equal(diagnose(run(x, [], [request])).key, selected.key, status);
  }
});

test('evidence-bound diagnosis keeps the logical action cooldown', () => {
  const x = scenario();
  const selected = diagnose(run(x));
  const prior = { actionKey: 'distinct-retry-key', kind: 'judge',
    context: { item: 'demo', gate: 'prepush', diagnoseActionKey: selected.key },
    startedAt: now - 60_000 };
  const actions = run(x, [prior]);
  assert.equal(diagnose(actions), undefined);
  assert.match(actions[0].why, /cooldown/iu);
});

test('claude-cap-per-item-day-class', () => {
  const x = scenario();
  const first = diagnose(run(x));
  assert.ok(first);
  const entry = (item, gate, at, key) => ({ actionKey: key, kind: 'judge', context: { item, gate }, startedAt: at });
  const ledger = [entry('demo', 'prepush', now - 1000, 'one'), entry('demo', 'prepush', now - 2000, 'two')];
  const capped = run(x, ledger);
  assert.equal(diagnose(capped), undefined);
  assert.match(capped[0].why, /daily cap/i);
  assert.equal(capped[0].guard.recheckAt, new Date(now - 2000 + 86400000).toISOString());
  assert.ok(diagnose(run(x, [ledger[0], entry('demo', 'another-gate', now - 2000, 'two')])));
  assert.ok(diagnose(run(x, [ledger[0], entry('other', 'prepush', now - 2000, 'two')])));
  assert.ok(diagnose(run(x, [ledger[0], entry('demo', 'prepush', now - 86400001, 'two')])));
});

test('usage-exhausted-becomes-wait-with-reset', () => {
  const x = scenario();
  x.usage.value.pct7d = 95;
  x.facts.usageResetAt = { pct7d: now + 7200000 };
  const [result] = run(x);
  assert.equal(result.kind, 'wait');
  assert.match(result.why, /reserve/i);
  assert.equal(result.guard.recheckAt, new Date(now + 7200000).toISOString());
  assert.equal(result.command.at, result.guard.recheckAt);
  assert.equal(result.requestTemplate, undefined);
});

test('merged-pr-closes-item', () => {
  const x = scenario();
  x.pr.state = 'closed';
  x.pr.merged_at = new Date(now).toISOString();
  x.pr.merge_commit_sha = old;
  x.item.blockers = [{ id: 'B1', resolvedAt: null }];
  const [result] = run(x);
  assert.equal(result.kind, 'auto');
  assert.equal(result.command.type, 'close-on-merge');
  assert.equal(result.command.pr, 42);
  assert.equal(result.command.mergeSha, old);
  assert.ok(result.command.unmetGates.includes('prepush'));
  assert.equal(result.guard.verifyMerge, true);
});

test('unlinked-item-health-finding', () => {
  const x = scenario();
  x.item.links = { pr: null, branch: null, thread: null, backlog: [] };
  const finding = run(x).find((entry) => entry.why === 'Unlinked work item');
  assert.equal(finding?.kind, 'wait');
  assert.equal(finding.item, 'demo');
  assert.ok(finding.guard.recheckAt);
});

test('one-action-per-key', () => {
  const x = scenario();
  const result = plan(x.facts, [x.item, x.item], [], [], x.usage);
  assert.equal(result.length, 1);
  assert.equal(new Set(result.map((entry) => entry.key)).size, result.length);
  const request = { actionKey: result[0].key, status: 'Working', context: { item: 'demo' } };
  assert.equal(diagnose(run(x, [], [request])), undefined);
});

test('queued-actions-count-towards-cap', () => {
  const x = scenario();
  const requests = ['one', 'two'].map((actionKey) => ({
    actionKey, kind: 'judge', context: { item: 'demo', gate: 'prepush' },
    status: 'Queued', createdAt: new Date(now - 1000).toISOString(),
  }));
  const actions = run(x, [], requests);
  assert.equal(diagnose(actions), undefined);
  assert.match(actions[0].why, /daily cap/iu);
});

test('missing-history-and-stale-gate-wait', () => {
  const x = scenario();
  const missing = plan(x.facts, [x.item], undefined, [], x.usage);
  assert.equal(diagnose(missing), undefined);
  assert.ok(missing.some((entry) => /history is unknown/iu.test(entry.why)));
  x.facts.items.demo.prepush.result.head = old;
  const stale = run(x);
  assert.equal(diagnose(stale), undefined);
  assert.ok(stale.some((entry) => entry.why === 'prepush is unknown'));
});

test('ledger-rows-count-via-request-action-id', () => {
  const x = scenario();
  const requests = ['one', 'two'].map((id) => ({
    id, actionKey: `key-${id}`, kind: 'judge', context: { item: 'demo', gate: 'prepush' }, status: 'Done',
  }));
  const ledger = requests.map((request, index) => ({ actionId: request.id, at: new Date(now - 1000 - index).toISOString() }));
  assert.match(run(x, ledger, requests)[0].why, /daily cap/iu);
  assert.match(run(x, [{ actionId: 'missing', at: x.facts.generatedAt }], requests)[0].why, /history is unknown/iu);
});

test('planner-does-not-sort-caller-state', () => {
  const x = scenario();
  const states = [{ ...x.item, item: 'z-last' }, x.item];
  const before = structuredClone(states);
  Object.freeze(states);
  plan(x.facts, states, [], [], x.usage);
  assert.deepEqual(states, before);
});

test('unknown-github-never-advances', () => {
  const x = scenario();
  x.facts.github = { unknown: true, reason: 'gh-missing', since: x.facts.generatedAt };
  assert.equal(run(x).some((entry) => entry.command?.type === 'advance'), false);
  assert.ok(run(x).some((entry) => /GitHub is unknown/u.test(entry.why)));
});

test('current-gates-advance-only-with-evidence', () => {
  const x = scenario();
  const result = x.facts.items.demo.prepush.result;
  result.steps[0].status = 'ok';
  result.verdict = 'pass';
  result.failing = null;
  const advance = run(x).find((entry) => entry.command?.type === 'advance');
  assert.equal(advance?.kind, 'auto');
  assert.equal(advance.guard.head, head);
  assert.deepEqual(advance.evidence, [ref, ref]);
  x.facts.items.demo.packets.rev = old;
  assert.equal(run(x).some((entry) => entry.command?.type === 'advance'), false);
  x.facts.items.demo.packets.rev = head;
  x.item.blockers = [{ id: 'B1', resolvedAt: null }];
  assert.equal(run(x).some((entry) => entry.command?.type === 'advance'), false);
});

test('item-only-on-open-head-is-visible', () => {
  const x = scenario();
  const result = x.facts.items.demo.prepush.result;
  result.steps[0].status = 'ok';
  result.verdict = 'pass';
  result.failing = null;
  x.facts.git = { snapshots: [
    { ref: 'origin/develop', items: {} },
    { ref: head, branch: 'demo', items: { demo: { value: x.item } } },
  ], links: [], divergences: [] };
  const actions = plan(x.facts, undefined, [], [], x.usage);
  assert.equal(actions.find((entry) => entry.command?.type === 'advance')?.item, 'demo');
  x.facts.git.snapshots[1].comparison = { unknown: true };
  assert.equal(plan(x.facts, undefined, [], [], x.usage).some((entry) => entry.command?.type === 'advance'), false);
});

test('owner-decision-is-a-you-action', () => {
  const x = scenario();
  x.facts.rounds = [{ item: 'demo', roundId: 'R1', revision: 2, status: 'pending' }];
  const result = run(x).find((entry) => entry.kind === 'you');
  assert.equal(result?.requestTemplate.roundId, 'R1');
  assert.equal(result.requestTemplate.revision, 2);
  assert.equal(result.guard.owner, true);
});

// Hardening: malformed rows, unsafe ids, clock, merged-PR trust, projected starts.
const quiet = (call) => { assert.doesNotThrow(call); return call(); };

test('malformed-rows-never-throw', () => {
  const x = scenario();
  const bad = [null, undefined, 7, 'text', [], true];
  for (const value of bad) {
    const rowsOf = (key) => ({ ...x, facts: { ...x.facts, [key]: [value] } });
    quiet(() => run(x, [], [value]));
    quiet(() => run(x, [value], []));
    quiet(() => plan(x.facts, [value, x.item], [], [], x.usage));
    quiet(() => plan(x.facts, value, [], [], x.usage));
    quiet(() => run(rowsOf('rounds')));
    quiet(() => run(rowsOf('items')));
    quiet(() => run(rowsOf('git')));
    const pulled = structuredClone(x.facts);
    pulled.github.value.pulls.push(value);
    quiet(() => plan(pulled, [x.item], [], [], x.usage));
    const gitted = structuredClone(x.facts);
    gitted.git = { snapshots: [value], links: [value], divergences: [value] };
    quiet(() => plan(gitted, undefined, [], [], x.usage));
    quiet(() => plan(gitted, [x.item], [], [], x.usage));
  }
  quiet(() => plan(null));
  quiet(() => plan(undefined));
  quiet(() => plan(5));
  quiet(() => plan('text'));
  assert.ok(plan(null).every((entry) => entry.kind === 'wait'));
  assert.ok(plan(null).length <= 1);
  const withNull = run(x, [], [null]);
  assert.ok(diagnose(withNull), 'null request rows are treated as absent');
  const nullBlocker = structuredClone(x);
  nullBlocker.item.blockers = [null];
  quiet(() => run(nullBlocker));
  const nullCheck = structuredClone(x);
  nullCheck.facts.github.value.heads[head].checkRuns = [null];
  quiet(() => run(nullCheck));
});

test('merged-pr-needs-trusted-base-repo-and-complete-list', () => {
  const merged = () => {
    const x = scenario();
    x.item.links.pr = null;
    Object.assign(x.pr, { state: 'closed', merged_at: new Date(now).toISOString(), merge_commit_sha: old });
    return x;
  };
  const types = (x) => run(x).map((entry) => entry.command?.type ?? entry.kind);
  assert.deepEqual(types(merged()), ['link']);
  const truncated = merged();
  truncated.facts.github.value.truncated.pulls = true;
  assert.equal(run(truncated).some((entry) => entry.kind === 'auto'), false);
  const byNumber = merged();
  byNumber.item.links.pr = 42;
  byNumber.facts.github.value.truncated.pulls = true;
  assert.ok(run(byNumber).some((entry) => entry.command?.type === 'close-on-merge'), 'a recorded pr number does not need the full list');
  const other = merged();
  other.pr.base.ref = 'release';
  assert.equal(run(other).some((entry) => entry.kind === 'auto'), false);
  assert.ok(run(other).some((entry) => entry.kind === 'wait' && /does not target/u.test(entry.why)));
  const fork = merged();
  fork.pr.head.repo = { full_name: 'someone/repo' };
  assert.equal(run(fork).some((entry) => entry.kind === 'auto'), false);
  const noRepo = merged();
  delete noRepo.pr.head.repo;
  assert.equal(run(noRepo).some((entry) => entry.kind === 'auto'), false);
  assert.ok(run(noRepo).some((entry) => entry.kind === 'wait'));
  for (const make of [() => { const y = merged(); y.item.links.pr = 42; y.pr.base.ref = 'release'; return y; },
    () => { const y = merged(); y.item.links.pr = 42; y.pr.head.repo = { full_name: 'someone/repo' }; return y; },
    () => { const y = merged(); y.item.links.pr = 42; delete y.pr.base; return y; }]) {
    assert.equal(run(make()).some((entry) => entry.command?.type === 'close-on-merge'), false);
  }
});

function truncatedMergedLookup() {
  const x = scenario();
  x.item.links.pr = null;
  Object.assign(x.pr, { state: 'closed', merged_at: new Date(now).toISOString(), merge_commit_sha: old });
  const github = x.facts.github.value;
  github.truncated.pulls = true;
  github.lookups = { branches: { demo: { complete: true, numbers: [42] } }, numbers: {}, unknown: [] };
  return x;
}

test('exact merged branch lookup links and a recorded number closes with a truncated list', () => {
  const x = truncatedMergedLookup();
  const link = run(x).find((entry) => entry.item === x.item.item);
  assert.equal(link.kind, 'auto');
  assert.deepEqual(link.command, { type: 'link', pr: 42 });
  x.item.links.pr = link.command.pr;
  x.facts.github.value.lookups = { branches: {}, numbers: { 42: true }, unknown: [] };
  const close = run(x).find((entry) => entry.item === x.item.item);
  assert.equal(close.kind, 'auto');
  assert.equal(close.command.type, 'close-on-merge');
  assert.equal(close.command.mergeSha, old);
});

test('overlaid item produces no actions or waits, including an open decision round', () => {
  const x = truncatedMergedLookup();
  x.facts.rounds = [{ item: 'demo', status: 'pending', roundId: 'R1', revision: 1 }];
  assert.deepEqual(run(x).filter((entry) => entry.item === 'demo').map((entry) => entry.kind).sort(), ['auto', 'you']);
  x.facts.closed = { schema: 1, items: { demo: { pr: 42, mergeSha: old, mergedAt: x.pr.merged_at,
    verifiedAt: x.facts.generatedAt } } };
  assert.deepEqual(run(x).filter((entry) => entry.item === 'demo'), []);
});

test('incomplete or mismatched exact branch lookup still waits', () => {
  for (const evidence of [{ complete: false, numbers: [42] }, { complete: true, numbers: [43] }]) {
    const x = truncatedMergedLookup();
    x.facts.github.value.lookups.branches.demo = evidence;
    const entry = run(x).find((entry) => entry.item === x.item.item);
    assert.equal(entry.kind, 'wait');
    assert.match(entry.why, /merged branch match is unverified/u);
  }
});

test('two PRs on one branch still produce pr-ambiguous', () => {
  const x = truncatedMergedLookup();
  const github = x.facts.github.value;
  github.pulls.push({ ...x.pr, number: 43 });
  github.lookups.branches.demo.numbers.push(43);
  const entry = run(x).find((entry) => entry.item === x.item.item);
  assert.equal(entry.kind, 'wait');
  assert.deepEqual(JSON.parse(entry.key), ['demo', 'pr-ambiguous']);
});

test('exact open number or branch evidence lets the planner evaluate the existing gates', () => {
  for (const byNumber of [true, false]) {
    const x = scenario();
    const { github } = x.facts;
    github.value.truncated.pulls = true;
    if (!byNumber) x.item.links.pr = null;
    assert.ok(run(x).some((entry) => entry.why === 'No verified open pull request branch'));
    github.value.lookups = byNumber ? { numbers: { 42: true } }
      : { branches: { demo: { complete: true, numbers: [42] } } };
    assert.equal(diagnose(run(x))?.item, 'demo');
  }
});

test('failure-class-is-sanitised', () => {
  // gate-result validation already rejects unknown classes, so an unsafe class can only
  // reach the planner by a validator change; the planner must still never put one in a key.
  for (const unsafe of ['Bad Class', 'a'.repeat(41), '../x', '', 7, null, { a: 1 }, 'UPPER']) {
    const x = scenario();
    x.facts.items.demo.prepush.result.failing.class = unsafe;
    const result = quiet(() => run(x));
    for (const entry of result) {
      assert.equal(JSON.stringify(entry).includes('Bad Class'), false);
      assert.equal(JSON.stringify(entry).includes('../x'), false);
    }
  }
  for (const valid of ['stale-branch', 'assertion', 'other']) {
    const x = scenario();
    x.facts.items.demo.prepush.result.failing.class = valid;
    const found = diagnose(run(x));
    assert.equal(found.requestTemplate.context.class, valid);
    assert.deepEqual(JSON.parse(found.key), ['demo', 'prepush', valid]);
  }
});

test('round-and-request-ids-are-validated', () => {
  const x = scenario();
  const good = { item: 'demo', roundId: 'R1.a_b-2', revision: 0, status: 'pending' };
  const bads = [{ roundId: '..' }, { roundId: '.' }, { roundId: 'a..b' }, { roundId: '../../etc' }, { roundId: 'a/b' },
    { roundId: 'a'.repeat(81) }, { roundId: '' }, { roundId: 5 }, { roundId: null }, { revision: -1 }, { revision: 1.5 },
    { revision: '1' }, { revision: Number.MAX_SAFE_INTEGER + 1 }, { revision: undefined }, { item: '../x' }];
  x.facts.rounds = [good, ...bads.map((patch) => ({ ...good, ...patch }))];
  const you = run(x).filter((entry) => entry.kind === 'you');
  assert.equal(you.length, 1);
  assert.equal(you[0].requestTemplate.roundId, 'R1.a_b-2');
  assert.equal(you[0].requestTemplate.revision, 0);
  const wanted = (id) => ({ id, actionKey: 'k', status: 'Needs you', context: { item: 'demo' } });
  const ids = ['ok-1', '..', 'a..b', '../x', 'a/b', '', 'a'.repeat(81), 5, null, undefined];
  const answers = run(x, [], ids.map(wanted)).filter((entry) => entry.requestTemplate?.kind === 'answer-request');
  assert.deepEqual(answers.map((entry) => entry.requestTemplate.requestId), ['ok-1']);
});

test('bad-timestamps-never-throw', () => {
  const x = scenario();
  x.usage.value.pct7d = 95;
  x.facts.usageResetAt = { pct7d: Number.MAX_SAFE_INTEGER };
  const [result] = quiet(() => run(x));
  assert.equal(result.kind, 'wait');
  assert.equal(result.guard.recheckAt, new Date(now + 600000).toISOString());
  const far = scenario();
  far.facts.generatedAt = '+275760-09-13T00:00:00.000Z';
  far.usage.observedAt = far.facts.generatedAt;
  quiet(() => run(far));
});

test('generated-at-must-be-strict-utc-iso', () => {
  for (const value of [undefined, null, 5, now, '', 'yesterday', '2026-12-09', '2026-12-09T12:00:00+00:00', '2026-12-09T12:00:00',
    '2026-02-31T12:00:00.000Z', '2026-12-09 12:00:00Z', {}, []]) {
    const x = scenario();
    x.facts.generatedAt = value;
    const result = quiet(() => run(x));
    assert.equal(result.length, 1, String(value));
    assert.equal(result[0].kind, 'wait');
    assert.equal(JSON.parse(result[0].key)[1], 'facts-time-unknown');
    assert.equal(result[0].since, null);
    assert.equal(result.some((entry) => entry.kind === 'auto' || entry.kind === 'claude'), false);
  }
  const x = scenario();
  x.facts.generatedAt = '2026-12-09T12:00:00Z';
  x.usage.observedAt = x.facts.generatedAt;
  assert.ok(diagnose(run(x)), 'the short Z form is still a valid UTC time');
});

function crowd(count, gatesPerItem = 1) {
  const x = scenario();
  const pulls = [], items = {}, heads = {}, grid = {}, states = [];
  for (let index = 0; index < count; index += 1) {
    const name = `item-${index}`;
    const sha40 = (index + 1).toString(16).padStart(2, '0').repeat(20);
    const result = structuredClone(x.facts.items.demo.prepush.result);
    Object.assign(result, { head: sha40, testedHead: sha40 });
    states.push({ ...structuredClone(x.item), item: name, links: { pr: 100 + index, branch: name, thread: null, backlog: [] } });
    pulls.push({ number: 100 + index, state: 'open', head: { sha: sha40, ref: name, repo }, base: { ref: 'develop', repo }, html_url: ref });
    heads[sha40] = { checkRuns: [], statuses: [] };
    grid[sha40] = { checkRuns: false, statuses: false };
    // A second failing gate: packets also fail for the same head.
    items[name] = { prepush: { result, evidence: ref }, packets: { state: gatesPerItem > 1 ? 'fail' : 'pass', rev: sha40, evidence: ref }, requiredChecks: ['fast-build'] };
  }
  const facts = { ...x.facts, items, github: { value: { pulls, heads, truncated: { pulls: false, heads: grid } } } };
  return { facts, states, usage: x.usage };
}

test('projected-starts-count-against-parallel-cap-and-item', () => {
  const cap = Number(/const parallelCap = (\d+);/u.exec(readFileSync(new URL('../dispatch/guard.mjs', import.meta.url), 'utf8'))?.[1]);
  assert.ok(cap >= 1 && cap < 6);
  const x = crowd(6);
  const actions = plan(x.facts, x.states, [], [], x.usage);
  assert.equal(actions.filter((entry) => entry.kind === 'claude').length, cap);
  assert.equal(actions.filter((entry) => entry.kind === 'wait' && /parallel job cap/iu.test(entry.why)).length, 6 - cap);
  // Real running jobs and projected ones share the cap.
  const busy = [{ actionKey: 'busy', kind: 'judge', status: 'Working', createdAt: new Date(now - 1000).toISOString(), context: { item: 'elsewhere', gate: 'prepush' } }];
  assert.equal(plan(x.facts, x.states, [], busy, x.usage).filter((entry) => entry.kind === 'claude').length, cap - 1);
  // One job per item: two failing gates on one item start only one.
  const two = crowd(1, 2);
  const failing = plan(two.facts, two.states, [], [], two.usage);
  assert.equal(failing.filter((entry) => entry.kind === 'claude').length, 1);
  assert.ok(failing.some((entry) => entry.kind === 'wait' && /already running for this item/iu.test(entry.why)));
});

test('malformed-status-description-does-not-hide-item', () => {
  const x = scenario();
  const result = x.facts.items.demo.prepush.result;
  result.steps[0].status = 'ok';
  result.verdict = 'pass';
  result.failing = null;
  result.regression = { ratchet: 'pass', diffCover: 'pass' };
  x.facts.github.value.heads[head].statuses = [
    { context: 'factory/bad', description: 42, state: 'success' },
    { context: 'factory/goal-recorded', description: 'owner (hand-recorded)', state: 'success', target_url: ref },
  ];
  const actions = run(x);
  assert.equal(actions.filter((entry) => entry.command?.type === 'advance').length, 1);
  assert.ok(actions.some((entry) => entry.why === 'goal-recorded (hand-recorded): success'));
  assert.equal(actions.some((entry) => entry.why === 'Work item inputs are malformed'), false);
});

test('coverage-without-local-result-requires-cloud-evidence', () => {
  const x = scenario();
  x.item.stage = 'discover';
  x.item.stages.discover = { updatedAt: x.facts.generatedAt };
  x.facts.items.demo = { requiredChecks: ['fast-build'],
    attestationReader: () => ({ verified: true, gate: 'goal-recorded', rev: head, state: 'pass', evidence: ref }) };
  const actions = () => plan(x.facts, [x.item], [], [], x.usage, { wiring: true });
  assert.equal(actions().filter((entry) => entry.command?.type === 'advance').length, 0);
  assert.ok(actions().some((entry) => entry.why.includes('cloud CI is unknown')));
  x.facts.github.value.heads[head].checkRuns = [{ name: 'fast-build', status: 'completed', conclusion: 'success', html_url: ref }];
  const advance = actions().find((entry) => entry.command?.type === 'advance');
  assert.ok(advance);
  assert.match(advance.note, /not locally evidenced/u);
  assert.deepEqual(advance.cloudEvidence, [ref]);
  x.facts.github.value.heads[head].checkRuns[0].conclusion = 'failure';
  assert.equal(actions().filter((entry) => entry.command?.type === 'advance').length, 0);
});
