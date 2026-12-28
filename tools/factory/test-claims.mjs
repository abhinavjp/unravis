import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { autoStart } from './auto-start.mjs';
import { claim, claimedByOthers, claimsDir, readClaims, releaseAbandoned, releaseClaims, withClaims } from './lib/claims.mjs';

const FACTORY = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const env = { ...process.env, GIT_CONFIG_GLOBAL: '', GIT_CONFIG_NOSYSTEM: '1' };
for (const key of Object.keys(env)) if (/^(GIT_DIR|GIT_WORK_TREE|GIT_INDEX_FILE|FACTORY_ROOT)$/u.test(key)) delete env[key];

function git(cwd, ...args) {
  const r = spawnSync('git', args, { cwd, encoding: 'utf8', env, windowsHide: true });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout.trim();
}
function commit(cwd, name, message = name) {
  fs.mkdirSync(path.dirname(path.join(cwd, name)), { recursive: true });
  fs.writeFileSync(path.join(cwd, name), `${message}\n`);
  git(cwd, 'add', '-A');
  git(cwd, 'commit', '-m', message);
}
const CLAIMS = new URL('./lib/claims.mjs', import.meta.url).href;
const factory = (cwd, ...args) => factoryWith({}, cwd, ...args);
const factoryWith = (extra, cwd, ...args) => {
  const r = spawnSync(process.execPath, [FACTORY, ...args], { cwd, encoding: 'utf8', env: { ...env, ...extra }, windowsHide: true });
  return { status: r.status, out: r.stdout + r.stderr };
};

const tempDir = () => fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'claims-')));
const remove = (dir) => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
// Made once and copied for every test: git calls are the slow part here.
const template = tempDir();
test.after(() => remove(template));
git(template, 'init', '-b', 'develop');
fs.appendFileSync(path.join(template, '.git', 'config'), '[user]\n\tname = t\n\temail = t@example.com\n[commit]\n\tgpgsign = false\n');
fs.mkdirSync(path.join(template, '.forge'));
fs.writeFileSync(path.join(template, '.forge', 'keep'), '');
commit(template, 'docs/BACKLOG.md', '## Planned now\n- [ ] **BL-1** one\n- [ ] **BL-2** two\n- [ ] **BL-3** three');
git(template, 'update-ref', 'refs/remotes/origin/develop', 'develop');

// One repository with two worktrees, a and b, like two threads on this PC.
function repo(t) {
  const base = tempDir();
  t.after(() => { t.mock.restoreAll(); remove(base); });
  const main = path.join(base, 'main');
  fs.cpSync(template, main, { recursive: true });
  const tree = (name, branch) => { const dir = path.join(base, name); git(main, 'worktree', 'add', '-b', branch, dir, 'develop'); return dir; };
  return { base, main, a: tree('a', 'feat/a'), b: tree('b', 'feat/b') };
}
function merge(main, branch, pr) {
  git(main, 'merge', '--no-ff', '-m', `Merge pull request #${pr} from owner/${branch}`, branch);
  git(main, 'update-ref', 'refs/remotes/origin/develop', 'develop');
}

// Ticks ids in the backlog on develop, as their last pull request does.
function tick(main, ...ids) {
  let text = fs.readFileSync(path.join(main, 'docs', 'BACKLOG.md'), 'utf8').trimEnd();
  for (const id of ids) text = text.replace(`- [ ] **${id}**`, `- [x] **${id}**`);
  commit(main, 'docs/BACKLOG.md', text);
  git(main, 'update-ref', 'refs/remotes/origin/develop', 'develop');
}
const states = (root) => readClaims(root).map((c) => `${c.id} ${c.branch} ${c.state}`);
function warnings(t) {
  const lines = [];
  for (const name of ['warn', 'error']) t.mock.method(console, name, (line) => lines.push(line));
  return lines;
}
const busy = () => Object.assign(new Error('EBUSY: resource busy'), { code: 'EBUSY' });

test('a start in one worktree is refused in another at once, and the queue stops offering the item', (t) => {
  const { a, b } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1', '--thread', 'T1').status, 0);
  const second = factory(b, 'start', 'uno', '--title', 'Uno', '--bl', 'BL-1,BL-2');
  assert.equal(second.status, 1);
  assert.match(second.out, /BL-1 is already being built: feat\/a, thread T1/u);
  assert.ok(!fs.existsSync(path.join(b, '.forge', 'uno')), 'nothing was started');
  assert.deepEqual(readClaims(b).map((c) => c.id), ['BL-1'], 'BL-2 was not taken either');
  const ready = JSON.parse(factory(b, 'queue', '--json').out).ready.map((r) => r.id);
  assert.deepEqual(ready, ['BL-2', 'BL-3']);
});

test('link claims too, and a failed start gives its claim back', (t) => {
  const { a, b } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One').status, 0);
  assert.equal(factory(a, 'link', 'one', '--bl', 'BL-2', '--pr', '7').status, 0);
  assert.equal(readClaims(b)[0].pr, 7);
  assert.equal(factory(b, 'start', 'two', '--title', 'Two').status, 0);
  assert.equal(factory(b, 'link', 'two', '--bl', 'BL-2').status, 1);
  assert.equal(factory(a, 'start', 'one', '--title', 'Again', '--bl', 'BL-3').status, 1, 'item name exists');
  assert.deepEqual(readClaims(a).map((c) => c.id), ['BL-2']);
});

