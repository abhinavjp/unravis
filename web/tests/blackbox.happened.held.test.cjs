const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// What happened: held-back notes (kind "throttled") and by-design notes (kind "scheduled"), the verdict and the gap action.
// The detail of a note comes from the recorded PC, so every parse test also uses hostile input.

const h = loadTypeScript('src/lib/blackboxHappened.ts');
const { BBC_TEXT, happenedHeldCopyEntries } = loadTypeScript('src/lib/copy/blackboxChartsCopy.ts');
const { BBS_TEXT, blackboxStatusCopyEntries } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');

const base = (extra = {}) => ({
  start: '2026-11-30T08:00:00Z', end: '2026-11-30T12:00:00Z', bucketSeconds: 15, intervalSeconds: 15, samples: 900,
  lines: [], groups: [], processes: [], eventIds: [], dumps: [], gaps: [], markers: [], truncated: false,
  state: { state: 'running', label: 'Running', detail: '', tone: 'good' },
  read: { files: 1, samples: 900, torn: 0, dropped: null, missing: null }, ...extra
});
const mark = (kind, detail, t = '2026-11-30T10:40:00Z') => ({ t, kind, detail });
const only = (m) => h.happenedItems(base({ markers: [m] }));

test('every held-back reason gets a plain title, its chip and its help text', () => {
  const want = {
    'own-cpu': 'recorder at its limit', 'read-cap': 'recorder at its limit', 'own-heap': "recorder's own memory",
    'own-private': "recorder's own memory", 'still-running': 'last read still running', failing: 'will retry'
  };
  for (const [reason, chip] of Object.entries(want)) {
    const group = reason === 'read-cap' ? 'events' : 'proc10';
    const { items } = only(mark('throttled', reason + ':' + group));
    assert.equal(items.length, 1, reason);
    assert.equal(items[0].kind, 'held');
    assert.equal(items[0].tone, 'info');
    assert.equal(items[0].chip, chip, reason);
    assert.match(items[0].title, /^Held back: /);
    assert.equal(items[0].detail, h.HELD_REASONS[reason].why);
    assert.match(items[0].detail, /Nothing for you to do/);
  }
  assert.equal(only(mark('throttled', 'failing:clr')).items[0].detail,
    'The recorder skipped this reading after three failures. It tries again by itself. The main readings (processor, memory, disk, network) carried on. Nothing for you to do now.');
  assert.equal(only(mark('throttled', 'read-cap:events')).items[0].title, 'Held back: Windows events');
});

test('an unknown group still shows the reading as held back, with no group name', () => {
  const it = only(mark('throttled', 'own-cpu:zzzNew')).items[0];
  assert.equal(it.title, 'Reading held back');
  assert.equal(it.chip, 'recorder at its limit');
});

test('a held-back detail that does not fit the fixed format shows the fixed cannot-show sentence and never echoes the text', () => {
  const hostile = ['<img src=x onerror=alert(1)>', 'own-cpu:<img src=x onerror=alert(1)>', 'own-cpu:' + 'a'.repeat(33), 'someday-new-reason:facts', 'OWN-CPU:facts', 'own-cpu', ':', 'own-cpu:facts\nextra', '', '__proto__:facts', 'constructor:facts', 'toString:facts', undefined, 42, null, { a: 1 }];
  for (const detail of hostile) {
    const { items } = only(mark('throttled', detail));
    assert.equal(items.length, 1);
    assert.equal(items[0].kind, 'held');
    // BL-AUD-081: the fixed sentence of the prototype, never the recorded text.
    assert.equal(items[0].detail, h.HELD_WHY_UNKNOWN, String(detail));
    assert.equal(items[0].chip, '');
    assert.equal(items[0].title, 'Reading held back');
    assert.ok(!JSON.stringify(items).includes('onerror'), 'markup is not repeated');
  }
});

