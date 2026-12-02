const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The pure decisions of the "Connect Redis to the recorder" popup.
const f = loadTypeScript('src/lib/blackboxRedisFlow.ts');
const { REDISX_TEXT: T } = loadTypeScript('src/lib/copy/blackboxRedisConnectCopy.ts');
const sec = (kind, extra) => ({ kind, line: 'line', showScript: false, script: '', hasUserStep: true, ...extra });
const withScript = { showScript: true, script: 'S' };

test('before any Check the primary is Next, off, with the note, unless the stored state is recording or already offers the user', () => {
  for (const kind of ['down', 'old', 'not-trusted', 'not-installed', 'unknown']) {
    const p = f.step1Plan(sec(kind, withScript), true, false, false);
    assert.deepEqual(p, { label: T.next, disabled: true, goes: 'none', note: T.nextLocked }, kind);
  }
  assert.deepEqual(f.step1Plan(sec('recording'), false, false, false), { label: T.next, disabled: false, goes: 'step4' });
});

test('before any Check, none, refused and denied with a script already offer Make the read-only user', () => {
  for (const kind of ['none', 'refused', 'denied']) {
    assert.deepEqual(f.step1Plan(sec(kind, withScript), false, false, false), { label: T.makeUser, disabled: false, goes: 'step2' }, kind);
    assert.equal(f.step1Plan(sec(kind, withScript), false, true, false).disabled, true, 'busy');
    for (const extra of [{ showScript: true, script: '' }, { showScript: false, script: 'S' }]) {
      assert.deepEqual(f.step1Plan(sec(kind, extra), false, false, false), { label: T.next, disabled: true, goes: 'none', note: T.nextLocked }, kind);
    }
  }
});

test('recording goes to step 4', () => {
  assert.deepEqual(f.step1Plan(sec('recording'), false, false, true), { label: T.next, disabled: false, goes: 'step4' });
  assert.equal(f.step1Plan(sec('recording'), false, true, true).disabled, true);
});

test('none, refused and denied offer the user only with a script from the server', () => {
  for (const kind of ['none', 'refused', 'denied']) {
    assert.deepEqual(f.step1Plan(sec(kind, withScript), false, false, true), { label: T.makeUser, disabled: false, goes: 'step2' }, kind);
    const noScript = f.step1Plan(sec(kind, { showScript: true, script: '' }), false, false, true);
    assert.equal(noScript.disabled, true);
    assert.equal(noScript.goes, 'none');
    assert.equal(noScript.note, T.scriptMissing);
    assert.equal(f.step1Plan(sec(kind, { showScript: false, script: 'S' }), false, false, true).disabled, true, 'a script the server did not release is never used');
  }
});

test('down, not-trusted, unknown and not-installed test again', () => {
  for (const kind of ['down', 'not-trusted', 'unknown', 'not-installed']) {
    assert.deepEqual(f.step1Plan(sec(kind), false, false, true), { label: T.testAgain, disabled: false, goes: 'recheck' }, kind);
    assert.deepEqual(f.step1Plan(sec(kind), false, true, true), { label: T.checking, disabled: true, goes: 'recheck' }, kind);
  }
});

test('old Redis needs the tick, never offers the script, and tests again', () => {
  const without = f.step1Plan(sec('old', { hasUserStep: false, ...withScript }), false, false, true);
  assert.deepEqual(without, { label: T.testAgain, disabled: true, goes: 'recheck', note: T.acceptFirst });
  const withTick = f.step1Plan(sec('old', { hasUserStep: false, ...withScript }), true, false, true);
  assert.deepEqual(withTick, { label: T.testAgain, disabled: false, goes: 'recheck' });
  assert.equal(f.mayCheck(sec('old'), false, false), false);
  assert.equal(f.mayCheck(sec('old'), true, false), true);
  assert.equal(f.mayCheck(sec('down'), false, false), true);
  assert.equal(f.mayCheck(sec('down'), false, true), false);
});

test('the popup opens in manage mode only when Redis is recording', () => {
  assert.equal(f.startMode(sec('recording')), 'manage');
  for (const kind of ['none', 'refused', 'down', 'old', 'denied', 'not-trusted', 'not-installed', 'unknown']) assert.equal(f.startMode(sec(kind)), 'flow', kind);
});

