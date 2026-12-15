// G2 fidelity: saved connections, the shared ids, the prototype copy and the foot result of the Redis and MongoDB forms.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname, '..', '..');
const read = (...p) => fs.readFileSync(path.resolve(root, ...p), 'utf8');
const proto = read('web', 'prototype', 'blackbox-status-charts-PROTOTYPE.html');

test('the Save this connection ids are the prototype ids for all three kinds', () => {
  const row = read('web', 'src', 'components', 'BlackboxStatusSaveRow.svelte');
  assert.match(row, /'f-save-sql' : kind === 'mongo' \? 'f-save-mongo' : 'f-save-redis'/);
  assert.ok(proto.includes('id="f-save-\' + k + \'"'));
  for (const f of ['src/components/BlackboxStatusSaveRow.svelte', 'src/lib/tracing/tooltip.ts']) assert.doesNotMatch(read('web', f), /\b[rm]-save\b/);
});

test('the insecure warning is the prototype sentence, and the Start recording banner has no saved-list suffix on success', () => {
  const FORM = { insecureNote: 'The connection is still encrypted but Unravis cannot tell whether it reached the right server.' };
  assert.ok(proto.includes('<span>' + FORM.insecureNote + '</span>'));
  assert.match(read('web', 'src', 'components', 'BlackboxStatusEncryption.svelte'), /<span>\{T\.insecureNote\}<\/span>/);
  const run = read('web', 'src', 'lib', 'blackboxStatusRun.svelte.ts');
  assert.match(run, /APPROVAL\.doneText\(address\), listed === 'failed' \? keepLine : ''/, 'only a real failure to add the connection is said');
});

test('Redis and MongoDB results sit in the pop-up foot (prototype rf); only the warning stays in the form', () => {
  const dialog = read('web', 'src', 'components', 'BlackboxStatusDialog.svelte');
  assert.match(dialog, /results=\{formWarn\}/);
  assert.match(dialog, /else if screen\?\.view === 'sql-setup' \|\| inFoot\}\{@render footResult\(\)\}/);
});

test('the gate fixture follows the prototype: no samples in the Real data, and a remember route that keeps the entry', () => {
  const fx = read('tools', 'prototypes', 'gates', 'blackbox-status', 'built-fixtures.mjs');
  assert.ok(proto.includes("const demo = (L) => ui.data === 'real' ? [] : L;"));
  assert.match(fx, /const demo = \(list\) => \(data === 'real' \? \[\] : list\)/);
  for (const e of ['sql-connections', 'redis-connections', 'connections/recent']) assert.ok(fx.includes("'" + e + "', demo("), e);
  for (const e of ['sql-connections', 'redis-connections', 'connections/remember']) assert.match(fx, new RegExp("page\\.route\\('\\*\\*/api/" + e.replace('/', '\\/') + "'.*\\r?\\n.*'POST'"), e);
});

test('the empty saved list says so for every kind, with the prototype words', () => {
  const copy = read('web', 'src', 'lib', 'copy', 'blackboxConnectionCopy.ts');
  assert.ok(copy.includes('emptySaved: (name: string) => `No saved ${name} connections yet.`'));
  assert.ok(proto.includes("'No saved ' + SAVED_NAME[k] + ' connections yet.'"));
  assert.ok(proto.includes("{ sql: 'SQL Server', mongo: 'MongoDB', redis: 'Redis' }"));
  assert.match(read('web', 'src', 'components', 'BlackboxStatusSqlSetup.svelte'), /title="SQL Server"/);
  assert.match(read('web', 'src', 'components', 'BlackboxStatusDbChange.svelte'), /'Redis' : 'MongoDB'/);
});

test('L1: Copied. sits right after Copy script (prototype paintCopied) and a refused Windows login says Failed. from Save and check', () => {
  assert.ok(proto.includes("b.insertAdjacentElement('afterend', s)") && proto.includes("s.setAttribute('aria-hidden', 'true'); s.textContent = 'Copied.'"));
  const setup = read('web', 'src', 'components', 'BlackboxStatusSqlSetup.svelte');
  assert.match(setup, /\{T\.copyScript\}<\/button>\s*(<!--[^]*?-->\s*)?\{#if copied\}<span class="copied" aria-hidden="true">\{T\.copiedScript\}<\/span>\{\/if\}\s*\{#if onAgain\}/);
  assert.ok(proto.includes("setMsg('bad', 'Failed.', sf.why, 'check', true, sf.acts)"));
  const run = read('web', 'src', 'lib', 'blackboxStatusRun.svelte.ts');
  assert.match(run, /const lead = save && !kept && !winRefused \? FORM\.notSaved : T\.failed;/);
});
