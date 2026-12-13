const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const A = loadTypeScript('src/lib/blackboxApproval.ts');
const C = loadTypeScript('src/lib/copy/blackboxApprovalCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');

// BL-998: the Windows approval step of the Mongo and Redis login. The wording was approved by the owner as written.
test('the countdown writes minutes and two-digit seconds and never goes below zero', () => {
  assert.equal(A.countdown(120), '2:00');
  assert.equal(A.countdown(119), '1:59');
  assert.equal(A.countdown(59), '0:59');
  assert.equal(A.countdown(5), '0:05');
  assert.equal(A.countdown(0), '0:00');
  assert.equal(A.countdown(-3), '0:00');
  assert.equal(A.countdown(Number.NaN), '0:00');
  assert.equal(A.countdown(A.secondsLeft(1000, 1000)), '2:00');
  assert.equal(A.countdown(A.secondsLeft(1000, 2000)), '1:59');
  assert.equal(A.secondsLeft(0, A.WAIT_SECONDS * 1000 + 5000), 0);
});

test('Cancel is ignored in the first 800 ms and accepted after', () => {
  assert.equal(A.cancelAllowed(10_000, 10_000), false);
  assert.equal(A.cancelAllowed(10_000, 10_000 + A.CANCEL_GUARD_MS - 1), false);
  assert.equal(A.cancelAllowed(10_000, 10_000 + A.CANCEL_GUARD_MS), true);
});

test('a user name or password typed into the address is seen, a plain address is not', () => {
  for (const bad of ['mongodb://user@host:27017', 'mongodb://user:secret@host:27017/db', 'mongodb+srv://bob@cluster0.example.net']) assert.equal(A.addressHasLogin(bad), true, bad);
  for (const ok of ['mongodb://localhost:27017', '', 'mongodb://host/db?authSource=a@b', 'localhost:27017']) assert.equal(A.addressHasLogin(ok), false, ok);
});

test('each outcome is mapped by the server reason, not by text', () => {
  assert.equal(A.failureOf('declined', 'mongo').kind, 'declined');
  assert.equal(A.failureOf('declined', 'mongo').blocked, false);
  assert.equal(A.failureOf('no-admin', 'redis').kind, 'no-admin');
  assert.equal(A.failureOf('no-admin', 'redis').blocked, true);
  assert.equal(A.failureOf('helper-changed', 'mongo').kind, 'changed');
  assert.equal(A.failureOf('helper-changed', 'mongo').blocked, true);
  const m = A.failureOf('mongo-auth-refused', 'mongo');
  assert.equal(m.lead, 'Mongo refused this login.');
  assert.equal(m.focus, 'password');
  assert.match(m.text, /user name, password and login database/);
  const r = A.failureOf('redis-password-refused', 'redis');
  assert.equal(r.lead, 'Redis refused this login.');
  assert.match(r.text, /Check the password, then try again\./);
});

test('the page answers its own two-minute timeout', () => {
  const t = A.timedOut('mongo');
  assert.equal(t.kind, 'timeout');
  assert.equal(t.lead, 'Windows was not answered in time.');
  assert.equal(t.blocked, false);
});

test('a reason the page does not know keeps the server words', () => {
  for (const r of ['mongo-not-trusted', 'other', 'handover-failed', 'login-handover', undefined, '']) assert.equal(A.failureOf(r, 'redis'), undefined, String(r));
  const all = Object.values(A.REASONS).flat();
  assert.equal(new Set(all).size, all.length);
});

test('the watch shows the panel only after a second, and keeps the refusal reason', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let waiting = 0, ended = 0;
  const watch = A.createWatch({ onWaiting: () => { waiting++; }, onEnd: () => { ended++; } });
  let finish;
  const done = watch.run(() => new Promise((res) => { finish = res; }));
  t.mock.timers.tick(999);
  assert.equal(waiting, 0);
  t.mock.timers.tick(2);
  assert.equal(waiting, 1);
  finish('ok');
  assert.equal(await done, 'ok');
  assert.equal(ended, 1);
  const quick = A.createWatch({ onWaiting: () => { waiting++; }, onEnd: () => {} });
  await assert.rejects(quick.run(() => Promise.reject({ refusal: { reason: 'declined' } })));
  t.mock.timers.tick(5000);
  assert.equal(waiting, 1);
  assert.equal(quick.reason, 'declined');
});

test('abort cancels the call and says why', async () => {
  const watch = A.createWatch({ onWaiting: () => {}, onEnd: () => {} });
  const done = watch.run((signal) => new Promise((_, reject) => signal.addEventListener('abort', () => reject(new Error('aborted')))));
  watch.abort('cancel');
  await assert.rejects(done, /aborted/);
  assert.equal(watch.ended, 'cancel');
});

test('the approved wording passes the copy lint except the four lines kept as written, and avoids the banned words', () => {
  const approvedAsIs = ['approval.doneCharts', 'approval.help', 'approval.howLines.false.3', 'approval.howLines.true.3'];
  const found = lintCopy(C.approvalLintEntries(), []).map((f) => f.id).sort();
  assert.deepEqual(found, approvedAsIs.slice().sort());
  const text = C.approvalLintEntries().map((e) => e.text).join(' ');
  for (const banned of ['keeper', 'handover', 'named pipe', 'UAC', 'elevation', 'DPAPI']) assert.ok(!text.includes(banned), banned);
  assert.match(C.APPROVAL.howLines(false)[3], /^On a PC set up only for you, other programs/);
  assert.match(C.APPROVAL.howLines(true)[3], /^On this server, other programs/);
});
