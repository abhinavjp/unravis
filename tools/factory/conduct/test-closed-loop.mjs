#!/usr/bin/env node
// The Factory's follow-up of stuck work (closed-loop.mjs): what it closes, re-runs and says, how often, and what it leaves alone.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { after, test } from 'node:test';
import { conflictSteps, diagnose, followLines, freeSpace, localGreen, pass, readState, SECOND_NOTICE } from './closed-loop.mjs';
import { closePacket, refusalStreak } from '../watchdog/lib/packets.mjs';

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'closed-loop-'));
after(() => fs.rmSync(tmp, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }));
const NOW = Date.parse('2026-12-25T00:00:00Z'); const MIN = 60_000; const HOUR = 60 * MIN;
const iso = (ms) => new Date(ms).toISOString();
const A = 'a'.repeat(40); const B = 'b'.repeat(40);
let count = 0;
const factory = (latest = null) => { const dir = path.join(tmp, String(++count)); fs.mkdirSync(path.join(dir, 'packets'), { recursive: true }); if (latest) fs.writeFileSync(path.join(dir, 'alerts.json'), JSON.stringify({ latest })); return dir; };
const packet = (dir, id, { status = 'escalated', stop = false, merge = null, extra = {}, at = NOW - 20 * HOUR, stepOf = {} } = {}) => {
  const at_ = path.join(dir, 'packets', id); fs.mkdirSync(at_, { recursive: true });
  const step = (name) => ({ name, needs: 'machine', command: ['node', 'x.mjs'], maxAttempts: 1, timeoutMinutes: 5 });
  const names = merge ? ['green', 'merge'] : ['promote'];
  fs.writeFileSync(path.join(at_, 'packet.json'), JSON.stringify({ schema: 1, id, title: id, cwd: path.resolve(tmp), inputs: [], steps: names.map(step), ...(merge ? { mergeWhenGreen: { pr: merge.pr, head: merge.head, reviewedBy: 'r', review: 'ok' } } : {}), ...extra }));
  fs.writeFileSync(path.join(at_, 'progress.json'), JSON.stringify({ schema: 1, id, steps: Object.fromEntries(names.map((n, i) => [n, { status: i ? 'pending' : status, attempts: 1, runs: i ? 0 : 1, jobId: null, ...(stepOf[n] ?? {}) }])), history: [{ at: iso(at), step: names[0], text: 'gave up' }] }));
  if (stop) fs.writeFileSync(path.join(at_, 'stop'), '');
  return () => JSON.parse(fs.readFileSync(path.join(at_, 'progress.json'), 'utf8'));
};
const check = (conclusion, ago, run = '900') => ({ name: 'fast-build', status: conclusion ? 'COMPLETED' : 'IN_PROGRESS', conclusion: conclusion ?? '', completedAt: iso(NOW - ago), detailsUrl: `https://github.com/abhinavjp/unravis/actions/runs/${run}/job/1` });
const pull = (number, over = {}) => ({ number, title: `Change ${number}`, headRefName: `branch-${number}`, headRefOid: A, isDraft: false, author: { is_bot: false }, mergeable: 'MERGEABLE', statusCheckRollup: [check('FAILURE', HOUR)], ...over });
/** A GitHub that answers the few calls this file may make, and fails the test on any other. */
const github = ({ pulls = [], states = {}, jobs = [{ name: 'ci-tools', conclusion: 'failure', databaseId: 5, steps: [{ name: 'Tool tests', conclusion: 'failure' }] }], attempt = 1, status = 'completed', log = '', down = [] } = {}) => {
  const g = { pulls, attempt, status, jobs, down, calls: [], comments: [], at: [], now: NOW, reruns: [] };
  g.run = async (command, args) => {
    if (command === 'git') return { code: 128, out: '', err: 'not here' }; // What a conflict needs is then not known.
    assert.equal(command, 'gh'); g.calls.push(args.slice(0, 3).join(' '));
    const what = args.slice(0, 2).join(' '); const ok = (v) => ({ code: 0, out: typeof v === 'string' ? v : JSON.stringify(v), err: '' });
    if (g.down.includes(what)) return { code: 1, out: '', err: 'HTTP 503' };
    if (what === 'pr list') return ok(g.pulls);
    if (what === 'run list') return ok(g.develop ?? []);
    if (what === 'repo view') return ok({ visibility: g.visibility ?? 'PUBLIC' });
    if (args[0] === 'api' && /\/check-runs\/\d+\/annotations$/u.test(args[1])) return ok((g.notes?.[/check-runs\/(\d+)/u.exec(args[1])[1]] ?? []).map((message) => message && { message }));
    if (args.at(-1) === 'comments') return ok({ comments: [{ body: 'Looks good', createdAt: iso(NOW) }, ...[1, 2].map(() => ({ body: `<!-- factory-follow-up ${A} --> by a stranger`, createdAt: iso(NOW - HOUR), viewerDidAuthor: false })), ...g.comments.map((body, i) => ({ body, createdAt: iso(g.at[i][1]), viewerDidAuthor: true, pr: g.at[i][0] })).filter((c) => c.pr === args[2])] });
    if (what === 'pr view') return ok({ state: states[args[2]] ?? 'OPEN' });
    if (what === 'run view') return ok({ jobs: g.jobs, workflowName: 'Fast gate', attempt: g.attempt, status: g.status });
    if (what === 'run rerun') { g.reruns.push(args); return ok(''); }
    if (what === 'pr comment') { g.comments.push(args.at(-1)); g.at.push([args[2], g.now]); return ok(''); }
    if (args[0] === 'api' && /\/actions\/jobs\/\d+\/logs$/u.test(args[1])) return ok(log);
    return assert.fail(`unexpected call: gh ${args.join(' ')}`);
  };
  return g;
};
const go = (dir, g, now = NOW, over = {}) => (g.now = now, pass)({ root: tmp, dir, now, run: g.run, claims: [], space: () => [], passed: () => false, ...over });

