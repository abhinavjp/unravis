const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The pure decisions of the "Connect Mongo to the recorder" popup.
const f = loadTypeScript('src/lib/blackboxMongoFlow.ts');
const { MONGOX_TEXT: T } = loadTypeScript('src/lib/copy/blackboxMongoConnectCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const sec = (kind, extra) => ({ kind, line: 'line', showScript: false, script: '', ...extra });
const withScript = { showScript: true, script: 'S' };

test('before any check the primary is Next, off, unless recording or a script is offered', () => {
  for (const kind of ['down', 'wide', 'not-installed', 'unknown']) {
    assert.deepEqual(f.mongoStep1Plan(sec(kind, withScript), true, false, false), { label: T.next, disabled: true, goes: 'none', note: T.nextLocked }, kind);
  }
  assert.deepEqual(f.mongoStep1Plan(sec('recording'), false, false, false), { label: T.next, disabled: false, goes: 'step4' });
  assert.equal(f.mongoStep1Plan(sec('recording'), false, true, true).disabled, true);
});

test('none and refused with a script offer the read-only user; without one the button is off with a note', () => {
  for (const kind of ['none', 'refused']) {
    assert.deepEqual(f.mongoStep1Plan(sec(kind, withScript), false, false, true), { label: T.makeUser, disabled: false, goes: 'step2' }, kind);
    assert.equal(f.mongoStep1Plan(sec(kind, withScript), false, true, true).disabled, true, 'busy');
    assert.deepEqual(f.mongoStep1Plan(sec(kind), false, false, true), { label: T.makeUser, disabled: true, goes: 'none', note: T.scriptMissing }, kind);
  }
});

test('down offers Test again, busy says Checking', () => {
  assert.deepEqual(f.mongoStep1Plan(sec('down'), false, false, true), { label: T.testAgain, disabled: false, goes: 'recheck' });
  assert.deepEqual(f.mongoStep1Plan(sec('down'), false, true, true), { label: T.checking, disabled: true, goes: 'recheck' });
});

test('wide blocks the test until the tick', () => {
  const p = f.mongoStep1Plan(sec('wide'), false, false, true);
  assert.equal(p.disabled, true);
  assert.equal(p.note, T.acceptFirst);
  assert.equal(f.mongoStep1Plan(sec('wide'), true, false, true).disabled, false);
  assert.equal(f.mayTest(sec('wide'), false, false), false);
  assert.equal(f.mayTest(sec('wide'), true, false), true);
  assert.equal(f.mayTest(sec('wide'), true, true), false);
  assert.equal(f.mayTest(sec('down'), false, false), true);
});

test('the script text never holds the typed password', () => {
  const pw = 'Tr0ub4dor&3-typed';
  const script = 'db.createUser({ user: "unravis-bb", pwd: passwordPrompt() })';
  assert.equal(f.mongoScript(script), script);
  assert.ok(!f.mongoScript(script).includes(pw));
  assert.equal(f.scriptWithPassword, undefined);
});

test('the result line adds the database count only when the server sent one', () => {
  const now = new Date(2026, 11, 1, 9, 5);
  const rec = (extra) => sec('recording', extra);
  assert.equal(f.resultText(rec({ databases: 3 }), now), T.testedAt(T.connected + ' (3 databases)', '09:05'));
  assert.equal(f.resultText(rec({ databases: 1, lastOK: '09:00' }), now), T.testedAt(T.connected + ' (1 database)' + T.lastRead('09:00'), '09:05'));
  assert.equal(f.resultText(rec({}), now), T.testedAt(T.connected, '09:05'));
  assert.equal(f.resultText(sec('wide'), now), T.testedAt(T.wide, '09:05'));
  assert.equal(f.resultText(sec('refused'), now), T.testedAt('line', '09:05'));
  assert.equal(f.databasesText(-1), '');
});

test('the Mongo popup words pass the copy checks', () => {
  const texts = [];
  for (const [k, v] of Object.entries(T)) {
    if (typeof v === 'string') texts.push({ id: k, text: v });
    else if (Array.isArray(v)) v.forEach((s, i) => texts.push({ id: k + i, text: s }));
  }
  texts.push({ id: 'databases', text: T.databases(1) + ' ' + T.databases(4) });
  assert.deepEqual(lintCopy(texts, []).filter((x) => x.rule === 'causal' || x.rule === 'wording'), []);
  assert.doesNotMatch(texts.map((t) => t.text).join('\n'), /\b(json|acl|resp|endpoint|http|api)\b/i);
});

test('the shared helpers are the Redis popup ones', () => {
  assert.equal(f.stepDots(2, 'none').length, 4);
  assert.equal(f.startMode({ kind: 'recording' }), 'manage');
  assert.equal(f.startMode({ kind: 'none' }), 'flow');
});
