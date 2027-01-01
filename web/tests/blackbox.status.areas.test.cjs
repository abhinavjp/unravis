const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards, headlineOf, statusRow } = loadTypeScript('src/lib/blackboxAreas.ts');
const { blackboxAreasCopyEntries } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const item = (over = {}, facts = {}, state = {}) => ({ id: 'a', name: 'web-a', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready', ...state }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 61, keepDays: 14, ...facts }, ...over });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, settings: { name: 'web-a', targets: [] }, ...extra });
const ids = (cards) => cards.map((c) => c.id);

test('BBST-1 the cards come in the approved order: recorder first, the area cards after the databases', () => {
  const cards = areaCards(item({}, { sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } }), pc({ redisState: 'ok', mongoState: 'ok' }), when, 'London time (GMT+0)');
  assert.deepEqual(ids(cards), ['recorder', 'sql', 'redis', 'mongo', 'disk', 'gaps', 'files', 'tz']);
});

test('BBST-1 old recorders keep all eight cards and mark readings they do not provide', () => {
  const cards = areaCards(item({ facts: undefined, thisPc: false }), pc(), when, 'UTC');
  assert.equal(cards.length, 8);
  assert.deepEqual(cards.filter((c) => c.word === 'Not read').map((c) => c.id), ['disk', 'gaps', 'files']);
});

test('BBST-1 disk space: warns under 20 percent free and is bad when the recorder stopped for the drive', () => {
  const card = (facts, state) => areaCards(item({}, facts, state), pc(), when, 'UTC').find((c) => c.id === 'disk');
  assert.equal(card({ freePercent: 61 }).tone, 'good');
  assert.equal(card({ freePercent: 12 }).tone, 'warn');
  assert.equal(card({ freePercent: 4 }, { state: 'disk-low', tone: 'bad' }).word, 'Too full');
  assert.equal(card({ freePercent: 12 }, { state: 'disk-low', tone: 'warn' }).word, 'Getting full');
  assert.equal(card({ freePercent: undefined }).word, 'Not read');
});

test('BBST-1 gaps and files read the recorder facts only', () => {
  const find = (id, facts) => areaCards(item({}, facts), pc(), when, 'UTC').find((c) => c.id === id);
  assert.equal(find('gaps', { gaps: 0 }).word, 'None');
  assert.equal(find('gaps', { gaps: 2 }).note, '2 gaps.');
  assert.equal(find('gaps', { gaps: 2, longestGapSeconds: 180 }).note, '2 gaps, longest 3 min.');
  assert.match(find('files', { files: 12, keepDays: 14 }).note, /12 files, kept 14 days/);
  assert.equal(find('files', { unread: 1 }).tone, 'warn');
});

test('BBST-1 the headline names what needs the person and never hides a stopped recorder', () => {
  const head = (it, p) => { const cards = areaCards(it, p, when, 'UTC'); return headlineOf(cards, it); };
  assert.equal(head(item(), pc()).text, 'Nothing needs you now');
  const stopped = head(item({}, {}, { state: 'stopped', tone: 'bad' }), pc({ redisState: 'password-refused' }));
  assert.equal(stopped.text, 'Recording is stopped');
  assert.match(stopped.sub, /Also needs you: Redis/);
  const one = head(item(), pc({ redisState: 'password-refused' }));
  assert.equal(one.text, '1 thing needs you: Redis');
  const two = head(item(), pc({ redisState: 'password-refused', mongoState: 'auth-refused' }));
  assert.equal(two.text, '2 things need you: Redis and MongoDB');
});

test('BBST-1 the drawer uses the short headline and the reading and storage figures', () => {
  const local = item({}, { bytes: 104857600, maxGB: 2, sql: { state: 'denied' } });
  const cards = areaCards(local, pc(), when, 'UTC');
  assert.equal(headlineOf(cards, local).text, '1 thing needs you: SQL Server');
  assert.deepEqual(statusRow(cards, local, '3 Dec, 16:14'), {
    word: 'SQL needs you', tone: 'bad', on: true, line: 'Last reading 3 Dec, 16:14. 100 MB of 2 GB used.'
  });
});

test('BBST-1 the copy passes the copy lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxAreasCopyEntries(), deck.terms), []);
});