test('a stopped merge job is closed when its pull request is merged, closed, or has a newer commit; GitHub unread closes none', async () => {
  const dir = factory();
  const merged = packet(dir, 'merge-pr-1-aaaaaaaaa', { merge: { pr: 1, head: A }, stop: true });
  const newer = packet(dir, 'merge-pr-2-aaaaaaaaa', { merge: { pr: 2, head: A } });
  const current = packet(dir, 'merge-pr-3-aaaaaaaaa', { merge: { pr: 3, head: A } });
  const waiting = packet(dir, 'merge-pr-4-aaaaaaaaa', { merge: { pr: 4, head: A }, status: 'pending' });
  const started = packet(dir, 'merge-pr-5-aaaaaaaaa', { merge: { pr: 5, head: A }, stepOf: { merge: { runs: 1 } } });
  const pulls = [pull(2, { headRefOid: B }), pull(3), pull(5, { headRefOid: B })].map((p) => ({ ...p, statusCheckRollup: [check(null, 0)] }));
  const g = github({ pulls, states: { 1: 'MERGED', 4: 'MERGED' }, down: ['pr list'] });
  assert.deepEqual((await go(dir, g)).closed, []);
  g.down = [];
  assert.deepEqual((await go(dir, g)).closed.map((c) => c.id), ['merge-pr-1-aaaaaaaaa', 'merge-pr-2-aaaaaaaaa']);
  assert.match(merged().superseded.reason, /pull request 1 is merged/u);
  assert.match(newer().superseded.reason, /newer commit/u);
  for (const p of [current, waiting, started]) assert.equal(p().completedAt, undefined);
  assert.deepEqual((await go(dir, g)).closed, [], 'once is enough');
});
test('a release job is closed only when a newer version is published', async () => {
  const dir = factory('v0.1.0-rc.98');
  const again = packet(dir, 'rc-0-1-0-rc-98-a26ea2b', { extra: { rcCadence: { tag: 'v0.1.0-rc.98' } }, stop: true });
  const g = github();
  await go(dir, g); const before = again().completedAt;
  fs.writeFileSync(path.join(dir, 'alerts.json'), JSON.stringify({ latest: 'v0.1.0-rc.102' }));
  await go(dir, g);
  assert.equal(before, undefined);
  assert.match(again().superseded.reason, /rc\.102 is published/u);
});
test('closing refuses a running step and dates the end to when the job really stopped, so the refusal count does not grow', async () => {
  const dir = factory(); const packets = path.join(dir, 'packets');
  packet(dir, 'busy', { status: 'running', stop: true });
  assert.equal(await closePacket(packets, 'busy', 'x', { now: NOW }), 'a step is running');
  const read = packet(dir, 'old-one', { at: NOW - 50 * HOUR });
  assert.equal(await closePacket(packets, 'old-one', 'x', { now: NOW }), 'closed');
  assert.equal(read().supersededAt, iso(NOW - 50 * HOUR));
  assert.equal(read().superseded.closedAt, iso(NOW));
  assert.equal(await closePacket(packets, 'old-one', 'x', { now: NOW }), 'it is finished');
  fs.writeFileSync(path.join(packets, 'old-one', 'progress.json'), '{');
  assert.match(await closePacket(packets, 'old-one', 'x', { now: NOW }), /cannot be read/u);
  const refused = (id, ago, fingerprint, closed) => {
    packet(dir, id, { extra: { supersede: { group: 'rc', maxConsecutive: 3 } } });
    fs.writeFileSync(path.join(packets, id, 'progress.json'), JSON.stringify({ steps: {}, supersededAt: iso(NOW - ago * HOUR), completedAt: iso(NOW - ago * HOUR), superseded: closed ? { closedAt: iso(NOW) } : { fingerprint } }));
  };
  refused('r1', 5, 'f'); refused('r2', 3, 'f'); const before = refusalStreak(packets, 'rc', 'f', 'new');
  refused('r3', 1, null, true);
  assert.deepEqual([before, refusalStreak(packets, 'rc', 'f', 'new')], [{ same: 2, any: 2 }, { same: 2, any: 2 }]);
});
test('red checks: one comment with the cause, a second and last after the deadline, then only the report', async () => {
  const dir = factory(); const g = github({ pulls: [pull(7)] });
  const claims = [{ branch: 'branch-7', pr: 7, thread: 'Charts @someone' }];
  await go(dir, g, NOW, { claims });
  assert.equal(g.comments.length, 1);
  assert.match(g.comments[0], /ci-tools|Tool tests|tool test/iu); assert.match(g.comments[0], /Owner: Charts someone/u);
  assert.doesNotMatch(g.comments[0].replace(/`[^`]*`/gu, ''), /@/u, 'nobody is mentioned');
  await go(dir, g, NOW + 10 * MIN, { claims }); await go(dir, g, NOW + SECOND_NOTICE - MIN, { claims });
  assert.equal(g.comments.length, 1);
  await go(dir, g, NOW + SECOND_NOTICE, { claims });
  assert.match(g.comments[1], /second and last/u);
  for (let h = 4; h < 60; h += 4) await go(dir, g, NOW + h * HOUR, { claims });
  assert.equal(g.comments.length, 2); assert.equal(g.reruns.length, 0, 'a real failure is not re-run');
  assert.match(followLines(dir, NOW + 56 * HOUR).map((l) => l[1]).join('\n'), /Pull request 7 .*raised twice, nobody has moved it.*Owner: Charts someone.*Cause:/u);
  g.pulls = [pull(7, { headRefOid: B, statusCheckRollup: [check(null, 0)] })];
  await go(dir, g, NOW + 57 * HOUR);
  assert.deepEqual(readState(dir).solved.map((s) => [s.pr, s.notices]), [[7, 2]]);
});
test('red too short, a draft, or checks still running: nothing is said', async () => {
  const dir = factory();
  const g = github({ pulls: [pull(1, { statusCheckRollup: [check('FAILURE', 10 * MIN)] }), pull(2, { isDraft: true }), pull(3, { statusCheckRollup: [check(null, HOUR)] }), pull(4, { statusCheckRollup: [] })] });
  await go(dir, g);
  assert.deepEqual([g.comments.length, g.reruns.length], [0, 0]);
});
test('a machine failure is re-run once, the record survives the re-run, and a second failure is told', async () => {
  const dir = factory(); const jobs = [{ name: 'web', conclusion: 'cancelled', databaseId: 5 }, { name: 'fast-build', conclusion: 'failure', databaseId: 6 }];
  const g = github({ pulls: [pull(7)], jobs });
  await go(dir, g);
  assert.deepEqual([g.reruns.length, g.comments.length], [1, 0]);
  g.status = 'in_progress'; await go(dir, g, NOW + MIN); // GitHub still shows the old check
  assert.equal(g.comments.length, 0);
  g.pulls = [pull(7, { statusCheckRollup: [] })]; await go(dir, g, NOW + 10 * MIN);
  assert.deepEqual(readState(dir).solved, []);
  Object.assign(g, { status: 'completed', attempt: 2, pulls: [pull(7)] }); await go(dir, g, NOW + HOUR);
  assert.deepEqual([g.reruns.length, g.comments.length], [1, 1]);
  assert.match(g.comments[0], /re-run was asked for once/u);
});
test('a re-run GitHub refuses, or that started without an answer, is asked for once and then told', async () => {
  const jobs = [{ name: 'web', conclusion: 'cancelled', databaseId: 5 }]; const asked = (g) => g.calls.filter((c) => c.startsWith('run rerun')).length;
  const refused = github({ pulls: [pull(7)], jobs, down: ['run rerun'] }); const dir = factory();
  await go(dir, refused); assert.deepEqual([asked(refused), refused.comments.length], [1, 0]);
  await go(dir, refused, NOW + 10 * MIN); assert.deepEqual([asked(refused), refused.comments.length], [1, 1]);
  const late = github({ pulls: [pull(7)], jobs, down: ['run rerun'] }); const other = factory();
  await go(other, late); late.status = 'in_progress';
  await go(other, late, NOW + 10 * MIN); assert.deepEqual([asked(late), late.comments.length], [1, 0], 'it is running: nothing to tell yet');
});
test('a conflict and an unregistered green pull request are raised after three hours; a registered one is not', async () => {
  const dir = factory(); packet(dir, 'merge-pr-3-aaaaaaaaa', { merge: { pr: 3, head: A }, status: 'pending' });
  const green = { statusCheckRollup: [check('SUCCESS', 4 * HOUR)] };
  const g = github({ pulls: [pull(1, { mergeable: 'CONFLICTING' }), pull(2, green), pull(3, green), pull(4, { ...green, author: { is_bot: true } })] });
  await go(dir, g);
  assert.equal(g.comments.length, 1); assert.match(g.comments[0], /nothing is going to merge it/u);
  await go(dir, g, NOW + 2 * HOUR); assert.equal(g.comments.length, 1);
  await go(dir, g, NOW + 3 * HOUR); assert.equal(g.comments.filter((c) => /conflicts with develop/u.test(c)).length, 1);
  assert.match(followLines(dir, NOW + 3 * HOUR).map((l) => l[1]).join('\n'), /Pull request 4 .*update robot/u);
});
test('a comment GitHub refuses is tried again, at most four times; at most three pull requests are handled in a pass', async () => {
  const dir = factory(); const g = github({ pulls: [pull(1)], down: ['pr comment'] });
  for (let i = 0; i < 9; i++) await go(dir, g, NOW + i * MIN);
  assert.equal(g.calls.filter((c) => c.startsWith('pr comment')).length, 4);
  const many = github({ pulls: [1, 2, 3, 4, 5].map((n) => pull(n, { mergeable: 'MERGEABLE', statusCheckRollup: [check('SUCCESS', 5 * HOUR)] })) });
  await go(factory(), many);
  assert.equal(many.comments.length, 3);
});
test('two comments for a commit whatever happens in between: an unknown conflict, a draft, a lost or broken record', async () => {
  const dir = factory(); const g = github({ pulls: [pull(1, { mergeable: 'CONFLICTING' })] });
  for (let h = 0; h < 48; h++) {
    g.pulls = [pull(1, { mergeable: h % 4 === 3 ? 'UNKNOWN' : h % 4 === 2 ? 'MERGEABLE' : 'CONFLICTING', isDraft: h % 5 === 4 })];
    if (h % 7 === 6) fs.writeFileSync(path.join(dir, 'followup.json'), '{');
    await go(dir, g, NOW + h * HOUR);
  }
  assert.equal(g.comments.length, 2);
  const silent = github({ pulls: [pull(2)], down: ['pr view'] }); await go(factory(), silent);
  assert.equal(silent.comments.length, 0, 'what was said before could not be read');
});
test('green after a re-run while its merge job gave up: raised, not forgotten', async () => {
  const dir = factory(); const g = github({ pulls: [pull(7)], jobs: [{ name: 'web', conclusion: 'cancelled', databaseId: 5 }] });
  packet(dir, 'merge-pr-7-aaaaaaaaa', { merge: { pr: 7, head: A } });
  await go(dir, g); assert.equal(g.reruns.length, 1);
  g.pulls = [pull(7, { statusCheckRollup: [check('SUCCESS', 0)] })];
  await go(dir, g, NOW + HOUR); await go(dir, g, NOW + 4 * HOUR);
  assert.equal(g.comments.length, 1); assert.match(g.comments[0], /nothing is going to merge it/u);
});
test('the owner is found from a worktree, where the Factory runs', async () => {
  const main = path.join(tmp, 'main'); const tree = path.join(tmp, 'tree'); fs.mkdirSync(main);
  const env = Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^GIT_/iu.test(k)));
  const git = (...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', ...a], { cwd: main, env, windowsHide: true, stdio: 'ignore' });
  git('init', '-q'); git('commit', '-q', '--allow-empty', '-m', 'x'); git('worktree', 'add', '-q', '--detach', tree);
  fs.mkdirSync(path.join(main, '.git/factory/claims'), { recursive: true });
  fs.writeFileSync(path.join(main, '.git/factory/claims/BL-1.json'), JSON.stringify({ branch: 'branch-7', thread: 'Charts' }));
  const g = github({ pulls: [pull(7)] });
  await pass({ root: tree, dir: factory(), now: NOW, run: g.run, space: () => [] });
  assert.match(g.comments[0], /Owner: Charts/u);
});
test('a comment that was sent is remembered even when the pass is stopped right after it', async () => {
  const dir = factory(); const g = github({ pulls: [pull(1), pull(2)] }); let sent = 0;
  const dying = async (c, a) => { if (sent) throw new Error('stopped'); const r = await g.run(c, a); if (a[1] === 'comment') { sent++; throw new Error('stopped'); } return r; };
  await assert.rejects(pass({ root: tmp, dir, now: NOW, run: dying, claims: [], space: () => [] }), /stopped/u);
  await go(dir, g, NOW + MIN);
  assert.equal(g.comments.length, 2);
});
test('GitHub unread changes no record, and a dry run writes and sends nothing', async () => {
  const dir = factory(); const g = github({ pulls: [pull(1)] });
  await go(dir, g, NOW, { act: false });
  assert.deepEqual([g.comments.length, fs.existsSync(path.join(dir, 'followup.json'))], [0, false]);
  await go(dir, g); g.down = ['pr list']; await go(dir, g, NOW + MIN);
  assert.ok(readState(dir).pulls['1']);
  assert.match(followLines(dir, NOW + MIN).map((l) => l[1]).join('\n'), /could not be read from GitHub/u);
});
test('the log of a failed job gives the cause; an unreadable run gives none', async () => {
  const g = github({ log: 'x' }); assert.equal((await diagnose('900', g.run)).machine, false);
  g.down = ['run view']; assert.equal(await diagnose('900', g.run), null);
});
test('disk: a low drive is in the report, an unreadable one is left out', async () => {
  const stat = (d) => { if (d.startsWith('D')) throw new Error('gone'); return { bavail: 5 * 2 ** 18, bsize: 4096 }; };
  assert.deepEqual(freeSpace(['C:\\', 'D:\\'], stat), [{ drive: 'C:', freeGb: 5 }]);
  const dir = factory(); assert.match(followLines(dir)[0][1], /has not run/u);
  await go(dir, github(), NOW, { space: () => [{ drive: 'C:', freeGb: 12 }] });
  assert.deepEqual(followLines(dir, NOW), [['verified', 'Drive C: is getting full: 12 GB free.']]);
  assert.equal(followLines(dir, NOW + 2 * HOUR)[0][0], 'stale');
});
/** A real origin with develop and one pull request, and a clone that looks at it. `change` writes the files of one side. */
function repository(before, develop, branch) {
  const at = path.join(tmp, `repo-${++count}`); const origin = path.join(at, 'origin'); const clone = path.join(at, 'clone'); fs.mkdirSync(origin, { recursive: true });
  const git = (cwd, ...args) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', '-c', 'core.autocrlf=false', ...args], { cwd, encoding: 'utf8', windowsHide: true }).trim();
  const commit = (files) => { for (const [f, text] of Object.entries(files)) { fs.mkdirSync(path.dirname(path.join(origin, f)), { recursive: true }); fs.writeFileSync(path.join(origin, f), text); } git(origin, 'add', '-A'); git(origin, 'commit', '-qm', 'x'); };
  git(origin, 'init', '-q', '-b', 'develop'); commit(before); git(origin, 'checkout', '-qb', 'topic'); commit(branch);
  const head = git(origin, 'rev-parse', 'HEAD'); git(origin, 'update-ref', 'refs/pull/7/head', head); git(origin, 'checkout', '-q', 'develop'); git(at, 'clone', '-q', origin, clone);
  commit(develop); // After the clone: the look has to fetch it.
  const run = async (command, args) => { try { return { code: 0, out: execFileSync(command, args, { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] }), err: '' }; } catch (error) { return { code: error.status ?? 1, out: String(error.stdout ?? ''), err: String(error.stderr ?? '') }; } };
  return { clone, run, git, pull: pull(7, { headRefOid: head, mergeable: 'CONFLICTING' }) };
}
const row = (id, text) => `- [ ] **${id}** [Must, rc.1] ${text}\n`;
test('a conflict is worked out for real: each file with its command, the row a person has to decide, and nothing in the checkout changes', async () => {
  const start = { 'docs/BACKLOG.md': `# B\n\n${row('BL-1', 'one')}`, 'a`@b.txt': 'a\n', 'internal/mcp/testdata/catalog.sha256': '1\n' };
  const side = (n, more = {}) => ({ 'docs/BACKLOG.md': `# B\n\n${row('BL-1', 'one')}${row(`BL-${n}`, `new ${n}`)}`, 'a`@b.txt': `${n}\n`, 'internal/mcp/testdata/catalog.sha256': `${n}\n`, ...more });
  const r = repository(start, side(2), side(3));
  const status = r.git(r.clone, 'status', '--porcelain'); const before = r.git(r.clone, 'rev-parse', 'HEAD');
  const g = github({ pulls: [r.pull] }); const gh = g.run; g.run = (command, args) => (command === 'git' ? r.run(command, args) : gh(command, args));
  const dir = factory();
  await go(dir, g, NOW, { root: r.clone }); assert.equal(g.comments.length, 0);
  await go(dir, g, NOW + 3 * HOUR, { root: r.clone });
  assert.equal(g.comments.length, 1); const body = g.comments[0];
  assert.match(body, /git merge origin\/develop/u); assert.match(body, /node tools\/ci\/merge-backlog\.mjs/u); assert.match(body, /go test \.\/internal\/mcp -run TestCatalogDigest -update/u);
  assert.match(body, /ab\.txt: solve by hand/u, 'a file name cannot end the code mark or mention anybody');
  assert.match(followLines(dir, NOW + 3 * HOUR).map((l) => l[1]).join('\n'), /Cause: it changed the same lines as develop in 3 files/u);
  assert.deepEqual([r.git(r.clone, 'status', '--porcelain'), r.git(r.clone, 'rev-parse', 'HEAD')], [status, before]);
  const twice = repository(start, { 'docs/BACKLOG.md': start['docs/BACKLOG.md'] + row('BL-2', 'theirs') }, { 'docs/BACKLOG.md': start['docs/BACKLOG.md'] + row('BL-2', 'mine') });
  assert.match((await conflictSteps(twice.pull, twice.clone, twice.run)).steps[0], /a person has to decide: BL-2 is a new item on both sides/u);
  const broken = async (command, args) => { if (args.includes('merge-tree')) throw new Error('no memory'); return r.run(command, args); };
  assert.equal(await conflictSteps(r.pull, r.clone, broken), null);
  const two = github({ pulls: [r.pull, { ...r.pull, number: 8 }] }); const said = two.run; two.run = (command, args) => (command === 'git' ? broken(command, args) : said(command, args));
  const other = factory(); await go(other, two, NOW, { root: r.clone }); await go(other, two, NOW + 3 * HOUR, { root: r.clone });
  assert.equal(two.comments.length, 2, 'one that cannot be worked out does not stop the next one'); assert.match(two.comments[0], /solve the conflict, and push/u);
  const clean = repository(start, { x: '1' }, { y: '1' });
  assert.equal(await conflictSteps(clean.pull, clean.clone, clean.run), null, 'GitHub was behind: no conflict any more');
});

// The jobs of run 51841807193 on b7d412f26, 25 Dec 2026: the lint hit its limit, and linux-gates, which only adds up, failed with it.
const LIMIT = 'The job has exceeded the maximum execution time of 6m0s';
const LOST = 'The hosted runner: GitHub Actions 12 lost communication with the server. Anything in your workflow that terminates the runner process can cause this.';
const failing = [{ name: 'Test', conclusion: 'failure' }];
const stopped = [{ name: 'linux-lint', conclusion: 'cancelled', databaseId: 5 }, { name: 'linux-gates', conclusion: 'failure', databaseId: 6, steps: failing }, { name: 'build', conclusion: 'failure', databaseId: 7, steps: failing }];
const develop = (over = {}) => [{ databaseId: 41, headSha: B, status: 'completed', conclusion: 'failure', attempt: 1, ...over }];
const full = (over = {}) => Object.assign(github({ jobs: stopped }), { develop: develop(), notes: { 5: ['The operation was canceled.', LIMIT] } }, over);
const redLine = (dir, now) => followLines(dir, now).map(([, text]) => text).find((text) => /develop (are red|could not be followed)/u.test(text)) ?? '';
test('develop: a run a time limit ended is re-run once, and a second red is reported, never re-run again', async () => {
  const dir = factory(); const g = full();
  assert.match((await go(dir, g)).done[0], /re-ran the develop checks of b{9}: linux-lint: The job has exceeded/u);
  assert.match(redLine(dir, NOW + MIN), /running again now\.$/u, 'the report written in the same pass');
  g.develop = develop({ status: 'in_progress', conclusion: '', attempt: 2 }); await go(dir, g, NOW + 10 * MIN);
  assert.match(redLine(dir, NOW + 11 * MIN), /running again now\.$/u); assert.doesNotMatch(redLine(dir, NOW + 11 * MIN), /not started/u);
  g.develop = develop({ attempt: 2 }); g.attempt = 2;
  for (const later of [20, 30, 40]) await go(dir, g, NOW + later * MIN);
  assert.equal(g.reruns.length, 1); assert.deepEqual(g.reruns[0], ['run', 'rerun', '41', '-R', 'abhinavjp/unravis', '--failed']);
  assert.match(redLine(dir, NOW + 41 * MIN), /red at b{9}.*already re-run/u);
  g.develop = develop({ attempt: 3, conclusion: 'success' }); await go(dir, g, NOW + HOUR);
  assert.equal(redLine(dir, NOW + HOUR), '');
});
test('develop: a lost machine is re-run too, although GitHub calls that job failed', async () => {
  const g = full({ notes: { 9: [LOST] } }); g.jobs = [{ name: 'web', conclusion: 'failure', databaseId: 9, steps: [{ name: 'Test', conclusion: null }] }, stopped[2]];
  assert.match((await go(factory(), g)).done[0], /web: The hosted runner/u); assert.equal(g.reruns.length, 1);
});
test('develop: a real failure, a run somebody cancelled, a private repository, or anything unread is not re-run', async () => {
  const cases = { 'a real failure next to it': [{ jobs: [...stopped, { name: 'web', conclusion: 'failure', databaseId: 8, steps: failing }] }, /needs a fix/u],
    'a failure without a known step': [{ jobs: [...stopped, { name: 'web', conclusion: 'failure', databaseId: 8 }] }, /needs a fix/u],
    'a failed step inside the job that hit its limit': [{ jobs: [{ ...stopped[0], steps: failing }, stopped[1]] }, /needs a fix/u],
    'a sum that failed alone': [{ jobs: [stopped[2]] }, /needs a fix/u], 'cancelled by a person': [{ notes: { 5: ['The operation was canceled.'] } }, /linux-lint: cancelled\. Somebody/u],
    'cancelled before a job ran': [{ jobs: [], develop: develop({ conclusion: 'cancelled' }) }, /stopped before any job ended\. Somebody/u], private: [{ visibility: 'PRIVATE' }, /Not re-run/u],
    'no reason read': [{ down: ['api repos/abhinavjp/unravis/check-runs/5/annotations'] }, /could not be followed up/u], 'visibility unread': [{ down: ['repo view'] }, /Not re-run/u], 'run unread': [{ down: ['run view'] }, /could not be followed up/u], 'list unread': [{ down: ['run list'] }, /could not be followed up/u],
    'a broken workflow file': [{ jobs: [] }, /the run failed before any job ended\. It needs a fix/u],
    'already a second attempt': [{ develop: develop({ attempt: 2 }) }, /already re-run/u], 'no run': [{ develop: [] }, /^$/u], 'an empty note': [{ notes: { 5: [null] } }, /Somebody/u] };
  for (const [name, [over, says]] of Object.entries(cases)) { const g = full(over); const dir = factory(); await go(dir, g); assert.equal(g.reruns.length, 0, name); assert.match(redLine(dir, NOW + MIN), says, name); }
  const dry = full(); await go(factory(), dry, NOW, { act: false }); assert.equal(dry.reruns.length, 0, 'dry run');
});
test('develop: a re-run GitHub does not start is asked for three times and never called done; a newer commit gets its own', async () => {
  const dir = factory(); const g = full({ down: ['run rerun'] }); const asked = () => g.calls.filter((c) => c.startsWith('run rerun')).length;
  for (const later of [0, 10, 20, 30, 40]) await go(dir, g, NOW + later * MIN);
  assert.equal(asked(), 3); assert.match(redLine(dir, NOW + 41 * MIN), /asked 3 of 3 times and has not started/u);
  g.develop = develop({ databaseId: 42, headSha: A, status: 'in_progress', conclusion: '' }); await go(dir, g, NOW + 50 * MIN); assert.equal(redLine(dir, NOW + 51 * MIN), '');
  g.develop = develop({ databaseId: 42, headSha: A }); await go(dir, g, NOW + HOUR); assert.equal(asked(), 4);
});
test('develop: an answer nobody expects does not stop the pull requests of the pass, and the report says so', async () => {
  const dir = factory(); const g = full({ pulls: [pull(7)] }); g.jobs = [{ name: 'ci-tools', conclusion: 'failure', databaseId: 5, steps: failing }];
  const run = async (command, args) => { if (args.includes('ci.yml')) throw new Error('odd'); return g.run(command, args); };
  const r = await go(dir, g, NOW, { run });
  assert.equal(r.stuck, 1); assert.match(followLines(dir, NOW).map((l) => l.join(' ')).join('\n'), /Pull request 7[^]*unknown The full checks on develop could not be followed up/u);
});
test('a pull request whose only real stop was a time limit counts as a machine failure, although the sums are red', async () => {
  const g = github({ pulls: [pull(7)], jobs: stopped }); await go(factory(), g);
  assert.deepEqual([g.reruns.length, g.comments.length], [1, 0]);
});
// BL-1571: checks that failed only because develop was broken, and the merge job that gave up on them.
const HEALTH = 'Develop is healthy, or this repairs it';
const blocked = (over = {}) => github({ pulls: [pull(9)], jobs: [{ name: 'ci-tools', conclusion: 'failure', databaseId: 5, steps: [{ name: HEALTH, conclusion: 'failure' }] }, { name: 'fast-build', conclusion: 'failure', databaseId: 6, steps: [{ name: 'Everything the fast gate runs passed', conclusion: 'failure' }] }], ...over });
const ran = (...conclusions) => conclusions.map((conclusion, i) => ({ databaseId: 90 - i, headSha: B, status: conclusion ? 'completed' : 'in_progress', conclusion, attempt: 2 }));
test('a pull request stopped only by a red develop waits without a comment, and is re-run when develop is green', async () => {
  const dir = factory(); const g = blocked();
  g.develop = ran('', 'failure', 'success');
  for (const later of [0, 1, 4, 8]) await go(dir, g, NOW + later * HOUR);
  assert.equal(g.reruns.length, 0); assert.equal(g.comments.length, 0);
  assert.match(followLines(dir, NOW + 8 * HOUR).map(([, text]) => text).join('\n'), /Pull request 9 .*waits until develop is green, then it is re-run/u);
  g.develop = ran('', 'cancelled', 'success', 'failure'); g.down = ['run list'];
  await go(dir, g, NOW + 9 * HOUR); assert.equal(g.reruns.length, 0, 'develop unread is not green');
  g.down = [];
  assert.match((await go(dir, g, NOW + 10 * HOUR)).done[0], /re-ran the checks of 9: develop is green again/u);
  assert.deepEqual(g.reruns, [['run', 'rerun', '900', '-R', 'abhinavjp/unravis', '--failed']]);
  g.attempt = 2;
  for (let i = 1; i <= 8; i++) await go(dir, g, NOW + (10 + i) * HOUR);
  assert.equal(g.reruns.length, 3, 'bounded'); assert.ok(g.comments.length >= 1, 'then its owner is told');
});
test('a pull request with a failure of its own is not re-run when develop is green', async () => {
  const own = { name: 'web', conclusion: 'failure', databaseId: 7, steps: [{ name: 'Test', conclusion: 'failure' }] };
  for (const more of [[own], [{ name: 'ci-tools', conclusion: 'failure', databaseId: 8, steps: [{ name: HEALTH, conclusion: 'failure' }, { name: 'Tool tests', conclusion: 'failure' }] }]]) {
    const g = blocked(); g.jobs = [...g.jobs, ...more]; g.develop = ran('success');
    await go(factory(), g);
    assert.equal(g.reruns.length, 0); assert.equal(g.comments.length, 1);
  }
});
test('the step that says develop is red has this name in the fast gate', () => {
  assert.match(fs.readFileSync(new URL('../../../.github/workflows/fast-gate.yml', import.meta.url), 'utf8'), new RegExp(`- name: ${HEALTH}\\r?\\n`, 'u'));
});
test('a merge job that gave up on red checks looks again once the same commit is green', async () => {
  const RED = 'step green failed 2 time(s); last: the check for green exited 1: fast-build ended failure on aaaaaaaaa';
  const green = (n, over = {}) => pull(n, { statusCheckRollup: [check('SUCCESS', MIN)], ...over });
  const job = (dir, n, over = {}) => packet(dir, `merge-pr-${n}-aaaaaaaaa`, { merge: { pr: n, head: A }, stepOf: { green: { reason: RED } }, ...over });
  const dir = factory();
  const again = job(dir, 1); const stopped = job(dir, 2, { stop: true });
  const other = job(dir, 3, { stepOf: { green: { reason: 'pull request 3 was closed' } } });
  const merging = job(dir, 4, { status: 'done', stepOf: { merge: { status: 'escalated', reason: RED } } });
  const red = job(dir, 5); const wrong = job(dir, 6, { merge: { pr: 6, head: `${A.slice(0, 39)}b` } });
  const g = github({ pulls: [1, 2, 3, 4, 6].map((n) => green(n)).concat(pull(5, { statusCheckRollup: [check('FAILURE', MIN)] })) });
  const { done } = await go(dir, g);
  assert.deepEqual(done, ['the merge job of 1 looks again: its checks are green now']);
  assert.equal(again().steps.green.status, 'pending'); assert.equal(again().steps.green.attempts, 0);
  for (const p of [stopped, other, red, wrong]) assert.equal(p().steps.green.status, 'escalated');
  assert.equal(merging().steps.merge.status, 'escalated');
  assert.equal(g.comments.length, 0);
});
test('a dry run re-arms nothing', async () => {
  const dir = factory(); const p = packet(dir, 'merge-pr-1-aaaaaaaaa', { merge: { pr: 1, head: A }, stepOf: { green: { reason: 'fast-build ended failure on aaaaaaaaa' } } });
  await go(dir, github({ pulls: [pull(1, { statusCheckRollup: [check('SUCCESS', MIN)] })] }), NOW, { act: false });
  assert.equal(p().steps.green.status, 'escalated');
});
test('a job GitHub ended, or an advisory job, beside a red develop does not make it a failure of the change', async () => {
  const beside = [{ name: 'go-tests-windows (2)', conclusion: 'cancelled', databaseId: 7, steps: [{ name: 'Test', conclusion: 'cancelled' }] }, { name: 'lint', conclusion: 'failure', databaseId: 8, steps: [{ name: 'Lint', conclusion: 'failure' }] }];
  const dir = factory(); const g = blocked(); g.jobs = [...g.jobs, ...beside]; g.develop = ran('failure', 'success');
  await go(dir, g); assert.equal(g.reruns.length + g.comments.length, 0);
  g.develop = ran('success'); await go(dir, g, NOW + HOUR); assert.equal(g.reruns.length, 1);
  const text = fs.readFileSync(new URL('../../../.github/workflows/fast-gate.yml', import.meta.url), 'utf8');
  const needs = /\n {2}fast-build:[\s\S]*?needs: ?(\[[^\]]*\])/u.exec(text)[1];
  assert.match(needs, /ci-tools/u); assert.doesNotMatch(needs, /\blint\b|go-cover/u);
});
test('a new attempt of the same run is read again: a failure of its own is told and not re-run', async () => {
  const dir = factory(); const g = blocked(); g.develop = ran('failure');
  await go(dir, g); assert.equal(g.comments.length, 0);
  g.attempt = 2; g.jobs = [{ name: 'web', conclusion: 'failure', databaseId: 7, steps: [{ name: 'Test', conclusion: 'failure' }] }];
  g.pulls = [pull(9, { statusCheckRollup: [{ ...pull(9).statusCheckRollup[0], completedAt: new Date(NOW + HOUR).toISOString() }] })];
  await go(dir, g, NOW + 2 * HOUR); assert.equal(g.comments.length, 1);
  g.develop = ran('success'); await go(dir, g, NOW + 3 * HOUR); assert.equal(g.reruns.length, 0);
});
test('no pull request is re-run where runs could cost money, or when that cannot be read', async () => {
  const ended = { jobs: [{ name: 'web', conclusion: 'cancelled', databaseId: 7, steps: [] }] };
  for (const over of [{}, ended]) {
    const g = blocked(over); g.develop = ran('success'); g.visibility = 'PRIVATE';
    await go(factory(), g); assert.equal(g.reruns.length, 0);
    const dir = factory(); g.visibility = 'PUBLIC'; g.down = ['repo view'];
    const told = g.comments.length;
    await go(dir, g); assert.equal(g.reruns.length, 0); assert.equal(g.comments.length, told, 'unread says nothing');
    g.down = []; await go(dir, g, NOW + HOUR); assert.equal(g.reruns.length, 1);
  }
});
test('a red GitHub check that passed on Home Stretch is re-run once, even when that run ends after the first notice', async () => {
  const dir = factory(); const g = github({ pulls: [pull(7, { body: 'x https://claude.ai/code/project/chan_Ab1?thread=cmsg_Cd2 y' })] });
  await go(dir, g);
  assert.equal(g.reruns.length, 0); assert.equal(g.comments.length, 1);
  assert.match(g.comments[0], /opened from https:\/\/claude\.ai\/code\/project\/chan_Ab1\?thread=cmsg_Cd2/u);
  const green = { passed: (sha) => sha === A };
  await go(dir, g, NOW + 10 * MIN, green);
  assert.equal(g.reruns.length, 1);
  await go(dir, g, NOW + 20 * MIN, green);
  assert.equal(g.reruns.length, 1, 'once per commit');
  g.pulls = []; await go(dir, g, NOW + 30 * MIN, green);
  assert.ok(followLines(dir, NOW + 30 * MIN).some(([, text]) => /Home Stretch passed the same commit.*pull request 7/u.test(text)));
});
test('only a passed Home Stretch run of the same pull request commit counts', () => {
  const index = path.join(tmp, 'index.jsonl');
  const row = (o) => JSON.stringify({ repo: 'abhinavjp/unravis', event: 'pull_request', workflow: 'fast-gate.yml', head_sha: A, conclusion: 'success', ...o });
  const is = (...rows) => { fs.writeFileSync(index, `${rows.join('\n')}\n`); return localGreen(A, index); };
  assert.equal(is(row()), true);
  assert.equal(is(row(), row({ conclusion: 'failure' })), false);
  assert.equal(is(row(), row({ conclusion: 'cancelled' })), true);
  assert.equal(is(row({ event: 'push' }), row({ head_sha: B }), 'not json'), false);
  assert.equal(localGreen(A, path.join(tmp, 'none')), false);
});
