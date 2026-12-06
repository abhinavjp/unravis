// FID-22: LOAD NOT DURATION (the path test is polled and never times out into an error), the old recorder, the client calls, the words.
const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const L = loadTypeScript('src/lib/blackboxDisks.ts');
const { DISKS, blackboxDisksCopyEntries } = loadTypeScript('src/lib/copy/blackboxDisksCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const waiting = { path: '\\\\fileserver\\backups', type: 'share', state: 'waiting' };
const ok = { path: '\\\\fileserver\\backups', type: 'share', state: 'ok', freePercent: 43.9, freeBytes: 1580e9, totalBytes: 3600e9, checkedAt: '2026-12-06T10:02:11Z' };

test('FID-22 a slow share keeps waiting: the test asks again until it answers, however many times', async () => {
  let asks = 0;
  const seen = [];
  const answer = await L.testPath(async () => (++asks < 200 ? waiting : ok), '\\\\fileserver\\backups', { sleep: async () => {}, onWaiting: (a) => seen.push(a.state) });
  assert.equal(asks, 200);
  assert.equal(seen.length, 199);
  assert.deepEqual(answer, ok);
});

test('FID-22 waiting is never an error and the poll has no time limit of its own', async () => {
  const slept = [];
  let asks = 0;
  const answer = await L.testPath(async () => (++asks < 4 ? waiting : { ...ok, state: 'unreachable', reason: 'notFound' }), 'x', { sleep: async (ms) => { slept.push(ms); } });
  assert.equal(answer.state, 'unreachable');
  assert.deepEqual(slept, [1500, 1500, 1500], 'one ask every second or two (api section 4)');
  const text = L.testResult(waiting, { recording: 'D' });
  assert.equal(text.tone, 'idle', 'grey, not red');
  assert.equal(text.text, 'Still waiting for this share. Nothing to do. Recording is not affected.');
  assert.doesNotMatch(text.text, /can't|not found|timed out|failed|error/i);
  // The source holds no timer, deadline or attempt cap for the poll.
  const src = require('node:fs').readFileSync(require('node:path').join(__dirname, '..', 'src/lib/blackboxDisks.ts'), 'utf8');
  const poll = src.slice(src.indexOf('export async function testPath'), src.indexOf('/** The sentence under the box'));
  assert.doesNotMatch(poll, /timeout|deadline|attempts|maxTries|Date\.now/i);
});

test('FID-22 leaving the screen stops the poll without an error; a real failure of the app itself passes through', async () => {
  const controller = new AbortController();
  let asks = 0;
  const answer = await L.testPath(async () => { if (++asks === 3) controller.abort(); return waiting; }, 'x', { sleep: async () => {}, signal: controller.signal });
  assert.equal(answer, null);
  await assert.rejects(L.testPath(async () => { throw new Error('offline'); }, 'x', { sleep: async () => {} }), /offline/);
});

test('FID-22 the finished test says what Windows said, and that the recorder reads with its own login', () => {
  const reached = L.testResult(ok, { recording: 'D' });
  assert.equal(reached.tone, 'good');
  assert.match(reached.text, /^Reached\. 1\.6 TB free of 3\.6 TB \(43%\)\./);
  assert.match(reached.text, /own Windows login/);
  const low = L.testResult({ ...ok, freePercent: 12, freeBytes: 432e9 }, { recording: 'D' });
  assert.equal(low.tone, 'warn');
  assert.match(low.text, /Low on space\. Only D: can stop the recording\./);
  const gone = L.testResult({ path: '\\\\old\\share', type: 'share', state: 'unreachable', reason: 'accessDenied' }, { recording: 'D' });
  assert.equal(gone.text, "Can't read \\\\old\\share. Windows says: access denied. Check the name, that the server is on, and that this PC may read it. Recording is not affected.");
  assert.equal(gone.tone, 'warn');
});

test('FID-22 a recorder that is too old: the fixed sentence, a refusal that is not a mistake of the person', () => {
  const failure = L.saveFailure({ reason: 'recorder-too-old', what: 'This recorder is too old to choose which drives to watch. Update it first.', error: 'x' });
  assert.equal(failure.tooOld, true);
  assert.equal(failure.text, 'This recorder is too old to choose which drives to watch. Update it first.');
  assert.equal(DISKS.tooOldFallback, failure.text);
  assert.equal(DISKS.tooOldUpdate, 'Update the recorder');
});

test('FID-22 the client has the four drives calls with typed answers and the body is the whole choice', async () => {
  const calls = [];
  globalThis.fetch = async (url, init) => { calls.push({ url, method: init.method, body: init.body && JSON.parse(init.body) }); return { ok: true, status: 200, json: async () => ({}) }; };
  const loaded = loadTypeScript('src/lib/blackbox.ts', { './api': { NO_SESSION_MESSAGE: 'no session', forgetSession() {}, readSessionToken: () => 'token' }, './zoneStamp': {}, './time': {}, './binaryBody': {}, './blackboxSeries': {}, './blackboxDisks': {} });
  const choice = { mode: 'selected', letters: ['E'], shares: ['\\\\fileserver\\backups'] };
  await loaded.blackboxApi.disks();
  await loaded.blackboxApi.disksPlan({ ...choice, check: true });
  await loaded.blackboxApi.disksTest('\\\\fileserver\\backups');
  await loaded.blackboxApi.disksSave(choice);
  assert.deepEqual(calls.map((c) => c.method + ' ' + c.url), [
    'GET /api/blackbox/this-pc/disks', 'POST /api/blackbox/this-pc/disks/plan', 'POST /api/blackbox/this-pc/disks/test', 'POST /api/blackbox/this-pc/disks'
  ]);
  assert.deepEqual(calls[1].body, { ...choice, check: true });
  assert.deepEqual(calls[2].body, { path: '\\\\fileserver\\backups' });
  assert.deepEqual(calls[3].body, choice);
  delete globalThis.fetch;
});

test('FID-22 the words pass the copy lint and the card never says "floor"', () => {
  assert.deepEqual(lintScreenStrings(blackboxDisksCopyEntries(), deck.terms), []);
  for (const entry of blackboxDisksCopyEntries()) assert.doesNotMatch(entry.text, /\bfloor\b/i, entry.id);
});
