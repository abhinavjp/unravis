const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// H2 copy and flow details against blackbox-status-charts-PROTOTYPE.html (source-regex style, no build needed).
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', 'src', ...p), 'utf8');
const guideCopy = read('lib', 'copy', 'blackboxGuideCopy.ts');
const guide = read('lib', 'blackboxStatusGuide.ts');
const detail = read('components', 'BlackboxStatusDetail.svelte');
const dialog = read('components', 'BlackboxStatusDialog.svelte');
const run = read('lib', 'blackboxStatusRun.svelte.ts');
const connection = read('lib', 'blackboxStatusConnection.ts');

test('the SQL guide names the login and says what SSMS is (prototype gInfo)', () => {
  assert.ok(guideCopy.includes('sqlNoRead: (who: string) => `${who} cannot read the health numbers.`'));
  assert.ok(guideCopy.includes('sqlNoLogin: (who: string) => `SQL Server has no login named ${who}.`'));
  assert.ok(guideCopy.includes('Run it in SSMS (SQL Server Management Studio, Microsoft’s free tool for SQL Server), in a new query window.'));
  assert.ok(guideCopy.includes("versionHelp: 'Not sure? Run SELECT @@VERSION in SSMS. The year is on the first line.'"));
  assert.ok(guide.includes('G.sqlNoLogin(who) : G.sqlNoRead(who)'));
  assert.ok(guide.includes('who: string = FORM.recorderLogin'));
  assert.ok(/sqlWho\(sqlSignInView\(pc, item\.thisPc, session\)\) \?\? FORM\.recorderLogin/.test(dialog));
});

test('the No access card has no Check this PC button (prototype grant button row)', () => {
  assert.ok(/id === 'sql' && mode !== 'grant'/.test(detail));
});

test('Find out why and Not sure why it stopped are not offered when the disk pause already says why (prototype many-problems recorder)', () => {
  assert.ok(!/id === 'recorder' && rec !== 'disk' && card\.tone/.test(detail));
  assert.ok(/reasonKnown = \$derived\(rec === 'disk'\)/.test(dialog));
  assert.ok(/canDoctor && trouble && !reasonKnown/.test(dialog));
});

test('a saved Redis connection says where it reads, also when a saved one was picked', () => {
  assert.ok(!/draft\.pick && !draft\.password\)\) \{/.test(run));
  assert.ok(run.includes("FORM.savedRedis('127.0.0.1:' + draft.port.trim(), encryptionWords(draft))"));
});

test('a SQL form on an existing connection starts on the server the card uses; a new one stays empty', () => {
  assert.ok(connection.includes('export const sqlOpenDraft'));
  assert.ok(/mode === 'setup' \|\| runner\.mutation/.test(dialog));
  assert.ok(/pc\.sqlServer\?\.trim\(\) \|\| \(grant && thisPc \? '\.' : ''\)/.test(connection));
});