test('LIM-2 another server never takes this PC\'s SQL, Redis or MongoDB trouble, and never reads Redis or MongoDB facts a remote Blackbox does not send', () => {
  // This PC is in trouble on all three; the other server reports SQL off and (as a future payload would) Redis and MongoDB facts.
  const remote = item({ thisPc: false }, { sql: { enabled: false, state: 'off' }, redis: { state: 'refused' }, mongo: { state: 'down' } });
  const cards = areaCards(remote, pc({ sqlState: 'needs-grant', redisState: 'password-refused', mongoState: 'auth-refused' }), when, 'UTC');
  const by = (id) => cards.find((c) => c.id === id);
  assert.notEqual(by('sql').word, 'No access', 'this PC\'s missing SQL grant must not paint another server\'s SQL card');
  assert.equal(by('sql').tone === 'bad', false);
  for (const id of ['redis', 'mongo']) {
    assert.match(by(id).word, /Not known from here/);
    assert.equal(by(id).tone, 'idle');
  }
});

// DEV-12: off by choice looks different from a problem.
const { needsYou, isOff } = loadTypeScript('src/lib/blackboxAreas.ts');
const { detailButtons, detailSay, statusFacts, dbMode, recorderMode } = loadTypeScript('src/lib/blackboxDetail.ts');
const { noteFor } = loadTypeScript('src/lib/blackboxStatusActions.ts');

const by = (cards, id) => cards.find((c) => c.id === id);
const offPc = (extra = {}) => pc({ sqlInstalled: false, sqlRunning: false, redisState: 'not-installed', mongoState: 'not-installed', ...extra });
const quiet = (card, it, p) => detailButtons(card, it, p, dbMode(card), 'on', false);

test('DEV-12 SQL, Redis and MongoDB that are off or not set up are grey, say Off or Not set up, and are never counted', () => {
  const it = item();
  const cards = areaCards(it, offPc(), when, 'UTC');
  const sql = by(cards, 'sql'), redis = by(cards, 'redis'), mongo = by(cards, 'mongo');
  assert.deepEqual([sql.tone, sql.word, sql.note, sql.off], ['idle', 'Off', 'Optional. You have not turned this on.', 'off']);
  assert.deepEqual([redis.tone, redis.word, redis.off], ['idle', 'Not set up', 'setup']);
  assert.deepEqual([mongo.tone, mongo.word, mongo.off], ['idle', 'Not set up', 'setup']);
  assert.deepEqual(cards.filter(needsYou).map((c) => c.id), [], 'none of the three is counted in "needs you"');
  assert.deepEqual(cards.filter(isOff).map((c) => c.id), ['sql', 'redis', 'mongo']);
  assert.deepEqual(ids(cards), ['recorder', 'sql', 'redis', 'mongo', 'disk', 'gaps', 'files', 'tz'], 'the cards never move');
  const head = headlineOf(cards, it, '3 Dec, 16:14');
  assert.equal(head.tone, 'good');
  assert.equal(head.text, 'Nothing needs you now');
  assert.equal(head.sub, 'Last reading 3 Dec, 16:14. Not in use (optional): SQL Server, Redis, MongoDB.');
  assert.deepEqual(statusRow(cards, it, '3 Dec, 16:14'), { word: 'Nothing needs you', tone: 'good', on: true, line: 'Last reading 3 Dec, 16:14.' });
});

