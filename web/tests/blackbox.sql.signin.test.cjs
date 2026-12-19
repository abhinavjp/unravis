const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// W3 (FID-9): the SQL sign-in words. The method ("Windows login." / "Saved SQL login."), the login name in the "No access" sentence, the form
// that opens with the saved login, and the older recorder that cannot say. The server's fields are stood in by plain objects: nothing here
// is fetched. A password never appears in any answer, so every answer is marshalled and searched for one.

const { areaCards } = loadTypeScript('src/lib/blackboxAreas.ts');
const { sqlSignInView, sqlNoAccessLine, sqlMethodLead, sqlCheckPassedLine } = loadTypeScript('src/lib/blackboxSql.ts');
const { detailButtons, statusFacts } = loadTypeScript('src/lib/blackboxDetail.ts');
const { connectionDraft, editConnection, validateConnection } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { DETAIL } = loadTypeScript('src/lib/copy/blackboxDetailCopy.ts');
const { BBA_TEXT } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');

const SECRET = 'hunter2-SECRET-pw';
const when = (iso) => 'at ' + iso;
const item = (over = {}) => ({ id: 'a', name: 'web-a', kind: 'folder', location: 'D:\\UnravisBlackbox', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready' }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } }, ...over });
// `sqlPassword` is a field the server never sends; it is here to prove that nothing the page builds copies unknown fields through.
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, sqlPassword: SECRET, settings: { name: 'web-a', targets: [] }, ...extra });
const sqlCard = (it, p, session) => areaCards(it, p, when, 'UTC', session).find((c) => c.id === 'sql');
const refused = (reason, extra = {}) => pc({ sqlState: 'needs-grant', sqlReason: reason, sqlShowGrant: true, ...extra });
const noSecret = (value) => assert.ok(!JSON.stringify(value).includes(SECRET), 'a password must never be in an answer');

const windows = { sqlSignInFacts: true, sqlSignIn: 'windows', sqlSignInFrom: 'recorder' };
const savedApp = { sqlSignInFacts: true, sqlSignIn: 'sql', sqlSignInFrom: 'app', sqlLogin: 'blackbox_reader', sqlServer: 'sql01' };
const savedRecorder = { sqlSignInFacts: true, sqlSignIn: 'sql', sqlSignInFrom: 'recorder' };
const oldRecorder = { sqlSignInFacts: false, recorderCapabilities: ['sql.perItemChecks'] };

test('W3 Windows login: the card opens with "Windows login." and the form starts as Windows sign-in', () => {
  const card = sqlCard(item(), pc(windows));
  assert.equal(card.tone, 'good');
  assert.ok(card.note.startsWith('Windows login. '), card.note);
  assert.equal(sqlMethodLead(true), 'Windows login. ');
  const draft = connectionDraft(pc({ ...windows, sqlSignInFrom: 'app', sqlServer: 'sql01' }), 'sql');
  assert.equal(draft.auth, 'windows');
  assert.equal(draft.server, 'sql01');
  assert.equal(draft.savedPassword, false);
  noSecret([card, draft]);
});

test('W3 SQL login set up by this app: "Saved SQL login.", and the form opens with server, login and the saved password kept', () => {
  const card = sqlCard(item(), pc(savedApp));
  assert.ok(card.note.startsWith('Saved SQL login. '), card.note);
  const draft = connectionDraft(pc(savedApp), 'sql');
  assert.deepEqual({ auth: draft.auth, server: draft.server, user: draft.user, savedPassword: draft.savedPassword, password: draft.password }, { auth: 'sql', server: 'sql01', user: 'blackbox_reader', savedPassword: true, password: '' });
  // The kept password needs nothing typed, so the form can be saved as it stands.
  assert.equal(validateConnection('sql', draft, 'full', false), null);
  assert.equal(FORM.keepPassword, 'Saved password kept');
  assert.equal(FORM.keptPassword, 'The saved password is used. It is never shown.');
  noSecret([card, draft, sqlSignInView(pc(savedApp), true)]);
});