test('the copied script has # plus 64 hex characters and never the typed password', async () => {
  const script = 'replace PASTE_A_PASSWORD first\nACL SETUSER unravis-bb on >PASTE_A_PASSWORD -@all';
  const typed = 'hunter2-Secret';
  const out = await f.scriptWithPasswordHash(script, typed);
  assert.match(out, /on #[0-9a-f]{64} -@all/);
  assert.ok(!out.includes(typed));
  assert.ok(!out.includes('>'));
  assert.equal(await f.passwordHashHex('abc'), 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
  assert.equal(await f.scriptWithPasswordHash(script, ''), script);
  assert.equal(await f.scriptWithPasswordHash('', 'abc'), '');
});

test('the undo part starts at its own line and is empty when the script has none', () => {
  const script = 'make\n\nTo take the user away again:\nACL DELUSER unravis-bb';
  assert.equal(f.undoPart(script), 'To take the user away again:\nACL DELUSER unravis-bb');
  assert.equal(f.undoPart('make only'), '');
  assert.equal(f.undoPart(''), '');
});

test('the backtick splitter marks odd parts as code and keeps a stray backtick as text', () => {
  assert.deepEqual(f.splitTicks(''), []);
  assert.deepEqual(f.splitTicks('plain'), [{ text: 'plain', code: false }]);
  assert.deepEqual(f.splitTicks('a `b` c'), [{ text: 'a ', code: false }, { text: 'b', code: true }, { text: ' c', code: false }]);
  assert.deepEqual(f.splitTicks('`b`'), [{ text: 'b', code: true }]);
  assert.deepEqual(f.splitTicks('a `b'), [{ text: 'a ', code: false }, { text: '`b', code: false }]);
  assert.deepEqual(f.splitTicks('a `b` c `d'), [{ text: 'a ', code: false }, { text: 'b', code: true }, { text: ' c ', code: false }, { text: '`d', code: false }]);
});

test('the stepper captions per path', () => {
  const caps = (step, skip) => f.stepDots(step, skip).map((d) => (d.done ? 'done:' : '') + d.caption);
  assert.deepEqual(f.stepDots(1, 'none').map((d) => d.label), ['Connection', 'Read-only user', 'Recorder access', 'Recording']);
  assert.deepEqual(caps(1, 'none'), ['', '', '', '']);
  assert.deepEqual(caps(2, 'none'), ['done:', '', '', '']);
  assert.deepEqual(caps(4, 'already'), ['done:', 'done:Already set', 'done:Already set', '']);
  assert.deepEqual(caps(4, 'notNeeded'), ['done:', 'done:Not needed', 'done:Already set', '']);
  assert.deepEqual(caps(4, 'none'), ['done:', 'done:', 'done:Already set', '']);
  assert.equal(f.skip2For({ hasUserStep: true }), 'already');
  assert.equal(f.skip2For({ hasUserStep: false }), 'notNeeded');
});

test('times are the local clock and the result panel ends with it', () => {
  assert.equal(f.clock(new Date(2026, 0, 2, 3, 4)), '03:04');
  assert.equal(f.clock('nope'), 'nope');
  const now = new Date(2026, 0, 2, 13, 5);
  assert.equal(f.resultText(sec('down', { line: 'It is down.' }), now), 'It is down. Tested at 13:05.');
  assert.equal(f.resultText(sec('recording', { lastOK: '12:59' }), now), 'Connected to Redis on this PC. Last read 12:59. Tested at 13:05.');
  assert.equal(f.resultText(sec('recording'), now), 'Connected to Redis on this PC. Tested at 13:05.');
  assert.equal(f.resultText(sec('old', { line: 'server words' }), now), T.old + ' Tested at 13:05.');
  assert.equal(f.stepTwoText(sec('refused', { line: 'No.' }), now), T.stillRefused + ' Tested at 13:05.');
  assert.equal(f.stepTwoText(sec('down', { line: 'Down.' }), now), 'Down. Tested at 13:05.');
});

test('the read-only user is the script\'s own', () => {
  assert.equal(f.READ_ONLY_USER, 'unravis-bb');
});
