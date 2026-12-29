const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// HOTFIX-TRUST (BL-1208), second half. On a real server the form worked for "localhost" and failed for the machine's own IP address or name: the
// page knew only the host names this PC lists, the server also knew its own addresses and aliases, so the page called the same server "another
// computer", dropped the certificate tick and then refused the connection. The page now asks the server (blackboxThisPc.ts). These tests hold:
// the page rule and the server rule agree on one shared table, the answer of the server is what the whole form uses, and a failed or slow answer
// never turns into "this PC" and never shows certificate words about a state still being asked. Stand-in names only.

const calls = { test: [], thisPc: [] };
let failWith = null;
class ApiError extends Error { constructor(message, code) { super(message); this.code = code; } }
const apiStub = {
  api: {
    testSqlConnection: async (b) => { calls.test.push(b); if (failWith) throw failWith; return { ok: true }; },
    saveSqlConnection: async () => ({ id: 'saved1' }),
    checkConnection: async () => ({ ok: true, reasonCode: 'ok', plain: 'fine', nextStep: {}, tookMs: 1 })
  },
  ApiError
};
const C = loadTypeScript('src/lib/blackboxStatusConnection.ts', { './api': apiStub });
const W = loadTypeScript('src/lib/blackboxWhole.ts');
const P = loadTypeScript('src/lib/blackboxThisPc.ts');
// Windows checkouts may carry CRLF; the wiring checks below match across lines.
const read = (...p) => fs.readFileSync(path.resolve(__dirname, '..', ...p), 'utf8').replace(/\r\n/g, '\n');

const table = JSON.parse(fs.readFileSync(path.resolve(__dirname, '..', '..', 'internal', 'bbsql', 'testdata', 'this-pc-table.json'), 'utf8'));
/** What the page is told: the machine's host names only (the server lists no addresses and no aliases). */
const OWN = table.machine.names;
const pc = { available: true, scanned: true, installed: true, running: true, settings: { name: 'web-a', targets: [] }, ownNames: OWN };
const draft = (over = {}) => ({ ...C.connectionDraft(pc, 'sql', false), auth: 'sql', user: 'reader', password: 'stand-in', ...over });
const OLD_GO = 'The server\u2019s certificate is not trusted. Tick "Trust server certificate" for a server you know, or install its certificate.';

test('HOTFIX-TRUST the page rule and the server rule agree on one table: the page never says this PC where the server says another computer', () => {
  assert.ok(table.rows.length >= 30);
  for (const row of table.rows) {
    assert.equal(W.isThisPcServer(row.input, OWN), row.page, `page rule for ${JSON.stringify(row.input)}`);
    if (row.page) assert.equal(row.go, true, `${JSON.stringify(row.input)}: the page would send a skip the server refuses`);
  }
});

test('HOTFIX-TRUST the rows the page cannot know (own address, alias, name:port) are the ones the server answers for', () => {
  const asked = table.rows.filter((r) => r.go && !r.page && r.input.trim() !== '' && r.input !== 'lpc:');
  assert.ok(asked.length >= 5, 'the table keeps rows where only the server knows');
  for (const row of asked) {
    assert.equal(P.worthAsking(row.input, OWN), true, `${row.input} is asked`);
    const names = P.namesWith(OWN, { [P.answerKey(row.input)]: 'yes' });
    assert.equal(W.isThisPcServer(row.input, names), true, `${row.input} is this PC once the server said so`);
    assert.equal(C.trustBoxShown(row.input, names), true, `${row.input}: the box is shown`);
  }
  for (const row of table.rows.filter((r) => !r.go && r.input.trim() !== '')) {
    // An answer of "no" or "failed" changes nothing: the page rule stands.
    for (const a of ['no', 'failed']) assert.equal(W.isThisPcServer(row.input, P.namesWith(OWN, { [P.answerKey(row.input)]: a })), false, `${row.input} ${a}`);
  }
});

