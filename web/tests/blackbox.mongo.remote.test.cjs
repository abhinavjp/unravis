const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1040: the Encryption choice and the "another server" warning on the MongoDB form of the status screen.
const M = loadTypeScript('src/lib/blackboxMongo.ts');
const R = loadTypeScript('src/lib/blackboxWholeRun.ts');
const A = loadTypeScript('src/lib/blackboxWholeAsk.ts');
const C = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { FORM, MONGO_STAGE_FALLBACK } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { BlackboxError } = loadTypeScript('src/lib/blackbox.ts');

const root = path.join(__dirname, '..', '..');
const read = (...p) => fs.readFileSync(path.join(root, ...p), 'utf8');
const refusal = (reason, extra = {}) => new BlackboxError({ status: 400, error: 'e', reason, ...extra });
const ask = (extra = {}) => ({ reason: 'mongo-remote-warning', what: 'main', warning: 'second', token: 't1', ...extra });

test('BL-1040: the Encryption choice is always sent, Off as "off"; the CA path only with the CA choice', () => {
  assert.deepEqual(M.mongoCredentialBody('h:1', 'u', 'p', '', false, { tlsMode: 'off', caCertificatePath: 'C:\\x.pem' }), { address: 'h:1', user: 'u', password: 'p', tlsMode: 'off' });
  assert.deepEqual(M.mongoCredentialBody('h:1', 'u', 'p', 'admin', false, { tlsMode: 'custom', caCertificatePath: ' C:\\certs\\ca.pem ' }),
    { address: 'h:1', user: 'u', password: 'p', authDb: 'admin', tlsMode: 'custom', caCertificatePath: 'C:\\certs\\ca.pem' });
  assert.equal(M.mongoCredentialBody('h:1', 'u', 'p', '', false, { tlsMode: 'system' }).tlsMode, 'system');
  assert.equal(M.mongoCredentialBody('h:1', 'u', 'p').tlsMode, undefined, 'the older popup sends no choice and keeps working');
});

test('BL-1040: answering a warning sends the same request again with acceptRemote and the token', () => {
  const first = M.mongoCredentialBody('uk-01:27017', 'u', 'p', '', false, { tlsMode: 'insecure' });
  const again = M.mongoCredentialBody('uk-01:27017', 'u', 'p', '', false, { tlsMode: 'insecure', acceptToken: 'tok' });
  assert.deepEqual({ ...again, acceptRemote: undefined, acceptToken: undefined }, { ...first, acceptRemote: undefined, acceptToken: undefined });
  assert.equal(again.acceptRemote, true);
  assert.equal(again.acceptToken, 'tok');
  assert.equal(first.acceptRemote, undefined);
});

test('BL-1040: a saved connection travels by its id; only a stored Off is confirmed with tlsMode off', () => {
  assert.deepEqual(M.mongoSavedBody('m2', 'off'), { savedId: 'm2', tlsMode: 'off' });
  assert.deepEqual(M.mongoSavedBody('m2', 'system'), { savedId: 'm2' });
  assert.deepEqual(M.mongoSavedBody('m2', 'uri', 'tok'), { savedId: 'm2', acceptRemote: true, acceptToken: 'tok' });
});

test('BL-1040: the form starts with Encryption Off, and an address, Encryption or CA change is a new question', () => {
  const d = C.connectionDraft({ settings: {} }, 'mongo');
  assert.equal(d.tls, 'off');
  assert.equal(C.radioOf(d.tls), 'off');
  assert.equal(C.radioOf('uri'), 'off');
  assert.equal(C.radioOf(''), 'off');
  const key = C.warnKey(d);
  assert.notEqual(C.warnKey({ ...d, address: 'uk-01-mongo.example.test:27017' }), key);
  assert.notEqual(C.warnKey({ ...d, tls: 'system' }), key);
  assert.notEqual(C.warnKey({ ...d, tls: 'custom', caPath: 'C:\\a.pem' }), C.warnKey({ ...d, tls: 'custom', caPath: 'C:\\b.pem' }));
  assert.equal(C.warnKey({ ...d, tls: 'off', caPath: 'C:\\a.pem' }), key, 'a CA path that is not in use does not matter');
  assert.equal(C.warnKey({ ...d, user: 'someone', password: 'x' }), key, 'the login is not part of the question');
});

