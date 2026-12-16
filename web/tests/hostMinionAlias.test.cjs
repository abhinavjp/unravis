// A computer name is one computer. A name that is already in the list, as a label, as another name of a listed computer, or as the fully
// qualified form of a listed short name, reuses that computer; no second entry is sent (the server refuses it, internal/hosts).
// The name rule is read from the same cases file the Go test uses (internal/hosts/testdata/name-match.json), so the two cannot drift.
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
const { CaseApiError } = load('src/lib/cases.ts');
const copy = load('src/lib/copy/zoneChoiceCopy.ts');
const { labelProblem, findListedHost, listedOwnerLabel } = load('src/lib/zoneChoice.ts');
const { listedLabel } = load('src/lib/hostDefault.ts');

const entry = (label, aliases = [], tz = '') => ({ label, aliases, role: '', tz, logicalCores: null, runtime: '' });

/** A fake list that only records what was read and written. It does not apply any name rule: what the page sends is what is checked. */
function recordingApi(start) {
  const state = { list: start.map((e) => ({ ...e })), puts: [] };
  return {
    state,
    get: async () => ({ entries: state.list.map((e) => ({ ...e })), etag: `"r${state.puts.length}"` }),
    put: async (next, expected) => { assert.equal(expected, `"r${state.puts.length}"`); state.puts.push(next.map((e) => ({ ...e }))); state.list = next.map((e) => ({ ...e })); return { entries: state.list.map((e) => ({ ...e })), etag: `"r${state.puts.length}"` }; }
  };
}

const fixture = JSON.parse(fs.readFileSync(path.resolve(__dirname, '../../internal/hosts/testdata/name-match.json'), 'utf8'));

test('the name rule gives the same answer as the server (cases shared with internal/hosts)', () => {
  assert.ok(fixture.cases.length >= 10);
  for (const c of fixture.cases) {
    const list = c.hosts.map((h) => entry(h.label, h.aliases ?? []));
    assert.equal(findListedHost(c.name, list)?.label ?? '', c.want, c.why);
    assert.equal(listedLabel(c.name, list), c.want, c.why);
  }
});

test('more than one entry answering to a name is no match: the person is asked, no computer is guessed', () => {
  const both = [entry('a', ['x.example.test']), entry('b', ['X.example.test'])];
  assert.equal(findListedHost('x.example.test', both), undefined);
  const twoShort = [entry('web-b'), entry('c', ['WEB-B.'])];
  assert.equal(findListedHost('web-b.corp.example.test', twoShort), undefined);
  assert.equal(labelProblem('web-b', twoShort), '', 'it is not called taken when it is unclear which computer it is');
});

test('a name is taken when a listed computer already goes by it, and the message names that computer', () => {
  const list = [entry('UK-01', ['BG-SRV-UK-01']), entry('web-b')];
  for (const name of ['UK-01', 'uk-01', 'BG-SRV-UK-01', 'bg-srv-uk-01.', 'web-b.corp.example.test']) assert.equal(labelProblem(name, list), 'taken', name);
  assert.equal(labelProblem('BG-SRV-UK-02', list), '');
  assert.equal(listedOwnerLabel('UK-01', list), '', 'its own label needs no owner');
  assert.equal(listedOwnerLabel('BG-SRV-UK-01', list), 'UK-01');
  const own = copy.labelProblemText('taken', '');
  assert.match(own, /already in the list/);
  const other = copy.labelProblemText('taken', 'UK-01');
  assert.match(other, /already used by UK-01/);
  assert.match(other, /pick UK-01 from the list/);
  assert.match(other, /different name/);
  assert.doesNotMatch(other + own, /alias|entry|label/i, 'plain words, no jargon');
});

test('adding by hand under another name of a listed computer is refused in words and nothing is written', async () => {
  hosts.resetHosts();
  const api = recordingApi([entry('UK-01', ['BG-SRV-UK-01'])]);
  const result = await hosts.saveHost('bg-srv-uk-01', '', true, api);
  assert.deepEqual({ ok: result.ok, reason: result.reason, owner: result.owner }, { ok: false, reason: 'taken', owner: 'UK-01' });
  assert.equal(api.state.puts.length, 0);
  assert.match(copy.saveFailText(result.reason, result), /already used by UK-01/);
});

test('asking for several computers: a name that is another name of a listed one adds nothing and resolves to the listed label', async () => {
  hosts.resetHosts();
  const api = recordingApi([entry('UK-01', ['BG-SRV-UK-01'], 'Europe/London'), entry('web-b')]);
  const result = await hosts.saveHosts(['BG-SRV-UK-01', 'web-b.corp.example.test'], api);
  assert.deepEqual(result, { ok: true, labels: ['UK-01', 'web-b'] });
  assert.equal(api.state.puts.length, 0, 'the saved list is not written for computers it already has');
});

test('asking for the same new computer in two spellings adds it once, and asking again adds nothing', async () => {
  hosts.resetHosts();
  const api = recordingApi([entry('sandbox')]);
  const first = await hosts.saveHosts(['BG-SRV-UK-02', 'bg-srv-uk-02.', ' BG-SRV-UK-02'], api);
  assert.deepEqual(first, { ok: true, labels: ['BG-SRV-UK-02'] });
  assert.equal(api.state.puts.length, 1);
  assert.deepEqual(api.state.puts[0].map((e) => e.label), ['sandbox', 'BG-SRV-UK-02']);
  await hosts.saveHosts(['bg-srv-uk-02'], api);
  assert.equal(api.state.puts.length, 1);
});

test('the server code for two entries claiming one name is its own reason with plain words, and no server wording is read', () => {
  const error = new CaseApiError('anything at all, in any words', 400, 'host-name-taken');
  const result = hosts.failure(error);
  assert.equal(result.reason, 'clash');
  const text = copy.saveFailText(result.reason, result);
  assert.match(text, /already uses that name/);
  assert.match(text, /different name/);
  assert.doesNotMatch(text, /alias|entry|host \d/i);
  // the other invalid answers still show the server's rule
  assert.equal(hosts.failure(new CaseApiError('x', 400, 'invalid-hosts')).reason, 'invalid');
  assert.doesNotMatch(copy.saveFailText('invalid', { message: 'host 2: label or alias already belongs to another host' }), /already uses that name/, 'the english of the message is never matched');
});

test('pulled logs still go in with no computer picked: a log that names an unlisted computer keeps meeting the "not on your list" fix', () => {
  const src = fs.readFileSync(path.join(root, 'src/lib/serversTimeline.ts'), 'utf8');
  assert.doesNotMatch(src, /wizardHosts|saveHosts|saveHost\b|hostLabelForMachine/, 'the pull path never writes the shared computer list');
  assert.match(src, /run\(\{ key: file\.name, file: input, importer, host: '' \}\)/);
});
