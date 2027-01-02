// BL-1234: tests for tools/release/rc-roll.mjs (rolling rc scope, owner standing policy 20 Dec 2026).
// Pure planner cases, then an end-to-end run in a scratch repository: a bare "origin", the factory's checkout, real git, and a fake GitHub
// (pull requests, required checks, merges done with real git, releases). The publish is stubbed: no real promote, release or tag on GitHub.
// Run: node --test tools/release/test-rc-roll.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { planRoll, ensure, mergeGreen, parseArgs, retag, realDeps, ROLLING_POLICY_ID, reasonText, Usage } from './rc-roll.mjs';
import { checkReleaseScope, OWNER_DELEGATION_ID } from './check-release-scope.mjs';
import { parseScopeItems } from './backlog-parser.mjs';
import { check as requirementsCheck } from '../requirements/check.mjs';
import { freeze, parseArgs as cadenceArgs, realDeps as cadenceDeps, stepGates, stepPromote, stepRelease, stepSnapshot, stepVerify } from './rc-cadence.mjs';

const DATE = '2026-12-20';
const BASE = [
  '# Backlog', '', '## Planned now',
  '- [x] **BL-1** [Must, rc.6] Shipped thing; Merged: #10',
  '- [ ] **BL-2** [Must, owner ask, rc.6] Open must moved before; Moved: rc.4 -> rc.5; first reason is long enough; Moved: rc.5 -> rc.6; second reason is long enough; Owner-Delegation: ' + OWNER_DELEGATION_ID,
  '- [ ] **BL-3** [Should, P1, rc.6] Open should, two lines',
  '  continued on a second line with Depends: BL-1',
  '- [ ] **BL-4** [Could, rc.5] Stale tag left from rc.5',
  '- [ ] **BL-5** [Must, rc.7] Already promised to the next rc',
  '- [ ] **BL-6** [Must] Untagged',
  '- [~] **BL-7** [Should, rc.5] Dropped; Dropped: not wanted any more by the owner',
  '',
].join('\n');
const SCOPE = { 'rc.5': { items: [{ id: 'BL-4', title: 'x', approvedRef: 'cmsg_approvedFour', markers: ['m4'] }, { id: 'BL-1', title: 'one', approvedRef: 'cmsg_approvedOne', markers: ['m1'] }], deferrals: [] } };

test('arguments: fixed shapes only', () => {
  assert.throws(() => parseArgs(['plan']), Usage);
  assert.throws(() => parseArgs(['ensure', '--target', '6', '--base', '../x']), Usage);
  assert.throws(() => parseArgs(['ensure', '--target', '6', '--wait-minutes', '500']), Usage);
  assert.throws(() => parseArgs(['merge-green', '--head', 'feature/x']), Usage, 'only whatsnew/ and auto-roll/ branches are merged');
  assert.equal(parseArgs(['merge-green', '--head', 'whatsnew/0.1.0-rc.98']).head, 'whatsnew/0.1.0-rc.98');
  assert.equal(parseArgs(['ensure', '--target', '97']).target, 97);
});

test('retag: only the rc token in the leading tag block', () => {
  assert.equal(retag('- [ ] **BL-9** [Must, rc.6] text rc.6', 'BL-9', 6, 7), '- [ ] **BL-9** [Must, rc.7] text rc.6');
  assert.equal(retag('- [ ] **BL-9** [Must, rc.60] x', 'BL-9', 6, 7), null, 'rc.60 is not rc.6');
  assert.equal(retag('- [ ] **BL-9** [owner thread: a, missing, rc.6] x', 'BL-9', 6, 7), '- [ ] **BL-9** [owner thread: a, missing, rc.7] x');
});