test('W3 editing the server or the login drops the saved password; editing anything else keeps it', () => {
  const draft = connectionDraft(pc(savedApp), 'sql');
  for (const [key, value] of [['server', 'sql02'], ['user', 'someone_else']]) {
    const next = editConnection('sql', draft, key, value);
    assert.equal(next.savedPassword, false, key);
    assert.equal(next.fresh, true, key);
    assert.ok(validateConnection('sql', next, 'full', false)?.all?.['f-pw'], key + ' now needs a typed password');
  }
  const same = editConnection('sql', draft, 'server', 'sql01');
  assert.equal(same.savedPassword, true, 'typing the same server is not a change');
  assert.equal(editConnection('sql', draft, 'database', 'master').savedPassword, true);
  assert.equal(editConnection('sql', draft, 'trust', true).savedPassword, true);
});

test('W3 SQL login with no name known: the method is shown, the name and the form are not, and the sentence stays generic', () => {
  const p = refused('rights', savedRecorder);
  assert.equal(sqlSignInView(p, true).login, undefined);
  assert.ok(sqlCard(item(), pc(savedRecorder)).note.startsWith('Saved SQL login. '));
  const draft = connectionDraft(pc(savedRecorder), 'sql');
  assert.equal(draft.server, ''); assert.equal(draft.user, ''); assert.equal(draft.savedPassword, false);
  assert.equal(sqlCard(item(), p).note, BBA_TEXT.sqlNeedsAccess);
  assert.equal(sqlNoAccessLine('rights', undefined), BBA_TEXT.sqlNeedsAccess);
});

test('W3 older recorder: today\'s words, no method, no name, the update is offered', () => {
  const p = pc({ ...oldRecorder, sqlSignIn: 'sql', sqlSignInFrom: 'app', sqlLogin: 'blackbox_reader', sqlServer: 'sql01' });
  const view = sqlSignInView(p, true);
  assert.deepEqual({ windows: view.windows, login: view.login, oldRecorder: view.oldRecorder }, { windows: undefined, login: undefined, oldRecorder: true });
  const note = sqlCard(item(), p).note;
  assert.ok(!/Windows login\.|Saved SQL login\./.test(note), note);
  assert.equal(connectionDraft(p, 'sql').server, '');
  const card = sqlCard(item(), p);
  const buttons = detailButtons(card, item(), p, 'ok', 'on', false);
  assert.ok(buttons.some((b) => b.key === 'sql-update' && b.label === 'Update the recorder to show how it signs in'));
  // A recorder that answers (even "windows") and a server that sends no facts at all offer nothing.
  assert.ok(!detailButtons(card, item(), pc(windows), 'ok', 'on', false).some((b) => b.key === 'sql-update'));
  assert.ok(!detailButtons(card, item(), pc(), 'ok', 'on', false).some((b) => b.key === 'sql-update'));
  // The facts list says "not read" for the method rather than guessing.
  const facts = statusFacts(card, item(), p, 'ok', 'on', 'UTC', (v) => v ?? '', {});
  assert.deepEqual(facts.find(([label]) => label === 'Signs in with'), ['Signs in with', DETAIL.unknown]);
  noSecret([card, buttons, facts]);
});

test('W3 a recorder that is not on this PC never borrows this PC\'s facts', () => {
  assert.equal(sqlSignInView(pc(savedApp), false).windows, undefined);
  const note = sqlCard(item({ thisPc: false }), pc(savedApp)).note;
  assert.ok(!/Saved SQL login\./.test(note), note);
});

test('W3 "No access" for reason login is the generic sentence, even with a known name and a needs-grant state', () => {
  const p = refused('login', savedApp);
  assert.equal(sqlSignInView(p, true).login, 'blackbox_reader');
  const card = sqlCard(item(), p);
  assert.equal(card.word, 'No access');
  assert.equal(card.note, 'The login cannot read the health numbers.');
  assert.ok(!card.note.includes('blackbox_reader'));
  assert.equal(sqlNoAccessLine('login', 'blackbox_reader'), BBA_TEXT.sqlNeedsAccess);
});

test('W3 "No access" for reason rights or query names the login, from the app\'s record', () => {
  for (const reason of ['rights', 'query']) {
    const card = sqlCard(item(), refused(reason, savedApp));
    assert.equal(card.note, 'The login blackbox_reader can sign in but cannot read the health numbers. Give it access, or change the whole connection if the server or login is wrong.', reason);
  }
});

