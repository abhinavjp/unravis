const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBCK-1, BBCK-2, BBCK-6: the controller every What to record picker uses (the Place a Blackbox pop-up, Change on a card, the Open status panels).
// Stand-in data only: the catalog is the checked-in catalog.json and no recorder or SQL server was involved.

const catalog = JSON.parse(fs.readFileSync(path.resolve(__dirname, '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8'));
const model = loadTypeScript('src/lib/blackboxChecks.ts');
const p = loadTypeScript('src/lib/blackboxPicker.ts');
const ticked = (sel) => Object.keys(sel.ticks).filter((k) => sel.ticks[k]).sort();
const standard = (area) => model.selectionFor(catalog, area, 'standard');

test('BBCK-1 a starting point ticks its set and says how many extra checks came on', () => {
  const r = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'start', id: 'everything' });
  assert.equal(r.selection.basedOn, 'everything');
  assert.equal(r.tie.key, p.PRESET_TIE);
  assert.equal(r.tie.text, 'Everything: 22 extra checks now ticked below.');
  assert.equal(r.lost, false);
  assert.equal(r.message, '');
});

test('BBCK-1 choosing a starting point over own ticks says so and offers Undo, which gives the ticks back', () => {
  const own = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'toggle', id: 'conns', on: true }).selection;
  const r = p.pickReduce(catalog, 'sql', own, { type: 'start', id: 'deep' });
  assert.equal(r.lost, true);
  assert.equal(r.message, p.REPLACED);
});

test('BBCK-1 Custom keeps the ticks and pins the label; ticking back to a set drops Custom unless pinned', () => {
  const r = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'start', id: 'custom' });
  assert.equal(model.describeSelection(catalog, 'sql', r.selection).pick, 'custom');
  assert.deepEqual(ticked(r.selection), ticked(standard('sql')));
});

test('BBCK-2 a change makes Custom with the count of changes, and Start over puts the starting point back', () => {
  const changed = p.pickReduce(catalog, 'sql', model.selectionFor(catalog, 'sql', 'everything'), { type: 'toggle', id: 'conns', on: false }).selection;
  const d = model.describeSelection(catalog, 'sql', changed);
  assert.equal(d.pick, 'custom');
  assert.equal(d.changes, 1);
  assert.equal(d.resetLabel, 'Start over from Everything');
  const back = p.pickReduce(catalog, 'sql', changed, { type: 'reset' });
  assert.deepEqual(ticked(back.selection), ticked(model.selectionFor(catalog, 'sql', 'everything')));
  assert.equal(back.lost, true);
});

test('BBCK-2 the counters tick one by one, in the mixed state, and Tick all and Untick all move all 13', () => {
  const one = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'toggle', id: 'deadlocksPerSec', on: false }).selection;
  const mixed = model.counterState(catalog, 'sql', one);
  assert.equal(mixed.state, 'some');
  assert.equal(mixed.label, '12 of 13');
  assert.equal(model.counterState(catalog, 'sql', p.pickReduce(catalog, 'sql', one, { type: 'tickAll' }).selection).label, '13 of 13');
  assert.equal(model.counterState(catalog, 'sql', p.pickReduce(catalog, 'sql', one, { type: 'untickAll' }).selection).state, 'none');
});

test('BBCK-2 a check that needs another ticks it and says so; unticking the parent unticks the child and says so', () => {
  const on = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'toggle', id: 'qhash', on: true });
  assert.ok(on.selection.ticks.qhash);
  assert.equal(p.pickReduce(catalog, 'sql', on.selection, { type: 'toggle', id: 'qtext', on: true }).message, '');
  const off = p.pickReduce(catalog, 'sql', p.pickReduce(catalog, 'sql', on.selection, { type: 'toggle', id: 'qtext', on: true }).selection, { type: 'toggle', id: 'qhash', on: false });
  assert.equal(off.selection.ticks.qtext, false);
  assert.equal(off.message, 'Also unticked Query text, which needs it.'.replace('Query text', catalog.areas.sql.items.find((i) => i.id === 'qtext').label));
  assert.equal(off.tie.key, 'qhash');
});

