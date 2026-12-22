import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs';
import { createHash } from 'node:crypto';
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
const HTML = '<!doctype html><title>x</title><button data-primary>Go</button>\n';
const sha = (t) => createHash('sha256').update(t).digest('hex');
const STATES = ['Empty form', 'Error shown'];
const goodRow = (state, z, theme) => { const [w, h] = z.split('x').map(Number); return { state, width: w, height: h, theme, pageScrollX: false, pageScrollY: false, nestedScrollCount: 0, clipped: [], primaryFound: true, primaryVisible: true, navFound: true, navVisible: true, focusVisible: true, contrastFailures: 0, consoleErrors: 0, layoutShiftPx: 0, expandedPrimaryVisible: true }; };
const review = (kind, sha256, o = {}) => `Reviewer: ${kind}\nDate: 2026-12-21\nFindings: ${o.findings ?? 2}\nStatus: ${o.status ?? 'all fixed'}\nhtml-sha256: ${sha256}\n\n${o.items ?? '- [x] label too long, shortened\n- [x] focus ring missing, added'}\n`;
// ux: per-fixture overrides: skip (file names to leave out), mutate(rows), simulated, acceptance, changes
function spec(d, md, status = 'Status: draft-awaiting-approval', ux = {}) {
  const dir = join(d, 'docs/prototypes/x'); mkdirSync(join(dir, 'evidence'), { recursive: true });
  writeFileSync(join(dir, 'BASELINE.md'), md);
  const sim = ux.simulated ?? '- Verified: layout, keyboard, contrast in a real browser.\n- Simulated: the save call (no backend).';
  const acc = ux.acceptance ?? STATES.map((s) => `- ${s}: shows the next action and passes the viewport matrix`).join('\n');
  writeFileSync(join(dir, 'SPEC.md'), `# Spec\n${status}\nHTML: proto.html\n${ux.changes ? 'Changes existing screen: yes\n' : ''}\n## States\n${STATES.map((s) => `- ${s}`).join('\n')}\n\n## Simulated vs Verified\n${sim}\n\n## Acceptance tests\n${acc}\n`);
  const html = ux.html ?? HTML; writeFileSync(join(dir, 'proto.html'), html);
  const h = sha(html), skip = ux.skip || [];
  const w = (f, c) => { if (!skip.includes(f)) writeFileSync(join(dir, 'evidence', f), c); };
  let rows = STATES.flatMap((s) => ['1920x1080', '1536x864', '1366x768', '1280x720'].flatMap((z) => ['dark', 'light'].map((t) => goodRow(s, z, t))));
  if (ux.mutate) rows = ux.mutate(rows);
  w('viewports.json', JSON.stringify({ html: 'proto.html', htmlSha256: ux.vpHash ?? h, results: rows }));
  w('keyboard.json', JSON.stringify({ html: 'proto.html', htmlSha256: h, tabOrder: ['button \"Go\"'], focusReturn: [{ opener: 'Help', returned: true }] }));
  w('review-round-1-first-time.md', review('first-time user', h, ux.r1));
  w('review-round-2-adversarial.md', review('adversarial interaction', h, ux.r2));
  w('review-round-3-polish-accessibility.md', review('polish and accessibility', h));
  if (ux.changes) writeFileSync(join(dir, 'BEFORE-AFTER.md'), ux.changes === 'empty' ? '' : '# Before and after\n| Screen | Before | After |\n|---|---|---|\n| Create case | old.png | new.png |\n');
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

// ---- UX and responsiveness evidence (owner 2026-12-21) ----
const ux = (o, status) => { const { d, sha } = fixture(); return run(d, spec(d, baseline(sha), status, o)); };
const has = (errs, re) => assert.ok(errs.some((e) => re.test(e)), errs.join(' | '));
test('UX: accepts a complete evidence fixture', () => assert.deepEqual(ux({}), []));
test('UX: accepts a before/after file when the spec changes an existing screen', () => assert.deepEqual(ux({ changes: true }), []));
test('UX: rejects a missing viewport file', () => has(ux({ skip: ['viewports.json'] }), /missing evidence\/viewports\.json/));
test('UX: rejects a missing keyboard record', () => has(ux({ skip: ['keyboard.json'] }), /keyboard\.json/));
test('UX: rejects a viewport failure (primary action below the fold at 1280x720)', () => has(ux({ mutate: (r) => { r.find((x) => x.width === 1280 && x.theme === 'dark').primaryVisible = false; return r; } }), /primary action is not visible/));
test('UX: rejects page overflow, contrast, console error, clipping, nested scroll and no focus ring', () => {
  const e = ux({ mutate: (r) => { Object.assign(r[0], { pageScrollX: true, contrastFailures: 2, consoleErrors: 1, clipped: ['div.a'], nestedScrollCount: 2, focusVisible: false }); return r; } });
  for (const re of [/scrolls sideways/, /contrast failure/, /console error/, /clipped/, /nested scroll/, /focus ring/]) has(e, re);
});
test('UX: rejects a state that was not run at every size and theme', () => has(ux({ mutate: (r) => r.filter((x) => !(x.state === 'Error shown' && x.width === 1366)) }), /not run/));
test('UX: rejects stale evidence after the HTML changed', () => {
  const { d, sha } = fixture(); const dir = spec(d, baseline(sha));
  writeFileSync(join(dir, 'proto.html'), HTML + '<p>edited after the run</p>\n');
  has(run(d, dir), /stale evidence: viewports\.json/);
});
test('UX: rejects fewer than three review rounds', () => has(ux({ skip: ['review-round-3-polish-accessibility.md'] }), /missing evidence\/review-round-3/));
test('UX: rejects an open review item, accepts it only as a reasoned residual', () => {
  const open = { findings: 1, status: 'open items', items: '- [ ] dialog traps focus on Esc' };
  has(ux({ r2: open }), /open review item/);
  assert.deepEqual(ux({ r2: { findings: 1, status: 'open items', items: '- [ ] tooltip clips at 150% scaling. Accepted residual: cosmetic, tracked as BL-123' } }), []);
});
test('UX: rejects a findings count that does not match the listed items', () => has(ux({ r1: { findings: 5 } }), /header says 5 findings/));
test('UX: rejects an empty Simulated vs Verified section', () => has(ux({ simulated: '' }), /Simulated vs Verified/));
test('UX: rejects acceptance tests that skip a state', () => has(ux({ acceptance: '- Empty form: ok' }), /no line for state "Error shown"/));
test('UX: rejects a missing BEFORE-AFTER when an existing screen changes', () => has(ux({ changes: 'empty' }), /BEFORE-AFTER\.md/));