test('plan: every unfinished non-blocker item rc<=N moves to N+1, history and priority kept, nothing dropped', () => {
  const p = planRoll({ backlogText: BASE, scope: SCOPE, target: 6, date: DATE, baseText: BASE });
  assert.deepEqual(p.moves.map((m) => [m.id, m.from, m.to, m.times, m.originalRc]), [['BL-2', 6, 7, 3, 4], ['BL-3', 6, 7, 1, 6], ['BL-4', 5, 7, 1, 5]]);
  const after = new Map(parseScopeItems(p.backlogText).map((x) => [x.id, x]));
  assert.equal(after.get('BL-2').rc, 7); assert.equal(after.get('BL-2').must, true); assert.equal(after.get('BL-2').ownerAsk, true);
  assert.equal(after.get('BL-2').movedCount, 3, 'earlier moves kept');
  assert.equal(after.get('BL-2').ownerDelegation, OWNER_DELEGATION_ID, 'an existing delegation is kept, not doubled');
  assert.equal(after.get('BL-3').ownerDelegation, ROLLING_POLICY_ID);
  assert.deepEqual(after.get('BL-3').depends, ['BL-1'], 'Depends survives');
  assert.match(p.backlogText, /\[Should, P1, rc\.7\]/);
  assert.match(p.backlogText.split('\n').find((l) => l.startsWith('  continued')), /^ {2}continued on a second line with Depends: BL-1; Moved: rc\.6 -> rc\.7; rolled at the rc\.6 freeze/, 'appended to the last line of the item');
  for (const id of ['BL-1', 'BL-5', 'BL-6', 'BL-7']) assert.equal(after.get(id).body, parseScopeItems(BASE).find((x) => x.id === id).body, `${id} untouched`);
  assert.equal(p.self.ok, true, p.self.errors.join('\n'));
  // rc-scope: rc.6 declared with no owner-approved item; the rc.5 approval of BL-1 is never copied into rc.6; every move is a cited deferral.
  assert.deepEqual(p.scope['rc.6'].items, []);
  assert.equal(p.scope['rc.6'].declaredBy.policy, ROLLING_POLICY_ID);
  assert.deepEqual(p.scope['rc.6'].deferrals.map((d) => [d.id, d.ref, d.to]), [['BL-2', ROLLING_POLICY_ID, 'rc.7'], ['BL-3', ROLLING_POLICY_ID, 'rc.7'], ['BL-4', ROLLING_POLICY_ID, 'rc.7']]);
  assert.deepEqual(p.scope['rc.5'], SCOPE['rc.5']);
  assert.equal(JSON.stringify(SCOPE).includes('rc.6'), false, 'input not mutated');
  // Idempotent: a second roll of the result changes nothing.
  const again = planRoll({ backlogText: p.backlogText, scope: p.scope, target: 6, date: DATE });
  assert.equal(again.changed, false); assert.equal(again.moves.length, 0);
});

