const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// HOTFIX-TRUST (BL-1208): "Not saved. The server's certificate is not trusted. Tick "Trust server certificate" ..." was shown for a server on
// another computer with the box already ticked. The tick is for this PC only (BBC-06), so for another computer it was dropped before it was
// sent, and the failure then asked for what the person had done. These tests hold the rule for every kind: a failure never asks for a setting
// that is already as advised, and Test only and Start recording say the same thing for the same settings. Stand-in names only.

const calls = { test: [], setup: [] };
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
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { BlackboxError } = loadTypeScript('src/lib/blackbox.ts');
const read = (...p) => fs.readFileSync(path.resolve(__dirname, '..', ...p), 'utf8');

const OWN = ['web-a', 'web-a.corp.example.test'];
const pc = { available: true, scanned: true, installed: true, running: true, settings: { name: 'web-a', targets: [] }, ownNames: OWN };
/** The old Go sentence, as the app sent it for every certificate failure whatever the settings were. */
const OLD_GO = 'The server\u2019s certificate is not trusted. Tick "Trust server certificate" for a server you know, or install its certificate.';
const draft = (over = {}) => ({ ...C.connectionDraft(pc, 'sql', false), auth: 'sql', user: 'reader', password: 'stand-in', ...over });

const CASES = [
  // [label, server, trust, encrypt, expected place]
  ['another computer, box ticked', 'bg-srv-ext-30', true, 'mandatory', 'remote'],
  ['another computer, box not ticked', 'bg-srv-ext-30', false, 'mandatory', 'remote'],
  ['another computer with a port, ticked', 'bg-srv-ext-30,1433', true, 'optional', 'remote'],
  ['this PC, box not ticked', 'web-a', false, 'mandatory', 'pc-off'],
  ['this PC by ".", box not ticked', '.', false, 'optional', 'pc-off'],
  ['this PC, box ticked', 'web-a', true, 'mandatory', 'pc-on'],
  ['this PC, box ticked, Encrypt strict', 'web-a\\SQLEXPRESS', true, 'strict', 'pc-strict']
];

async function bothButtons(f) {
  failWith = new ApiError(OLD_GO, 'certificate');
  calls.test.length = 0;
  const tested = await C.testConnection('sql', f, 'full', undefined, OWN);
  const saved = await C.saveConnection('sql', f, pc, 'full', false);
  return { tested, saved: saved.outcome, sent: calls.test.slice() };
}

for (const [label, server, trust, encrypt, place] of CASES) {
  test(`HOTFIX-TRUST ${label}: the certificate failure says what is true, and Test only and Start recording say the same`, async () => {
    const f = draft({ server, trust, encrypt });
    const { tested, saved, sent } = await bothButtons(f);
    const pcNow = place !== 'remote';
    assert.equal(tested.r, 'rejected');
    assert.equal(tested.why, saved.why, 'Test only and Start recording must give the same words');
    assert.equal(sent.length, 2);
    // What is sent equals what is shown: the tick goes only for this PC and only when it is ticked.
    assert.equal(sent[0].trustServerCertificate, pcNow && trust);
    assert.equal(sent[1].trustServerCertificate, pcNow && trust);
    const why = tested.why;
    assert.notEqual(why, OLD_GO, 'Go\u2019s fixed sentence is never shown as it is');
    if (place === 'remote') {
      assert.ok(!/\btick\b/i.test(why), 'another computer: the person is never told to tick');
      assert.match(why, /install/i);
      assert.match(why, /this PC/);
      assert.match(why, /only for SQL Server on this PC/);
    } else if (place === 'pc-off') {
      assert.match(why, /Tick "Trust server certificate"/);
    } else {
      assert.ok(!/\btick\b/i.test(why), 'the box is already ticked: never asked to tick');
      if (place === 'pc-strict') assert.match(why, /Strict/); else assert.ok(/still/i.test(why), 'says the failure went on');
    }
  });
}

