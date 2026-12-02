const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const m = loadTypeScript('src/lib/blackboxRedis.ts');
const bb = loadTypeScript('src/lib/blackbox.ts');

test('redisBodyOk follows the server rules', () => {
  assert.equal(m.redisBodyOk('', 'secret'), true);
  assert.equal(m.redisBodyOk('', ''), false, 'empty password');
  assert.equal(m.redisBodyOk('', 'a'.repeat(256)), true);
  assert.equal(m.redisBodyOk('', 'a'.repeat(257)), false, '257 bytes');
  assert.equal(m.redisBodyOk('', 'é'.repeat(129)), false, 'bytes, not characters');
  assert.equal(m.redisBodyOk('', 'a\nb'), false, 'line break');
  assert.equal(m.redisBodyOk('', 'a\u007fb'), false);
  assert.equal(m.redisBodyOk('', 'two words'), true, 'a space is fine in a password');
  assert.equal(m.redisBodyOk('bad user', 'secret'), false, 'space in the user');
  assert.equal(m.redisBodyOk('u\tx', 'secret'), false);
  assert.equal(m.redisBodyOk('u'.repeat(64), 'secret'), true);
  assert.equal(m.redisBodyOk('u'.repeat(65), 'secret'), false);
});

test('redisCredentialBody omits an empty user and never trims the password', () => {
  assert.deepEqual(m.redisCredentialBody('', 'pw'), { password: 'pw' });
  assert.deepEqual(m.redisCredentialBody('   ', 'pw'), { password: 'pw' });
  assert.ok(!('user' in m.redisCredentialBody('', 'pw')));
  assert.deepEqual(m.redisCredentialBody(' unravis ', ' pw '), { user: 'unravis', password: ' pw ' });
});

async function capture(run) {
  const realFetch = globalThis.fetch;
  const hadStorage = Object.prototype.hasOwnProperty.call(globalThis, 'sessionStorage');
  const oldStorage = globalThis.sessionStorage;
  globalThis.sessionStorage = { getItem: () => 'test-token', setItem() {}, removeItem() {} };
  const calls = [];
  const logged = [];
  const realLog = console.log, realError = console.error, realWarn = console.warn;
  console.log = console.error = console.warn = (...a) => logged.push(a.join(' '));
  globalThis.fetch = async (url, init = {}) => {
    calls.push({ url: String(url), method: init.method, headers: new Headers(init.headers), body: init.body });
    return new Response(JSON.stringify({ ok: true }), { headers: { 'Content-Type': 'application/json' } });
  };
  try {
    await run();
  } finally {
    globalThis.fetch = realFetch;
    console.log = realLog; console.error = realError; console.warn = realWarn;
    if (hadStorage) globalThis.sessionStorage = oldStorage;
    else delete globalThis.sessionStorage;
  }
  return { calls, logged };
}

test('the three Redis calls use the exact routes', async () => {
  const secret = 'hunter2-unique-secret';
  const { calls, logged } = await capture(async () => {
    await bb.blackboxApi.redisCheck();
    await bb.blackboxApi.redisCredential({ user: 'unravis', password: secret });
    await bb.blackboxApi.redisClearCredential();
  });
  assert.equal(calls.length, 3);
  assert.deepEqual(calls.map((c) => [c.method, c.url]), [
    ['POST', '/api/blackbox/this-pc/redis/check'],
    ['POST', '/api/blackbox/this-pc/redis/credential'],
    ['POST', '/api/blackbox/this-pc/redis/credential/clear']
  ]);
  assert.equal(calls[0].body, '{}');
  assert.deepEqual(JSON.parse(calls[1].body), { user: 'unravis', password: secret });
  assert.equal(calls[2].body, '{}');
  assert.equal(calls[1].headers.get('X-Audit-Token'), 'test-token');
  // The body is the only place the secret appears: not in a URL, a header or a log line.
  for (const c of calls) {
    assert.ok(!c.url.includes(secret));
    assert.ok(![...c.headers.values()].some((v) => v.includes(secret)));
  }
  assert.ok(!logged.some((l) => l.includes(secret)));
  assert.ok(!calls[0].body.includes(secret) && !calls[2].body.includes(secret));
});
