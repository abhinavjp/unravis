const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// After an update restart the old page asks the app "are you back" without ever sending its real token (a program that took the free port
// must not get it). The proofs match internal/sessionproof (Go) byte for byte: the vectors below are the same ones its test fixes.

const TOKEN = 'return-proof-token-0123456789abcdef';
const NONCE = '00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff';
const CLIENT_PROOF = '1cf55c14c8f2831b324deb2a1a1959307f51c4910ba5bcbaa53bb4fe97dbe828';
const SERVER_PROOF = '9cc6df610899e75911670288c82cff035194bb6785d58fa6ee7fae0bd3a145b5';

const proofs = loadTypeScript('src/lib/returnProof.ts');

test('the return proofs equal the Go ones for the fixed vectors, and the client and server proofs differ', async () => {
  assert.equal(await proofs.returnClientProof(TOKEN, '51234', NONCE), CLIENT_PROOF);
  assert.equal(await proofs.returnServerProof(TOKEN, '51234', NONCE), SERVER_PROOF);
  assert.notEqual(await proofs.returnClientProof(TOKEN, '51235', NONCE), CLIENT_PROOF, 'the port is part of the proof');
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
const api = loadTypeScript('src/lib/api.ts');
const core = loadTypeScript('src/lib/livenessCore.ts');

/** A peer at the old address. `answer(sent)` returns the fetch Response for what the page sent. */
function peer(answer) {
  const seen = [];
  global.fetch = async (url, init) => { seen.push({ url, init }); return answer(JSON.parse(init.body), init); };
  return seen;
}
const reply = (status, body) => ({ status, ok: status >= 200 && status < 300, json: async () => body });

test('the "is it back" call never carries the session token, only a nonce and a proof', async () => {
  const seen = peer(async () => reply(401, {}));
  await api.api.probeReturn();
  assert.equal(seen.length, 1);
  const { init } = seen[0];
  const sent = JSON.stringify(init.headers) + init.body;
  assert.equal(sent.includes(TOKEN), false, 'the token is nowhere in the request');
  assert.equal(Object.keys(init.headers).some((k) => k.toLowerCase() === 'x-audit-token'), false);
  assert.equal(init.method, 'POST');
  const body = JSON.parse(init.body);
  assert.match(body.nonce, /^[0-9a-f]{64}$/);
  assert.equal(body.proof, await proofs.returnClientProof(TOKEN, '51234', body.nonce));
});

test('a program that took the free port and answers 200 without the right proof is not "back", and the page forgets the token', async () => {
  store.set('unravis.session', TOKEN);
  peer(async () => reply(200, { proof: 'f'.repeat(64) }));
  const answer = await api.api.probeReturn();
  assert.equal(answer, 'refused');
  assert.equal(api.hasSessionToken(), false, 'a token that something unproved saw is dropped');
});

test('the app that holds the session answers with the matching proof and the page calls it back', async () => {
  // a fresh module load, because the previous test dropped the token
  store.set('unravis.session', TOKEN);
  const fresh = loadTypeScript('src/lib/api.ts', {});
  peer(async (body) => reply(200, { proof: await proofs.returnServerProof(TOKEN, '51234', body.nonce) }));
  assert.equal(await fresh.api.probeReturn(), 'back');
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
