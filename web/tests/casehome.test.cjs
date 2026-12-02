const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const test = require('node:test');
const ts = require('typescript');

// The case home page: the story built from what a case saved, its copy, and how the page is wired in.

const root = path.resolve(__dirname, '..');
const cache = new Map();
function loadTypeScript(relativePath) {
  const filename = path.join(root, relativePath);
  if (cache.has(filename)) return cache.get(filename).exports;
  const source = fs.readFileSync(filename, 'utf8');
  const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const module = { exports: {} };
  cache.set(filename, module);
  const nodeRequire = createRequire(filename);
  const load = (request) => {
    if (/^\.\.?\//.test(request)) {
      const plain = path.join(path.dirname(filename), request + '.ts');
      const store = path.join(path.dirname(filename), request + '.svelte.ts');
      if (fs.existsSync(plain)) return loadTypeScript(path.relative(root, plain));
      if (fs.existsSync(store)) return loadTypeScript(path.relative(root, store));
    }
    return nodeRequire(request);
  };
  new Function('require', 'module', 'exports', '$state', output)(load, module, module.exports, (value) => value);
  return module.exports;
}
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8');

const { buildStory, shortText } = loadTypeScript('src/lib/story.ts');
const copy = loadTypeScript('src/lib/copy/caseHomeCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const info = { id: 'a'.repeat(26), title: 'Slow checkout', created: '2026-10-24T09:00:00Z', bytes: 0, imports: 1 };
const file = (id, imported, extra = {}) => ({ id, importer: 'iis', fileName: id + '.log', sha256: '', bytes: 10, rows: 5, rejected: 0, hostLabel: '', tzRule: '', quality: null, knownGaps: [], imported, status: 'ok', supplied: {}, ...extra });
const run = (id, at, extra = {}) => ({ id, at, kind: 'sql', label: 'db1', status: 'ok', report: null, ...extra });
const theory = (id, createdAt, extra = {}) => ({ id, text: 'The pool ran dry', state: 'open', evidenceIds: [], notes: '', createdAt, updatedAt: createdAt, history: [], ...extra });

test('the story lists what happened, oldest first, whatever order it was read in', () => {
  const story = buildStory({
    info,
    imports: [file('f2', '2026-10-24T12:00:00Z'), file('f1', '2026-10-24T10:00:00Z')],
    health: [run(3, '2026-10-24T11:00:00Z')],
    theories: [theory('t1', '2026-10-24T13:00:00Z')]
  });
  assert.deepEqual(story.map((event) => event.id), ['case:' + info.id, 'file:f1', 'health:3', 'file:f2', 'theory:t1']);
});

test('equal times keep a steady order, and a time that cannot be read goes last', () => {
  const same = '2026-10-24T10:00:00Z';
  const story = buildStory({ info: { ...info, created: same }, imports: [file('f', same)], health: [run(1, same)], theories: [theory('t', same), theory('late', 'not a date')] });
  assert.deepEqual(story.map((event) => event.kind), ['case', 'file', 'health', 'theory', 'theory']);
  assert.equal(story[story.length - 1].id, 'theory:late');
});

test('a file that was read but not kept is a warning that carries the reason', () => {
  const [, kept] = buildStory({ info, imports: [file('x', '2026-10-24T10:00:00Z', { status: 'failed', reason: 'The file was empty.' })], health: [], theories: [] });
  assert.equal(kept.tone, 'warn');
  assert.equal(kept.detail, 'The file was empty.');
});

test('a health check shows its kind, and its tone follows the result', () => {
  const [, sql, mongo] = buildStory({ info, imports: [], health: [run(1, '2026-10-24T10:00:00Z', { status: 'bad' }), run(2, '2026-10-24T11:00:00Z', { kind: 'mongo', status: 'ok' })], theories: [] });
  assert.equal(sql.title, copy.CASE_HOME_TEXT.eventHealthSql);
  assert.equal(sql.tone, 'bad');
  assert.equal(mongo.title, copy.CASE_HOME_TEXT.eventHealthMongo);
  assert.equal(mongo.tone, 'ok');
});

test('a theory edited after it was written gets a second line; an untouched one does not', () => {
  const plain = buildStory({ info: null, imports: [], health: [], theories: [theory('a', '2026-10-24T10:00:00Z')] });
  assert.equal(plain.length, 1);
  const edited = buildStory({ info: null, imports: [], health: [], theories: [theory('a', '2026-10-24T10:00:00Z', { updatedAt: '2026-10-24T12:00:00Z', state: 'supported', history: [{ state: 'open', at: '2026-10-24T12:00:00Z', note: '' }] })] });
  assert.deepEqual(edited.map((event) => event.title), [copy.CASE_HOME_TEXT.eventTheoryAdded, copy.CASE_HOME_TEXT.eventTheoryChanged]);
});

test('an empty case has an empty story, and a missing case record adds no start line', () => {
  assert.deepEqual(buildStory({ info: null, imports: [], health: [], theories: [] }), []);
});

test('a long theory is cut at a word edge and a short one is untouched', () => {
  assert.equal(shortText('  one   two '), 'one two');
  const cut = shortText('word '.repeat(60), 40);
  assert.ok(cut.length <= 41 && cut.endsWith('…') && !cut.includes('  '));
});

test('the case home copy passes the screen-text rules', () => {
  assert.deepEqual(lintScreenStrings(copy.caseHomeCopyEntries(), deck.terms), []);
});

test('the case page is wired in: the screen, the header button and the health callback', () => {
  assert.match(read('src/App.svelte'), /app\.screen === 'case'[\s\S]{0,40}<CaseHome/);
  assert.match(read('src/components/AppHeader.svelte'), /openCaseHome/);
  assert.match(read('src/lib/components/HealthPanel.svelte'), /onRan\?\.\(\)/);
  const page = read('src/lib/components/CaseHome.svelte');
  assert.match(page, /buildStory\(/);
  assert.match(page, /openSidePanel\('ledger'\)/);
});

test('the back button name contains its visible text', () => {
  assert.ok(copy.CASE_HOME_TEXT.backLabel.includes(copy.CASE_HOME_TEXT.back));
});

test('the case home still treats a 409 from the shared theories as fine, and keeps its reads and its lock handling', () => {
  const page = read('src/lib/components/CaseHome.svelte');
  assert.match(page, /error instanceof ApiError && error\.status === 409/);
  assert.match(page, /isCaseLocked/);
  assert.match(page, /phase = 'locked'; return;/);
});

// W-34: an old case builds its helper indexes in the background, and the page says so until it stops.
test('a case that is preparing says so once, in plain words, and is read again until it stops', () => {
  const cases = loadTypeScript('src/lib/cases.ts');
  assert.equal(copy.CASE_HOME_TEXT.preparing, 'Preparing this case so its charts open quickly. This can take a few minutes for a large case.');
  assert.equal(cases.toCase({ id: 'a'.repeat(26), preparing: true }).preparing, true);
  for (const raw of [false, 'true', 1, null, undefined]) {
    assert.equal('preparing' in cases.toCase({ id: 'a'.repeat(26), preparing: raw }), false, 'only a real true counts: ' + String(raw));
  }
  assert.equal(cases.toView({ id: 'a'.repeat(26), preparing: true }).preparing, true);
  assert.ok(cases.PREPARING_POLL_MS >= 1000, 'the case is not read every moment');
  const page = read('src/lib/components/CaseHome.svelte');
  assert.match(page, /\{#if info\?\.preparing\}<p class="notice" role="status"[^>]*>\{preparingStalled \? CASE_HOME_TEXT\.preparingStalled : CASE_HOME_TEXT\.preparing\}<\/p>\{\/if\}/);
  assert.match(page, /pacedTimeout\(\(\) => \{ void rereadPreparing\(id\); \}, PREPARING_POLL_MS\)/);
  // The read that follows a preparing case reads the case only: it never sends the page back to its home or reloads the files.
  const fn = page.slice(page.indexOf('async function rereadPreparing'), page.indexOf('async function rereadPreparing') + 1100);
  assert.match(fn, /getCaseView\(id\)/);
  assert.doesNotMatch(fn, /\bload\(|loadPage\(|listImports\(|view = /);
  // It reads only while the page shows the case at its home, puts in only an answer that differs, and stops for a case that is gone or locked.
  assert.match(page, /phase !== 'ready' \|\| view !== 'home' \|\| !info\?\.preparing/);
  assert.match(fn, /sameRead\(info, fresh\)/);
  assert.match(fn, /preparingAfterError/);
});

test('a failed read of a preparing case stops for a case that is gone, locked or read-only here, and is tried again otherwise, a few times', () => {
  const cases = loadTypeScript('src/lib/cases.ts');
  const refusal = (status, reason) => new cases.CaseApiError('x', status, reason);
  assert.equal(cases.preparingAfterError(refusal(404, 'case-not-found'), 1), 'gone');
  assert.equal(cases.preparingAfterError(refusal(423, 'case-locked'), 1), 'locked');
  assert.equal(cases.preparingAfterError(refusal(403, 'untrusted-case'), 1), 'stop');
  assert.equal(cases.preparingAfterError(refusal(0, 'unreachable'), 1), 'again');
  assert.equal(cases.preparingAfterError(new Error('boom'), cases.JOB_MAX_UNREACHABLE - 1), 'again');
  assert.equal(cases.preparingAfterError(refusal(0, 'unreachable'), cases.JOB_MAX_UNREACHABLE), 'stop');
});

// BL-667: after the reads give up the note must stop claiming that the case is being prepared, and must say what to do.
test('a preparing case whose reads gave up says so, and goes back to the normal note when a read works again or the case is ready', () => {
  assert.match(copy.CASE_HOME_TEXT.preparingStalled, /Reload this page/);
  assert.notEqual(copy.CASE_HOME_TEXT.preparingStalled, copy.CASE_HOME_TEXT.preparing);
  const page = read('src/lib/components/CaseHome.svelte').replace(/\r\n/g, '\n');
  const fn = page.slice(page.indexOf('async function rereadPreparing'), page.indexOf('async function rereadPreparing') + 1300);
  assert.match(fn, /if \(next === 'stop'\) \{ preparingStalled = true; return; \}/);
  assert.match(fn, /preparingFailures = 0;\n\s+preparingStalled = false;/);
  assert.match(page, /\{ preparingFailures = 0; preparingStalled = false; return; \}/);
});
