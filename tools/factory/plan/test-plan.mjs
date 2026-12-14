// Offline tests for lint.mjs and eval.mjs: fixture plans, temp git repos, injected command runners (no network).
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from '../git-test-helper.mjs';
import { evalTask } from './eval.mjs';
import { lint, loadPlan } from './lint.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const FIXTURE = join(here, 'fixtures', 'clean');
const dirs = [];
test.after(installGitIdentity());
test.after(() => { for (const d of dirs) rmSync(d, { recursive: true, force: true }); });

const tmp = (prefix) => { const d = mkdtempSync(join(tmpdir(), prefix)); dirs.push(d); return d; };
const read = (file) => readFileSync(file, 'utf8');
const sha = (text) => createHash('sha256').update(text).digest('hex');

// ---- lint helpers -------------------------------------------------------------------------
function planCopy() {
  const dir = tmp('plan-lint-');
  cpSync(FIXTURE, dir, { recursive: true });
  return dir;
}
const taskFile = (dir, name) => join(dir, 'phases', '00-demo', name);
function edit(file, from, to) {
  const text = read(file);
  assert.ok(text.includes(from), `fixture lacks ${from}`);
  writeFileSync(file, text.split(from).join(to));
}
const lintDir = (dir) => lint(loadPlan(dir));
const has = (result, needle) => result.errors.some((e) => e.includes(needle));

function mutateEval(file, fn) {
  const text = read(file);
  const m = /```json eval\n([\s\S]*?)\n```/.exec(text);
  const data = JSON.parse(m[1]);
  fn(data);
  writeFileSync(file, text.replace(m[0], () => `\`\`\`json eval\n${JSON.stringify(data, null, 2)}\n\`\`\``));
}

