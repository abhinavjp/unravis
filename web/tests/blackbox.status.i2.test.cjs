const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// I2: the SQL form after "Change the whole connection" from the No-access card, against blackbox-status-charts-PROTOTYPE.html (source-regex style).
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', 'src', ...p), 'utf8');
const setup = read('components', 'BlackboxStatusSqlSetup.svelte');
const dialog = read('components', 'BlackboxStatusDialog.svelte');
const run = read('lib', 'blackboxStatusRun.svelte.ts');
const detail = read('lib', 'blackboxDetail.ts');
const copy = read('lib', 'copy', 'blackboxConnectionCopy.ts');

test('the "this PC" note is for a server the person typed or picked, not the card server the form opens with (prototype f-own, line 1836/1894)', () => {
  assert.ok(setup.includes("hidden={!(windows && own && touched && draft.server.trim() !== '')}"));
  assert.ok(setup.includes("touched = true; onEdit('server', v)"));
});

test('picking "Type a new connection" does not count as typing a server; picking a saved one does (prototype fmPick, line 1868: no saved row leaves the server as it was)', () => {
  assert.ok(setup.includes('onPick={(v) => { if (v.pick) touched = true; onPick(v); }}'));
  assert.ok(!setup.includes('onPick={(v) => { touched = true;'));
});

test('a Windows form that cannot read is a refusal, so Save and check stays on the form with the script open (prototype WIN_REFUSED, sqlFailed, line 2185/2253)', () => {
  assert.ok(copy.includes('signed in but cannot read the health numbers. Next: open “If the test fails” below, copy the script and run it in SSMS as an admin.'));
  assert.ok(run.includes("draft.auth === 'windows' && o.r === 'noaccess'"));
  assert.ok(run.includes("kind === 'sql' && o.r !== 'unreachable') capList.sqlscript = true"));
});

test('Copy script in the fold says Copied. and the SSMS hint in the form result (prototype g-copy, line 2557)', () => {
  assert.ok(setup.includes('onCopied?.(copied)'));
  assert.ok(dialog.includes('onCopied={runner.copyResult}'));
  assert.ok(run.includes('text: ok ? GUIDE.sqlCopyHint : GUIDE.selectScript'));
});

test('the No-access card row is Check connection, the whole connection, the fix: no quiet button (prototype line 1959)', () => {
  assert.ok(detail.includes("if (mode === 'grant') return [check(), wholeButton(id)"));
});
