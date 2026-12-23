// BL-CF-08 and BL-CF-06: the page follows the server's one name rule for a computer (case, other names), and the wizard's "Add all"
// says which computer could not be saved instead of ignoring it.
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

const { hostProblem, zoneOf } = load('src/lib/zoneChoice.ts');
const hosts = load('src/lib/wizardHosts.svelte.ts');

const entry = (label, aliases = [], tz = '') => ({ label, aliases, role: '', tz, logicalCores: null, runtime: '' });

test('a chosen computer is found whatever its case, and by its other names', () => {
  const list = [entry('WEB-01', ['web-one'], 'Europe/London')];
  assert.equal(hostProblem('sql-errorlog', 'web-01', list), '');
  assert.equal(hostProblem('sql-errorlog', 'Web-One', list), '');
  assert.equal(zoneOf('web-01', list), 'Europe/London');
  assert.equal(hostProblem('sql-errorlog', 'db-09', list), 'gone');
});

test('giving a time zone to a computer typed in another case updates the listed entry', async () => {
  let saved = null;
  const api = {
    get: async () => ({ entries: [entry('WEB-01')], etag: 'a' }),
    put: async (entries) => { saved = entries; return { entries, etag: 'b' }; }
  };
  const result = await hosts.saveHostZone('web-01', 'Asia/Dubai', api);
  assert.deepEqual(result, { ok: true, label: 'WEB-01' });
  assert.deepEqual(saved.map((item) => [item.label, item.tz]), [['WEB-01', 'Asia/Dubai']]);
});

test('the wizard Add all reports each failed save and reads only the files of computers that were saved', () => {
  const source = fs.readFileSync(path.join(root, 'src/components/wizard/CreateProgress.svelte'), 'utf8');
  const body = source.slice(source.indexOf('async function addAll()'), source.indexOf('async function removeRejected()'));
  assert.match(body, /POPUP_TEXT\.addFailed\(name, saved\.reason, saved\)/);
  assert.match(body, /ready\.map\(\(item\) => item\.key\)/);
});

test('the zone offered and the Sources list follow the same rule', () => {
  const { suggestZone } = load('src/lib/zoneChoice.ts');
  assert.deepEqual(suggestZone('web-one', [entry('WEB-01', ['web-one'], 'Asia/Dubai')], 'UTC'), { zone: 'Asia/Dubai', source: 'listed' });
});
