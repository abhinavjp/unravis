const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBCK-1 and BBCK-2, model part: the What to record picker model, run on the catalog fixture the server serves
// (internal/blackbox/items/catalog.json). Stand-in data only: nothing here has been run against a real recorder.

const catalog = JSON.parse(fs.readFileSync(path.resolve(__dirname, '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8'));
const m = loadTypeScript('src/lib/blackboxChecks.ts');
const wizard = loadTypeScript('src/lib/blackboxWizard.ts');
const items = (area) => catalog.areas[area].items;
const ids = (area, pred) => items(area).filter(pred).map((i) => i.id);
const counters = ids('sql', (i) => i.kind === 'counter');
const sql = (startingPoint) => m.selectionFor(catalog, 'sql', startingPoint);
const tick = (area, sel, id, on) => m.toggle(catalog, area, sel, id, on);
const ticked = (sel) => Object.keys(sel.ticks).filter((k) => sel.ticks[k]).sort();

/* ------------------------------------------------------------------------------------------------ the fixture itself */

test('BBCK-1 fixture: four areas, unique ids, groups and needs point at things that exist', () => {
  assert.deepEqual(Object.keys(catalog.areas).sort(), ['mongo', 'recorder', 'redis', 'sql']);
  for (const area of m.AREAS) {
    const a = catalog.areas[area];
    const all = a.items.map((i) => i.id);
    assert.equal(new Set(all).size, all.length, area + ' ids are unique');
    const groups = new Set(a.groups.map((g) => g.id));
    assert.equal(groups.size, a.groups.length, area + ' group ids are unique');
    for (const i of a.items) {
      assert.ok(['always', 'check', 'counter', 'flag'].includes(i.kind), i.id + ' kind');
      assert.ok(['Light', 'Medium', 'Heavier'].includes(i.cost), i.id + ' cost');
      assert.ok(i.label && i.plain, i.id + ' has words');
      for (const n of i.needs) assert.ok(all.includes(n), i.id + ' needs ' + n + ' which exists');
      if (i.kind === 'always') assert.equal(i.group, '', i.id + ' is always on, so it has no group');
      else assert.ok(groups.has(i.group), i.id + ' group ' + i.group + ' exists');
    }
    for (const s of a.startingPoints) for (const id of s.itemIds) {
      const hit = a.items.find((i) => i.id === id);
      assert.ok(hit && hit.kind !== 'always', area + '/' + s.id + ' lists ' + id + ', a choosable item');
    }
  }
});

test('BBCK-1 fixture: SQL has 7 always-on checks, 13 Windows counters, 38 extra rows covering the 40 extras, Heaviest queries and its text', () => {
  assert.deepEqual(ids('sql', (i) => i.kind === 'always'), ['requests', 'waits', 'schedulers', 'semaphores', 'tempdb', 'filestats', 'ag']);
  assert.equal(counters.length, 13);
  assert.deepEqual(catalog.areas.sql.groups.map((g) => g.label), ['Windows counters', 'Waiting and blocking', 'Memory', 'Sessions and work', 'Disk and availability', 'Server facts', 'Heaviest queries']);
  const extras = items('sql').filter((i) => i.kind === 'check' && i.id !== 'qhash');
  assert.equal(extras.length, 38);
  const recorderIds = extras.flatMap((i) => i.recorderIds ?? [i.id]).sort();
  assert.deepEqual(recorderIds, ['agdetail', 'backups', 'blocking', 'checkdb', 'clockhands', 'clusternodes', 'connerrors', 'conns', 'cpusplit', 'deadlocks', 'exceptions', 'facts', 'factscfg', 'factsdb', 'grants', 'jobfails', 'jobsrunning', 'latches', 'locks', 'logreuse', 'mem', 'membrokers', 'memclerks', 'memnodes', 'mirroring', 'pendingio', 'perfctr', 'plancache', 'pvs', 'quorum', 'replica', 'rg', 'spinlocks', 'suspect', 'traceflags', 'trans', 'versionstore', 'vlf', 'waiting', 'workers'].sort());
  assert.equal(recorderIds.length, 40);
  const qhash = items('sql').find((i) => i.id === 'qhash');
  const qtext = items('sql').find((i) => i.id === 'qtext');
  assert.equal(qhash.cost, 'Heavier');
  assert.deepEqual(qtext.needs, ['qhash']);
  assert.equal(qtext.kind, 'flag');
});

test('BBCK-1 fixture: Redis slowArgs needs slowlog; Redis, MongoDB and Recorder rows are the ones the wizard has today', () => {
  assert.deepEqual(items('redis').find((i) => i.id === 'slowArgs').needs, ['slowlog']);
  assert.deepEqual(ids('redis', (i) => i.kind !== 'always'), ['slowlog', 'latency', 'clients', 'slowArgs']);
  assert.deepEqual(ids('mongo', () => true), ['ops', 'slow']);
  assert.deepEqual(ids('recorder', (i) => i.kind !== 'always'), ['processes', 'logsCatalogue', 'copyLogsOnSnapshot', 'facts', 'iisLog', 'counters', 'paths', 'iisRoutes', 'tcpPorts', 'autoCrashDump', 'autoServiceRestart', 'autoLowDisk', 'autoSqlBlocking']);
  assert.deepEqual(catalog.areas.sql.startingPoints.map((s) => s.id), ['standard', 'everything', 'deep']);
});

test('BBCK-1 fixture: every starting point is a real set (Standard 13 counters, Everything adds 37 rows, Deep adds qhash)', () => {
  assert.deepEqual(m.startingPointItems(catalog, 'sql', 'standard'), counters);
  assert.equal(m.startingPointItems(catalog, 'sql', 'everything').length, 13 + 37);
  assert.deepEqual(m.startingPointItems(catalog, 'sql', 'deep').slice(-1), ['qhash']);
  assert.ok(!m.startingPointItems(catalog, 'sql', 'deep').includes('qtext'));
  assert.deepEqual(m.startingPointItems(catalog, 'sql', 'nonsense'), []);
});

/* ------------------------------------------------------------------------------------------------ starting points and Custom */

test('BBCK-1 every starting point selects exactly its items and is named by its own label', () => {
  for (const area of m.AREAS) {
    for (const sp of catalog.areas[area].startingPoints) {
      const sel = m.selectionFor(catalog, area, sp.id);
      assert.deepEqual(ticked(sel), [...sp.itemIds].sort(), area + '/' + sp.id);
      const d = m.describeSelection(catalog, area, sel);
      assert.equal(d.pick, sp.id);
      assert.equal(d.label, sp.label);
      assert.equal(d.changes, 0);
      assert.equal(d.line, [sp.label + ' set.', m.liveLine(catalog, area, sel), 'Change any setting and this becomes Custom.'].filter(Boolean).join(' '));
    }
  }
});

test('BBCK-1 an unknown starting point reads as the first one', () => {
  assert.equal(m.selectionFor(catalog, 'sql', 'weird').basedOn, 'standard');
  assert.equal(m.selectionFor(catalog, 'redis', '').basedOn, 'standard');
});

test('BBCK-1 changing one tick names Custom with the starting point and the change count, and the label goes back when the ticks equal a set again', () => {
  let sel = sql('everything');
  sel = tick('sql', sel, 'locks', false).selection;
  let d = m.describeSelection(catalog, 'sql', sel);
  assert.equal(d.pick, 'custom');
  assert.equal(d.line, 'Custom, based on Everything: 1 change. 13 of 13 Windows counters. 7 always-on checks. 36 extra checks. Load: Light.');
  assert.equal(d.resetLabel, 'Start over from Everything');
  sel = tick('sql', sel, 'latches', false).selection;
  assert.equal(m.describeSelection(catalog, 'sql', sel).line, 'Custom, based on Everything: 2 changes. 13 of 13 Windows counters. 7 always-on checks. 35 extra checks. Load: Light.');
  sel = tick('sql', sel, 'locks', true).selection;
  sel = tick('sql', sel, 'latches', true).selection;
  d = m.describeSelection(catalog, 'sql', sel);
  assert.equal(d.pick, 'everything');
  assert.equal(d.line, 'Everything set. 13 of 13 Windows counters. 7 always-on checks. 37 extra checks. Load: Medium. Change any setting and this becomes Custom.');
});

test('BBCK-1 ticks that equal a different set are measured against that set', () => {
  let sel = sql('everything');
  for (const id of ids('sql', (i) => i.kind === 'check' && i.id !== 'qhash')) sel = tick('sql', sel, id, false).selection;
  const d = m.describeSelection(catalog, 'sql', sel);
  assert.equal(d.pick, 'standard');
  assert.equal(d.changes, 0);
});

test('BBCK-1 choosing Custom on purpose keeps the label Custom even when the ticks equal a set; the ticks stay', () => {
  const sel = m.pinCustom(sql('standard'));
  assert.equal(m.describeSelection(catalog, 'sql', sel).line, 'Custom, based on Standard: 0 changes. 13 of 13 Windows counters. 7 always-on checks. 0 extra checks. Load: Light.');
  assert.deepEqual(m.selectionFor(catalog, 'sql', 'standard').ticks, sel.ticks);
});

test('BBCK-1 Start over goes back to the starting point it is measured against, or to another one, and keeps the query text size', () => {
  let sel = m.withTextSize(sql('deep'), 2000);
  sel = tick('sql', sel, 'qtext', true).selection;
  sel = tick('sql', sel, 'locks', false).selection;
  const back = m.resetTo(catalog, 'sql', sel);
  assert.equal(back.basedOn, 'deep');
  assert.equal(back.pinned, false);
  assert.equal(back.textSize, 2000);
  assert.deepEqual(back.ticks, sql('deep').ticks);
  assert.deepEqual(m.resetTo(catalog, 'sql', sel, 'standard').ticks, sql('standard').ticks);
});

test('BBCK-1 an unknown id or an always-on id changes nothing', () => {
  const sel = sql('everything');
  assert.equal(tick('sql', sel, 'nope', true).selection, sel);
  const always = tick('sql', sel, 'requests', false);
  assert.equal(always.selection, sel);
  assert.equal(always.message, '');
});

/* ------------------------------------------------------------------------------------------------ linked ticks, both ways */

test('BBCK-2 ticking Text of the heaviest queries also ticks Heaviest queries and says so; unticking Heaviest queries unticks the text and says so', () => {
  const on = tick('sql', sql('everything'), 'qtext', true);
  assert.equal(on.selection.ticks.qhash, true);
  assert.equal(on.selection.ticks.qtext, true);
  assert.equal(on.message, 'Also ticked Heaviest queries, which it needs.');
  const off = tick('sql', on.selection, 'qhash', false);
  assert.equal(off.selection.ticks.qtext, false);
  assert.equal(off.message, 'Also unticked Text of the heaviest queries, which needs it.');
  assert.equal(m.describeSelection(catalog, 'sql', off.selection).pick, 'everything');
});

test('BBCK-2 no message when the needed tick is already on, or when unticking something nothing needs', () => {
  const deep = sql('deep');
  assert.equal(tick('sql', deep, 'qtext', true).message, '');
  assert.equal(tick('sql', deep, 'qtext', true).selection.ticks.qhash, true);
  assert.equal(tick('sql', sql('everything'), 'locks', false).message, '');
  assert.equal(tick('sql', sql('everything'), 'qhash', false).message, '');
});

test('BBCK-2 unticking Text of the heaviest queries leaves Heaviest queries ticked', () => {
  const sel = tick('sql', tick('sql', sql('deep'), 'qtext', true).selection, 'qtext', false).selection;
  assert.equal(sel.ticks.qhash, true);
  assert.equal(m.describeSelection(catalog, 'sql', sel).pick, 'deep');
});

test('BBCK-2 Redis: ticking the first argument also ticks Slow commands; unticking Slow commands unticks it', () => {
  const noSlow = tick('redis', m.selectionFor(catalog, 'redis', 'standard'), 'slowlog', false).selection;
  const on = tick('redis', noSlow, 'slowArgs', true);
  assert.equal(on.selection.ticks.slowlog, true);
  assert.equal(on.message, 'Also ticked ' + items('redis').find((i) => i.id === 'slowlog').label + ', which it needs.');
  const slowOff = tick('redis', on.selection, 'slowlog', false);
  assert.equal(slowOff.selection.ticks.slowArgs, false);
  assert.equal(slowOff.message, 'Also unticked ' + items('redis').find((i) => i.id === 'slowArgs').label + ', which needs it.');
});

test('BBCK-2 a toggle without a value flips the tick', () => {
  const a = tick('sql', sql('everything'), 'locks');
  assert.equal(a.selection.ticks.locks, false);
  assert.equal(tick('sql', a.selection, 'locks').selection.ticks.locks, true);
});

/* ------------------------------------------------------------------------------------------------ counters */

test('BBCK-1 the counters parent is none, some or all with "n of 13", and Tick all / Untick all move all 13', () => {
  let sel = sql('standard');
  assert.deepEqual(m.counterState(catalog, 'sql', sel), { state: 'all', on: 13, total: 13, label: '13 of 13' });
  sel = tick('sql', sel, counters[0], false).selection;
  assert.deepEqual(m.counterState(catalog, 'sql', sel), { state: 'some', on: 12, total: 13, label: '12 of 13' });
  sel = m.untickAll(catalog, 'sql', sel);
  assert.deepEqual(m.counterState(catalog, 'sql', sel), { state: 'none', on: 0, total: 13, label: '0 of 13' });
  assert.equal(m.describeSelection(catalog, 'sql', sel).pick, 'custom');
  sel = m.tickAll(catalog, 'sql', sel);
  assert.equal(m.counterState(catalog, 'sql', sel).state, 'all');
  assert.equal(m.describeSelection(catalog, 'sql', sel).pick, 'standard');
});

test('BBCK-1 Tick all and Untick all leave the checks alone', () => {
  const sel = m.untickAll(catalog, 'sql', sql('everything'));
  assert.deepEqual(ticked(sel).filter((k) => !counters.includes(k)), ticked(sql('everything')).filter((k) => !counters.includes(k)));
});

test('BBCK-1 the live line counts what is ticked, with the heaviest ticked extra as the load', () => {
  assert.equal(m.liveLine(catalog, 'sql', sql('standard')), '13 of 13 Windows counters. 7 always-on checks. 0 extra checks. Load: Light.');
  assert.equal(m.liveLine(catalog, 'sql', sql('everything')), '13 of 13 Windows counters. 7 always-on checks. 37 extra checks. Load: Medium.');
  assert.equal(m.liveLine(catalog, 'sql', sql('deep')), '13 of 13 Windows counters. 7 always-on checks. 39 extra checks. Load: Heavier.');
  const one = tick('sql', m.untickAll(catalog, 'sql', sql('standard')), 'latches', true).selection;
  assert.equal(m.liveLine(catalog, 'sql', one), '0 of 13 Windows counters. 7 always-on checks. 1 extra check. Load: Light.');
  assert.equal(m.liveLine(catalog, 'redis', m.selectionFor(catalog, 'redis', 'standard')), '');
});

test('BBCK-1 the Recorder line counts the figures of the rows that are on', () => {
  const all = catalog.areas.recorder.items.reduce((n, i) => n + i.figures.length, 0);
  const line = (sp) => m.liveLine(catalog, 'recorder', m.selectionFor(catalog, 'recorder', sp));
  assert.match(line('recommended'), new RegExp(' of ' + all + ' figures\\.$'));
  assert.ok(Number.parseInt(line('light'), 10) < Number.parseInt(line('recommended'), 10));
});

/* ------------------------------------------------------------------------------------------------ what is saved */

test('BBCK-1 Standard, Everything and Deep save only the profile, so an older recorder keeps working', () => {
  for (const p of ['standard', 'everything', 'deep']) assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sql(p)), { profile: p });
});

