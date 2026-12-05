// Self-test of tools/ci/check-button-coverage.mjs, then the real check against the real tree. Run: node tools/ci/test-button-coverage.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import {
  ALLOW_FILE, WATCHED, allowGrowth, allowProblems, checkCoverage, coverageOf, enumerateControls, enumerateControlsInSource, hookOf, listWatchedFiles,
  loadAllow, loadSpecs, main, mentionsHook, readAllow, scanTags, staleManifest,
} from './check-button-coverage.mjs';

const ctl = (src, file = 'web/src/components/X.svelte') => enumerateControlsInSource(file, src);
const spec = (text, file = 'tools/e2e/specs/a.spec.ts') => [{ file, text }];

// --- The scanner finds what a person can press, and nothing else.
{
  const src = `<script lang="ts">
  const a = 1 < 2; let s = '<button>not a control</button>';
</script>
<!-- <button>commented out</button> -->
<button type="button" data-testid="go" onclick={() => run('<b>')}>Go {name}</button>
<button class="x">Plain</button>
<a href="/x" data-act="open">Open</a>
<a name="anchor">not a link</a>
<div role="button" tabindex="0" onclick={x}>Div button</div>
<div onclick={y} data-act="y">Clickable div</div>
<div role="presentation" onclick={z}>backdrop</div>
<span role="tab" data-tab="one">Tab</span>
<input type="submit" value="Send" data-testid="send" />
<input type="text" />
<Fancy onclick={q} data-testid="fancy">Fancy</Fancy>
{#if a < b}<button data-testid="in-if" disabled={a > b}>If</button>{/if}
<style>.x > button { color: red }</style>`;
  const cs = ctl(src);
  assert.deepEqual(cs.map((c) => c.kind), ['button', 'button', 'link', 'onclick', 'onclick', 'role', 'input', 'onclick', 'button']);
  assert.deepEqual(cs.map((c) => c.hook && c.hook.id), ['data-testid=go', null, 'data-act=open', null, 'data-act=y', 'data-tab=one', 'data-testid=send', 'data-testid=fancy', 'data-testid=in-if']);
  assert.equal(cs[0].text, 'Go {name}');
  assert.equal(cs[0].line, 5);
  assert.equal(cs[1].name, 'components/X.svelte::button Plain');
}
// A repeat of an unaddressable control in one file gets #2.
{
  const cs = ctl('<button>Cancel</button>\n<button>Cancel</button>\n<button>Other</button>');
  assert.deepEqual(cs.map((c) => c.name), ['components/X.svelte::button Cancel', 'components/X.svelte::button Cancel #2', 'components/X.svelte::button Other']);
}
// Hooks: data-testid wins, state attributes are not hooks, a computed value gives the bare attribute.
{
  const t = (s) => hookOf(scanTags(s)[0]);
  assert.equal(t('<button data-tone="warn" data-check-fix>x</button>').id, 'data-check-fix');
  assert.equal(t('<button data-card-action={k} data-testid="t">x</button>').id, 'data-testid=t');
  assert.equal(t('<button data-card-action={k}>x</button>').id, 'data-card-action');
  assert.equal(t('<button data-card-action="a{k}">x</button>').id, 'data-card-action');
  assert.equal(t('<button data-tone="warn" data-tour="x">x</button>'), null);
  assert.equal(t('<button class="a">x</button>'), null);
}
// Expressions with braces, strings and arrows do not end the tag early.
{
  const cs = ctl(`<button onclick={() => { const o = { a: '>' }; go(o); }} data-testid="x" title="a > b">Hi</button><button data-testid="y">Y</button>`);
  assert.deepEqual(cs.map((c) => c.hook.id), ['data-testid=x', 'data-testid=y']);
  assert.equal(cs[0].text, 'Hi');
}

