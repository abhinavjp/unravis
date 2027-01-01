const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// After an update restart the old page asks the app "are you back" without ever sending its real token (a program that took the free port
// must not get it). The proofs match internal/sessionproof (Go) byte for byte: the vectors below are the same ones its test fixes.

const TOKEN = 'session-token-0123456789abcdef012345';
const SECRET = 'return-proof-secret-0123456789abcdef';
const NONCE = '00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff';
const SALT = 'ffeeddccbbaa99887766554433221100ffeeddccbbaa99887766554433221100';
const CLIENT_PROOF = '0f02f12d280c2c432d64155dfb8ced94b3940dd495262d42f37835c73a4bd0e8';
const SAME_PROOF = '5d854e4e85d5fec7fd67913a9896330a8e7121311502a9eaa9ecda104e584745';
const SERVER_PROOF = 'fef532b690ee2db1a22448951792f6213072f491c2e3e51212b497144ee3deb1';
const CODE = 'e3348fb4903809e348018d5a4ef382a20d441fd0284225d85f9e4762bc23663d';

const proofs = loadTypeScript('src/lib/returnProof.ts');

test('the return proofs equal the Go ones for the fixed vectors, and the client and server proofs differ', async () => {
  assert.equal(await proofs.returnClientProof(SECRET, '51234', NONCE), CLIENT_PROOF);
  assert.equal(await proofs.returnServerProof(SECRET, '51234', NONCE, '', ''), SAME_PROOF);
  assert.equal(await proofs.returnServerProof(SECRET, '51234', NONCE, SALT, '49999'), SERVER_PROOF);
  assert.equal(await proofs.returnLaunchCode(SECRET, '51234', NONCE, SALT), CODE);
  assert.notEqual(await proofs.returnClientProof(SECRET, '51235', NONCE), CLIENT_PROOF, 'the port is part of the proof');
});

test('a fresh nonce is 64 hex characters and never repeats', () => {
  const a = proofs.newReturnNonce();
  const b = proofs.newReturnNonce();
  assert.match(a, /^[0-9a-f]{64}$/);
  assert.notEqual(a, b);
});

test('sameProof refuses anything that is not the exact proof', () => {
  assert.equal(proofs.sameProof(SERVER_PROOF, SERVER_PROOF), true);
  assert.equal(proofs.sameProof(SERVER_PROOF.slice(1), SERVER_PROOF), false);
  assert.equal(proofs.sameProof(undefined, SERVER_PROOF), false);
  assert.equal(proofs.sameProof(1, SERVER_PROOF), false);
  assert.equal(proofs.sameProof(SERVER_PROOF.slice(0, -1) + (SERVER_PROOF.endsWith('0') ? '1' : '0'), SERVER_PROOF), false);
});

// The page against a fake peer at its address. The api module reads the token from sessionStorage when it loads.
const store = new Map([['unravis.session', TOKEN]]);
global.sessionStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
global.location = { hash: '', pathname: '/', search: '', port: '51234' };
global.window = { location: global.location, addEventListener() {}, removeEventListener() {} };
global.document = { visibilityState: 'visible', hasFocus: () => true, addEventListener() {}, removeEventListener() {} };
global.history = { state: null, replaceState: () => {} };
const core = loadTypeScript('src/lib/livenessCore.ts');

/** A peer at the old address. `answer(sent)` returns the fetch Response for what the page sent. */
function peer(answer) {
  const seen = [];
  global.fetch = async (url, init) => { seen.push({ url, init }); return answer(JSON.parse(init.body), init); };
  return seen;
}
const reply = (status, body) => ({ status, ok: status >= 200 && status < 300, json: async () => body });

/** A page that heard the update was launched, as the app said it. */
async function launchedPage(secret = SECRET, state = 'launched') {
  core.resetLiveness(); // the secret is kept there: a test starts with none
  store.set('unravis.session', TOKEN);
  const page = loadTypeScript('src/lib/api.ts', {});
  global.fetch = async () => reply(200, { status: 'available', current: '1', latest: '2', url: '', install: { state, version: '2' }, returnSecret: secret });
  const heard = await page.api.updateInstall('');
  assert.equal('returnSecret' in heard, false, 'the screens never see the secret');
  return page;
}

