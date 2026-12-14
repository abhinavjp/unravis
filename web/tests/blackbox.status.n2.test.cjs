// N2: SQL form pre-fill only from the No access card, the permission sentence naming the login, no doctor button on the recorder card,
// against blackbox-status-charts-PROTOTYPE.html (`sqlOpen` ~line 2137, `srvPerm` ~1611, `stillText` ~1614) (source-regex style).
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const dialog = read('src/components/BlackboxStatusDialog.svelte');
const detail = read('src/components/BlackboxStatusDetail.svelte');
const run = read('src/lib/blackboxStatusRun.svelte.ts');
const guideCopy = read('src/lib/copy/blackboxGuideCopy.ts');
const fixture = fs.readFileSync(path.join(__dirname, '..', '..', 'tools/prototypes/gates/blackbox-status/built-fixtures.mjs'), 'utf8');

test('only the No access card pre-fills the SQL server; Change connection on a recording card opens empty', () => {
  assert.ok(/if \(mode !== 'grant' \|\| runner\.mutation\) return;/.test(dialog));
  assert.ok(!/\['grant', 'ok', 'saved'\]/.test(dialog));
});

test('the permission refusal names the login like the prototype srvPerm', () => {
  assert.ok(guideCopy.includes("sqlPerm: (who: string) => `The login ${who} can sign in but cannot read the health numbers. A server admin has to grant it access.`"));
  assert.ok(/o\.code !== 'permission_missing'/.test(run));
  assert.ok(/still: permWhy\(kind, o\)/.test(run));
  assert.ok(/checkResult\(false, permWhy\(kind, o\)/.test(run));
});

test('the recorder card has no doctor button; the SQL card keeps its own', () => {
  assert.ok(!/id === 'recorder' && rec !== 'disk'\s*&& card\.tone !== 'good'/.test(detail));
  assert.ok(/\(id === 'sql' && mode !== 'grant'/.test(detail));
});

test('the built fixture answers sqlServer sql01 for every denied SQL card (prototype sqlOpen g ? sql01)', () => {
  assert.ok(/sqlDenied \? \{ sqlServer: 'sql01' \}/.test(fixture));
});