test('DEV-12 Redis switched off in the settings is Off, grey and not counted', () => {
  const p = pc({ redisState: 'ok', settings: { name: 'web-a', targets: [], collectors: { 'redis.info': { on: false } }, redis: {} } });
  const redis = by(areaCards(item(), p, when, 'UTC'), 'redis');
  assert.deepEqual([redis.tone, redis.word, redis.off], ['idle', 'Off', 'off']);
  assert.equal(needsYou(redis), false);
  assert.equal(detailSay(redis, item(), p, dbMode(redis), 'on'), 'You switched Redis recording off in the settings.');
});

test('DEV-12 the detail of an off card shows one State fact, one reason and one quiet button', () => {
  const it = item(), p = offPc();
  const cards = areaCards(it, p, when, 'UTC');
  const sql = by(cards, 'sql'), redis = by(cards, 'redis');
  assert.deepEqual(statusFacts(sql, it, p, dbMode(sql), 'on', 'UTC', when, {}), [['State', 'Off']]);
  assert.deepEqual(statusFacts(redis, it, p, dbMode(redis), 'on', 'UTC', when, {}), [['State', 'Not set up']]);
  assert.equal(detailSay(sql, it, p, dbMode(sql), 'on'), 'SQL Server is on this PC. Recording it is optional and you have not turned it on. Nothing is broken.');
  assert.equal(detailSay(redis, it, p, dbMode(redis), 'on'), 'Not found on this PC. Nothing is broken. Set it up only if you use it.');
  for (const [card, label] of [[sql, 'Set up SQL recording'], [redis, 'Set up Redis recording']]) {
    const buttons = quiet(card, it, p);
    assert.deepEqual(buttons.map((b) => [b.label, b.style]), [[label, undefined]], 'quiet, never the filled primary button');
  }
});

test('DEV-12 a turned-on collector that cannot record stays red or amber, counted, with its fix button', () => {
  const it = item({}, { sql: { enabled: true, state: 'denied' } });
  const denied = areaCards(it, pc({ sqlState: 'needs-grant', redisState: 'password-refused' }), when, 'UTC');
  assert.deepEqual([by(denied, 'sql').tone, by(denied, 'sql').word, by(denied, 'sql').off], ['bad', 'No access', undefined]);
  assert.deepEqual([by(denied, 'redis').tone, by(denied, 'redis').off], ['bad', undefined]);
  assert.deepEqual(denied.filter(needsYou).map((c) => c.id), ['sql', 'redis']);
  assert.equal(headlineOf(denied, it).text, '2 things need you: SQL Server and Redis');
  assert.equal(by(denied, 'sql').off, undefined);
  const grant = by(denied, 'sql');
  assert.deepEqual(detailButtons(grant, it, pc({ sqlState: 'needs-grant' }), 'grant', 'on', false).map((b) => b.style), [undefined, undefined, 'primary']);
  // The service is set up but stopped: it was turned on and cannot record.
  const stopped = areaCards(item(), pc({ sqlRunning: false }), when, 'UTC');
  assert.equal(by(stopped, 'sql').off, undefined, 'a set-up collector that is stopped is not "off by choice"');
  // Off cards beside a real problem: the headline counts the problem only and names no optional card.
  const mixed = areaCards(item(), offPc({ redisState: 'ok', mongoState: 'auth-refused' }), when, 'UTC');
  assert.equal(headlineOf(mixed, item()).text, '1 thing needs you: MongoDB');
  assert.equal(statusRow(mixed, item(), 'x').word, 'MongoDB needs you');
});

