import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { checkBuilt, judge, promisedTexts } from './markers-built.mjs';

const TEXT = 'No SQL Server is installed on this PC';
const git = (dir, ...args) => execFileSync('git', ['-c', 'user.email=t@example.com', '-c', 'user.name=t', '-c', 'commit.gpgsign=false', ...args], { cwd: dir, encoding: 'utf8' }).trim();

function repo(t, files) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'markers-built-test-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }));
  git(dir, 'init', '-q');
  return { dir, sha: commit(dir, files) };
}
function commit(dir, files) {
  for (const [rel, body] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, rel)), { recursive: true });
    fs.writeFileSync(path.join(dir, rel), typeof body === 'string' ? body : JSON.stringify(body));
  }
  git(dir, 'add', '-A');
  git(dir, 'commit', '-qm', 'x');
  return git(dir, 'rev-parse', 'HEAD');
}
const scope = (item) => ({ 'rc.106': { items: [{ id: 'BL-1350', kind: 'ui', markers: [TEXT], ...item }] } });
// Stands in for the compiler: a program is the text of its own folder, which is what "linked in" means here.
const fakeBuild = (tree, pkg, out) => fs.writeFileSync(out, `some program text\n${fs.readFileSync(path.join(tree, pkg, 'main.go'), 'utf8')}`);
const base = { 'cmd/audit-explorer/main.go': 'the app itself', 'cmd/unravis-blackbox/main.go': `const why = "${TEXT}"` };

test('rc.106: text that only the recorder holds is missing from the app, although a source file has it', (t) => {
  const r = repo(t, { ...base, 'docs/requirements/rc-scope.json': scope({}) });
  const got = checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: fakeBuild });
  assert.deepEqual(got.missing.map((m) => [m.id, m.program]), [['BL-1350', 'app']]);
});

test('the same text passes once the item says it belongs to the recorder', (t) => {
  const r = repo(t, { ...base, 'docs/requirements/rc-scope.json': scope({ artifact: 'blackbox' }) });
  assert.deepEqual(checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: fakeBuild }).missing, []);
});

test('the asked commit is judged, not the newer checkout', (t) => {
  const r = repo(t, { ...base, 'docs/requirements/rc-scope.json': scope({}) });
  commit(r.dir, { 'docs/requirements/rc-scope.json': scope({ artifact: 'blackbox' }), 'cmd/audit-explorer/main.go': TEXT });
  const got = checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: fakeBuild });
  assert.equal(got.sha, r.sha);
  assert.equal(got.missing.length, 1);
});

test('screen text waits for the web build of the promotion; a test file does not count as a screen', (t) => {
  const r = repo(t, { ...base, 'web/src/A.svelte': `<p>${TEXT}</p>`, 'docs/requirements/rc-scope.json': scope({}) });
  const got = checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: fakeBuild });
  assert.deepEqual([got.missing.length, got.later.length], [0, 1]);
  const notes = repo(t, { ...base, 'web/public/releases/notes.json': JSON.stringify({ text: TEXT }), 'docs/requirements/rc-scope.json': scope({}) });
  assert.equal(checkBuilt({ rc: 106, ref: notes.sha, root: notes.dir, build: fakeBuild }).later.length, 1);
  const only = repo(t, { ...base, 'web/src/a.test.ts': TEXT, 'web/src/tests/b.ts': TEXT, 'docs/requirements/rc-scope.json': scope({}) });
  assert.equal(checkBuilt({ rc: 106, ref: only.sha, root: only.dir, build: fakeBuild }).missing.length, 1);
});

test('a recorder text is never excused by a screen that shows it', () => {
  const texts = promisedTexts(scope({ artifact: 'blackbox' }), null, 106);
  assert.equal(judge(texts, { app: TEXT.toLowerCase(), blackbox: 'other' }, () => TEXT.toLowerCase()).missing.length, 1);
});

test('delivered text of earlier releases is checked too, and so is the text of a document item', () => {
  const texts = promisedTexts({ 'rc.106': { items: [{ id: 'BL-1', kind: 'doc', markers: ['x'] }] } }, { items: [{ id: 'BL-2', markers: ['Export bundle'] }] }, 106);
  assert.deepEqual(texts.map((x) => [x.rule, x.id]), [['S3', 'BL-1'], ['S8', 'BL-2']]);
  assert.throws(() => promisedTexts(scope({ artifact: 'recorder' }), null, 106), /unknown artifact/);
});

test('an item that names no text is refused, as the release refuses it; a document may name none', (t) => {
  const r = repo(t, { ...base, 'docs/requirements/rc-scope.json': { 'rc.106': { items: [{ id: 'BL-1', kind: 'ui', markers: [] }, { id: 'BL-2', kind: 'doc' }] } } });
  const got = checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: fakeBuild });
  assert.deepEqual(got.missing.map((m) => [m.id, m.marker]), [['BL-1', null]]);
});

test('recorder text that the app\'s own source also holds is refused, as the release refuses it; a test file does not count', (t) => {
  const files = { ...base, 'docs/requirements/rc-scope.json': scope({ artifact: 'blackbox' }) };
  const both = repo(t, { ...files, 'internal/server/a.go': `const a = "${TEXT}"` });
  assert.match(checkBuilt({ rc: 106, ref: both.sha, root: both.dir, build: fakeBuild }).missing[0].why, /app's source/);
  const only = repo(t, { ...files, 'internal/server/a_test.go': `const a = "${TEXT}"` });
  assert.deepEqual(checkBuilt({ rc: 106, ref: only.sha, root: only.dir, build: fakeBuild }).missing, []);
});

test('a check that cannot run exits 2 and says so, never 0', (t) => {
  const script = fileURLToPath(new URL('./markers-built.mjs', import.meta.url));
  const cli = (dir, ref) => spawnSync(process.execPath, [script, '--rc', '106', '--ref', ref, '--root', dir, '--json'], { encoding: 'utf8' });
  const none = repo(t, base);
  for (const [dir, ref] of [[none.dir, none.sha], [none.dir, 'no-such-commit']]) {
    const r = cli(dir, ref);
    assert.equal(r.status, 2, r.stderr);
    assert.match(r.stderr, /could not run/);
  }
  const r = repo(t, { ...base, 'docs/requirements/rc-scope.json': scope({}) });
  let tree = '';
  assert.throws(() => checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: (t0) => { tree = t0; throw new Error('go build did not finish in 900 s'); } }), /did not finish/);
  assert.throws(() => checkBuilt({ rc: 106, ref: r.sha, root: r.dir, build: (_t, _p, out) => fs.writeFileSync(out, '') }), /no readable text/);
  assert.equal(tree !== '' && !fs.existsSync(tree), true, 'the exported commit is removed after a failure');
});