// ---- eval helpers -------------------------------------------------------------------------
const G = ['-c', 'user.name=plan-test', '-c', 'user.email=plan-test@example.invalid', '-c', 'commit.gpgsign=false'];
const git = (cwd, ...args) => execFileSync('git', [...G, ...args], { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
const TAP_OK = ['TAP version 13', 'ok 1 - case-a', '1..1'];
const runner = (lines = TAP_OK, status = 0) => () => ({ status, stdout: lines.join('\n'), stderr: '' });

// Builds a repo whose origin/develop is the commit holding the plan; the task's own work is added afterwards by the test.
// opts.mutate(taskId, evalData) edits eval blocks; opts.files adds files to the base commit; opts.progress overrides progress.md.
function makeRepo(opts = {}) {
  const dir = tmp('plan-eval-');
  cpSync(FIXTURE, join(dir, '.forge', 'demo'), { recursive: true });
  const phase = join(dir, '.forge', 'demo', 'phases', '00-demo');
  if (opts.mutate) for (const [name, fn] of Object.entries(opts.mutate)) mutateEval(join(phase, name), fn);
  if (opts.progress) writeFileSync(join(phase, 'progress.md'), opts.progress);
  const files = { 'tools/ci/tool-tests.txt': '# registry\nnode a.mjs\nnode b.mjs\n', 'src/a/one.txt': 'one\n', ...(opts.files ?? {}) };
  for (const [f, text] of Object.entries(files)) {
    if (text === null) continue;
    mkdirSync(dirname(join(dir, f)), { recursive: true });
    writeFileSync(join(dir, f), text);
  }
  git(dir, 'init', '-q');
  configureGitIdentity(dir);
  git(dir, 'add', '-A');
  git(dir, 'commit', '-q', '-m', 'base');
  git(dir, 'update-ref', 'refs/remotes/origin/develop', 'HEAD');
  return dir;
}
const put = (dir, file, text) => { mkdirSync(dirname(join(dir, file)), { recursive: true }); writeFileSync(join(dir, file), text); };
const commit = (dir, ...files) => { git(dir, 'add', '--', ...files); git(dir, 'commit', '-q', '-m', 'work'); };
const ev = (dir, id = 'TSK-00.3', extra = {}) => evalTask(id, { cwd: dir, root: '.forge/demo', run: runner(), ...extra });
const evHas = (r, needle) => r.errors.some((e) => e.includes(needle));
const THREE = 'src/c/three.txt';
const withWork = (opts = {}) => { const d = makeRepo(opts); put(d, THREE, 'three\n'); commit(d, THREE); return d; };
const t3 = (fn) => ({ '00.3-third.md': fn });

// ---- lint ---------------------------------------------------------------------------------
test('clean-plan-passes', () => {
  const clean = lintDir(FIXTURE);
  assert.deepEqual(clean.errors, []);
  assert.equal(clean.ok, true);
  assert.equal(clean.levels.get('TSK-00.2'), 2);
  // Eval side: a real command run, add-only change to a shared file, task files committed and tracked.
  const dir = makeRepo({ mutate: t3((d) => { d.commands = [{ run: 'node -e "console.log(\'ok 1 - case-a\')"', exit: 0, tapCases: ['case-a'] }]; }) });
  put(dir, THREE, 'three\n');
  put(dir, 'tools/ci/tool-tests.txt', `${read(join(dir, 'tools/ci/tool-tests.txt'))}node c.mjs\n`);
  commit(dir, THREE, 'tools/ci/tool-tests.txt');
  const r = evalTask('TSK-00.3', { cwd: dir, root: '.forge/demo' });
  assert.deepEqual(r.errors, []);
  assert.equal(r.verdict, 'PASS');
  assert.deepEqual(r.changed, ['src/c/three.txt', 'tools/ci/tool-tests.txt']);
});

test('cycle-detected', () => {
  const dir = planCopy();
  edit(taskFile(dir, '00.1-first.md'), '## Depends on\n- none', '## Depends on\n- TSK-00.2 (Second)');
  const r = lintDir(dir);
  assert.equal(r.ok, false);
  assert.ok(has(r, 'cycle detected'), r.errors.join('|'));
  assert.ok(has(r, 'TSK-00.1') && has(r, 'TSK-00.2'));
});

test('overlap-detected', () => {
  const dir = planCopy();
  edit(taskFile(dir, '00.3-third.md'), 'src/c/three.txt', 'src/a/one.txt');
  const r = lintDir(dir);
  assert.equal(r.ok, false);
  assert.ok(has(r, 'write scope overlap between unordered tasks TSK-00.1 and TSK-00.3'), r.errors.join('|'));
  // The ordered pair 00.1 -> 00.2 shares the same file and is not reported.
  assert.ok(!r.errors.some((e) => e.includes('TSK-00.1 and TSK-00.2')));
});

test('uncovered-req-detected', () => {
  const dir = planCopy();
  edit(join(dir, 'plan.md'), '| REQ-002 | TSK-00.2 |', '| REQ-002 | TSK-00.2 |\n| REQ-003 | TSK-00.1 |');
  const r = lintDir(dir);
  assert.equal(r.ok, false);
  assert.ok(has(r, 'REQ-003 is not covered by any task'), r.errors.join('|'));
});

test('empty-commands-rejected', () => {
  const dir = planCopy();
  mutateEval(taskFile(dir, '00.3-third.md'), (d) => { d.commands = []; });
  const r = lintDir(dir);
  assert.ok(has(r, 'TSK-00.3: missing Proof command'), r.errors.join('|'));
  // A json check alone is a valid proof.
  mutateEval(taskFile(dir, '00.3-third.md'), (d) => { d.jsonChecks = [{ file: 'a.json', path: 'x', exists: true }]; });
  assert.ok(!has(lintDir(dir), 'missing Proof command'));
  // A task with no eval block at all is rejected too.
  const bare = planCopy();
  edit(taskFile(bare, '00.3-third.md'), '```json eval', '```json other');
  assert.ok(has(lintDir(bare), 'TSK-00.3: missing eval block'));
});

test('self-recursive-command-rejected', () => {
  const dir = planCopy();
  mutateEval(taskFile(dir, '00.3-third.md'), (d) => { d.commands[0].run = 'node tools/factory/plan/eval.mjs TSK-00.3'; });
  const r = lintDir(dir);
  assert.ok(has(r, 'invokes eval.mjs'), r.errors.join('|'));
  // lint.mjs itself is an allowed command.
  mutateEval(taskFile(dir, '00.3-third.md'), (d) => { d.commands[0].run = 'node tools/factory/plan/lint.mjs .forge/x'; });
  assert.ok(!has(lintDir(dir), 'invokes eval.mjs'));
});

// ---- eval ---------------------------------------------------------------------------------
test('scope-violation-detected', () => {
  const dir = makeRepo();
  put(dir, THREE, 'three\n');
  put(dir, 'src/other/stray.txt', 'x\n');
  commit(dir, THREE, 'src/other/stray.txt');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'outside write scope: src/other/stray.txt'), r.errors.join('|'));
  assert.ok(!evHas(r, 'three.txt'));
});

