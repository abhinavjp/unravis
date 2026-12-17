const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const ts = require('typescript');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// W-32 (RV-SRV-10): the words for a reopen that was saved but whose case could not be opened. W-19 (RV-UI-9): the Connections drawer tabs for a screen reader.
// There is no DOM here: the copy is a plain module, and the component is read as source, with its key handler run against stand-in tab elements.

const root = path.join(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');

test('W-32: the reopened-not-opened reason has plain words that say what happened and what to do', () => {
  const copy = loadTypeScript('src/lib/copy/importCopy.ts');
  const text = copy.errorText({ status: 500, reason: 'reopened-not-opened', message: 'SENTINEL-server-text' });
  assert.equal(text, copy.REASON_TEXT['reopened-not-opened']);
  assert.ok(!text.includes('SENTINEL'), 'the server text is not shown raw');
  assert.match(text, /open again/, 'says the reopen happened');
  assert.match(text, /could not be loaded/, 'says the page did not load');
  assert.match(text, /All cases/, 'says where to go');
  assert.notEqual(text, copy.errorText({ status: 500, reason: 'store-error', message: '' }), 'it is not the generic store words');
});

test('W-32: the page and the server use the same words, and the screen puts them in the alert under the Reopen button', () => {
  const copy = loadTypeScript('src/lib/copy/importCopy.ts');
  const go = fs.readFileSync(path.join(root, '..', 'internal/server/case_lifecycle.go'), 'utf8').replace(/\r\n/g, '\n');
  assert.match(go, /reopenedNotOpenedReason = "reopened-not-opened"/);
  const serverText = /reopenedNotOpenedText\s*=\s*"([^"]+)"/.exec(go)[1];
  assert.equal(serverText, copy.REASON_TEXT['reopened-not-opened']);
  const home = read('src/lib/components/CaseHome.svelte');
  assert.match(home, /lifeProblem = error instanceof Error && 'status' in error \? errorText\(error as never\)/);
});

test('W-19: the Connections drawer tabs carry tab roles, a selected state and one tab stop', () => {
  const src = read('src/components/ConnectionsDrawer.svelte');
  assert.match(src, /<div class="connection-tabs" role="tablist" aria-label="Connections"[^>]*onkeydown=\{onTabKeys\}>/);
  for (const id of ['saved', 'new']) {
    const expected = '<button type="button" role="tab" id="connections-tab-' + id + '" aria-selected={panels.connectionTab === \'' + id + '\'} aria-controls="connections-panel-' + id + '" tabindex={panels.connectionTab === \'' + id + '\' ? 0 : -1}';
    assert.ok(src.includes(expected), id + ' tab');
  }
  // Each panel names its tab. One plain wrapper holds the form (or the demo note), so the form keeps its own role and no style changes.
  assert.match(src, /class="saved-connections-panel" role="tabpanel" id="connections-panel-saved" aria-labelledby="connections-tab-saved"/);
  assert.match(src, /\{:else\}\s*<div role="tabpanel" id="connections-panel-new" aria-labelledby="connections-tab-new">\s*\{#if !app\.info\?\.demo \|\| panels\.connectionStacked\}\s*<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->\s*<div class="source-form" role="group" aria-label="New connection" onkeydown=\{onFormKeys\}>/);
  assert.equal((src.match(/role="tabpanel"/g) ?? []).length, 2, 'one panel per tab');
  // Nothing visual moved: the classes and the click handlers are the ones the page had.
  assert.match(src, /class:active=\{panels\.connectionTab === 'saved'\}[^>]*onclick=\{\(\) => panels\.connectionTab = 'saved'\}>Saved connections<\/button>/);
  assert.match(src, /class:active=\{panels\.connectionTab === 'new'\}[^>]*onclick=\{startNewConnection\}>New connection<\/button>/);
});

function keyHandler() {
  const src = read('src/components/ConnectionsDrawer.svelte');
  const start = src.indexOf('function onTabKeys');
  const end = src.indexOf('\n  }\n', start) + 4;
  const js = ts.transpileModule(src.slice(start, end), { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
  return js;
}

function run(key, focusedIndex, disabled = []) {
  const focused = [];
  const tabs = ['saved', 'new'].map((name, i) => ({ name, disabled: disabled.includes(i), focus() { focused.push(name); } }));
  const available = tabs.filter(t => !t.disabled);
  const doc = { activeElement: tabs[focusedIndex] };
  const prevented = [];
  const event = { key, preventDefault() { prevented.push(key); }, currentTarget: { querySelectorAll(selector) { assert.equal(selector, '[role="tab"]:not(:disabled)'); return available; } } };
  new Function('document', keyHandler() + '\nonTabKeys(arguments[1]);')(doc, event);
  return { focused, prevented };
}

test('W-19: Left and Right move focus between the tabs and wrap, Home and End jump to the ends', () => {
  assert.deepEqual(run('ArrowRight', 0).focused, ['new']);
  assert.deepEqual(run('ArrowRight', 1).focused, ['saved']);
  assert.deepEqual(run('ArrowLeft', 0).focused, ['new']);
  assert.deepEqual(run('ArrowLeft', 1).focused, ['saved']);
  assert.deepEqual(run('Home', 1).focused, ['saved']);
  assert.deepEqual(run('End', 0).focused, ['new']);
  assert.deepEqual(run('ArrowRight', 0).prevented, ['ArrowRight'], 'the arrow does not also scroll the drawer');
});

test('W-19: other keys are left alone, and a busy row (every tab disabled) does nothing', () => {
  for (const key of ['Enter', ' ', 'Tab', 'ArrowDown', 'a']) {
    const result = run(key, 0);
    assert.deepEqual(result.focused, [], key);
    assert.deepEqual(result.prevented, [], key);
  }
  const busy = run('ArrowRight', 0, [0, 1]);
  assert.deepEqual(busy.focused, []);
  assert.deepEqual(busy.prevented, []);
});

test('W-19: the arrows only move focus; they never open the New connection tab, which clears the form', () => {
  const body = keyHandler();
  assert.doesNotMatch(body, /startNewConnection|connectionTab|click\(/);
});