test('HOTFIX-TRUST the trust box is offered only for this PC (or while no server is typed); another computer gets a note and never a ticked state', () => {
  assert.equal(C.trustBoxShown('', OWN), true);
  for (const s of ['.', 'localhost', 'web-a', 'web-a,1433', 'WEB-A\\X']) assert.equal(C.trustBoxShown(s, OWN), true, s);
  for (const s of ['bg-srv-ext-30', 'sql01,1433', '10.0.0.7']) assert.equal(C.trustBoxShown(s, OWN), false, s);
  assert.match(FORM.trustRemote, /only for SQL Server on this PC/);
  assert.match(FORM.trustRemote, /install/i);
  assert.ok(!/\u2014/.test(FORM.trustRemote), 'no em dash');
  const sql = read('src', 'components', 'BlackboxStatusSqlSetup.svelte');
  assert.match(sql, /trustShown/);
  assert.match(sql, /T\.trustRemote/);
});

test('HOTFIX-TRUST ticking the box for another computer does nothing, and a server that changes puts the tick off', () => {
  const d = draft({ server: 'bg-srv-ext-30' });
  assert.equal(C.editConnection('sql', d, 'trust', true, OWN).trust, false, 'the box is not there, so a tick cannot stick');
  const here = C.editConnection('sql', draft({ server: 'web-a' }), 'trust', true, OWN);
  assert.equal(here.trust, true);
  assert.equal(C.editConnection('sql', here, 'server', 'sql01', OWN).trust, false);
  // A draft built without going through the edit still sends and shows the same: a stored tick for another computer is off.
  assert.equal(C.settleTrust(draft({ server: 'bg-srv-ext-30', trust: true }), OWN).trust, false);
  assert.equal(C.settleTrust(draft({ server: 'web-a', trust: true }), OWN).trust, true);
  assert.equal(C.settleTrust(draft({ server: '', trust: true }), OWN).trust, true, 'no server yet: nothing to decide');
});

test('HOTFIX-TRUST a picked saved connection: what the form shows is what is used (Go uses the saved record, so a changed Encrypt or tick drops the pick)', () => {
  const picked = draft({ server: 'web-a', pick: 's1', savedPassword: true, password: '' });
  for (const key of ['encrypt', 'trust']) {
    const next = C.editConnection('sql', picked, key, key === 'encrypt' ? 'strict' : true, OWN);
    assert.equal(next.pick, '', key + ' on a picked connection is a new connection');
    assert.equal(next.savedPassword, false);
  }
  // A saved record for another computer that still holds the tick (the Sources screen can make one): it cannot be used as it is, so it is not kept as a pick.
  const row = { id: 's2', name: 'Billing', values: { server: 'bg-srv-ext-30', auth: 'sql', user: 'u', trust: true, savedPassword: true, encrypt: 'mandatory' } };
  const chosen = C.chooseConnection('sql', draft(), row, OWN);
  assert.equal(chosen.trust, false);
  assert.equal(chosen.pick, '', 'Go would use the saved tick and refuse it, so the saved link is not kept');
  assert.equal(chosen.fresh, true);
});

test('HOTFIX-TRUST Go says the tick is refused for this server (trust-not-this-pc): the person gets the other-computer words, never "untick" or "tick"', () => {
  const o = W.outcomeOfSqlFailure('trust-not-this-pc', 'Skipping the certificate check is only allowed for SQL Server on this PC.', { thisPc: true, trust: true, encrypt: 'mandatory' });
  assert.equal(o.r, 'rejected');
  assert.match(o.why, /install/i);
  assert.ok(!/\btick\b/i.test(o.why));
});

// ---- the table: no failure advice is ever already satisfied, for every kind and state -------------------------------------------------

/** Each piece of advice the app can give after a failed connection, how to spot it, and whether the form already did it. */
const ADVICE = [
  { say: /\btick\b.*Trust server certificate|Trust server certificate.*\btick\b/i, done: (s) => s.trust || s.place === 'remote' },
  { say: /Choose On, with my company/i, done: (s) => s.tls === 'custom' && s.caPath !== '' },
  { say: /give the CA file/i, done: (s) => s.tls === 'custom' && s.caPath !== '' },
  { say: /Encryption is Off/i, done: (s) => s.tls !== 'off' },
  { say: /choose Off if this server does not use TLS/i, done: (s) => s.tls === 'off' },
  { say: /Type a password|Type one if it is needed/i, done: (s) => s.password },
  { say: /Choose Encryption|Choose the encryption/i, done: (s) => s.tls !== 'off' },
  { say: /Set Encryption to On/i, done: (s) => s.tls !== 'off' },
  { say: /Set Encryption to Off/i, done: (s) => s.tls === 'off' }
];
const advises = (text, s) => ADVICE.filter((a) => a.say.test(text) && a.done(s)).map((a) => String(a.say));