test('FID-24 the refused name sits in a bidi isolate, so a right-to-left override in it cannot reorder the sentence (no new visible words)', () => {
  const hostile = 'evil\u202Eabc';
  const line = DETAIL.sqlDenied(hostile);
  assert.ok(line.includes('\u2068' + hostile + '\u2069'), JSON.stringify(line));
  assert.equal(line.replace(/[\u2068\u2069]/g, ''), `The login ${hostile} can sign in but cannot read the health numbers. Give it access, or change the whole connection if the server or login is wrong.`);
  assert.equal(sqlCard(item(), refused('rights', { ...savedApp, sqlLogin: hostile })).note, line);
  // A right-to-left letter is isolated too; a plain ASCII name (the usual case, and the prototype's) is left as typed.
  assert.ok(DETAIL.sqlDenied('\u05d0bc').includes('\u2068\u05d0bc\u2069'));
  assert.ok(!/[\u2068\u2069]/.test(DETAIL.sqlDenied('NT SERVICE\\UnravisBlackboxSql')));
});

test('BL-1216 a separator in a name cannot end the isolate or split the line: each shows as U+FFFD, and the sentence after it stays whole', () => {
  for (const sep of ['\n', '\r', '\t', '\v', '\u001c', '\u001d', '\u001e', '\u001f', '\u0085', '\u2028', '\u2029']) {
    const name = 'a\u05d0' + sep + 'b';
    const line = DETAIL.sqlDenied(name);
    assert.ok(line.includes('\u2068a\u05d0\ufffdb\u2069 can sign in'), JSON.stringify(line));
    assert.ok(!line.includes(sep), 'separator U+' + sep.charCodeAt(0).toString(16) + ' left in the sentence');
  }
  // An override stays inside the isolate (it ends at the isolate's close), so it adds no visible mark.
  assert.ok(DETAIL.sqlDenied('evil\u202Eabc').includes('\u2068evil\u202Eabc\u2069'));
});

test('FID-24 a name cannot close or reopen the isolate: its own isolate marks show as U+FFFD, so the sentence after it stays in order', () => {
  for (const [name, shown] of [['x\u2069\u202Eevil', 'x\ufffd\u202Eevil'], ['x\u2067abc', 'x\ufffdabc'], ['\u2066\u2068a\u2069', '\ufffd\ufffda\ufffd']]) {
    const line = DETAIL.sqlDenied(name);
    assert.ok(line.includes('\u2068' + shown + '\u2069'), JSON.stringify(line));
    // Exactly one isolate opens and one closes, the closing one right after the name.
    assert.equal((line.match(/[\u2066-\u2068]/g) ?? []).length, 1, JSON.stringify(line));
    assert.equal((line.match(/\u2069/g) ?? []).length, 1, JSON.stringify(line));
  }
});

test('W3 the sentence is never gated on needs-grant: other reasons, no reason, a stopped try and a Windows login are all generic', () => {
  for (const reason of ['connect', 'tls', 'timeout', 'other', undefined]) {
    assert.equal(sqlNoAccessLine(reason, 'blackbox_reader'), BBA_TEXT.sqlNeedsAccess, String(reason));
    assert.equal(sqlCard(item(), refused(reason, savedApp)).note, BBA_TEXT.sqlNeedsAccess, String(reason));
  }
  // A Windows login with no account name reported has no name to give, whatever the reason.
  assert.equal(sqlCard(item(), refused('rights', windows)).note, BBA_TEXT.sqlNeedsAccess);
});

// BL-1089 (prototype line ~1443 builds the sentence, sqlWho() ~1610 picks the name, RECORDER_LOGIN ~1791 is the recorder's Windows account).
test('BL-1089 recorder Windows account is named for rights or query, and the short sentence stays for login and the rest', () => {
  const account = 'NT SERVICE\\UnravisBlackboxSql';
  const win = { ...windows, sqlLogin: account };
  for (const reason of ['rights', 'query']) {
    const p = refused(reason, win);
    assert.equal(sqlCard(item(), p).note, DETAIL.sqlDenied(account), reason);
    assert.equal(sqlCard(item(), p).note, `The login ${account} can sign in but cannot read the health numbers. Give it access, or change the whole connection if the server or login is wrong.`);
    // The Windows account is not a saved SQL login: `login` and the form prefill stay empty.
    assert.equal(sqlSignInView(p, true).login, undefined);
    assert.equal(sqlSignInView(p, true).account, account);
  }
  for (const reason of ['login', 'connect', 'tls', 'timeout', 'other', undefined]) {
    assert.equal(sqlCard(item(), refused(reason, win)).note, BBA_TEXT.sqlNeedsAccess, String(reason));
  }
  // Not known: short. Not this PC: nothing borrowed.
  assert.equal(sqlCard(item(), refused('rights', windows)).note, BBA_TEXT.sqlNeedsAccess);
  assert.equal(sqlSignInView(pc({ ...win, sqlSignInFacts: false }), true).account, undefined);
  assert.equal(sqlSignInView(pc(win), false).account, undefined);
  // The form still opens without a name.
  assert.equal(connectionDraft(pc(win), 'sql').user, '');
  // A SQL test on the screen: the typed login wins over the account.
  assert.equal(sqlCard(item(), refused('rights', win), { windows: false, sqlUser: 'typed_login', db: { sql: 'noaccess' } }).note, DETAIL.sqlDenied('typed_login'));
});

