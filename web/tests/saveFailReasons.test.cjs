// Packet A: a failed save of a computer says why in plain words (the server's own code and sentence are kept), and the zone
// suggestion for a computer's clock comes from the list, then the case, and never from a guess.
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
const { suggestZone, labelProblem } = load('src/lib/zoneChoice.ts');

const throwing = (error) => ({ get: async () => ({ entries: [], etag: `"${'0'.repeat(64)}"` }), put: async () => { throw error; } });

test('each answer of the server becomes its own reason, with the server code and status kept', async () => {
  const cases = [
    [new CaseApiError('x', 503, 'hosts-readonly'), 'readonly'],
    [new CaseApiError('host 1: label has a bad character', 400, 'invalid-hosts'), 'invalid'],
    [new CaseApiError('host 3: name taken', 400, 'host-name-taken'), 'clash'],
    [new CaseApiError('x', 500, 'hosts-not-saved'), 'not-saved'],
    [new CaseApiError('x', 423, 'locked'), 'locked'],
    [new CaseApiError('x', 401, 'no_session'), 'session'],
    [new CaseApiError('x', 0, 'unreachable'), 'network'],
    [new CaseApiError('x', 418, 'odd'), 'failed'],
    [new Error('x'), 'failed']
  ];
  for (const [error, reason] of cases) {
    hosts.resetHosts();
    const result = await hosts.saveHost('BG-SRV-UK-01', 'Europe/London', false, throwing(error));
    assert.equal(result.ok, false);
    assert.equal(result.reason, reason, String(error.reason ?? error.message));
    if (error instanceof CaseApiError) assert.equal(result.status, error.status);
  }
});

test('BL-CF-05: a list that changed under the person is its own reason, and its sentence is shown whole', async () => {
  for (const reason of ['hosts-stale', 'hosts-conflict', 'hosts-precondition-required']) {
    hosts.resetHosts();
    const result = await hosts.saveHost('BG-SRV-UK-01', 'Europe/London', false, throwing(new CaseApiError(copy.HOST_CONFLICT_GUIDANCE, 412, reason)));
    assert.equal(result.ok, false);
    assert.equal(result.reason, 'conflict', reason);
  }
  assert.equal(copy.saveFailText('conflict', { message: copy.HOST_CONFLICT_GUIDANCE }), copy.HOST_CONFLICT_GUIDANCE, 'the sentence is not framed as a refusal');
  assert.equal(copy.saveFailText('conflict'), copy.HOST_CONFLICT_GUIDANCE, 'and it needs no server message of its own');
  assert.ok(!/refused this|Change it and try again/.test(copy.saveFailText('conflict')), 'no "refused this" head and no "change it" tail');
  assert.equal(copy.saveFailCode('conflict', { status: 412 }), '', 'a known reason needs no code line');
});

test('the invalid reason carries the server rule text into the sentence, and an unknown failure shows its status in small text', () => {
  const invalid = copy.saveFailText('invalid', { message: 'host 2: tz is not a known IANA name or Windows zone ID' });
  assert.match(invalid, /tz is not a known IANA name/);
  assert.match(invalid, /Change it and try again/);
  assert.equal(copy.saveFailCode('failed', { status: 500, message: 'boom' }), 'Status 500: boom');
  assert.equal(copy.saveFailCode('failed', { status: 418 }), 'Status 418');
  assert.equal(copy.saveFailCode('locked', { status: 423 }), '', 'a known reason needs no code line');
  assert.equal(copy.saveFailCode('failed', {}), '');
  assert.match(copy.saveFailText('failed'), /could not be saved/);
  for (const reason of ['readonly', 'not-saved', 'session', 'network']) {
    assert.notEqual(copy.saveFailText(reason), copy.saveFailText('failed'), reason + ' has its own words');
  }
});

test('names with dashes, dots, digits and capitals are accepted by the same rule the server uses', () => {
  for (const name of ['BG-SRV-UK-01', 'web01.corp', 'WEB_01', '7-zip-host', 'a']) assert.equal(labelProblem(name, null), '', name);
  for (const name of ['-leading', 'has space', '']) assert.notEqual(labelProblem(name, null), '', name);
});

test('suggestZone: the zone saved for the computer, else the case zone, else none (never a guess)', () => {
  const entries = [{ label: 'BG-SRV-UK-01', tz: 'Europe/London' }, { label: 'web01', tz: '' }, { label: 'odd', tz: 'Not/AZone' }];
  assert.deepEqual(suggestZone('bg-srv-uk-01', entries, 'Asia/Dubai'), { zone: 'Europe/London', source: 'listed' });
  assert.deepEqual(suggestZone('web01', entries, 'Asia/Dubai'), { zone: 'Asia/Dubai', source: 'case' });
  assert.deepEqual(suggestZone('new-host', entries, 'Asia/Dubai'), { zone: 'Asia/Dubai', source: 'case' });
  assert.deepEqual(suggestZone('new-host', entries, ''), { zone: '', source: 'none' });
  assert.deepEqual(suggestZone('new-host', null, 'Not/AZone'), { zone: '', source: 'none' }, 'a zone that is not a zone is not offered');
  assert.deepEqual(suggestZone('odd', entries, ''), { zone: '', source: 'none' });
  assert.deepEqual(suggestZone('', entries, ''), { zone: '', source: 'none' });
});

test('the screens are wired: the Check card asks for the zone, the Result step holds the fix and Read again', () => {
  const src = (p) => fs.readFileSync(path.join(root, 'src/lib/components/importPopup', p), 'utf8');
  assert.match(src('ResultStep.svelte'), /<ResultFix/);
  assert.match(src('ResultStep.svelte'), /onReadAgain/);
  assert.match(src('ImportPopup.svelte'), /popup\.readAgain\(/);
  assert.match(src('ResultFix.svelte'), /resultReadAgain/);
  assert.match(src('FixCard.svelte'), /saveHostZone/);
  assert.match(src('FixCard.svelte'), /suggestZone/);
  assert.match(src('FixCard.svelte'), /saveFailCode/);
  assert.match(src('CheckStep.svelte'), /needsZone/);
});