test('BBCK-1 Deep with Text of the heaviest queries keeps the shape the recorder already reads', () => {
  const sel = tick('sql', m.withTextSize(sql('deep'), 4000), 'qtext', true).selection;
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sel), { profile: 'deep', queryText: true, queryTextMaxChars: 4000 });
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', tick('sql', sql('deep'), 'qtext', true).selection), { profile: 'deep', queryText: true, queryTextMaxChars: 1000 });
  assert.equal(m.withTextSize(sql('deep'), 123).textSize, 1000, 'an unoffered size falls back to the default');
});

test('BBCK-1 Custom saves the starting point, the checks (query text left out) and the counters, and leaves hostCounters out when all 13 are on', () => {
  const one = tick('sql', sql('everything'), 'locks', false).selection;
  const s = m.toRecorderSettings(catalog, 'sql', one);
  assert.equal(s.profile, 'everything');
  assert.equal(s.hostCounters, undefined);
  assert.equal('hostCounters' in s, false);
  assert.ok(!s.checks.includes('locks'));
  assert.equal(s.checks.length, 38);
  assert.ok(s.checks.includes('facts') && s.checks.includes('factsdb') && s.checks.includes('factscfg'), 'Server facts is three queries, saved as three');
  assert.ok(!s.checks.includes('qtext'));
  assert.equal(s.queryText, undefined);
});

