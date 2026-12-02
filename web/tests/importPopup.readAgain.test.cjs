// Packet A: a file the server left out stays on the Result step with its fix, and "Read again" sends the SAME staged file again
// with the fix the person gave (a computer with its zone, or a year). No new upload, no new pick, no new check.
// BEHAVIOUR tests: they drive the real createPopupState with a fake PopupApi (same harness as importPopup.fix35.states.test.cjs).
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

const { createPopupState, fixOfReason } = load('src/lib/components/importPopup/popupState.svelte.ts');
const { CaseApiError } = load('src/lib/cases.ts');

const flush = async () => { for (let i = 0; i < 8; i++) await new Promise((resolve) => setImmediate(resolve)); };
const IMPORTER = 'redis-log';

const usedAnswer = (fileName) => ({
  importer: IMPORTER, score: 1, tied: [], report: null,
  record: { id: 1, importer: IMPORTER, fileName, sha256: '', bytes: 9, rows: 5, rejected: 0, hostLabel: '', tzRule: '', quality: {}, knownGaps: [], imported: '', status: 'ok', supplied: {} }
});
const readyVerdict = (f) => ({ key: f.key, name: f.file.name, size: f.file.size, verdict: 'ready', importer: IMPORTER, tied: [], serverName: '', needsZone: false, reason: '', rows: 0, emitted: 0, rejected: 0 });

// `answers` is a list of what each send does: an answer object resolves, an Error rejects. The test reads `sent` to see what was sent.
function fakeApi(answers) {
  const sent = [];
  let checks = 0;
  const api = {
    async check(caseId, files) { checks += 1; return { checkedAt: '', files: files.map(readyVerdict) }; },
    runner() {
      return async (item) => {
        sent.push(item);
        const next = answers[sent.length - 1];
        if (next instanceof Error) throw next;
        return next ?? usedAnswer(item.file.name);
      };
    },
    async addComputer() { return { ok: true }; }
  };
  return { api, sent, checks: () => checks };
}

async function refusedPopup(api, name, modified) {
  const popup = createPopupState(api);
  const f = new File(['x'], name, modified ? { lastModified: modified } : undefined);
  await popup.addFiles([f]);
  popup.continueToCheck();
  await flush();
  popup.ack = true;
  popup.startImport();
  await flush();
  return { popup, f };
}

test('fixOfReason: the reasons a person can fix on the Result step, and no others', () => {
  assert.equal(fixOfReason('tz-unlabelled'), 'zone');
  assert.equal(fixOfReason('unknown-host'), 'computer');
  assert.equal(fixOfReason('needs-year'), 'year');
  assert.equal(fixOfReason('no-rows'), null);
  assert.equal(fixOfReason(''), null);
});

test('a time-zone refusal stays on the Result step with a zone fix, and Read again sends the same file with the computer', async () => {
  const { api, sent, checks } = fakeApi([new CaseApiError('no zone', 422, 'tz-unlabelled')]);
  const { popup, f } = await refusedPopup(api, 'server_log.txt');
  assert.equal(popup.step, 3);
  assert.equal(popup.result.notImported.length, 1);
  const row = popup.result.notImported[0];
  assert.equal(row.fix, 'zone');
  assert.equal(row.again, true);
  assert.notEqual(row.reason, '');
  assert.equal(sent.length, 1);
  assert.equal(checks(), 1);

  await popup.readAgain(row.key, { host: 'BG-SRV-UK-01' });
  await flush();
  assert.equal(sent.length, 2, 'the file was sent again');
  assert.equal(sent[1].file, f, 'the very same file, not a new pick');
  assert.equal(sent[1].host, 'BG-SRV-UK-01');
  assert.equal(checks(), 1, 'no new check is run');
  assert.equal(popup.result.notImported.length, 0, 'the file is no longer left out');
  assert.equal(popup.result.imported.reduce((n, g) => n + g.count, 0), 1);
  popup.dispose();
});

test('a missing year is fixed on the Result step: the year is sent with the same file', async () => {
  const stamp = new Date(2026, 5, 1).getTime();
  const { api, sent } = fakeApi([new CaseApiError('year', 422, 'needs-year')]);
  const { popup, f } = await refusedPopup(api, 'server_log.txt', stamp);
  const row = popup.result.notImported[0];
  assert.equal(row.fix, 'year');
  assert.equal(row.suggestedYear, '2026', 'the suggestion is the year the file was last saved');
  await popup.readAgain(row.key, { year: '2026' });
  await flush();
  assert.equal(sent[1].file, f);
  assert.deepEqual(sent[1].supplied, { year: '2026' });
  assert.equal(popup.result.notImported.length, 0);
  popup.dispose();
});

test('a file that is refused again keeps its row with the new reason, and the fix given earlier is remembered', async () => {
  const { api, sent } = fakeApi([new CaseApiError('no zone', 422, 'tz-unlabelled'), new CaseApiError('year', 422, 'needs-year'), new CaseApiError('x', 422, 'no-rows')]);
  const { popup } = await refusedPopup(api, 'server_log.txt');
  const key = popup.result.notImported[0].key;
  await popup.readAgain(key, { host: 'BG-SRV-UK-01' });
  await flush();
  assert.equal(popup.result.notImported.length, 1);
  assert.equal(popup.result.notImported[0].fix, 'year', 'now the year is what is missing');
  assert.equal(popup.result.notImported[0].host, 'BG-SRV-UK-01', 'the computer just given is kept');
  await popup.readAgain(key, { year: '2026' });
  await flush();
  assert.equal(sent[2].host, 'BG-SRV-UK-01', 'the earlier computer goes with the next read');
  assert.deepEqual(sent[2].supplied, { year: '2026' });
  assert.equal(popup.result.notImported[0].fix, null, 'a reason with no fix on this step still offers Read again');
  assert.equal(popup.result.notImported[0].again, true);
  popup.dispose();
});

test('any left-out file gets a plain Read again, and a second press while one is running does nothing', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  const { api, sent } = fakeApi([new CaseApiError('x', 422, 'no-rows')]);
  const { popup } = await refusedPopup(api, 'a.log');
  const row = popup.result.notImported[0];
  assert.equal(row.fix, null);
  assert.equal(row.again, true);
  api.runner = () => async (item) => { sent.push(item); await gate; return usedAnswer(item.file.name); };
  const first = popup.readAgain(row.key);
  await flush();
  assert.equal(popup.result.notImported[0].busy, true);
  await popup.readAgain(row.key);
  assert.equal(sent.length, 2, 'one read at a time for a file');
  release();
  await first;
  await flush();
  assert.equal(popup.result.notImported.length, 0);
  popup.dispose();
});

test('Import more and Discard drop the held file, so nothing is read again after them', async () => {
  const { api, sent } = fakeApi([new CaseApiError('no zone', 422, 'tz-unlabelled')]);
  const { popup } = await refusedPopup(api, 'server_log.txt');
  const key = popup.result.notImported[0].key;
  popup.importMore();
  await popup.readAgain(key, { host: 'BG-SRV-UK-01' });
  await flush();
  assert.equal(sent.length, 1, 'the file is gone with the session');
  popup.dispose();
});