test('a by-design note is parsed for the three real groups and listed apart from the held-back notes', () => {
  const r = h.happenedItems(base({ markers: [
    mark('scheduled', 'facts:3600', '2026-11-30T08:12:00Z'), mark('scheduled', 'paths:3600', '2026-11-30T08:12:00Z'), mark('scheduled', 'sqlLog:60', '2026-11-30T08:13:00Z'),
    mark('scheduled', 'facts:3600', '2026-11-30T09:12:00Z'), mark('throttled', 'own-cpu:proc10')
  ] }));
  assert.deepEqual(r.byDesign.parts.map((p) => [p.part, p.every]), [['Log and settings file locations', 'once an hour'], ['Server details', 'once an hour'], ['SQL Server error log', 'once a minute']]);
  assert.equal(r.byDesign.ignored, 0);
  assert.deepEqual(r.items.map((i) => i.kind), ['held'], 'by-design notes are not in the list of notes');
  assert.equal(h.heldSummary(r.items).count, 1, 'the held-back count never includes by-design notes');
  const one = h.noteItem(mark('scheduled', 'sqlLog:60'), 0);
  assert.equal(one.kind, 'scheduled');
  assert.equal(one.tone, 'info');
  assert.equal(one.title, 'SQL Server error log is read less often, by design');
  assert.equal(one.detail, 'Some readings are taken less often by design, so gaps in them are normal.');
  assert.equal(h.everyWords(7200), 'every 2 hours');
  assert.equal(h.everyWords(900), 'every 15 minutes');
  assert.equal(h.everyWords(45), 'every 45 seconds');
  assert.equal(h.everyWords(1), 'every second');
});

test('a by-design detail that does not fit, or names an unknown group, shows no detail and is only counted', () => {
  for (const detail of ['facts:soon', 'facts:0', 'facts:86401', 'facts:3600:1', '<img src=x onerror=alert(1)>:60', 'facts', '', '__proto__:60', undefined, 7]) {
    const it = h.noteItem(mark('scheduled', detail), 0);
    assert.equal(it.kind, 'scheduled');
    assert.equal(it.detail, '', String(detail));
    assert.equal(it.title, 'Some readings are read less often, by design');
  }
  // a well-formed detail for a part this copy does not know keeps the fixed sentence but gets no part name and no line of its own
  const unknown = h.noteItem(mark('scheduled', 'constructor:60'), 0);
  assert.equal(unknown.title, 'Some readings are read less often, by design');
  assert.equal(unknown.group, undefined);
  const r = h.happenedItems(base({ markers: [mark('scheduled', 'facts:soon'), mark('scheduled', 'newGroup:60'), mark('scheduled', 'facts:3600')] }));
  assert.equal(r.byDesign.parts.length, 1);
  assert.equal(r.byDesign.ignored, 2);
  assert.equal(r.items.length, 0);
  assert.equal(BBC_TEXT.byDesignIgnored(1), '1 more normal gap is not shown here.');
});

test('the held-back count and the split by chip come from the listed notes; the split shows only when reasons differ', () => {
  const same = h.happenedItems(base({ markers: [mark('throttled', 'own-cpu:proc10'), mark('throttled', 'read-cap:events', '2026-11-30T10:41:00Z')] }));
  assert.deepEqual(h.heldSummary(same.items), { count: 2, split: [] }, 'two reasons with one chip are one reason');
  const mixed = h.happenedItems(base({ markers: [
    mark('throttled', 'failing:clr', '2026-11-30T11:20:00Z'), mark('throttled', 'failing:clr', '2026-11-30T11:30:00Z'), mark('throttled', 'own-heap:aspnet', '2026-11-30T11:40:00Z'),
    mark('throttled', 'own-cpu:proc10', '2026-11-30T10:40:00Z'), mark('throttled', 'junk', '2026-11-30T10:41:00Z')
  ] }));
  assert.deepEqual(h.heldSummary(mixed.items), { count: 5, split: [
    { chip: 'recorder at its limit', count: 1 }, { chip: "recorder's own memory", count: 1 }, { chip: 'will retry', count: 2 }, { chip: 'reason not shown', count: 1 }
  ] });
  assert.deepEqual(h.heldSummary([]), { count: 0, split: [] });
  assert.deepEqual(h.heldSummary(h.happenedItems(base({ markers: [mark('throttled', 'failing:clr')] })).items), { count: 1, split: [] });
});

