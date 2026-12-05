const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { techCards } = loadTypeScript('src/lib/blackboxStatus.ts');
const { BBS_TEXT, blackboxStatusCopyEntries } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { BB_REFUSAL } = loadTypeScript('src/lib/copy/blackboxCopy.ts');
const { REDISC_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const item = (thisPc = true) => ({ id: 'a', name: 'web-a', thisPc });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, settings: { name: 'web-a', targets: [], redis: { profile: 'deep', port: 6380 } }, ...extra });
const card = (p, it = item()) => techCards(it, p, when).find((c) => c.id === 'redis');

const CASES = [
  ['ok', 'recording', 'good', 'Manage'],
  ['no-password-needed', 'recording', 'good', 'Manage'],
  ['password-needed', 'none', 'warn', 'Connect'],
  ['password-refused', 'refused', 'warn', 'Fix sign-in'],
  ['down', 'down', 'warn', 'Check again'],
  ['not-trusted', 'notTrusted', 'warn', 'Check again'],
  ['denied', 'denied', 'warn', 'Fix sign-in'],
  ['too-old-for-user', 'old', 'warn', 'Review'],
  ['not-installed', 'notInstalled', 'idle', undefined],
  ['something-new', 'unknown', 'idle', undefined]
];

for (const [state, key, tone, label] of CASES) {
  test('Redis card for state ' + state, () => {
    const c = card(pc({ redisState: state }));
    assert.equal(c.word, REDISC_TEXT.chip[key]);
    assert.equal(c.tone, tone);
    assert.equal(c.sub, 'Port 6380, Deep set');
    assert.equal(c.note, REDISC_TEXT.line[key]);
    assert.deepEqual(c.action, label === undefined ? undefined : { label });
  });
}

test('the server sentence and the last good read are shown, formatted by the callback', () => {
  const c = card(pc({ redisState: 'ok', redisSay: 'Redis answered.', redisLastOK: '2026-11-27T09:00:00Z' }));
  assert.equal(c.note, 'Redis answered.');
  assert.equal(c.sub, 'Port 6380, Deep set · Last good read at 2026-11-27T09:00:00Z');
});

test('collector off keeps the switched-off card with no action', () => {
  const p = pc({ redisState: 'ok', settings: { name: 'web-a', redis: {}, collectors: { 'redis.info': { on: false } } } });
  const c = card(p);
  assert.equal(c.word, 'Switched off'); assert.equal(c.action, undefined);
});

test('no redisState, or a Blackbox on another server, keeps the old card', () => {
  const c = card(pc());
  assert.equal(c.word, 'Set to record'); assert.equal(c.tone, 'idle'); assert.equal(c.note, BBS_TEXT.redisNote); assert.equal(c.action, undefined);
  // BBFLOW-8: another server shows the card too, but never this PC's state: "Not known from here" and how to set it up.
  const r = card(pc({ redisState: 'ok' }), item(false));
  assert.equal(r.word, 'Not known from here'); assert.equal(r.tone, 'idle'); assert.equal(r.action, undefined); assert.equal(r.help, 'redis');
});

test('a recorder that reports Redis shows the card even when its settings hold no Redis block, and claims no port when the settings were unread', () => {
  const noBlock = pc({ redisState: 'ok', settings: { name: 'web-a', targets: [] } });
  const c = card(noBlock);
  assert.equal(c.word, 'Recording'); assert.equal(c.sub, 'Port 6379, Standard set'); assert.equal(c.change, 'redis');
  const unread = card(pc({ redisState: 'ok', settings: undefined }));
  assert.equal(unread.sub, ''); assert.equal(unread.change, undefined, 'Change needs the settings');
  // Nothing reported and no block: no card, as before.
  assert.equal(card(pc({ settings: { name: 'web-a', targets: [] } })), undefined);
  assert.equal(card(pc({ redisState: 'unknown', settings: { name: 'web-a', targets: [] } })), undefined);
});

test('the new copy passes the copy lint', () => {
  const entries = blackboxStatusCopyEntries();
  assert.ok(entries.some((e) => e.id === 'status.redisLastOk'));
  entries.push({ id: 'refusal.redis-needs-keeper', text: BB_REFUSAL['redis-needs-keeper'] }, { id: 'refusal.redis-password-invalid', text: BB_REFUSAL['redis-password-invalid'] });
  assert.equal(BB_REFUSAL['redis-password-invalid'], 'That password cannot be saved. Use 1 to 256 characters with no control characters.');
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
});

test('the Redis detail renders the action when available and the panel mounts the popup', () => {
  const cards = read('src', 'components', 'BlackboxStatusDetail.svelte');
  assert.match(cards, /onRedis: \(opener: HTMLElement\) => void/);
  assert.match(cards, /\{#if c\.action && onRedis && c\.id === 'redis'\}/);
  assert.match(cards, /data-card-action="redis"/);
  assert.match(cards, /onRedis\(e\.currentTarget\)/);
  const panel = read('src', 'components', 'BlackboxPanel.svelte');
  assert.match(panel, /import RedisConnect from '\.\/BlackboxRedisConnect\.svelte'/);
  assert.match(panel, /<StatusDetail[\s\S]*?onRedis=\{\(el\) => \{ redisOpener = el; redisFix = false; redisOpen = true; \}\}/);
  assert.match(panel, /<RedisConnect \{thisPc\} open=\{redisOpen\}/);
  assert.match(panel, /redisOpener\?\.focus\(\)/);
});
