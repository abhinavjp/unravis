const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1089 (BBC-03): "Save this connection for next time". The tick comes ticked, its words are the prototype's, "Also keep the password" is a
// sub-option, and a result line says kept or not kept. Stand-in data only: nothing here reaches a server.

const { connectionDraft, editConnection, chooseConnection } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');
const proto = fs.readFileSync(path.resolve(__dirname, '..', 'prototype', 'blackbox-status-charts-PROTOTYPE.html'), 'utf8');
const pc = { available: true, scanned: true, installed: true, running: true, settings: { name: 'web-a', targets: [] } };

test('BBC-03 every form opens with the tick on: SQL, Redis and MongoDB, on this PC and on another server', () => {
  for (const kind of ['sql', 'redis', 'mongo']) for (const thisPc of [true, false]) assert.equal(connectionDraft(pc, kind, thisPc).keep, true, kind + ' ' + thisPc);
  assert.equal(connectionDraft(pc, 'sql').remember, false, '"Also keep the password" starts off');
});

test('BBC-03 the tick words are the prototype’s (KEEP_HINT, KEEP_ON, KEEP_DONE, "Also keep the password")', () => {
  const quoted = (name) => new RegExp(name + " = '([^']*)'").exec(proto)[1];
  assert.equal(FORM.keepHint, quoted('KEEP_HINT'));
  assert.equal(FORM.keepOn, quoted('KEEP_ON'));
  assert.equal(FORM.keepDone, quoted('KEEP_DONE'));
  assert.ok(proto.includes('> Save this connection</label>') && FORM.keepLabel === 'Save this connection');
  assert.ok(proto.includes('Also keep the password') && FORM.remember === 'Also keep the password');
  assert.ok(proto.includes(FORM.rememberHint));
  assert.ok(proto.includes("' Kept in your saved list.'") && FORM.keptLine === 'Kept in your saved list.');
  assert.ok(proto.includes("' Not added to your saved list.'") && FORM.notKeptLine === 'Not added to your saved list.');
});

test('BBC-03 the new words pass the plain-words lint', () => {
  const entries = ['keepLabel', 'keepHint', 'keepOn', 'keepDone', 'keptLine', 'notKeptLine', 'keepFailed', 'remember', 'rememberHint'].map((k) => ({ id: 'form.' + k, text: FORM[k] }));
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
});

test('BBC-03 the ids are f-save-sql, f-save-mongo and f-save-redis, and f-rem is the sub-option inside the same row', () => {
  const row = fs.readFileSync(path.resolve(__dirname, '..', 'src', 'components', 'BlackboxStatusSaveRow.svelte'), 'utf8');
  assert.match(row, /kind === 'sql' \? 'f-save-sql' : kind === 'mongo' \? 'f-save-mongo' : 'f-save-redis'/);
  assert.match(row, /id="f-rem"/);
  // The sub-option shows only with the tick on (or a saved connection in use) and only for a SQL login.
  assert.match(row, /ownLogin = \$derived\(kind === 'sql' && draft\.auth === 'sql'\)/);
  assert.match(row, /hidden=\{!\(draft\.keep \|\| picked\)\}/);
  const sql = fs.readFileSync(path.resolve(__dirname, '..', 'src', 'components', 'BlackboxStatusSqlSetup.svelte'), 'utf8');
  assert.ok(!sql.includes('id="f-rem"'), 'the old Remember password box is gone from the SQL form');
});

test('BBC-03 the tick can be turned off and on; picking a saved connection leaves it, editing the server or login makes a new connection', () => {
  const d = connectionDraft(pc, 'sql');
  assert.equal(editConnection('sql', d, 'keep', false).keep, false);
  const picked = chooseConnection('sql', d, { id: 's1', name: 'Billing', values: { server: 'db1', auth: 'sql', user: 'u', savedPassword: true, remember: true } });
  assert.equal(picked.pick, 's1');
  const typed = editConnection('sql', picked, 'user', 'someone');
  assert.equal(typed.pick, '');
  assert.equal(typed.remember, false, 'the kept password belonged to the saved connection');
  assert.equal(typed.keep, true);
});

test('BBC-03 no password is in a saved entry the page builds unless one was typed and asked for', () => {
  const src = fs.readFileSync(path.resolve(__dirname, '..', 'src', 'lib', 'blackboxStatusConnection.ts'), 'utf8');
  // SQL: kept only with the tick on, a SQL login and the sub-option.
  assert.match(src, /const rememberOf = \(f: ConnectionDraft\): boolean => f\.remember && f\.keep && f\.auth === 'sql'/);
});

test('the locked "Save this connection" tick is not faded like an app-wide disabled input (prototype has no input:disabled rule)', () => {
  const css = fs.readFileSync(path.resolve(__dirname, '..', 'src', 'components', 'BlackboxStatusDetail.svelte'), 'utf8');
  assert.match(css, /:global\(\.bb-status-pop \.showpw input:disabled\) \{ opacity: 1; cursor: default; \}/);
  assert.match(css, /:global\(\.bb-status-pop \.showpw input\) \{ width: 18px; height: 18px; margin: 0; color: inherit; background: transparent; \}/);
});