test('DEV-12 a recorder paused by the person is grey, not counted, and the headline says it is paused', () => {
  const it = item(), p = pc({ redisState: 'ok', mongoState: 'ok' });
  const cards = areaCards(it, p, when, 'UTC', { paused: true });
  const rec = cards[0];
  assert.deepEqual([rec.tone, rec.word, rec.note], ['idle', 'Paused by you', 'You paused it. Nothing was deleted.']);
  assert.equal(needsYou(rec), false);
  assert.deepEqual(headlineOf(cards, it, 'x'), { tone: 'idle', text: 'Recording is paused', sub: 'You paused it. Open Recorder and press Start recording.' });
  assert.deepEqual(statusRow(cards, it, 'x'), { word: 'Recorder paused', tone: 'idle', on: false, line: 'You paused it. Nothing was deleted.' });
  const rm = recorderMode(it, p, { paused: true });
  assert.equal(rm, 'paused');
  assert.equal(detailSay(rec, it, p, 'unknown', rm), 'You paused recording. Nothing is broken and nothing was deleted.');
  assert.deepEqual(detailButtons(rec, it, p, 'unknown', rm, false).map((b) => [b.key, b.style]), [['snap', 'quiet'], ['start-rec', undefined]], 'Start recording is not the filled button when the person paused it');
  assert.equal(statusFacts(rec, it, p, 'unknown', rm, 'UTC', when, { paused: true })[0][1], 'Paused by you');
});

test('DEV-12 paused beside a real problem keeps the problem red and counted', () => {
  const it = item(), p = pc({ redisState: 'password-refused', mongoState: 'ok' });
  const cards = areaCards(it, p, when, 'UTC', { paused: true });
  assert.deepEqual(cards.filter(needsYou).map((c) => c.id), ['redis']);
  const head = headlineOf(cards, it);
  assert.deepEqual([head.tone, head.text, head.sub], ['bad', 'Recording is paused', 'You paused it. Also needs you: Redis.']);
  assert.deepEqual(statusRow(cards, it, 'x').word, 'Recorder paused. Redis needs you');
  assert.equal(statusRow(cards, it, 'x').tone, 'bad');
  const amber = areaCards(item({}, { unread: 1, freePercent: 12 }), pc({ redisState: 'ok', mongoState: 'ok' }), when, 'UTC', { paused: true });
  assert.equal(headlineOf(amber, item()).tone, 'warn', 'paused beside an amber problem is amber');
});

test('DEV-12 stopped by a problem stays red, never grey', () => {
  for (const state of [{ state: 'stopped', tone: 'bad' }, { state: 'disk-low', tone: 'bad' }]) {
    const it = item({}, { freePercent: 4 }, state), cards = areaCards(it, pc({ redisState: 'ok', mongoState: 'ok' }), when, 'UTC');
    assert.equal(cards[0].tone, 'bad');
    assert.equal(headlineOf(cards, it).tone, 'bad');
    assert.equal(statusRow(cards, it, 'x').tone, 'bad');
  }
  const room = areaCards(item(), pc(), when, 'UTC', { room: true });
  assert.equal(room[0].tone, 'bad');
});

