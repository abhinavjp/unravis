// Offline test for check-routing.mjs: builds temp git repos and runs the CLI in them.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from './git-test-helper.mjs';
import { findWaiver, isProductFile } from './check-routing.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const script = resolve(here, 'check-routing.mjs');
const ROUTING = JSON.stringify({ enforceFrom: '2026-12-13', note: 'test' });
const dirs = [];
const restoreGitIdentity = installGitIdentity();

const git = (cwd, ...args) => {
  const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd, encoding: 'utf8' });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout;
};
const put = (cwd, file, text = 'x\n') => { mkdirSync(dirname(join(cwd, file)), { recursive: true }); writeFileSync(join(cwd, file), text); };

/** A repo on main with routing.json, then branch "feat/x" with `files` ({path: text}) committed using `message`. */
function repo({ files, message = 'change', routing = ROUTING }) {
  const cwd = mkdtempSync(join(tmpdir(), 'routing-'));
  dirs.push(cwd);
  git(cwd, 'init', '-q', '-b', 'main');
  configureGitIdentity(cwd);
  if (routing !== null) put(cwd, 'tools/factory/routing.json', routing);
  put(cwd, 'README.md');
  git(cwd, 'add', '-A'); git(cwd, 'commit', '-q', '-m', 'base');
  git(cwd, 'checkout', '-q', '-b', 'feat/x');
  for (const [p, t] of Object.entries(files)) put(cwd, p, t);
  git(cwd, 'add', '-A'); git(cwd, 'commit', '-q', '-m', message);
  return cwd;
}
const run = (cwd, ...args) => {
  const r = spawnSync('node', [script, '--base', 'main', ...args], { cwd, encoding: 'utf8' });
  return { code: r.status, out: r.stdout + r.stderr };
};
const state = (stage, links) => JSON.stringify({ schema: 1, item: 'it', title: 't', stage, ...(links ? { links } : {}) });
const PRODUCT = { 'web/src/App.svelte': 'a\n' };
const BEFORE = ['--today', '2026-12-12'];
const ON = ['--today', '2026-12-13'];

// Pure functions.
assert(isProductFile('web/src/a/B.svelte') && isProductFile('web/src/x.ts') && isProductFile('internal/s/s.go') && isProductFile('cmd/u/main.go') && isProductFile('desktop/app/a.go'));
for (const f of ['internal/s/s_test.go', 'web/src/x.test.ts', 'web/src/x.spec.ts', 'web/src/t.d.ts', 'internal/s/testdata/a.go', 'web/src/fixtures/a.ts', 'web/src/__tests__/a.ts', 'docs/a.md', 'web/src/a.css', 'tools/x.mjs']) assert(!isProductFile(f), f);
assert.equal(findWaiver('x\nno-factory: a long enough reason'), 'a long enough reason');
assert.equal(findWaiver('no-factory: short'), null);
assert.equal(findWaiver('see no-factory: a long enough reason'), null);

let r;
// No product change.
r = run(repo({ files: { 'docs/a.md': 'x' } }), ...ON);
assert.equal(r.code, 0); assert.match(r.out, /routing: no product code changed/);

// Product change, no state: warn before, fail on the day.
let c = repo({ files: PRODUCT });
r = run(c, ...BEFORE);
assert.equal(r.code, 0); assert.match(r.out, /^WARN routing: /m); assert.match(r.out, /factory\.mjs start <item> --title "\.\.\." --stage implement --branch feat\/x/); assert.match(r.out, /no-factory:/);
r = run(c, ...ON);
assert.equal(r.code, 1); assert.match(r.out, /^FAIL routing: /m);
r = run(c, '--today', '2027-01-01');
assert.equal(r.code, 1);

// State linked by branch / by pr / touched in the diff.
r = run(repo({ files: { ...PRODUCT, '.forge/it/state.json': state('implement', { branch: 'feat/x' }) } }), '--branch', 'feat/x', ...ON);
assert.equal(r.code, 0); assert.match(r.out, /routing ok: it \(implement\)/);
r = run(repo({ files: { ...PRODUCT, '.forge/it/state.json': state('review', { pr: 42 }) } }), '--branch', 'other', '--pr', '42', ...ON);
assert.equal(r.code, 0); assert.match(r.out, /routing ok: it \(review\)/);
r = run(repo({ files: { ...PRODUCT, '.forge/it/state.json': state('merge') } }), '--branch', 'other', ...ON);
assert.equal(r.code, 0); assert.match(r.out, /routing ok: it \(merge\)/);
// A state file for a different branch/pr that is not in the diff does not route.
c = repo({ files: PRODUCT });
put(c, '.forge/it/state.json', state('done', { branch: 'other', pr: 7 }));
r = run(c, '--branch', 'feat/x', '--pr', '8', ...ON);
assert.equal(r.code, 1);

// Stage plan is not enough.
r = run(repo({ files: { ...PRODUCT, '.forge/it/state.json': state('plan', { branch: 'feat/x' }) } }), '--branch', 'feat/x', ...ON);
assert.equal(r.code, 1); assert.match(r.out, /FAIL routing/);