test('the held-back summary words are singular for one and plural otherwise', () => {
  assert.equal(BBC_TEXT.heldCount(1), '1 reading was held back.');
  assert.equal(BBC_TEXT.heldCount(2), '2 readings were held back.');
  assert.equal(BBC_TEXT.heldCount(0), '0 readings were held back.');
  assert.equal(BBS_TEXT.heldInRecording(1), '1 reading was held back in the recording. See What happened.');
  assert.equal(BBS_TEXT.heldInRecording(4), '4 readings were held back in the recording. See What happened.');
});

test('the verdict is shown only when the recording state says running and nothing else points the other way', () => {
  assert.deepEqual(h.recorderVerdict(base()), { ok: true, problem: '' });
  for (const state of ['stopped', 'running-late', 'disk-low', 'incomplete', 'clock-differs', 'unreachable', '']) {
    const v = h.recorderVerdict(base({ state: { state, label: 'Some state', detail: 'Some detail', tone: 'warn' } }));
    assert.equal(v.ok, false, state);
    assert.equal(v.problem, 'Some state: Some detail');
  }
  assert.equal(h.recorderVerdict(base({ read: { files: 2, samples: 1, torn: 0, dropped: ['a.jsonl'], missing: null } })).ok, false, 'files that could not be read');
  assert.deepEqual(h.recorderVerdict(base({ state: undefined })), { ok: false, problem: '' });
  assert.deepEqual(h.recorderVerdict(null), { ok: false, problem: '' });
  assert.equal(h.recorderVerdict(base({ state: { state: 'stopped', label: '<img src=x onerror=alert(1)>', detail: '', tone: 'bad' } })).problem.includes('/'), false, 'only a safe, short text');
  assert.equal(BBC_TEXT.verdictOk, 'The recorder is working normally. Nothing to do about the recorder.');
  assert.equal(BBC_TEXT.verdictScope, 'This is about the recorder only. For the server itself, read the charts and the Windows events.');
  assert.equal(BBS_TEXT.verdictOk, BBC_TEXT.verdictOk);
  assert.equal(BBS_TEXT.verdictScope, BBC_TEXT.verdictScope);
});

test('lookups use own properties only: a prototype name as a kind, a reason or a group does not leak', () => {
  for (const name of ['__proto__', 'constructor', 'toString', 'hasOwnProperty', 'valueOf']) {
    assert.equal(h.partName(name), undefined, name);
    assert.equal(h.parseHeldDetail(name + ':facts'), null, name);
    const parses = /^[A-Za-z0-9]+$/.test(name);
    assert.equal(h.parseHeldDetail('own-cpu:' + name)?.group, parses ? name : undefined);
    assert.equal(h.partName(h.parseHeldDetail('own-cpu:' + name)?.group), undefined, 'a group that parses still has no name');
    assert.equal(h.parseScheduledDetail(name + ':60')?.group, parses ? name : undefined);
    const it = h.noteItem(mark(name, name), 0);
    assert.match(it.title, /^Recorder note: /);
    assert.equal(it.detail, '');
    const held = h.noteItem(mark('throttled', 'own-cpu:' + name), 1);
    assert.equal(held.title, 'Reading held back');
    const sched = h.noteItem(mark('scheduled', name + ':60'), 2);
    assert.equal(sched.title, 'Some readings are read less often, by design');
    assert.equal(sched.group, undefined);
  }
});

