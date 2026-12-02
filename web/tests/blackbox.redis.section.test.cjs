const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxRedis.ts');
const { REDISC_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisCopy.ts');

const EXPECTED = {
  'ok': 'recording',
  'no-password-needed': 'recording',
  'password-needed': 'none',
  'password-refused': 'refused',
  'down': 'down',
  'too-old-for-user': 'old',
  'denied': 'denied',
  'not-trusted': 'not-trusted',
  'not-installed': 'not-installed',
  'unknown': 'unknown'
};

test('every state word maps to its kind', () => {
  for (const [state, kind] of Object.entries(EXPECTED)) assert.equal(m.redisSectionOf({ redisState: state }).kind, kind, state);
});

test('an unknown, missing or inherited state word is unknown', () => {
  assert.equal(m.redisSectionOf({ redisState: 'weird' }).kind, 'unknown');
  assert.equal(m.redisSectionOf({ redisState: 'constructor' }).kind, 'unknown');
  assert.equal(m.redisSectionOf({}).kind, 'unknown');
  assert.equal(m.redisSectionOf(undefined).kind, 'unknown');
  assert.equal(m.redisSectionOf(undefined).script, '');
});

test('the server sentence is shown as it comes, else the fixed one', () => {
  assert.equal(m.redisSectionOf({ redisState: 'down', redisSay: 'Server words.' }).line, 'Server words.');
  assert.equal(m.redisSectionOf({ redisState: 'down' }).line, REDISC_TEXT.down);
  assert.equal(m.redisSectionOf({ redisState: 'down', redisSay: '' }).line, REDISC_TEXT.down);
  assert.equal(m.redisSectionOf({ redisState: 'password-needed' }).line, REDISC_TEXT.noUser);
  assert.equal(m.redisSectionOf({ redisState: 'password-refused' }).line, REDISC_TEXT.refused);
});

test('the script is withheld unless the server says to show it', () => {
  const pc = { redisState: 'password-needed', redisAclScript: 'ACL SETUSER x' };
  assert.equal(m.redisSectionOf(pc).script, '');
  assert.equal(m.redisSectionOf({ ...pc, redisShowScript: false }).script, '');
  const shown = m.redisSectionOf({ ...pc, redisShowScript: true });
  assert.equal(shown.script, 'ACL SETUSER x');
  assert.equal(shown.showScript, true);
  assert.equal(m.redisSectionOf({ redisShowScript: true }).script, '');
});

test('the user step is absent for old Redis', () => {
  assert.equal(m.redisSectionOf({ redisState: 'too-old-for-user' }).hasUserStep, false);
  assert.equal(m.redisSectionOf({ redisState: 'password-needed', redisAclPossible: false }).hasUserStep, false);
  assert.equal(m.redisSectionOf({ redisState: 'password-needed', redisAclPossible: true }).hasUserStep, true);
  assert.equal(m.redisSectionOf({ redisState: 'password-needed' }).hasUserStep, true);
});

test('which kinds need action, and the saved flag and time', () => {
  const need = ['password-needed', 'password-refused', 'denied', 'too-old-for-user', 'down', 'not-trusted'];
  for (const state of Object.keys(EXPECTED)) assert.equal(m.redisSectionOf({ redisState: state }).needsAction, need.includes(state), state);
  const s = m.redisSectionOf({ redisState: 'ok', redisHasCredential: true, redisLastOK: '2026-12-01T10:00:00Z' }, (x) => 'at ' + x);
  assert.equal(s.hasCredential, true);
  assert.equal(s.lastOK, 'at 2026-12-01T10:00:00Z');
  assert.equal(m.redisSectionOf({ redisState: 'ok' }).hasCredential, false);
});