test('BL-1040: choosing the CA file without a path is refused before anything is sent', () => {
  const d = { ...C.connectionDraft({ settings: {} }, 'mongo'), tls: 'custom', caPath: ' ' };
  const p = C.validateConnection('mongo', d, 'full', false);
  assert.equal(p.field, 'm-ca');
  assert.equal(p.message, FORM.caPathNeeded);
  assert.equal(C.validateConnection('mongo', { ...d, caPath: 'C:\\certs\\ca.pem' }, 'full', false), null);
});

test('BL-1040: editing the Encryption choice or the CA path drops a picked saved connection and the kept login', () => {
  const d = { ...C.connectionDraft({ settings: {} }, 'mongo'), pick: 'm2', savedPassword: true };
  assert.equal(C.editConnection('mongo', d, 'tls', 'system').pick, '');
  assert.equal(C.editConnection('mongo', d, 'caPath', 'C:\\a.pem').pick, '');
  const kept = { ...C.connectionDraft({ settings: {} }, 'mongo'), savedPassword: true };
  assert.equal(C.editConnection('mongo', kept, 'tls', 'system').savedPassword, false);
});

test('BL-1040: a refusal with a token becomes a question; a refusal of anything else stays a refusal', () => {
  const q = C.askOfError(refusal('mongo-remote-warning', { what: 'Another server.', warning: 'Not encrypted.', acceptToken: 'abc' }));
  assert.deepEqual(q, { reason: 'mongo-remote-warning', what: 'Another server.', warning: 'Not encrypted.', token: 'abc' });
  assert.equal(C.askOfError(refusal('mongo-auth-refused')), undefined);
  assert.equal(C.askOfError(new Error('x')), undefined);
});

function fakes(over = {}) {
  const sent = [];
  const deps = {
    mongoCredential: async (b) => { sent.push(b); return { ok: true }; }, mongoClearCredential: async () => ({ ok: true }), mongoCheck: async () => ({ mongoState: 'ok' }),
    say: (e) => e.message, askOf: (e) => C.askOfError(e), ...over
  };
  return { deps, sent };
}
const form = (over = {}) => ({ address: 'uk-01-mongo.example.test:27017', user: 'reader', password: 'pw', authDb: '', enc: { tlsMode: 'off' }, ...over });

test('BL-1040: Save on another server gets the warning back, then the same request with the token passes', async () => {
  const { deps, sent } = fakes({ mongoCredential: async (b) => { sent.push(b); if (!b.acceptToken) throw refusal('mongo-remote-warning', { what: 'W', warning: 'P', acceptToken: 'tok' }); return { ok: true }; } });
  const first = await R.runMongo(form(), deps);
  assert.equal(first.outcome.r, 'ask');
  assert.equal(first.outcome.ask.token, 'tok');
  assert.equal(first.outcome.why, 'W');
  const second = await R.runMongo(form({ enc: { tlsMode: 'off', acceptToken: 'tok' } }), deps);
  assert.equal(second.outcome.r, 'ok');
  assert.equal(sent.length, 2);
  assert.equal(sent[0].tlsMode, 'off');
  assert.equal(sent[0].acceptRemote, undefined);
  assert.equal(sent[1].acceptRemote, true);
  assert.equal(sent[1].acceptToken, 'tok');
  assert.equal(sent[1].password, 'pw', 'the password is still there for the second send');
});

test('BL-1040: a refused login is still a refusal with the server\'s own sentence, not a question', async () => {
  const { deps } = fakes({ say: C.connectionFailure, mongoCredential: async () => { throw refusal('mongo-tls-needed', { what: 'Server words.' }); } });
  const r = await R.runMongo(form(), deps);
  assert.equal(r.outcome.r, 'rejected');
  assert.equal(r.outcome.why, 'Server words.');
});

test('BL-1040: the audit-failure line comes from the save answer, only when the server sends it', async () => {
  const a = await R.runMongo(form(), fakes({ mongoCredential: async () => ({ ok: true, auditWarning: 'Audit words from the server.' }) }).deps);
  assert.equal(a.outcome.r, 'ok');
  assert.equal(a.audit, 'Audit words from the server.');
  const b = await R.runMongo(form(), fakes().deps);
  assert.equal(b.audit, undefined);
});

