// FID-24: the SQL "No access" card names the login the recorder really signs in with, so its grant script must grant to that login, and
// a login goes into SQL text only as one bracketed identifier with ] doubled. The hostile-name table is shared with the Go rule
// (internal/blackbox/sqlgrant_login_test.go), so the window and the CLI/MCP answer the same for every name in it.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const repo = path.resolve(__dirname, '..', '..');
const { cases } = JSON.parse(fs.readFileSync(path.join(repo, 'internal', 'blackbox', 'testdata', 'sql-login-ident.json'), 'utf8'));
const { sqlLoginIdent, sqlGrantForLogin, sqlSignInView, SQL_LOGIN_PLACEHOLDER } = loadTypeScript('src/lib/blackboxSql.ts');
const stub = { button: (key) => ({ key }), adminButton: {}, wholeButton: () => ({}) };
const { guideWords } = loadTypeScript('src/lib/blackboxStatusGuide.ts', { './blackboxDetail': stub, './blackboxAreas': {} });
const { noteFor } = loadTypeScript('src/lib/blackboxStatusActions.ts');
const { GUIDE } = loadTypeScript('src/lib/copy/blackboxGuideCopy.ts');
const { BBA_TEXT } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');

// The recorder's own texts, read from their Go source (one wording, BBFLOW-8): the Windows-login script and the SQL-login template.
const goSource = fs.readFileSync(path.join(repo, 'internal', 'blackbox', 'sqlgrant_text.go'), 'utf8');
const goConst = (name) => {
  const m = goSource.match(new RegExp('const ' + name + ' = ((?:`[^`]*`|\\s*\\+\\s*|SQLLoginPlaceholder)+)'));
  assert.ok(m, 'no Go constant ' + name);
  // Go drops carriage returns from a raw string, so the constant has none even when the file is checked out with CRLF.
  return m[1].replace(/\r/g, '').replace(/`\s*\+\s*SQLLoginPlaceholder\s*\+\s*`/g, '{{login}}').replace(/^`|`$/g, '');
};
const WINDOWS = goConst('SQLGrantScript');
const TEMPLATE = goConst('SQLLoginGrantTemplate');
const scripts = { sql: WINDOWS, redis: '', mongo: '', sqlLogin: TEMPLATE };

test('FID-24 the window and the recorder read the same template, with the same placeholder', () => {
  assert.equal(SQL_LOGIN_PLACEHOLDER, '{{login}}');
  assert.equal(TEMPLATE.split(SQL_LOGIN_PLACEHOLDER).length - 1, 2);
  assert.match(WINDOWS, /NT SERVICE\\UnravisBlackboxSql/);
});

for (const c of cases) {
  test(`FID-24 identifier rule, shared with Go: ${c.name}`, () => {
    assert.equal(sqlLoginIdent(c.login), c.ident ?? undefined);
    const script = sqlGrantForLogin(TEMPLATE, c.login);
    if (c.ident === null) {
      assert.equal(script, undefined, 'a refused name was written into a script');
      return;
    }
    // The filled line is written out in the table, not built here: a fill that rewrites the name ($&, $$ in a replace) fails.
    assert.ok(script.split('\n').includes(c.grant), `no line ${c.grant} in:\n${script}`);
    assert.equal(script, TEMPLATE.split(SQL_LOGIN_PLACEHOLDER).join(c.ident));
    assert.equal(script.split('\n').filter((l) => l.startsWith('GRANT ')).length, 2);
  });
}

test('FID-24 no template, no login or a template without the placeholder gives nothing (the Windows script stays)', () => {
  assert.equal(sqlGrantForLogin(undefined, 'blackbox_reader'), undefined);
  assert.equal(sqlGrantForLogin(TEMPLATE, undefined), undefined);
  assert.equal(sqlGrantForLogin(TEMPLATE, ''), undefined);
  assert.equal(sqlGrantForLogin(WINDOWS, 'blackbox_reader'), undefined);
});

const pc = { sqlGrantScript: WINDOWS };

test('FID-24 the No-access guide grants to the SQL login the card names, on both steps and for both versions', () => {
  for (const step of [1, 2]) {
    for (const version of ['2022', '2019']) {
      const w = guideWords('sql', 'perm', { step, version }, pc, scripts, '', 'blackbox_reader', 'blackbox_reader');
      assert.match(w.script, /GRANT VIEW ANY DATABASE TO \[blackbox_reader\];/);
      assert.match(w.script, version === '2019' ? /GRANT VIEW SERVER STATE TO \[blackbox_reader\];/ : /GRANT VIEW SERVER PERFORMANCE STATE TO \[blackbox_reader\];/);
      assert.doesNotMatch(w.script, /UnravisBlackboxSql|CREATE LOGIN|2019 and older/);
      assert.equal(w.small, undefined, 'the "give these same rights to that login" line is already done by the script');
    }
  }
});

test('FID-24 the 2019 swap is made on the template, never on the filled login', () => {
  for (const login of ['VIEW SERVER PERFORMANCE STATE', 'a VIEW SERVER PERFORMANCE STATE b']) {
    const w = guideWords('sql', 'perm', { step: 1, version: '2019' }, pc, scripts, '', login, login);
    assert.ok(w.script.split('\n').includes('GRANT VIEW ANY DATABASE TO [' + login + '];'), w.script);
    assert.ok(w.script.split('\n').includes('GRANT VIEW SERVER STATE TO [' + login + '];'), w.script);
  }
});

