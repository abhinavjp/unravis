const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1178: "Find the cause" in the Blackbox charts (docs/prototypes/blackbox-investigate, layout A). The answer is the engine's
// (POST /api/blackbox/{id}/suspects, internal/correlate); the page gives it plain words and keeps its order. These tests read the
// source under web/src and the engine's source, never a built copy.
const c = loadTypeScript('src/lib/blackboxCause.ts');
const { CauseRun } = loadTypeScript('src/lib/blackboxCauseRun.svelte.ts');
const copy = loadTypeScript('src/lib/copy/blackboxCauseCopy.ts');
const T = copy.CAUSE_TEXT;
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8').replace(/\r\n/g, '\n');
const engine = ['correlate.go', 'host.go', 'apps.go', 'routes.go', 'engines.go', 'dblogs.go'].map((f) => read('../internal/correlate/' + f)).join('\n');
const engineIds = [...engine.matchAll(/Suspect\{ID: "([A-Za-z]+)"/g)].map((m) => m[1]);

const at = (hm) => '2026-12-25T' + hm + ':00Z';
const ms = (hm) => Date.parse(at(hm));
const sus = (id, verdict, more = {}) => ({ id, title: 'Engine title of ' + id, verdict, why: 'Engine reason of ' + id + '.', evidence: [], evidenceTotal: 0, evidenceCut: false, collections: [], ...more });
const named = (id, first, evidence = [], more = {}) => sus(id, 'named', { firstSeen: at(first), evidence, evidenceTotal: evidence.length, ...more });
const ev = (hm, say, key) => ({ t: at(hm), collection: 'x', key, say });
const answer = (suspects, more = {}) => c.readCauseAnswer({
  start: at('14:05'), end: at('14:30'), compareStart: at('13:40'), compareEnd: at('14:05'), state: { state: 'running' }, read: { files: 1, samples: 100, torn: 0, dropped: [], missing: [] },
  suspects, links: [], ruledOut: [], ...more
});
const every = (verdict, reason) => engineIds.map((id) => sus(id, verdict, reason ? { reason } : {}));

test('BL-1178 the page has plain words for every check of the engine, and says the engine\'s count', () => {
  assert.equal(engineIds.length, 20);
  assert.equal(new Set(engineIds).size, 20);
  assert.equal(c.CAUSE_COUNT, engineIds.length);
  for (const map of ['CAUSE_PLAIN', 'CAUSE_AREA', 'CAUSE_NEXT']) assert.deepEqual(Object.keys(copy[map]).sort(), [...engineIds].sort(), map);
  for (const map of ['CAUSE_OUT', 'CAUSE_DOOR', 'CAUSE_FACT', 'CAUSE_MORE', 'CAUSE_QUIET']) for (const id of Object.keys(copy[map])) assert.ok(engineIds.includes(id), map + ' ' + id);
  for (const id of Object.keys(c.CAUSE_NUMBERS)) assert.ok(engineIds.includes(id), id);
  // Redis and MongoDB can only stand out or be "cannot tell": the page has no "ruled out" words for them.
  assert.equal('redis' in copy.CAUSE_OUT, false);
  assert.equal('mongo' in copy.CAUSE_OUT, false);
  // A finding whose next step is empty has a doorway instead.
  for (const [id, next] of Object.entries(copy.CAUSE_NEXT)) if (!next) assert.ok(copy.CAUSE_DOOR[id], id);
  assert.equal(T.thenChecks(c.CAUSE_COUNT), 'Unravis then checks 20 usual causes.');
  assert.equal(T.checking(c.CAUSE_COUNT), 'Checking 20 usual causes…');
});

test('BL-1178 the SQL checks and the reason codes are the engine\'s own lists', () => {
  const sqlOnly = /var sqlOnly = map\[string\]bool\{([^}]*)\}/.exec(engine)[1];
  assert.deepEqual([...sqlOnly.matchAll(/"([A-Za-z]+)": true/g)].map((m) => m[1]).sort(), [...c.SQL_CHECKS].sort());
  const state = read('../internal/blackbox/state/state.go');
  const word = (name) => new RegExp(name + '\\s+(?:State\\s+)?= "([a-z_]+)"').exec(state)[1];
  const codes = [word('StateNoData'), word('StateDisabled'), word('StateInsufficientPermissions'), word('StateServiceUnavailable'), word('ReasonStale'), word('ReasonPartial'),
    /ReasonInconclusive = "([a-z_]+)"/.exec(engine)[1], /ReasonNoComparison = "([a-z_]+)"/.exec(engine)[1], /ReasonNoNewLines = "([a-z_]+)"/.exec(engine)[1], /ReasonLogMissing = "([a-z_]+)"/.exec(engine)[1]];
  assert.deepEqual(Object.keys(copy.CAUSE_REASON).sort(), [...codes].sort());
  // The engine lists exactly these, no more.
  assert.equal(/return \[\]string\{([^}]*)\}/.exec(engine.slice(engine.indexOf('func Reasons()')))[1].split(',').length, codes.length);
  for (const v of ['Named      = "named"', 'RuledOut   = "ruled_out"', 'CannotTell = "cannot_tell"']) assert.ok(engine.includes(v), v);
  assert.deepEqual([c.NAMED, c.RULED_OUT, c.CANNOT_TELL], ['named', 'ruled_out', 'cannot_tell']);
  // The route's own limit is the page's limit.
  assert.ok(read('../internal/server/blackbox_suspects.go').includes('const bbSuspectsMaxWindow = 24 * time.Hour'));
  assert.equal(c.MAX_WINDOW_MS, 24 * 3_600_000);
});

test('BL-1178 the numbers on a card are read from the engine\'s own sentences', () => {
  for (const format of ['"Highest processor reading: %.0f%% of the whole machine."', '"A disk transfer took %.0f ms on average."', 'took up to %.1f s or longer."', 'had waited %s ', '"Used %s of processor in %d executions since the reading before."',
    'return fmt.Sprintf("%.1f s", float64(us)/1e6)', '"Windows logged event %d from %s %.0f time(s) in the incident window']) assert.ok(engine.includes(format), format);
  const a = answer([
    named('hostCpu', '14:06', [ev('14:06', 'Processor time became busy and stayed busy from here.', 'sqlservr'), ev('14:06', 'Highest processor reading: 97% of the whole machine. The busiest process then used 73%.', 'sqlservr')], { key: 'sqlservr', afterOnsetSeconds: 0 }),
    named('hostDisk', '14:06', [ev('14:06', 'A disk transfer took 31 ms on average.', 'MsMpEng'), ev('14:09', 'A disk transfer took 45 ms on average.', 'MsMpEng')], { key: 'MsMpEng', afterOnsetSeconds: -60 }),
    named('webRequests', '14:06', [ev('14:06', "The slowest twentieth of the site's requests took up to 7.9 s or longer.", 'orders.example.com'), ev('14:07', '12 of 300 requests since the reading before were answered 503 (service unavailable).', 'orders.example.com')], { key: 'orders.example.com', afterOnsetSeconds: 0 }),
    named('sqlBlocking', '14:10', [ev('14:10', 'Session 71 had waited 38.4 s behind session 55 at the head of the chain.', '0x0011223344556677')], { key: '0x0011223344556677', afterOnsetSeconds: 240 }),
    named('sqlQueryCost', '14:10', [ev('14:10', 'Used 212.6 s of processor in 40 executions since the reading before.', '0x0011223344556677')], { key: '0x0011223344556677' }),
    named('appPool', '14:12', [ev('14:12', 'Windows logged an application-pool recycle, failure or stop.', 'WAS 5011')], { key: 'OrdersPool', afterOnsetSeconds: 30 })
  ]);
  const by = Object.fromEntries(a.suspects.map((s) => [s.id, s]));
  assert.deepEqual(a.suspects.map((s) => c.causeFact(s).text), ['97% busy', '45 ms per transfer', '5 in 100 took 7.9 s', 'one task waited 38 s', '213 s of processor in 5 min', 'OrdersPool']);
  assert.ok(a.suspects.every((s) => c.causeFact(s).hint));
  // Details: bars for two or more numbers, the other readings as sentences, a known program by its plain name.
  const disk = c.causeDetails(by.hostDisk);
  assert.deepEqual([disk.bars.map((b) => b.v), disk.unit, disk.top, disk.lines.length, disk.more], [[31, 45], 'ms', 45, 0, 'Windows antivirus (MsMpEng) moved the most data then.']);
  // The processor's readings are the number on the card: Details lists no sentence for them (as the approved prototype has it).
  const cpu = c.causeDetails(by.hostCpu);
  assert.deepEqual([cpu.bars.length, cpu.lines.length, cpu.more, cpu.top], [0, 0, 'SQL Server (sqlservr) was the busiest program.', 100]);
  // A reading that is the number on the card is not said again as a sentence; the other readings are.
  const web = c.causeDetails(by.webRequests);
  assert.deepEqual([web.more, web.lines.map((l) => l.say), web.queryCode], ['Slowest website: orders.example.com.', ['12 of 300 requests since the reading before were answered 503 (service unavailable).'], '']);
  // A Windows event source is said by the server's everyday word when the charts' answer has one, else as recorded.
  const stalls = answer([named('hostDisk', '14:06', [ev('14:06', 'Windows logged event 153 from disk 12 time(s) in the incident window.', 'disk 153')], { key: 'disk 153' })]).suspects[0];
  assert.deepEqual(c.causeDetails(stalls, (name) => ({ disk: 'Disk' })[name] ?? '').lines.map((l) => l.say), ['Windows event 153 (Disk), 12 times.']);
  assert.deepEqual(c.causeDetails(stalls).lines.map((l) => l.say), ['Windows event 153 (disk), 12 times.']);
  // A query is its fingerprint: the code is shown, never as part of a sentence.
  const block = c.causeDetails(by.sqlBlocking);
  assert.deepEqual([block.queryCode, block.more], ['0x0011223344556677', 'Give them this query code. It held the others up.']);
  // How long before or after the processor got busy.
  assert.deepEqual(a.suspects.map((s) => c.causeTiming(s)), ['', '1 min before the processor got busy.', '', '4 min after the processor got busy.', 'At its worst, at least twice what it used before.', '30 s after the processor got busy.']);
});