test('a restart gap says the stop was clean only when the recording confirms it, and finds Windows events near it', () => {
  const gap = { from: '2026-11-30T10:21:00Z', to: '2026-11-30T10:35:00Z', seconds: 840, cause: 'restart' };
  const clean = h.happenedItems(base({ gaps: [gap], markers: [mark('restart', 'after-stop', '2026-11-30T10:35:05Z')] }));
  assert.equal(clean.items.length, 1, 'the restart note and the gap are one row');
  assert.equal(clean.items[0].clean, true);
  // BL-AUD-081: a gap the recording confirms as a clean stop has the same title as a clean restart note.
  assert.equal(clean.items[0].title, 'Clean stop and restart');
  assert.equal(h.happenedItems(base({ gaps: [gap], markers: [mark('restart', 'after-crash', '2026-11-30T10:35:05Z')] })).items[0].title, 'The recorder was stopped and started again', 'an unconfirmed stop keeps its own title');
  assert.equal(h.happenedItems(base({ gaps: [gap] })).items[0].title, 'The recorder was stopped and started again');
  assert.equal(h.happenedItems(base({ gaps: [gap], markers: [mark('restart', 'after-crash', '2026-11-30T10:35:05Z')] })).items[0].clean, undefined);
  assert.equal(h.happenedItems(base({ gaps: [gap], markers: [mark('restart', '<b>x</b>', '2026-11-30T10:35:05Z')] })).items[0].clean, undefined);
  assert.equal(h.happenedItems(base({ gaps: [gap] })).items[0].clean, undefined);
  assert.equal(BBC_TEXT.gapVerdict('10:21', '10:35', h.lengthWords(840)), 'The recorder stopped at 10:21 and started again at 10:35 (14 min).');
  assert.equal(BBC_TEXT.gapClean, 'The stop was clean.');
  const it = clean.items[0];
  const dot = (iso) => ({ t: Date.parse(iso) });
  assert.deepEqual(h.nearbyEventTimes(it, [dot('2026-11-30T10:21:30Z'), dot('2026-11-30T10:35:00Z'), dot('2026-11-30T09:00:00Z'), dot('2026-11-30T10:21:30Z')]).map((t) => new Date(t).toISOString()), ['2026-11-30T10:21:30.000Z', '2026-11-30T10:35:00.000Z']);
  assert.deepEqual(h.nearbyEventTimes(it, [dot('2026-11-30T09:00:00Z')]), []);
  assert.deepEqual(h.nearbyEventTimes({ ...it, kind: 'late' }, [dot('2026-11-30T10:21:30Z')]), [], 'only a restart or a crash gets the action');
  assert.equal(BBC_TEXT.showNear(h.andList(['10:21', '10:35'])), 'Show Windows events near 10:21 and 10:35');
  assert.equal(h.andList(['a', 'b', 'c']), 'a, b and c');
});

test('every new string passes the copy lint, with no double spaces and no jargon words', () => {
  const entries = [...happenedHeldCopyEntries(), ...blackboxStatusCopyEntries().filter((e) => /verdict|held/.test(e.id))];
  for (const [reason, v] of Object.entries(h.HELD_REASONS)) entries.push({ id: 'held.' + reason + '.why', text: v.why }, { id: 'held.' + reason + '.chip', text: v.chip });
  entries.push({ id: 'held.title', text: 'Held back: Server details' }, { id: 'held.unknown', text: h.HELD_WHY_UNKNOWN }, { id: 'sched.title', text: 'Server details is read less often, by design' }, { id: 'sched.note', text: h.SCHEDULED_NOTE });
  assert.ok(entries.length > 30);
  assert.deepEqual(lintScreenStrings(entries, []), []);
  for (const e of entries) {
    assert.ok(!/\s{2,}/.test(e.text) && e.text === e.text.trim(), e.id);
    assert.doesNotMatch(e.text, /\b(sample|samples|probe|collector|agent|throttl\w*)\b/i, e.id + ' uses a code word');
  }
});

test('the view prints these notes as plain text, in the planned order, with no new timers or listeners', () => {
  const v = read('src/components/BlackboxCharts.svelte');
  assert.doesNotMatch(v, /\{@html|innerHTML/);
  assert.match(v, /<details class="bbc-quiet" bind:open=\{byDesignOpen\}>/);
  assert.match(v, /aria-expanded=\{helpOpen === it\.id\}/);
  assert.match(v, /<details class="bbc-lanes" open=\{lanesUsed\}>/);
  assert.match(v, /T\.lanesUsed : T\.lanesEmpty/);
  assert.ok(v.indexOf('T.happenedList') < v.indexOf('T.happenedTimeline}</h3>'), 'Recorder notes come above the timeline');
  assert.match(v, /\.bbc-gap-action \{ width: 100%; min-height: 44px; \}/, 'full width and 44 px high on a narrow screen');
  assert.match(v, /\.bbc-win-title:focus \{ outline/);
  const after = v.slice(v.indexOf("view === 'happened'}"));
  assert.doesNotMatch(after, /setInterval|setTimeout|new MutationObserver|new IntersectionObserver/);
  assert.doesNotMatch(v, /Start the tutorial|tourSeen/);
});
