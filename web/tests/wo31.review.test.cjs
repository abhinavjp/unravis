const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const test = require('node:test');
const ts = require('typescript');

// Whole-code review WO-31 (web/src/lib part 1): the request layers and two stores. Each test fails on the code before the fix.

const root = path.resolve(__dirname, '..');

// A fresh module graph for every call (each test needs its own api.ts, which reads the session token when it loads).
// overrides: { './api': {...} } hands that object to every file that imports that name.
function loadFresh(relativePath, overrides = {}, cache = new Map()) {
  const filename = path.join(root, relativePath);
  if (cache.has(filename)) return cache.get(filename).exports;
  const source = fs.readFileSync(filename, 'utf8');
  const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const module = { exports: {} };
  cache.set(filename, module);
  const nodeRequire = createRequire(filename);
  const load = (request) => {
    if (Object.prototype.hasOwnProperty.call(overrides, request)) return overrides[request];
    if (/^\.\.?\//.test(request)) {
      const plain = path.join(path.dirname(filename), request + '.ts');
      const store = path.join(path.dirname(filename), request + '.svelte.ts');
      if (fs.existsSync(plain)) return loadFresh(path.relative(root, plain), overrides, cache);
      if (fs.existsSync(store)) return loadFresh(path.relative(root, store), overrides, cache);
    }
    return nodeRequire(request);
  };
  new Function('require', 'module', 'exports', '$state', output)(load, module, module.exports, (value) => value);
  return module.exports;
}

const TOKEN = 'link-session-token-0123456789abcdef';
const ID = 'k7m2qx4a' + 'abcdefghij' + 'klmnopqr';

