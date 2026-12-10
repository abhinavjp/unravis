import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash, createHmac } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createStore } from '../dispatch/store.mjs';
import { plan } from '../conduct/planner.mjs';
import { attest, main, resultPath, validResult } from './attest.mjs';
import { canonicalJson, signResult } from './sign.mjs';

const rev = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });
const fail = () => ({ status: 1, stdout: '' });

async function fixture(t, { gate = 'merge-sentinel', level = 2, submitted = true } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-attest-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const env = { LOCALAPPDATA: root };
  const store = createStore({ env });
  let request = await store.createRequest({
    actionKey: `item/${gate}`, kind: 'judge', context: { item: 'item', gate, rev },
  });
  request = await store.claim(request.id, 60_000);
  if (submitted) {
    await store.markSubmitting(request.id, request.lease.token);
    request = await store.recordSubmission(request.id, request.lease.token, 'job-1');
  }
  const file = resultPath(request.id, env);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const artifact = path.join(path.dirname(file), 'evidence.txt');
  fs.writeFileSync(artifact, 'independent evidence');
  const digest = createHash('sha256').update(fs.readFileSync(artifact)).digest('hex');
  const writes = [];
  let paused = false;
  let currentLevel = level;
  let onStatusRead;
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') return ok(JSON.stringify({ level: currentLevel }));
      if (args[0] === 'show' && args[1] === 'origin/develop:docs/factory/vision/evidence/autonomy-l2.json') {
        return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      }
      if (args[0] === 'show' && args[1] === 'origin/develop:docs/factory/vision/evidence/autonomy-l1.json') {
        return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      }
      if (args[0] === 'status') return ok();
      if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
      return fail();
    }
    assert.equal(command, 'gh');
    if (args.includes('POST')) {
      writes.push(args);
      return ok('{}');
    }
    onStatusRead?.();
    return ok('[[]]');
  };
  function write(changes = {}, signer = (value) => signResult(value, store.sign)) {
    const result = {
      requestId: request.id, gate, rev, status: 'done', attests: [gate],
      artifacts: [{ path: 'evidence.txt', sha256: digest }],
      transport: 'hub', lane: 'review', model: 'opus', hubJobId: 'job-1', ...changes,
    };
    const signed = signer(result);
    fs.writeFileSync(file, JSON.stringify(signed));
    return signed;
  }
  function pause() {
    if (!paused) fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), '');
    paused = true;
  }
  const call = (extra = {}) => attest(request.id, { root, env, run, store, ...extra });
  return { root, env, store, request, file, artifact, digest, writes, run, write, call, pause,
    setLevel: (value) => { currentLevel = value; }, onStatusRead: (fn) => { onStatusRead = fn; } };
}

test('valid-result-attests', async (t) => {
  const f = await fixture(t);
  const signed = f.write();
  const result = await main([f.request.id], { root: f.root, env: f.env, run: f.run, store: f.store });
  assert.equal(result.result, 'written');
  assert.deepEqual(result.verified, signed);
  assert.equal(f.writes.length, 1);
  assert.equal(f.writes[0][1], `repos/{owner}/{repo}/statuses/${rev}`);
  assert.ok(f.writes[0].includes('context=factory/merge-sentinel'));
  assert.ok(f.writes[0].includes('state=success'));
  assert.ok(f.writes[0].includes(`target_url=${pathToFileURL(f.file).href}`));
  assert.equal((await f.store.getRequest(f.request.id)).consumed, true);
});

