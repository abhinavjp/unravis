// Self-test of check-blackbox-matrix.mjs: each rule is killed by a mutant world built in a tiny temp git repo (no network).
import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, existsSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  collectNames, collectWriters, countLiteralLists, countWordLiterals, stringLiterals, isTrigger, reuseMapProblems, matrixMoveProblems,
  sentinelProblems, evaluate, normalizeConfig, ENFORCE_FROM,
} from './check-blackbox-matrix.mjs';

const SCRIPT = path.join(path.dirname(fileURLToPath(import.meta.url)), 'check-blackbox-matrix.mjs');
const BEFORE = '2026-12-15', AFTER = '2026-12-18';
const MATRIX = 'docs/blackbox/collection-matrix.json';
const CFG = 'docs/blackbox/matrix-rules.json';
const BASELINE = 'docs/blackbox/matrix-baseline.json';
const TRIGGERS = ['internal/blackbox/**', 'internal/bbsql/**', 'internal/ops/**', 'tools/salt/**', '!**/*_test.go'];
const matrix = (extra = {}) => ({ rows: [{ collection: 'alpha' }, { collection: 'beta' }, { group: 'gamma' }], ...extra });
const config = (over = {}) => ({ version: 1, matrix: MATRIX, nameKeys: ['collection', 'group'], lintRoots: ['internal', 'tools/salt'], lintExtensions: ['.go', '.mjs', '.ts'],
  skipTests: true, allowFiles: [], state: { words: [], allowPaths: [] }, triggers: TRIGGERS, sentinel: { test: null, file: null, writers: [] },
  reuseMapRequiredFrom: AFTER, baseline: BASELINE, ...over });
const LIST3 = 'package x\nvar names = []string{\n\t"alpha",\n\t"beta",\n\t"gamma",\n}\n';
const LIST2 = 'package x\nvar names = []string{\n\t"alpha",\n\t"beta",\n}\n';

const git = (cwd, ...a) => { const r = spawnSync('git', a, { cwd, encoding: 'utf8', windowsHide: true }); assert.equal(r.status, 0, r.stderr); return r.stdout.trim(); };
/** A temp repo with one commit of `files` ({path: text}); returns { dir, write(files), commit(msg), run(args) }. */
function repo(files = {}) {
  const dir = mkdtempSync(path.join(tmpdir(), 'bbm-'));
  git(dir, 'init', '-q', '-b', 'main');
  git(dir, 'config', 'user.email', 't@t'); git(dir, 'config', 'user.name', 't'); git(dir, 'config', 'commit.gpgsign', 'false');
  const write = (fs) => { for (const [f, t] of Object.entries(fs)) { mkdirSync(path.dirname(path.join(dir, f)), { recursive: true }); writeFileSync(path.join(dir, f), typeof t === 'string' ? t : JSON.stringify(t)); } };
  const commit = (m) => { git(dir, 'add', '-A'); git(dir, 'commit', '-q', '--allow-empty', '-m', m); return git(dir, 'rev-parse', 'HEAD'); };
  write(files); commit('base');
  const run = (args) => { const r = spawnSync(process.execPath, [SCRIPT, ...args], { cwd: dir, encoding: 'utf8', windowsHide: true }); return { code: r.status, out: r.stdout, err: r.stderr }; };
  return { dir, write, commit, run, cleanup: () => rmSync(dir, { recursive: true, force: true }) };
}
const line = (out, id) => out.split('\n').find((l) => l.startsWith(`${id}:`)) || '';
/** Base commit has `before`, then `after` is committed; returns the repo, run it with --base HEAD^1 --head HEAD. */
function change(before, after) { const r = repo(before); r.write(after); r.commit('change'); return r; }
const DIFF = ['--base', 'HEAD^1', '--head', 'HEAD'];

