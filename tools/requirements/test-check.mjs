import assert from 'node:assert/strict';
import { writeFileSync, mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { check } from './check.mjs';
const dir = mkdtempSync(join(tmpdir(), 'req-')); const exe = join(dir, 'app.exe');
writeFileSync(exe, 'xx Hello   World xx');
const commits = new Map([
  ['BL-9001', [{ code: 3, inSubject: true }]],
  ['BL-9005', [{ code: 0, inSubject: true }]], // docs-only commit naming the id is not implementation
]);
const p = check({ rc: 7, exe, scopePath: 'tools/requirements/fixtures/rc-scope.json', backlogPath: 'tools/requirements/fixtures/BACKLOG.md', screensPath: '/nonexistent', commits });
const has = (rule, id) => p.some(x => x.rule === rule && x.id === id);
assert.ok(!p.some(x => x.id === 'BL-9001'), 'built, marked, cited item passes');
assert.ok(has('S2', 'BL-9002') && has('S3', 'BL-9002'), 'never built: no commit and marker absent');
assert.ok(has('S2', 'BL-9005') && has('S4', 'BL-9005'), 'docs-only commit and bad citation fail');
assert.ok(!p.some(x => x.id === 'BL-9003'), 'cited deferral is allowed');
assert.ok(has('S1', 'BL-9004'), 'rc-tagged item absent from scope is a silent omission');
assert.ok(has('S4', 'BL-9006'), 'deferral without an owner message id fails');
assert.ok(!p.some(x => x.id === 'BL-9007'), 'agent-proposed item may be deferred as agent-plan');
assert.ok(has('S4', 'BL-9008'), 'an item the owner asked for cannot be deferred as agent-plan');
// --require-artifact with an exe that is not there fails by itself, even for checks (S5, S7, S8) that have no per-marker message.
const gone = check({ rc: 7, exe: join(dir, 'missing.exe'), scopePath: 'tools/requirements/fixtures/rc-scope.json', backlogPath: 'tools/requirements/fixtures/BACKLOG.md', screensPath: '/nonexistent', commits, requireArtifact: true, only: ['S5', 'S8'] });
assert.ok(gone.some(x => x.rule === 'S3' && x.id === 'rc.7' && /does not exist/.test(x.msg)), 'a missing artifact is a problem when one is required');
const s1Only = check({ rc: 7, exe: join(dir, 'missing.exe'), scopePath: 'tools/requirements/fixtures/rc-scope.json', backlogPath: 'tools/requirements/fixtures/BACKLOG.md', screensPath: '/nonexistent', commits, requireArtifact: true, only: ['S1'] });
assert.ok(!s1Only.some(x => x.id === 'rc.7' && /artifact/.test(x.msg)), 'a missing artifact is no problem when no selected check reads it');
// S5 deviations: cited text left out on purpose. It must be text the prototype shows and still be missing from the artifact.
{
  const proto = join(dir, 'proto.html');
  writeFileSync(proto, '<button>Save the report now</button><button>Open the guide panel</button><p>Nothing needs you here</p>');
  const app = join(dir, 'app2.exe');
  writeFileSync(app, 'xx Save the report now xx Nothing needs you here xx');
  const run = (deviations) => { const sp = join(dir, 'screens.json'); writeFileSync(sp, JSON.stringify({ screens: [{ slug: 's', prototype: proto, artifact: 'unravis', minPct: 60, mustHave: [], deviations }] }));
    return check({ rc: 7, exe: app, scopePath: 'tools/requirements/fixtures/rc-scope.json', backlogPath: 'tools/requirements/fixtures/BACKLOG.md', screensPath: sp, commits, only: ['S5'] }).filter((x) => x.rule === 'S5'); };
  assert.deepEqual(run([{ text: 'Open the guide panel', why: 'a control of the guide panel', cite: 'not part of the product' }]), [], 'a cited, still-missing deviation passes');
  assert.match(run([{ text: 'Open the guide panel', why: '', cite: 'x' }])[0].msg, /needs a why and a cite/);
  assert.match(run([{ text: 'Delete everything', why: 'w', cite: 'c' }])[0].msg, /not text the prototype shows/);
  assert.match(run([{ text: 'Save the report now', why: 'w', cite: 'c' }])[0].msg, /is in the artifact now/);
}
console.log('requirements check: ok');
import { check as editCheck, checkRelease, promotedSource } from './check-approved-edits.mjs';
assert.equal(editCheck({ diff: 'docs/prototypes/contracts/blackbox-status.md\nsrc/x.go' , body: '' }).length, 1, 'contract edit with no cite fails');
assert.equal(editCheck({ diff: 'docs/prototypes/contracts/blackbox-status.md', body: 'x\nOwner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMabc\n' }).length, 0, 'cited edit passes');
assert.equal(editCheck({ diff: 'src/x.go', body: '' }).length, 0, 'unrelated files pass');
// A promotion merge on master is judged on the develop commit it promoted; anything else is judged as it stands.
{
  const run = tree => (cmd, ...x) => (cmd === 'rev-list' ? 'm p1 dev' : x[0] === 'm^{tree}' ? 't1' : x[0] === 'dev^{tree}' ? tree : 'm');
  const pull = ref => () => [{ merged_at: 'x', merge_commit_sha: 'm', base: { ref } }];
  assert.equal(promotedSource('o/r', 'm', run('t1'), pull('master')), 'dev');
  assert.equal(promotedSource('o/r', 'm', run('t1'), pull('develop')), 'm');
  assert.throws(() => promotedSource('o/r', 'm', run('t2'), pull('master')));
  // No merged PR claims the commit (GitHub is behind, or a push): judged as one squashed diff, one citation would cover every edit in it.
  assert.throws(() => promotedSource('o/r', 'm', run('t1'), () => [], [1, 1]), /no merged pull request/u);
  assert.throws(() => promotedSource('o/r', 'm', run('t1'), () => [{ merged_at: null, merge_commit_sha: 'm', base: { ref: 'develop' } }], [1, 1]), /no merged pull request/u);
  let asked = 0;
  assert.equal(promotedSource('o/r', 'm', run('t1'), () => (++asked < 3 ? [] : pull('master')()), [1, 1]), 'dev', 'a claim that shows up late counts');
  assert.equal(asked, 3);
  assert.throws(() => promotedSource('o/r', 'm', run('t1'), () => { throw new Error('503'); }));
  const judged = sourceOf => checkRelease({ base: 'a', head: 'm', repo: 'o/r', sourceOf, bodyOf: () => '',
    run: cmd => (cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html' : cmd === 'log' ? 'c1' : '+changed') }).length;
  assert.equal(judged(() => { throw new Error('503'); }), 1, 'gh error: fails');
  assert.equal(checkRelease({ base: 'a', head: 'm', repo: 'o/r', sourceOf: () => { throw new Error('503'); }, bodyOf: () => '',
    run: cmd => (cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html' : cmd === 'log' ? 'c1' : '+cmsg_0154i2a1DFEjyop1DCimMhQMabc') }).length, 1, 'gh error: one inline cite in the squashed diff does not cover the file');
  assert.equal(judged(() => 'dev'), 1, 'a promotion containing an uncited edit still fails');
}
// Release range: every commit that changed the file must be cited by itself, in its added lines or in its own merged PR body.
{
  const release = (commits, bodyOf, added = {}) => checkRelease({ base: 'a', head: 'b', bodyOf, sourceOf: h => h,
    run: (cmd, ...a) => (cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html\nREADME.md' : cmd === 'log' ? commits.join('\n') : added[a[3]] ?? '+changed') }).length;
  const cite = 'Owner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMabc';
  assert.equal(release(['c1'], () => cite), 0, 'cited merge passes');
  const ranges = [];
  checkRelease({ base: 'a', head: 'promoted', repo: 'o/r', sourceOf: () => 'develop-tip', bodyOf: () => cite,
    run: (cmd, ...x) => { ranges.push(x.join(' ')); return cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html' : 'c1'; } });
  assert.ok(ranges.some(r => r.includes('a..')));
  assert.ok(ranges.filter(r => r.includes('a..')).every(r => r.includes('develop-tip')) && !ranges.some(r => r.includes('promoted')), 'a promotion is checked on the develop commit it promoted');
  assert.equal(release(['c1'], () => 'no cite'), 1, 'uncited merge fails');
  assert.equal(release(['c1', 'c2'], c => (c === 'c1' ? cite : '')), 1, 'one cited merge does not cover another');
  assert.equal(release(['c1'], () => ''), 1, 'direct push (no merged PR) fails');
  assert.equal(release(['c1'], () => '', { c1: '+<!-- cmsg_0154i2a1DFEjyop1DCimMhQMabc -->' }), 0, 'cite in the added lines passes');
  assert.equal(release(['c1', 'c2'], () => '', { c1: '+cmsg_0154i2a1DFEjyop1DCimMhQMabc' }), 1, 'an in-text cite in one commit does not cover a later uncited one');
  assert.equal(release(['c1'], () => { throw new Error('gh failed'); }), 1, 'failed lookup fails');
  assert.equal(release([], () => cite), 1, 'no commit found fails');
}
// The first merge after a release, with real git: a path-limited first-parent log leaves it out, which failed a cited edit.
{
  const dir = mkdtempSync(join(tmpdir(), 'approved-'));
  const run = (...x) => {
    const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'commit.gpgsign=false', ...x], { cwd: dir, encoding: 'utf8', windowsHide: true });
    assert.equal(r.status, 0, r.stderr);
    return r.stdout;
  };
  const file = 'web/prototype/x-PROTOTYPE.html';
  mkdirSync(join(dir, 'web/prototype'), { recursive: true });
  const put = (text, msg) => { writeFileSync(join(dir, file), text); run('add', '.'); run('commit', '-qm', msg); };
  run('init', '-q', '-b', 'develop');
  put('one', 'start');
  run('checkout', '-qb', 'promote');
  run('commit', '-qm', 'promotion', '--allow-empty');
  run('checkout', '-q', 'develop');
  run('checkout', '-qb', 'work');
  put('two', 'edit');
  run('checkout', '-q', 'develop');
  run('merge', '-q', '--no-ff', '-m', 'merge work', 'work');
  // the release tag sits on master's merge of the old develop tip
  run('checkout', '-qb', 'master', 'develop^1');
  run('merge', '-q', '--no-ff', '-m', 'release', 'promote');
  const judged = body => checkRelease({ base: 'master', head: 'develop', run, sourceOf: h => h, bodyOf: () => body }).length;
  assert.equal(judged('Owner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMabc'), 0, 'the cited first merge after a release passes');
  assert.equal(judged('no cite'), 1, 'and uncited it still fails');
  rmSync(dir, { recursive: true, force: true });
}
// --files-from-ref judges the files of that commit, and "could not read them" is exit 2, never the exit 1 of a broken chain
{
  const cli = (...x) => spawnSync(process.execPath, ['tools/requirements/check.mjs', '--rc', '9999', '--only', 'S0', ...x], { encoding: 'utf8', windowsHide: true });
  const head = spawnSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8', windowsHide: true }).stdout.trim();
  const r = cli('--ref', head, '--files-from-ref', head, '--scope', 'docs/requirements/rc-scope.json');
  assert.equal(r.status, 1, r.stderr); assert.match(r.stdout + r.stderr, /rc\.9999 scope check FAILED: 1 problem\(s\)/);
  for (const bad of [['--files-from-ref', 'not-a-sha'], ['--files-from-ref'], ['--files-from-ref', '0'.repeat(40)], ['--files-from-ref', head, '--scope', 'docs/no-such-file.json']]) {
    const b = cli(...bad); assert.equal(b.status, 2, bad.join(' ')); assert.match(b.stderr, /could not judge/);
  }
}
console.log('approved-edit check: ok');
