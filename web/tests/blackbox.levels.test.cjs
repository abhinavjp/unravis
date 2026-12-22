const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1018 level picker, model part: the six levels, their costs, the Process list rule, the request, and the words. The catalog is the
// fixture the server serves. Stand-in data: nothing here has been run against a real recorder.

const catalog = JSON.parse(fs.readFileSync(path.resolve(__dirname, '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8'));
const lv = loadTypeScript('src/lib/blackboxLevels.ts');
const p = loadTypeScript('src/lib/blackboxPicker.ts');
const cap = loadTypeScript('src/lib/blackboxStatusCapture.ts');
const view = (processScope, selected = ['processes', 'logsCatalogue']) => ({ area: 'recorder', startingPoint: '', basedOn: '', custom: false, changes: 0, selected, ...(processScope === undefined ? {} : { processScope }) });
const saved = (level, selected) => p.selectionFromRecord(catalog, 'recorder', view(level, selected));

test('BL1018 levels: six levels in order with the measured costs and days', () => {
  assert.deepEqual(lv.LEVELS.map((l) => l.v), ['top5', 'top10', 'top20', 'top50', 'top100', 'all']);
  assert.deepEqual(lv.LEVELS.map((l) => l.day), [7, 14, 26, 61, 117, 490]);
  assert.deepEqual(lv.LEVELS.map((l) => l.days), [7, 7, 7, 7, 7, 4]);
  assert.equal(lv.levelLabel('top10'), 'Top 10 (default)');
  assert.equal(lv.levelLabel('all'), 'Every program (safety limit 600)');
  assert.equal(lv.levelCost('top50'), '61 MB a day');
});

test('BL1018 levels: an absent value, the old word top and an unknown value all read as Top 10', () => {
  for (const v of [undefined, null, '', 'top', 'top10', 'top7', 'everything']) assert.equal(lv.normalizeLevel(v), 'top10', String(v));
  assert.equal(lv.normalizeLevel('all'), 'all');
  assert.equal(saved(undefined).processScope, 'top10');
  assert.equal(saved('top').processScope, 'top10');
  assert.equal(saved('top50').processScope, 'top50');
});

test('BL1018 levels: choosing a level changes only the level and marks it as different from what is saved', () => {
  const s = saved('top10');
  const r = p.pickReduce(catalog, 'recorder', s, { type: 'scope', level: 'top50' });
  assert.equal(r.selection.processScope, 'top50');
  assert.deepEqual(r.selection.ticks, s.ticks);
  assert.equal(lv.scopeChanged(s, r.selection), true);
  assert.equal(lv.scopeChanged(s, p.pickReduce(catalog, 'recorder', r.selection, { type: 'scope', level: 'top10' }).selection), false);
});

test('BL1018 levels: unticking Process list sends a chosen level back to Top 10 and says so; ticking it again says it is still Top 10', () => {
  const s = p.pickReduce(catalog, 'recorder', saved('top10'), { type: 'scope', level: 'top50' }).selection;
  const off = p.pickReduce(catalog, 'recorder', s, { type: 'toggle', id: 'processes', on: false });
  assert.equal(off.selection.ticks.processes, false);
  assert.equal(off.selection.processScope, 'top10');
  assert.equal(off.message, lv.LV.cascade);
  assert.equal(off.tie.text, lv.LV.cascade);
  const on = p.pickReduce(catalog, 'recorder', off.selection, { type: 'toggle', id: 'processes', on: true });
  assert.equal(on.selection.processScope, 'top10', 'the old pick does not come back');
  assert.equal(on.message, lv.LV.still);
  const again = p.pickReduce(catalog, 'recorder', on.selection, { type: 'toggle', id: 'processes', on: false });
  assert.equal(again.message, '', 'nothing was reset the second time: the level is already Top 10');
});

test('BL1018 levels: the level survives a starting-point change and a reset', () => {
  const s = p.pickReduce(catalog, 'recorder', saved('top10'), { type: 'scope', level: 'top100' }).selection;
  const first = catalog.areas.recorder.startingPoints[0].id;
  assert.equal(p.pickReduce(catalog, 'recorder', s, { type: 'start', id: first }).selection.processScope, 'top100');
  assert.equal(p.pickReduce(catalog, 'recorder', s, { type: 'reset' }).selection.processScope, 'top100');
});

test('BL1018 levels: a starting point without Process list also sends the level back to Top 10', () => {
  const s = p.pickReduce(catalog, 'recorder', saved('top10'), { type: 'scope', level: 'top20' }).selection;
  const without = catalog.areas.recorder.startingPoints.find((sp) => !(sp.ids || sp.items || []).includes('processes') && sp.id !== 'custom');
  if (!without) return;
  const r = p.pickReduce(catalog, 'recorder', s, { type: 'start', id: without.id });
  if (!r.selection.ticks.processes) assert.equal(r.selection.processScope, 'top10');
});

test('BL1018 levels: the pending words name the level and its cost, and Every program says what it means', () => {
  assert.equal(lv.LV.pending('top10', 'top10'), '');
  assert.equal(lv.LV.pending('top10', 'top50'), 'Not saved yet. Press Save to record the Top 50, about 61 MB a day.');
  assert.match(lv.LV.pending('top10', 'all'), /every running program each time it records, about 490 MB a day\. Press Save to confirm\.$/);
  assert.equal(lv.LV.pending('all', 'top10'), 'Not saved yet. Press Save to go back to the Top 10, about 14 MB a day.');
});

test('BL1018 levels: the saved strip for Every program names the previous level and the disk cost', () => {
  assert.equal(lv.LV.savedStrip('top20', 'all'), 'Every program is now recorded, about 490 MB of disk a day. To go back, pick Top 20 and press Save.');
  assert.equal(lv.LV.savedStrip('all', 'top10'), 'Back to the Top 10.');
  assert.equal(lv.LV.savedStrip('top10', 'top50'), 'Now recording the Top 50, about 61 MB a day.');
  assert.equal(lv.LV.changed('top10', 'top50'), 'Changed: How many programs to record, Top 10 (14 MB a day) to Top 50 (61 MB a day)');
});

test('BL1018 levels: an older recorder is judged only when it answered with a list that leaves the word out', () => {
  assert.equal(lv.recorderTooOldForLevels(undefined), false);
  assert.equal(lv.recorderTooOldForLevels([]), false);
  assert.equal(lv.recorderTooOldForLevels(['sql.textPurge']), true);
  assert.equal(lv.recorderTooOldForLevels(['sql.textPurge', 'record.processScope']), false);
});

test('BL1018 levels: whole settings carry the level, an explicit top10 included (the route keeps the saved level when the key is absent), and the route never writes the default', () => {
  const settings = { collectors: {}, counters: { extra: [] }, logPaths: [], intervalSeconds: 15, record: { processes: true, logsCatalogue: true, copyLogsOnSnapshot: false } };
  const fields = { every: 15, folders: '', counters: '' };
  const withLevel = cap.settingsWithCapture(catalog, settings, saved('top50'), fields);
  assert.equal(withLevel.record.processScope, 'top50');
  const plain = cap.settingsWithCapture(catalog, settings, saved('top10'), fields);
  assert.equal(plain.record.processScope, 'top10');
  // The collectors come from the catalog's rows: unticking IIS request logs writes web.iislog off and leaves the others absent (on).
  const noIis = saved('top10', ['processes', 'logsCatalogue', 'facts', 'paths']);
  assert.equal(noIis.ticks.iisLog, false);
  assert.deepEqual(cap.settingsWithCapture(catalog, settings, noIis, fields).collectors, { 'web.iislog': { on: false } });
});

test('BL1018 levels: every sentence on the screen is plain: under 22 words, no MCP or Code mode', () => {
  const all = [lv.LV.needsList, lv.LV.tooOld, lv.LV.cascade, lv.LV.still, lv.LV.reasonFor('all'), lv.LV.all, lv.LV.back, lv.LV.listOff, lv.LV.legend];
  for (const text of all) {
    assert.ok(text.split(/\s+/).length <= 22, text);
    assert.doesNotMatch(text, /MCP|Code mode/i);
  }
});
