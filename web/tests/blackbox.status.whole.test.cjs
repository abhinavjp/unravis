const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const W = loadTypeScript('src/lib/blackboxWhole.ts');
const { blackboxWholeCopyEntries, BBW_TEXT: T } = loadTypeScript('src/lib/copy/blackboxWholeCopy.ts');
const { BBS_TEXT: S } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('BBCK-11 the whole-connection words pass the plain-words lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxWholeCopyEntries(), deck.terms), []);
});

test('BBCK-11 the SQL server name is shape-checked: empty, script and link are refused, names and instances pass', () => {
  assert.equal(W.sqlServerProblem(''), T.typeServer);
  assert.equal(W.sqlServerProblem('x; drop table a'), T.serverIsScript);
  assert.equal(W.sqlServerProblem('https://sql01'), T.serverIsLink);
  assert.equal(W.sqlServerProblem('sql01\\SQLEXPRESS'), '');
  assert.equal(W.sqlServerProblem('192.168.4.2,1655'), '');
  assert.equal(W.sqlServerProblem('bad name!'), T.serverBad);
});

test('BBCK-11 the MongoDB address is shape-checked and a sign-in inside it is refused', () => {
  assert.equal(W.mongoAddressProblem(''), T.typeAddress);
  assert.equal(W.mongoAddressProblem('a; b'), T.addressIsScript);
  assert.equal(W.mongoAddressProblem('mongodb://user:pw@host:27017'), T.addressBad);
  assert.equal(W.mongoAddressProblem('mongodb://host:27017'), '');
  assert.equal(W.mongoAddressProblem('host:27017'), '');
});

test('BBCK-11 the port is a whole number from 1 to 65535', () => {
  for (const p of ['', '0', '65536', 'abc', '6379.5']) assert.equal(W.portProblem(p), T.portBad, p);
  for (const p of ['1', '6379', '65535']) assert.equal(W.portProblem(p), '', p);
});

test('BBCK-11 G4: a refused card cannot be re-saved with a blank password, and a user needs a password', () => {
  const refused = { refused: true, picked: false };
  const fresh = { refused: false, picked: false };
  assert.equal(W.validateRedis({ port: '6379', user: '', password: '', hasSavedPassword: true }, refused).message, T.stillRefused('Redis'));
  assert.equal(W.validateRedis({ port: '6379', user: 'app', password: '', hasSavedPassword: false }, fresh).message, T.userNoPassword);
  assert.equal(W.validateRedis({ port: '6379', user: '', password: '', hasSavedPassword: false }, fresh), null);
  assert.equal(W.validateRedis({ port: '6379', user: '', password: 'x', hasSavedPassword: false }, refused), null);
  assert.equal(W.validateMongo({ address: 'host:27017', user: '', password: '' }, refused).message, T.stillRefused('MongoDB'));
  assert.equal(W.validateMongo({ address: 'host:27017', user: 'u', password: '' }, fresh).message, T.userNoPassword);
  assert.equal(W.validateMongo({ address: 'host:27017', user: 'u', password: 'p' }, fresh), null);
  assert.equal(W.validateRedis({ port: '6379', user: '', password: 'x'.repeat(121), hasSavedPassword: false }, fresh).message, T.tooLong);
});

test('BBST-4 SQL: Windows needs no login; a login needs a user and a password (typed or saved)', () => {
  assert.equal(W.validateSql({ server: 'db1', windows: true, user: '', password: '', hasSavedPassword: false }), null);
  assert.equal(W.validateSql({ server: 'db1', windows: false, user: '', password: 'p', hasSavedPassword: false }).message, T.typeUser);
  assert.equal(W.validateSql({ server: 'db1', windows: false, user: 'u', password: '', hasSavedPassword: false }).message, T.typePassword);
  assert.equal(W.validateSql({ server: 'db1', windows: false, user: 'u', password: '', hasSavedPassword: true }), null);
});

