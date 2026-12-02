const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBFLOW-4, 5, 7, 9, 10, 16, 17 and 18: chips, tiles, the one-Blackbox rule, the footer, the pack steps, the SQL step and the headline.
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const { chip, chips } = loadTypeScript('src/lib/copy/chipWords.ts');
const { recordedBy, draftBlackbox, withoutBlackbox } = loadTypeScript('src/lib/blackboxCaseCard.ts');
const { databasesNeedingFix, nextLineFor } = loadTypeScript('src/lib/blackboxHeadline.ts');
const { BBS_TEXT } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { REDISC_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisCopy.ts');
const { MONGOC_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoCopy.ts');
const { WIZ } = loadTypeScript('src/lib/copy/sourceWizardCopy.ts');
const { BBW_TEXT } = loadTypeScript('src/lib/copy/blackboxWizardCopy.ts');
const { BB_TEXT } = loadTypeScript('src/lib/copy/blackboxCopy.ts');

test('the chip helper capitalises the first letter only', () => {
  assert.equal(chip('collecting'), 'Collecting');
  assert.equal(chip('set to record'), 'Set to record');
  assert.equal(chip('SQL off'), 'SQL off');
  assert.equal(chip(''), '');
  assert.deepEqual(chips({ a: 'off', b: 'needs access' }), { a: 'Off', b: 'Needs access' });
});

test('every Redis and MongoDB chip word starts with a capital', () => {
  for (const table of [REDISC_TEXT.chip, MONGOC_TEXT.chip]) {
    for (const [key, word] of Object.entries(table)) assert.match(word, /^[A-Z0-9]/, key + ': ' + word);
  }
});

test('the case tiles and the Blackbox cards carry the one-line difference', () => {
  for (const key of ['sql', 'redis', 'mongo']) assert.equal(WIZ.tiles[key].line, 'The data you investigate', key);
  assert.equal(WIZ.tiles.blackbox.line, 'What the recorder collects');
  assert.equal(WIZ.tiles.blackbox.name, 'Blackbox');
  assert.match(WIZ.blackbox.alsoRecorded('web-a'), /^Also recorded by a Blackbox: web-a$/);
});

test('the tile and the card use the chip words and say MongoDB, never bare Mongo', () => {
  assert.equal(BBS_TEXT.mongoTitle, 'MongoDB');
  assert.equal(WIZ.tiles.mongo.name, 'MongoDB');
});

const item = (id, name, sql) => ({ id, name, facts: sql ? { sql: { enabled: true, state: sql } } : undefined });
test('recordedBy matches by kind, and only while the recorder reads the database', () => {
  const items = [item('a', 'web-a', null), item('b', 'web-b', 'on')];
  assert.equal(recordedBy('sql', items, null), 'web-b');
  assert.equal(recordedBy('sql', [item('a', 'web-a', 'denied')], null), null);
  const pc = { listed: true, listId: 'a', redisState: 'ok', mongoState: 'denied' };
  assert.equal(recordedBy('redis', items, pc), 'web-a');
  assert.equal(recordedBy('mongo', items, pc), null);
  assert.equal(recordedBy('redis', items, { ...pc, listed: false }), null);
  assert.equal(recordedBy('redis', items, null), null);
});

test('a case draft reads one Blackbox: it can be found and replaced', () => {
  const list = [{ kind: 'sql', id: 1 }, { kind: 'blackbox', id: 2 }];
  assert.equal(draftBlackbox(list).id, 2);
  assert.equal(draftBlackbox([{ kind: 'sql', id: 1 }]), null);
  assert.deepEqual(withoutBlackbox(list).map((s) => s.kind), ['sql']);
});

const card = (id, tone, title) => ({ id, tone, title, word: '', note: '' });
test('the headline counts and names the databases that need a fix', () => {
  const cards = [card('sql', 'bad', 'SQL Server'), card('redis', 'good', 'Redis'), card('mongo', 'idle', 'MongoDB'), card('sites', 'bad', 'Sites')];
  const got = databasesNeedingFix(cards);
  assert.equal(got.fix.length, 1);
  assert.equal(got.total, 2);
  const line = nextLineFor({ state: 'running' }, true, null, cards);
  assert.equal(line, 'Recording. 1 of 2 databases needs a fix: SQL Server.');
  assert.doesNotMatch(line, /Nothing to do/);
});

test('the headline keeps the plain line when nothing needs a fix, and for other states', () => {
  const fine = [card('sql', 'good', 'SQL Server')];
  assert.equal(nextLineFor({ state: 'running' }, true, null, fine), BB_TEXT.stateNext.running);
  const failing = [card('sql', 'bad', 'SQL Server')];
  assert.doesNotMatch(nextLineFor({ state: 'unreachable' }, false, 'url', failing), /Recording\./);
  assert.match(BBS_TEXT.headFix(2, 3, ['SQL Server', 'MongoDB']), /^Recording\. 2 of 3 databases need a fix: SQL Server, MongoDB\.$/);
});

test('the footer says where a recorder is saved, and the case card says one Blackbox', () => {
  assert.match(WIZ.footer, /Adding a recorder saves it in the Blackbox list for all cases\. Cancelling this case does not remove it\./);
  assert.match(WIZ.footerAdd, /Cancelling this case does not remove it\./);
  assert.match(WIZ.blackbox.oneOnly, /^A case reads one Blackbox\./);
  assert.match(WIZ.blackbox.alreadyReads('web-a'), /A case reads one Blackbox/);
  assert.equal(WIZ.blackbox.switchTo('web-b'), 'Read web-b instead');
  assert.match(WIZ.added.recorder, /Blackbox list/);
});

test('the pack steps are plain and tell the owner to run as administrator', () => {
  const steps = [BBW_TEXT['result.packStep1'], BBW_TEXT['result.packStep2'], BBW_TEXT['result.packStep4']].join(' ');
  assert.match(steps, /Run as administrator/);
  assert.match(steps, /read key/);
  assert.match(steps, /once/);
  assert.doesNotMatch(steps, /\bpack\b/i);
  assert.match(BBW_TEXT['result.packTitle'], /zip file/i);
});

test('the SQL step does not say there is nothing to choose while it offers a choice', () => {
  assert.doesNotMatch(BBW_TEXT['sql.allRecordedChoose'](12), /nothing to choose/i);
  assert.match(BBW_TEXT['sql.allRecorded'](12), /nothing to choose/i);
  const step = read('src/components/blackboxWizard/StepSql.svelte');
  assert.match(step, /hasChoice/);
  assert.match(step, /allRecordedChoose/);
});

test('the case panel says a case reads one Blackbox', () => {
  assert.match(BB_TEXT.caseUseIntro, /^A case reads one Blackbox/);
  assert.match(BB_TEXT.caseUseOther('web-a'), /A case reads one Blackbox/);
});