test('BL-1178 a finding without a number has none, and a Windows event is said by its own reading', () => {
  const say = 'Windows logged event 129 from storvsc 4 time(s) in the incident window, first at 08:10:00 UTC. It means: the storage driver gave up waiting for a disk and reset it.';
  const a = answer([named('hostDisk', '14:10', [ev('14:10', say, 'storvsc 129')], { key: 'storvsc 129' }), named('crashDump', '14:20', [ev('14:20', 'A memory dump file was written.', 'w3wp.exe')], { key: 'w3wp.exe' }),
    named('aCheckFromLater', '14:21', [ev('14:21', 'Something new was seen.')])]);
  const [disk, crash, later] = a.suspects;
  assert.deepEqual(c.causeFact(disk), { text: 'Windows recorded stalls', hint: '' });
  assert.deepEqual(c.causeFact(crash), { text: '', hint: '' });
  const d = c.causeDetails(disk);
  assert.equal(d.more, '');
  assert.deepEqual(d.lines.map((l) => l.say), ['Windows event 129 (storvsc), 4 times.']);
  assert.equal(c.causeSay('Windows logged event 153 from disk 1 time(s) in the incident window, first at 08:19:00 UTC.'), 'Windows event 153 (disk), 1 time.');
  assert.equal(c.causeSay('The same query got a new execution plan.'), 'The same query began running a new way.');
  assert.equal(c.causeSay('Any other sentence of the engine.'), 'Any other sentence of the engine.');
  // A check this page does not know is shown with the engine's words, and marked on the processor chart.
  assert.deepEqual([c.causeFact(later).text, c.causeDetails(later).more, c.causeFields(later.id), later.title], ['', '', ['cpu'], 'Engine title of aCheckFromLater']);
});

test('BL-1178 the order and the verdicts are the engine\'s: the page never ranks a finding', () => {
  const list = [sus('network', 'ruled_out'), named('sqlDeadlock', '14:20'), sus('redis', 'cannot_tell', { reason: 'no_data' }), named('hostDisk', '14:06'), named('webRequests', '14:06'), named('hostCpu', '14:07'), sus('later', 'a_verdict_from_later')];
  const plain = answer(list);
  const g = c.causeGroups(plain);
  assert.deepEqual(g.named.map((s) => s.id), ['sqlDeadlock', 'hostDisk', 'webRequests', 'hostCpu']);
  assert.deepEqual(g.ruled.map((s) => s.id), ['network']);
  // A verdict this page does not know is never drawn as fine.
  assert.deepEqual(g.cannot.map((s) => s.id), ['redis', 'later']);
  // No shared minute: the first two in the engine's order, the others after them in the engine's order.
  const first = c.causeLead(plain);
  assert.deepEqual([first.lead.map((s) => s.id), first.rest.map((s) => s.id), first.linked], [['sqlDeadlock', 'hostDisk'], ['webRequests', 'hostCpu'], false]);
  // The engine's earliest shared minute picks where to start: at most three, in the engine's order.
  const linked = answer(list, { links: [{ a: 'hostCpu', b: 'sqlDeadlock', minute: at('14:20'), say: '' }, { a: 'hostDisk', b: 'webRequests', minute: at('14:06'), say: '' }] });
  const start = c.causeLead(linked);
  assert.deepEqual([start.lead.map((s) => s.id), start.rest.map((s) => s.id), start.linked], [['hostDisk', 'webRequests'], ['sqlDeadlock', 'hostCpu'], true]);
  assert.equal(T.startWith(2), 'Start with these two.');
  assert.equal(T.startWith(3), 'Start with these three.');
  assert.equal(c.causeTitle(plain), '4 things stand out');
  assert.equal(c.causeTitle(answer([named('hostCpu', '14:06')])), '1 thing stands out');
  assert.equal(T.showMore(5), 'Show 5 more');
});

test('BL-1178 "cannot tell" has a plain reason for each code, and an unknown code shows the engine\'s own words', () => {
  const why = (id, reason) => c.causeWhy(answer([sus(id, 'cannot_tell', { reason })]).suspects[0]);
  assert.equal(why('hostMemory', 'no_data'), 'Not recorded: off, or not on this server.');
  assert.equal(why('sqlBlocking', 'disabled'), 'Switched off.');
  assert.equal(why('sqlBlocking', 'insufficient_permissions'), 'Needs an administrator.');
  assert.equal(why('mongo', 'service_unavailable'), 'That server did not answer.');
  assert.equal(why('hostCpu', 'stale'), 'The recording stops before the end.');
  assert.equal(why('hostCpu', 'partial'), 'Not fully read.');
  // With the line "Part was unreadable." above the findings, the check says the same words (prototype, plainWhy).
  assert.equal(c.causeWhy(answer([sus('hostCpu', 'cannot_tell', { reason: 'partial' })]).suspects[0], false, true), 'Part was unreadable.');
  assert.equal(c.causeWhy(answer([sus('hostCpu', 'cannot_tell', { reason: 'stale' })]).suspects[0], false, true), 'The recording stops before the end.');
  assert.equal(why('hostDisk', 'inconclusive'), 'Raised a little, not clearly.');
  assert.equal(why('hostDisk', 'no_comparison'), 'No earlier recording to compare with.');
  assert.equal(why('hostDisk', 'a_code_from_later'), 'Engine reason of hostDisk.');
  assert.equal(why('hostDisk', ''), 'Engine reason of hostDisk.');
  // A more exact sentence is used only when nothing was recorded or nothing was clear, never over "not allowed" or "switched off".
  assert.equal(why('crashDump', 'no_data'), 'No crash file was recorded. There may be one.');
  assert.equal(why('crashDump', 'insufficient_permissions'), 'Needs an administrator.');
  assert.equal(why('sqlLogin', 'no_data'), 'No new log line. Check the log on the server.');
  assert.equal(why('sqlErrors', 'disabled'), 'Switched off.');
  assert.equal(why('redis', 'inconclusive'), 'Nothing slow recorded, but maybe not fully read.');
  assert.equal(why('redis', 'no_data'), 'Not recorded: off, or not on this server.');
  assert.equal(why('redis', 'service_unavailable'), 'That server did not answer.');
});

test('BL-1178 SQL not recorded, SQL not allowed, a part unread and nothing recorded are told apart from the answer', () => {
  const set = (reasons) => answer(engineIds.map((id) => (c.SQL_CHECKS.includes(id) ? sus(id, 'cannot_tell', { reason: reasons[c.SQL_CHECKS.indexOf(id)] }) : sus(id, 'ruled_out'))));
  assert.equal(c.causeSql(set(['no_data', 'no_data', 'disabled', 'no_data'])), 'off');
  assert.equal(c.causeSql(set(['no_data', 'insufficient_permissions', 'no_data', 'no_data'])), 'locked');
  // One SQL check that was read (here: only partly) means SQL Server is recorded.
  assert.equal(c.causeSql(set(['no_data', 'partial', 'no_data', 'no_data'])), '');
  assert.equal(c.causeSql(answer(every('ruled_out'))), '');
  assert.equal(c.causeSql(answer([sus('hostCpu', 'ruled_out')])), '');

  const none = answer(every('cannot_tell', 'no_data'));
  assert.equal(c.causeUnrecorded(none), true);
  assert.equal(c.causeTitle(none), 'Nothing was recorded then');
  const partly = answer(every('cannot_tell', 'no_data').map((s) => (s.id === 'hostCpu' ? { ...s, reason: 'partial' } : s)));
  assert.equal(c.causeUnrecorded(partly), false);
  assert.equal(c.causeTitle(partly), 'Nothing stands out');
  // "Nothing stands out" counts what was read in full and what cannot tell; it never says all is fine.
  const quiet = answer(engineIds.map((id, i) => (i < 11 ? sus(id, 'ruled_out') : sus(id, 'cannot_tell', { reason: 'no_data' }))));
  const g = c.causeGroups(quiet);
  assert.equal(T.readInFull(g.ruled.length, quiet.suspects.length, g.cannot.length), '11 of 20 checks were read in full and showed nothing. 9 cannot tell.');
  assert.doesNotMatch(Object.values(T).filter((v) => typeof v === 'string').join(' '), /all (is )?fine|healthy|no problems?\b/i);

  assert.equal(answer([]).unread, false);
  assert.equal(answer([], { read: { torn: 0, dropped: ['bb-20261225-14.ndjson'], missing: [] } }).unread, true);
  assert.equal(answer([], { read: { torn: 2, dropped: [], missing: [] } }).unread, true);
  assert.equal(answer([], { state: { state: 'stopped' } }).state, 'stopped');
  assert.equal(T.stopped('14:39'), 'The recorder was stopped. Last reading: 14:39.');
});