test('BBST-4 answers become four outcomes: a rejected sign-in blocks, unreachable offers Save anyway', () => {
  const a = (ok, reasonCode) => ({ ok, kind: 'redis', reasonCode, plain: 'words', nextStep: '', tookMs: 1 });
  assert.equal(W.outcomeOfAnswer(a(true, 'ok')).r, 'ok');
  assert.equal(W.outcomeOfAnswer(a(false, 'login_refused')).r, 'rejected');
  assert.equal(W.outcomeOfAnswer(a(false, 'cannot_reach')).r, 'unreachable');
  assert.equal(W.outcomeOfAnswer(a(false, 'timeout')).r, 'unreachable');
  assert.equal(W.outcomeOfAnswer(a(false, 'permission_missing')).r, 'noaccess');
  assert.equal(W.outcomeOfSqlFailure('network', 'm').r, 'unreachable');
  assert.equal(W.outcomeOfSqlFailure('timeout', 'm').r, 'unreachable');
  for (const c of ['login', 'database', 'certificate', 'tls', 'windows', 'failed', undefined]) assert.equal(W.outcomeOfSqlFailure(c, 'm').r, 'rejected', String(c));
});

test('BBCK-11 the banner is Fixed, Saved or "Saved, but still no access"', () => {
  assert.equal(W.bannerText(W.bannerKindOf({ r: 'ok' }, true)), T.bannerFixed);
  assert.equal(W.bannerText(W.bannerKindOf({ r: 'ok' }, false)), T.bannerSaved);
  assert.equal(W.bannerText(W.bannerKindOf({ r: 'unreachable', why: '' }, true)), T.bannerSaved);
  assert.equal(W.bannerText(W.bannerKindOf({ r: 'noaccess', why: '' }, true)), T.bannerStillNoAccess);
  assert.equal(W.nextLine('noaccess', false, false), T.nextAccess);
  assert.equal(W.nextLine('saved', true, false), T.nextUntested);
  assert.ok(W.nextLine('saved', false, true).includes(T.nextFirst));
  assert.ok(W.nextLine('saved', false, false).includes(T.nextChange));
});

test('BBCK-10 a password is never in the tried line', () => {
  const t = W.triedText('127.0.0.1:6379', 'app', true);
  assert.ok(t.includes('app') && t.includes(T.triedTyped));
  assert.ok(W.triedText('x:1', '', false).includes(T.triedNone));
});

test('BBCK-11 only a failed database card of a database offers the whole connection', () => {
  const c = (id, over = {}) => ({ id, title: id, tone: 'warn', word: '', sub: '', note: '', ...over });
  assert.ok(W.offersWhole(c('redis', { access: 'refused' })));
  assert.ok(W.offersWhole(c('mongo', { access: 'down' })));
  assert.ok(!W.offersWhole(c('redis', { tone: 'good' })));
  assert.ok(W.offersWhole(c('sql', { word: S.sqlGrant })));
  assert.ok(W.offersWhole(c('sql', { word: S.sqlTurnedOff, tone: 'bad' })));
  assert.ok(!W.offersWhole(c('sql', { word: S.sqlOn, tone: 'good' })));
  assert.ok(!W.offersWhole(c('disk')));
});

test('BBCK-11 the note for the admin names the server and the problems and carries no password', () => {
  const n = W.adminNote('web-b', [{ title: 'Redis', note: 'refused the saved login' }]);
  assert.ok(n.includes('web-b') && n.includes('Redis: refused the saved login') && !/localhost|127\.0\.0\.1/.test(n));
});

test('BBC-12 BBC-14 the this-PC rule: fixed names, the server’s own names, and the host part of a typed SQL server', () => {
  const own = ['web-a', '192.168.4.2'];
  for (const h of ['localhost', '.', '(local)', '127.0.0.1', 'web-a', 'WEB-A', '192.168.4.2']) assert.equal(W.isThisPcHost(h, own), true, h);
  for (const h of ['', 'sql01', '10.1.1.1']) assert.equal(W.isThisPcHost(h, own), false, h);
  assert.equal(W.sqlHostOf(' tcp:web-a\\SQLEXPRESS,1433 '), 'web-a');
  assert.equal(W.sqlHostOf('(local)\\X'), '(local)');
  assert.equal(W.isThisPcServer('web-a,1433', own), true);
  assert.equal(W.isThisPcServer('sql01,1433', own), false);
});
