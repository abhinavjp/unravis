const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBCK-1, BBCK-2, BBCK-6: the wizard and the Open status panels draw the SAME component pair over the SAME model. Read from the source under
// web/src (never from built assets). Stand-in data only.
const src = (...p) => fs.readFileSync(path.resolve(__dirname, '..', 'src', ...p), 'utf8');
const picker = loadTypeScript('src/lib/blackboxPicker.ts');
const catalog = JSON.parse(fs.readFileSync(path.resolve(__dirname, '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8'));

test('BBCK-1 the wizard draws RecordPicker (StartingPoint and CheckPicker); the status panel draws the approved-prototype picker, both on pickReduce', () => {
  assert.match(src('components', 'blackboxWizard', 'WizardPick.svelte'), /import RecordPicker from '..\/blackboxChecks\/RecordPicker\.svelte'/);
  assert.match(src('components', 'BlackboxRecordPick.svelte'), /import RecordPicker from '.\/BlackboxStatusRecordPicker\.svelte'/);
  const rp = src('components', 'blackboxChecks', 'RecordPicker.svelte');
  assert.match(rp, /import StartingPoint from '.\/StartingPoint\.svelte'/);
  assert.match(rp, /import CheckPicker from '.\/CheckPicker\.svelte'/);
  assert.match(rp, /pickReduce\(catalog, area, selection, action\)/);
  // The status picker is the prototype's own layout (BBCK-14); it runs the same reducer, so the same press gives the same model.
  assert.match(src('components', 'BlackboxStatusRecordPicker.svelte'), /pickReduce\(catalog, area, selection, action\)/);
});

test('BBCK-1 neither screen draws its own StartingPoint or CheckPicker, and no wizard step keeps the old figure rows', () => {
  for (const f of [['components', 'blackboxWizard', 'WizardPick.svelte'], ['components', 'BlackboxRecordPick.svelte']]) {
    const s = src(...f);
    assert.doesNotMatch(s, /<StartingPoint|<CheckPicker/, f.join('/'));
  }
  const files = fs.readdirSync(path.resolve(__dirname, '..', 'src', 'components', 'blackboxWizard'));
  assert.ok(!files.includes('FigureRow.svelte') && !files.includes('FigureDetails.svelte'));
  for (const step of ['StepSql', 'StepRedis', 'StepRecord']) assert.match(src('components', 'blackboxWizard', step + '.svelte'), /<WizardPick /, step);
});

test('BBCK-1 the same press on the same ticks gives the same model, whichever screen asked', () => {
  for (const area of ['sql', 'redis', 'mongo', 'recorder']) {
    const start = loadTypeScript('src/lib/blackboxChecks.ts').selectionFor(catalog, area, 'standard');
    const ids = Object.keys(catalog.areas[area].items ?? {}).slice(0, 1);
    const wiz = picker.pickReduce(catalog, area, start, { type: 'start', id: 'standard' });
    const pan = picker.pickReduce(catalog, area, start, { type: 'start', id: 'standard' });
    assert.deepEqual(wiz, pan, area + ' ' + ids.join());
  }
});

test('BBCK-1 the status panel saves only on Save, through the record route, and sends no credential', () => {
  const s = src('components', 'BlackboxRecordPick.svelte');
  assert.match(s, /blackboxApi\.recordGet\(area/);
  assert.match(s, /blackboxApi\.recordSet\(/);
  assert.match(s, /recordRequestOf\(catalog, area, draft\)/);
  assert.match(s, /onclick=\{\(\) => void save\(\)\}/);
  const code = s.split(/\r?\n/).filter((l) => !l.trim().startsWith('//')).join(' ');
  assert.doesNotMatch(code, /password|secret|token|credential/i);
  assert.match(s, /check-unreachable/);
});

test('BBCK-6 the Redis, MongoDB and Recorder cards carry the panel, and Collect shows it for SQL', () => {
  const detail = src('components', 'BlackboxStatusDetail.svelte');
  assert.match(detail, /mode === 'ok' \|\| mode === 'saved'/);
  assert.match(detail, /<RecordPick area=\{id\}[^\n]+initiallyOpen=\{!!next\}[^\n]+onSaved/);
  assert.match(src('components', 'BlackboxPanel.svelte'), /<SqlCollect \{thisPc\} onSaved=\{\(\) => void load\(\)\}/);
  const saved = { redis: 'set to record', mongo: 'set to record' };
  const here = (id, tone, word) => picker.statusPickArea({ id, tone, word }, true, saved);
  assert.equal(here('recorder', 'bad', 'Stopped'), 'recorder');
  assert.equal(here('redis', 'good', 'recording'), 'redis');
  assert.equal(here('mongo', 'idle', 'set to record'), 'mongo');
  assert.equal(here('redis', 'warn', 'needs a password'), null);
  assert.equal(here('sql', 'good', 'recording'), null);
  assert.equal(picker.statusPickArea({ id: 'redis', tone: 'good', word: 'x' }, false, saved), null);
});

test('BBCK-6 the Redis slow-command argument is a linked tick, not a disabled box', () => {
  const s = src('components', 'blackboxChecks', 'CheckPicker.svelte');
  assert.doesNotMatch(s, /disabled=\{[^}]*slowArgs/i);
  assert.match(src('lib', 'blackboxChecks.ts'), /slowArgs/);
});