test('BBCK-1 Custom with fewer counters lists exactly the ticked ones, by the field names the recorder reads', () => {
  const sel = tick('sql', m.untickAll(catalog, 'sql', sql('standard')), 'pageLifeExpectancy', true).selection;
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sel), { profile: 'standard', checks: [], hostCounters: ['pageLifeExpectancy'] });
});

test('BBCK-1 Custom with query text on a shape that is not Deep saves checks and the text flag; qtext never goes into checks', () => {
  const sel = tick('sql', tick('sql', sql('standard'), 'locks', true).selection, 'qtext', true).selection;
  const s = m.toRecorderSettings(catalog, 'sql', sel);
  assert.deepEqual(s, { profile: 'standard', checks: ['locks', 'qhash'], queryText: true, queryTextMaxChars: 1000 });
});

test('BBCK-1 Redis and MongoDB save the profile and only the rows that differ, as the wizard does', () => {
  const r = (sp) => m.selectionFor(catalog, 'redis', sp);
  assert.deepEqual(m.toRecorderSettings(catalog, 'redis', r('standard')), { profile: 'standard' });
  assert.deepEqual(m.toRecorderSettings(catalog, 'redis', tick('redis', r('standard'), 'latency', true).selection), { profile: 'standard', latency: true });
  assert.deepEqual(m.toRecorderSettings(catalog, 'redis', tick('redis', r('everything'), 'clients', false).selection), { profile: 'everything', clients: false });
  assert.deepEqual(m.toRecorderSettings(catalog, 'redis', tick('redis', r('standard'), 'slowArgs', true).selection), { profile: 'standard', slowArgs: true });
  assert.deepEqual(m.toRecorderSettings(catalog, 'mongo', tick('mongo', m.selectionFor(catalog, 'mongo', 'everything'), 'slow', false).selection), { profile: 'everything', slow: false });
});

