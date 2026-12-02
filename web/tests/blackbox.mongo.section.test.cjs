const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxMongo.ts');
const { MONGOC_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');

const EXPECTED = {
  'ok': 'recording',
  'no-credential-needed': 'recording',
  'credential-needed': 'none',
  'auth-refused': 'refused',
  'down': 'down',
  'wide': 'wide',
  'denied': 'denied',
  'not-trusted': 'not-trusted',
  'not-installed': 'not-installed',
  'unknown': 'unknown'
};

test('every server state word maps to its kind', () => {
  for (const [state, kind] of Object.entries(EXPECTED)) assert.equal(m.mongoSectionOf({ mongoState: state }).kind, kind, state);
});

test('an unknown, missing or inherited state word is unknown', () => {
  assert.equal(m.mongoSectionOf({ mongoState: 'weird' }).kind, 'unknown');
  assert.equal(m.mongoSectionOf({ mongoState: 'constructor' }).kind, 'unknown');
  assert.equal(m.mongoSectionOf({}).kind, 'unknown');
  assert.equal(m.mongoSectionOf(undefined).script, '');
});

test('the server sentence is shown as it comes, else the fixed one', () => {
  assert.equal(m.mongoSectionOf({ mongoState: 'down', mongoSay: 'Server words.' }).line, 'Server words.');
  assert.equal(m.mongoSectionOf({ mongoState: 'down' }).line, MONGOC_TEXT.line.down);
  assert.equal(m.mongoSectionOf({ mongoState: 'wide', mongoSay: '' }).line, MONGOC_TEXT.line.wide);
});

test('the chips are the contract words', () => {
  const chip = (s) => m.mongoSectionOf({ mongoState: s }).chip;
  assert.equal(chip('credential-needed'), 'Needs access');
  assert.equal(chip('ok'), 'Recording');
  assert.equal(chip('auth-refused'), 'Password refused');
  assert.equal(chip('down'), 'Cannot reach');
  assert.equal(chip('wide'), 'Too many rights');
});

test('the script is withheld unless the server says to show it', () => {
  const pc = { mongoState: 'credential-needed', mongoAclScript: 'db.createRole()' };
  assert.equal(m.mongoSectionOf(pc).script, '');
  assert.equal(m.mongoSectionOf({ ...pc, mongoShowScript: true }).script, 'db.createRole()');
});

test('which kinds need action, and the saved flag and time', () => {
  const need = ['credential-needed', 'auth-refused', 'denied', 'wide', 'down', 'not-trusted'];
  for (const state of Object.keys(EXPECTED)) assert.equal(m.mongoSectionOf({ mongoState: state }).needsAction, need.includes(state), state);
  const s = m.mongoSectionOf({ mongoState: 'ok', mongoHasCredential: true, mongoLastOK: '2026-12-01T10:00:00Z' }, (x) => 'at ' + x);
  assert.equal(s.hasCredential, true);
  assert.equal(s.lastOK, 'at 2026-12-01T10:00:00Z');
});

test('every kind has chip, button (not-installed has none) and aria', () => {
  for (const kind of new Set(Object.values(EXPECTED))) {
    assert.ok(m.mongoChipFor(kind), kind);
    assert.ok(m.mongoAriaFor(kind, 'MongoDB').includes('MongoDB'), kind);
    if (kind !== 'not-installed') assert.ok(m.mongoButtonFor(kind), kind);
  }
});

test('the body builder never trims the password or the user', () => {
  const b = m.mongoCredentialBody(' localhost:27017 ', ' bob ', '  pw  ', ' ', false);
  assert.deepEqual(b, { address: 'localhost:27017', user: ' bob ', password: '  pw  ' });
  const w = m.mongoCredentialBody('h:1', 'u', 'p', ' admin ', true);
  assert.deepEqual(w, { address: 'h:1', user: 'u', password: 'p', authDb: 'admin', acceptWide: true });
});

test('an address with a sign-in inside is refused', () => {
  assert.equal(m.mongoAddressOk('localhost:27017'), true);
  assert.equal(m.mongoAddressOk('user:pass@localhost:27017'), false);
  assert.equal(m.mongoAddressOk('mongodb://user:pass@localhost'), false); // trufflehog:ignore
  assert.equal(m.mongoAddressOk('@host'), false);
  assert.equal(m.mongoAddressOk(''), false);
  assert.equal(m.mongoAddressOk('a b'), false);
  assert.equal(m.mongoBodyOk('user:pass@h:1', 'u', 'p'), false);
});

test('the body check wants a user and a password', () => {
  assert.equal(m.mongoBodyOk('h:1', 'u', 'p'), true);
  assert.equal(m.mongoBodyOk('h:1', '', 'p'), false);
  assert.equal(m.mongoBodyOk('h:1', 'u', ''), false);
  assert.equal(m.mongoBodyOk('h:1', 'u', 'a'.repeat(257)), false);
  assert.equal(m.mongoBodyOk('h:1', 'u', 'a\nb'), false);
});

test('the copy has no cause, diagnosis or code words', () => {
  const texts = [];
  const walk = (prefix, v) => {
    if (typeof v === 'string') texts.push({ id: prefix, text: v });
    else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) walk(prefix + '.' + k, x);
  };
  walk('mongo', MONGOC_TEXT);
  texts.push({ id: 'aria', text: MONGOC_TEXT.aria('refused', 'MongoDB') }, { id: 'last', text: MONGOC_TEXT.lastGood('today') });
  assert.deepEqual(lintCopy(texts.filter((t) => t.text), []).filter((f) => f.rule === 'causal' || f.rule === 'wording'), []);
  const all = texts.map((t) => t.text).join(' ');
  for (const bad of [/\bJSON\b/, /\bACL\b/, /\bRESP\b/, /endpoint/i, /\bAPI\b/, /\bHTTP\b/, /status code/i, /leak|starve|saturate/i]) assert.ok(!bad.test(all), String(bad));
});
