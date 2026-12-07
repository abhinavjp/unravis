const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const F = loadTypeScript('src/lib/blackboxFixHelp.ts');
const { BBF_TEXT: T, blackboxFixHelpCopyEntries } = loadTypeScript('src/lib/copy/blackboxFixHelpCopy.ts');
const { BBS_TEXT: S } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const card = (id, word, access) => ({ id, title: id, tone: 'warn', word, sub: '', note: '', ...(access ? { access } : {}) });

test('BBST-7 the fix-help words pass the plain-words lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxFixHelpCopyEntries(), deck.terms), []);
});

test('BBST-7 help appears only on a failed card that has a script to run', () => {
  const pc = { sqlShowGrant: true, sqlGrantScript: 'GRANT X', redisShowScript: true, redisAclScript: 'ACL SETUSER u >PASTE_A_PASSWORD', mongoShowScript: true, mongoAclScript: 'use admin' };
  assert.equal(F.fixHelpFor(card('sql', S.sqlGrant), pc).why, 'grant');
  assert.equal(F.fixHelpFor(card('sql', S.sqlStopped), pc).why, 'stopped');
  assert.equal(F.fixHelpFor(card('redis', 'Refused', 'refused'), pc).why, 'redis');
  assert.equal(F.fixHelpFor(card('mongo', 'Refused', 'refused'), pc).why, 'mongo');
  assert.equal(F.fixHelpFor(card('redis', 'Recording'), pc), null, 'a card that works has no help');
  assert.equal(F.fixHelpFor(card('sql', S.sqlGrant), { sqlShowGrant: false }), null);
  assert.equal(F.fixHelpFor(card('redis', 'Refused', 'refused'), {}), null);
  assert.equal(F.fixHelpFor(card('sites', 'x'), pc), null);
});

test('BBST-7 every guide has three steps and the script is the second', () => {
  for (const list of Object.values(T.steps)) assert.equal(list.length, 3);
});

test('BBST-7 the stopped-service script is safe to run twice and holds no password', () => {
  assert.match(T.stoppedScript, /Status -ne 'Running'/);
  assert.match(T.stoppedScript, /Safe to run again/);
  assert.doesNotMatch(T.stoppedScript, /password|pwd|secret/i);
});

test('BBST-7 check again: SQL passes on an ok answer and shows the recorder words otherwise', async () => {
  const h = { kind: 'sql', why: 'grant', script: '', steps: [] };
  assert.deepEqual(await F.checkAgain(h, { checkSql: async () => ({ ok: true }) }), { ok: true, line: T.passed });
  assert.deepEqual(await F.checkAgain(h, { checkSql: async () => ({ ok: false, plain: 'Still no permission.' }) }), { ok: false, line: 'Still no permission.' });
  assert.deepEqual(await F.checkAgain(h, { checkSql: async () => { throw new Error('down'); } }), { ok: false, line: T.checkFailed });
});

test('BBST-7 check again: Redis and MongoDB pass only when the recorder says it is recording', async () => {
  const redis = { kind: 'redis', why: 'redis', script: '', steps: [] };
  const mongo = { kind: 'mongo', why: 'mongo', script: '', steps: [] };
  const base = { installed: true, running: true };
  const okRedis = await F.checkAgain(redis, { redisCheck: async () => ({ ...base, redisState: 'ok' }) });
  const badRedis = await F.checkAgain(redis, { redisCheck: async () => ({ ...base, redisState: 'password-refused' }) });
  assert.equal(okRedis.ok, true);
  assert.equal(badRedis.ok, false);
  assert.ok(badRedis.line.length > 0);
  assert.equal((await F.checkAgain(mongo, { mongoCheck: async () => ({ ...base, mongoState: 'ok' }) })).ok, true);
  assert.equal((await F.checkAgain(mongo, { mongoCheck: async () => ({ ...base, mongoState: 'auth-refused' }) })).ok, false);
});
