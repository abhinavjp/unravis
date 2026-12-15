// G3: the SQL Server form body as the prototype draws it (server hint with this PC's name, version choice for the script, More settings, code-i size).
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const { FORM, SQL_FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { sqlScriptFor } = loadTypeScript('src/lib/blackboxSql.ts');
const proto = read('prototype', 'blackbox-status-charts-PROTOTYPE.html');
const comp = read('src', 'components', 'BlackboxStatusSqlSetup.svelte');

const REAL = ['-- Run in SSMS as an admin. The Blackbox never runs this for you.', 'GRANT VIEW SERVER PERFORMANCE STATE TO [x];', '-- SQL Server 2019 and older: use VIEW SERVER STATE instead.', 'GRANT VIEW ANY DATABASE TO [x];'].join('\n');

test('G3 server name hint on this PC names this PC, as the prototype does with "web"', () => {
  assert.equal(FORM.serverHintPc('web'), 'This PC: its name or a dot (.). A port goes after a comma: web,1433.');
  assert.ok(proto.includes("This PC: its name or a dot (.). A port goes after a comma: web,1433."));
  assert.match(comp, /T\.serverHintPc\(pcName\)/);
});

test('G3 script follows the version choice: 2022 keeps PERFORMANCE STATE, 2019 swaps it; the comment line is gone in both', () => {
  const a = sqlScriptFor(REAL, '2022'), b = sqlScriptFor(REAL, '2019');
  assert.match(a, /VIEW SERVER PERFORMANCE STATE/);
  assert.doesNotMatch(b, /PERFORMANCE/);
  assert.match(b, /GRANT VIEW SERVER STATE TO/);
  for (const t of [a, b]) { assert.doesNotMatch(t, /2019 and older/); assert.match(t, /VIEW ANY DATABASE/); }
});

test('G3 the version block is the prototype text, 2022 or newer is the default, and the fold is kept per visit', () => {
  assert.equal(SQL_FORM.version, 'Your SQL Server version');
  assert.deepEqual(SQL_FORM.versions.map((v) => v[1]), ['SQL Server 2022 or newer', 'SQL Server 2019 or older']);
  assert.equal(SQL_FORM.versionHelp, 'Not sure? Run SELECT @@VERSION in SSMS. The year is on the first line.');
  assert.ok(proto.includes('Not sure? Run SELECT @@VERSION in SSMS. The year is on the first line.'));
  assert.match(comp, /<fieldset class="wz-pre g-ver">/);
  assert.match(comp, /let version = \$state<'2022' \| '2019'>\('2022'\)/);
  assert.match(comp, /copyStatusText\(shown\)/);
  assert.match(comp, /data-cl="sqlscript"/);
  assert.match(comp, /capList\.sqlscript/);
  assert.ok(comp.indexOf('class="wz-pre g-ver"') < comp.indexOf('id="g-code"'), 'the choice is above the script');
});

test('G3 code.code-i is 12px like the prototype', () => {
  assert.match(proto, /\.code-i\{font-family:var\(--mono\);font-size:12px\}|\.code-i \{ font-family: var\(--mono\); font-size: 12px; \}/);
  assert.match(comp, /code\.code-i\) \{ font-family: var\(--mono\); font-size: 12px; \}/);
});

test('G3 More settings: the database hint is the prototype one, and the trust tick keeps its audit-log sentence', () => {
  assert.equal(FORM.databaseHint, 'Leave empty to use the login’s default database.');
  assert.ok(proto.includes('Leave empty to use the login’s default database.'));
  assert.equal(FORM.trustHint, 'Skips the certificate check. Off unless this PC is the server. If ticked, it is written to the audit log.');
});

test('G3 the trust field is sent only when ticked and only when the server is this PC', () => {
  const src = read('src', 'lib', 'blackboxStatusConnection.ts');
  assert.match(src, /trustOf = \(f: ConnectionDraft, ownNames: readonly string\[\]\): boolean => f\.trust && isThisPcServer\(f\.server, ownNames\)/);
  assert.match(src, /trustServerCertificate: trustOf\(f, ownNames\)/);
  assert.match(src, /trustServerCertificate: trustOf\(f, ownNames\)|trustServerCertificate: trustOf/);
});
