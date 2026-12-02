const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const test = require('node:test');
const ts = require('typescript');

// BL-815: what the "Sources traced" row says about a source that shows nothing, and the button that fixes it.
// The pure module is run; the Svelte files are read as text.

const root = path.resolve(__dirname, '..');
function loadTypeScript(relativePath) {
  const filename = path.join(root, relativePath);
  const source = fs.readFileSync(filename, 'utf8');
  const output = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true }
  }).outputText;
  const module = { exports: {} };
  const nodeRequire = createRequire(filename);
  const load = (request) => /^\.\.?\//.test(request) && fs.existsSync(path.join(path.dirname(filename), request + '.ts'))
    ? loadTypeScript(path.relative(root, path.join(path.dirname(filename), request + '.ts')))
    : nodeRequire(request);
  new Function('require', 'module', 'exports', output)(load, module, module.exports);
  return module.exports;
}
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');

const states = loadTypeScript('src/lib/tracing/sourceStates.ts');
const model = loadTypeScript('src/lib/tracing/model.ts');
const caseHomeCopy = loadTypeScript('src/lib/copy/caseHomeCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const ref = (sourceId, label) => ({ sourceId, label, kind: 'file', tagId: 0, importId: 0 });
const res = (sourceStates, labels = {}) => ({
  sources: Object.entries(labels).map(([id, label]) => ref(id, label)),
  auditSources: [],
  sourceStates
});

test('parseTracing keeps the states the server sends and drops the ones it cannot read', () => {
  const raw = {
    window: { start: '2026-11-25T00:00', end: '2026-11-26T00:00', axisStart: '2026-11-25T00:00:00Z', axisEnd: '2026-11-26T00:00:00Z', bucketSeconds: 60 },
    lanes: [], sources: [], auditSources: [], savedNotConnected: [], warnings: [],
    sourceStates: [
      { sourceId: 'tag_1', state: 'outside', importer: 'iis-w3c', files: 195, rows: 40, from: '2026-11-25T00:00:00Z', to: '2026-11-25T23:59:59Z' },
      { sourceId: 'tag_2', state: 'made-up' },
      { sourceId: 'tag_3', state: 'failed', reason: 'unknown-host', fileName: 'server_log.txt' },
      { state: 'failed' }
    ]
  };
  const out = model.parseTracing(raw);
  assert.deepEqual(out.sourceStates.map((s) => s.sourceId), ['tag_1', 'tag_3']);
  assert.equal(out.sourceStates[0].files, 195);
  assert.equal(out.sourceStates[1].fileName, 'server_log.txt');
});

test('an old server that sends no states gives no lines and no flags', () => {
  assert.deepEqual(states.stateLinesOf(res(undefined)), []);
  assert.deepEqual(states.flagsOf(res(undefined)), {});
});

test('outside the window: says imported, but none inside, and offers to move the window to the covered range', () => {
  const lines = states.stateLinesOf(res([
    { sourceId: 'a', state: 'outside', files: 195, from: '2026-11-25T00:00:00Z', to: '2026-11-25T23:59:59Z' }
  ], { a: 'IIS W3SVC2' }));
  assert.equal(lines.length, 1);
  assert.match(lines[0].text, /IIS W3SVC2: 195 files imported, but none inside this window\./);
  assert.equal(lines[0].action.kind, 'move');
  assert.match(lines[0].action.label, /^Move the window to /);
  assert.deepEqual(lines[0].action.range, { start: '2026-11-25T00:00', end: '2026-11-26T00:01' });
});

test('outside the window with no range known gives the line without a move button', () => {
  const lines = states.stateLinesOf(res([{ sourceId: 'a', state: 'outside', files: 1 }], { a: 'IIS' }));
  assert.equal(lines.length, 1);
  assert.equal(lines[0].action, undefined);
});

test('not imported: "Import now"; failed: the real reason, the file and "Try again"', () => {
  const lines = states.stateLinesOf(res([
    { sourceId: 'a', state: 'not-imported' },
    { sourceId: 'b', state: 'failed', reason: 'unknown-host', fileName: 'server_log.txt' }
  ], { a: 'MongoDB', b: 'Redis (server_log.txt)' }));
  const failed = lines.find((l) => l.state === 'failed');
  const notImported = lines.find((l) => l.state === 'not-imported');
  assert.equal(notImported.action.label, 'Import now');
  assert.equal(failed.action.label, 'Try again');
  assert.match(failed.text, /server_log\.txt/);
  assert.ok(failed.text.length > 'Redis (server_log.txt): the file server_log.txt was not added. '.length);
  assert.ok(lines.indexOf(failed) < lines.indexOf(notImported), 'failures come first');
});

test('sources in the same state share one line, and a long list is shortened', () => {
  const ids = ['a', 'b', 'c', 'd', 'e'];
  const labels = Object.fromEntries(ids.map((id) => [id, 'Source ' + id]));
  const lines = states.stateLinesOf(res(ids.map((sourceId) => ({ sourceId, state: 'not-imported' })), labels));
  assert.equal(lines.length, 1);
  assert.match(lines[0].text, /Source a, Source b, Source c and 2 more:/);
  assert.deepEqual(lines[0].ids, ids);
});

test('not read says why and has no button; a connection says it is live', () => {
  const lines = states.stateLinesOf(res([
    { sourceId: 'a', state: 'not-read' }, { sourceId: 'b', state: 'connection' }, { sourceId: 'c', state: 'in-window' }
  ], { a: 'Application', b: '192.168.4.2:6379', c: 'System' }));
  assert.deepEqual(lines.map((l) => l.state), ['not-read', 'connection']);
  assert.match(lines[0].text, /at most 8 sources/);
  assert.equal(lines[0].action, undefined);
});

test('read-only drops the buttons that change the case', () => {
  const lines = states.stateLinesOf(res([
    { sourceId: 'a', state: 'not-imported' }, { sourceId: 'b', state: 'failed', reason: 'unknown-host' },
    { sourceId: 'c', state: 'outside', from: '2026-11-25T00:00:00Z', to: '2026-11-25T01:00:00Z' }
  ], { a: 'A', b: 'B', c: 'C' }), true);
  assert.equal(lines.filter((l) => l.action).length, 0);
});

test('chip flags exist for every state that needs one and none for a source that is read', () => {
  const flags = states.flagsOf(res([
    { sourceId: 'a', state: 'in-window' }, { sourceId: 'b', state: 'outside' }, { sourceId: 'c', state: 'not-read' }
  ]));
  assert.deepEqual(flags, { b: 'none in this window', c: 'not read' });
});

test('every sentence on this row passes the copy rules', () => {
  assert.deepEqual(lintScreenStrings(states.sourceStateCopyEntries(), deck.terms), []);
});

test('the TraceSources row draws the state list, the action buttons and the chip words', () => {
  const src = read('src/components/TraceSources.svelte');
  assert.ok(src.includes('data-testid="source-states"'));
  assert.ok(src.includes('data-testid="state-action"'));
  assert.ok(src.includes('data-testid="chip-state"'));
  assert.ok(src.includes('{flags[chip.id] ?? SOURCES_TEXT.notImported}'));
});

test('TracingPaper moves the window and traces again, and opens the import popup for the file actions', () => {
  const src = read('src/components/TracingPaper.svelte');
  assert.ok(src.includes('withQuickRange(fields'));
  assert.ok(src.includes('stateLinesOf('));
  assert.ok(src.includes('openCaseImport();'));
});

test('the case home list says the reason of a failed import in words and that no copy of the file is kept', () => {
  assert.match(caseHomeCopy.retryWhyText({ kind: 'import', reason: 'unknown-host' }), /\S/);
  assert.equal(caseHomeCopy.retryWhyText({ kind: 'import', reason: 'no-such-reason-id' }), caseHomeCopy.CASE_HOME_TEXT.retryWhyFallback);
  assert.equal(caseHomeCopy.retryWhyText({ kind: 'tag', reason: 'x' }), '');
  assert.match(caseHomeCopy.CASE_HOME_TEXT.retryAddFileNote, /does not keep a copy/);
  const entries = ['retryAddFileNote', 'retryWhyFallback'].map((id) => ({ id: 'caseHome.' + id, text: caseHomeCopy.CASE_HOME_TEXT[id] }));
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
  const page = read('src/lib/components/CaseHome.svelte');
  assert.ok(page.includes('retryWhyText(item)'));
  assert.ok(page.includes('CASE_HOME_TEXT.retryAddFileNote'));
});
