import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { checkSpec } from './spec-check.mjs';

const g = (d, ...a) => execFileSync('git', ['-C', d, ...a], { encoding: 'utf8' }).trim();
function fixture() {
  const d = mkdtempSync(join(tmpdir(), 'speccheck-'));
  g(d, 'init', '-q', '-b', 'develop'); g(d, 'config', 'user.email', 't@t'); g(d, 'config', 'user.name', 't'); g(d, 'config', 'commit.gpgsign', 'false');
  mkdirSync(join(d, 'web/src'), { recursive: true });
  writeFileSync(join(d, 'web/src/A.tsx'), 'a\n'); writeFileSync(join(d, 'web/src/B.tsx'), 'b\n');
  g(d, 'add', '-A'); g(d, 'commit', '-qm', 'base');
  return { d, sha: g(d, 'rev-parse', 'HEAD') };
}
const baseline = (sha, o = {}) => `# Baseline
Baseline commit: ${sha}
${o.scope ?? ''}
Backend: ${o.backend ?? 'yes'}

## Baseline verified
Render set: renders/2026-12-21-build-${sha.slice(0, 7)}

## Cited
- \`web/src/A.tsx:10\` the form

## Backend trace
${o.trace ?? '- POST /api/cases at web/src/A.tsx:42'}

## Unverified
${o.unverified ?? '- none'}

## Delta
| Change | Kind | Reason |
|---|---|---|
| Rename button | change | ${o.reason ?? 'plain words for new users'} |
`;
function spec(d, md, status = 'Status: draft-awaiting-approval') {
  const dir = join(d, 'docs/prototypes/x'); mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, 'BASELINE.md'), md); writeFileSync(join(dir, 'SPEC.md'), `# Spec\n${status}\n`);
  return dir;
}
const run = (d, dir) => checkSpec(dir, { ref: 'develop', repo: d });

test('accepts a properly verified fixture', () => { const { d, sha } = fixture(); assert.deepEqual(run(d, spec(d, baseline(sha))), []); });
test('accepts an empty trace when the journey lists Unverified items', () => {
  const { d, sha } = fixture();
  assert.deepEqual(run(d, spec(d, baseline(sha, { trace: '', unverified: '- POST /api/cases handler not read' }))), []);
});
test('rejects a stale baseline: a cited file changed after the baseline sha', () => {
  const { d, sha } = fixture();
  writeFileSync(join(d, 'web/src/A.tsx'), 'changed\n'); g(d, 'commit', '-qam', 'ui change');
  const errs = run(d, spec(d, baseline(sha)));
  assert.ok(errs.some((e) => /stale baseline/.test(e) && /web\/src\/A\.tsx/.test(e)), errs.join('|'));
});
test('a change to an uncited file does not make the baseline stale', () => {
  const { d, sha } = fixture();
  writeFileSync(join(d, 'web/src/B.tsx'), 'x\n'); g(d, 'commit', '-qam', 'other');
  assert.deepEqual(run(d, spec(d, baseline(sha))), []);
});
test('rejects a missing baseline sha', () => {
  const { d, sha } = fixture();
  assert.ok(run(d, spec(d, baseline(sha).replace(/^Baseline commit:.*$/m, ''))).some((e) => /Baseline commit/.test(e)));
});
test('rejects a baseline sha that is not on the ref', () => {
  const { d } = fixture(); g(d, 'checkout', '-q', '-b', 'side'); writeFileSync(join(d, 'web/src/B.tsx'), 'y\n'); g(d, 'commit', '-qam', 's');
  const side = g(d, 'rev-parse', 'HEAD'); g(d, 'checkout', '-q', 'develop');
  assert.ok(run(d, spec(d, baseline(side))).some((e) => /not on develop/.test(e)));
});
test('rejects an empty backend trace without an Unverified list', () => {
  const { d, sha } = fixture();
  const errs = run(d, spec(d, baseline(sha, { trace: '' }), 'Status: verified'));
  assert.ok(errs.some((e) => /Backend trace/.test(e)), errs.join('|'));
});
test('rejects an undeclared redesign, accepts a declared one', () => {
  const { d, sha } = fixture();
  assert.ok(run(d, spec(d, baseline(sha, { reason: '' }))).some((e) => /undeclared change/.test(e)));
  assert.ok(run(d, spec(d, baseline(sha, { scope: 'Scope: redesign' }))).some((e) => /owner approval/.test(e)));
  assert.deepEqual(run(d, spec(d, baseline(sha, { scope: 'Scope: redesign (owner approval cmsg_123)', reason: '' }))), []);
});
test('refuses approval until a Baseline verified section exists', () => {
  const { d, sha } = fixture();
  assert.ok(run(d, spec(d, baseline(sha).replace('## Baseline verified', '## Notes'))).some((e) => /Baseline verified/.test(e)));
});