test('plan: before the roll the gates refuse; after it the release scope and the requirements chain pass', () => {
  assert.equal(checkReleaseScope({ backlogText: BASE, baseText: BASE, target: 6, scopeData: SCOPE }).ok, false);
  const p = planRoll({ backlogText: BASE, scope: SCOPE, target: 6, date: DATE, baseText: BASE });
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rc-roll-req-'));
  try {
    const run = (text, scope) => {
      fs.writeFileSync(path.join(dir, 'B.md'), text); fs.writeFileSync(path.join(dir, 's.json'), JSON.stringify(scope));
      return requirementsCheck({ rc: 6, scopePath: path.join(dir, 's.json'), backlogPath: path.join(dir, 'B.md'), screensPath: path.join(dir, 'none.json'), shippedPath: path.join(dir, 'none.json'), commits: new Map(), only: ['S0', 'S1', 'S4', 'S7'] });
    };
    const before = run(BASE, SCOPE), after = run(p.backlogText, p.scope);
    const rules = (r) => (r.problems ?? r).map((x) => `${x.rule} ${x.id}`);
    assert.ok(rules(before).includes('S0 rc.6'), JSON.stringify(rules(before)));
    // Only BL-1 is left: ticked for rc.6 with its approval recorded under rc.5. The roll never copies an approval, so a person records it.
    assert.deepEqual(rules(after), ['S7 BL-1'], 'S0, S1 and S4 pass after the roll');
    const recorded = { ...p.scope, 'rc.6': { ...p.scope['rc.6'], items: [{ id: 'BL-1', approvedRef: 'cmsg_ownerSaysRc6', markers: ['m1'] }] } };
    assert.deepEqual(rules(run(p.backlogText, recorded)), [], 'with the owner approval recorded by a person everything passes');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('plan: a designated blocker is never moved and still holds; an approved rc.N item takes its approval to rc.N+1', () => {
  const text = BASE.replace('Open should, two lines', 'Open should, two lines; Blocker: true');
  const scope = { ...SCOPE, 'rc.6': { items: [{ id: 'BL-2', approvedRef: 'cmsg_ownerTwo', markers: ['m2'] }], deferrals: [{ id: 'BL-9', ref: 'cmsg_x', blocker: true }] } };
  const p = planRoll({ backlogText: text, scope, target: 6, date: DATE, baseText: text });
  assert.deepEqual(p.blockers, [{ id: 'BL-3', rc: 6 }]);
  assert.ok(!p.moves.some((m) => m.id === 'BL-3'));
  assert.equal(p.self.ok, false, 'the gate still refuses the release');
  assert.ok(p.self.errors.some((e) => e.startsWith('BL-3 ')));
  assert.deepEqual(p.scope['rc.7'].items.map((x) => [x.id, x.approvedRef]), [['BL-2', 'cmsg_ownerTwo']], 'approval travels with the item');
  assert.ok(!p.scope['rc.6'].items.some((x) => x.id === 'BL-2'));
  const viaScope = planRoll({ backlogText: BASE, scope: { ...SCOPE, 'rc.7': { items: [{ id: 'BL-4', blocker: true, approvedRef: 'cmsg_b' }] } }, target: 6, date: DATE });
  assert.deepEqual(viaScope.blockers, [{ id: 'BL-4', rc: 5 }], 'blocker: true in rc-scope.json counts too');
});

test('plan: CRLF files keep CRLF', () => {
  const p = planRoll({ backlogText: BASE.replace(/\n/g, '\r\n'), scope: SCOPE, target: 6, date: DATE });
  assert.ok(p.changed);
  assert.equal(p.backlogText.split('\r\n').length, BASE.split('\n').length);
  assert.ok(!/[^\r]\n/.test(p.backlogText));
});

// ---- end to end in a scratch repository ------------------------------------------------------------------------------------

const git = (cwd, ...args) => {
  const r = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) throw new Error(`git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout.trim();
};

function scratch() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'rc-roll-e2e-'));
  const origin = path.join(root, 'origin.git'), seed = path.join(root, 'seed'), runtime = path.join(root, 'runtime'), merger = path.join(root, 'merger');
  git(root, 'init', '-q', '--bare', '-b', 'master', origin);
  git(root, '-c', 'core.autocrlf=false', 'clone', '-q', origin, seed);
  for (const d of [seed]) { git(d, 'config', 'user.email', 't@t'); git(d, 'config', 'user.name', 't'); git(d, 'config', 'core.autocrlf', 'false'); }
  fs.mkdirSync(path.join(seed, 'docs', 'requirements'), { recursive: true });
  fs.writeFileSync(path.join(seed, 'docs', 'BACKLOG.md'), BASE);
  fs.writeFileSync(path.join(seed, 'docs', 'requirements', 'rc-scope.json'), `${JSON.stringify(SCOPE, null, 1)}\n`);
  fs.writeFileSync(path.join(seed, 'app.go'), 'package main\n');
  git(seed, 'add', '-A'); git(seed, 'commit', '-q', '-m', 'seed'); git(seed, 'tag', 'v0.1.0-rc.5');
  git(seed, 'push', '-q', 'origin', 'master', '--tags'); git(seed, 'push', '-q', 'origin', 'master:develop');
  fs.writeFileSync(path.join(seed, 'app.go'), 'package main\n// rc.6 work\n');
  git(seed, 'commit', '-qam', 'BL-1: product change'); git(seed, 'push', '-q', 'origin', 'HEAD:develop');
  for (const [d, b] of [[runtime, 'develop'], [merger, 'develop']]) {
    git(root, '-c', 'core.autocrlf=false', 'clone', '-q', '-b', b, origin, d);
    git(d, 'config', 'user.email', 'f@f'); git(d, 'config', 'user.name', 'factory'); git(d, 'config', 'core.autocrlf', 'false');
  }
  return { root, origin, runtime, merger };
}

/** GitHub as far as the roll and the packet steps use it. Merges are real merges into the bare origin. */
function fakeGh(s) {
  const st = { prs: [], next: 100, checks: {}, createFails: 0, mergeFails: 0, releases: {}, calls: [] };
  const merge = (pr) => {
    git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'develop', 'origin/develop');
    git(s.merger, 'merge', '-q', '--no-ff', '-m', `Merge pull request #${pr.number} from ${pr.headRefName}`, `origin/${pr.headRefName}`);
    git(s.merger, 'push', '-q', 'origin', 'develop', `:${pr.headRefName}`);
  };
  const gh = (args) => {
    st.calls.push(args.join(' '));
    const val = (f) => args[args.indexOf(f) + 1];
    if (args[0] === 'pr' && args[1] === 'list') {
      const want = val('--state'), head = args.includes('--head') ? val('--head') : null;
      // As GitHub does: deleting the head branch of an open pull request closes it.
      for (const p of st.prs) if (p.state === 'open' && !git(s.merger, 'ls-remote', '--heads', 'origin', p.headRefName)) p.state = 'closed';
      const rows = st.prs.filter((p) => (want === 'open' ? p.state === 'open' : p.state !== 'open') && (!head || p.headRefName === head));
      return { code: 0, out: JSON.stringify(rows.map((p) => ({ number: p.number, headRefName: p.headRefName, createdAt: p.createdAt, url: p.url, mergedAt: p.mergedAt ?? null }))), err: '' };
    }
    if (args[0] === 'pr' && args[1] === 'create') {
      if (st.createFails > 0) { st.createFails -= 1; return { code: 1, out: '', err: 'killed before the pull request was opened' }; }
      const n = st.next++; const pr = { number: n, headRefName: val('--head'), createdAt: st.clock().toISOString(), url: `https://github.test/pull/${n}`, state: 'open', title: val('--title') };
      st.prs.push(pr); st.checks[n] = 'pending';
      return { code: 0, out: `${pr.url}\n`, err: '' };
    }
    if (args[0] === 'pr' && args[1] === 'view') {
      const pr = st.prs.find((p) => p.number === Number(args[2]));
      git(s.merger, 'fetch', '-q', 'origin');
      const files = pr.files ?? git(s.merger, 'diff', '--name-only', `origin/develop...origin/${pr.headRefName}`).split('\n').filter(Boolean);
      const headRefOid = git(s.merger, 'rev-parse', `origin/${pr.headRefName}`);
      return { code: 0, out: JSON.stringify({ state: pr.state.toUpperCase(), mergeable: st.mergeable ?? 'MERGEABLE', headRefName: pr.headRefName, headRefOid, files: files.map((f) => ({ path: f })) }), err: '' };
    }
    if (args[0] === 'pr' && args[1] === 'checks') {
      if (st.onChecks) { const f = st.onChecks; st.onChecks = null; f(Number(args[2])); }
      const b = st.checks[Number(args[2])];
      return { code: b === 'pending' ? 8 : b === 'fail' ? 1 : 0, out: JSON.stringify([{ name: 'fast-build', bucket: b }]), err: '' };
    }
    if (args[0] === 'pr' && args[1] === 'merge') {
      const pr = st.prs.find((p) => p.number === Number(args[2]));
      st.mergeArgs = args;
      git(s.merger, 'fetch', '-q', 'origin');
      if (args.includes('--match-head-commit') && git(s.merger, 'rev-parse', `origin/${pr.headRefName}`) !== val('--match-head-commit')) return { code: 1, out: '', err: 'Head branch was modified. Review and try the merge again.' };
      if (st.baseMoves > 0) { st.baseMoves -= 1; return { code: 1, out: '', err: 'GraphQL: Base branch was modified. Review and try the merge again. (mergePullRequest)' }; }
      if (st.mergeFails > 0) { st.mergeFails -= 1; merge(pr); return { code: 1, out: '', err: 'killed after the merge' }; }
      merge(pr); pr.state = 'merged'; pr.mergedAt = st.clock().toISOString();
      return { code: 0, out: '', err: '' };
    }
    if (args[0] === 'release' && args[1] === 'view') {
      const r = st.releases[args[2]];
      return r ? { code: 0, out: JSON.stringify(r), err: '' } : { code: 1, out: '', err: 'release not found' };
    }
    // Is the commit in master? The promote step asks before anything else (BL-1302).
    const compared = args[0] === 'api' && /\/compare\/([0-9a-f]{40})\.\.\.master$/u.exec(args.at(-1));
    if (compared) {
      git(s.merger, 'fetch', '-q', 'origin');
      return { code: 0, out: JSON.stringify({ status: git(s.merger, 'merge-base', compared[1], 'origin/master') === compared[1] ? 'ahead' : 'diverged' }), err: '' };
    }
    throw new Error(`unexpected gh ${args.join(' ')}`);
  };
  return { st, gh };
}

function rollDeps(s, fake, clock) {
  fake.st.clock = () => new Date(clock.t);
  return { ...realDeps({ cwd: s.runtime }), gh: fake.gh, now: () => new Date(clock.t), sleep: (ms) => { clock.t += ms; } };
}
const opts = (o = {}) => ({ target: 6, repo: 'acme/app', base: 'develop', date: DATE, waitMinutes: 0, ...o });
const atDevelop = (s, file) => { git(s.runtime, 'fetch', '-q', 'origin'); return git(s.runtime, 'show', `origin/develop:${file}`); };

test('e2e: roll opened, required checks wait, merged on green, then clean; the gates pass on develop and the history is kept', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const before = git(s.runtime, 'rev-parse', 'HEAD');
    const a = ensure(opts(), deps);
    assert.equal(a.state, 'opened', JSON.stringify(a)); assert.equal(a.moves, 3);
    assert.equal(fake.st.prs.length, 1); assert.match(fake.st.prs[0].headRefName, /^auto-roll\/rc\.6-[0-9a-f]{7}$/);
    assert.equal(git(s.runtime, 'rev-parse', 'HEAD'), before, 'the checkout is not touched'); assert.equal(git(s.runtime, 'status', '--porcelain'), '');
    const b = ensure(opts(), deps);
    assert.equal(b.state, 'waiting', 'checks still running: no second pull request'); assert.equal(fake.st.prs.length, 1);
    fake.st.checks[a.pr] = 'pass';
    const c = ensure(opts(), deps);
    assert.equal(c.state, 'merged', JSON.stringify(c));
    const d = ensure(opts(), deps);
    assert.equal(d.state, 'clean', JSON.stringify(d));
    const text = atDevelop(s, 'docs/BACKLOG.md'), scope = JSON.parse(atDevelop(s, 'docs/requirements/rc-scope.json'));
    const r = checkReleaseScope({ backlogText: text, baseText: git(s.runtime, 'show', 'v0.1.0-rc.5:docs/BACKLOG.md'), target: 6, scopeData: scope });
    assert.equal(r.ok, true, r.errors.join('\n'));
    assert.ok(r.warnings.some((w) => /REPEAT-DEFER BL-2: moved 3 times/.test(w)), 'repeat deferral is flagged');
    assert.match(text, new RegExp(`Moved: rc\\.6 -> rc\\.7; ${reasonText(6, DATE).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`));
    assert.equal(git(s.runtime, 'log', '-1', '--format=%s', 'origin/develop'), `Merge pull request #${a.pr} from ${fake.st.prs[0].headRefName}`);
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: a failed push opens nothing; the next run pushes and opens', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const hook = path.join(s.origin, 'hooks', 'pre-receive');
    fs.writeFileSync(hook, '#!/bin/sh\nwhile read o n r; do case "$r" in refs/heads/auto-roll/*) echo refused >&2; exit 1;; esac; done\nexit 0\n', { mode: 0o755 });
    const a = ensure(opts(), deps);
    assert.equal(a.state, 'failed'); assert.match(a.reason, /git push of auto-roll\/rc\.6-.* failed/); assert.equal(fake.st.prs.length, 0);
    fs.rmSync(hook);
    assert.equal(ensure(opts(), deps).state, 'opened'); assert.equal(fake.st.prs.length, 1);
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: cut off after the push and before the pull request: the next run opens it for the same commit, without a second push', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    fake.st.createFails = 1;
    const a = ensure(opts(), deps);
    assert.equal(a.state, 'failed'); assert.match(a.reason, /pushed but the pull request could not be opened/);
    const pushed = git(s.runtime, 'ls-remote', 'origin', `refs/heads/${a.branch}`).split('\t')[0];
    const b = ensure(opts(), deps);
    assert.equal(b.state, 'opened'); assert.equal(b.branch, a.branch);
    assert.equal(git(s.runtime, 'ls-remote', 'origin', `refs/heads/${a.branch}`).split('\t')[0], pushed, 'same commit, not pushed again');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: red required check fails and stays open for a person; stuck over 3 hours fails; closed by a person is respected; killed after merge is clean', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const a = ensure(opts(), deps);
    fake.st.checks[a.pr] = 'fail';
    const red = ensure(opts(), deps);
    assert.equal(red.state, 'failed'); assert.match(red.reason, /required check failed.*fast-build/); assert.equal(fake.st.prs.filter((p) => p.state === 'open').length, 1);
    fake.st.checks[a.pr] = 'pending'; clock.t += 4 * 3_600_000;
    const stuck = ensure(opts(), deps);
    assert.equal(stuck.state, 'failed'); assert.match(stuck.reason, /open for over 3 hours/);
    // A person closes it without merging (the branch stays): no new roll pull request for this rc until the branch is deleted.
    fake.st.prs[0].state = 'closed';
    const refused = ensure(opts(), deps);
    assert.equal(refused.state, 'refused'); assert.equal(fake.st.prs.length, 1);
    git(s.runtime, 'push', '-q', 'origin', `:${fake.st.prs[0].headRefName}`);
    const again = ensure(opts(), deps);
    assert.equal(again.state, 'opened');
    // Killed after the merge, before it could report: the next run finds nothing open and nothing left to roll.
    fake.st.checks[again.pr] = 'pass'; fake.st.mergeFails = 1;
    assert.equal(ensure(opts(), deps).state, 'failed');
    fake.st.prs.find((p) => p.number === again.pr).state = 'merged';
    assert.equal(ensure(opts(), deps).state, 'clean');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: a roll pull request that conflicts with develop is replaced by a fresh one; a changed head is left for a person', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const a = ensure(opts(), deps);
    // develop changes a line the roll also changed.
    git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'develop', 'origin/develop');
    const f = path.join(s.merger, 'docs', 'BACKLOG.md');
    fs.writeFileSync(f, fs.readFileSync(f, 'utf8').replace(/^(.*BL-2\b.*)$/mu, '$1 (edited on develop)'));
    git(s.merger, 'commit', '-qam', 'edit BL-2'); git(s.merger, 'push', '-q', 'origin', 'HEAD:develop');
    fake.st.mergeable = 'CONFLICTING';
    // A failed check is not hidden by replacing the pull request.
    fake.st.checks[a.pr] = 'fail';
    assert.match(ensure(opts(), deps).reason, /required check failed/);
    assert.equal(fake.st.prs.length, 1);
    fake.st.checks[a.pr] = 'pending';
    // Replaced often enough: a person looks.
    for (let n = 1; n <= 3; n += 1) fake.st.prs.push({ number: n, headRefName: `${a.branch}-old${n}`, state: 'closed' });
    assert.notEqual(ensure(opts(), deps).state, 'opened');
    assert.notEqual(git(s.merger, 'ls-remote', '--heads', 'origin', a.branch), '');
    fake.st.prs.splice(1);
    const b = ensure(opts(), deps);
    assert.equal(b.state, 'opened', JSON.stringify(b)); assert.notEqual(b.branch, a.branch);
    assert.equal(git(s.merger, 'ls-remote', '--heads', 'origin', a.branch), '', 'the old branch is deleted');
    assert.deepEqual(fake.st.prs.map((p) => p.state), ['closed', 'open']);
    // A person pushed to the new one: it is kept.
    git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'hand', `origin/${b.branch}`);
    git(s.merger, 'commit', '-qm', 'by hand', '--allow-empty'); git(s.merger, 'push', '-q', 'origin', `HEAD:${b.branch}`);
    const c = ensure(opts(), deps);
    assert.equal(c.state, 'failed', JSON.stringify(c)); assert.match(c.reason, /a person looks/);
    assert.notEqual(git(s.merger, 'ls-remote', '--heads', 'origin', b.branch), '');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: only designated blockers left: blocked, nothing opened', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const seedBacklog = atDevelop(s, 'docs/BACKLOG.md').split('\n').filter((l) => !/BL-(2|3|4)\b|^ {2}continued/.test(l)).join('\n')
      + '\n- [ ] **BL-8** [Must, rc.6] Must ship; Blocker: true\n';
    fs.writeFileSync(path.join(s.merger, 'docs', 'BACKLOG.md'), seedBacklog);
    git(s.merger, 'commit', '-qam', 'blocker only'); git(s.merger, 'push', '-q', 'origin', 'HEAD:develop');
    const r = ensure(opts(), deps);
    assert.equal(r.state, 'blocked', JSON.stringify(r)); assert.deepEqual(r.blockers, ['BL-8']); assert.equal(fake.st.prs.length, 0);
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: release notes pull request (whatsnew/<version>) is merged only when its required checks pass', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const o = { repo: 'acme/app', base: 'develop', head: 'whatsnew/0.1.0-rc.6', waitMinutes: 30 };
    assert.equal(mergeGreen(o, deps).state, 'none');
    const notesFile = path.join(s.merger, 'web', 'public', 'releases', 'notes.json');
    const old = { schema: 1, releases: [{ version: '0.1.0-rc.5', headline: 'old' }] };
    fs.mkdirSync(path.dirname(notesFile), { recursive: true }); fs.writeFileSync(notesFile, JSON.stringify(old));
    fs.mkdirSync(path.join(s.merger, 'docs', 'whatsnew', 'fragments'), { recursive: true }); fs.writeFileSync(path.join(s.merger, 'docs', 'whatsnew', 'fragments', 'a.json'), '{}');
    git(s.merger, 'add', '-A'); git(s.merger, 'commit', '-qm', 'note file'); git(s.merger, 'push', '-q', 'origin', 'HEAD:develop');
    const notesCommit = (releases) => {
      git(s.merger, 'checkout', '-q', '-B', 'whatsnew/0.1.0-rc.6', 'origin/develop');
      fs.writeFileSync(notesFile, JSON.stringify({ schema: 1, releases })); fs.rmSync(path.join(s.merger, 'docs', 'whatsnew', 'fragments', 'a.json'));
      git(s.merger, 'add', '-A'); git(s.merger, 'commit', '-qm', "What's new: notes and pictures for 0.1.0-rc.6"); git(s.merger, 'push', '-q', '-f', 'origin', 'HEAD');
    };
    git(s.merger, 'fetch', '-q', 'origin');
    notesCommit([{ version: '0.1.0-rc.6', headline: 'new' }, ...old.releases]);
    fake.st.clock = () => new Date(clock.t);
    fake.gh(['pr', 'create', '--head', 'whatsnew/0.1.0-rc.6', '--title', 't']);
    const pr = fake.st.prs[0];
    const waited = mergeGreen(o, deps);
    assert.equal(waited.state, 'waiting'); assert.ok(clock.t - Date.parse('2026-12-20T10:00:00Z') >= 30 * 60_000, 'bounded wait used');
    fake.st.checks[pr.number] = 'pass';
    // A notes commit that also rewrites another release's entry is not what Prepare-WhatsNew.ps1 makes: never merged.
    notesCommit([{ version: '0.1.0-rc.6', headline: 'new' }, { version: '0.1.0-rc.5', headline: 'rewritten' }]);
    const rewritten = mergeGreen(o, deps);
    assert.equal(rewritten.state, 'failed'); assert.match(rewritten.reason, /notes\.json changes more than the entry of 0\.1\.0-rc\.6/);
    notesCommit([{ version: '0.1.0-rc.6', headline: 'new' }, ...old.releases]);
    pr.files = ['web/public/releases/notes.json', 'internal/app/x.go'];
    const stray = mergeGreen(o, deps);
    assert.equal(stray.state, 'failed', 'a file outside the notes paths is never merged automatically'); assert.match(stray.reason, /internal\/app\/x\.go/);
    delete pr.files;
    fake.st.baseMoves = 1; // develop moved between the check and the merge: tried again
    assert.equal(mergeGreen(o, deps).state, 'merged');
    assert.equal(JSON.parse(atDevelop(s, 'web/public/releases/notes.json')).releases[0].version, '0.1.0-rc.6');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: after the roll the slot freezes develop and the packet steps publish the frozen rc (stubbed publish), surviving a cut-off release', async () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  const state = fs.mkdtempSync(path.join(os.tmpdir(), 'rc-roll-state-'));
  try {
    const a = ensure(opts({ waitMinutes: 5 }), deps);
    assert.equal(a.state, 'opened');
    fake.st.checks[a.pr] = 'pass';
    assert.equal(ensure(opts(), deps).state, 'merged');
    git(s.runtime, 'fetch', '-q', 'origin');
    const G = git(s.runtime, 'rev-parse', 'origin/develop');
    const wt = path.join(s.root, 'frozen');
    git(s.runtime, 'worktree', 'add', '-q', '--detach', wt, G);
    // Freeze (the reconciliation is stubbed: it reads GitHub).
    const logs = [];
    const reconcile = async (argv) => { const out = argv[argv.indexOf('--out') + 1]; fs.mkdirSync(out, { recursive: true }); fs.writeFileSync(path.join(out, 'snapshot.json'), JSON.stringify({ from: 'v0.1.0-rc.5', frozen: { sha: G } })); return 0; };
    const fo = cadenceArgs(['freeze', '--sha', G, '--previous', 'v0.1.0-rc.5', '--work-tree', wt, '--repo', 'acme/app', '--state-dir', state, '--no-advance']);
    assert.equal(await freeze(fo, { reconcile, log: (l) => logs.push(l), advance: false }), 0, logs.join('\n'));
    const frozen = JSON.parse(logs.at(-1));
    assert.equal(frozen.version, '0.1.0-rc.6');
    // Packet steps with real git in the frozen tree; Promote-Develop.ps1 and Release.ps1 are stubs that do what they would on GitHub.
    let releaseRuns = 0; let rstate = null;
    const pwsh = (script, args) => {
      if (script.endsWith('Promote-Develop.ps1') && args.includes('-GatesOnly')) return { code: 0, out: '' }; // the gates change nothing
      if (script.endsWith('Promote-Develop.ps1')) { git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'master', 'origin/master'); git(s.merger, 'merge', '-q', '--no-ff', '-m', 'promote', args[1]); git(s.merger, 'push', '-q', 'origin', 'master'); return { code: 0, out: '' }; }
      if (script.endsWith('Release.ps1')) {
        releaseRuns += 1;
        const v = args[args.indexOf('-Version') + 1];
        if (releaseRuns === 1) { git(s.merger, 'tag', `v${v}`, 'origin/master'); git(s.merger, 'push', '-q', 'origin', `v${v}`); rstate = { version: v, status: 'publishing' }; return { code: 1, out: '' }; }
        fake.st.releases[`v${v}`] = { tagName: `v${v}`, isDraft: false, publishedAt: new Date(clock.t).toISOString(), url: 'https://github.test/r' };
        rstate = { version: v, status: 'done' }; return { code: 0, out: '' };
      }
      throw new Error(script);
    };
    const passes = {};
    const step = { ...cadenceDeps({ cwd: wt }), queueVerifyAhead: async () => 'off in this test', verifyAheadStep: () => null, gh: fake.gh, pwsh, readState: () => rstate, log: () => {}, readGatePass: (sha) => passes[sha] ?? null, writeGatePass: (r) => { passes[r.sha] = r; } };
    const o = (verb, extra = []) => cadenceArgs([verb, '--sha', G, ...extra, '--repo', 'acme/app']);
    assert.equal(stepSnapshot(cadenceArgs(['snapshot', '--sha', G]), step), 0);
    assert.equal(stepPromote(o('promote'), step), 7, 'no promotion without a gate pass for exactly this commit');
    assert.equal(await stepGates(o('gates'), step), 0);
    assert.equal(stepPromote(o('promote'), step), 0);
    // A merge into develop after the freeze must not reach this rc.
    fs.writeFileSync(path.join(s.merger, 'later.txt'), 'x'); git(s.merger, 'checkout', '-q', '-B', 'develop', 'origin/develop'); git(s.merger, 'add', '-A'); git(s.merger, 'commit', '-qm', 'later'); git(s.merger, 'push', '-q', 'origin', 'develop');
    assert.equal(stepRelease(o('release', ['--version', '0.1.0-rc.6']), step), 1, 'first attempt cut off');
    assert.equal(stepRelease(o('release', ['--version', '0.1.0-rc.6']), step), 0, 'second attempt resumes');
    assert.equal(stepRelease(o('release', ['--version', '0.1.0-rc.6']), step), 0, 'done: not run again');
    assert.equal(releaseRuns, 2);
    assert.equal(stepVerify(o('verify', ['--version', '0.1.0-rc.6', '--previous', 'v0.1.0-rc.5']), step), 0);
    assert.match(git(s.runtime, 'show', 'v0.1.0-rc.6:docs/BACKLOG.md'), /\*\*BL-3\*\* \[Should, P1, rc\.7\]/, 'the published rc carries the rolled scope');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); fs.rmSync(state, { recursive: true, force: true }); }
});