test('BL-1178 marks and details say how many readings of how many when the engine cut the list', () => {
  const readings = [91, 97, 93, 96, 99, 94, 92, 98].map((v, i) => ev('14:0' + (i + 1), 'A disk transfer took ' + v + ' ms on average.', 'sqlservr'));
  const cutList = answer([named('hostDisk', '14:01', [...readings.slice(0, 6), ev('14:03', 'Windows logged event 153 from disk 2 time(s) in the incident window, first at 14:03:10 UTC.', 'disk 153'), ev('14:04', 'Another sentence.', '')], { evidenceTotal: 18, evidenceCut: true })]).suspects[0];
  const m = c.causeMarks(cutList);
  assert.deepEqual([m.times.length, m.shown, m.total, m.cut], [6, 6, 16, true]);
  assert.equal(T.markedCut(m.shown, m.total), 'Marked: 6 of 16, first and highest.');
  assert.deepEqual(c.causeDetails(cutList).cut, { shown: 8, total: 18 });
  assert.equal(T.cutReadings(8, 18), 'The first and the highest, 8 of 18 readings.');
  // The number on the card is the highest reading the answer lists.
  assert.equal(c.causeFact(cutList).text, '99 ms per transfer');
  const whole = answer([named('crashDump', '14:20', [ev('14:20', 'A memory dump file was written.', 'a.dmp'), ev('14:20', 'A memory dump file was written.', 'b.dmp'), ev('14:25', 'A memory dump file was written.', 'c.dmp')])]).suspects[0];
  const w = c.causeMarks(whole);
  assert.deepEqual([w.times, w.shown, w.cut], [[ms('14:20'), ms('14:25')], 2, false]);
  assert.equal(c.causeDetails(whole).cut, null);
  assert.equal(T.marked(1), 'Marked: 1 reading.');
  assert.equal(T.marked(2), 'Marked: 2 readings.');
});

test('BL-1178 text recorded on the server is made safe, and an answer in another shape is refused', () => {
  const a = answer([named('crashDump', '14:20', [ev('14:20', 'A memory dump\u202e file was\nwritten.', 'C:\\dumps\\<img src=x onerror=alert(1)>.dmp')], { key: 'C:\\dumps\\<img src=x onerror=alert(1)>.dmp', title: 'A title\u0000 on\ttwo\nlines', why: 'x'.repeat(900) })]);
  const s = a.suspects[0];
  // A file name only, no folder; no control or direction characters; one line; cut short. It is printed as text by the page.
  assert.equal(s.key, '<img src=x onerror=alert(1)>.dmp');
  assert.equal(s.evidence[0].key, '<img src=x onerror=alert(1)>.dmp');
  assert.equal(s.evidence[0].say, 'A memory dump file was written.');
  assert.equal(s.title, 'A title on two lines');
  assert.equal(s.why.length, 600);
  // The approved prototype has no sentence about the crashed program in Details; the file name is never put into one.
  assert.equal(c.causeDetails(s).more, '');
  assert.deepEqual(c.causeDetails(s).lines.map((l) => l.say), ['A memory dump file was written.']);
  for (const bad of [null, 'text', [], {}, { suspects: [] }, { start: at('14:05'), end: 'never', suspects: [] }, { start: at('14:05'), end: at('14:30'), suspects: [{ id: 7, verdict: 'named' }] }, { start: at('14:05'), end: at('14:30'), suspects: 'none' }]) assert.equal(c.readCauseAnswer(bad), null);
  // Missing lists and readings without a time do not break the page.
  const thin = c.readCauseAnswer({ start: at('14:05'), end: at('14:30'), suspects: [{ id: 'hostCpu', verdict: 'named', evidence: [{ say: 'no time' }, null] }] });
  assert.deepEqual([thin.suspects[0].evidence, thin.suspects[0].firstSeen, thin.links, thin.state, thin.unread], [[], null, [], '', false]);
});