// --- Spec evidence.
const T = { id: 'data-testid=bb-go', attr: 'data-testid', value: 'bb-go' };
const B = { id: 'data-check-fix', attr: 'data-check-fix', value: null };
const V = { id: 'data-card-action=fix', attr: 'data-card-action', value: 'fix' };
assert.ok(mentionsHook("page.getByTestId('bb-go')", T));
assert.ok(!mentionsHook("page.getByTestId('bb-go-more')", T));
assert.ok(!mentionsHook("page.getByTestId('pre-bb-go')", T));
assert.ok(mentionsHook("locator('[data-check-fix]')", B));
assert.ok(mentionsHook('locator(\'[data-check-fix="sql"]\')', B));
assert.ok(!mentionsHook("locator('[data-check-fix-all]')", B));
assert.ok(mentionsHook('locator(\'[data-card-action="fix"]\')', V));
assert.ok(!mentionsHook("expect(text).toContain('fix')", V)); // a bare value is not the hook
assert.ok(mentionsHook('locator(`[data-card-action="${kind}"]`)', V)); // a template names every value
assert.ok(coverageOf(T, spec("await page.getByTestId('bb-go').click();\nawait expect(page.locator('#next')).toBeVisible();")));
assert.ok(coverageOf(T, spec("await page.getByTestId('bb-go').click(); await expect(x).toBeVisible();")), 'click and expect on one line');
assert.ok(coverageOf(T, spec("const b = page.getByTestId('bb-go');\nawait b.click();\nawait expect(page.locator('#next')).toBeVisible();")), 'the click may follow the mention');
assert.equal(coverageOf(T, spec("await page.getByTestId('bb-go').click();\nawait page.waitForTimeout(5);")), null, 'a click with no expect is not coverage');
assert.equal(coverageOf(T, spec("await expect(page.getByTestId('bb-go')).toBeVisible();")), null, 'looking at it is not clicking it');
assert.equal(coverageOf(T, spec(`await page.getByTestId('bb-go').click();\n${'\n'.repeat(30)}await expect(x).toBeVisible();`)), null, 'the expect must be near the click');
assert.equal(coverageOf(T, spec("await page.getByTestId('other').click();\nawait expect(x).toBeVisible();")), null);
// The manifest names a hook on purpose.
assert.deepEqual(coverageOf(B, spec('// covers: data-check-fix, data-testid=bb-go\n')).how, 'covers manifest');
assert.deepEqual(coverageOf(T, spec('// covers: data-testid=bb-go\n')).how, 'covers manifest');
assert.deepEqual(coverageOf(T, spec('// covers: bb-go\n')).how, 'covers manifest');
assert.equal(coverageOf(T, spec('// covers: bb-gone\n')), null);
// A manifest line that names a hook which no longer exists is reported.
assert.equal(staleManifest(ctl('<button data-testid="bb-go">x</button>'), spec('// covers: data-testid=bb-go, data-old-hook\n')).length, 1);

// --- The check: unaddressable and unclicked controls fail; the allow list excuses exactly what it names.
{
  const controls = ctl('<button data-testid="bb-go">Go</button>\n<button data-check-fix>Fix</button>\n<button>Bare</button>');
  const clicked = spec("await page.getByTestId('bb-go').click();\nawait expect(x).toBeVisible();");
  let r = checkCoverage(controls, clicked, { entries: [] });
  assert.deepEqual(r.failures.map((f) => f.hook), ['data-check-fix', 'components/X.svelte::button Bare']);
  assert.match(r.failures[0].problem, /no test clicks it/);
  assert.match(r.failures[1].problem, /unaddressable/);
  assert.equal(r.covered, 1);
  r = checkCoverage(controls, clicked, { entries: [{ hook: 'data-check-fix' }, { hook: 'components/X.svelte::button Bare' }] });
  assert.deepEqual(r.failures, []);
  assert.deepEqual(r.stale, []);
  // An entry for a control that is now clicked, or gone, is stale (reported, not a failure).
  r = checkCoverage(controls, clicked, { entries: [{ hook: 'data-check-fix' }, { hook: 'components/X.svelte::button Bare' }, { hook: 'data-testid=bb-go' }, { hook: 'data-gone' }] });
  assert.deepEqual(r.stale, ['data-testid=bb-go', 'data-gone']);
  // A hook shared by two controls is judged once.
  r = checkCoverage(ctl('<button data-k>A</button><button data-k>B</button>'), [], { entries: [{ hook: 'data-k' }] });
  assert.deepEqual(r.failures, []);
}

// --- The allow list: complete entries, no unknown backlog item, only shrinks.
const good = { hook: 'data-x', reason: 'no click test yet', backlogId: 'BBMX-1' };
assert.deepEqual(allowProblems({ entries: [good] }, new Set(['BBMX-1'])), []);
assert.equal(allowProblems({ entries: [{ ...good, reason: '' }] }).length, 1);
assert.equal(allowProblems({ entries: [{ ...good, backlogId: 'x' }] }).length, 1);
assert.equal(allowProblems({ entries: [good] }, new Set(['BL-1'])).length, 1);
assert.equal(allowProblems({ entries: [good, good] }).length, 1);
assert.equal(allowProblems({ entries: [{ reason: 'no click test yet', backlogId: 'BBMX-1' }] }).length, 1);
assert.deepEqual(allowGrowth({ entries: [good] }, { entries: [good] }), []);
assert.deepEqual(allowGrowth({ entries: [good, { ...good, hook: 'data-y' }] }, { entries: [good] }), []);
assert.deepEqual(allowGrowth({ entries: [good] }, { entries: [good, { ...good, hook: 'data-new' }] }), ['data-new']);
assert.deepEqual(readAllow('').entries, []);