test('BBCK-1 Redis: what the model saves reads back as the same choice in the wizard, for every row combination', () => {
  const rows = ['slowlog', 'latency', 'clients', 'slowArgs'];
  for (const profile of ['standard', 'everything']) {
    for (let mask = 0; mask < 16; mask++) {
      let sel = m.selectionFor(catalog, 'redis', profile);
      rows.forEach((row, bit) => { sel = tick('redis', sel, row, !!(mask & (1 << bit)) && (row !== 'slowArgs' || !!(mask & 1))).selection; });
      const saved = m.toRecorderSettings(catalog, 'redis', sel);
      const w = wizard.wizardFromSettings({ ...wizard.initialState().settings, redis: saved });
      const back = wizard.wizardSelection(catalog, w, 'redis');
      for (const row of rows) assert.equal(!!back.ticks[row], !!sel.ticks[row], profile + ' mask ' + mask + ' ' + row);
      const own = wizard.buildSettings(w).redis ?? {};
      assert.equal(!!own.slowArgs, !!saved.slowArgs);
    }
  }
});

test('BBCK-1 Recorder saves the three switches, and a collector that is off as { on: false }; Recommended leaves collectors out', () => {
  const rec = (sp) => m.selectionFor(catalog, 'recorder', sp);
  assert.deepEqual(m.toRecorderSettings(catalog, 'recorder', rec('recommended')), { record: { processes: true, logsCatalogue: true, copyLogsOnSnapshot: false } });
  assert.deepEqual(m.toRecorderSettings(catalog, 'recorder', rec('light')), {
    record: { processes: false, logsCatalogue: false, copyLogsOnSnapshot: false },
    collectors: { 'host.facts': { on: false }, 'paths.files': { on: false }, 'web.iislog': { on: false } }
  });
});

