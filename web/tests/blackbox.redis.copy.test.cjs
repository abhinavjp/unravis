const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxRedis.ts');
const { REDISC_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');

const KINDS = ['recording', 'none', 'refused', 'down', 'old', 'denied', 'not-trusted', 'not-installed', 'unknown'];

function flatten(o, id, out = []) {
  for (const [k, v] of Object.entries(o)) {
    const at = id + '.' + k;
    if (typeof v === 'string') out.push({ id: at, text: v });
    else if (typeof v === 'function') out.push({ id: at, text: ['recording', 'none', 'refused', 'down', 'old', 'denied', 'notTrusted', 'notInstalled', 'unknown'].map((x) => String(v(x, 'Redis'))).join(' ') });
    else if (Array.isArray(v)) v.forEach((s, i) => out.push({ id: at + '.' + i, text: s }));
    else if (v && typeof v === 'object') flatten(v, at, out);
  }
  return out;
}

test('the Redis words pass the copy checks', () => {
  const texts = flatten(REDISC_TEXT, 'redisc').filter((t) => t.text !== '');
  const hit = (t) => t.text;
  assert.ok(texts.length > 40);
  assert.deepEqual(lintCopy(texts, []).filter((f) => f.rule === 'causal' || f.rule === 'wording'), []);
  // lastGood takes a time, not a kind: lint its own sentence too.
  assert.deepEqual(lintCopy([{ id: 'lastGood', text: REDISC_TEXT.lastGood('2026-12-01 10:00 UTC') }], []).filter((f) => f.rule === 'causal' || f.rule === 'wording'), []);
  assert.equal(texts.map(hit).length, texts.length);
});

test('no screen string holds a code word', () => {
  const all = flatten(REDISC_TEXT, 'redisc').map((t) => t.text).join('\n') + REDISC_TEXT.lastGood('x');
  assert.doesNotMatch(all, /\b(json|acl|resp|endpoint|http|api)\b/i);
});

test('every kind has a chip, a line, an aria text and a button', () => {
  for (const kind of KINDS) {
    assert.ok(m.redisChipFor(kind), kind + ' chip');
    assert.ok(m.redisAriaFor(kind, 'Redis'), kind + ' aria');
    const state = { recording: 'ok', none: 'password-needed', refused: 'password-refused', old: 'too-old-for-user' }[kind] ?? kind;
    const section = m.redisSectionOf({ redisState: state });
    assert.equal(section.kind, kind);
    assert.ok(section.line, kind + ' line');
    if (kind === 'not-installed') assert.equal(m.redisButtonFor(kind), '');
    else assert.ok(m.redisButtonFor(kind), kind + ' button');
  }
});

test('the approved chip, button and aria words', () => {
  assert.equal(m.redisChipFor('recording'), 'Recording');
  assert.equal(m.redisChipFor('not-trusted'), 'Another program uses the port');
  assert.equal(m.redisButtonFor('refused'), 'Fix sign-in');
  assert.equal(m.redisAriaFor('none', 'Redis'), 'Connect Redis');
  assert.equal(m.redisAriaFor('recording', 'Redis'), 'Manage Redis');
  assert.equal(m.redisAriaFor('refused', 'Redis'), 'Fix sign-in for Redis');
  assert.equal(m.redisAriaFor('down', 'Redis'), 'Check Redis again');
});