// Stand-ins for the browser globals the request layers read. `storage: false` is a browser that refuses sessionStorage.
async function withBrowser({ hash = '', stored = TOKEN, storage = true, setThrows = false, responses = [] }, fn) {
  const names = ['location', 'history', 'sessionStorage', 'fetch'];
  const saved = Object.fromEntries(names.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
  const items = new Map(stored ? [['unravis.session', stored]] : []);
  const calls = [];
  const location = { hash, search: '', pathname: '/' };
  const values = {
    location,
    // The real replaceState drops the fragment from the address; the stand-in does the same.
    history: { state: null, replaceState: () => { location.hash = ''; } },
    sessionStorage: storage ? { getItem: (k) => (items.has(k) ? items.get(k) : null), setItem: (k, v) => { if (setThrows) throw new Error('QuotaExceededError'); items.set(k, String(v)); }, removeItem: (k) => { items.delete(k); } } : undefined,
    fetch: async (url, init = {}) => {
      if (String(url).startsWith('/api/client-log')) return new Response('{}', { status: 200 });
      calls.push({ url: String(url), token: new Headers(init.headers).get('X-Audit-Token') });
      const next = responses.shift() ?? { status: 200, body: {} };
      return new Response(JSON.stringify('body' in next ? next.body : {}), { status: next.status, headers: { 'Content-Type': 'application/json' } });
    }
  };
  for (const name of names) {
    if (values[name] === undefined) delete globalThis[name];
    else Object.defineProperty(globalThis, name, { configurable: true, writable: true, value: values[name] });
  }
  try {
    return await fn({ items, calls });
  } finally {
    for (const name of names) {
      if (saved[name]) Object.defineProperty(globalThis, name, saved[name]);
      else delete globalThis[name];
    }
  }
}

test('WO31-F01: a browser that refuses sessionStorage still gives every request layer the token from the link', async () => {
  await withBrowser({ hash: '#t=' + TOKEN, stored: '', storage: false, responses: [{ status: 200, body: { cases: [], erased: [] } }] }, async ({ calls }) => {
    const cache = new Map();
    const api = loadFresh('src/lib/api.ts', {}, cache);
    assert.equal(api.hasSessionToken(), true);
    // The fragment is gone now; a later read (every other request layer does one per call) must still find the token.
    assert.equal(api.readSessionToken(), TOKEN);
    const cases = loadFresh('src/lib/cases.ts', {}, cache);
    await cases.listCases();
    assert.equal(calls[0].token, TOKEN, 'the case list is asked with the token, not refused as "no session"');
    api.forgetSession();
    assert.equal(api.readSessionToken(), '', 'a refused token is forgotten in memory too');
  });
});

test('WO31-F01: with working storage the token still comes from storage after a reload', async () => {
  await withBrowser({ hash: '', stored: TOKEN }, async () => {
    const api = loadFresh('src/lib/api.ts');
    assert.equal(api.readSessionToken(), TOKEN);
    api.forgetSession();
    assert.equal(api.readSessionToken(), '');
    assert.equal(api.hasSessionToken(), false);
  });
});

test('WO31-F01: a new token whose save fails (full storage) wins over an older stored one, and stays forgotten once forgotten', async () => {
  const NEW = 'new-link-session-token-fedcba9876543210';
  await withBrowser({ hash: '#t=' + NEW, stored: TOKEN, setThrows: true, responses: [{ status: 200, body: { cases: [], erased: [] } }] }, async ({ items, calls }) => {
    const cache = new Map();
    const api = loadFresh('src/lib/api.ts', {}, cache);
    assert.equal(api.hasSessionToken(), true);
    assert.equal(api.readSessionToken(), NEW, 'every other request layer reads the new token, not the older stored one');
    assert.equal(items.has('unravis.session'), false, 'the older stored token is dropped');
    const cases = loadFresh('src/lib/cases.ts', {}, cache);
    await cases.listCases();
    assert.equal(calls[0].token, NEW);
    api.forgetSession();
    assert.equal(api.readSessionToken(), '');
    assert.equal(api.hasSessionToken(), false);
  });
});

test('WO31-F01: a forgotten token stays forgotten even when storage could not drop its copy', async () => {
  await withBrowser({ hash: '', stored: TOKEN }, async ({ items }) => {
    const api = loadFresh('src/lib/api.ts');
    assert.equal(api.readSessionToken(), TOKEN);
    const removeItem = globalThis.sessionStorage.removeItem;
    globalThis.sessionStorage.removeItem = () => { throw new Error('refused'); };
    api.forgetSession();
    globalThis.sessionStorage.removeItem = removeItem;
    assert.equal(items.get('unravis.session'), TOKEN, 'the stand-in kept its copy');
    assert.equal(api.readSessionToken(), '');
    assert.equal(api.hasSessionToken(), false);
  });
});

test('WO31-F02: an error body with a message of the wrong type is a refusal of the request, not "the app could not be reached"', async () => {
  await withBrowser({ responses: [{ status: 400, body: { error: { text: 'not a string' }, code: 7, reasons: ['kept', 3] } }] }, async () => {
    const api = loadFresh('src/lib/api.ts');
    await assert.rejects(() => api.api.info(), (error) => {
      assert.ok(error instanceof api.ApiError);
      assert.equal(error.status, 400);
      assert.notEqual(error.code, 'unreachable');
      assert.equal(typeof error.message, 'string');
      assert.notEqual(error.message, '[object Object]');
      assert.deepEqual(error.reasons, ['kept']);
      return true;
    });
  });
});

test('WO31-F03: a refused CSV export is an ApiError that carries the status and the server code', async () => {
  await withBrowser({ responses: [{ status: 413, body: { error: 'Too many rows.', code: 'export_too_large' } }] }, async () => {
    const api = loadFresh('src/lib/api.ts');
    await assert.rejects(() => api.api.export({ sourceIds: [] }, ''), (error) => {
      assert.ok(error instanceof api.ApiError, 'an ApiError like every other call');
      assert.equal(error.status, 413);
      assert.equal(error.code, 'export_too_large');
      assert.equal(error.message, 'Too many rows.');
      return true;
    });
  });
});

test('WO31-F03: a CSV export the key keeper refused makes the page read the source list again', async () => {
  await withBrowser({ responses: [{ status: 503, body: { error: 'The key keeper is not running.', code: 'keeper-stopped' } }, { status: 400, body: { error: 'Bad filter.', code: 'bad_filter' } }] }, async () => {
    const cache = new Map();
    const api = loadFresh('src/lib/api.ts', {}, cache);
    const keeper = loadFresh('src/lib/keeper.ts', {}, cache);
    let rereads = 0;
    keeper.onKeeperRefusal(() => { rereads++; });
    await assert.rejects(() => api.api.export({ sourceIds: [] }, ''), (error) => error.code === 'keeper-stopped');
    assert.equal(rereads, 1);
    await assert.rejects(() => api.api.export({ sourceIds: [] }, ''), (error) => error.code === 'bad_filter');
    assert.equal(rereads, 1, 'any other refusal does not');
  });
});

test('WO31-F04: a case key call refused for the session (401, not a wrong key) forgets the token', async () => {
  await withBrowser({ responses: [{ status: 401, body: {} }] }, async ({ items }) => {
    const api = loadFresh('src/lib/caseKeyApi.ts');
    await assert.rejects(() => api.getCaseKeyStatus(ID), (error) => error.status === 401 && error.reason === 'no_session' && !api.isCaseKeyRefusal(error));
    assert.equal(items.has('unravis.session'), false, 'the refused token is not kept to be sent again');
  });
});

test('WO31-F04: a wrong case key (401 wrong-case-key) still keeps the session', async () => {
  await withBrowser({ responses: [{ status: 401, body: { reason: 'wrong-case-key' } }] }, async ({ items }) => {
    const api = loadFresh('src/lib/caseKeyApi.ts');
    await assert.rejects(() => api.unlockCase(ID, 'a case key'), (error) => error.reason === 'wrong-case-key');
    assert.equal(items.get('unravis.session'), TOKEN);
  });
});

test('WO31-F05: a Blackbox refusal whose body is not an object keeps the plain sentence instead of a script error', async () => {
  for (const [file, run] of [
    ['src/lib/blackbox.ts', (m) => m.blackboxApi.list()],
    ['src/lib/blackboxDrives.ts', (m) => m.fetchDrives()]
  ]) {
    await withBrowser({ responses: [{ status: 500, body: null }] }, async () => {
      const m = loadFresh(file);
      await assert.rejects(() => run(m), (error) => {
        assert.equal(error.name === 'TypeError', false, file + ': not a TypeError');
        assert.equal(error.refusal.status, 500, file);
        assert.match(error.message, /request failed \(500\)/, file);
        return true;
      });
    });
  }
});

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

test('WO31-F06: the code-mode guide shows the newest list of assistants, not an older read that ended last', async () => {
  const { CodeModeFlow } = loadFresh('src/lib/codeModeFlow.svelte.ts');
  const reads = [deferred(), deferred()];
  let n = 0;
  const store = { settings: null, cli: { kind: 'off', leftMs: 0 } };
  const flow = new CodeModeFlow(store, { listHosts: () => reads[n++].promise });
  const first = flow.loadAssistants();
  const second = flow.loadAssistants();
  reads[1].resolve({ profiles: [{ id: 'h1', state: 'active', expired: false, code: true, hostName: 'Desk' }], now: '' });
  await second;
  reads[0].reject(new Error('older read failed late'));
  await first;
  assert.equal(flow.assistantsStatus, 'ready');
  assert.deepEqual(flow.assistants.map((a) => a.id), ['h1']);
});

test('WO31-F06: the saved-connection lists of Check connection are not put back by an older read that ended last', async () => {
  const lists = [deferred(), deferred()];
  let n = 0;
  const fakeApi = { api: { sqlConnections: async () => [], recentConnections: () => lists[n++].promise, checkConnection: async () => ({}) } };
  const fakeServers = { serversApi: { list: async () => ({ items: [] }) } };
  const { checkSources } = loadFresh('src/lib/blackboxCheck.svelte.ts', { './api': fakeApi, './serversApi': fakeServers });
  const older = checkSources.load(false, false);
  const newer = checkSources.load(false, true);
  lists[1].resolve([{ id: 'new', label: 'New', uri: 'mongodb://new' }]);
  await newer;
  lists[0].resolve([{ id: 'old', label: 'Old', uri: 'mongodb://old' }]);
  await older;
  assert.deepEqual(checkSources.mongo.map((c) => c.id), ['new']);
  assert.equal(checkSources.loaded, true);
});
