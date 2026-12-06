// A Salt machine's name (its minion id) is stored as a computer once. When the list already has that name, as another computer's label or
// as one of its other names (alias), the entry is reused and no second entry is sent (the server refuses a second one).
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const test = require('node:test');
const ts = require('typescript');

const root = path.resolve(__dirname, '..');
const loaded = new Map();
function load(relativePath) {
  const filename = path.join(root, relativePath);
  if (loaded.has(filename)) return loaded.get(filename).exports;
  const output = ts.transpileModule(fs.readFileSync(filename, 'utf8'), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const module = { exports: {} };
  loaded.set(filename, module);
  const nodeRequire = createRequire(filename);
  const req = (request) => {
    if (/^\.\.?\//.test(request)) {
      const plain = path.join(path.dirname(filename), request + '.ts');
      const store = path.join(path.dirname(filename), request + '.svelte.ts');
      if (fs.existsSync(plain)) return load(path.relative(root, plain));
      if (fs.existsSync(store)) return load(path.relative(root, store));
    }
    return nodeRequire(request);
  };
  new Function('require', 'module', 'exports', '$state', output)(req, module, module.exports, (value) => value);
  return module.exports;
}

const hosts = load('src/lib/wizardHosts.svelte.ts');
const { labelProblem, findListedHost } = load('src/lib/zoneChoice.ts');
const { listedLabel } = load('src/lib/hostDefault.ts');

const entry = (label, aliases = [], tz = '') => ({ label, aliases, role: '', tz, logicalCores: null, runtime: '' });

/** A fake list that applies the server's rule: one entry per name, label or alias, any case. */
function fakeApi(start) {
  const state = { list: start.map((e) => ({ ...e })), puts: 0 };
  const keys = (e) => [e.label, ...e.aliases].map((n) => n.toLowerCase().replace(/\.$/, ''));
  return {
    state,
    get: async () => state.list.map((e) => ({ ...e })),
    put: async (next) => {
      state.puts++;
      const seen = new Set();
      for (const e of next) for (const k of keys(e)) {
        if (seen.has(k)) throw new Error('the server refused: label or alias already belongs to another host');
        seen.add(k);
      }
      state.list = next.map((e) => ({ ...e }));
      return state.list.map((e) => ({ ...e }));
    }
  };
}

test('a name is taken when it is another computer\'s label or one of its other names, in any case', () => {
  const list = [entry('UK-01', ['BG-SRV-UK-01', 'uk01.corp.example.test']), entry('sandbox')];
  for (const name of ['UK-01', 'uk-01', 'BG-SRV-UK-01', 'bg-srv-uk-01', 'UK01.CORP.EXAMPLE.TEST', 'sandbox', 'sandbox.']) assert.equal(labelProblem(name, list), 'taken', name);
  assert.equal(labelProblem('BG-SRV-UK-02', list), '');
  assert.equal(findListedHost('bg-srv-uk-01', list)?.label, 'UK-01');
  assert.equal(findListedHost('nope', list), undefined);
  assert.equal(findListedHost('x', null), undefined);
  assert.equal(listedLabel('Bg-Srv-Uk-01', list), 'UK-01', 'an alias resolves to the label that owns it');
});

test('a minion id that is another computer\'s alias is reused, not added again (the reported error)', async () => {
  hosts.resetHosts();
  const api = fakeApi([entry('UK-01', ['BG-SRV-UK-01'], 'Europe/London')]);
  assert.equal(await hosts.hostLabelForMachine('BG-SRV-UK-01', api), 'UK-01');
  assert.equal(api.state.puts, 0, 'nothing is written for a computer that is already listed');
  assert.deepEqual(api.state.list.map((e) => e.label), ['UK-01']);
  assert.equal(api.state.list[0].tz, 'Europe/London', 'its record is kept as it was');
});

test('saving a computer by hand under an alias is refused in words, with no write', async () => {
  hosts.resetHosts();
  const api = fakeApi([entry('UK-01', ['BG-SRV-UK-01'])]);
  const result = await hosts.saveHost('bg-srv-uk-01', '', true, api);
  assert.deepEqual({ ok: result.ok, reason: result.reason }, { ok: false, reason: 'taken' });
  assert.equal(api.state.puts, 0);
});

test('a minion id that is listed under its own label is reused as it is, in any case', async () => {
  hosts.resetHosts();
  const api = fakeApi([entry('BG-SRV-UK-01', [], 'UTC')]);
  assert.equal(await hosts.hostLabelForMachine('bg-srv-uk-01', api), 'BG-SRV-UK-01');
  assert.equal(api.state.puts, 0);
});

test('a new minion id is added once, with no time zone, and a second pull of it adds nothing', async () => {
  hosts.resetHosts();
  const api = fakeApi([entry('sandbox')]);
  assert.equal(await hosts.hostLabelForMachine('BG-SRV-UK-02', api), 'BG-SRV-UK-02');
  assert.equal(api.state.puts, 1);
  assert.deepEqual(api.state.list.map((e) => e.label), ['sandbox', 'BG-SRV-UK-02']);
  assert.equal(await hosts.hostLabelForMachine('bg-srv-uk-02', api), 'BG-SRV-UK-02');
  assert.equal(api.state.puts, 1, 're-pulling the same machine keeps its record');
  assert.equal(api.state.list.length, 2);
});

test('a machine with no usable name, or a list that cannot be saved, gives no label so the file\'s own computer name still decides', async () => {
  hosts.resetHosts();
  assert.equal(await hosts.hostLabelForMachine('', fakeApi([])), '');
  assert.equal(await hosts.hostLabelForMachine('bad name', fakeApi([])), '');
  const broken = { get: async () => [], put: async () => { throw new Error('disk full'); } };
  assert.equal(await hosts.hostLabelForMachine('BG-SRV-UK-03', broken), '');
});