test('names come from every nameKeys value anywhere in the matrix, whatever the schema', () => {
  const names = collectNames({ a: { b: [{ collection: 'x', other: 'no' }, { deep: { group: 'y' } }] }, collection: 'z', group: 3 }, ['collection', 'group']);
  assert.deepEqual([...names].sort(), ['x', 'y', 'z']);
  assert.deepEqual([...collectWriters({ x: { writers: ['app log', { name: 'MCP' }] } })].sort(), ['MCP', 'app log']);
});

test('string literals: double, single and backtick; escapes stay inside', () => {
  assert.deepEqual(stringLiterals('a("x", \'y\', `z`, "q\\"r")'), ['x', 'y', 'z', 'q\\"r']);
});

test('R1 window: 3 distinct names within 8 lines is one list; 9 lines apart, repeats and unquoted names are not', () => {
  const names = new Set(['alpha', 'beta', 'gamma']);
  assert.equal(countLiteralLists(LIST3, names), 1);
  assert.equal(countLiteralLists(LIST2, names), 0);
  assert.equal(countLiteralLists('"alpha"\n"alpha"\n"alpha"\n"beta"\n', names), 0);
  assert.equal(countLiteralLists(`"alpha"\n"beta"\n${'\n'.repeat(7)}"gamma"\n`, names), 0);
  assert.equal(countLiteralLists(`"alpha"\n"beta"\n${'\n'.repeat(5)}"gamma"\n`, names), 1);
  assert.equal(countLiteralLists('alpha beta gamma\n// alpha, beta, gamma\n', names), 0);
  assert.equal(countLiteralLists(`${LIST3}${'\n'.repeat(20)}${LIST3}`, names), 2);
});

test('R1 in a repo: fails over an empty allowance, passes within the baseline, 2 names pass, tests and allowFiles are skipped, the matrix itself is not linted', () => {
  const files = { [MATRIX]: matrix(), [CFG]: config(), [BASELINE]: { version: 1, R1: {}, R2: {} }, 'internal/x/a.go': 'package x\n' };
  const r = repo(files);
  try {
    r.write({ 'internal/x/a.go': LIST3 }); r.commit('list');
    let res = r.run(['--full']);
    assert.equal(res.code, 1, res.out); assert.match(line(res.out, 'R1'), /FAIL/); assert.match(res.out, /internal\/x\/a\.go: 1 \(allowed 0\)/);
    r.write({ [BASELINE]: { version: 1, R1: { 'internal/x/a.go': 1 }, R2: {} } }); r.commit('baseline');
    res = r.run(['--full']); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R1'), 'R1: ok');
    r.write({ [BASELINE]: { version: 1, R1: {}, R2: {} }, 'internal/x/a.go': LIST2 }); r.commit('two');
    assert.equal(r.run(['--full']).code, 0);
    r.write({ 'internal/x/a_test.go': LIST3, 'internal/x/test-a.mjs': LIST3, 'internal/x/b.go': 'package x\n' }); r.commit('tests');
    assert.equal(r.run(['--full']).code, 0, 'test files are skipped');
    r.write({ [CFG]: config({ skipTests: false }) }); r.commit('lint tests');
    assert.equal(r.run(['--full']).code, 1, 'skipTests=false lints them');
    r.write({ [CFG]: config({ allowFiles: ['internal/x/a_test.go', 'internal/x/test-a.mjs'] }) }); r.commit('allow');
    assert.equal(r.run(['--full']).code, 0, 'allowFiles are skipped');
    r.write({ 'internal/x/c.go': LIST3, [CFG]: config({ allowFiles: ['internal/x/c.go'] }) }); r.commit('allowed list');
    assert.equal(r.run(['--full']).code, 0);
    r.write({ 'tools/other/d.go': LIST3, 'web/d.ts': LIST3 }); r.commit('outside lint roots');
    assert.equal(r.run(['--full']).code, 0, 'outside lintRoots is not linted');
  } finally { r.cleanup(); }
});