test('scope-rename-out-of-scope-detected', () => {
  // A rename into the write scope still removes the old path, which is outside it.
  const dir = withWork();
  git(dir, 'mv', 'src/a/one.txt', 'src/c/one.txt');
  git(dir, 'commit', '-q', '-m', 'move');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'changed file outside write scope: src/a/one.txt'), r.errors.join('|'));
  // The same rename left staged and uncommitted is reported as dirty.
  const staged = withWork();
  git(staged, 'mv', 'src/a/one.txt', 'src/c/one.txt');
  const s = ev(staged);
  assert.ok(evHas(s, 'uncommitted change outside scope (dirty tree): src/a/one.txt'), s.errors.join('|'));
});

test('tap-case-missing-fails', () => {
  const dir = withWork();
  const r = ev(dir, 'TSK-00.3', { run: runner(['TAP version 13', 'ok 1 - other-case', '1..1']) });
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'case "case-a" did not print an ok line'), r.errors.join('|'));
  // Fuzzy matches do not count: a longer case name is a different case.
  const fuzzy = ev(dir, 'TSK-00.3', { run: runner(['ok 1 - case-a-extended']) });
  assert.equal(fuzzy.verdict, 'FAIL');
  // A wrong exit code fails even with all cases present.
  assert.ok(evHas(ev(dir, 'TSK-00.3', { run: runner(TAP_OK, 1) }), 'exited 1, expected 0'));
  assert.equal(ev(dir).verdict, 'PASS');
});

test('skip-directive-fails', () => {
  const dir = withWork();
  const r = ev(dir, 'TSK-00.3', { run: runner(['ok 1 - case-a # SKIP not now']) });
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'case "case-a" has a SKIP directive'), r.errors.join('|'));
});

test('todo-directive-fails', () => {
  const dir = withWork();
  const r = ev(dir, 'TSK-00.3', { run: runner(['ok 1 - case-a # TODO later']) });
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'case "case-a" has a TODO directive'), r.errors.join('|'));
});

test('not-ok-line-fails', () => {
  const dir = withWork();
  const r = ev(dir, 'TSK-00.3', { run: runner(['ok 1 - case-a', 'not ok 2 - broken']) });
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'TAP failure line: not ok 2 - broken'), r.errors.join('|'));
  assert.ok(!evHas(r, 'did not print'), 'the found case name alone must not mask the failure');
});

test('untracked-file-out-of-scope-fails', () => {
  const dir = withWork();
  put(dir, 'src/other/untracked.txt', 'x\n');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'untracked file outside scope: src/other/untracked.txt'), r.errors.join('|'));
  assert.ok(r.changed.includes('src/other/untracked.txt'));
});

test('dirty-tree-fails', () => {
  const dir = withWork();
  put(dir, 'src/a/one.txt', 'edited but not committed\n');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'dirty tree): src/a/one.txt'), r.errors.join('|'));
});

test('shared-file-removed-line-fails', () => {
  const dir = makeRepo();
  put(dir, THREE, 'three\n');
  put(dir, 'tools/ci/tool-tests.txt', '# registry\nnode b.mjs\nnode z.mjs\n');
  commit(dir, THREE, 'tools/ci/tool-tests.txt');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'shared file tools/ci/tool-tests.txt lost or changed 1 line(s)'), r.errors.join('|'));
});

test('own-scope-shared-file-exempt', () => {
  const opts = { mutate: t3((d) => { d.scope.write.push('tools/ci/tool-tests.txt'); }) };
  const dir = makeRepo(opts);
  put(dir, THREE, 'three\n');
  put(dir, 'tools/ci/tool-tests.txt', '# registry\nnode b.mjs\nnode z.mjs\n');
  commit(dir, THREE, 'tools/ci/tool-tests.txt');
  const r = ev(dir);
  assert.deepEqual(r.errors, []);
  assert.equal(r.verdict, 'PASS');
});

test('stale-base-fails-when-freshbase', () => {
  const dir = withWork({ mutate: t3((d) => { d.freshBase = true; }) });
  const base = git(dir, 'rev-parse', 'origin/develop');
  assert.equal(ev(dir, 'TSK-00.3', { base }).verdict, 'PASS');
  const moved = git(dir, 'commit-tree', '-p', base, '-m', 'develop moved', `${base}^{tree}`);
  git(dir, 'update-ref', 'refs/remotes/origin/develop', moved);
  const r = ev(dir, 'TSK-00.3', { base });
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'freshBase: origin/develop is not an ancestor of HEAD'), r.errors.join('|'));
});