// --- The whole thing in a temp git repo: --check-allow compares with the base ref.
{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'btn-cov-'));
  try {
    const sh = (...a) => { const r = spawnSync('git', a, { cwd: dir, encoding: 'utf8' }); assert.equal(r.status, 0, r.stderr); };
    fs.mkdirSync(path.join(dir, 'web/src/components'), { recursive: true });
    fs.mkdirSync(path.join(dir, 'tools/ci'), { recursive: true });
    fs.mkdirSync(path.join(dir, 'tools/e2e/specs'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'web/src/components/BlackboxA.svelte'), '<button data-testid="a-go">Go</button>\n<button>Bare</button>\n');
    const allowOf = (...hooks) => JSON.stringify({ schema: 1, entries: hooks.map((hook) => ({ hook, reason: 'no click test yet', backlogId: 'BBMX-1' })) });
    fs.writeFileSync(path.join(dir, ALLOW_FILE), allowOf('data-testid=a-go', 'components/BlackboxA.svelte::button Bare'));
    sh('init', '-q'); sh('add', '-A'); sh('-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-qm', 'base');
    const quiet = (fn) => { const log = console.log; const err = console.error; const warn = console.warn; console.log = console.error = console.warn = () => {}; try { return fn(); } finally { console.log = log; console.error = err; console.warn = warn; } };
    assert.equal(quiet(() => main([], dir)), 0, 'the starting list makes the check pass');
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 0, 'unchanged list');
    // A new button with no hook and no test: the check fails.
    fs.appendFileSync(path.join(dir, 'web/src/components/BlackboxA.svelte'), '<button>Brand new</button>\n');
    assert.equal(quiet(() => main([], dir)), 1, 'a new control with no hook fails');
    // Adding it to the allow list passes the check but the shrink-only rule fails.
    fs.writeFileSync(path.join(dir, ALLOW_FILE), allowOf('data-testid=a-go', 'components/BlackboxA.svelte::button Bare', 'components/BlackboxA.svelte::button Brand new'));
    assert.equal(quiet(() => main([], dir)), 0);
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 1, 'the allow list grew');
    process.env.BUTTON_GATE_CHANGE = '1';
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 0, 'the gate-change label lets it grow');
    delete process.env.BUTTON_GATE_CHANGE;
    // Clicking the control in a spec closes the gap; the entry becomes stale and may be pruned (shrinking is always allowed).
    fs.writeFileSync(path.join(dir, 'tools/e2e/specs/a.spec.ts'), "await page.getByTestId('a-go').click();\nawait expect(page.locator('#next')).toBeVisible();\n");
    assert.equal(quiet(() => main(['--prune-allow'], dir)), 0);
    assert.equal(loadAllow(dir).entries.length, 3 - 1);
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 1, 'the new entry is still growth');
    // The new button gets a hook and a click test, so its entry goes; the list is now smaller than the base.
    fs.writeFileSync(path.join(dir, ALLOW_FILE), allowOf('components/BlackboxA.svelte::button Bare'));
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 0, 'a smaller list passes');
    // Seeding refuses when a list exists, and a base with no list accepts the first one.
    assert.equal(quiet(() => main(['--seed-allow'], dir)), 1);
    fs.rmSync(path.join(dir, ALLOW_FILE));
    sh('add', '-A'); sh('-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-qm', 'no list');
    assert.equal(quiet(() => main(['--check-allow', '--base', 'HEAD'], dir)), 0);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

// --- The real tree: the watched folders exist, the allow list is complete and only needs what is still true, and the gate is green.
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
for (const w of WATCHED) {
  const files = listWatchedFiles(root, [w]);
  assert.ok(files.length > 0, `WATCHED entry ${w} matches no .svelte file`);
}
const controls = enumerateControls(root);
assert.ok(controls.length > 100, 'the watched folders list suspiciously few controls: ' + controls.length);
const allow = loadAllow(root);
assert.ok(allow, `${ALLOW_FILE} is missing`);
const backlogText = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8');
const backlogIds = new Set([...backlogText.matchAll(/^\s*- \[[ xX~]\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)/gm)].map((m) => m[1]));
assert.deepEqual(allowProblems(allow, backlogIds), []);
const real = checkCoverage(controls, loadSpecs(root), allow);
assert.deepEqual(real.failures.map((f) => `${f.file}:${f.line} ${f.hook}`), [], 'a control has no hook or no click test, and is not on the allow list');
assert.deepEqual(real.stale, [], 'allow entries that are no longer needed: run node tools/ci/check-button-coverage.mjs --prune-allow');
assert.deepEqual(staleManifest(controls, loadSpecs(root)), []);
console.log(`test-button-coverage ok (${controls.length} controls, ${real.covered} clicked by a spec, ${allow.entries.length} on the allow list)`);