test('BL-1178 the page shows no SQL statement text, no HTML from the answer and no link', () => {
  const panel = read('src/components/BlackboxCause.svelte');
  const charts = read('src/components/BlackboxCharts.svelte');
  assert.doesNotMatch(panel, /\{@html/);
  assert.doesNotMatch(panel, /<a[\s>]|href=/);
  assert.doesNotMatch(panel, /innerHTML/);
  // The page keeps a fixed set of fields of the answer: a statement, were one ever sent beside them, is dropped when the answer is read.
  const SENTINEL = 'SELECT secret_column FROM payroll';
  const extra = { text: SENTINEL, statement: SENTINEL, sql: SENTINEL, query: { text: SENTINEL } };
  const kept = answer([{ ...named('sqlQueryCost', '14:10', [{ ...ev('14:10', 'Used 212.6 s of processor in 40 executions since the reading before.', '0x0011223344556677'), ...extra }], { key: '0x0011223344556677' }), ...extra }], extra);
  assert.equal(JSON.stringify(kept).includes('secret_column'), false);
  assert.equal(JSON.stringify(c.causeDetails(kept.suspects[0])).includes('secret_column'), false);
  // The mark and the window on the chart carry fixed words, never recorded text.
  assert.match(charts, /name: CT\.windowLabel/);
  assert.match(charts, /name: CT\.markLabel/);
  // No list of Blackbox group or collection names lives in this door: fewer than three matrix names appear as literals in its files.
  const matrix = JSON.parse(read('../docs/blackbox/collection-matrix.json'));
  const names = new Set();
  const walk = (v, key) => { if (Array.isArray(v)) v.forEach((x) => walk(x, key)); else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) walk(x, k); else if (typeof v === 'string' && (key === 'collection' || key === 'group') && v) names.add(v); };
  walk(matrix, '');
  assert.ok(names.size > 20);
  for (const file of ['src/lib/blackboxCause.ts', 'src/lib/blackboxCauseRun.svelte.ts', 'src/lib/copy/blackboxCauseCopy.ts', 'src/components/BlackboxCause.svelte']) {
    const hits = new Set([...read(file).matchAll(/"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)'/g)].map((m) => m[1] ?? m[2]).filter((s) => names.has(s)));
    assert.ok(hits.size < 3, file + ': ' + [...hits].join(', '));
  }
});

test('BL-1178 the two time boxes: a wrong order, an empty box and a time off the chart are named before anything is sent', () => {
  const range = { startMs: Date.parse('2026-12-25T14:00:20Z'), endMs: Date.parse('2026-12-25T15:00:20Z') };
  // The boxes are text boxes, as the approved prototype has them: a time as a person writes it.
  assert.deepEqual(c.readTimes('14:05', '14:30', 'UTC', range), { startMs: ms('14:05'), endMs: ms('14:30') });
  for (const [from, to] of [['14.05', '14.30'], ['1405', '1430'], [' 14:05 ', '14:30 '], ['25 Dec 14:05', '25 Dec 14:30'], ['25 dec 14:05', '25 December 1430']]) {
    assert.deepEqual(c.readTimes(from, to, 'UTC', range), { startMs: ms('14:05'), endMs: ms('14:30') }, from + ' to ' + to);
  }
  assert.deepEqual(c.readTimes('14:30', '14:05', 'UTC', range), { error: 'order' });
  assert.deepEqual(c.readTimes('14:30', '14:30', 'UTC', range), { error: 'order' });
  assert.deepEqual(c.readTimes('', '14:05', 'UTC', range), { error: 'missing' });
  assert.deepEqual(c.readTimes('14:05', '   ', 'UTC', range), { error: 'missing' });
  for (const bad of ['half past two', '25:00', '14:60', '14:5', '2pm', '14:05:30', '2026-12-25T14:05']) assert.deepEqual(c.readTimes('14:05', bad, 'UTC', range), { error: 'bad' }, bad);
  assert.deepEqual(c.readTimes('13:05', '14:30', 'UTC', range), { error: 'outside' });
  assert.deepEqual(c.readTimes('14:05', '15:30', 'UTC', range), { error: 'outside' });
  // A day that is not the chart's day is not on the chart.
  assert.deepEqual(c.readTimes('24 Dec 14:05', '14:30', 'UTC', range), { error: 'outside' });
  // The boxes hold whole minutes: the minute the range starts in is on the chart, and is what is checked.
  assert.deepEqual(c.readTimes('14:00', '15:00', 'UTC', range), { startMs: ms('14:00'), endMs: ms('15:00') });
  assert.deepEqual(c.readTimes('14:00', '15:01', 'UTC', range), { startMs: ms('14:00'), endMs: range.endMs });
  // The boxes are wall time in the chosen zone.
  const summer = { startMs: Date.parse('2026-07-01T13:00:00Z'), endMs: Date.parse('2026-07-01T14:00:00Z') };
  assert.deepEqual(c.readTimes('14:05', '14:30', 'Europe/London', summer), { startMs: Date.parse('2026-07-01T13:05:00Z'), endMs: Date.parse('2026-07-01T13:30:00Z') });
  assert.deepEqual(Object.keys(T.errors).sort(), ['bad', 'missing', 'order', 'outside']);
  // A range that covers two days: the boxes say the day, a time without one is the latest such time on the chart, and a To at or
  // before From means From on the day before.
  const two = { startMs: Date.parse('2026-12-24T15:00:00Z'), endMs: Date.parse('2026-12-25T15:00:00Z') };
  assert.equal(c.rangeDated(two, 'UTC'), true);
  assert.equal(c.rangeDated(range, 'UTC'), false);
  assert.deepEqual([c.causeBox(two.startMs, 'UTC', two), c.causeBox(ms('14:05'), 'UTC', range), c.causeBox(Date.parse('2026-12-24T23:50:00Z'), 'UTC', range), c.causeClock(two.startMs, 'UTC')], ['24 Dec 15:00', '14:05', '24 Dec 23:50', '15:00']);
  assert.deepEqual(c.readTimes('24 Dec 15:00', '25 Dec 15:00', 'UTC', two), two);
  assert.deepEqual(c.readTimes('22:00', '02:00', 'UTC', two), { startMs: Date.parse('2026-12-24T22:00:00Z'), endMs: Date.parse('2026-12-25T02:00:00Z') });
  assert.deepEqual(c.readTimes('09:00', '10:00', 'UTC', two), { startMs: Date.parse('2026-12-25T09:00:00Z'), endMs: Date.parse('2026-12-25T10:00:00Z') });
  assert.deepEqual(c.readTimes('25 Dec 10:00', '25 Dec 09:00', 'UTC', two), { error: 'order' });
  // What a box holds is read back as the same moment.
  for (const r of [range, two]) for (const t of [r.startMs + 5 * 60_000 - (r.startMs % 60_000), r.endMs - (r.endMs % 60_000)]) {
    const read = c.readTimes(c.causeBox(r.startMs - (r.startMs % 60_000) + 60_000, 'UTC', r), c.causeBox(t, 'UTC', r), 'UTC', r);
    assert.equal(read.endMs, t);
  }

  assert.equal(c.fitsRange({ startMs: ms('14:05'), endMs: ms('14:30') }, range), true);
  assert.equal(c.fitsRange({ startMs: range.startMs - 20_000, endMs: range.endMs }, range), true);
  assert.equal(c.fitsRange({ startMs: ms('13:05'), endMs: ms('14:30') }, range), false);
  // A drag is whole minutes inside the range; a slip of the hand (under a sixtieth of the range) is not a time.
  assert.deepEqual(c.dragTimes(ms('14:30') + 20_000, ms('14:05') - 10_000, range), { startMs: ms('14:05'), endMs: ms('14:30') });
  assert.equal(c.dragTimes(ms('14:05'), ms('14:05') + 30_000, range), null);
  assert.deepEqual(c.dragTimes(ms('13:00'), ms('14:10'), range), { startMs: range.startMs, endMs: ms('14:10') });
});

test('BL-1178 the charts drawn for an answer: processor, disk and web first, then the charts of the findings to start with', () => {
  // The web chart is how long the slowest 5 in 100 requests took (the IIS request log), as the approved prototype draws it.
  const lines = ['cpu', 'diskMs', 'memCommit', 'http.A.currentQueueSize', 'iisLog.W3SVC1.p95Ms', 'iisLog.W3SVC2.p95Ms', 'iisLog.W3SVC3.p95Ms', 'iisLog.W3SVC4.p95Ms', 'iisLog.W3SVC1.maxMs', 'sqlDmv.requests.blocked', 'sqlDmv.health.deadlocks', 'tcp.retransmitsPerSec'].map((key) => ({ key }));
  assert.deepEqual(c.causeChartKeys(null, lines), ['cpu', 'diskMs', 'iisLog.W3SVC1.p95Ms', 'iisLog.W3SVC2.p95Ms', 'iisLog.W3SVC3.p95Ms']);
  assert.deepEqual([c.causeFields('webRequests'), c.causeFields('appPool')], [[c.WEB_FIELD], [c.WEB_FIELD]]);
  const a = answer([named('sqlBlocking', '14:06'), named('hostMemory', '14:07'), named('network', '14:20')]);
  assert.deepEqual(c.causeChartKeys(a, lines).slice(5), ['sqlDmv.requests.blocked', 'memCommit']);
  // "Chart" on a later finding adds its chart at the end: the others do not move.
  assert.deepEqual(c.causeChartKeys(a, lines, 'network').slice(5), ['sqlDmv.requests.blocked', 'memCommit', 'tcp.retransmitsPerSec']);
  assert.deepEqual(c.fieldKeys(['deadlocks', 'nothingRecorded'], lines), ['sqlDmv.health.deadlocks']);
});

function makeRun(reply) {
  const sent = [];
  const run = new CauseRun({
    read: (body, signal) => { sent.push(body); return reply(body, signal, sent.length); },
    box: (v, range) => c.causeBox(v, 'UTC', range), zone: () => 'UTC', failure: (e) => 'Refused: ' + e.message, badAnswer: 'Unknown shape.'
  });
  return { run, sent };
}
const RANGE = { startMs: ms('14:00'), endMs: ms('15:00') };
const body = (suspects = [named('hostCpu', '14:06')]) => ({ start: at('14:05'), end: at('14:30'), compareStart: at('13:40'), compareEnd: at('14:05'), suspects, links: [] });

test('BL-1178 the boxes hold the range shown, then the checked time; a wrong time shows no answer and sends nothing', async () => {
  const { run, sent } = makeRun(async () => body());
  run.rangeChanged(RANGE);
  assert.deepEqual([run.from, run.to, run.status, run.shown], ['14:00', '15:00', 'first', null]);
  run.from = '14:05';
  run.to = '14:30';
  run.submit(RANGE);
  assert.equal(run.status, 'loading');
  await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([run.status, run.shown.suspects.length, sent], ['answer', 1, [{ start: '2026-12-25T14:05:00.000Z', end: '2026-12-25T14:30:00.000Z' }]]);
  // From after To: the text stays, the answer for the other time is not shown, nothing is sent; Swap them fixes it.
  run.from = '14:30';
  run.to = '14:05';
  run.submit(RANGE);
  assert.deepEqual([run.error, run.shown, run.from, sent.length], ['order', null, '14:30', 1]);
  run.swap(RANGE);
  assert.deepEqual([run.error, run.from, run.to, sent.length], ['', '14:05', '14:30', 2]);
  await Promise.resolve(); await Promise.resolve();
  assert.equal(run.shown.suspects.length, 1);
  run.to = '';
  run.submit(RANGE);
  assert.deepEqual([run.error, run.shown, sent.length], ['missing', null, 2]);
});

test('BL-1178 a time over 24 hours is not sent; a new range keeps a time that still fits and names one it cleared', async () => {
  const { run, sent } = makeRun(async () => body());
  const week = { startMs: Date.parse('2026-12-18T15:00:00Z'), endMs: ms('15:00') };
  run.rangeChanged(week);
  run.submit(week);
  assert.deepEqual([run.status, sent.length, run.win, run.from, run.to], ['toolong', 0, week, '18 Dec 15:00', '25 Dec 15:00']);
  run.whole(week);
  assert.deepEqual([run.status, sent.length], ['toolong', 0]);
  // Exactly 24 hours is sent.
  run.ask(week.endMs - c.MAX_WINDOW_MS, week.endMs);
  await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([run.status, sent.length], ['answer', 1]);

  await run.check(ms('14:05'), ms('14:30'));
  run.more = true;
  run.rangeChanged({ startMs: ms('13:00'), endMs: ms('15:00') });
  assert.deepEqual([run.status, run.lost, run.more, run.from], ['answer', null, true, '14:05']);
  run.rangeChanged({ startMs: ms('14:45'), endMs: ms('15:00') });
  assert.deepEqual([run.status, run.answer, run.win, run.lost, run.more, run.from, run.to], ['first', null, null, { startMs: ms('14:05'), endMs: ms('14:30') }, false, '14:45', '15:00']);
  assert.equal(T.cleared('14:05', '14:30'), '14:05 to 14:30 is outside this range, so its answer was cleared.');
  // The next range change, or the next check, drops the sentence.
  run.rangeChanged(RANGE);
  assert.equal(run.lost, null);
});

test('BL-1178 Stop keeps the times and drops the late answer; a failed read says why and Try again repeats the same time', async () => {
  let finish = () => {};
  const { run, sent } = makeRun((_, __, n) => (n === 1 ? new Promise((done) => { finish = () => done(body()); }) : n === 2 ? Promise.reject(new Error('the share dropped')) : n === 3 ? Promise.resolve({ not: 'an answer' }) : Promise.resolve(body())));
  run.rangeChanged(RANGE);
  const first = run.check(ms('14:05'), ms('14:30'));
  assert.equal(run.status, 'loading');
  run.stop();
  assert.deepEqual([run.status, run.win, run.from, run.to], ['first', null, '14:05', '14:30']);
  finish();
  await first;
  assert.deepEqual([run.status, run.answer], ['first', null]);

  run.submit(RANGE);
  await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([run.status, run.failText, run.shown], ['failed', 'Refused: the share dropped', null]);
  run.retry();
  await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([run.status, run.failText], ['failed', 'Unknown shape.']);
  run.retry();
  await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
  assert.equal(run.status, 'answer');
  assert.equal(new Set(sent.map((b) => JSON.stringify(b))).size, 1);
  assert.equal(sent.length, 4);
  // A newer check wins over an older one that answers late.
  const { run: two } = makeRun((b) => new Promise((done) => setTimeout(() => done(body(b.start === at('14:05') + '.000Z' ? [] : [named('hostCpu', '14:06')])), b.start.startsWith('2026-12-25T14:05') ? 20 : 1)));
  two.rangeChanged(RANGE);
  const slow = two.check(ms('14:05'), ms('14:30'));
  const quick = two.check(ms('14:10'), ms('14:30'));
  await Promise.all([slow, quick]);
  assert.deepEqual([two.status, two.answer.suspects.length, two.win.startMs], ['answer', 1, ms('14:10')]);
});

test('BL-1178 the screen wires the panel as drawn: a third tab, the real route, Server details opened with the files list', () => {
  const charts = read('src/components/BlackboxCharts.svelte');
  const panel = read('src/components/BlackboxCause.svelte');
  const api = read('src/lib/blackbox.ts');
  const details = read('src/components/ServerDetails.svelte');
  assert.match(charts, /data-bbc-tab="cause".*\{CT\.tab\}<\/button>/);
  assert.equal(T.tab, 'Find the cause');
  // The tab comes after Counters and Busiest programs.
  assert.ok(charts.indexOf('data-bbc-tab="counters"') < charts.indexOf('data-bbc-tab="processes"') && charts.indexOf('data-bbc-tab="processes"') < charts.indexOf('data-bbc-tab="cause"'));
  assert.match(api, /suspects: \(id: string, body: \{ start: string; end: string \}, signal\?: AbortSignal\) => call<unknown>\('POST', '\/' \+ encodeURIComponent\(id\) \+ '\/suspects', body, signal\)/);
  assert.match(read('src/lib/blackboxCauseRun.svelte.ts'), /read: \(body, signal\) => blackboxApi\.suspects\(id, body, signal\)/);
  assert.match(charts, /const cause = causeRunFor\(item\.id, /);
  assert.match(charts, /<ServerDetails \{item\} filesOpen=\{causeDoor\.filesOpen\} backLabel=\{CT\.backToCharts\}/);
  assert.match(details, /<details class="sd-files" open=\{filesOpen\}>/);
  assert.match(details, /\{backLabel \|\| T\.close\}/);
  assert.equal(T.whereLogs, 'Where are the logs?');
  assert.equal(T.backToCharts, 'Back to Charts');
  // "What to record" and "Open Blackbox status" appear only where the app offers them.
  assert.match(panel, /\{#if onOpenRecord\}<button[^>]*data-cause-record/);
  assert.match(panel, /\{#if item\.thisPc\}\s*<span>\{T\.startAgain\}<\/span>\s*\{#if onStatus\}/);
  assert.match(panel, /\{:else\}\s*<span>\{T\.startAgainRemote\}<\/span>/);
  // Every word of the panel comes from the copy file: no sentence is typed into the markup.
  const markup = panel.slice(panel.indexOf('</script>'), panel.indexOf('<style>')).replace(/<!--[\s\S]*?-->/g, '');
  assert.deepEqual([...markup.matchAll(/>\s*([A-Z][a-z]+(?: [a-z]+)+[.:?]?)\s*</g)].map((m) => m[1]), []);
});

// Owner decisions of 26 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H), contract DEV-1 and DEV-2.
test('BL-1178 D3c a time that starts before the first reading is shortened to it, and the page says what was checked', async () => {
  const first = ms('14:10') + 20_000;
  // The minute that holds the first reading; a time that ends before it is left as chosen.
  assert.equal(c.shortenedStart(ms('13:00'), ms('15:00'), first), ms('14:10'));
  assert.equal(c.shortenedStart(ms('14:10'), ms('15:00'), first), null);
  assert.equal(c.shortenedStart(ms('14:20'), ms('15:00'), first), null);
  assert.equal(c.shortenedStart(ms('13:00'), ms('14:00'), first), null);
  assert.equal(c.shortenedStart(ms('13:00'), ms('14:10'), first), null);
  assert.equal(c.shortenedStart(ms('13:00'), ms('15:00'), NaN), null);
  // The run sends the shortened time, and the boxes hold it.
  const sent = [];
  const run = new CauseRun({
    read: async (b) => { sent.push(b); return body(); }, box: (v, range) => c.causeBox(v, 'UTC', range), zone: () => 'UTC', first: () => first,
    failure: () => '', badAnswer: ''
  });
  const range = { startMs: ms('13:00'), endMs: ms('15:00') };
  run.rangeChanged(range);
  run.whole(range);
  await Promise.resolve(); await Promise.resolve();
  assert.deepEqual(sent.map((b) => [Date.parse(b.start), Date.parse(b.end)]), [[ms('14:10'), ms('15:00')]]);
  assert.deepEqual([run.from, run.to, run.status], ['14:10', '15:00', 'answer']);
  // Checking the same boxes again sends the same time.
  run.submit(range);
  await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([Date.parse(sent[1].start), Date.parse(sent[1].end)], [ms('14:10'), ms('15:00')]);
  // A time that is too long as chosen is not shortened and not sent: the page says it is too long.
  run.ask(ms('13:00') - 2 * c.MAX_WINDOW_MS, ms('15:00'));
  assert.deepEqual([run.status, sent.length, run.win.startMs], ['toolong', 2, ms('13:00') - 2 * c.MAX_WINDOW_MS]);
  // The sentence: only when the chosen range starts before the first reading and the checked time starts at it.
  assert.equal(c.causeShortened(ms('14:10'), ms('13:00'), first), true);
  assert.equal(c.causeShortened(ms('14:10'), first, first), false);
  assert.equal(c.causeShortened(ms('14:30'), ms('13:00'), first), false);
  assert.equal(c.causeShortened(ms('14:10'), ms('13:00'), null), false);
  assert.equal(c.causeShortened(ms('14:10'), NaN, first), false);
  assert.equal(T.coverage('14:10', '14:10', '15:00'), 'The recording starts at 14:10, so this check covers 14:10 to 15:00.');
  const page = read('src/components/BlackboxCause.svelte');
  assert.match(page, /data-cause-coverage>\{T\.coverage\(/);
});

test('BL-1178 D3d a crash finding names its file: the name only, plain text, cut short, never made up', () => {
  const say = 'A memory dump file was written.';
  const crash = (evidence, more = {}) => answer([named('crashDump', '14:20', evidence, more)]).suspects[0];
  // The engine's key is the program when the file name says it: the name is read from the charts' own answer, by time and key.
  const dumps = [
    { name: 'old.dmp', size: 1, mtime: at('09:00'), target: 'w3wp' },
    { name: 'C:\\CrashDumps\\w3wp.exe.4412.dmp', size: 1, mtime: at('14:20'), target: 'w3wp' },
    { name: 'other.exe.1.dmp', size: 1, mtime: at('14:20'), target: 'other' }
  ];
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say, 'w3wp')], { key: 'w3wp' }), dumps), { names: ['w3wp.exe.4412.dmp'], more: 0 });
  // A key that is a crash file's own name is the name; a program with no file in the charts' answer has no name.
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say, 'core.DMP')])), { names: ['core.DMP'], more: 0 });
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say, 'w3wp')])), { names: [], more: 0 });
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:21', say, 'w3wp')]), dumps), { names: [], more: 0 });
  // No folder, no control or direction characters, cut to 80; markup stays text.
  const hostile = c.causeCrashFiles(crash([ev('14:20', say, 'C:\\dumps\\<img src=x onerror=alert(1)>\u202e.dmp')])).names[0];
  assert.equal(hostile, '<img src=x onerror=alert(1)> .dmp');
  const long = c.causeCrashFiles(crash([ev('14:20', say, 'x')]), [{ name: '/var/crash/' + 'a'.repeat(200) + '.dmp', mtime: at('14:20'), target: 'x' }]).names[0];
  assert.equal(long.length, c.CRASH_FILE_MAX);
  assert.equal(long.includes('/'), false);
  assert.ok(long.endsWith('…'));
  // At most three names, then how many more; each name once.
  const many = c.causeCrashFiles(crash(['a', 'b', 'b', 'c', 'd', 'e'].map((n) => ev('14:20', say, n + '.dmp'))));
  assert.deepEqual(many, { names: ['a.dmp', 'b.dmp', 'c.dmp'], more: 2 });
  assert.equal(T.crashFile(['a.dmp'], 0), 'Crash file: a.dmp');
  assert.equal(T.crashFile(many.names, many.more), 'Crash files: a.dmp, b.dmp, c.dmp and 2 more');
  // Another check never gets a file line.
  assert.deepEqual(c.causeCrashFiles(answer([named('hostDisk', '14:20', [ev('14:20', say, 'a.dmp')])]).suspects[0]), { names: [], more: 0 });
  // The page prints it as text: no {@html}, no link.
  const page = read('src/components/BlackboxCause.svelte');
  assert.match(page, /data-cause-file>\{T\.crashFile\(/);
  assert.equal(/@html|<a\b/.test(page), false);
});