test('R1 ratchet: a new file with a list fails, a missing baseline is pending, diff mode lints changed files only, --ref reads the commit', () => {
  const r = repo({ [MATRIX]: matrix(), [CFG]: config(), 'internal/x/old.go': LIST3 });
  try {
    let res = r.run(['--full']); // no baseline file
    assert.equal(res.code, 0, res.out); assert.match(line(res.out, 'R1'), /pending .*--write-baseline/); assert.match(line(res.out, 'R1'), /now 1 in 1 file/);
    res = r.run(['--full', '--write-baseline']); assert.equal(res.code, 0, res.err);
    assert.deepEqual(JSON.parse(readFileSync(path.join(r.dir, BASELINE), 'utf8')), { version: 1, R1: { 'internal/x/old.go': 1 }, R2: {} });
    r.commit('arm');
    r.write({ 'internal/x/new.go': LIST3 }); const head = r.commit('new list');
    res = r.run([...DIFF]); assert.equal(res.code, 1, res.out); assert.match(res.out, /new\.go: 1 \(allowed 0\)/); assert.doesNotMatch(res.out, /old\.go/);
    r.write({ 'docs/readme.md': 'x' }); r.commit('docs only');
    res = r.run([...DIFF]); assert.equal(res.code, 0); assert.equal(line(res.out, 'R1'), 'R1: skipped (no relevant change)');
    assert.equal(r.run(['--full']).code, 1, 'full judges the whole tree');
    r.write({ 'internal/x/new.go': 'package x\n' }); // working tree is clean of the list, the commit is not
    assert.equal(r.run(['--full']).code, 0);
    assert.equal(r.run(['--full', '--ref', head]).code, 1, '--ref reads files at the commit');
  } finally { r.cleanup(); }
});

test('R2: pending with empty words; a state word as a whole literal fails outside allowPaths; baseline ratchet; tests and allowPaths pass', () => {
  const base = { [MATRIX]: matrix(), [BASELINE]: { version: 1, R1: {}, R2: {} }, 'internal/x/a.go': 'package x\n' };
  let r = repo({ ...base, [CFG]: config() });
  try { const res = r.run(['--full']); assert.equal(res.code, 0); assert.match(line(res.out, 'R2'), /pending \(state\.words is empty \(Phase 1 item 1 not landed\)\)/); } finally { r.cleanup(); }
  r = repo({ ...base, [CFG]: config({ state: { words: ['running', 'failed'], allowPaths: ['internal/state'] } }) });
  try {
    r.write({ 'internal/x/a.go': 'package x\nvar s = "running"\nvar t = "not running here"\n' }); r.commit('word');
    let res = r.run(['--full']); assert.equal(res.code, 1, res.out); assert.match(res.out, /internal\/x\/a\.go: 1 \(allowed 0\)/); assert.equal(line(res.out, 'R1'), 'R1: ok');
    r.write({ [BASELINE]: { version: 1, R1: {}, R2: { 'internal/x/a.go': 1 } } }); assert.equal(r.run(['--full']).code, 0, 'within the baseline');
    r.write({ [BASELINE]: { version: 1, R1: {}, R2: {} }, 'internal/x/a.go': 'package x\n', 'internal/state/s.go': 'package state\nvar s = "failed"\n', 'internal/x/a_test.go': 'var s = "failed"\n' });
    res = r.run(['--full']); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R2'), 'R2: ok');
  } finally { r.cleanup(); }
});