// Waivers.
c = repo({ files: PRODUCT });
const bodyFile = join(c, '..', `body-${Date.now()}.md`);
writeFileSync(bodyFile, '## What\nx\n\nno-factory: hotfix for the release build\n');
r = run(c, '--pr-body-file', bodyFile, ...ON);
assert.equal(r.code, 0); assert.match(r.out, /routing ok: waived \(hotfix for the release build\)/);
writeFileSync(bodyFile, 'no-factory: too short\n');
r = run(c, '--pr-body-file', bodyFile, ...ON);
assert.equal(r.code, 1);
rmSync(bodyFile);
r = run(repo({ files: PRODUCT, message: 'fix\n\nno-factory: emergency revert of a bad merge' }), ...ON);
assert.equal(r.code, 0); assert.match(r.out, /waived \(emergency revert/);
r = run(repo({ files: PRODUCT, message: 'fix\n\nno-factory: short' }), ...ON);
assert.equal(r.code, 1);

// Tests and fixtures are not product code.
r = run(repo({ files: { 'internal/a/a_test.go': 'x', 'web/src/a.test.ts': 'x', 'web/src/b.spec.ts': 'x', 'web/src/t.d.ts': 'x', 'internal/a/testdata/x.go': 'x', 'web/src/fixtures/f.ts': 'x', 'web/src/__tests__/g.ts': 'x' } }), ...ON);
assert.equal(r.code, 0); assert.match(r.out, /no product code changed/);

// An unparsable state file is ignored and mentioned.
r = run(repo({ files: { ...PRODUCT, '.forge/bad/state.json': '{nope' } }), '--branch', 'feat/x', ...ON);
assert.equal(r.code, 1); assert.match(r.out, /\.forge\/bad\/state\.json does not parse/);

// routing.json missing or invalid => 2.
r = run(repo({ files: PRODUCT, routing: null }), ...ON);
assert.equal(r.code, 2);
r = run(repo({ files: PRODUCT, routing: '{"enforceFrom":"soon"}' }), ...ON);
assert.equal(r.code, 2);

// --auto-start: turns a violation into exit 0 with auto-start message, no file written
c = repo({ files: PRODUCT });
r = run(c, '--auto-start', ...ON);
assert.equal(r.code, 0, `--auto-start should exit 0, got ${r.code}: ${r.out}`);
assert.match(r.out, /routing ok: auto-started x in CI \(no state file written\)/);
// Verify no .forge directory was created
assert.equal(existsSync(join(c, '.forge')), false, '--auto-start should not create .forge directory');

// --auto-start with existing state: should still pass (routed case unchanged)
r = run(repo({ files: { ...PRODUCT, '.forge/it/state.json': state('implement', { branch: 'feat/x' }) } }), '--branch', 'feat/x', '--auto-start', ...ON);
assert.equal(r.code, 0);
assert.match(r.out, /routing ok: it \(implement\)/);

// --auto-start with waiver: should still pass (waived case unchanged)
c = repo({ files: PRODUCT });
const bodyFile2 = join(c, '..', `body2-${Date.now()}.md`);
writeFileSync(bodyFile2, 'no-factory: emergency fix for production\n');
r = run(c, '--pr-body-file', bodyFile2, '--auto-start', ...ON);
assert.equal(r.code, 0);
assert.match(r.out, /routing ok: waived/);
rmSync(bodyFile2);

// --auto-start with no product code: should still pass (none case unchanged)
r = run(repo({ files: { 'docs/a.md': 'x' } }), '--auto-start', ...ON);
assert.equal(r.code, 0);
assert.match(r.out, /routing: no product code changed/);

// --auto-start before enforceFrom: also passes with the auto-start message
c = repo({ files: PRODUCT });
r = run(c, '--auto-start', ...BEFORE);
assert.equal(r.code, 0);
assert.match(r.out, /routing ok: auto-started/);

// --auto-start where pickItemName throws: keeps exit 1 (violation behaviour). Runs a COPY of the script next to a throwing stub, never the real files.
{
  const copy = mkdtempSync(join(tmpdir(), 'routing-throw-'));
  try {
    writeFileSync(join(copy, 'check-routing.mjs'), readFileSync(script, 'utf8'));
    writeFileSync(join(copy, 'auto-start.mjs'), "export function pickItemName() { throw new Error('forced throw for test'); }\n");
    c = repo({ files: PRODUCT });
    const t = spawnSync('node', [join(copy, 'check-routing.mjs'), '--base', 'main', '--auto-start', ...ON], { cwd: c, encoding: 'utf8' });
    assert.equal(t.status, 1, '--auto-start with a throwing pickItemName should exit 1: ' + t.stdout + t.stderr);
    assert.match(t.stdout, /FAIL routing:/);
  } finally { rmSync(copy, { recursive: true, force: true }); }
}

for (const d of dirs) rmSync(d, { recursive: true, force: true });
restoreGitIdentity();
console.log('test-routing ok');