test('W3 a login typed and tested on this screen is named at once, for rights or query only', () => {
  const session = { windows: false, sqlUser: 'typed_login', db: { sql: 'noaccess' } };
  assert.equal(sqlCard(item(), refused('rights'), session).note, DETAIL.sqlDenied('typed_login'));
  assert.equal(sqlCard(item(), refused('login'), session).note, BBA_TEXT.sqlNeedsAccess);
  // A Windows test names no one, even if an earlier typed name is still in the session.
  assert.equal(sqlCard(item(), refused('rights'), { windows: true, sqlUser: 'typed_login', db: { sql: 'noaccess' } }).note, BBA_TEXT.sqlNeedsAccess);
});

test('W3 the method row of the facts list names the method', () => {
  const card = sqlCard(item(), pc(savedApp));
  const row = (p) => statusFacts(card, item(), p, 'ok', 'on', 'UTC', (v) => v ?? '', {}).find(([label]) => label === 'Signs in with');
  assert.deepEqual(row(pc(savedApp)), ['Signs in with', 'saved SQL login']);
  assert.deepEqual(row(pc(windows)), ['Signs in with', 'the recorder’s Windows login']);
});

test('W5 a passed SQL check says only what is true, with the method when it is known', () => {
  assert.equal(sqlCheckPassedLine({ windows: true, oldRecorder: false }), 'The recorder signs in with its Windows login, and its last read worked. Nothing was changed.');
  assert.equal(sqlCheckPassedLine({ windows: false, login: 'blackbox_reader', oldRecorder: false }), 'The recorder signs in as blackbox_reader, and its last read worked. Nothing was changed.');
  assert.equal(sqlCheckPassedLine({ windows: false, oldRecorder: false }), 'The recorder signs in with a saved SQL login, and its last read worked. Nothing was changed.');
  assert.equal(sqlCheckPassedLine({ oldRecorder: true }), 'The recorder’s last read worked. Nothing was changed.');
  for (const line of [sqlCheckPassedLine({ windows: true, oldRecorder: false }), sqlCheckPassedLine({ oldRecorder: true })]) assert.ok(!/Connected|server version/.test(line), line);
});

// BL-1089 (BBC-01): the SQL form's first sign-in. THIS PC starts on the recorder's own Windows account; another server starts on the SQL login
// (login first) with the Windows account still available; a sign-in the app already set up wins on both.
test('BBC-01 on this PC the SQL form starts on the recorder’s own Windows account, with no password and nothing typed', () => {
  for (const draft of [connectionDraft(pc(), 'sql'), connectionDraft(pc(), 'sql', true)]) {
    assert.equal(draft.auth, 'windows');
    assert.deepEqual([draft.user, draft.password, draft.savedPassword, draft.remember, draft.trust], ['', '', false, false, false]);
    // The server name is always asked for (prototype); on this PC "." is the valid value.
    assert.equal(validateConnection('sql', draft, 'full', false).all['f-srv'], 'Type the server name first.');
    assert.equal(validateConnection('sql', editConnection('sql', draft, 'server', '.'), 'full', false), null, 'the Windows account needs no more typing than the server before it can be tried');
  }
  assert.equal(FORM.recorderLogin, 'NT SERVICE\\UnravisBlackboxSql');
  assert.equal(FORM.auths[0][0], 'windows');
  assert.equal(FORM.auths[0][1], 'Windows account of the recorder (suggested)');
  assert.deepEqual(FORM.auths[1], ['sql', 'My own SQL login']);
});