test('R3: a trigger without the matrix fails after the date, passes with the matrix or the escape line, warns before the date, pending without the matrix', () => {
  const before = { [MATRIX]: matrix(), [CFG]: config(), 'internal/bbsql/a.go': 'package bbsql\n' };
  const r = change(before, { 'internal/bbsql/a.go': 'package bbsql\n// changed\n' });
  try {
    const body = path.join(r.dir, 'body.md');
    writeFileSync(body, '## Reuse map\n- a\n- b\n- c\n');
    let res = r.run([...DIFF, '--pr-body-file', body, '--today', AFTER]);
    assert.equal(res.code, 1, res.out); assert.match(line(res.out, 'R3'), /FAIL/); assert.match(res.out, /internal\/bbsql\/a\.go changed but docs\/blackbox\/collection-matrix\.json did not/);
    res = r.run([...DIFF, '--pr-body-file', body, '--today', BEFORE]);
    assert.equal(res.code, 0, res.out); assert.match(line(res.out, 'R3'), /pending \(warn-only, fails from 2026-12-18/);
    writeFileSync(body, 'Matrix: unchanged, only a comment changed\n## Reuse map\n- a\n- b\n- c\n');
    res = r.run([...DIFF, '--pr-body-file', body, '--today', AFTER]); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R3'), 'R3: ok');
    writeFileSync(body, 'Matrix: unchanged, short\nReuse map: none, nothing to reuse here\n');
    res = r.run([...DIFF, '--pr-body-file', body, '--today', AFTER]); assert.equal(res.code, 1); assert.match(res.out, /reason of 12\+/);
    res = r.run([...DIFF, '--today', AFTER]); // no body file (pre-push): CI judges
    assert.equal(res.code, 0, res.out); assert.match(line(res.out, 'R3'), /pending \(no pull request body here/);
  } finally { r.cleanup(); }
  const m = change(before, { 'internal/bbsql/a.go': 'package bbsql\n// changed\n', [MATRIX]: matrix({ touched: true }) });
  try {
    writeFileSync(path.join(m.dir, 'body.md'), 'Reuse map: none, reuse is not relevant\n');
    const res = m.run([...DIFF, '--pr-body-file', path.join(m.dir, 'body.md'), '--today', AFTER]);
    assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R3'), 'R3: ok');
  } finally { m.cleanup(); }
  const n = change({ [CFG]: config(), 'internal/bbsql/a.go': 'package bbsql\n' }, { 'internal/bbsql/a.go': 'package bbsql\n// changed\n' }); // no matrix file
  try {
    const res = n.run([...DIFF, '--pr-body-file', path.join(n.dir, 'none.md'), '--today', AFTER]);
    assert.equal(line(res.out, 'R3'), 'R3: pending (docs/blackbox/collection-matrix.json does not exist yet)');
    assert.equal(line(res.out, 'R5').slice(0, 7), 'R5: FAI', 'R5 does not depend on the matrix');
  } finally { n.cleanup(); }
  const t = change(before, { 'internal/bbsql/a_test.go': 'package bbsql\n', 'docs/x.md': 'x' }); // a test file and a note are not triggers
  try { const res = t.run([...DIFF, '--pr-body-file', path.join(t.dir, 'none.md'), '--today', AFTER]); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R3'), 'R3: skipped (no relevant change)'); } finally { t.cleanup(); }
});

test('R3 pure: triggers use the impact glob dialect, "!" excludes, the enforce date is 2026-12-18', () => {
  assert.equal(ENFORCE_FROM, '2026-12-18');
  assert.equal(isTrigger('internal/blackbox/doctor/a.go', TRIGGERS), true);
  assert.equal(isTrigger('internal/blackbox/doctor/a_test.go', TRIGGERS), false);
  assert.equal(isTrigger('internal/bbsqlx/a.go', TRIGGERS), false);
  assert.equal(isTrigger('cmd/unravis-blackbox/main.go', ['cmd/unravis-blackbox/**']), true);
  assert.deepEqual(matrixMoveProblems({ changed: ['internal/ops/a.go', MATRIX], matrixPath: MATRIX, triggers: TRIGGERS, body: '' }), []);
  assert.equal(matrixMoveProblems({ changed: ['internal/ops/a.go'], matrixPath: MATRIX, triggers: TRIGGERS, body: '<!-- Matrix: unchanged, in a comment only -->' }).length, 1);
});

test('R4: pending when null; fails when the file, the test or a writer is missing; passes when all are present; the matrix writers must be listed', () => {
  const sentinel = { test: 'TestWriters', file: 'internal/x/sentinel_test.go', writers: ['app log', 'MCP'] };
  const full = 'func TestWriters(t *testing.T) { /* App Log */ _ = "mcp" }\n';
  let r = repo({ [MATRIX]: matrix(), [CFG]: config() });
  try { const res = r.run(['--full']); assert.equal(res.code, 0); assert.match(line(res.out, 'R4'), /^R4: pending \(sentinel\.test is null/); } finally { r.cleanup(); }
  r = repo({ [MATRIX]: matrix(), [CFG]: config({ sentinel }) });
  try {
    let res = r.run(['--full']); assert.equal(res.code, 1); assert.match(res.out, /sentinel\.file internal\/x\/sentinel_test\.go does not exist/);
    r.write({ 'internal/x/sentinel_test.go': 'func TestWriters(t *testing.T) { _ = "app log" }\n' }); r.commit('partial');
    res = r.run(['--full']); assert.equal(res.code, 1); assert.match(res.out, /does not mention the writer "MCP"/);
    r.write({ 'internal/x/sentinel_test.go': 'func Other(t *testing.T) { _ = "app log mcp" }\n' }); r.commit('wrong name');
    res = r.run(['--full']); assert.equal(res.code, 1); assert.match(res.out, /no "func TestWriters\("/);
    r.write({ 'internal/x/sentinel_test.go': full }); r.commit('all');
    res = r.run(['--full']); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R4'), 'R4: ok');
    r.write({ [MATRIX]: matrix({ writers: ['app log', 'MCP', 'new writer'] }) }); r.commit('matrix adds a writer');
    res = r.run(['--full']); assert.equal(res.code, 1); assert.match(res.out, /matrix lists the writer "new writer" but sentinel\.writers/);
  } finally { r.cleanup(); }
  assert.deepEqual(sentinelProblems({ sentinel, fileText: full, matrixWriters: new Set(['APP LOG']) }), []);
});

test('R5: no section fails after the date, 3 to 6 lines pass, 2 and 7 fail, comments do not count, "Reuse map: none, <reason>" passes, a non-trigger PR is skipped', () => {
  const changed = ['internal/ops/a.go'], p = (body) => reuseMapProblems({ changed, triggers: TRIGGERS, body });
  const n = (k) => `## Reuse map\n${Array.from({ length: k }, (_, i) => `- line ${i}`).join('\n')}\n`;
  assert.equal(p('').length, 1);
  assert.equal(p('## Parity\n- x\n').length, 1);
  assert.equal(p(n(2)).length, 1); assert.equal(p(n(7)).length, 1);
  for (const k of [3, 4, 6]) assert.deepEqual(p(n(k)), []);
  assert.equal(p(`## Reuse map\n<!-- a\nb\nc\nd -->\n- one\n- two\n`).length, 1, 'comment lines are removed');
  assert.deepEqual(p(`${n(3)}## Other\n- x\n- y\n- z\n- w\n- v\n- u\n- t\n`), [], 'the section ends at the next heading');
  assert.deepEqual(p('Reuse map: none, no collection code is touched'), []);
  assert.equal(p('Reuse map: none, short').length, 1);
  assert.deepEqual(reuseMapProblems({ changed: ['docs/a.md', 'internal/other/a.go'], triggers: TRIGGERS, body: '' }), []);
  const r = change({ [MATRIX]: matrix(), [CFG]: config(), 'internal/ops/a.go': 'package ops\n' }, { 'internal/ops/a.go': 'package ops\n// x\n', [MATRIX]: matrix({ t: 1 }) });
  try {
    const body = path.join(r.dir, 'body.md');
    writeFileSync(body, 'nothing here\n');
    let res = r.run([...DIFF, '--pr-body-file', body, '--today', AFTER]); assert.equal(res.code, 1); assert.match(line(res.out, 'R5'), /FAIL/);
    res = r.run([...DIFF, '--pr-body-file', body, '--today', BEFORE]); assert.equal(res.code, 0); assert.match(line(res.out, 'R5'), /pending \(warn-only, fails from 2026-12-18/);
    writeFileSync(body, n(3)); res = r.run([...DIFF, '--pr-body-file', body, '--today', AFTER]); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R5'), 'R5: ok');
  } finally { r.cleanup(); }
  const s = change({ [CFG]: config(), 'docs/a.md': 'a' }, { 'docs/a.md': 'b' });
  try { const res = s.run([...DIFF, '--pr-body-file', path.join(s.dir, 'x.md'), '--today', AFTER]); assert.equal(res.code, 0); assert.equal(line(res.out, 'R5'), 'R5: skipped (no relevant change)'); } finally { s.cleanup(); }
});

test('the CLI with no matrix, no baseline and an empty diff exits 0 with pending (today\'s develop), and prints a coverage map', () => {
  const r = repo({ [CFG]: config(), 'internal/x/a.go': LIST3 });
  try {
    for (const args of [['--base', 'HEAD', '--head', 'HEAD'], ['--full'], ['--full', '--ref', 'HEAD'], ['--base', 'HEAD', '--pr-body-file', 'missing.md', '--today', AFTER]]) {
      const res = r.run(args);
      assert.equal(res.code, 0, `${args.join(' ')}: ${res.out}${res.err}`);
      for (const id of ['R1', 'R2', 'R3', 'R4']) assert.match(line(res.out, id), /pending/, `${args.join(' ')} ${id}`);
      assert.match(res.out, /^coverage: R1 .*\| R5 .*$/m);
    }
    assert.equal(r.run(['--full', '--write-baseline']).code, 2, 'cannot arm a baseline without the matrix');
    assert.equal(existsSync(path.join(r.dir, BASELINE)), false);
  } finally { r.cleanup(); }
  const none = repo({ 'a.txt': 'x' }); // no config either: inert
  try { const res = none.run(['--full']); assert.equal(res.code, 0); assert.match(res.out, /pending \(no config\)/); } finally { none.cleanup(); }
});

test('usage and failures to run exit 2', () => {
  const r = repo({ [CFG]: config() });
  try {
    assert.equal(r.run([]).code, 2);
    assert.equal(r.run(['--base', 'nope']).code, 2);
    assert.equal(r.run(['--full', '--today', 'soon']).code, 2);
    r.write({ [CFG]: '{ not json' }); assert.equal(r.run(['--full']).code, 2);
    r.write({ [CFG]: config(), [MATRIX]: '{ not json' }); assert.equal(r.run(['--full']).code, 2);
  } finally { r.cleanup(); }
});

test('evaluate is pure over an in-memory reader and reads each file once', () => {
  const files = { [MATRIX]: JSON.stringify(matrix()), 'internal/x/a.go': LIST3, 'internal/x/b.go': LIST2 };
  const reads = [];
  const reader = { list: () => Object.keys(files), readMany: (ps) => new Map(ps.map((p) => { reads.push(p); return [p, files[p] ?? null]; })) };
  const res = evaluate({ cfg: normalizeConfig(config({ state: { words: ['alpha'], allowPaths: [] } })), reader, changed: null, body: null, today: AFTER, baseline: { R1: { 'internal/x/a.go': 1 }, R2: { 'internal/x/a.go': 1, 'internal/x/b.go': 1 } }, lintAll: true });
  assert.deepEqual(res.map((r) => r.status), ['ok', 'ok', 'skipped', 'pending', 'skipped']);
  for (const f of ['internal/x/a.go', 'internal/x/b.go']) assert.equal(reads.filter((p) => p === f).length, 1, `${f} read once`);
  assert.equal(countWordLiterals('"a" "b" x', new Set(['a', 'b'])), 2);
});