test('dependency-not-accepted-fails', () => {
  const unticked = '# Progress\n\n- [ ] TSK-00.1 First\n- [ ] TSK-00.2 Second\n- [ ] TSK-00.3 Third\n';
  const dir = makeRepo({ progress: unticked, files: { 'src/a/one.txt': 'one\n' } });
  put(dir, 'src/a/one.txt', 'one\nmore\n');
  commit(dir, 'src/a/one.txt');
  let ran = false;
  const r = ev(dir, 'TSK-00.2', { run: () => { ran = true; return { status: 0, stdout: TAP_OK.join('\n'), stderr: '' }; } });
  assert.equal(r.verdict, 'REFUSED');
  assert.ok(evHas(r, 'TSK-00.1'), r.errors.join('|'));
  assert.equal(ran, false, 'no command may run for a refused task');
  // Ticked but the dependency's evidence file is missing.
  const missing = makeRepo({ files: { 'src/a/one.txt': null } });
  const m = ev(missing, 'TSK-00.2');
  assert.equal(m.verdict, 'REFUSED');
  assert.ok(evHas(m, 'dependency TSK-00.1: filesExist file src/a/one.txt is missing'), m.errors.join('|'));
});

test('json-check-fails', () => {
  const mutate = t3((d) => {
    d.scope.write.push('src/c/data.json');
    d.jsonChecks = [{ file: 'src/c/data.json', path: 'a.b', eq: 2 }, { file: 'src/c/data.json', path: 'list.0', in: ['x', 'y'] }, { file: 'src/c/data.json', path: 'n', gte: 5 }, { file: 'src/c/data.json', path: 'gone', exists: true }];
  });
  const dir = makeRepo({ mutate });
  put(dir, THREE, 'three\n');
  put(dir, 'src/c/data.json', JSON.stringify({ a: { b: 1 }, list: ['x'], n: 3 }));
  commit(dir, THREE, 'src/c/data.json');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'jsonCheck src/c/data.json a.b'), r.errors.join('|'));
  assert.ok(evHas(r, 'jsonCheck src/c/data.json n: 3 is not >= 5'));
  assert.ok(evHas(r, 'jsonCheck src/c/data.json gone: exists is false'));
  assert.ok(!evHas(r, 'list.0'), 'a satisfied in-check must not fail');
});

test('content-check-fails', () => {
  const mutate = t3((d) => { d.contentChecks = [{ file: THREE, regex: '^three$', min: 1 }, { file: THREE, regex: 'needle', min: 2 }]; });
  const dir = withWork({ mutate });
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, '/needle/: 0 match(es), need 2'), r.errors.join('|'));
  assert.equal(r.errors.filter((e) => e.startsWith('contentCheck')).length, 1);
});

test('glob-count-fails', () => {
  const mutate = t3((d) => { d.globCount = [{ glob: 'src/c/*.txt', min: 1 }, { glob: 'src/c/**/*.json', min: 2 }]; });
  const dir = withWork({ mutate });
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'globCount src/c/**/*.json: 0 file(s), need 2'), r.errors.join('|'));
  assert.equal(r.errors.filter((e) => e.startsWith('globCount')).length, 1);
});

test('untracked-evidence-file-fails', () => {
  const dir = makeRepo();
  put(dir, THREE, 'three\n');
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'filesExist: src/c/three.txt is untracked or ignored by git'), r.errors.join('|'));
  assert.deepEqual(r.hashes, {});
});

test('unregistered-test-file-fails', () => {
  const mutate = t3((d) => { d.commands = [{ run: 'node --test tools/x/test-new.mjs', exit: 0, tapCases: ['case-a'] }]; });
  const dir = withWork({ mutate });
  const r = ev(dir);
  assert.equal(r.verdict, 'FAIL');
  assert.ok(evHas(r, 'test file tools/x/test-new.mjs has no run line in tools/ci/tool-tests.txt'), r.errors.join('|'));
  put(dir, 'tools/ci/tool-tests.txt', `${read(join(dir, 'tools/ci/tool-tests.txt'))}node tools/x/test-new.mjs\n`);
  commit(dir, 'tools/ci/tool-tests.txt');
  assert.equal(ev(dir).verdict, 'PASS');
});

test('result-line-has-head-and-hashes', () => {
  const dir = withWork();
  const r = ev(dir);
  assert.equal(r.verdict, 'PASS', r.errors.join('|'));
  const head = git(dir, 'rev-parse', 'HEAD');
  const base = git(dir, 'rev-parse', 'origin/develop');
  assert.notEqual(head, base);
  assert.equal(r.head, head);
  assert.equal(r.base, base);
  assert.equal(r.resultLine, `EVAL TSK-00.3 HEAD=${head} BASE=${base} VERDICT=PASS ${THREE}=sha256:${sha('three\n')}`);
  // An explicit base is honoured and reported.
  assert.equal(ev(dir, 'TSK-00.3', { base: head }).base, head);
});