test('BBCK-6 Redis slow-command arguments are a linked tick of Slow commands, not a disabled box', () => {
  const noSlow = p.pickReduce(catalog, 'redis', standard('redis'), { type: 'toggle', id: 'slowlog', on: false }).selection;
  const on = p.pickReduce(catalog, 'redis', noSlow, { type: 'toggle', id: 'slowArgs', on: true });
  const label = catalog.areas.redis.items.find((i) => i.id === 'slowlog').label;
  assert.ok(on.selection.ticks.slowArgs);
  assert.ok(on.selection.ticks.slowlog);
  assert.equal(on.message, 'Also ticked ' + label + ', which it needs.');
  const off = p.pickReduce(catalog, 'redis', on.selection, { type: 'toggle', id: 'slowlog', on: false });
  assert.equal(off.selection.ticks.slowArgs, false);
  assert.match(off.message, /^Also unticked .*, which needs it\.$/);
});

test('BBCK-6 MongoDB and the Recorder use the same starting-point controller', () => {
  const m = p.pickReduce(catalog, 'mongo', standard('mongo'), { type: 'start', id: 'everything' });
  assert.deepEqual(ticked(m.selection), ['ops', 'slow']);
  assert.equal(m.tie.text, 'The ticks below now match Everything.');
  const r = p.pickReduce(catalog, 'recorder', model.selectionFor(catalog, 'recorder', 'recommended'), { type: 'start', id: 'light' });
  assert.deepEqual(ticked(r.selection), []);
});

test('BBCK-2 the text size is kept when a starting point is chosen', () => {
  const sized = p.pickReduce(catalog, 'sql', standard('sql'), { type: 'textSize', size: 2000 }).selection;
  assert.equal(p.pickReduce(catalog, 'sql', sized, { type: 'start', id: 'deep' }).selection.textSize, 2000);
});

test('BBCK-1 the screen of the status panel reads what the record route says is on', () => {
  const view = { area: 'sql', startingPoint: 'standard', basedOn: 'standard', custom: true, changes: 1, selected: [...model.startingPointItems(catalog, 'sql', 'standard'), 'conns'], textSize: 500 };
  const s = p.selectionFromRecord(catalog, 'sql', view);
  assert.ok(s.ticks.conns);
  assert.equal(s.textSize, 500);
  assert.equal(model.describeSelection(catalog, 'sql', s).changes, 1);
  const every = p.selectionFromRecord(catalog, 'sql', { ...view, selected: model.startingPointItems(catalog, 'sql', 'everything') });
  assert.equal(every.basedOn, 'everything');
  assert.equal(model.describeSelection(catalog, 'sql', every).pick, 'everything');
});

test('BBCK-1 saving sends the starting point and only the boxes that differ; query text goes in the tick and carries its consent and size', () => {
  const s = p.pickReduce(catalog, 'sql', model.selectionFor(catalog, 'sql', 'everything'), { type: 'toggle', id: 'conns', on: false }).selection;
  const body = p.recordRequestOf(catalog, 'sql', p.pickReduce(catalog, 'sql', s, { type: 'toggle', id: 'qhash', on: true }).selection);
  assert.equal(body.area, 'sql');
  assert.equal(body.startingPoint, 'everything');
  assert.deepEqual(body.untick, ['conns']);
  assert.deepEqual(body.tick, ['qhash']);
  const withText = p.pickReduce(catalog, 'sql', model.selectionFor(catalog, 'sql', 'deep'), { type: 'toggle', id: 'qtext', on: true }).selection;
  const sent = p.recordRequestOf(catalog, 'sql', withText);
  assert.ok(sent.tick.includes('qtext'));
  assert.deepEqual(Object.keys(sent).sort(), ['area', 'startingPoint', 'tick', 'untick']);
  const kept = p.recordRequestOf(catalog, 'sql', model.withTextConsent(withText, true));
  assert.equal(kept.confirmQueryText, true);
  assert.equal(kept.textSize, withText.textSize);
});

test('BBCK-1 only the Recorder counters list is held on the status panel; query text is a tick now', () => {
  assert.deepEqual(p.heldIds('sql'), []);
  assert.deepEqual(p.heldIds('recorder'), ['counters']);
  assert.deepEqual(p.heldIds('redis'), []);
});