/* ------------------------------------------------------------------------------------------------ reading what is saved */

test('BBCK-1 saved settings read back: what toRecorderSettings writes, fromRecorderSettings turns into the same ticks', () => {
  const cases = [
    sql('standard'), sql('everything'), sql('deep'),
    tick('sql', sql('everything'), 'locks', false).selection,
    tick('sql', sql('deep'), 'qtext', true).selection,
    m.withTextSize(tick('sql', sql('deep'), 'qtext', true).selection, 500),
    tick('sql', m.untickAll(catalog, 'sql', sql('standard')), 'pageLifeExpectancy', true).selection,
    tick('sql', sql('standard'), 'qtext', true).selection
  ];
  for (const sel of cases) {
    const saved = m.toRecorderSettings(catalog, 'sql', sel);
    const back = m.fromRecorderSettings(catalog, 'sql', { sql: saved });
    assert.deepEqual(ticked(back), ticked(sel), JSON.stringify(saved));
    assert.equal(back.textSize, sel.ticks.qtext ? sel.textSize : m.DEFAULT_TEXT_SIZE);
    assert.deepEqual(m.toRecorderSettings(catalog, 'sql', back), saved);
  }
  for (const area of ['redis', 'mongo', 'recorder']) {
    for (const sp of catalog.areas[area].startingPoints) {
      const sel = m.selectionFor(catalog, area, sp.id);
      const saved = m.toRecorderSettings(catalog, area, sel);
      const block = area === 'recorder' ? saved : { [area]: saved };
      assert.deepEqual(ticked(m.fromRecorderSettings(catalog, area, block)), ticked(sel), area + '/' + sp.id);
    }
  }
  const slowArgs = tick('redis', m.selectionFor(catalog, 'redis', 'standard'), 'slowArgs', true).selection;
  assert.deepEqual(ticked(m.fromRecorderSettings(catalog, 'redis', { redis: m.toRecorderSettings(catalog, 'redis', slowArgs) })), ticked(slowArgs));
});