test('HOTFIX-TRUST the real-server journey: own IP address, SQL login, Mandatory, certificate failure, tick Trust, it is used and says the truth', async () => {
  const server = '192.168.4.2,1655';
  const answers = { [P.answerKey(server)]: 'yes' };
  const names = P.namesWith(OWN, answers);
  // Before the answer: another computer. The box is not offered and the failure never asks for it.
  assert.equal(C.trustBoxShown(server, OWN), false);
  // After the answer: the box is there, the tick sticks, it is sent, and the failure that follows does not ask for it again.
  let f = draft({ server, encrypt: 'mandatory' });
  f = C.editConnection('sql', f, 'trust', true, names);
  assert.equal(f.trust, true, 'the tick sticks');
  failWith = new ApiError(OLD_GO, 'certificate');
  calls.test.length = 0;
  const tested = await C.testConnection('sql', f, 'full', undefined, names);
  const saved = (await C.saveConnection('sql', f, { ...pc, ownNames: [...names] }, 'full', false)).outcome;
  assert.equal(calls.test[0].trustServerCertificate, true, 'Test only sends the tick');
  assert.equal(tested.why, saved.why, 'Test only and Start recording say the same');
  assert.ok(!/\btick\b/i.test(tested.why) && !/untick/i.test(tested.why), tested.why);
  assert.match(tested.why, /still failed/i, 'it says the tick is on and it still failed');
  // Not ticked: the failure may ask for it, because it is there and it is not ticked.
  const off = C.editConnection('sql', f, 'trust', false, names);
  const asks = await C.testConnection('sql', off, 'full', undefined, names);
  assert.match(asks.why, /\btick\b/i);
  failWith = null;
  const ok = await C.testConnection('sql', f, 'full', undefined, names);
  assert.equal(ok.r, 'ok');
  assert.equal(calls.test.at(-1).trustServerCertificate, true);
});

test('HOTFIX-TRUST a server that answers "no", or does not answer, leaves the page rule: another computer, no tick, never this PC', async () => {
  const server = '10.0.0.7';
  for (const a of ['no', 'failed']) {
    const names = P.namesWith(OWN, { [P.answerKey(server)]: a });
    assert.equal(C.trustBoxShown(server, names), false);
    assert.equal(C.editConnection('sql', draft({ server }), 'trust', true, names).trust, false);
    assert.equal(P.thisPcStateOf(server, OWN, { [P.answerKey(server)]: a }), 'other');
  }
});

test('HOTFIX-TRUST the state: empty, this PC, still asking (no certificate words yet), another computer', () => {
  assert.equal(P.thisPcStateOf('', OWN, {}), 'empty');
  assert.equal(P.thisPcStateOf('web-a', OWN, {}), 'this-pc', 'a name the page knows needs no question');
  assert.equal(P.thisPcStateOf('192.168.4.2', OWN, {}), 'asking');
  assert.equal(P.thisPcStateOf('192.168.4.2', OWN, { '192.168.4.2': 'yes' }), 'this-pc');
  assert.equal(P.thisPcStateOf('192.168.4.2', OWN, { '192.168.4.2': 'no' }), 'other');
  assert.equal(P.thisPcStateOf('x'.repeat(401), OWN, {}), 'other', 'too long to ask: the page rule stands');
});

test('HOTFIX-TRUST the asker: waits for a pause, asks once per typed name, keeps answers, cancels on change, retries after a failure', async () => {
  const asked = [];
  const got = [];
  let answer = async (s) => s === '192.168.4.2';
  const asker = new P.ThisPcAsker(async (s) => { asked.push(s); return answer(s); }, (k, a) => got.push([k, a]), 20);
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  asker.type('1', OWN); asker.type('19', OWN); asker.type('192.168.4.2', OWN);
  await wait(5);
  assert.deepEqual(asked, [], 'nothing is asked while typing');
  await wait(60);
  assert.deepEqual(asked, ['192.168.4.2'], 'only the last typed name is asked');
  assert.deepEqual(got, [['192.168.4.2', 'yes']]);
  asker.type('192.168.4.2', OWN);
  await wait(40);
  assert.equal(asked.length, 1, 'an answered name is kept');
  asker.type('web-a', OWN);
  asker.type('', OWN);
  await wait(40);
  assert.equal(asked.length, 1, 'a name the page knows, and nothing typed, are not asked');
  asker.type('10.0.0.7', OWN);
  asker.cancel();
  await wait(40);
  assert.equal(asked.length, 1, 'cancel drops the waiting ask');
  // settle() asks now and waits (a check never runs on a guess); a failed ask is recorded and tried again next time.
  answer = async () => { throw new Error('down'); };
  await asker.settle('10.0.0.7', OWN);
  assert.deepEqual(got.at(-1), ['10.0.0.7', 'failed']);
  answer = async () => false;
  await asker.settle('10.0.0.7', OWN);
  assert.deepEqual(got.at(-1), ['10.0.0.7', 'no']);
  const before = asked.length;
  await asker.settle('10.0.0.7', OWN);
  assert.equal(asked.length, before, 'a real answer is not asked again');
});