test('wrong-request-id-refused', async (t) => {
  const f = await fixture(t);
  f.write({ requestId: 'b'.repeat(64) });
  assert.equal((await f.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('wrong-gate-refused', async (t) => {
  const f = await fixture(t);
  f.write({ gate: 'plan-complete', attests: ['plan-complete'] });
  assert.equal((await f.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
});

test('wrong-rev-refused', async (t) => {
  const f = await fixture(t);
  f.write({ rev: 'c'.repeat(40) });
  assert.equal((await f.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
});

test('result-before-request-refused', async (t) => {
  const f = await fixture(t);
  f.write();
  fs.utimesSync(f.file, new Date('2000-01-01T00:00:00Z'), new Date('2000-01-01T00:00:00Z'));
  assert.equal((await f.call()).reason, 'result predates request');
  assert.equal(f.writes.length, 0);
});

test('needs-becomes-desk-item', async (t) => {
  const f = await fixture(t);
  f.write({ status: 'needs', attests: [] });
  assert.equal((await f.call()).result, 'needs');
  const request = await f.store.getRequest(f.request.id);
  assert.equal(request.status, 'Needs you');
  assert.equal(request.consumed, true);
  const actions = plan({ generatedAt: new Date().toISOString() }, [], [], [request], null);
  assert.ok(actions.some((entry) => entry.kind === 'you' && entry.requestTemplate?.requestId === request.id));
  assert.equal(f.writes.length, 0);
});

test('failed-never-attests', async (t) => {
  const f = await fixture(t);
  f.write({ status: 'failed', attests: [] });
  assert.equal((await f.call()).result, 'failed');
  assert.equal((await f.store.getRequest(f.request.id)).status, 'Failed');
  assert.equal(f.writes.length, 0);
});

test('hmac-valid-accepted', async (t) => {
  const f = await fixture(t);
  const signed = f.write();
  assert.equal(f.store.verify(signed), true);
  assert.equal((await f.call()).result, 'written');
});

test('hmac-forged-rejected', async (t) => {
  const f = await fixture(t);
  f.write({}, (value) => signResult(value, Buffer.alloc(32, 9)));
  assert.equal((await f.call()).reason, 'invalid result signature');
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('replay-second-use-rejected', async (t) => {
  const f = await fixture(t);
  f.write();
  const results = await Promise.all([f.call(), f.call()]);
  assert.deepEqual(results.map((entry) => entry.result).sort(), ['refused', 'written']);
  assert.equal((await f.call()).result, 'refused');
  assert.equal(f.writes.length, 1);
});

test('result-for-unknown-request-rejected', async (t) => {
  const f = await fixture(t);
  f.write();
  const outcome = await attest('f'.repeat(64), { root: f.root, env: f.env, run: f.run, store: f.store, file: f.file });
  assert.equal(outcome.result, 'refused');
  assert.equal(f.writes.length, 0);
});

test('artifact-digest-mismatch-rejected', async (t) => {
  const f = await fixture(t);
  f.write();
  fs.writeFileSync(f.artifact, 'modified evidence');
  assert.equal((await f.call()).reason, 'artifact digest mismatch');
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('paused-refuses-attest', async (t) => {
  const f = await fixture(t);
  f.write();
  f.pause();
  assert.equal((await f.call()).reason, 'paused');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  assert.equal(f.writes.length, 0);
});

test('canonical-form-sorted-keys', () => {
  const input = { z: 1, a: [{ z: 2, a: { z: 3, a: 4 }, hmac: 'nested' }], hmac: 'excluded', '10': 'ten', '2': 'two' };
  const text = '{"10":"ten","2":"two","a":[{"a":{"a":4,"z":3},"hmac":"nested","z":2}],"z":1}';
  assert.equal(canonicalJson(input), text);
  const key = Buffer.alloc(32, 5);
  assert.equal(signResult(input, key).hmac, createHmac('sha256', key).update(text).digest('hex'));
  assert.throws(() => canonicalJson({ x: undefined }));
  assert.throws(() => canonicalJson({ x: Array(1) }));
});

test('owner-path-needs-confirm-token', async (t) => {
  const f = await fixture(t, { gate: 'owner-approved', level: 1 });
  f.write();
  assert.equal((await f.call()).result, 'refused');
  assert.equal((await f.call({ by: 'owner-desk', build: f.digest, confirmToken: 'guess' })).result, 'refused');
  const typed = await main([f.request.id, '--by', 'owner-desk', '--build', f.digest, '--confirm-token', 'board-token'],
    { root: f.root, env: f.env, run: f.run, store: f.store });
  assert.equal(typed.result, 'refused');
  assert.equal((await f.call({ by: 'owner-desk', build: f.digest, confirmToken: 'wrong',
    confirmOwner: ({ token }) => token === 'board-token' })).result, 'refused');
  assert.equal((await f.call({ by: 'owner-desk', build: 'f'.repeat(64), confirmToken: 'board-token',
    confirmOwner: () => true })).result, 'refused');
  const outcome = await f.call({ by: 'owner-desk', build: f.digest, confirmToken: 'board-token',
    confirmOwner: ({ token, request, build }) => token === 'board-token' && request.id === f.request.id && build === f.digest });
  assert.equal(outcome.result, 'written');
  assert.equal(f.writes.length, 1);
});

test('dispatcher-signed-result-verifies', async (t) => {
  const f = await fixture(t);
  const key = Buffer.alloc(32, 3);
  // The dispatch store deliberately does not expose the key: sign via its API.
  const signed = f.write({}, (value) => signResult(value, f.store.sign));
  assert.equal(f.store.verify(signed), true);
  assert.equal(f.store.verify(signResult(signed, key)), false);
  assert.equal((await f.call()).result, 'written');
});

test('result-records-transport-lane-model', async (t) => {
  const f = await fixture(t);
  f.write({ transport: 'hub', lane: 'opus-review', model: 'opus' });
  const outcome = await f.call();
  assert.equal(outcome.result, 'written');
  assert.deepEqual([outcome.verified.transport, outcome.verified.lane, outcome.verified.model, outcome.verified.hubJobId],
    ['hub', 'opus-review', 'opus', 'job-1']);
  const tampered = { ...outcome.verified, model: 'sonnet' };
  assert.equal(f.store.verify(tampered), false);
});

test('below-required-level-and-untrusted-gates-refused', async (t) => {
  const f = await fixture(t, { level: 1 });
  f.write();
  assert.match((await f.call()).reason, /below level 2/u);
  f.setLevel(2);
  f.write({ gate: 'prepush', attests: ['prepush'] });
  assert.equal((await f.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
});

test('invalid-result-and-artifact-paths-refused', async (t) => {
  const f = await fixture(t);
  for (const changes of [
    { status: 'done', attests: [] }, { status: 'failed', attests: ['merge-sentinel'] },
    { extra: 'free text' }, { artifacts: [] }, { artifacts: [{ path: '../evidence.txt', sha256: f.digest }] },
    { hubJobId: 'different-job' },
  ]) {
    f.write(changes);
    assert.equal((await f.call()).result, 'refused');
  }
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('registry-runs-attest-command', () => {
  const factory = new URL('../factory.mjs', import.meta.url);
  const result = spawnSync(process.execPath, [fileURLToPath(factory), 'attest', '--help'], { encoding: 'utf8', windowsHide: true });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /Usage: factory attest/u);
});

test('authority-rechecked-after-status-read', async (t) => {
  for (const change of ['pause', 'lower']) {
    const f = await fixture(t);
    f.write();
    f.onStatusRead(() => change === 'pause' ? f.pause() : f.setLevel(1));
    assert.notEqual((await f.call()).result, 'written');
    assert.equal(f.writes.length, 0);
    assert.equal((await f.store.getRequest(f.request.id)).consumed, true);
  }
});

test('signature-and-schema-refuse-malformed-data', async (t) => {
  const f = await fixture(t);
  const value = f.write();
  assert.equal(validResult(value), true);
  assert.equal(validResult({ ...value, sessionId: 'session' }), false);
  assert.equal(validResult({ ...value, hmac: 'bad' }), false);
  assert.equal(f.store.verify({ ...value, model: 'different' }), false);
  assert.throws(() => signResult({ x: NaN }, Buffer.alloc(32)));
});

test('only-running-unexpired-requests-are-accepted', async (t) => {
  const f = await fixture(t);
  const queued = await f.store.createRequest({ actionKey: 'queued', context: { item: 'item', gate: 'merge-sentinel', rev } });
  const value = f.write({ requestId: queued.id });
  assert.equal((await attest(queued.id, { root: f.root, env: f.env, run: f.run, store: f.store, file: f.file })).result, 'refused');
  assert.equal(f.store.verify(value), true);
  f.write();
  assert.equal((await f.call({ now: () => f.request.lease.expiresAt })).result, 'refused');
  assert.equal(f.writes.length, 0);
});

test('unsubmitted-requests-require-local-session-provenance', async (t) => {
  const f = await fixture(t, { submitted: false });
  assert.equal(f.request.jobId, null);
  f.write();
  assert.equal((await f.call()).result, 'refused');
  f.write({ transport: 'local' });
  assert.equal((await f.call()).result, 'refused');
  for (const transport of ['hub', 'cloud', 'local-hub']) {
    f.write({ transport, sessionId: 'session-1' }, (value) => {
      delete value.hubJobId;
      return signResult(value, f.store.sign);
    });
    assert.equal((await f.call()).result, 'refused');
  }
  f.write({ transport: 'local', sessionId: '' }, (value) => {
    delete value.hubJobId;
    return signResult(value, f.store.sign);
  });
  assert.equal((await f.call()).result, 'refused');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  f.write({ transport: 'session', sessionId: 'session-1' }, (value) => {
    delete value.hubJobId;
    return signResult(value, f.store.sign);
  });
  assert.equal((await f.call()).result, 'written');
  const local = await fixture(t, { submitted: false });
  local.write({ transport: 'local', sessionId: 'session-2' }, (value) => {
    delete value.hubJobId;
    return signResult(value, local.store.sign);
  });
  assert.equal((await local.call()).result, 'written');
});

test('result-file-size-limit', async (t) => {
  const f = await fixture(t);
  const signed = f.write();
  const json = JSON.stringify(signed);
  fs.writeFileSync(f.file, json + ' '.repeat(1024 * 1024 + 1 - Buffer.byteLength(json)));
  assert.equal((await f.call()).result, 'refused');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  fs.writeFileSync(f.file, json + ' '.repeat(1024 * 1024 - Buffer.byteLength(json)));
  assert.equal((await f.call()).result, 'written');
});

test('oversized-result-is-not-read', async (t) => {
  const f = await fixture(t);
  const json = JSON.stringify(f.write());
  fs.writeFileSync(f.file, json + ' '.repeat(1024 * 1024 + 1 - Buffer.byteLength(json)));
  const open = fs.openSync;
  const read = fs.readSync;
  const readFile = fs.readFileSync;
  let resultFd;
  let readResult = false;
  fs.openSync = function (file, flags, ...args) {
    const fd = open.call(this, file, flags, ...args);
    if (file === f.file && flags === 'r') resultFd = fd;
    return fd;
  };
  fs.readSync = function (fd, ...args) {
    if (fd === resultFd) readResult = true;
    return read.call(this, fd, ...args);
  };
  fs.readFileSync = function (file, ...args) {
    if (file === resultFd || file === f.file) readResult = true;
    return readFile.call(this, file, ...args);
  };
  try {
    assert.equal((await f.call()).result, 'refused');
    assert.equal(readResult, false);
    assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  } finally {
    fs.openSync = open;
    fs.readSync = read;
    fs.readFileSync = readFile;
  }
});

test('result-growth-after-stat-is-limited', async (t) => {
  const f = await fixture(t);
  const json = JSON.stringify(f.write());
  fs.writeFileSync(f.file, json + ' '.repeat(1024 * 1024 - Buffer.byteLength(json)));
  const open = fs.openSync;
  const stat = fs.fstatSync;
  let resultFd;
  let grew = false;
  fs.openSync = function (file, flags, ...args) {
    const fd = open.call(this, file, flags, ...args);
    if (file === f.file && flags === 'r') resultFd = fd;
    return fd;
  };
  fs.fstatSync = function (fd, ...args) {
    const result = stat.call(this, fd, ...args);
    if (fd === resultFd && !grew) {
      grew = true;
      fs.appendFileSync(f.file, ' ');
    }
    return result;
  };
  try {
    assert.equal((await f.call()).result, 'refused');
    assert.equal(grew, true);
    assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  } finally {
    fs.openSync = open;
    fs.fstatSync = stat;
  }
});

test('artifact-count-and-path-limits', async (t) => {
  const f = await fixture(t);
  const artifact = { path: 'evidence.txt', sha256: f.digest };
  f.write({ artifacts: Array(65).fill(artifact) });
  assert.equal((await f.call()).result, 'refused');
  const dir = 'a'.repeat(200);
  fs.mkdirSync(path.join(path.dirname(f.file), dir));
  const filename = 'b'.repeat(59);
  fs.copyFileSync(f.artifact, path.join(path.dirname(f.file), dir, filename));
  f.write({ artifacts: [{ path: `${dir}/${filename}c`, sha256: f.digest }] });
  assert.equal(validResult(JSON.parse(fs.readFileSync(f.file, 'utf8'))), false);
  const atLimit = { path: `${dir}/${filename}`, sha256: f.digest };
  f.write({ artifacts: [atLimit, ...Array(63).fill(artifact)] });
  assert.equal((await f.call()).result, 'written');
});

test('artifact-path-limit-refuses-existing-overlong-path', async (t) => {
  const f = await fixture(t);
  const dir = 'a'.repeat(200);
  const filename = 'b'.repeat(60);
  fs.mkdirSync(path.join(path.dirname(f.file), dir));
  fs.copyFileSync(f.artifact, path.join(path.dirname(f.file), dir, filename));
  f.write({ artifacts: [{ path: `${dir}/${filename}`, sha256: f.digest }] });
  assert.equal((await f.call()).result, 'refused');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('artifact-hashing-does-not-read-whole-file', async (t) => {
  const f = await fixture(t);
  f.write();
  const original = fs.readFileSync;
  fs.readFileSync = function (file, ...args) {
    if (typeof file === 'number' && fs.fstatSync(file).ino === fs.statSync(f.artifact).ino) {
      throw new Error('artifact must not be read all at once');
    }
    return original.call(this, file, ...args);
  };
  try {
    assert.equal((await f.call()).result, 'written');
  } finally {
    fs.readFileSync = original;
  }
});

test('artifact-size-limit-and-streaming', async (t) => {
  const f = await fixture(t);
  const size = 64 * 1024 * 1024;
  fs.truncateSync(f.artifact, size + 1);
  const hash = createHash('sha256');
  hash.update(Buffer.from('independent evidence'));
  const zeros = Buffer.alloc(64 * 1024);
  let remaining = size + 1 - Buffer.byteLength('independent evidence');
  while (remaining > 0) {
    const length = Math.min(remaining, zeros.length);
    hash.update(zeros.subarray(0, length));
    remaining -= length;
  }
  f.write({ artifacts: [{ path: 'evidence.txt', sha256: hash.digest('hex') }] });
  assert.equal((await f.call()).result, 'refused');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  fs.truncateSync(f.artifact, size);
  const boundaryHash = createHash('sha256').update(Buffer.from('independent evidence'));
  remaining = size - Buffer.byteLength('independent evidence');
  while (remaining > 0) {
    const length = Math.min(remaining, zeros.length);
    boundaryHash.update(zeros.subarray(0, length));
    remaining -= length;
  }
  f.write({ artifacts: [{ path: 'evidence.txt', sha256: boundaryHash.digest('hex') }] });
  const original = fs.readFileSync;
  fs.readFileSync = function (file, ...args) {
    if (typeof file === 'number' && fs.fstatSync(file).ino === fs.statSync(f.artifact).ino) {
      throw new Error('artifact must not be read all at once');
    }
    return original.call(this, file, ...args);
  };
  try {
    assert.equal((await f.call()).result, 'written');
  } finally {
    fs.readFileSync = original;
  }
});

test('artifact-growth-after-stat-is-limited', async (t) => {
  const f = await fixture(t);
  const size = 64 * 1024 * 1024;
  fs.truncateSync(f.artifact, size);
  const hash = createHash('sha256').update('independent evidence');
  const zeros = Buffer.alloc(64 * 1024);
  let remaining = size + 1 - Buffer.byteLength('independent evidence');
  while (remaining > 0) {
    const length = Math.min(remaining, zeros.length);
    hash.update(zeros.subarray(0, length));
    remaining -= length;
  }
  f.write({ artifacts: [{ path: 'evidence.txt', sha256: hash.digest('hex') }] });
  const open = fs.openSync;
  const stat = fs.fstatSync;
  let artifactFd;
  let grew = false;
  fs.openSync = function (file, flags, ...args) {
    const fd = open.call(this, file, flags, ...args);
    if (file === f.artifact && flags === 'r') artifactFd = fd;
    return fd;
  };
  fs.fstatSync = function (fd, ...args) {
    const result = stat.call(this, fd, ...args);
    if (fd === artifactFd && !grew) {
      grew = true;
      fs.appendFileSync(f.artifact, Buffer.alloc(1));
    }
    return result;
  };
  try {
    assert.equal((await f.call()).result, 'refused');
    assert.equal(grew, true);
    assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
  } finally {
    fs.openSync = open;
    fs.fstatSync = stat;
  }
});

test('signature-verified-before-artifact-access', async (t) => {
  const f = await fixture(t);
  f.write({ artifacts: [{ path: 'missing', sha256: f.digest }] },
    (value) => signResult(value, Buffer.alloc(32, 9)));
  assert.equal((await f.call()).reason, 'invalid result signature');
  assert.equal((await f.store.getRequest(f.request.id)).consumed, false);
});

test('canonical-signing-agrees-with-store-verification', async (t) => {
  const f = await fixture(t);
  f.store.ensureKey();
  const key = fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'dispatch.key'));
  const payloads = [
    { z: 1, '10': 'ten', '2': 'two', a: 0 },
    { '雪': '😀', 'é': 'e\u0301', '𐀀': '🐈' },
    { nested: [{ z: [null, true, { hmac: 'nested', a: 1 }], a: [] }, [1, -0, 1.25]] },
    { escaped: '"\\\n\r\t\u0000', 'a\n"': '\\/', hmac: 'old' },
  ];
  for (const payload of payloads) {
    const signed = signResult(payload, key);
    assert.equal(f.store.verify(signed), true);
    assert.equal(signed.hmac, f.store.sign(payload));
    assert.equal(f.store.verify({ ...signed, extra: 'tampered' }), false);
  }
});

test('sign-result-requires-32-byte-buffer-key', () => {
  for (const key of [Buffer.alloc(0), Buffer.alloc(31), Buffer.alloc(33), 'x'.repeat(32), new Uint8Array(32)]) {
    assert.throws(() => signResult({ x: 1 }, key), TypeError);
  }
  assert.equal(typeof signResult({ x: 1 }, Buffer.alloc(32)).hmac, 'string');
  assert.equal(typeof signResult({ x: 1 }, () => 'a'.repeat(64)).hmac, 'string');
});

test('cli-does-not-print-hmac', async (t) => {
  for (const factory of [false, true]) {
    const f = await fixture(t);
    const signed = f.write();
    const preload = `
      import child from 'node:child_process';
      import { syncBuiltinESMExports } from 'node:module';
      const real = child.spawnSync;
      child.spawnSync = (command, args, options) => {
        if (command === 'git') {
          if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return { status: 0, stdout: '{"level":2}' };
          if (args[0] === 'show') return { status: 0, stdout: ${JSON.stringify(JSON.stringify({ subject: { treeHash: hashes } }))} };
          if (args[0] === 'status') return { status: 0, stdout: '' };
          if (args[0] === 'rev-parse') return { status: 0, stdout: (${JSON.stringify(hashes)})[args[1].slice(5)] + '\\n' };
        }
        if (command === 'gh') return { status: 0, stdout: args.includes('POST') ? '{}' : '[[]]' };
        return real(command, args, options);
      };
      syncBuiltinESMExports();
    `;
    const url = `data:text/javascript,${encodeURIComponent(preload)}`;
    const script = fileURLToPath(new URL(factory ? '../factory.mjs' : './attest.mjs', import.meta.url));
    const args = [script, ...(factory ? ['attest'] : []), '--root', f.root, f.request.id];
    const output = spawnSync(process.execPath, args, {
      encoding: 'utf8', windowsHide: true,
      env: { ...process.env, ...f.env, NODE_OPTIONS: `--import=${url}` },
    });
    assert.equal(output.status, 0, output.stderr);
    const printed = JSON.parse(output.stdout);
    assert.equal(printed.result, 'written');
    assert.equal(printed.verified.model, 'opus');
    assert.equal(Object.hasOwn(printed.verified, 'hmac'), false);
    assert.equal(output.stdout.includes(signed.hmac), false);
  }
});