test('BBCK-1 nothing saved reads as the first starting point', () => {
  for (const area of m.AREAS) {
    const sel = m.fromRecorderSettings(catalog, area, undefined);
    assert.deepEqual(ticked(sel), ticked(m.selectionFor(catalog, area, catalog.areas[area].startingPoints[0].id)), area);
  }
  assert.equal(m.describeSelection(catalog, 'sql', m.fromRecorderSettings(catalog, 'sql', {})).pick, 'standard');
});

test('BBCK-1 unknown ids, other profiles and the wrong types in saved settings are ignored, never an error', () => {
  const sel = m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'nonsense', checks: ['locks', 'health', 'loks', 7, null], hostCounters: ['pageLifeExpectancy', 'bogus'] } });
  assert.deepEqual(ticked(sel), ['locks', 'pageLifeExpectancy']);
  assert.doesNotThrow(() => m.fromRecorderSettings(catalog, 'sql', { sql: { checks: 'locks', hostCounters: 5, extras: { a: 1 } } }));
  const redis = m.fromRecorderSettings(catalog, 'redis', { redis: { profile: 'everything', slowlog: 'yes', bogus: true } });
  assert.deepEqual(ticked(redis), ['clients', 'latency', 'slowlog']);
});

test('BBCK-1 an older recorder\'s sql.extras counts as ticked, and so does the union with sql.checks', () => {
  const sel = m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'standard', extras: ['locks', 'facts'] } });
  assert.equal(sel.ticks.locks, true);
  assert.equal(sel.ticks.facts, true, 'any one of the three facts queries ticks Server facts');
  assert.equal(m.describeSelection(catalog, 'sql', sel).line, 'Custom, based on Standard: 2 changes. 13 of 13 Windows counters. 7 always-on checks. 2 extra checks. Load: Medium.');
});

test('BBCK-1 Query text counts only while Heaviest queries is on, and only an offered size is kept', () => {
  assert.equal(m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'everything', queryText: true } }).ticks.qtext, false);
  const deep = m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'deep', queryText: true, queryTextMaxChars: 2000 } });
  assert.equal(deep.ticks.qtext, true);
  assert.equal(deep.textSize, 2000);
  assert.equal(m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'deep', queryText: true, queryTextMaxChars: 777 } }).textSize, 1000);
});

test('BBCK-1 the SQL collector switched off in the saved settings reads as no Windows counters', () => {
  const sel = m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'everything' }, collectors: { 'sql.host': { on: false } } });
  assert.equal(m.counterState(catalog, 'sql', sel).state, 'none');
});

