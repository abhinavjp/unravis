// WO26-F02: the setup window reads its key from the address fragment (#k=...) when web/setup/api.ts loads. A damaged fragment must not
// throw while the module loads (that left a blank window); it counts as no key, so App.svelte shows its "no key" message.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const ts = require('typescript');

const source = fs.readFileSync(path.join(__dirname, '..', 'setup', 'api.ts'), 'utf8');
const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;

/** Loads api.ts as a page with this fragment would, and returns the module with what it did to the address bar and the tab's storage. */
function load(hash, stored = null) {
  const replaced = [];
  const storage = new Map(stored === null ? [] : [['unravis-setup-key', stored]]);
  const location = { hash, pathname: '/', search: '' };
  const history = { replaceState: (_state, _title, url) => replaced.push(url) };
  const sessionStorage = { setItem: (k, v) => storage.set(k, v), getItem: (k) => storage.get(k) ?? null, removeItem: (k) => storage.delete(k) };
  const module = { exports: {} };
  new Function('module', 'exports', 'location', 'history', 'sessionStorage', 'fetch', output)(module, module.exports, location, history, sessionStorage, () => Promise.reject(new Error('no network')));
  return { api: module.exports.api, replaced, storage };
}

test('a key in the fragment is read, kept for the tab and taken out of the address bar', () => {
  const { api, replaced, storage } = load('#k=abc123');
  assert.equal(api.hasKey(), true);
  assert.equal(storage.get('unravis-setup-key'), 'abc123');
  assert.deepEqual(replaced, ['/']);
});

test('a damaged fragment does not stop the page from loading: it is no key, and it still leaves the address bar', () => {
  let loaded;
  assert.doesNotThrow(() => { loaded = load('#k=%E0%A4%A'); });
  assert.equal(loaded.api.hasKey(), false);
  assert.equal(loaded.storage.has('unravis-setup-key'), false, 'nothing damaged is stored');
  assert.deepEqual(loaded.replaced, ['/']);
});

test('with no fragment the key kept for this tab is used', () => {
  assert.equal(load('', 'kept').api.hasKey(), true);
  assert.equal(load('').api.hasKey(), false);
});

test('a damaged fragment also clears an older key kept in the tab, so a reload does not quietly use it', () => {
  const first = load('#k=%E0%A4%A', 'old-key');
  assert.equal(first.api.hasKey(), false);
  assert.equal(first.storage.has('unravis-setup-key'), false, 'the older key is gone from the tab');
  const reload = load('', first.storage.get('unravis-setup-key') ?? null);
  assert.equal(reload.api.hasKey(), false, 'a reload with no fragment finds no key');
});
