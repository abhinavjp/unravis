const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The SQL part of the Blackbox panel shows the recorder's own state. It never asks for a SQL login: the recorder signs in as its own Windows login.
const { sqlSectionOf } = loadTypeScript('src/lib/blackboxSql.ts');
const { wholePercent } = loadTypeScript('src/lib/blackbox.ts');
const { SQLC_TEXT } = loadTypeScript('src/lib/copy/blackboxSqlCopy.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const up = { installed: true, sqlInstalled: true, sqlRunning: true };

test('recording says the last sample time and offers nothing', () => {
  const s = sqlSectionOf({ ...up, sqlState: 'ok', sqlLastOK: '2026-11-30T09:15:00Z' }, () => '09:15');
  assert.equal(s.kind, 'recording');
  assert.equal(s.line, 'SQL Server: recording. Last sample 09:15');
  assert.equal(s.script, '');
  assert.equal(s.canTurnOn, false);
});

test('a refused Windows login names the recorder login and carries the grant script', () => {
  const s = sqlSectionOf({ ...up, sqlState: 'needs-grant', sqlReason: 'login', sqlShowGrant: true, sqlGrantScript: 'GRANT X;' });
  assert.equal(s.kind, 'refused');
  assert.ok(s.line.includes('NT SERVICE\\UnravisBlackboxSql was refused'));
  assert.equal(s.script, 'GRANT X;');
  assert.equal(s.canTurnOn, false);
});

test('the script is withheld when the server says not to show it', () => {
  const s = sqlSectionOf({ ...up, sqlState: 'needs-grant', sqlReason: 'query', sqlShowGrant: false, sqlGrantScript: 'GRANT X;' });
  assert.equal(s.script, '');
  assert.equal(s.line, SQLC_TEXT.refusedQuery);
});

test('every refusal reason has its own plain sentence', () => {
  const lines = ['login', 'query', 'connect', 'tls', 'timeout', 'other', undefined].map((r) => sqlSectionOf({ ...up, sqlState: 'needs-grant', sqlReason: r, sqlShowGrant: false }).line);
  for (const l of lines) assert.ok(l.length > 20);
  assert.equal(new Set(lines).size, 6); // 'other' and undefined share one
});

test('waiting, not installed and stopped each say one sentence and only the install states offer turn-on', () => {
  assert.equal(sqlSectionOf({ ...up, sqlState: 'waiting' }).line, SQLC_TEXT.statusWaiting);
  assert.equal(sqlSectionOf({ installed: true }).line, SQLC_TEXT.statusNotInstalled);
  assert.equal(sqlSectionOf({ installed: true, sqlInstalled: true, sqlRunning: false }).line, SQLC_TEXT.statusStopped);
  assert.equal(sqlSectionOf({ installed: true }).canTurnOn, true);
  assert.equal(sqlSectionOf({ ...up, sqlState: 'waiting' }).canTurnOn, false);
  assert.equal(sqlSectionOf({ installed: false }).kind, 'none');
});

test('free space reads as a whole percent', () => {
  assert.equal(wholePercent(38.612184957763205), '39%');
  assert.equal(wholePercent(38.4), '38%');
  assert.equal(wholePercent(100), '100%');
});

test('the words carry no internal codes', () => {
  for (const w of Object.values(SQLC_TEXT)) if (typeof w === 'string') assert.doesNotMatch(w, /\bC8\b|SSMS|\bcode\b/i);
});

test('the SQL section has no saved-login form, radio, connection picker or clear button', () => {
  const src = read('src/components/BlackboxSqlCollect.svelte');
  for (const gone of ['SqlConnectionForm', 'SqlAccessResult', 'sqlClearLogin', 'loginChoices', 'type="radio"', 'Remember password', 'savedId', 'sqlSetup({ mode: \'login\'']) assert.ok(!src.includes(gone), gone);
  assert.match(src, /checkAgain/);
  assert.ok(!read('src/lib/blackbox.ts').includes('sqlClearLogin'));
});

test('a reader that turned itself off offers the turn-on button and says why', () => {
  const s = sqlSectionOf({ ...up, sqlState: 'turned-off', sqlReason: 'timeout' });
  assert.equal(s.kind, 'turned-off');
  assert.equal(s.canTurnOn, true);
  assert.ok(s.line.startsWith(SQLC_TEXT.statusTurnedOff));
  assert.ok(s.line.includes(SQLC_TEXT.refusedTimeout));
});

test('waiting adds the retry reason when there is one, and starting and unknown never read as running', () => {
  assert.ok(sqlSectionOf({ ...up, sqlState: 'waiting', sqlReason: 'tls' }).line.includes(SQLC_TEXT.refusedTls));
  assert.equal(sqlSectionOf({ ...up, sqlState: 'waiting', sqlReason: 'login' }).line, SQLC_TEXT.statusWaiting);
  assert.equal(sqlSectionOf({ ...up, sqlState: 'starting' }).line, SQLC_TEXT.statusStarting);
  assert.equal(sqlSectionOf({ ...up, sqlState: 'unknown' }).line, SQLC_TEXT.statusUnknown);
});

test('Check again keeps the update fields of the list', () => {
  const src = read('src/components/BlackboxPanel.svelte');
  assert.match(src, /updateAvailable: list\.thisPc\.updateAvailable/);
});