test('DEV-12 another server: SQL off is grey with its optional reason, and the admin is asked, not told of a problem', () => {
  const it = item({ thisPc: false }, { sql: { enabled: false, state: 'off' } });
  const cards = areaCards(it, pc(), when, 'UTC');
  const sql = by(cards, 'sql');
  assert.deepEqual([sql.tone, sql.word, sql.note, sql.off], ['idle', 'Off', 'Optional. Not turned on at this server.', 'off']);
  assert.equal(needsYou(sql), false);
  assert.equal(detailSay(sql, it, pc(), dbMode(sql), 'on'), 'This Blackbox is not recording SQL Server. Recording it is optional. Nothing is broken.');
  assert.deepEqual(detailButtons(sql, it, pc(), dbMode(sql), 'on', false).map((b) => [b.key, b.label, b.style]), [['admin', 'Copy a request for the server admin', undefined]]);
  assert.equal(noteFor('web', [sql]), ['Hello,', '', 'Unravis Blackbox on the server "web" is not recording SQL Server. It is turned off. Nothing is broken.', 'If you want it recorded, please turn it on. If you do not use it, ignore this note.', '', 'Thank you.'].join('\n'));
  // Redis and MongoDB of another server keep their own wording and are not off by choice.
  for (const id of ['redis', 'mongo']) {
    assert.match(by(cards, id).word, /Not known from here/);
    assert.equal(by(cards, id).off, undefined);
    assert.deepEqual(detailButtons(by(cards, id), it, pc(), dbMode(by(cards, id)), 'on', false).map((b) => [b.label, b.style]), []); // nothing to act on, as in the prototype (DEV-12)
  }
  // A server whose recorder says nothing about SQL stays "Not known from here", and the headline names only what is off by choice.
  const silent = areaCards(item({ thisPc: false }, {}), pc(), when, 'UTC');
  assert.match(by(silent, 'sql').word, /Not known from here/);
  assert.equal(by(silent, 'sql').off, undefined);
  assert.equal(headlineOf(cards, it, 'x').sub, 'Last reading x. Not in use (optional): SQL Server.');
  // A real problem on another server's note still reads as a problem.
  const bad = areaCards(item({ thisPc: false }, { sql: { enabled: true, state: 'denied' } }), pc(), when, 'UTC');
  assert.deepEqual([by(bad, 'sql').tone, by(bad, 'sql').off], ['bad', undefined]);
  assert.deepEqual(detailButtons(by(bad, 'sql'), item({ thisPc: false }), pc(), 'unknown', 'on', false).map((b) => b.label), ['Copy a note for the server admin']);
});

test('DEV-12 the admin note lists real problems only', () => {
  const it = item(), cards = areaCards(it, offPc({ redisState: 'ok', mongoState: 'auth-refused' }), when, 'UTC');
  const note = noteFor('web', cards.filter(needsYou));
  assert.match(note, /MongoDB/);
  assert.doesNotMatch(note, /SQL Server|Redis/);
});

test('DEV-12 the new words pass the copy lint', () => {
  const { blackboxWholeCopyEntries } = loadTypeScript('src/lib/copy/blackboxWholeCopy.ts');
  assert.deepEqual(lintScreenStrings(blackboxWholeCopyEntries(), deck.terms), []);
});

// DEV-12: Redis or MongoDB on another server that is "not known from here" shows one State fact and no footer button.
const detail = loadTypeScript('src/lib/blackboxDetail.ts');
const detailOf = (id, it, p, session) => {
  const card = areaCards(it, p, when, 'UTC', session).find((c) => c.id === id);
  const mode = detail.dbMode(card, session);
  return { card, buttons: detail.detailButtons(card, it, p, mode, 'on', false), facts: detail.statusFacts(card, it, p, mode, 'on', 'UTC', when, session ?? {}) };
};

test('DEV-12 another server: a not-known Redis or MongoDB card has one State fact and no buttons', () => {
  for (const id of ['redis', 'mongo']) {
    const { card, facts, buttons } = detailOf(id, item({ thisPc: false }), pc());
    assert.ok(card.help);
    assert.deepEqual(facts, [['State', card.word]]);
    assert.match(card.word, /^Not known from here$/i);
    assert.deepEqual(buttons, []);
  }
});

test('DEV-12 another server: a refused Redis card still offers the admin button', () => {
  const forced = { id: 'redis', title: 'Redis', tone: 'bad', word: 'Refused', sub: '', note: 'x', access: 'refused' };
  assert.ok(detail.detailButtons(forced, item({ thisPc: false }), pc(), detail.dbMode(forced), 'on', false).some((b) => b.key === 'admin'));
  assert.equal(detail.isNotKnown(forced, item({ thisPc: false }), detail.dbMode(forced)), false);
});

test('DEV-12 this PC cards are unchanged', () => {
  const here = item({ thisPc: true });
  for (const id of ['redis', 'mongo']) {
    const { card, buttons } = detailOf(id, here, pc({ redisState: 'not-installed', mongoState: 'not-installed' }));
    assert.equal(detail.isNotKnown(card, here, detail.dbMode(card)), false);
    assert.ok(buttons.length > 0);
    assert.ok(!buttons.some((b) => b.key === 'admin'));
  }
});

