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
  sentinelProblems, evaluate, normalizeConfig, ENFORCE_FROM, parseInventory, crosswalkProblems, seedCrosswalk, inventoryTokens,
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
  assert.deepEqual(res.map((r) => r.status), ['ok', 'ok', 'skipped', 'pending', 'skipped', 'pending']);
  for (const f of ['internal/x/a.go', 'internal/x/b.go']) assert.equal(reads.filter((p) => p === f).length, 1, `${f} read once`);
  assert.equal(countWordLiterals('"a" "b" x', new Set(['a', 'b'])), 2);
});

// ---- R6 ----------------------------------------------------------------------------------------------------------------------------------
const INV = 'docs/blackbox/COLLECTIONS-STATUS.md';
const CW = 'docs/blackbox/inventory-crosswalk.json';
const inventoryText = (n = 3) => `# x\n| # | Collection | Source | What | Status | Why | Release | Evidence |\n|---|---|---|---|---|---|---|---|\n${
  Array.from({ length: n }, (_, i) => `| ${i + 1} | Row ${i + 1} \`${i === 1 ? 'b' : `id${i + 1}`}\` | S | w | DONE |  | rc | e |`).join('\n')}\n`;
const m6 = { rows: [{ id: 'catalogue:a', collection: 'catalogue:a', kind: 'catalogue', enabledBy: 'id1', legacyIds: ['old1'] }, { id: 'group:b', group: 'b', kind: 'group' },
  { id: 'sqlselector:s', kind: 'sqlselector' }] };
const goodCw = () => ({ version: 1, inventory: INV, unresolvedAllowed: 1, entries: {
  1: { name: 'Row 1', matrix: ['catalogue:a'] }, 2: { name: 'Row 2', matrix: ['group:b'] }, 3: { name: 'Row 3', unresolved: true } },
matrixOnly: { 'sqlselector:s': 'selector view: a named selection' } });
const judge = (cw, { inv = inventoryText(), matrix = m6 } = {}) => crosswalkProblems({ crosswalk: cw, inventory: parseInventory(inv), matrix });
const mutate = (f) => { const cw = goodCw(); f(cw); return cw; };

test('R6 parses the inventory table and reads tokens from the Collection cell', () => {
  const rows = parseInventory('| 7 | SQL waits (bb:waits) | SQL Server | x | DONE |  | rc | e |\n| 8 | Redis `redis.info` | Redis | x | PENDING | why | rc | e |\ntext | 9 | no\n');
  assert.deepEqual(rows.map((r) => [r.n, r.name, r.status]), [['7', 'SQL waits (bb:waits)', 'DONE'], ['8', 'Redis `redis.info`', 'PENDING']]);
  assert.deepEqual(inventoryTokens('SQL waits (bb:waits)'), ['bb:waits', 'waits']);
  assert.deepEqual(inventoryTokens('Redis `redis.info`'), ['redis.info']);
});

test('R6 a fully mapped world passes and prints the summary; unresolved at allowed passes, at allowed+1 fails', () => {
  const r = judge(goodCw());
  assert.deepEqual(r.problems, []);
  assert.equal(r.summary, 'inventory 3 = mapped 2 + grouped 0 + excluded 0 + unresolved 1; matrix 3 = referenced 2 + matrix-only 1');
  assert.deepEqual(r.unresolved, [{ n: '3', name: 'Row 3 `id3`', status: 'DONE' }]);
  assert.match(judge(mutate((c) => { c.entries[2] = { name: 'Row 2', unresolved: true }; })).problems.join('\n'), /2 unresolved entries, allowed 1/);
  const none = mutate((c) => { c.entries[3] = { name: 'Row 3', excluded: 'not a collection of its own' }; c.unresolvedAllowed = 0; });
  assert.deepEqual(judge(none).problems, []);
  assert.match(judge(mutate((c) => { c.entries[2] = { name: 'x', matrix: ['group:b', 'catalogue:a'] }; })).summary, /mapped 1 \+ grouped 1/);
});

test('R6 each FAIL condition fails in a mutant world', () => {
  const cases = [
    ['inventory row without an entry', (c) => { delete c.entries[2]; }, /row 2 .* has no entry/],
    ['entry with nothing', (c) => { c.entries[2] = { name: 'Row 2' }; }, /none of matrix, excluded or unresolved/],
    ['unknown matrix id', (c) => { c.entries[2] = { name: 'Row 2', matrix: ['group:nope'] }; }, /"group:nope" does not exist/],
    ['short excluded reason', (c) => { c.entries[3] = { name: 'Row 3', excluded: 'too short' }; }, /excluded reason needs 12/],
    ['stale entry', (c) => { c.entries[99] = { name: 'Gone', unresolved: true }; }, /entry "99" is not an inventory row/],
    ['unplaced matrix row', (c) => { delete c.matrixOnly['sqlselector:s']; }, /sqlselector:s is not referenced/],
    ['matrixOnly id unknown', (c) => { c.matrixOnly['nope:x'] = 'a long enough reason'; }, /matrixOnly id "nope:x" does not exist/],
    ['matrixOnly reason short', (c) => { c.matrixOnly['sqlselector:s'] = 'short'; }, /matrixOnly "sqlselector:s": the reason needs 12/],
  ];
  for (const [what, f, re] of cases) { const p = judge(mutate(f)).problems; assert.ok(p.some((x) => re.test(x)), `${what}: ${p.join(' | ')}`); }
  assert.ok(judge(mutate((c) => { c.entries[3] = { name: 'Row 3', excluded: 'abcdefghijkl' }; })).problems.every((x) => !/excluded/.test(x)), '12 chars is enough');
});

test('R6 seeding maps by id, collection, group, enabledBy, legacyIds and bb: tokens; selectors become matrix-only; nothing is overwritten', () => {
  const inv = parseInventory('| 1 | A `id1` | S | w | DONE |  | rc | e |\n| 2 | B (bb:b) | S | w | DONE |  | rc | e |\n| 3 | C `zzz` | S | w | PENDING | why | rc | e |\n| 4 | D `old1` | S | w | DONE |  | rc | e |\n');
  const cw = seedCrosswalk({ existing: null, inventoryPath: INV, inventory: inv, matrix: m6 });
  assert.deepEqual(cw.entries[1].matrix, ['catalogue:a']); assert.deepEqual(cw.entries[2].matrix, ['group:b']);
  assert.equal(cw.entries[3].unresolved, true); assert.deepEqual(cw.entries[4].matrix, ['catalogue:a']);
  assert.equal(cw.unresolvedAllowed, 1);
  assert.match(cw.matrixOnly['sqlselector:s'], /^selector view: a named selection of SQL kinds/);
  assert.deepEqual(Object.keys(cw.matrixOnly), ['sqlselector:s'], 'no reason is invented for other kinds');
  const mine = { version: 1, inventory: INV, unresolvedAllowed: 0, entries: { 3: { name: 'C', excluded: 'handled elsewhere entirely' }, 1: { name: 'A', matrix: ['group:b'] } }, matrixOnly: { 'sqlselector:s': 'my own reason here' } };
  const again = seedCrosswalk({ existing: mine, inventoryPath: INV, inventory: inv, matrix: m6 });
  assert.deepEqual(again.entries[3], mine.entries[3]); assert.deepEqual(again.entries[1], mine.entries[1]);
  assert.equal(again.matrixOnly['sqlselector:s'], 'my own reason here'); assert.equal(again.unresolvedAllowed, 0);
  assert.deepEqual(Object.keys(again.entries), ['1', '2', '3', '4']);
});

test('R6 in a repo: pending without the crosswalk, ok when mapped, FAIL on a new matrix row, --seed-crosswalk never overwrites, diff mode skips unrelated changes', () => {
  const base = { [MATRIX]: m6, [CFG]: config(), [INV]: inventoryText() };
  const r = repo(base);
  try {
    let res = r.run(['--full']); assert.equal(res.code, 0, res.out); assert.match(line(res.out, 'R6'), /pending \(.*inventory-crosswalk\.json does not exist yet\)/);
    assert.match(res.out, /coverage: .*R6 inventory crosswalk=pending/);
    res = r.run(['--seed-crosswalk']); assert.equal(res.code, 0, res.err);
    const cwPath = path.join(r.dir, CW), seeded = JSON.parse(readFileSync(cwPath, 'utf8'));
    assert.equal(seeded.unresolvedAllowed, 1); // row 3 has no matching token
    res = r.run(['--full']); assert.equal(res.code, 0, res.out); assert.equal(line(res.out, 'R6'), 'R6: ok');
    assert.match(res.out, /inventory 3 = mapped 2 \+ grouped 0 \+ excluded 0 \+ unresolved 1; matrix 3 = referenced 2 \+ matrix-only 1/);
    assert.match(res.out, /unresolved \(1\):\n {2}#3 Row 3 `id3` \[DONE\]/);
    r.commit('seeded');
    // a hand edit survives a second seed; a new matrix row and inventory row are then added/placed
    seeded.entries[3] = { name: 'Row 3', excluded: 'not a collection of its own' }; seeded.unresolvedAllowed = 0;
    writeFileSync(cwPath, JSON.stringify(seeded));
    r.write({ [INV]: inventoryText(4), [MATRIX]: { rows: [...m6.rows, { id: 'group:new', group: 'new', kind: 'group' }] } });
    res = r.run(['--seed-crosswalk']); assert.equal(res.code, 0, res.err);
    const after = JSON.parse(readFileSync(cwPath, 'utf8'));
    assert.deepEqual(after.entries[3], seeded.entries[3]); assert.equal(after.unresolvedAllowed, 0); assert.equal(after.entries[4].unresolved, true);
    res = r.run(['--full']); assert.equal(res.code, 1, res.out); assert.match(res.out, /matrix row group:new is not referenced/); assert.match(res.out, /1 unresolved entries, allowed 0/);
    r.commit('mutant');
    r.write({ 'docs/other.md': 'x' }); r.commit('unrelated');
    res = r.run([...DIFF]); assert.equal(line(res.out, 'R6'), 'R6: skipped (no relevant change)');
    r.write({ [INV]: inventoryText(4) + '\n' }); r.commit('inventory touched');
    res = r.run([...DIFF]); assert.equal(res.code, 1, res.out); assert.match(line(res.out, 'R6'), /FAIL/);
  } finally { r.cleanup(); }
});