const MONGO_REASONS = ['mongo-tls-needed', 'mongo-tls-untrusted', 'mongo-tls-invalid', 'mongo-tls-refused', 'mongo-ca-file', 'mongo-ca-key'];
const REDIS_REASONS = ['redis-tls-untrusted', 'redis-tls-needed', 'redis-tls-refused'];
const TLS_STATES = [
  { tls: 'off', caPath: '' }, { tls: 'system', caPath: '' }, { tls: 'custom', caPath: 'C:\\certs\\ca.pem' }, { tls: 'insecure', caPath: '' }
];

test('HOTFIX-TRUST table: SQL, Redis and MongoDB, every state: a failure never asks for something already done', () => {
  let rows = 0;
  const bad = [];
  // SQL
  for (const place of ['remote', 'this']) for (const trust of [false, true]) for (const encrypt of ['mandatory', 'optional', 'strict']) {
    for (const code of ['certificate', 'trust-not-this-pc']) {
      const o = W.outcomeOfSqlFailure(code, OLD_GO, { thisPc: place === 'this', trust: trust && place === 'this', encrypt });
      rows++;
      const found = advises(o.why, { trust: trust && place === 'this', place: place === 'this' ? 'pc' : 'remote', tls: 'off', caPath: '', password: true });
      if (found.length) bad.push(['sql', place, trust, encrypt, code, found]);
    }
  }
  // MongoDB and Redis: the server's own sentence is what arrives (a BlackboxError); the fallback table is used when it sends none.
  const untrusted = "This machine does not trust the certificate's issuer. If your company uses its own certificate authority, give the CA file. Nothing was saved.";
  const sentences = {
    'mongo-tls-untrusted': untrusted, 'redis-tls-untrusted': untrusted,
    'mongo-tls-needed': 'Mongo closed the connection before it answered. This Mongo may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.',
    'redis-tls-needed': 'Redis closed the connection before it answered. This Redis may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.',
    'mongo-tls-refused': 'Mongo did not accept an encrypted connection. Set Encryption to Off if this Mongo does not use TLS. Nothing was saved.',
    'redis-tls-refused': 'Redis did not accept an encrypted connection. Set Encryption to Off if this Redis does not use TLS. Nothing was saved.'
  };
  for (const kind of ['mongo', 'redis']) for (const reason of kind === 'mongo' ? MONGO_REASONS : REDIS_REASONS) for (const s of TLS_STATES) for (const withSentence of [true, false]) {
    const e = new BlackboxError({ status: 400, error: 'e', reason, ...(withSentence && sentences[reason] ? { what: sentences[reason] } : {}) });
    const text = C.connectionFailure(e, { kind, tls: s.tls, caPath: s.caPath });
    rows++;
    const found = advises(text, { ...s, trust: false, place: 'pc', password: true });
    if (found.length) bad.push([kind, reason, s.tls, withSentence, found, text]);
  }
  assert.ok(rows > 80, 'the table covers many rows: ' + rows);
  assert.deepEqual(bad, [], 'advice that is already satisfied: ' + JSON.stringify(bad, null, 1));
});

test('HOTFIX-TRUST the guided Windows sign-in, Redis and Mongo tests give the same failure to Test only and to Start recording (one shared mapping)', () => {
  const src = read('src', 'lib', 'blackboxStatusConnection.ts');
  assert.match(src, /outcomeOfSqlFailure\([\s\S]*?certStateOf/, 'Test only maps the failure with the draft');
  const run = read('src', 'lib', 'blackboxWholeRun.ts');
  assert.match(run, /outcomeOfSqlFailure\([\s\S]*?f\.cert/, 'Start recording maps the failure with the same state');
});