test('BL-1125 the opened No report card (Redis, MongoDB): its own note, Check again (primary) then a quiet Set up; Not set up is unchanged', () => {
  const it = item();
  const noReportNote = (n) => `Unravis is set to record ${n}, but the recorder has sent nothing about it lately. Press Check again. If it stays like this, restart the recorder.`;
  const cases = [
    ['set up but silent', pc({ redisState: 'unknown', mongoState: 'unknown', settings: { name: 'web-a', targets: [], redis: { port: 6379 }, mongo: { port: 27017 } } })],
    ['settings unread', pc({ redisState: 'unknown', mongoState: 'unknown', settings: undefined })]
  ];
  for (const [name, p] of cases) {
    const cards = areaCards(it, p, when, 'UTC');
    for (const [id, title] of [['redis', 'Redis'], ['mongo', 'MongoDB']]) {
      const card = by(cards, id);
      assert.equal(card.word, 'No report', name + ' ' + id);
      assert.equal(card.access, 'unknown');
      assert.equal(card.action?.label, 'Check again');
      const mode = dbMode(card);
      assert.equal(mode, 'setup');
      assert.equal(detailSay(card, it, p, mode, 'on'), card.note, name + ' ' + id);
      assert.ok(card.note && !/has not reported on/.test(card.note));
      const buttons = detailButtons(card, it, p, mode, 'on', false);
      assert.deepEqual(buttons.map((b) => [b.key, b.label, b.style]), [['check', 'Check again', 'primary'], ['sub:db-change', 'Set up ' + title + ' recording', 'quiet']], name + ' ' + id);
      assert.equal(buttons[1].screen.view, 'db-change');
      if (name === 'set up but silent') assert.equal(card.note, noReportNote(title));
      // Other server: nothing changes (no Check again, no set-up).
      const other = item({ thisPc: false });
      assert.deepEqual(detailButtons(card, other, p, mode, 'on', false).map((b) => b.key), ['admin']);
    }
  }
  // Not set up: the old sentence and the one set-up button.
  const p = offPc({ redisState: 'unknown', mongoState: 'unknown' });
  for (const [id, title] of [['redis', 'Redis'], ['mongo', 'MongoDB']]) {
    const card = by(areaCards(it, p, when, 'UTC'), id);
    assert.equal(card.word, 'Not set up');
    assert.equal(detailSay(card, it, p, dbMode(card), 'on'), 'Not found on this PC. Nothing is broken. Set it up only if you use it.');
    assert.deepEqual(detailButtons(card, it, p, dbMode(card), 'on', false).map((b) => [b.label, b.style]), [['Set up ' + title + ' recording', undefined]]);
  }
});

test('BL-AUD-086 the note for another server\'s admin says how to find out what is wrong there: the read-only check, then Thank you (owner, 25 Dec)', () => {
  const { noteFor } = loadTypeScript('src/lib/blackboxStatusActions.ts');
  const note = noteFor('web-e', [{ id: 'recorder', title: 'Recorder', note: 'Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.', tone: 'bad', word: 'Not answering' }]);
  assert.equal(note, ['Hello,', '', 'Unravis Blackbox on the server "web-e" needs help with:', '- Recorder: Nothing answered at http://web-e:7788. The server may be off, or the port is blocked.', '',
    'To find out what is wrong, open PowerShell as administrator on web-e and run:', '', '    unravis-blackbox doctor', '', 'It only reads and changes nothing. Please send me what it prints.', '', 'Thank you.'].join('\n'));
  // Something off by choice is a request, not a problem: it does not ask for the check.
  assert.doesNotMatch(noteFor('web', [{ id: 'sql', title: 'SQL Server', note: 'Optional.', off: 'off' }]), /unravis-blackbox doctor/);
});