test('the branch owns a claim: another branch in the same folder, or with the same thread, does not get it', (t) => {
  const { main, base, a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a', thread: 'T1' });
  assert.throws(() => claim(b, ['BL-1'], { branch: 'feat/b', thread: 'T1' }), /already being built: feat\/a/u);
  git(a, 'checkout', '-b', 'feat/a2');
  assert.throws(() => claim(a, ['BL-1'], { branch: 'feat/a2' }), /already being built: feat\/a/u);
  git(a, 'checkout', 'feat/a');
  claim(a, ['BL-2'], { branch: 'feat/a' });
  git(main, 'worktree', 'remove', '--force', a);
  git(main, 'worktree', 'add', '-b', 'feat/new', path.join(base, 'a'), 'develop');
  assert.throws(() => claim(a, ['BL-2'], { branch: 'feat/new' }), /already being built: feat\/a/u);
  assert.deepEqual(states(b), ['BL-1 feat/a active', 'BL-2 feat/a active']);
});

test('without a branch the folder owns the claim, and the branch made in it later takes it over', (t) => {
  const { a, b } = repo(t);
  git(a, 'checkout', '--detach');
  git(b, 'checkout', '--detach');
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1').status, 0);
  const second = factory(b, 'start', 'uno', '--title', 'Uno', '--bl', 'BL-1');
  assert.equal(second.status, 1, second.out);
  assert.match(second.out, /already being built: detached HEAD in /u);
  assert.match(factory(b, 'claim', 'list').out, /BL-1 \| active \| detached HEAD in /u);
  git(a, 'checkout', '-b', 'feat/later');
  claim(a, ['BL-1'], { branch: 'feat/later' });
  assert.deepEqual(states(b), ['BL-1 feat/later active']);
});

test('claiming again on the same branch changes only the token and the renewal time, so undoing the first command keeps the claim', (t) => {
  const { a } = repo(t);
  const first = claim(a, ['BL-1'], { branch: 'feat/a', item: 'one', thread: 'T1', pr: 7 });
  const read = () => JSON.parse(fs.readFileSync(path.join(claimsDir(a), 'BL-1.json'), 'utf8'));
  const { token, renewedAt, ...before } = read();
  assert.deepEqual(claim(a, ['BL-1'], { branch: 'feat/a' }).claimed, ['BL-1']);
  const { token: later, renewedAt: renewed, ...after } = read();
  assert.deepEqual(after, before);
  assert.notEqual(later, token);
  assert.equal(renewedAt, null);
  assert.ok(Date.parse(renewed));
  first.undo();
  assert.deepEqual(states(a), ['BL-1 feat/a active'], 'the second command relies on it');
});

test('of several starts at the same moment exactly one wins', async (t) => {
  const { main, base } = repo(t);
  const trees = [1, 2, 3, 4, 5].map((n) => { const dir = path.join(base, `r${n}`); git(main, 'worktree', 'add', '-b', `race/${n}`, dir, 'develop'); return dir; });
  for (const id of ['BL-1', 'BL-2', 'BL-3']) {
  const codes = await Promise.all(trees.map((cwd, n) => new Promise((resolve) => {
    spawn(process.execPath, [FACTORY, 'start', `${id}-${n}`.toLowerCase(), '--title', 'x', '--bl', id], { cwd, env, windowsHide: true, stdio: ['ignore', 'ignore', 'inherit'] }).on('exit', resolve);
  })));
  assert.deepEqual(codes.sort(), [0, 1, 1, 1, 1]);
  }
});

test('a claim ends when its item is ticked on develop, not when a pull request merges', (t) => {
  const { main, a, b } = repo(t);
  claim(a, ['BL-1', 'BL-2'], { branch: 'feat/a', pr: 9 });
  commit(a, 'x.txt', 'BL-1: first slice');
  merge(main, 'feat/a', 9);
  assert.deepEqual(states(b), ['BL-1 feat/a active', 'BL-2 feat/a active'], 'a merged slice leaves the item held');
  assert.deepEqual(JSON.parse(factory(b, 'queue', '--json').out).ready.map((r) => r.id), ['BL-3']);
  tick(main, 'BL-1');
  assert.deepEqual(states(b), ['BL-1 feat/a done', 'BL-2 feat/a active'], 'only the delivered item ends');
  claim(b, ['BL-1'], { branch: 'feat/b' });
  assert.throws(() => claim(b, ['BL-2'], { branch: 'feat/b' }), /already being built: feat\/a/u);
});

test('a merge that only names the item does not end the claim', (t) => {
  const { main, a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  commit(a, 'docs/note.md', 'Backlog: file BL-1 and plan it');
  merge(main, 'feat/a', 9);
  assert.deepEqual(states(b), ['BL-1 feat/a active']);
});

test('a claim made on an item that was already ticked holds until it is released', (t) => {
  const { main, a, b } = repo(t);
  tick(main, 'BL-1');
  claim(a, ['BL-1'], { branch: 'feat/a' });
  assert.deepEqual(states(b), ['BL-1 feat/a active']);
  assert.throws(() => claim(b, ['BL-1'], { branch: 'feat/b' }), /already being built/u);
});

test('a claim made while develop could not be read is not ended by an older tick', (t) => {
  const { main, a, b } = repo(t);
  tick(main, 'BL-1');
  git(main, 'update-ref', '-d', 'refs/remotes/origin/develop');
  claim(a, ['BL-1'], { branch: 'feat/a' });
  git(main, 'update-ref', 'refs/remotes/origin/develop', 'develop');
  assert.deepEqual(states(b), ['BL-1 feat/a active']);
});

test('a new item on a reused branch does not take over the merged pull request number, and holds', (t) => {
  const { main, a, b } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1', '--pr', '9').status, 0);
  commit(a, 'x.txt', 'BL-1: x');
  merge(main, 'feat/a', 9);
  assert.equal(factory(a, 'link', 'one', '--bl', 'BL-2').status, 0);
  const second = readClaims(b).find((c) => c.id === 'BL-2');
  assert.deepEqual([second.pr, second.state], [null, 'active']);
  assert.equal(factory(a, 'link', 'one', '--pr', '10').status, 0);
  assert.deepEqual(readClaims(b).map((c) => c.pr), [10, 10], 'a later number reaches every claim of the item');
});

test('a claim whose branch is gone still holds and says so', (t) => {
  const { main, a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  git(main, 'worktree', 'remove', '--force', a);
  git(main, 'branch', '-D', 'feat/a');
  assert.equal(readClaims(b)[0].branchGone, true);
  assert.throws(() => claim(b, ['BL-1'], { branch: 'feat/b' }), /factory claim release --bl BL-1/u);
  assert.match(factory(b, 'claim', 'list').out, /BL-1 \| active \| feat\/a \(branch not found here\)/u);
});

test('link --branch moves the claims of the item, and says which one it could not move', (t) => {
  const { a, b } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1,BL-2').status, 0);
  assert.equal(factory(a, 'link', 'one', '--branch', 'feat/new', '--pr', '12').status, 0);
  assert.deepEqual(readClaims(b).map((c) => [c.branch, c.pr, c.item]), [['feat/new', 12, 'one'], ['feat/new', 12, 'one']]);
  releaseClaims(b, ['BL-2'], 'given up');
  claim(b, ['BL-2'], { branch: 'feat/b' });
  const moved = factory(a, 'link', 'one', '--branch', 'feat/newer');
  assert.equal(moved.status, 0, moved.out);
  assert.match(moved.out, /BL-2 is not claimed for feat\/newer: feat\/b/u);
  assert.deepEqual(states(b), ['BL-1 feat/newer active', 'BL-2 feat/b active']);
});

// After a merge every branch carries the item's committed state, which names the first branch.
function mergedItem(t) {
  const r = repo(t);
  assert.equal(factory(r.a, 'start', 'one', '--title', 'One', '--bl', 'BL-1', '--branch', 'feat/a').status, 0);
  git(r.a, 'add', '-A');
  git(r.a, 'commit', '-m', 'one');
  merge(r.main, 'feat/a', 5);
  git(r.b, 'merge', '--ff-only', 'develop');
  return r;
}

test('link --bl from another branch is refused: neither the held id nor a new one passes for the first branch', (t) => {
  const { a, b } = mergedItem(t);
  for (const id of ['BL-1', 'BL-2']) {
    const r = factory(b, 'link', 'one', '--bl', id);
    assert.equal(r.status, 1, r.out);
    assert.match(r.out, /one belongs to feat\/a, but this folder is on feat\/b/u);
  }
  assert.deepEqual(states(b), ['BL-1 feat/a active']);
  assert.equal(git(b, 'status', '--porcelain'), '', 'the item was not changed');
  assert.equal(factory(a, 'link', 'one', '--bl', 'BL-2').status, 0, 'its own branch still can');
  assert.equal(factory(b, 'link', 'one', '--bl', 'BL-3', '--branch', 'feat/a').status, 0, 'and so can a coordinator that names the branch');
});

test('link --branch does not take claims from a branch that is checked out in another worktree', (t) => {
  const { main, a, b } = mergedItem(t);
  const taken = factory(b, 'link', 'one', '--branch', 'feat/b');
  assert.equal(taken.status, 1, taken.out);
  assert.match(taken.out, /BL-1 is being built on feat\/a, which is checked out in /u);
  assert.deepEqual(states(b), ['BL-1 feat/a active']);
  assert.equal(git(b, 'status', '--porcelain'), '', 'the item was not changed');
  git(main, 'worktree', 'remove', '--force', a);
  const moved = factory(b, 'link', 'one', '--branch', 'feat/b');
  assert.equal(moved.status, 0, moved.out);
  assert.match(moved.out, /BL-1 moved from feat\/a to feat\/b/u);
  assert.deepEqual(states(b), ['BL-1 feat/b active']);
});

test('link --branch says which linked id stays unclaimed, and how to claim it', (t) => {
  const { main, a, b } = mergedItem(t);
  assert.match(factory(b, 'link', 'one', '--branch', 'feat/b').out, /then: factory link one --bl BL-1 --branch feat\/b/u);
  assert.equal(factory(b, 'claim', 'release', '--bl', 'BL-1', '--reason', 'given up').status, 0);
  const linked = factory(b, 'link', 'one', '--branch', 'feat/b');
  assert.equal(linked.status, 0, linked.out);
  assert.match(linked.out, /BL-1 is not claimed\. To claim: factory link one --bl BL-1 --branch feat\/b/u);
  assert.deepEqual(states(b), []);
  const again = factory(b, 'link', 'one', '--bl', 'BL-1', '--branch', 'feat/b');
  assert.equal(again.status, 0, again.out);
  assert.doesNotMatch(again.out, /not claimed/u);
  assert.deepEqual(states(a), ['BL-1 feat/b active']);
  tick(main, 'BL-1');
  assert.doesNotMatch(factory(b, 'link', 'one', '--branch', 'feat/b').out, /not claimed/u, 'a finished item needs no claim');
});

test('link reaches the claims auto-start added to the item, and does not claim a released id again', (t) => {
  const { a, b } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1,BL-3', '--branch', 'feat/a').status, 0);
  releaseClaims(b, ['BL-3'], 'given up');
  commit(a, 'internal/x.go', 'BL-2: found on the way');
  assert.equal(autoStart({ root: a, base: 'develop' }).kind, 'skipped');
  assert.equal(factory(a, 'link', 'one', '--branch', 'feat/new', '--pr', '12').status, 0);
  assert.deepEqual(readClaims(b).map((c) => [c.id, c.branch, c.pr]), [['BL-1', 'feat/new', 12], ['BL-2', 'feat/new', 12]]);
});

test('an item started on develop is claimed once a branch is linked', (t) => {
  const { main, b } = repo(t);
  assert.match(factory(main, 'start', 'one', '--title', 'One', '--bl', 'BL-1').out, /not claimed for other worktrees/u);
  assert.equal(factory(main, 'link', 'one', '--branch', 'feat/x').status, 0);
  assert.deepEqual(states(b), ['BL-1 feat/x active']);
});

test('a quiet claim is flagged stale and still holds until it is released with a reason', (t) => {
  const { a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  assert.equal(readClaims(a, { now: Date.now() + 4 * 86_400_000 })[0].state, 'stale');
  assert.throws(() => releaseClaims(b, ['BL-1'], ' '), /--reason/u);
  assert.throws(() => releaseClaims(b, ['BL-2'], 'x'), /not claimed/u);
  releaseClaims(b, ['BL-1'], 'given up');
  claim(b, ['BL-1'], { branch: 'feat/b' });
  const ended = path.join(claimsDir(a), 'ended');
  assert.equal(JSON.parse(fs.readFileSync(path.join(ended, fs.readdirSync(ended)[0]), 'utf8')).reason, 'given up');
});

test('an unreadable claim holds for everybody, and all ids are claimed or none', (t) => {
  const { a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  fs.writeFileSync(path.join(claimsDir(a), 'BL-1.json'), '{');
  assert.throws(() => claim(a, ['BL-1'], { branch: 'feat/a' }), /unreadable/u);
  assert.throws(() => withClaims(b, ['BL-2', 'BL-3'], { branch: 'feat/b' }, () => { throw new Error('boom'); }), /boom/u);
  assert.deepEqual(readClaims(b).map((c) => c.id), ['BL-1']);
  releaseClaims(b, ['BL-1'], 'broken file');
  assert.deepEqual(readClaims(b), []);
});

test('develop and a folder that is not the top of a checkout claim nothing', (t) => {
  const { main, a } = repo(t);
  assert.equal(claim(main, ['BL-1'], { branch: 'develop' }).claimed, null);
  assert.equal(claimsDir(path.join(a, 'docs')), null);
  assert.equal(claimsDir(fs.mkdtempSync(path.join(os.tmpdir(), 'plain-'))), null);
});

test('auto-start claims ids from the branch and subjects, not ones a commit body mentions, and never links a taken one', (t) => {
  const { a, b } = repo(t);
  claim(b, ['BL-3'], { branch: 'feat/b' });
  commit(a, 'internal/x.go', 'BL-1: build it\n\nFollows BL-2 and BL-3');
  const result = autoStart({ root: a, base: 'develop' });
  assert.equal(result.kind, 'created');
  assert.deepEqual(readClaims(a).map((c) => [c.id, c.branch]), [['BL-1', 'feat/a'], ['BL-3', 'feat/b']]);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(a, '.forge', result.item, 'state.json'), 'utf8')).links.backlog, ['BL-1', 'BL-2']);
});

test("auto-start links a reserved id on its executor's own branch, whatever the executor is called, and on nobody else's", (t) => {
  const { main, base } = repo(t);
  const linked = (branch, executor) => {
    const dir = path.join(base, branch.replace('/', '-'));
    git(main, 'worktree', 'add', '-b', branch, dir, 'develop');
    fs.mkdirSync(path.join(dir, 'docs', 'factory'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'docs', 'factory', 'reservations.json'),
      JSON.stringify({ schema: 1, reservations: [{ package: 'p', executor, items: ['BL-1'], expiresAt: '2999-01-01' }] }));
    git(dir, 'add', '-A');
    commit(dir, 'internal/x.go', 'BL-1: build it');
    const { item } = autoStart({ root: dir, base: 'develop', dryRun: false });
    const ids = JSON.parse(fs.readFileSync(path.join(dir, '.forge', item, 'state.json'), 'utf8')).links?.backlog ?? [];
    if (ids.length) releaseClaims(dir, ['BL-1'], 'next case');
    return ids.includes('BL-1');
  };
  assert.equal(linked('external-2/bl-1', 'external-2'), true);
  assert.equal(linked('Codex/bl-1', 'codex'), true);
  assert.equal(linked('external3/bl-1', 'external-3'), true, 'the prefix an older page names');
  assert.equal(linked('codex-two/bl-1', 'codex'), false);
  assert.equal(linked('external2/bl-1', 'external'), false, 'one external handler does not take the id of another');
  assert.equal(linked('external/bl-1', 'external-2'), false);
  assert.equal(linked('feat/bl-1', 'codex'), false);
});

test('claims for two branches from one folder belong to those branches, not to the folder', (t) => {
  const { a, b } = repo(t);
  claim(a, ['BL-1'], { branch: 'cloud/x' });
  assert.throws(() => claim(a, ['BL-1'], { branch: 'cloud/y' }), /already being built: cloud\/x/u);
  assert.throws(() => claim(b, ['BL-1'], { branch: 'feat/b' }), /already being built: cloud\/x/u);
});

test('undo never removes a newer claim, and puts an ended one back', (t) => {
  const { main, a, b } = repo(t);
  const first = claim(a, ['BL-1'], { branch: 'feat/a' });
  releaseClaims(b, ['BL-1'], 'given up');
  claim(b, ['BL-1'], { branch: 'feat/b' });
  first.undo();
  assert.equal(readClaims(a)[0].branch, 'feat/b');
  tick(main, 'BL-1');
  assert.throws(() => withClaims(a, ['BL-1'], { branch: 'feat/a' }, () => { throw new Error('boom'); }), /boom/u);
  assert.deepEqual(states(a), ['BL-1 feat/b done']);
  assert.equal(fs.readdirSync(path.join(claimsDir(a), 'ended')).length, 1, 'only the release is kept');
});

test('every auto-start run claims the ids of the branch, also when the work item exists or only tools changed', (t) => {
  const { main, base, a, b } = repo(t);
  commit(a, 'internal/x.go', 'BL-1: build it');
  assert.equal(autoStart({ root: a, base: 'develop' }).kind, 'created');
  commit(a, 'internal/y.go', 'BL-2: added later');
  assert.equal(autoStart({ root: a, base: 'develop' }).kind, 'skipped');
  assert.deepEqual(states(b), ['BL-1 feat/a active', 'BL-2 feat/a active']);
  for (const id of ['BL-1', 'BL-2']) fs.rmSync(path.join(main, '.git', 'factory', 'claims', `${id}.json`)); // as if made before claims existed
  autoStart({ root: a, base: 'develop', dryRun: true });
  assert.deepEqual(states(b), [], 'a dry run writes nothing');
  autoStart({ root: a, base: 'develop' });
  assert.deepEqual(states(b), ['BL-1 feat/a active', 'BL-2 feat/a active']);
  commit(b, 'tools/x.mjs', 'BL-3: a tool');
  assert.equal(autoStart({ root: b, base: 'develop' }).kind, 'skipped');
  assert.equal(states(b)[2], 'BL-3 feat/b active');
  releaseClaims(b, ['BL-3'], 'done');
  const docs = path.join(base, 'docs');
  git(main, 'worktree', 'add', '-b', 'docs/plan', docs, 'develop');
  commit(docs, 'docs/plan.md', 'Backlog: file BL-3');
  autoStart({ root: docs, base: 'develop' });
  assert.equal(states(b).length, 2, 'writing about an item is not building it');
});

test('auto-start takes a claim it missed while the store was locked on its next run', (t) => {
  const { a, b } = repo(t);
  claim(b, ['BL-3'], { branch: 'feat/b' });
  const lock = path.join(claimsDir(a), '.lock');
  fs.writeFileSync(lock, 'held by somebody');
  commit(a, 'internal/x.go', 'BL-1: build it');
  const lines = warnings(t);
  assert.equal(autoStart({ root: a, base: 'develop' }).kind, 'created');
  assert.match(lines.join('\n'), /locked by process held by somebody/u);
  fs.rmSync(lock);
  autoStart({ root: a, base: 'develop' });
  assert.deepEqual(states(b), ['BL-1 feat/a active', 'BL-3 feat/b active']);
});

test('a claim file that is busy for a moment is read again; one that stays unreadable is held by somebody unknown', (t) => {
  const { a, b } = repo(t);
  claim(b, ['BL-1'], { branch: 'feat/b' });
  const read = fs.readFileSync;
  let left = 3;
  const mock = t.mock.method(fs, 'readFileSync', (file, ...rest) => {
    if (String(file).endsWith('BL-1.json') && left > 0) { left -= 1; throw busy(); }
    return read(file, ...rest);
  });
  assert.deepEqual(states(a), ['BL-1 feat/b active']);
  left = Infinity;
  commit(a, 'internal/x.go', 'BL-1, BL-2: build them');
  const lines = warnings(t);
  const result = autoStart({ root: a, base: 'develop' });
  assert.deepEqual([...claimedByOthers(a, ['BL-1'], { branch: 'feat/a' }).keys()], ['BL-1']);
  mock.mock.restore();
  assert.deepEqual(JSON.parse(read(path.join(a, '.forge', result.item, 'state.json'), 'utf8')).links.backlog, ['BL-2']);
  assert.match(lines.join('\n'), /BL-1 is claimed by \(unreadable claim file\)/u);
});

test('a git that fails refuses a start and makes auto-start say so; a plain folder is no failure', (t) => {
  const { a, b } = repo(t);
  const PATH = Object.fromEntries(Object.keys(env).filter((k) => /^path$/iu.test(k)).map((k) => [k, '']));
  const start = factoryWith(PATH, a, 'start', 'one', '--title', 'One', '--bl', 'BL-1');
  assert.notEqual(start.status, 0, start.out);
  assert.match(start.out, /git failed/u);
  assert.ok(!fs.existsSync(path.join(a, '.forge', 'one')));
  assert.notEqual(factoryWith(PATH, a, 'queue').status, 0, 'no list rather than one that offers claimed items');
  assert.match(factoryWith(PATH, a, 'auto-start').out, /auto-start: .*git failed/u);
  fs.rmSync(path.join(b, '.git')); // hidden on Windows, so it cannot be overwritten
  fs.writeFileSync(path.join(b, '.git'), 'gitdir: C:/nowhere/at/all\n');
  assert.throws(() => claimsDir(b), /git failed/u, 'a broken worktree is not a plain folder');
});

test('auto-start still makes the work item when the claims cannot be read', (t) => {
  const { main, a } = repo(t);
  fs.mkdirSync(path.join(main, '.git', 'factory'), { recursive: true });
  fs.writeFileSync(path.join(main, '.git', 'factory', 'claims'), 'a file, not a folder');
  commit(a, 'internal/x.go', 'BL-1: build it');
  assert.equal(autoStart({ root: a, base: 'develop' }).kind, 'created');
});

test('GIT_DIR of another repository, as a hook sets it, does not move the claims there', (t) => {
  const { a, b } = repo(t);
  const other = repo(t);
  commit(b, 'internal/x.go', 'BL-2: x');
  let started;
  const before = process.env.GIT_DIR;
  process.env.GIT_DIR = path.join(other.main, '.git');
  try { claim(a, ['BL-1'], { branch: 'feat/a' }); started = autoStart({ root: b, base: 'develop' }); } finally { if (before === undefined) delete process.env.GIT_DIR; else process.env.GIT_DIR = before; }
  assert.deepEqual(readClaims(other.a), []);
  assert.equal(started.kind, 'created');
  assert.deepEqual(states(a), ['BL-1 feat/a active', 'BL-2 feat/b active']);
});

test('a lock left by a killed process is reported with the file to delete', (t) => {
  const { a } = repo(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  const lock = path.join(claimsDir(a), '.lock');
  fs.writeFileSync(lock, '999999 2026-01-01T00:00:00Z');
  assert.throws(() => claim(a, ['BL-2'], { branch: 'feat/a', waitMs: 300 }), /locked by process 999999.*delete/u);
  assert.equal(readClaims(a).length, 1, 'reading needs no lock');
  fs.rmSync(lock);
});

test('a lock that cannot be deleted does not fail the command, and the undo still works', (t) => {
  const { a, b } = repo(t);
  claim(b, ['BL-3'], { branch: 'feat/b' });
  const lock = path.join(claimsDir(a), '.lock');
  const rm = fs.rmSync;
  const mock = t.mock.method(fs, 'rmSync', (file, ...rest) => { if (file === lock) throw busy(); return rm(file, ...rest); });
  const lines = warnings(t);
  const { claimed, undo } = claim(a, ['BL-1'], { branch: 'feat/a' });
  assert.deepEqual(claimed, ['BL-1']);
  assert.ok(lines.join('\n').includes(lock), 'the warning names the file');
  mock.mock.restore();
  undo();
  assert.deepEqual(states(b), ['BL-3 feat/b active']);
  assert.ok(!fs.existsSync(lock));
});

test('of several writers that meet the lock of a dead process one at a time goes on', async (t) => {
  const { main, base, a, b } = repo(t);
  claim(b, ['BL-3'], { branch: 'feat/b' });
  const dir = claimsDir(a);
  // A process that really died while it held the lock.
  const died = spawnSync(process.execPath, ['--input-type=module', '-e', `
    import fs from 'node:fs'; import { claim } from ${JSON.stringify(CLAIMS)};
    fs.renameSync = () => process.exit(0); claim(${JSON.stringify(a)}, ['BL-2'], { branch: 'feat/a' });`], { env, encoding: 'utf8', windowsHide: true });
  assert.equal(died.status, 0, died.stderr);
  assert.ok(fs.existsSync(path.join(dir, '.lock')));
  // Every writer notes when it is under the lock: two at once would find the other's note.
  const code = (n) => `
    import fs from 'node:fs'; import { claim } from ${JSON.stringify(CLAIMS)};
    const rename = fs.renameSync, inside = ${JSON.stringify(path.join(base, 'inside'))};
    fs.renameSync = (from, to) => { fs.writeFileSync(inside, '', { flag: 'wx' }); Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 60); rename(from, to); fs.unlinkSync(inside); };
    claim(${JSON.stringify(main)}, ['BL-${100 + n}'], { branch: 'race/${n}' });`;
  const codes = await Promise.all([1, 2, 3, 4, 5, 6].map((n) => new Promise((resolve) => {
    spawn(process.execPath, ['--input-type=module', '-e', code(n)], { env, windowsHide: true, stdio: ['ignore', 'ignore', 'inherit'] }).on('exit', resolve);
  })));
  assert.deepEqual(codes, [0, 0, 0, 0, 0, 0]);
  assert.equal(readClaims(a).length, 7);
  assert.deepEqual(fs.readdirSync(dir).filter((f) => f.startsWith('.lock')), []);
});

test('many old claims cost the same few git calls as one', (t) => {
  const { a } = repo(t);
  const calls = (n) => {
    const trace = path.join(a, `trace-${n}`);
    process.env.GIT_TRACE = trace;
    try { readClaims(a); } finally { delete process.env.GIT_TRACE; }
    return fs.readFileSync(trace, 'utf8').split('\n').filter((line) => / git\.c:.*trace: built-in/u.test(line)).length;
  };
  claim(a, ['BL-1'], { branch: 'feat/a' });
  const one = calls(1);
  claim(a, Array.from({ length: 60 }, (_, i) => `BL-${i + 100}`), { branch: 'feat/a' });
  assert.equal(calls(61), one);
  assert.ok(one <= 3, `${one} git calls`);
});

test('auto-start claims the ids a subject is about, not ones it only mentions', (t) => {
  const { a } = repo(t);
  commit(a, 'internal/x.go', 'BL-1: renumber the store (BL-2 is another item on develop)');
  commit(a, 'internal/y.go', 'Store: open it faster (BL-3)');
  commit(a, 'docs/BACKLOG.md', Array.from({ length: 8 }, (_, i) => `- [ ] **BL-${i + 1}** item`).join('\n'));
  commit(a, 'internal/z.go', 'Lanes: one more (BL-4, BL-5 & BL-6, BL-AUD-058, review R-17)');
  commit(a, 'internal/w.go', 'Notes: renumber (BL-7 is taken by another branch, BL-8)');
  const warned = t.mock.method(console, 'warn', () => {});
  autoStart({ root: a, base: 'develop' });
  assert.deepEqual(readClaims(a).map((c) => c.id), ['BL-1', 'BL-3', 'BL-4', 'BL-5', 'BL-6']);
  const said = warned.mock.calls.map((c) => c.arguments[0]).join('\n');
  assert.match(said, /BL-2, BL-7, BL-8 linked but not claimed.*claim add --bl BL-2,BL-7,BL-8 --branch feat\/a/);
});

test('auto-start does not claim again what was released from this branch; naming it in a link does', (t) => {
  const { a, b } = repo(t);
  commit(a, 'internal/x.go', 'BL-1: build it');
  autoStart({ root: a, base: 'develop' });
  releaseClaims(b, ['BL-1'], 'given up');
  autoStart({ root: a, base: 'develop' });
  assert.deepEqual(readClaims(a), []);
  const item = fs.readdirSync(path.join(a, '.forge'))[0];
  assert.equal(factory(a, 'link', item, '--bl', 'BL-1').status, 0);
  autoStart({ root: a, base: 'develop' });
  assert.deepEqual(states(a), ['BL-1 feat/a active'], 'a claim made on purpose is renewed as before');
});

test('link does not advise claiming an id that is already ticked on develop', (t) => {
  const { main, a } = repo(t);
  assert.equal(factory(a, 'start', 'one', '--title', 'One', '--bl', 'BL-1,BL-2', '--branch', 'feat/a').status, 0);
  releaseClaims(a, ['BL-1', 'BL-2'], 'given up');
  tick(main, 'BL-1');
  const out = factory(a, 'link', 'one', '--branch', 'feat/new').out;
  assert.match(out, /BL-2 is not claimed\. To claim/u);
  assert.doesNotMatch(out, /BL-1[^\]]*not claimed/u);
});

test('BL-1269: everyday work is not claimed while urgent work is free, unless the reason is given and kept', (t) => {
  const { a, b } = repo(t);
  const text = '## Planned now\n- [ ] **BL-1** one\n- [ ] **BL-2** [Must, urgent] two\n- [ ] **BL-3** three\n';
  for (const dir of [a, b]) fs.writeFileSync(path.join(dir, 'docs', 'BACKLOG.md'), text);
  const refused = factory(a, 'claim', 'add', '--bl', 'BL-1');
  assert.equal(refused.status, 1, refused.out);
  assert.match(refused.out, /BL-1 is priority 3 .*Next: BL-2, priority 1/);
  assert.equal(factory(a, 'start', 'x', '--bl', 'BL-1').status, 1, 'factory start asks the same question');
  assert.deepEqual(readClaims(a), []);
  assert.equal(factory(a, 'claim', 'add', '--bl', 'BL-1', '--reason', 'the owner asked for it').status, 0);
  assert.equal(readClaims(a).find((c) => c.id === 'BL-1').priorityReason, 'the owner asked for it');
  assert.equal(factory(a, 'claim', 'add', '--bl', 'BL-1', '--pr', '7').status, 0, 'a claim this branch holds is renewed without a question');
  assert.equal(readClaims(a).find((c) => c.id === 'BL-1').priorityReason, 'the owner asked for it', 'and keeps its reason');
  assert.equal(factory(b, 'start', 'y', '--title', 'Y', '--branch', 'feat/y').status, 0);
  assert.match(factory(b, 'link', 'y', '--bl', 'BL-3').out, /BL-3 is priority 3/, 'factory link asks the same question');
  assert.deepEqual(readClaims(b).filter((c) => c.id === 'BL-3'), []);
  assert.equal(factory(b, 'link', 'y', '--bl', 'BL-3', '--branch', 'feat/y', '--reason', 'small').status, 0);
  assert.equal(readClaims(b).find((c) => c.id === 'BL-3').priorityReason, 'small');
  const moved = factory(b, 'link', 'y', '--bl', 'BL-3', '--branch', 'feat/z');
  assert.equal(moved.status, 0, `a claim that moves with its item is not a new one: ${moved.out}`);
  assert.equal(factory(b, 'start', 'w', '--title', 'W', '--bl', 'BL-1', '--reason', 'r').status, 1, 'BL-1 belongs to a');
  assert.equal(factory(a, 'start', 'v', '--title', 'V', '--bl', 'BL-1').status, 0, 'an item started without a branch');
  const first = factory(a, 'link', 'v', '--bl', 'BL-1', '--branch', 'feat/v');
  assert.equal(first.status, 0, `and naming its branch later is a move too: ${first.out}`);
  assert.equal(factory(b, 'claim', 'add', '--bl', 'BL-2').status, 0, 'urgent work needs no reason');
});

// BL-1316. A bare origin, because the check asks it which branches exist.
function withOrigin(t) {
  const r = repo(t);
  const origin = path.join(r.base, 'origin.git');
  git(r.base, 'init', '--bare', origin);
  git(r.main, 'remote', 'add', 'origin', origin);
  return r;
}
const later = (days) => Date.now() + days * 86_400_000;
const none = new Set();

test('a reservation nobody worked on for five days ends when its branch holds nothing develop lacks', (t) => {
  const { main, a } = withOrigin(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  commit(a, 'a.txt');
  merge(main, 'feat/a', 1);
  assert.deepEqual(releaseAbandoned(main, { openBranches: none, now: later(4.5) }), { released: [], kept: [] }, 'too early');
  assert.deepEqual(releaseAbandoned(main, { openBranches: null, now: later(6) }), { released: [], kept: [] }, 'open pull requests unknown');
  assert.equal(readClaims(main).length, 1);
  assert.deepEqual(releaseAbandoned(main, { openBranches: none, now: later(6) }), { released: [{ id: 'BL-1', branch: 'feat/a' }], kept: [] });
  assert.equal(readClaims(main).length, 0);
  const ended = path.join(claimsDir(main), 'ended');
  assert.match(fs.readFileSync(path.join(ended, fs.readdirSync(ended)[0]), 'utf8'), /abandoned: 6 days/u);
});

test('a quiet reservation stays while anything could be lost, and the reason is told', (t) => {
  const { main, a } = withOrigin(t);
  claim(a, ['BL-1'], { branch: 'feat/a' });
  const why = (openBranches = none) => {
    const r = releaseAbandoned(main, { openBranches, now: later(6) });
    assert.deepEqual(r.released, []);
    assert.equal(readClaims(main).length, 1);
    return r.kept[0].why;
  };
  assert.match(why(new Set(['feat/a'])), /pull request is still open/u);
  fs.writeFileSync(path.join(a, 'new.txt'), 'x');
  assert.match(why(), /changes that are not committed/u);
  commit(a, 'new.txt');
  assert.match(why(), /commits that develop lacks/u);
  // Only on GitHub, pushed by another machine: this clone does not even have the commit.
  git(main, 'push', 'origin', 'feat/a');
  git(a, 'reset', '--hard', 'develop');
  assert.match(why(), /commits that develop lacks/u);
  git(main, 'push', 'origin', '--delete', 'feat/a');
  git(main, 'worktree', 'remove', '--force', a);
  git(main, 'branch', '-D', 'feat/a');
  assert.match(why(), /branch is gone/u);
  git(main, 'remote', 'set-url', 'origin', path.join(main, 'nowhere'));
  assert.match(why(), /GitHub could not be asked/u);
});

// A quiet reservation whose branch is merged: only what the test does next can keep it.
function quietClaim(t) {
  const r = withOrigin(t);
  claim(r.a, ['BL-1'], { branch: 'feat/a' });
  commit(r.a, 'a.txt');
  merge(r.main, 'feat/a', 1);
  const check = (days = 6) => releaseAbandoned(r.main, { openBranches: none, now: later(days) });
  const kept = (pattern) => {
    const { released, kept: [first] } = check();
    assert.deepEqual(released, []);
    assert.match(first.why, pattern);
  };
  return { ...r, check, kept };
}

test('BL-1316: work in a folder without its branch keeps the reservation', (t) => {
  const { main, a, kept } = quietClaim(t);
  git(a, 'checkout', '--detach');
  commit(a, 'detached.txt');
  kept(/commits that develop lacks/u);
  git(a, 'reset', '--hard', 'develop');
  git(a, 'config', 'status.showUntrackedFiles', 'no');
  fs.writeFileSync(path.join(a, 'new.txt'), 'x');
  kept(/not committed/u);
  git(a, 'add', '-A');
  git(a, 'checkout', 'feat/a');
  git(a, 'stash');
  kept(/stashed changes/u);
  git(a, 'stash', 'drop');
  assert.equal(readClaims(main).length, 1);
});

test('BL-1316: a folder that cannot be reached or read keeps the reservation', (t) => {
  const { a, kept, check } = quietClaim(t);
  fs.renameSync(a, `${a}-away`);
  kept(/cannot be reached/u);
  fs.renameSync(`${a}-away`, a);
  fs.renameSync(path.join(a, '.git'), path.join(a, '.git-away'));
  kept(/could not read its folder/u);
  fs.renameSync(path.join(a, '.git-away'), path.join(a, '.git'));
  assert.deepEqual(check().released, [{ id: 'BL-1', branch: 'feat/a' }], 'and once it is back, nothing keeps it');
});

test('BL-1316: claiming again counts as work, also before the first commit', (t) => {
  const { main, a, check } = quietClaim(t);
  t.mock.timers.enable({ apis: ['Date'], now: later(4) });
  claim(a, ['BL-1'], { branch: 'feat/a' });
  t.mock.timers.reset();
  assert.deepEqual(check(6), { released: [], kept: [] });
  assert.equal(readClaims(main)[0].folders.length, 1, 'the same folder is kept once');
  assert.equal(check(10).released.length, 1);
});

test('BL-1316: unknown branch dates end nothing, a reservation without a folder stays, and no time left keeps all', (t) => {
  const { main, check, kept } = quietClaim(t);
  const broken = path.join(main, '.git', 'refs', 'heads', 'broken');
  fs.writeFileSync(broken, `${'1'.repeat(40)}\n`);
  assert.throws(() => check(), /git failed/u);
  fs.rmSync(broken);
  assert.match(releaseAbandoned(main, { openBranches: none, now: later(6), limitMs: 0 }).kept[0].why, /no time left/u);
  const file = path.join(claimsDir(main), 'BL-1.json');
  const { folders, ...old } = JSON.parse(fs.readFileSync(file, 'utf8'));
  assert.equal(folders.length, 1);
  fs.writeFileSync(file, JSON.stringify(old));
  kept(/work folder was not recorded/u);
  for (const bad of [[], [5], [''], 'x']) {
    fs.writeFileSync(file, JSON.stringify({ ...old, folders: bad }));
    kept(/work folder was not recorded/u);
  }
  assert.equal(readClaims(main).length, 1);
});

test('BL-1316: a claim made or renewed from another folder never says where the work is, so it stays', (t) => {
  const { main, a, kept } = quietClaim(t);
  claim(main, ['BL-1'], { branch: 'feat/a' });
  assert.equal(readClaims(main)[0].folders, null, 'renewed from the main checkout');
  claim(a, ['BL-1'], { branch: 'feat/a' });
  assert.equal(readClaims(main)[0].folders, null, 'the unknown folder is not forgotten');
  git(a, 'checkout', '--detach');
  commit(a, 'detached.txt');
  kept(/work folder was not recorded/u);
});

test('BL-1316: a moved folder and a stash made without a branch keep the reservation', (t) => {
  const { main, a, kept } = quietClaim(t);
  git(a, 'checkout', '--detach');
  fs.writeFileSync(path.join(a, 'a.txt'), 'changed');
  git(a, 'stash');
  kept(/stashed without a branch/u);
  git(a, 'stash', 'drop');
  commit(a, 'detached.txt');
  git(main, 'worktree', 'move', a, `${a}-moved`);
  kept(/cannot be reached/u);
});

test('BL-1316: a reservation that cannot be ended does not hide the ones that were', (t) => {
  const { main, a, check } = quietClaim(t);
  claim(a, ['BL-2'], { branch: 'feat/a' });
  const write = fs.writeFileSync;
  t.mock.method(fs, 'writeFileSync', (file, ...rest) => {
    if (/ended.BL-2-/u.test(String(file))) throw new Error('disk full');
    return write(file, ...rest);
  });
  const r = check();
  assert.deepEqual(r.released.map((x) => x.id), ['BL-1']);
  assert.match(r.kept[0].why, /could not be ended: disk full/u);
  assert.deepEqual(readClaims(main).map((c) => c.id), ['BL-2']);
});

// One thread keeps one branch for all its work, so the branch is never quiet and its finished items stayed reserved for good.
test('an item that was built and merged is given back although its branch goes on with other work', (t) => {
  const { base, main, a } = withOrigin(t);
  const ids = ['BL-1', 'BL-2', 'BL-3', 'BL-4', 'BL-5'];
  claim(a, ids, { branch: 'feat/a' });
  const dated = (days, dir, ...args) => {
    const when = new Date(later(days)).toISOString();
    execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...args], { cwd: dir, env: { ...process.env, GIT_AUTHOR_DATE: when, GIT_COMMITTER_DATE: when }, windowsHide: true });
  };
  const at = (days, dir, file, subject) => {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    fs.writeFileSync(path.join(dir, file), subject);
    git(dir, 'add', '.');
    dated(days, dir, 'commit', '-m', subject);
  };
  const mergeAt = (days, branch, pr) => {
    dated(days, main, 'merge', '--no-ff', '-m', `Merge pull request #${pr} from owner/${branch}`, branch);
    git(main, 'update-ref', 'refs/remotes/origin/develop', 'develop');
  };
  at(0.1, a, 'one.txt', 'Built it (BL-1)');
  at(0.1, a, 'docs/two.md', 'Backlog: a row for BL-2');
  at(0.1, a, 'three.txt', 'BL-3: first half');
  at(0.1, a, 'four.txt', 'BL-9: a helper (needed by BL-4)');
  mergeAt(4, 'feat/a', 1); // committed on day 0, on develop from day 4
  git(main, 'branch', 'feat/other', 'develop');
  const other = path.join(base, 'other');
  git(main, 'worktree', 'add', other, 'feat/other');
  at(4, other, 'five.txt', 'Somebody else built a part (BL-5)');
  mergeAt(4.1, 'feat/other', 2);
  at(9, a, 'three.txt', 'BL-3: second half');
  const run = (days, extra = {}) => releaseAbandoned(main, { openBranches: new Set(['feat/a']), now: later(days), ...extra }).released.map((r) => r.id);
  assert.deepEqual(run(6.9), [], 'the days count from the merge, not from the commit');
  assert.deepEqual(run(9.5, { openTitles: ['feat/a More of BL-1'] }), [], 'an open pull request names it');
  assert.deepEqual(run(9.5, { limitMs: 1 }), [], 'no time to look');

  const url = git(main, 'remote', 'get-url', 'origin').trim();
  git(main, 'remote', 'set-url', 'origin', path.join(base, 'nowhere'));
  assert.deepEqual(run(9.5), [], 'GitHub cannot be asked');
  git(main, 'remote', 'set-url', 'origin', url);

  // Pushed from another copy and never fetched here: git cannot say what it holds.
  const clone = path.join(base, 'clone');
  git(base, 'clone', '-q', main, clone);
  git(clone, 'checkout', '-q', '-b', 'feat/a', 'origin/feat/a');
  at(9, clone, 'far.txt', 'More of it (BL-1)');
  git(clone, 'push', '-q', url, 'feat/a:feat/a');
  assert.deepEqual(run(9.5), [], 'the branch on GitHub has commits that are not here');
  git(clone, 'push', '-q', url, ':feat/a');

  git(a, 'branch', '-m', 'feat/a', 'feat/renamed');
  assert.deepEqual(run(9.5), [], 'the branch is gone');
  git(a, 'branch', '-m', 'feat/renamed', 'feat/a');

  at(9, a, 'more.txt', 'Second part reads UTF-8, still without a number');
  assert.deepEqual(run(9.5), [], 'work without a number may belong to it');
  git(a, 'reset', '-q', '--hard', 'HEAD~1');

  at(9, a, '.forge/local-heavy-slot/state.json', 'factory: sync gates for local-heavy-slot');
  assert.deepEqual(run(9.5), ['BL-1'], 'BL-2 only has a row, BL-3 has work develop lacks, BL-4 is only mentioned, BL-5 was built by another branch');
  assert.deepEqual(readClaims(main).map((c) => c.id), ids.slice(1));
  const ended = path.join(claimsDir(main), 'ended');
  assert.match(fs.readFileSync(path.join(ended, fs.readdirSync(ended)[0]), 'utf8'), /merged: nothing on BL-1 for 5 days/u);
});
