const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// "Collect SQL data" on the Blackbox page: which connections can run unattended, and what the screen never does.
const m = loadTypeScript('src/lib/blackboxSql.ts');
const { SQLC_TEXT } = loadTypeScript('src/lib/copy/blackboxSqlCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const conn = (extra) => ({ id: 'a', label: 'x', server: 's', host: 's', port: 1433, auth: 'sql', username: 'u', database: '', encrypt: 'mandatory', trustServerCertificate: false, hasPassword: true, savedAt: '', ...extra });

test('no saved SQL login is offered: the recorder signs in with its own Windows login', () => {
  assert.equal(m.loginChoices, undefined);
});

test('the words pass the copy checks', () => {
  const texts = [];
  const walk = (o, id) => { for (const [k, v] of Object.entries(o)) { if (typeof v === 'string') texts.push({ id: id + '.' + k, text: v }); else if (typeof v === 'function') texts.push({ id: id + '.' + k, text: String(v({ installed: true, started: true })) + ' ' + String(v(1000)) }); else if (typeof v === 'object') walk(v, id + '.' + k); } };
  walk(SQLC_TEXT, 'sqlc');
  assert.deepEqual(lintCopy(texts).filter((f) => f.rule === 'causal' || f.rule === 'wording'), []);
});

test('the screen never asks for a password and never shows the script as HTML', () => {
  const src = read('src/components/BlackboxSqlCollect.svelte');
  assert.ok(!/type="password"/.test(src));
  assert.ok(!/\{@html/.test(src));
  assert.match(src, /<textarea[^>]*readonly/);
  assert.match(src, /blackboxApi\.sqlSetup\(\{ mode: 'windows', enable \}\)/);
});

test('the Blackbox page shows it only for the recorder on this PC', () => {
  const src = read('src/components/BlackboxPanel.svelte');
  assert.match(src, /\{:else if item\.thisPc\}[\s\S]*?\{#if thisPc\.installed\}<button[^\n]+openTool\(item, 'sql'\)/);
  assert.match(src, /\{:else if view\.tool === 'sql'\}\s*<SqlCollect \{thisPc\}/);
  const api = read('src/lib/blackbox.ts');
  assert.match(api, /sqlSetup:[^\n]*'\/this-pc\/sql\/setup'/);
  assert.ok(!api.includes('sqlClearLogin'), 'the saved SQL login is no longer managed from the panel');
});

test('the service manager decides first, then the recorder\'s own state', () => {
  assert.equal(m.sqlSectionOf({ installed: false }).line, '');
  assert.equal(m.sqlSectionOf({ installed: true }).line, SQLC_TEXT.statusNotInstalled);
  assert.equal(m.sqlSectionOf({ installed: true, sqlInstalled: true }).line, SQLC_TEXT.statusStopped);
  assert.equal(m.sqlSectionOf({ installed: true, sqlInstalled: true, sqlRunning: true }).line, SQLC_TEXT.statusRunning);
});

test('BBCK-1 what is collected is the shared What to record picker, shown only while SQL is recording, and the old profile menu is gone', () => {
  const src = read('src/components/BlackboxSqlCollect.svelte');
  assert.ok(src.includes("{#if section.kind === 'recording' || section.kind === 'running'}<RecordPick area=\"sql\" {onSaved} />{/if}"));
  assert.ok(!/<select/.test(src) && !/blackboxApi.apply/.test(src), 'no profile menu and no settings write from this screen');
  assert.match(SQLC_TEXT.startsStandard, /Standard/);
});