test('FID-24 a hostile login name is never written: the Windows script and its SQL-login line come back', () => {
  for (const login of ['x]; GRANT CONTROL SERVER TO [x', 'a--b', 'a\nb', 'a'.repeat(129), 'abc‮b']) {
    const w = guideWords('sql', 'perm', { step: 1, version: '2022' }, pc, scripts, '', login, login);
    assert.match(w.script, /NT SERVICE\\UnravisBlackboxSql/);
    assert.ok(!w.script.includes(login), 'the hostile name reached the script');
    assert.equal(w.small, GUIDE.sqlOtherLogin);
  }
});

test('FID-24 the Windows login, an unknown login and the "No login" step keep the recorder\'s own script', () => {
  const windows = guideWords('sql', 'perm', { step: 1, version: '2022' }, pc, scripts, '', 'NT SERVICE\\UnravisBlackboxSql', undefined);
  assert.match(windows.script, /CREATE LOGIN \[NT SERVICE\\UnravisBlackboxSql\]/);
  assert.equal(windows.small, GUIDE.sqlOtherLogin);
  const noLogin = guideWords('sql', 'nologin', { step: 1, version: '2022' }, pc, scripts, '', 'blackbox_reader', 'blackbox_reader');
  assert.match(noLogin.script, /NT SERVICE\\UnravisBlackboxSql/);
  // A list answer from before FID-24 has no template: nothing changes.
  const old = guideWords('sql', 'perm', { step: 1, version: '2022' }, pc, { sql: WINDOWS, redis: '', mongo: '' }, '', 'blackbox_reader', 'blackbox_reader');
  assert.match(old.script, /NT SERVICE\\UnravisBlackboxSql/);
});

test('FID-24 a login with a leading space reaches the grant untrimmed through sqlSignInView, so the window refuses it as the recorder does', () => {
  const here = { installed: true, sqlSignInFacts: true, sqlSignIn: 'sql', sqlSignInFrom: 'app', sqlServer: 'sql01' };
  // Typed on this screen, and kept in this app's record: both reach the grant exactly as written.
  for (const [p, session] of [[here, { windows: false, sqlUser: ' admin_x' }], [{ ...here, sqlLogin: ' admin_x' }, undefined]]) {
    const view = sqlSignInView(p, true, session);
    assert.equal(view.grantLogin, ' admin_x');
    assert.equal(sqlGrantForLogin(TEMPLATE, view.grantLogin), undefined);
    const w = guideWords('sql', 'perm', { step: 1, version: '2022' }, pc, scripts, '', view.login, view.grantLogin);
    assert.match(w.script, /NT SERVICE\\UnravisBlackboxSql/);
    assert.doesNotMatch(w.script, /\[admin_x\]/);
    assert.equal(w.small, GUIDE.sqlOtherLogin);
  }
  // Trailing plain spaces are what SQL Server ignores: that login is still granted, by its name.
  const trailing = sqlSignInView(here, true, { windows: false, sqlUser: 'admin_x  ' });
  assert.equal(trailing.login, 'admin_x');
  assert.ok(sqlGrantForLogin(TEMPLATE, trailing.grantLogin).split('\n').includes('GRANT VIEW ANY DATABASE TO [admin_x];'));
  // A login that is only white space names no one, and the app's record is used instead.
  const blank = sqlSignInView({ ...here, sqlLogin: 'blackbox_reader' }, true, { windows: false, sqlUser: '   ' });
  assert.equal(blank.login, 'blackbox_reader');
  assert.equal(blank.grantLogin, 'blackbox_reader');
});

test('FID-24 the admin note of a No-access card carries the same grant as the guide', () => {
  const card = { id: 'sql', title: 'SQL Server', word: BBA_TEXT.noAccess, note: 'The login cannot read the health numbers.', tone: 'bad' };
  const named = noteFor('web', [card], scripts, 'blackbox_reader');
  assert.match(named, /GRANT VIEW SERVER PERFORMANCE STATE TO \[blackbox_reader\];/);
  assert.doesNotMatch(named, /UnravisBlackboxSql/);
  const unknown = noteFor('web', [card], scripts);
  assert.match(unknown, /NT SERVICE\\UnravisBlackboxSql/);
  const hostile = noteFor('web', [card], scripts, 'x]; DROP LOGIN sa; --');
  assert.doesNotMatch(hostile, /DROP LOGIN/);
});

test('FID-24 the approved charts prototype uses the same identifier rule as the window and the recorder', () => {
  const proto = fs.readFileSync(path.join(repo, 'web', 'prototype', 'blackbox-status-charts-PROTOTYPE.html'), 'utf8').replace(/\r\n/g, '\n');
  const line = proto.split('\n').find((l) => l.startsWith('const sqlIdent = '));
  assert.ok(line, 'the prototype has no sqlIdent');
  const protoIdent = new Function('return ' + line.slice('const sqlIdent = '.length).replace(/;\s*$/, ''))();
  for (const c of cases) assert.equal(protoIdent(c.login) || null, c.ident, c.name);
  const tpl = proto.match(/const SQL_LOGIN_TEMPLATE = \[([\s\S]*?)\]\.join/)[1].split('\n').map((l) => l.trim()).filter(Boolean)
    .map((l) => JSON.parse(l.replace(/,$/, '').replace(/^'|'$/g, '"'))).join('\n');
  assert.equal(tpl, TEMPLATE);
});