test('e2e: a roll pull request whose content is not what the roll writes is never merged', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const a = ensure(opts(), deps);
    assert.equal(a.state, 'opened');
    // Same parent, owned file, different content (someone pushed over the branch).
    git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'tamper', `origin/${a.branch}`);
    fs.appendFileSync(path.join(s.merger, 'docs', 'BACKLOG.md'), '- [x] **BL-99** [Must, rc.6] ticked by hand\n');
    git(s.merger, 'commit', '-q', '--amend', '-a', '--no-edit'); git(s.merger, 'push', '-q', '-f', 'origin', `HEAD:${a.branch}`);
    fake.st.checks[a.pr] = 'pass';
    const r = ensure(opts(), deps);
    assert.equal(r.state, 'failed', JSON.stringify(r)); assert.match(r.reason, /not what the roll of its parent writes/);
    assert.equal(fake.st.prs[0].state, 'open'); assert.equal(fake.st.mergeArgs, undefined, 'merge never called');
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

test('e2e: a push to the roll branch after its content was checked makes the merge refuse (pinned head commit)', () => {
  const s = scratch(); const clock = { t: Date.parse('2026-12-20T10:00:00Z') }; const fake = fakeGh(s); const deps = rollDeps(s, fake, clock);
  try {
    const a = ensure(opts(), deps);
    fake.st.checks[a.pr] = 'pass';
    fake.st.onChecks = () => {
      git(s.merger, 'fetch', '-q', 'origin'); git(s.merger, 'checkout', '-q', '-B', 'late', `origin/${a.branch}`);
      fs.writeFileSync(path.join(s.merger, 'app.go'), 'package main\n// slipped in\n'); git(s.merger, 'commit', '-qam', 'late'); git(s.merger, 'push', '-q', 'origin', `HEAD:${a.branch}`);
    };
    const r = ensure(opts(), deps);
    assert.equal(r.state, 'failed', JSON.stringify(r)); assert.match(r.reason, /Head branch was modified/);
    assert.ok(fake.st.mergeArgs.includes('--match-head-commit'));
    assert.equal(fake.st.prs[0].state, 'open');
    assert.doesNotMatch(atDevelop(s, 'app.go'), /slipped in/);
  } finally { fs.rmSync(s.root, { recursive: true, force: true }); }
});