// Review findings of 27 Dec 2026 (F1 to F14): each test failed before its fix.
test('BL-1178 F1 a typed month is read: "1 Dec" is never 1 January, another month is not on the chart, a word that is no month is not a time', () => {
  const long = { startMs: Date.parse('2026-12-01T00:00:00Z'), endMs: Date.parse('2027-01-02T00:00:00Z') };
  assert.deepEqual(c.readTimes('1 Dec 10:00', '1 Dec 11:00', 'UTC', long), { startMs: Date.parse('2026-12-01T10:00:00Z'), endMs: Date.parse('2026-12-01T11:00:00Z') });
  assert.deepEqual(c.readTimes('1 Jan 10:00', '1 January 11:00', 'UTC', long), { startMs: Date.parse('2027-01-01T10:00:00Z'), endMs: Date.parse('2027-01-01T11:00:00Z') });
  assert.deepEqual(c.readTimes('1 dec. 10:00', '1 JAN 11:00', 'UTC', long), { startMs: Date.parse('2026-12-01T10:00:00Z'), endMs: Date.parse('2027-01-01T11:00:00Z') });
  const range = { startMs: Date.parse('2026-12-25T14:00:00Z'), endMs: Date.parse('2026-12-25T15:00:00Z') };
  assert.deepEqual(c.readTimes('25 Jan 14:05', '14:30', 'UTC', range), { error: 'outside' });
  assert.deepEqual(c.readTimes('25 Foo 14:05', '14:30', 'UTC', range), { error: 'bad' });
  assert.deepEqual(c.readTimes('25 De 14:05', '14:30', 'UTC', range), { error: 'bad' });
  const sept = { startMs: Date.parse('2026-09-25T14:00:00Z'), endMs: Date.parse('2026-09-25T15:00:00Z') };
  for (const month of ['Sep', 'Sept', 'September']) assert.deepEqual(c.readTimes('25 ' + month + ' 14:05', '14:30', 'UTC', sept), { startMs: Date.parse('2026-09-25T14:05:00Z'), endMs: Date.parse('2026-09-25T14:30:00Z') }, month);
  // What a box holds is still read back as the same moment.
  assert.equal(c.readTimes(c.causeBox(long.startMs, 'UTC', long), c.causeBox(long.endMs, 'UTC', long), 'UTC', long).startMs, long.startMs);
});