test('HOTFIX-TRUST a saved connection that holds the tick for this PC by IP address stays picked once the server says it is this PC', () => {
  const row = { id: 's1', name: 'Local by IP', values: { server: '192.168.4.2', auth: 'sql', user: 'u', trust: true, savedPassword: true, encrypt: 'mandatory' } };
  const without = C.chooseConnection('sql', draft(), row, OWN);
  assert.equal(without.pick, '', 'unanswered, the page cannot keep a tick for what it takes for another computer');
  const names = P.namesWith(OWN, { '192.168.4.2': 'yes' });
  const kept = C.chooseConnection('sql', draft(), row, names);
  assert.equal(kept.pick, 's1');
  assert.equal(kept.trust, true);
});

test('HOTFIX-TRUST the form is wired to the one decision: names with the answers feed every part, and the box or the note is always shown', () => {
  const dlg = read('src', 'components', 'BlackboxStatusDialog.svelte');
  assert.match(dlg, /namesWith\(pc\.ownNames/);
  assert.match(dlg, /editConnection\(db, draft, key, value, names\)/);
  assert.match(dlg, /pc: pcWithNames/);
  assert.match(dlg, /settleThisPc/);
  assert.doesNotMatch(dlg, /asking=\{/, 'the form is told nothing about a pending answer: it never blanks while asking');
  const run = read('src', 'lib', 'blackboxStatusRun.svelte.ts');
  // The check itself never waits for the answer; only the words of a certificate failure do (and that wait is capped).
  assert.doesNotMatch(run, /await host\.settleThisPc/);
  assert.match(run, /o\.code === 'certificate' \|\| o\.code === 'trust-not-this-pc'\)\) \{\n\s+const asked = host\.settleThisPc\?\.\(draft\.server\);\n\s+if \(asked\) \{ await asked; o = outcomeOfSqlFailure/);
  const sql = read('src', 'components', 'BlackboxStatusSqlSetup.svelte');
  assert.match(sql, /trustShown = \$derived\(trustBoxShown\(draft\.server, ownNames\)\);/);
  assert.doesNotMatch(sql, /asking/, 'no pending state in the form: box or note, never neither');
  assert.match(sql, /\{#if trustShown\}\s*<Field id="f-trust"[^\n]*\n\s*\{:else\}\s*<p class="hint" id="f-trust-note"[^>]*>\{T\.trustRemote\}<\/p>\s*\{\/if\}/);
  const api = read('src', 'lib', 'blackbox.ts');
  assert.match(api, /sqlThisPc: \(server: string\) => call<\{ thisPc: boolean \}>\('POST', '\/this-pc\/sql\/this-pc'/);
});

test('HOTFIX-TRUST a form that opens on a server asks at once (not after a typing pause), and a check only waits when the server has not answered', async () => {
  const asked = [];
  const asker = new P.ThisPcAsker(async (s) => { asked.push(s); return false; }, () => {}, 5000);
  assert.equal(asker.needs('sql01', OWN), true);
  assert.equal(asker.needs('web-a', OWN), false, 'a name the page knows needs no answer');
  assert.equal(asker.needs('', OWN), false);
  asker.type('sql01', OWN, false);
  assert.deepEqual(asked, ['sql01'], 'asked at once');
  assert.equal(asker.needs('sql01', OWN), true, 'not answered yet');
  await asker.settle('sql01', OWN);
  assert.equal(asker.needs('sql01', OWN), false, 'answered: a check does not wait');
  asker.type('sql02', OWN, true);
  assert.deepEqual(asked, ['sql01'], 'typing waits for a pause (5 s here)');
  asker.cancel();
});

test('HOTFIX-TRUST a name the server is slow to look up does not hold anything: the wait is capped, the page rule stands, and a late answer is still used', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] }); // the test moves the clock itself: a busy machine cannot make a wait look longer
  const settledNow = async (p) => { let done = false; void p.then(() => { done = true; }); for (let i = 0; i < 20; i++) await null; return done; };
  const got = [];
  let release;
  const slow = new Promise((resolve) => { release = resolve; });
  const asker = new P.ThisPcAsker(() => slow, (k, a) => got.push([k, a]), 5000, 30);
  const first = asker.settle('192.168.4.2', OWN);
  t.mock.timers.tick(29);
  assert.equal(await settledNow(first), false, 'it waits for the answer until the cap, 30 ms here');
  t.mock.timers.tick(1);
  assert.equal(await settledNow(first), true, 'the wait ends at the cap');
  assert.deepEqual(got, [['192.168.4.2', 'failed']], 'it gives up on the page rule: never "this PC"');
  assert.equal(P.thisPcStateOf('192.168.4.2', OWN, { '192.168.4.2': 'failed' }), 'other');
  assert.equal(asker.needs('192.168.4.2', OWN), false, 'the next check does not wait again');
  assert.equal(await settledNow(asker.settle('192.168.4.2', OWN)), true, 'no second wait: it ends without any time passing');
  release(true);
  await settledNow(slow);
  assert.deepEqual(got.at(-1), ['192.168.4.2', 'yes'], 'the late answer is used');
  assert.equal(P.thisPcStateOf('192.168.4.2', OWN, { '192.168.4.2': 'yes' }), 'this-pc');
});

test('HOTFIX-TRUST while the answer is pending the form shows what the page rule says now: the box or the note, never neither; a yes swaps the note for the box', () => {
  const typed = ['', 'web-a', 'WEB-A', 'localhost', '127.0.0.1', '192.168.4.2', '192.168.4.2,1655', 'sql-alias', 'sql01', 'sql01\\inst', 'tcp:web-a,1433', 'x'.repeat(401)];
  const answers = [undefined, 'yes', 'no', 'failed'];
  let sawNoteWhilePending = 0;
  for (const server of typed) {
    for (const a of answers) {
      const given = a === undefined ? {} : { [P.answerKey(server)]: a };
      const names = P.namesWith(OWN, given);
      // The form shows the box when this is true and the note when it is false: exactly one of the two, whatever the state.
      const box = C.trustBoxShown(server, names);
      assert.equal(typeof box, 'boolean', server + ' ' + a);
      const state = P.thisPcStateOf(server, OWN, given);
      if (state === 'asking') {
        // Pending: the page rule as it stands. Another computer by that rule, so the note, and never the box.
        assert.equal(box, false, 'pending shows the note: ' + server);
        sawNoteWhilePending++;
      }
      if (a === 'yes' && server.trim() !== '' && C.trustBoxShown(server, OWN) === false && state === 'this-pc') assert.equal(box, true, 'a yes swaps the note for the box: ' + server);
      // A failed answer and a no answer never make the PC "this PC" by themselves.
      if (a === 'failed' || a === 'no') assert.equal(box, C.trustBoxShown(server, OWN), 'only a yes changes the page rule: ' + server + ' ' + a);
      assert.equal(state === 'this-pc', server.trim() !== '' && box, 'the state and the box agree: ' + server + ' ' + a);
    }
  }
  assert.ok(sawNoteWhilePending >= 4, 'the pending states were exercised');
  // Typing again while pending keeps the draft: the edit function takes the merged names and a tick is only kept while the box exists.
  const names = P.namesWith(OWN, { '192.168.4.2,1655': 'yes' });
  const d = { ...draft({ server: '192.168.4.2,1655' }), trust: false };
  assert.equal(C.editConnection('sql', d, 'trust', true, names).trust, true, 'after the yes the box is live and the tick is kept');
  assert.equal(C.editConnection('sql', d, 'trust', true, OWN).trust, false, 'before the yes there is no box and no tick');
});