test('the "is it back" call carries neither the session token nor the secret, only a nonce and a proof', async () => {
  const page = await launchedPage();
  const seen = peer(async () => reply(401, {}));
  assert.equal(await page.api.probeReturn(), 'refused');
  assert.equal(seen.length, 1);
  const { init } = seen[0];
  const sent = JSON.stringify(init.headers) + init.body;
  assert.equal(sent.includes(TOKEN) || sent.includes(SECRET), false);
  assert.equal(Object.keys(init.headers).some((k) => k.toLowerCase() === 'x-audit-token'), false);
  assert.equal(init.method, 'POST');
  const body = JSON.parse(init.body);
  assert.deepEqual(Object.keys(body).sort(), ['nonce', 'proof']);
  assert.match(body.nonce, /^[0-9a-f]{64}$/);
  assert.equal(body.proof, await proofs.returnClientProof(SECRET, '51234', body.nonce));
});

test('a program that took the free port is not the app, even when it knows the session token, and the page forgets the token', async () => {
  for (const forge of [
    async () => ({ proof: 'f'.repeat(64) }),
    async (sent) => ({ proof: sent.proof }),
    async (sent) => ({ proof: await proofs.returnServerProof(TOKEN, '51234', sent.nonce, SALT, '49999'), salt: SALT, port: 49999 }),
    async (sent) => ({ proof: await proofs.returnServerProof(SECRET, '51234', sent.nonce, '', ''), salt: SALT, port: 49999 }), // the salt was added on the way
    async (sent) => ({ proof: await proofs.returnServerProof(SECRET, '51234', sent.nonce, SALT, '49999') }), // the salt was taken out on the way
    async (sent) => ({ proof: await proofs.returnServerProof(SECRET, '51234', sent.nonce, SALT, '49999'), salt: SALT, port: 51234 }), // the page was sent elsewhere
    async () => ({ proof: SERVER_PROOF, salt: SALT, port: 49999 }), // an answer to an older nonce
  ]) {
    const page = await launchedPage();
    peer(async (sent) => reply(200, await forge(sent)));
    assert.equal(await page.api.probeReturn(), 'refused');
    assert.equal(page.hasSessionToken(), false);
  }
});

test('the copy that launched the update is "back"; the copy that started after it gives a one-time link worked out on this side', async () => {
  const page = await launchedPage();
  peer(async (sent) => reply(200, { proof: await proofs.returnServerProof(SECRET, '51234', sent.nonce, '', '') }));
  assert.equal(await page.api.probeReturn(), 'back');
  let nonce = '';
  peer(async (sent) => { nonce = sent.nonce; return reply(200, { proof: await proofs.returnServerProof(SECRET, '51234', sent.nonce, SALT, '49999'), salt: SALT, port: 49999 }); });
  const answer = await page.api.probeReturn();
  assert.deepEqual({ ...answer }, { open: 'http://127.0.0.1:49999/launch?c=' + (await proofs.returnLaunchCode(SECRET, '51234', nonce, SALT)) });
});

test('a page that never got the secret (an idle or second tab) asks nobody and is refused; only a launched reply gives it', async () => {
  const page = await launchedPage(SECRET, 'ready');
  const seen = peer(async () => reply(200, {}));
  assert.equal(await page.api.probeReturn(), 'refused');
  assert.equal(seen.length, 0);
});

test('the first secret stays: an answer that comes later cannot replace it', async () => {
  const page = await launchedPage();
  global.fetch = async () => reply(200, { status: 'available', install: { state: 'launched' }, returnSecret: 'chosen-by-a-program-on-the-port-0123456' });
  await page.api.updateStatus('');
  const seen = peer(async () => reply(503, {}));
  await page.api.probeReturn();
  const body = JSON.parse(seen[0].init.body);
  assert.equal(body.proof, await proofs.returnClientProof(SECRET, '51234', body.nonce));
});

test('while the page holds its session, no call carries the token, and a call fails as unreachable', async () => {
  store.set('unravis.session', TOKEN);
  const fresh = loadTypeScript('src/lib/api.ts', {});
  const live = loadTypeScript('src/lib/livenessCore.ts');
  let calls = 0;
  global.fetch = async () => { calls += 1; return reply(200, {}); };
  live.holdSession(true);
  try {
    assert.equal(fresh.readSessionToken(), '');
    await assert.rejects(fresh.api.updateStatus(''));
    assert.equal(calls, 0, 'nothing leaves the page while it holds');
  } finally { live.holdSession(false); core.resetLiveness(); }
});