test('BL-1178 F3 "The recorder was not running" is said only when nothing was recorded in the checked time', () => {
  // A recorder that stopped part way: every other check says the recording stops before the end, the SQL checks have no reading.
  const stopped = answer(engineIds.map((id) => sus(id, 'cannot_tell', { reason: c.SQL_CHECKS.includes(id) ? 'no_data' : 'stale' })));
  // The last reading is inside the checked time (14:05 to 14:30): readings exist, so the page does not say nothing was recorded.
  assert.equal(c.causeUnrecorded(stopped, ms('14:20')), false);
  assert.equal(c.causeTitle(stopped, ms('14:20')), 'Nothing stands out');
  assert.equal(c.causeWhy(stopped.suspects.find((s) => s.id === 'hostCpu')), 'The recording stops before the end.');
  // The last reading is before the checked time: nothing was recorded then.
  assert.equal(c.causeUnrecorded(stopped, ms('13:50')), true);
  assert.equal(c.causeTitle(stopped, ms('13:50')), 'Nothing was recorded then');
  // Not known when the last reading was: the page does not claim it.
  assert.equal(c.causeUnrecorded(stopped), false);
  assert.equal(c.causeUnrecorded(stopped, null), false);
  // No reading of anything, as the approved prototype draws it: said without the last reading.
  assert.equal(c.causeUnrecorded(answer(every('cannot_tell', 'no_data'))), true);
  // Any other code is never "not running": switched off, not allowed, no answer, part read, not clear, nothing to compare with.
  for (const reason of ['disabled', 'insufficient_permissions', 'service_unavailable', 'partial', 'inconclusive', 'no_comparison', 'a_code_from_later', '']) {
    const mixed = answer(every('cannot_tell', 'no_data').map((s) => (s.id === 'redis' ? { ...s, reason } : s)));
    assert.equal(c.causeUnrecorded(mixed, ms('13:50')), false, reason);
  }
  assert.match(read('src/components/BlackboxCause.svelte'), /causeUnrecorded\(a, lastReadingMs\)/);
  assert.match(read('src/components/BlackboxCause.svelte'), /causeTitle\(a, lastReadingMs\)/);
});

test('BL-1178 F5 a crash reading without a key names its file by the time alone, when one crash file has that time', () => {
  const say = 'A memory dump file was written.';
  const crash = (evidence) => answer([named('crashDump', '14:20', evidence)]).suspects[0];
  const one = { name: 'C:\\CrashDumps\\w3wp.exe.4412.dmp', size: 1, mtime: at('14:20'), target: 'w3wp' };
  const other = { name: 'other.exe.1.dmp', size: 1, mtime: at('14:20'), target: 'other' };
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say)]), [{ name: 'old.dmp', size: 1, mtime: at('09:00') }, one]), { names: ['w3wp.exe.4412.dmp'], more: 0 });
  // Two crash files of the same time and no key: nothing says which one, so none is named.
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say)]), [one, other]), { names: [], more: 0 });
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:21', say)]), [one]), { names: [], more: 0 });
  // With a key, the key still decides.
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say, 'other')]), [one, other]), { names: ['other.exe.1.dmp'], more: 0 });
  assert.deepEqual(c.causeCrashFiles(crash([ev('14:20', say, 'third')]), [one]), { names: [], more: 0 });
});

test('BL-1178 F9 a processor reading the page has no number or card line for is listed in Details', () => {
  const onset = 'Processor time became busy and stayed busy from here.';
  const peak = 'Highest processor reading: 94% of the whole machine. The busiest process then used 71%.';
  // The two sentences the engine writes today are on the card (the first time, the highest reading): Details does not repeat them.
  assert.ok(read('../internal/correlate/host.go').includes('Say: "' + onset + '"'));
  const cpu = (evidence) => answer([named('hostCpu', '14:06', evidence, { key: 'w3wp' })]).suspects[0];
  assert.deepEqual(c.causeDetails(cpu([ev('14:06', onset), ev('14:09', peak)])).lines, []);
  // Any other sentence is a reading the card does not say: it is listed, never dropped.
  const later = 'The processor queue held 40 threads.';
  assert.deepEqual(c.causeDetails(cpu([ev('14:06', onset), ev('14:08', later), ev('14:09', peak)])).lines, [{ t: ms('14:08'), say: later }]);
});

test('BL-1178 F11 a wrong time typed while a check is reading stops that read: nothing runs unseen, and no late answer appears', async () => {
  let finish = () => {};
  let signal = null;
  const { run, sent } = makeRun((_, s) => { signal = s; return new Promise((done) => { finish = () => done(body()); }); });
  run.rangeChanged(RANGE);
  const first = run.check(ms('14:05'), ms('14:30'));
  assert.equal(run.status, 'loading');
  run.from = 'half past two';
  run.submit(RANGE);
  assert.equal(run.error, 'bad');
  assert.equal(signal.aborted, true);
  assert.equal(run.reading, false);
  assert.deepEqual([run.win, run.from, run.to], [null, 'half past two', '14:30']);
  finish();
  await first;
  assert.deepEqual([run.answer, run.shown, run.status === 'answer'], [null, null, false]);
  // The time put right is checked as usual; a new range leaves no "Checking…" behind.
  run.from = '14:10';
  run.submit(RANGE);
  assert.deepEqual([run.error, run.status, run.reading, sent.length], ['', 'loading', true, 2]);
  run.from = '';
  run.submit(RANGE);
  assert.deepEqual([run.error, run.reading], ['missing', false]);
  run.rangeChanged(RANGE);
  assert.deepEqual([run.error, run.status, run.win], ['', 'first', null]);
  // The page shows "Checking…" and Stop only for a read that runs.
  assert.match(read('src/components/BlackboxCause.svelte'), /\{:else if run\.status === 'loading'\}/);
});