// A merged item that is not ticked (live proof outstanding) blocked the requirements chain: S1 takes it only ticked, scoped or deferred.
test('plan: a merged but unticked rc.N item is carried forward with its own reason; a blocker or a recorded one stays', () => {
  const text = [
    '# Backlog', '', '## Planned now',
    '- [ ] **BL-1** [Could, rc.6] Merged, proof outstanding; Merged: #10',
    '- [ ] **BL-2** [Must, rc.6] Merged blocker; Blocker: true; Merged: #11',
    '- [ ] **BL-3** [Could, rc.6] Merged with an approval record; Merged: #12',
    '- [ ] **BL-4** [Could, rc.5] Merged for an earlier rc; Merged: #13',
    '',
  ].join('\n');
  const scope = { 'rc.6': { items: [{ id: 'BL-3', approvedRef: 'cmsg_ownerThree', markers: ['m3'] }], deferrals: [] } };
  const p = planRoll({ backlogText: text, scope, target: 6, date: DATE, baseText: text });
  assert.deepEqual(p.moves.map((m) => m.id), ['BL-1']);
  assert.deepEqual(p.blockers, []);
  assert.match(p.backlogText, /\*\*BL-1\*\* \[Could, rc\.7\].*merged but not ticked: proof outstanding/);
  assert.doesNotMatch(p.scope['rc.6'].deferrals[0].reason, /not merged/);
  assert.equal(p.self.ok, true, p.self.errors.join('\n'));
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'rc-roll-unproven-'));
  try {
    fs.writeFileSync(path.join(dir, 'B.md'), p.backlogText); fs.writeFileSync(path.join(dir, 's.json'), JSON.stringify(p.scope));
    const r = requirementsCheck({ rc: 6, scopePath: path.join(dir, 's.json'), backlogPath: path.join(dir, 'B.md'), screensPath: path.join(dir, 'none.json'), shippedPath: path.join(dir, 'none.json'), commits: new Map(), only: ['S0', 'S1', 'S4', 'S7'] });
    assert.deepEqual((r.problems ?? r).filter((x) => x.id === 'BL-1'), []);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
  assert.equal(planRoll({ backlogText: p.backlogText, scope: p.scope, target: 6, date: DATE }).changed, false, 'idempotent');
});