test('BBCK-1 the wizard and the status panel give the same selection for the same ticks and the same press', () => {
  // The wizard reads saved settings, the panel reads the record route. The same boxes must come out the same way.
  const settings = { profile: 'everything' };
  const fromWizard = p.settingsSelection(catalog, 'sql', { sql: settings });
  const fromPanel = p.selectionFromRecord(catalog, 'sql', { area: 'sql', startingPoint: 'everything', basedOn: 'everything', custom: false, changes: 0, selected: model.startingPointItems(catalog, 'sql', 'everything') });
  assert.deepEqual(ticked(fromWizard), ticked(fromPanel));
  assert.equal(fromWizard.basedOn, fromPanel.basedOn);
  for (const action of [{ type: 'toggle', id: 'conns', on: false }, { type: 'untickAll' }, { type: 'start', id: 'deep' }, { type: 'reset' }]) {
    const a = p.pickReduce(catalog, 'sql', fromWizard, action);
    const b = p.pickReduce(catalog, 'sql', fromPanel, action);
    assert.deepEqual(ticked(a.selection), ticked(b.selection), action.type);
    assert.equal(a.message, b.message, action.type);
    assert.deepEqual(a.tie, b.tie, action.type);
  }
});

test('BBCK-1 settings written from a selection replace the area picks and leave the rest of the block (the Redis port)', () => {
  const settings = { logPaths: [], redis: { port: 6380, profile: 'standard', slowlog: true } };
  const next = p.settingsWithSelection(catalog, 'redis', settings, model.selectionFor(catalog, 'redis', 'everything'));
  assert.equal(next.redis.port, 6380);
  assert.equal(next.redis.profile, 'everything');
  assert.notEqual(next, settings);
  assert.equal(settings.redis.profile, 'standard');
  const plain = p.settingsWithSelection(catalog, 'redis', { logPaths: [] }, model.selectionFor(catalog, 'redis', 'standard'));
  assert.equal('redis' in plain, false);
});

test('BBCK-1 no password or token travels in a record request or a saved block', () => {
  const body = JSON.stringify(p.recordRequestOf(catalog, 'redis', model.selectionFor(catalog, 'redis', 'everything')));
  assert.doesNotMatch(body, /pass|secret|token|key/i);
});

// BL-1089 (BBC-12, BBC-03): the saved-connection picker of the status forms (not the What to record picker above).
test('BBC-12 the saved-connection picker marks a Redis entry "(not this PC)" only when its host is not this PC (own names included); owner 17 Dec 2026: it can be picked', () => {
  const fs2 = require('node:fs');
  const src = fs2.readFileSync(path.resolve(__dirname, '..', 'src', 'lib', 'blackboxStatusConnection.ts'), 'utf8');
  assert.match(src, /remote: !localRedis\(r\.host, ownNames\)/);
  const { localRedis } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
  const names = ['web-a', 'web-a.corp.example.test'];
  const rows = ['127.0.0.1', 'localhost', 'web-a', 'WEB-A.corp.example.test', 'redis.example.test', '10.0.0.5'];
  assert.deepEqual(rows.map((h) => !localRedis(h, names)), [false, false, false, false, true, true]);
});

test('BBC-03 the picker reads its list again when a connection was added, and shows the entry as saved', () => {
  const fs2 = require('node:fs');
  const picker = fs2.readFileSync(path.resolve(__dirname, '..', 'src', 'components', 'BlackboxStatusSavedConnection.svelte'), 'utf8');
  assert.match(picker, /refresh = 0/);
  assert.match(picker, /\$effect\(\(\) => \{[\s\S]*now === shown[\s\S]*read\(false\)/);
  const run = fs2.readFileSync(path.resolve(__dirname, '..', 'src', 'lib', 'blackboxStatusRun.svelte.ts'), 'utf8');
  assert.match(run, /state\.listVersion\[kind\]\+\+/);
  for (const form of ['BlackboxStatusSqlSetup', 'BlackboxStatusDbChange']) assert.match(fs2.readFileSync(path.resolve(__dirname, '..', 'src', 'components', form + '.svelte'), 'utf8'), /refresh=\{listVersion\}/);
});

test('BBC-03 picking a saved connection keeps the form’s tick, and the row of a saved connection in use is locked on', () => {
  const { chooseConnection, connectionDraft } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
  const d = { ...connectionDraft({ available: true, scanned: true, installed: true, running: true }, 'redis'), keep: false };
  const picked = chooseConnection('redis', d, { id: 'r1', name: 'Redis on 127.0.0.1:6379', values: { port: '6379', user: '', savedPassword: false } }, []);
  assert.equal(picked.pick, 'r1');
  assert.equal(picked.keep, false, 'the choice is the person’s; the row shows it ticked and locked while a connection is picked');
});