test('BL-1040: the box has three variants: Off, a checked On, and On without checking', () => {
  const w = (over) => ({ mode: 'save', plain: false, insecure: false, ask: ask(), ...over });
  const labels = (v) => v.buttons.map((b) => b.label);
  assert.deepEqual(labels(A.warningView(w({ plain: true }))), ['Save without encryption', 'Choose Encryption', 'Cancel']);
  assert.deepEqual(labels(A.warningView(w({ plain: true, mode: 'test' }))), ['Test without encryption', 'Choose Encryption', 'Cancel']);
  assert.deepEqual(labels(A.warningView(w())), ['Save anyway', 'Cancel']);
  assert.deepEqual(labels(A.warningView(w({ insecure: true }))), ['Save anyway', 'Cancel']);
  assert.deepEqual(labels(A.warningView(w({ mode: 'test' }))), ['Test only', 'Cancel']);
  assert.equal(A.warningView(w()).buttons[0].primary, true);
  assert.equal(A.warningView(w({ plain: true })).buttons[0].primary, false);
});

test('BL-1040: the server\'s sentences win; the prototype\'s are only the fallback', () => {
  const v = A.warningView({ mode: 'save', plain: true, insecure: false, ask: ask({ what: 'Server main.', warning: 'Server second.' }) });
  assert.deepEqual(v.lines, ['Server main.', 'Server second.']);
  const f = (plain, insecure) => A.warningView({ mode: 'save', plain, insecure, ask: ask({ what: '', warning: '' }) }).lines;
  assert.deepEqual(f(true, false), [FORM.otherServerMain, FORM.otherServerPlain]);
  assert.deepEqual(f(false, true), [FORM.otherServerMain, FORM.otherServerInsecure]);
  assert.deepEqual(f(false, false), [FORM.otherServerMain, FORM.otherServerChecked]);
});

test('BL-1040: a warning without a token, or one that only asks for a choice, cannot be answered "go on"', () => {
  const none = A.warningView({ mode: 'save', plain: true, insecure: false, ask: ask({ token: '' }) });
  assert.deepEqual(none.buttons.map((b) => b.key), ['warn-choose', 'warn-cancel']);
  const needed = A.warningView({ mode: 'save', plain: true, insecure: false, ask: ask({ reason: 'mongo-remote-encryption-needed', what: 'Pick one.', warning: '' }) });
  assert.deepEqual(needed.lines, ['Pick one.']);
  assert.deepEqual(needed.buttons.map((b) => b.key), ['warn-choose', 'warn-cancel']);
});

test('BL-1040: a passed test and a saved connection say the address and the Encryption choice', () => {
  const d = { ...C.connectionDraft({ settings: {} }, 'mongo'), address: 'mongodb://uk-01-mongo.example.test:27017/' };
  assert.equal(C.connectionTestWords('mongo', d), 'Connected to uk-01-mongo.example.test:27017 with Encryption off. Nothing was saved.');
  assert.equal(C.connectionTestWords('mongo', { ...d, tls: 'custom' }), 'Connected to uk-01-mongo.example.test:27017 with Encryption on, with my company\u2019s certificate file (CA file). Nothing was saved.');
  assert.equal(FORM.savedMongo('localhost:27017', FORM.encWords.insecure), 'MongoDB saved. This PC now reads localhost:27017 with Encryption on, certificate not checked.');
});

test('BL-1040: the failed-stage fallbacks cover the server reasons of the Encryption stages', () => {
  const words = read('internal', 'blackbox', 'mongopassword_words.go');
  for (const reason of Object.keys(MONGO_STAGE_FALLBACK)) assert.ok(words.includes('"' + reason + '"'), reason + ' is a reason the server sends');
  const { refusalText } = loadTypeScript('src/lib/blackbox.ts');
  const withWhat = refusal('mongo-tls-needed', { what: 'Server sentence.' });
  assert.equal(refusalText(withWhat, MONGO_STAGE_FALLBACK), 'Server sentence.');
  assert.equal(refusalText(refusal('mongo-tls-needed', { error: 'x' }), MONGO_STAGE_FALLBACK), MONGO_STAGE_FALLBACK['mongo-tls-needed']);
});

