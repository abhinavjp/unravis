import assert from 'node:assert/strict';
import { writeFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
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
console.log('requirements check: ok');
import { check as editCheck, checkRelease } from './check-approved-edits.mjs';
assert.equal(editCheck({ diff: 'docs/prototypes/contracts/blackbox-status.md\nsrc/x.go' , body: '' }).length, 1, 'contract edit with no cite fails');
assert.equal(editCheck({ diff: 'docs/prototypes/contracts/blackbox-status.md', body: 'x\nOwner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMabc\n' }).length, 0, 'cited edit passes');
assert.equal(editCheck({ diff: 'src/x.go', body: '' }).length, 0, 'unrelated files pass');
// Release range: every commit that changed the file must be cited by itself, in its added lines or in its own merged PR body.
{
  const release = (commits, bodyOf, added = {}) => checkRelease({ base: 'a', head: 'b', bodyOf, sourceOf: h => h,
    run: (cmd, ...a) => (cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html\nREADME.md' : cmd === 'log' ? commits.join('\n') : added[a[3]] ?? '+changed') }).length;
  const cite = 'Owner-Cite: cmsg_0154i2a1DFEjyop1DCimMhQMabc';
  assert.equal(release(['c1'], () => cite), 0, 'cited merge passes');
  const ranges = [];
  checkRelease({ base: 'a', head: 'promoted', repo: 'o/r', sourceOf: () => 'develop-tip', bodyOf: () => cite,
    run: (cmd, ...x) => { ranges.push(x.join(' ')); return cmd === '-c' ? 'web/prototype/x-PROTOTYPE.html' : 'c1'; } });
  assert.ok(ranges.filter(r => r.includes('a..')).every(r => r.includes('develop-tip')) && !ranges.some(r => r.includes('promoted')), 'a promotion is checked on the develop commit it promoted');
  assert.equal(release(['c1'], () => 'no cite'), 1, 'uncited merge fails');
  assert.equal(release(['c1', 'c2'], c => (c === 'c1' ? cite : '')), 1, 'one cited merge does not cover another');
  assert.equal(release(['c1'], () => ''), 1, 'direct push (no merged PR) fails');
  assert.equal(release(['c1'], () => '', { c1: '+<!-- cmsg_0154i2a1DFEjyop1DCimMhQMabc -->' }), 0, 'cite in the added lines passes');
  assert.equal(release(['c1', 'c2'], () => '', { c1: '+cmsg_0154i2a1DFEjyop1DCimMhQMabc' }), 1, 'an in-text cite in one commit does not cover a later uncited one');
  assert.equal(release(['c1'], () => { throw new Error('gh failed'); }), 1, 'failed lookup fails');
  assert.equal(release([], () => cite), 1, 'no commit found fails');
}
console.log('approved-edit check: ok');