test('BL-1178 F6 F7 F8 the charts of Find the cause are worked out from what is recorded now, never written over the person\'s own picks', () => {
  const charts = read('src/components/BlackboxCharts.svelte');
  // F6: no line of Find the cause assigns the saved picks (`keys`); the tab draws its own list.
  const causeCode = charts.slice(charts.indexOf('// Find the cause (BL-1178)'), charts.indexOf('// The lines the chart draws'));
  assert.ok(causeCode.length > 500);
  assert.deepEqual([...causeCode.matchAll(/(?<![A-Za-z.])keys\s*=[^=>]/g)].map((m) => m[0]), []);
  assert.match(charts, /const causeKeys = \$derived\.by\(/);
  assert.match(charts, /pickedLines\(src, answer \? causeKeys \?\? keys : /);
  // F7: the list is worked out again whenever the lines read so far change (a later part of a long read brings more lines).
  const lines = [{ key: 'cpu' }, { key: 'diskMs' }];
  assert.deepEqual(c.causeChartKeys(null, lines), ['cpu', 'diskMs']);
  assert.deepEqual(c.causeChartKeys(null, [...lines, { key: 'iisLog.W3SVC1.p95Ms' }]), ['cpu', 'diskMs', 'iisLog.W3SVC1.p95Ms']);
  assert.match(charts, /causeChartKeys\(cause\.shown, lines, causeMark\?\.id \?\? ''\)/);
  assert.equal(/causeDrawnFor/.test(charts), false);
  // F8: a finding is marked on its own chart, else on the processor chart; with neither recorded nothing is marked and the button is not pressed.
  assert.equal(c.causeMarkKey('network', [{ key: 'cpu' }, { key: 'tcp.retransmitsPerSec' }]), 'tcp.retransmitsPerSec');
  assert.equal(c.causeMarkKey('network', [{ key: 'cpu' }, { key: 'diskMs' }]), 'cpu');
  assert.equal(c.causeMarkKey('appPool', [{ key: 'cpu' }]), 'cpu');
  assert.equal(c.causeMarkKey('crashDump', [{ key: 'cpu' }]), 'cpu');
  assert.equal(c.causeMarkKey('network', [{ key: 'diskMs' }]), '');
  assert.equal(c.causeMarkKey('network', []), '');
  assert.match(charts, /const key = causeMarkKey\(s\.id, lines\);\s*if \(!key\) return;/);
});

test('BL-1178 F12 F13 F14 the heading takes the focus only from where the check was started; a cancelled drag ends; a bar says its exact reading', () => {
  const panel = read('src/components/BlackboxCause.svelte');
  const charts = read('src/components/BlackboxCharts.svelte');
  // F12: the rule is a pure function, so it is tested here; the e2e spec types in a box while a check reads.
  const keep = { body: false, inPanel: false, same: false, edited: false };
  assert.equal(c.takesFocus({ ...keep, body: true }), true); // the pressed button is gone (Stop, Try again)
  assert.equal(c.takesFocus({ ...keep, inPanel: true, same: true }), true); // still where the check was started
  assert.equal(c.takesFocus(keep), false); // moved to another control meanwhile, or a range button outside the panel
  assert.equal(c.takesFocus({ ...keep, inPanel: true, same: true, edited: true }), false); // typing in a box
  assert.match(panel, /takesFocus\(\{ body, inPanel, same: wasReading \? at === from : true, edited: run\.edited \}\)/);
  // F13: pointercancel ends a drag as pointerup does, without checking a time, and the listeners go with the window.
  assert.match(charts, /window\.addEventListener\('pointercancel', /);
  assert.match(charts, /window\.removeEventListener\('pointercancel', /);
  // F14: the bars round as approved; the exact reading is the bar's tooltip.
  assert.match(panel, /<span class="num" title=\{T\.exact\(b\.v, x\.unit\)\}>/);
  assert.equal(T.exact(1.2, 's'), '1.2 s');
  assert.equal(T.exact(1.4, 's'), '1.4 s');
  assert.equal(T.exact(94, '%'), '94 %');
});

// Second review of 27 Dec 2026 (R1 to R9): each test failed before its fix.
test('BL-1178 R1 an answer is only ever shown for the time that was asked: one that comes after the boxes were changed names its time', async () => {
  const panel = read('src/components/BlackboxCause.svelte');
  const waiting = [];
  const { run, sent } = makeRun((b) => new Promise((done) => { waiting.push(() => done({ ...body(), start: b.start, end: b.end })); }));
  const asked = { startMs: ms('14:05'), endMs: ms('14:30') };
  run.rangeChanged(RANGE);
  // The usual order: asked, answered, nothing typed between. The boxes say the checked time, so the title needs no time of its own.
  let read1 = run.check(asked.startMs, asked.endMs);
  waiting.shift()();
  await read1;
  assert.deepEqual([run.status, run.late, run.edited], ['answer', false, false]);
  // The boxes changed AFTER the result is shown: the findings stay as they are, and name the time they are for (third review, P1:
  // before it they were not marked, and a result stood under boxes that said another time).
  run.from = '14:1';
  assert.deepEqual([run.edited, run.late, run.shown !== null], [true, true, true]);

  // The boxes changed while the check reads: the answer is the asked time's, never the boxes', and says so.
  run.from = '14:05';
  read1 = run.check(asked.startMs, asked.endMs);
  run.from = '14:1';
  run.to = '14:50';
  assert.equal(run.edited, true);
  waiting.shift()();
  await read1;
  assert.deepEqual([run.status, run.late, run.win, run.from, run.to], ['answer', true, asked, '14:1', '14:50']);
  assert.deepEqual([run.shown.startMs, run.shown.endMs], [asked.startMs, asked.endMs]);
  // The title names the time of the ANSWER (what the route says it checked), not the boxes.
  assert.match(panel, /\{#if !n \|\| run\.late\}<span class="when" data-cause-when>\{T\.span\(box\(a\.startMs\), box\(a\.endMs\)\)\}<\/span>/);
  assert.equal(/T\.span\(run\.(from|to)/.test(panel), false);
  // Typing on does not change that; the checked time typed back needs no name, and typed away again it is named again.
  run.from = '14:05';
  run.to = '14:30';
  assert.deepEqual([run.edited, run.late], [false, false]);
  run.to = '14:50';
  run.from = '14:10';
  assert.equal(run.late, true);
  // Checking the typed time ends it, and so do Stop and a range that writes the boxes again.
  run.submit(RANGE);
  assert.deepEqual([run.status, run.late, run.win, sent.length], ['loading', false, { startMs: ms('14:10'), endMs: ms('14:50') }, 3]);
  // A second request while the first still reads: the first is stopped and its answer never appears, whichever comes back first.
  const older = waiting.shift();
  run.from = '14:20';
  const read2 = run.check(ms('14:20'), ms('14:50'));
  older();
  await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([run.status, run.answer], ['loading', null]);
  run.to = '14:55';
  waiting.shift()();
  await read2;
  assert.deepEqual([run.status, run.late, run.shown.startMs, run.win.startMs], ['answer', true, ms('14:20'), ms('14:20')]);
  run.rangeChanged(RANGE);
  assert.deepEqual([run.late, run.edited, run.from, run.to, run.status], [false, false, '14:20', '14:50', 'answer']);

  // A late answer after Stop, after a wrong time, or for a time over 24 hours chosen meanwhile is dropped, not shown late.
  const read3 = run.check(asked.startMs, asked.endMs);
  run.from = '14:1';
  run.stop();
  waiting.shift()();
  await read3;
  assert.deepEqual([run.status, run.answer, run.late, run.from], ['first', null, false, '14:1']);
  const read4 = run.check(asked.startMs, asked.endMs);
  run.ask(ms('14:00') - 3 * c.MAX_WINDOW_MS, ms('15:00'));
  waiting.shift()();
  await read4;
  assert.deepEqual([run.status, run.answer, run.late], ['toolong', null, false]);
  // A read that fails after the boxes were changed says so; Try again repeats the time that was asked, and the boxes say it again.
  const { run: bad } = makeRun((_, __, n) => (n === 1 ? Promise.reject(new Error('gone')) : Promise.resolve(body())));
  bad.rangeChanged(RANGE);
  const read5 = bad.check(asked.startMs, asked.endMs);
  bad.from = '14:1';
  await read5;
  assert.deepEqual([bad.status, bad.late, bad.shown], ['failed', false, null]);
  bad.retry();
  assert.deepEqual([bad.from, bad.to, bad.win], ['14:05', '14:30', asked]);
  await Promise.resolve(); await Promise.resolve(); await Promise.resolve();
  assert.deepEqual([bad.status, bad.late], ['answer', false]);
});

test('BL-1178 R2 the marks of a finding wait for a range that is still being read, and go only when the range read has no such line', () => {
  const charts = read('src/components/BlackboxCharts.svelte');
  const first = [{ key: 'diskMs' }], later = [{ key: 'diskMs' }, { key: 'cpu' }];
  // The first part of a long range does not hold the counter: nothing is known yet.
  assert.equal(c.causeMarkLost('cpu', first, true), false);
  assert.equal(c.causeMarkLost('cpu', later, true), false);
  assert.equal(c.causeMarkLost('cpu', later, false), false);
  // The range is read (or its read stopped or failed) and has no such line: the marks go.
  assert.equal(c.causeMarkLost('cpu', first, false), true);
  assert.equal(c.causeMarkLost('cpu', [], false), true);
  // No answer of the charts yet: nothing to judge by.
  assert.equal(c.causeMarkLost('cpu', null, false), false);
  assert.equal(c.causeMarkLost('cpu', undefined, true), false);
  assert.match(charts, /reading = shown\?\.status === 'loading'; if \(m && \(!cause\.shown \|\| causeMarkLost\(m\.key, lines, reading\)\)\) causeMark = null;/);
  assert.equal(/lines && !lines\.some\(\(l\) => l\.key === m\.key\)/.test(charts), false);
});

test('BL-1178 R3 "The recorder was not running" is not said when a part of the recording could not be read', () => {
  const unread = { read: { files: 1, samples: 0, torn: 0, dropped: ['bb-20261225-14.ndjson'], missing: [] } };
  // Every check has no reading, and a file of that time was dropped: the readings may be in it.
  const torn = answer(every('cannot_tell', 'no_data'), unread);
  assert.deepEqual([torn.unread, c.causeUnrecorded(torn), c.causeTitle(torn)], [true, false, 'Nothing stands out']);
  assert.equal(c.causeWhy(torn.suspects.find((s) => s.id === 'hostCpu'), false, true), 'Not recorded: off, or not on this server.');
  // The same with a recording that stops before the checked time.
  const stale = answer(every('cannot_tell', 'stale'), unread);
  assert.equal(c.causeUnrecorded(stale, ms('13:50')), false);
  assert.equal(c.causeUnrecorded(answer(every('cannot_tell', 'stale')), ms('13:50')), true);
  // Read in full with no reading of anything: as the approved prototype says it.
  const none = answer(every('cannot_tell', 'no_data'));
  assert.deepEqual([c.causeUnrecorded(none), c.causeTitle(none)], [true, 'Nothing was recorded then']);
});

test('BL-1178 R4 R5 the heading never takes the focus from outside the panel or in a panel opened while a check reads; the result is then said', () => {
  const panel = read('src/components/BlackboxCause.svelte');
  const at = { body: false, inPanel: true, same: true, edited: false };
  assert.equal(c.takesFocus(at), true);
  // A drag starts a check from wherever the focus is (a range button, a tab): it is still there, and it is not the panel's.
  assert.equal(c.takesFocus({ ...at, inPanel: false }), false);
  assert.equal(c.takesFocus({ ...at, inPanel: false, edited: true }), false);
  // Moved to another control of the panel meanwhile, or typed in a box (whether the result came at once or later).
  assert.equal(c.takesFocus({ ...at, same: false }), false);
  assert.equal(c.takesFocus({ ...at, edited: true }), false);
  // Nowhere: always taken.
  assert.equal(c.takesFocus({ body: true, inPanel: false, same: false, edited: true }), true);
  // A panel that is opened while a check reads did not see where it was started: no control counts as "the same".
  assert.match(panel, /if \(run\.status === 'loading'\) \{ wasReading = true; from = first \? null : document\.activeElement; said = ''; return; \}\n    if \(first\) return;/);
  // R5: a quiet line that is always there says the result when the focus stayed; it is not drawn and is emptied by the next check.
  assert.match(panel, /<p class="visually-hidden" role="status" aria-live="polite" data-cause-said>\{said\}<\/p>/);
  assert.match(panel, /if \(!took && reading && run\.shown && run\.status === 'answer'\) said = causeSaid\(run\.shown, lastReadingMs, box\);/);
  const a = answer([named('hostCpu', '14:06'), named('hostDisk', '14:07')]);
  assert.equal(c.causeSaid(a, null, (v) => c.causeClock(v, 'UTC')), '2 things stand out, 14:05 to 14:30.');
  assert.equal(c.causeSaid(answer(every('cannot_tell', 'no_data')), null, (v) => c.causeClock(v, 'UTC')), 'Nothing was recorded then, 14:05 to 14:30.');
  assert.match(read('src/app.css'), /\.visually-hidden \{ position: absolute;/);
});

test('BL-1178 R8 R9 a drag belongs to the pointer that started it and to Find the cause: no other pointer and no other tab ends it with a check', () => {
  const charts = read('src/components/BlackboxCharts.svelte');
  const dragCode = charts.slice(charts.indexOf('function causeDragStart('), charts.indexOf('// The lines the chart draws'));
  // R9: move, up and cancel of another pointer are not this drag's; a second pointer's press does not take it over.
  assert.match(dragCode, /if \(drag && drag\.id !== id\) return;/);
  assert.match(dragCode, /const move = \(ev: PointerEvent\) => \{\n\s+if \(!drag \|\| ev\.pointerId !== id\) return;/);
  assert.match(dragCode, /const cancel = \(ev: PointerEvent\) => \{ if \(ev\.pointerId === id\) end\(\); \};/);
  assert.match(dragCode, /const up = \(ev: PointerEvent\) => \{\n\s+if \(ev\.pointerId !== id\) return;/);
  assert.equal(/addEventListener\('pointercancel', end\)/.test(dragCode), false);
  // R8: leaving the tab or the view ends the drag, and letting go checks a time only while Find the cause is open.
  assert.match(charts, /\$effect\(\(\) => \{ if \(!causeOn\) untrack\(\(\) => drag\?\.end\(\)\); \}\);/);
  assert.match(dragCode, /const picked = from && now && w && causeOn \? dragTimes\(from\.ms, now\.ms, w\) : null;/);
  // Escape ends a drag instead of closing the window; a mouse button let go outside the window ends it too.
  assert.match(charts, /if \(e\.key === 'Escape' && drag\) \{ e\.preventDefault\(\); e\.stopPropagation\(\); drag\.end\(\); return; \}/);
  // BL-1620: the left button is the one that drags, so letting it go ends the drag even while another button is still held.
  assert.match(dragCode, /if \(ev\.pointerType === 'mouse' && !\(ev\.buttons & 1\)\) \{ end\(\); return; \}/);
});

// Third review of 27 Dec 2026 (P1): each test failed before its fix.
test('BL-1178 P1 a result always names the time it checked once the boxes say another time, also when they were changed after it came', async () => {
  const panel = read('src/components/BlackboxCause.svelte');
  const asked = { startMs: ms('14:05'), endMs: ms('14:30') };
  for (const suspects of [[named('hostCpu', '14:06')], every('ruled_out')]) {
    const { run } = makeRun(async (b) => ({ ...body(suspects), start: b.start, end: b.end }));
    run.rangeChanged(RANGE);
    await run.check(asked.startMs, asked.endMs);
    // Asked and answered, nothing typed: the boxes say the checked time.
    assert.deepEqual([run.status, run.from, run.to, run.late], ['answer', '14:05', '14:30', false]);
    // Either box changed after the result is shown: the result stays, and now names its own time.
    run.to = '14:50';
    assert.deepEqual([run.shown !== null, run.edited, run.late], [true, true, true]);
    run.to = ' 14:30 ';
    assert.equal(run.late, false);
    run.from = '14:1';
    assert.equal(run.late, true);
    // A wrong time that was sent shows no result, so there is none to name.
    run.from = 'half past two';
    run.submit(RANGE);
    assert.deepEqual([run.error, run.shown, run.late], ['bad', null, false]);
    // A range or a zone that writes the boxes again makes them say the checked time again.
    run.rangeChanged(RANGE);
    assert.deepEqual([run.from, run.to, run.shown !== null, run.late], ['14:05', '14:30', true, false]);
    run.from = '14:20';
    assert.equal(run.late, true);
    run.rezone(RANGE);
    assert.deepEqual([run.from, run.late], ['14:05', false]);
    // Stop ends it: no result is left to name.
    run.from = '14:20';
    run.stop();
    assert.deepEqual([run.shown, run.late], [null, false]);
  }
  // The time is the answer's own: a route that answers for another time than was asked is named, with nothing typed at all.
  const { run: other } = makeRun(async () => ({ ...body(), start: at('14:10'), end: at('14:30') }));
  other.rangeChanged(RANGE);
  await other.check(asked.startMs, asked.endMs);
  assert.deepEqual([other.from, other.to, other.shown.startMs, other.late], ['14:05', '14:30', ms('14:10'), true]);
  // The panel names it from the answer, beside the title, for findings as for "Nothing stands out" (which always names its time).
  assert.match(panel, /\{#if !n \|\| run\.late\}<span class="when" data-cause-when>\{T\.span\(box\(a\.startMs\), box\(a\.endMs\)\)\}<\/span>/);
});

test('BL-1178 P1 "Nothing was recorded then" is not said when the last reading is inside the checked time', () => {
  // Every check has no reading (14:05 to 14:30), and the recorder wrote its last reading in that time: something was recorded then.
  const none = answer(every('cannot_tell', 'no_data'));
  for (const last of ['14:05', '14:20', '14:30']) {
    assert.equal(c.causeUnrecorded(none, ms(last)), false, last);
    assert.equal(c.causeTitle(none, ms(last)), 'Nothing stands out', last);
  }
  assert.equal(c.causeUnrecorded(none, ms('14:29') + 59_000), false);
  // The same with the recorder stopped part way, some checks saying so and the others with no reading.
  const stopped = answer(engineIds.map((id, i) => sus(id, 'cannot_tell', { reason: i % 2 ? 'no_data' : 'stale' })));
  assert.equal(c.causeUnrecorded(stopped, ms('14:05')), false);
  assert.equal(c.causeUnrecorded(stopped, ms('14:30')), false);
  // The last reading is before the checked time, or it is not known (the approved prototype): said as before.
  assert.equal(c.causeUnrecorded(none, ms('14:04')), true);
  assert.equal(c.causeUnrecorded(stopped, ms('14:04')), true);
  assert.equal(c.causeUnrecorded(none), true);
  assert.equal(c.causeUnrecorded(none, null), true);
  assert.equal(c.causeUnrecorded(none, NaN), true);
  // A gap: readings before and after the checked time, none in it.
  assert.equal(c.causeUnrecorded(none, ms('14:40')), true);
  assert.equal(c.causeTitle(none, ms('14:04')), 'Nothing was recorded then');
});

test('BL-1178 P1 SQL Server is not said to be "not recorded" when a part of the recording could not be read', () => {
  const unread = { read: { files: 1, samples: 10, torn: 0, dropped: ['bb-20261225-14.ndjson'], missing: [] } };
  const set = (reasons, more = {}) => answer(engineIds.map((id) => (c.SQL_CHECKS.includes(id) ? sus(id, 'cannot_tell', { reason: reasons[c.SQL_CHECKS.indexOf(id)] }) : sus(id, 'ruled_out'))), more);
  const off = ['no_data', 'no_data', 'disabled', 'no_data'];
  // Read in full, no SQL reading: SQL Server was not recorded (as approved).
  assert.equal(c.causeSql(set(off)), 'off');
  // A dropped, torn or missing file: the SQL readings may be in the part that was not read. The page says "Part was unreadable." only.
  assert.equal(c.causeSql(set(off, unread)), '');
  assert.equal(c.causeSql(set(off, { read: { torn: 1, dropped: [], missing: [] } })), '');
  assert.equal(c.causeSql(set(off, { read: { torn: 0, dropped: [], missing: ['bb-20261225-13.ndjson'] } })), '');
  // Not allowed is known whatever was unread; a SQL check that was partly read or not allowed never makes it "not recorded".
  assert.equal(c.causeSql(set(['no_data', 'insufficient_permissions', 'no_data', 'no_data'], unread)), 'locked');
  for (const reason of ['partial', 'insufficient_permissions', 'service_unavailable', 'inconclusive', 'no_comparison', 'stale', 'a_code_from_later', '']) {
    assert.notEqual(c.causeSql(set(['no_data', reason, 'no_data', 'no_data'])), 'off', reason);
  }
  // The check's own line: never the sentence "SQL Server was not recorded." beside "Part was unreadable.", and a partly read or
  // not allowed check keeps its own reason.
  const sql = (reason, sqlOff, partRead) => c.causeWhy(set([reason, reason, reason, reason]).suspects.find((s) => s.id === 'sqlBlocking'), sqlOff, partRead);
  assert.equal(sql('no_data', true, false), 'SQL Server was not recorded.');
  assert.notEqual(sql('no_data', true, true), 'SQL Server was not recorded.');
  assert.equal(sql('partial', true, true), 'Part was unreadable.');
  assert.equal(sql('partial', true, false), 'Not fully read.');
  assert.equal(sql('insufficient_permissions', true, true), 'Needs an administrator.');
  assert.equal(sql('disabled', true, false), 'Switched off.');
  // The panel takes both from the answer.
  const panel = read('src/components/BlackboxCause.svelte');
  assert.match(panel, /const sql = \$derived\(a && !unrecorded \? causeSql\(a\) : ''\)/);
  assert.match(panel, /causeWhy\(s, sql === 'off', !!a\.unread\)/);
});

test('BL-1178 a page or call keeps its site, method and path; other keys are cut to the last part', () => {
  const key = 'orders.example.com GET /api/orders/{id}';
  const a = c.readCauseAnswer({ start: '2026-10-20T07:00:00Z', end: '2026-10-20T08:00:00Z', state: { state: 'ok' }, read: { dropped: [] }, links: [],
    suspects: [sus('webRoutes', 'named', { key }), sus('crashDump', 'named', { key: 'C:\\dumps\\w3wp.dmp' })] });
  assert.deepEqual(a.suspects.map((s) => s.key), [key, 'w3wp.dmp']);
});