test('BL-1040: every new word is the prototype\'s, copied exactly', () => {
  const proto = read('web', 'prototype', 'blackbox-status-charts-PROTOTYPE.html').replace(/\\u2019/g, '\u2019').replace(/\\'/g, "'");
  const words = [
    FORM.encryptionOff, FORM.encryptionOffHint, FORM.encryptionSystem, FORM.encryptionCustom, FORM.encryptionInsecure, FORM.encryptionHint,
    FORM.caPath, FORM.caPathHint, FORM.insecureNote, FORM.otherServerMain, FORM.otherServerPlain, FORM.otherServerInsecure, FORM.otherServerChecked,
    FORM.warnSavePlain, FORM.warnTestPlain, FORM.warnChoose, FORM.warnSave, FORM.warnCancel, FORM.auditFailed, ...Object.values(FORM.encWords),
    ...Object.values(MONGO_STAGE_FALLBACK)
  ];
  for (const w of words) assert.ok(proto.includes(w), 'not in the prototype: ' + w);
  assert.ok(proto.includes('C:\\\\certs\\\\ca.pem'));
  assert.equal(FORM.caPathPlaceholder, 'C:\\certs\\ca.pem');
});

test('SWP-1213-5: the CA file hint says the file is on a local disk of this PC (owner, round 5)', () => {
  // Owner decision ws3-decisions R5 rev1, SWP-1213-5.hint (cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET), 25 Dec 2026.
  const hint = 'Use the CA file (ca.pem) from a local disk of this PC, never the server\'s key file.';
  assert.equal(FORM.caPathHint, hint);
  const proto = read('web', 'prototype', 'blackbox-status-charts-PROTOTYPE.html');
  assert.ok(proto.includes("hint: '" + hint.replace(/'/g, "\\'") + "'"), 'the prototype CA file box has the same hint');
  // The refusal for a key file keeps its own words.
  assert.equal(MONGO_STAGE_FALLBACK['mongo-ca-key'], 'This file contains a private key. Use the CA file (ca.pem), never the server\'s key file.');
});

test('BL-1040: the form wiring: radios click through onEdit, the box sits under Encryption, the result is inside the scrolled form', () => {
  const enc = read('web', 'src', 'components', 'BlackboxStatusEncryption.svelte');
  assert.match(enc, /type="radio" name="\{p\}-tls"/);
  assert.match(enc, /const p = \$derived\(kind === 'redis' \? 'r' : 'm'\)/, 'the same component serves both forms: m-tls for MongoDB, r-tls for Redis');
  assert.match(enc, /onclick=\{\(\) => onEdit\('tls', key\)\}/, 'a click on the shown choice still counts');
  assert.match(enc, /id="\{p\}-ca"/);
  const change = read('web', 'src', 'components', 'BlackboxStatusDbChange.svelte');
  assert.ok(change.indexOf('<Encryption') < change.indexOf('{@render results?.()}'));
  assert.doesNotMatch(change, /id="m-tls"/);
  const dialog = read('web', 'src', 'components', 'BlackboxStatusDialog.svelte');
  // Prototype ~line 2022 (rf): the warning stays in the form, under Encryption; the Test only / Start recording result sits in the foot under the buttons.
  assert.match(dialog, /results=\{formWarn\}/);
  assert.match(dialog, /\{#if !resultInForm\}\{@render footResult\(\)\}\{:else if screen\?\.view === 'sql-setup' \|\| inFoot\}\{@render footResult\(\)\}\{\/if\}/);
  assert.match(dialog, /const inFoot = \$derived\(screen\?\.view === 'db-change' && !recorded\)/);
  assert.match(dialog, /id="warn"/);
});

test('BL-1040: the Encryption part of the request is built in one place for Save and for Test only', () => {
  const src = read('web', 'src', 'lib', 'blackboxStatusConnection.ts');
  assert.equal((src.match(/encryptionOf\(f, /g) || []).length, 2);
  assert.match(src, /blackboxApi\.mongoTest\(/);
  const run = read('web', 'src', 'lib', 'blackboxStatusRun.svelte.ts');
  assert.match(run, /saveConnection\(kind, draft, host\.pc\(\), partial, startUntested, mine_watch, token\)/);
  assert.match(run, /testConnection\(kind, draft, partial, token, host\.pc\(\)\.ownNames\)/);
});