test('BBC-01 on another server the SQL form starts on the SQL login, and the Windows account stays one choice away', () => {
  const draft = connectionDraft(pc(), 'sql', false);
  assert.equal(draft.auth, 'sql');
  assert.ok(FORM.auths.some(([key]) => key === 'windows'));
  assert.equal(validateConnection('sql', draft, 'full', false).all['f-usr'], FORM.sqlTypedUser);
  const picked = editConnection('sql', draft, 'auth', 'windows');
  assert.equal(picked.auth, 'windows');
  assert.equal(validateConnection('sql', picked, 'full', false).all['f-srv'], 'Type the server name first.');
  assert.equal(validateConnection('sql', editConnection('sql', picked, 'server', 'sql01'), 'full', false), null);
});

test('BBC-01 the Redis and MongoDB drafts are not changed by the SQL default', () => {
  assert.equal(connectionDraft(pc(), 'mongo').keep, true);
  assert.equal(connectionDraft(pc(), 'redis', false).port, '6379');
});

test('BBC-01 a sign-in the app already set up wins over the default, on this PC and on another server', () => {
  for (const thisPc of [true, false]) {
    const kept = connectionDraft(pc(savedApp), 'sql', thisPc);
    assert.deepEqual({ auth: kept.auth, server: kept.server, user: kept.user, savedPassword: kept.savedPassword }, { auth: 'sql', server: 'sql01', user: 'blackbox_reader', savedPassword: true }, String(thisPc));
    const win = connectionDraft(pc({ ...windows, sqlSignInFrom: 'app', sqlServer: 'sql01' }), 'sql', thisPc);
    assert.equal(win.auth, 'windows');
    assert.equal(win.server, 'sql01');
    // What the recorder itself reports, not the app's own record, is not enough to fill the form in.
    assert.equal(connectionDraft(pc(savedRecorder), 'sql', thisPc).auth, thisPc ? 'windows' : 'sql');
    assert.equal(connectionDraft(pc(oldRecorder), 'sql', thisPc).auth, thisPc ? 'windows' : 'sql');
  }
});

test('BBC-01 the words of the Windows account block are the prototype’s', () => {
  const html = require('node:fs').readFileSync(require('node:path').resolve(__dirname, '..', 'prototype', 'blackbox-status-charts-PROTOTYPE.html'), 'utf8');
  assert.ok(html.includes("const RECORDER_LOGIN = 'NT SERVICE\\\\UnravisBlackboxSql'"));
  assert.ok(html.includes("[['windows', 'Windows account of the recorder (suggested)'], ['sql', 'My own SQL login']]"));
  for (const phrase of [FORM.acctMore, FORM.acctMoreText, FORM.scriptSummary, FORM.scriptHint, FORM.ownLoginHint, FORM.ownPcNote, FORM.winOtherServer.replace('NT SERVICE\\UnravisBlackboxSql', '\u0001')]) {
    for (const part of phrase.split('\u0001')) assert.ok(html.includes(part), part);
  }
  assert.ok(html.includes(FORM.acctAfter));
});

test('an empty server name asks for it on field f-srv for every authentication, with the prototype wording', () => {
  assert.equal(FORM.sqlTypedServer, 'Type the server name first.');
  for (const thisPc of [true, false]) for (const auth of ['windows', 'sql']) {
    const draft = { ...connectionDraft(pc(), 'sql', thisPc), auth, server: '  ' };
    assert.equal(validateConnection('sql', draft, 'full', false).all['f-srv'], 'Type the server name first.', thisPc + ' ' + auth);
  }
});

test('the SQL dialog passes this PC\'s name (the heading\'s item.name) to the form, and declares recorded before inFoot uses it', () => {
  const src = require('node:fs').readFileSync(require('node:path').join(__dirname, '../src/components/BlackboxStatusDialog.svelte'), 'utf8');
  assert.match(src, /<SqlSetup [^>]*pcName=\{item\.name\}/);
  assert.match(src, /<h2 id="pt">\{item\.name\}/);
  assert.ok(src.indexOf('const recorded = $derived') < src.indexOf('const inFoot = $derived'), 'recorded is declared before inFoot');
});