test('BBCK-1 the Recorder reads its three switches, a collector that is off, and extra counters', () => {
  const sel = m.fromRecorderSettings(catalog, 'recorder', { record: { processes: false, logsCatalogue: true, copyLogsOnSnapshot: true }, collectors: { 'paths.files': { on: false } }, counters: { extra: ['\\Memory\\Pool Nonpaged Bytes'] } });
  assert.deepEqual(ticked(sel), ['copyLogsOnSnapshot', 'counters', 'facts', 'iisLog', 'logsCatalogue']);
  assert.equal(m.describeSelection(catalog, 'recorder', sel).pick, 'custom');
});

/* ------------------------------------------------------------------------------------------------ the picker agrees with the wizard */

test('BBCK-1 Redis: the wizard reads back what the model wrote for a Custom choice, effective rows and all', () => {
  const sel = tick('redis', tick('redis', m.selectionFor(catalog, 'redis', 'standard'), 'slowArgs', true).selection, 'latency', true).selection;
  const saved = m.toRecorderSettings(catalog, 'redis', sel);
  const w = wizard.wizardFromSettings({ ...wizard.initialState().settings, redis: saved });
  const back = wizard.wizardSelection(catalog, w, 'redis');
  for (const row of ['slowlog', 'latency', 'clients', 'slowArgs']) assert.equal(back.ticks[row], sel.ticks[row], row);
  assert.deepEqual(wizard.redisRowsOn(w), ['slowlog', 'latency', 'clients', 'slowArgs'].filter((r) => sel.ticks[r]));
});

test('BBCK-1 the pages for the loader: a catalog is recognised, a broken answer is not', () => {
  const api = loadTypeScript('src/lib/blackboxItemsApi.ts', { './blackbox': { blackboxApi: {}, BlackboxError: class extends Error {} } });
  assert.equal(api.isCatalog(catalog), true);
  assert.equal(api.isCatalog(null), false);
  assert.equal(api.isCatalog({ areas: { sql: catalog.areas.sql } }), false);
  assert.equal(api.isCatalog({ areas: { ...catalog.areas, redis: { startingPoints: [], groups: [], items: [] } } }), false);
});

test('BBCK-1 loading the catalog gives the server\'s answer, or a plain sentence when it fails', async () => {
  class Refused extends Error {}
  const load = (answer) => loadTypeScript('src/lib/blackboxItemsApi.ts', { './blackbox': { blackboxApi: { items: answer }, BlackboxError: Refused } }).loadItems();
  const ok = await load(async () => catalog);
  assert.equal(ok.ok, true);
  const refused = await load(async () => { throw new Refused('Unravis could not be reached. Check that it is still running.'); });
  assert.deepEqual(refused, { ok: false, error: 'Unravis could not be reached. Check that it is still running.' });
  const odd = await load(async () => ({ nope: true }));
  assert.equal(odd.ok, false);
  assert.match(odd.error, /could not read the list/);
});

test('BBCK default-off collectors and automatic snapshots: absent is unticked, a tick saves it, an untick drops it', () => {
  const extra = ['iisRoutes', 'tcpPorts', 'autoCrashDump', 'autoServiceRestart', 'autoLowDisk', 'autoSqlBlocking'];
  const sel = m.fromRecorderSettings(catalog, 'recorder', {});
  for (const id of extra) assert.equal(sel.ticks[id], false, id);
  const plain = m.toRecorderSettings(catalog, 'recorder', sel);
  assert.equal(plain.autoSnapshot, undefined);
  assert.ok(!('web.iisroutes' in (plain.collectors ?? {})));
  for (const id of extra) sel.ticks[id] = true;
  const saved = m.toRecorderSettings(catalog, 'recorder', sel);
  assert.deepEqual(saved.collectors['web.iisroutes'], { on: true });
  assert.deepEqual(saved.collectors['host.tcpports'], { on: true });
  assert.deepEqual(saved.autoSnapshot, { crashDump: true, serviceRestart: true, lowDisk: true, sqlBlocking: true });
  const back = m.fromRecorderSettings(catalog, 'recorder', saved);
  for (const id of extra) assert.equal(back.ticks[id], true, id);
});

