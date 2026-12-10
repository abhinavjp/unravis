import assert from 'node:assert/strict';
import { execFile, execFileSync } from 'node:child_process';
import { createHmac } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { promisify } from 'node:util';
import { createStore, renew, REQUEST_STATUSES, verify } from './store.mjs';

const exec = promisify(execFile);
const storeUrl = new URL('./store.mjs', import.meta.url).href;
const action = {
  actionKey: 'issue/gate:assertion', kind: 'judge', title: 'Review gate',
  promptRef: 'review.md', context: { item: 'issue', gate: 'review', rev: 'abc' },
};

function fixture(t) {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-store-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const root = path.join(local, 'Unravis', 'factory');
  let time = 1000;
  const options = { env: { LOCALAPPDATA: local }, now: () => time };
  return {
    store: createStore(options), reopen: () => createStore(options), local,
    requests: path.join(root, 'requests'), keyFile: path.join(root, 'dispatch.key'),
    advance: (ms) => { time += ms; },
  };
}

function worker(local, code) {
  return exec(process.execPath, ['--input-type=module', '--eval', `
    import fs from 'node:fs';
    import path from 'node:path';
    import { createStore } from ${JSON.stringify(storeUrl)};
    const store = createStore({ env: { LOCALAPPDATA: process.argv[1] }, now: () => 1000 });
    const action = ${JSON.stringify(action)};
    ${code}
  `, local], { windowsHide: true, timeout: 120000 });
}

test('atomic-write', async (t) => {
  const { store, reopen, requests, local } = fixture(t);
  const request = await store.createRequest(action);
  const file = path.join(requests, `${request.id}.json`);
  const original = fs.readFileSync(file, 'utf8');

  // Stop a process after it has staged the new request but before publication.
  await assert.rejects(worker(local, `
    const rename = fs.renameSync;
    fs.renameSync = (source, target) => {
      if (target.endsWith('.json')) {
        const staged = JSON.parse(fs.readFileSync(source, 'utf8'));
        if (!source.endsWith('.tmp') || staged.status !== 'Working') process.exit(24);
        process.exit(23);
      }
      return rename(source, target);
    };
    await store.claim(${JSON.stringify(request.id)}, 100);
  `), { code: 23 });
  assert.equal(fs.readFileSync(file, 'utf8'), original);
  const restarted = reopen();
  assert.deepEqual(await restarted.listRequests(), [request]);
  let sharingErrors = 0;
  if (process.platform === 'win32') {
    const rename = fs.renameSync;
    t.mock.method(fs, 'renameSync', (source, target) => {
      if (target === file && sharingErrors === 0) {
        sharingErrors++;
        assert.equal(fs.readFileSync(file, 'utf8'), original);
        throw Object.assign(new Error('Simulated sharing error'), { code: 'EPERM' });
      }
      return rename(source, target);
    });
  }
  const claimed = await restarted.claim(request.id, 100);
  assert.equal(claimed.status, 'Working');
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), claimed);
  assert.equal(sharingErrors, process.platform === 'win32' ? 1 : 0);
});

test('duplicate-key-returns-existing', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const request = await store.createRequest(action);
  const claimed = await store.claim(request.id, 100);
  advance(10);
  assert.deepEqual(await reopen().createRequest({ ...action, title: 'New title' }), claimed);
  assert.deepEqual(await reopen().listRequests(), [claimed]);
});

test('stale-lease-reclaimed-once', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  const first = await store.claim(id, 100);
  advance(99);
  assert.equal(await reopen().claim(id, 100), null);
  advance(1);
  const contenders = await Promise.all([store.claim(id, 100), reopen().claim(id, 100)]);
  const [reclaimed] = contenders.filter(Boolean);
  assert.equal(contenders.filter(Boolean).length, 1);
  assert.notEqual(reclaimed.lease.token, first.lease.token);
  assert.equal(reclaimed.lease.expiresAt, 1200);
  assert.equal(await store.setStatus(id, 'Done', { token: first.lease.token }), null);
  advance(100);
  assert.equal(await reopen().claim(id, 100), null);
  assert.equal((await store.getRequest(id)).status, 'Failed');
});

test('renew-extends-the-current-lease', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  const { lease } = await store.claim(id, 100);
  assert.equal(typeof renew, 'function');
  advance(75);
  assert.equal(await store.renew(id, lease.token, 100), 1175);
  assert.deepEqual((await reopen().getRequest(id)).lease, { token: lease.token, expiresAt: 1175 });
  assert.equal(await store.renew(id, lease.token, 10), 1175);
  advance(25);
  assert.equal(await reopen().claim(id, 100), null);
  assert.equal(await reopen().renew(id, lease.token), 61_100);
  assert.equal((await store.getRequest(id)).lease.expiresAt, 61_100);
});

test('renew-refuses-expired-leases-and-stale-tokens', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  const first = await store.claim(id, 100);
  advance(100);
  assert.equal(await store.renew(id, first.lease.token, 100), null);
  assert.deepEqual(await reopen().getRequest(id), first);
  const reclaimed = await reopen().claim(id, 100);
  assert.equal(await store.renew(id, first.lease.token, 100), null);
  assert.deepEqual(await reopen().getRequest(id), reclaimed);
});

test('expired-holder-cannot-change-status-or-submit', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const queued = await store.createRequest(action);
  const working = await store.claim(queued.id, 100);
  const other = await store.createRequest({ ...action, actionKey: 'submitting' });
  const { lease } = await store.claim(other.id, 100);
  const submitting = await store.markSubmitting(other.id, lease.token);
  assert.equal(submitting.state, 'submitting');
  advance(101);
  assert.equal(await store.setStatus(working.id, 'Done', { token: working.lease.token }), null);
  assert.equal(await store.markSubmitting(working.id, working.lease.token), null);
  assert.equal(await store.recordSubmission(submitting.id, lease.token, 'job-1'), null);
  assert.deepEqual(await reopen().getRequest(working.id), working);
  assert.deepEqual(await reopen().getRequest(submitting.id), submitting);
});

test('submission-intent-allows-three-reclaims', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  const { lease } = await store.claim(id, 100);
  let previous = await store.markSubmitting(id, lease.token);
  assert.equal(previous.clientRef, id);
  for (let count = 1; count <= 3; count++) {
    advance(100);
    const reclaimed = await reopen().claim(id, 100);
    assert.equal(reclaimed.reclaims, count);
    assert.equal(reclaimed.state, 'submitting');
    assert.equal(reclaimed.clientRef, id);
    assert.notEqual(reclaimed.lease.token, previous.lease.token);
    assert.deepEqual(await store.findByClientRef(id), reclaimed);
    previous = reclaimed;
  }
  advance(100);
  assert.equal(await reopen().claim(id, 100), null);
  assert.deepEqual(await store.findByClientRef(id), {
    ...previous, reclaims: 3, status: 'Failed', state: null, lease: null,
    result: { reason: 'Lease expired after retry' },
  });
});

test('folder-deleted-rebuilt-by-plan', async (t) => {
  const { store, reopen, requests, advance } = fixture(t);
  // The planner module lands separately. Derive the same action from unchanged facts on each pass.
  const facts = { gate: 'assertion', failing: true };
  const plan = () => facts.failing ? [{ ...action, actionKey: `issue/gate:${facts.gate}` }] : [];
  const [before] = await Promise.all(plan().map(store.createRequest));
  await store.claim(before.id, 100);
  const signature = store.sign({ requestId: before.id });
  fs.rmSync(requests, { recursive: true });
  advance(100);
  const restarted = reopen();
  assert.deepEqual(await restarted.listRequests(), []);
  const [after] = await Promise.all(plan().map(restarted.createRequest));
  assert.equal(after.id, before.id);
  assert.equal(after.status, 'Queued');
  assert.equal(after.lease, null);
  assert.notEqual(after.createdAt, before.createdAt);
  assert.equal(restarted.sign({ requestId: after.id }), signature);
  assert.deepEqual(await restarted.listRequests(), [after]);
});

test('status-words-fixed', async (t) => {
  const { store, reopen } = fixture(t);
  const words = ['Waiting for usage', 'Queued', 'Working', 'Needs you', 'Done', 'Failed'];
  assert.deepEqual(REQUEST_STATUSES, words);
  const waiting = await store.createRequest({ ...action, status: words[0] });
  assert.equal((await reopen().getRequest(waiting.id)).status, words[0]);
  assert.equal(await store.claim(waiting.id, 100), null);
  assert.equal((await store.setStatus(waiting.id, words[1])).status, words[1]);
  for (const status of words.slice(3)) {
    const queued = await store.createRequest({ ...action, actionKey: status });
    assert.equal(queued.status, words[1]);
    const working = await store.claim(queued.id, 100);
    assert.equal(working.status, words[2]);
    await assert.rejects(store.setStatus(queued.id, 'done', { token: working.lease.token }), TypeError);
    await store.setStatus(queued.id, status, { token: working.lease.token });
    assert.equal((await reopen().getRequest(queued.id)).status, status);
  }
});

test('corrupt-file-quarantined', async (t) => {
  const { store, requests } = fixture(t);
  const { id } = await store.createRequest(action);
  const valid = await store.createRequest({ ...action, actionKey: 'other' });
  const name = `${id}.json`;
  const file = path.join(requests, name);
  fs.writeFileSync(file, '{"status":');
  assert.deepEqual(await store.listRequests(), [valid]);
  assert.equal(await store.getRequest(id), null);
  const [bad] = fs.readdirSync(requests).filter((entry) => entry.startsWith(`${name}.bad-`));
  assert.equal(fs.readFileSync(path.join(requests, bad), 'utf8'), '{"status":');
  const rebuilt = await store.createRequest(action);
  assert.equal(rebuilt.id, id);
  fs.writeFileSync(file, JSON.stringify({ ...rebuilt, status: 'Working' }));
  assert.equal(await store.getRequest(id), null);
  assert.equal(fs.readdirSync(requests).filter((entry) => entry.startsWith(`${name}.bad-`)).length, 2);
});

test('action-key-hash-mismatch-is-quarantined', async (t) => {
  const { store, requests } = fixture(t);
  const request = await store.createRequest(action);
  const name = `${request.id}.json`;
  const file = path.join(requests, name);
  const tampered = JSON.stringify({ ...request, actionKey: 'different action key' });
  fs.writeFileSync(file, tampered);
  assert.equal(await store.getRequest(request.id), null);
  assert.equal(fs.existsSync(file), false);
  const [bad] = fs.readdirSync(requests);
  assert.ok(bad.startsWith(`${name}.bad-`));
  assert.equal(fs.readFileSync(path.join(requests, bad), 'utf8'), tampered);
});

test('invalid-ids-are-rejected-before-disk-access', async (t) => {
  const { store, local, requests } = fixture(t);
  const { id } = await store.createRequest(action);
  const absolute = path.join(local, 'absolute');
  const outsideFiles = [path.join(path.dirname(requests), 'x.json'), `${absolute}.json`];
  for (const file of outsideFiles) fs.writeFileSync(file, 'outside request store');
  assert.notEqual(id, id.toUpperCase());
  const read = t.mock.method(fs, 'readFileSync', () => assert.fail('Invalid ID caused a disk read'));
  const mkdir = t.mock.method(fs, 'mkdirSync', () => assert.fail('Invalid ID caused a disk write'));
  try {
    for (const invalid of ['../x', absolute, id.toUpperCase()]) {
      assert.equal(await store.getRequest(invalid), null);
      assert.equal(await store.findByClientRef(invalid), null);
      assert.equal(await store.claim(invalid, 100), null);
    }
  } finally {
    read.mock.restore();
    mkdir.mock.restore();
  }
  for (const file of outsideFiles) assert.equal(fs.readFileSync(file, 'utf8'), 'outside request store');
});

test('two-writers-one-request', async (t) => {
  const { local, reopen, requests } = fixture(t);
  const waitFor = `
    const ready = path.join(process.argv[1], 'first-staged');
    const contended = path.join(process.argv[1], 'second-contended');
    const signal = new Int32Array(new SharedArrayBuffer(4));
    function waitFor(file) {
      const deadline = Date.now() + 5000;
      while (!fs.existsSync(file)) {
        if (Date.now() >= deadline) throw new Error('Writer did not reach the barrier');
        Atomics.wait(signal, 0, 0, 10);
      }
    }
  `;
  const outputs = await Promise.all([
    worker(local, `${waitFor}
      const write = fs.writeFileSync;
      fs.writeFileSync = (file, data, options) => {
        if (file.endsWith('.tmp') && options?.flag !== 'wx') throw new Error('Request write must be exclusive');
        return write(file, data, options);
      };
      const rename = fs.renameSync;
      fs.renameSync = (source, target) => {
        if (target.endsWith('.json')) {
          write(ready, '');
          waitFor(contended);
        }
        return rename(source, target);
      };
      process.stdout.write(JSON.stringify(await store.createRequest({ ...action, title: 'first' })));
    `),
    worker(local, `${waitFor}
      waitFor(ready);
      const mkdir = fs.mkdirSync;
      fs.mkdirSync = (dir, options) => {
        try { return mkdir(dir, options); } catch (error) {
          if (dir.endsWith('.lock') && error.code === 'EEXIST') fs.writeFileSync(contended, '');
          throw error;
        }
      };
      process.stdout.write(JSON.stringify(await store.createRequest({ ...action, title: 'second' })));
    `),
  ]);
  const [first, second] = outputs.map(({ stdout }) => JSON.parse(stdout));
  assert.deepEqual(first, second);
  assert.equal(first.title, 'first');
  assert.deepEqual(await reopen().listRequests(), [first]);
  assert.deepEqual(fs.readdirSync(requests), [`${first.id}.json`]);
});

test('intent-written-before-submit', async (t) => {
  const { store, reopen } = fixture(t);
  const { id } = await store.createRequest(action);
  const { lease } = await store.claim(id, 100);
  let submissions = 0;
  const run = async (ref) => {
    submissions++;
    const persisted = await reopen().getRequest(id);
    assert.equal(persisted.state, 'submitting');
    assert.equal(persisted.clientRef, ref);
    return 'job-1';
  };
  const submit = async (handle) => {
    const intent = await handle.markSubmitting(id, lease.token);
    if (!intent) return;
    const jobId = await run(intent.clientRef);
    await handle.recordSubmission(id, lease.token, jobId);
  };
  await Promise.all([submit(store), submit(reopen())]);
  assert.equal(submissions, 1);
  assert.equal((await reopen().getRequest(id)).jobId, 'job-1');
});

test('submitting-refuses-repeat-intent-and-consumed-requests', async (t) => {
  const { store, reopen } = fixture(t);
  const { id } = await store.createRequest(action);
  const { lease } = await store.claim(id, 100);
  const intent = await store.markSubmitting(id, lease.token);
  assert.equal(intent.state, 'submitting');
  assert.equal(await store.markSubmitting(id, lease.token), null);
  assert.deepEqual(await reopen().getRequest(id), intent);

  const other = await store.createRequest({ ...action, actionKey: 'consumed without intent' });
  const consumed = await store.claim(other.id, 100);
  assert.equal(await store.markConsumed(other.id), true);
  assert.equal(await store.markSubmitting(other.id, consumed.lease.token), null);
  assert.deepEqual(await reopen().getRequest(other.id), { ...consumed, consumed: true });
});

test('working-request-cannot-return-to-idle', async (t) => {
  const { store, reopen } = fixture(t);
  const { id } = await store.createRequest(action);
  const working = await store.claim(id, 100);
  for (const status of ['Waiting for usage', 'Queued']) {
    assert.equal(await store.setStatus(id, status, { token: working.lease.token }), null);
  }
  assert.deepEqual(await reopen().getRequest(id), working);
});

test('find-by-client-ref', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  assert.equal(await store.findByClientRef(id), null);
  const { lease } = await store.claim(id, 100);
  await store.markSubmitting(id, lease.token);
  // The remote service accepted the job but its id never reached the request file.
  advance(100);
  const restarted = reopen();
  const intent = await restarted.findByClientRef(id);
  assert.equal(intent.state, 'submitting');
  assert.equal(intent.jobId, null);
  const recovered = await restarted.claim(intent.id, 100);
  assert.equal(await restarted.markSubmitting(id, recovered.lease.token), null);
  const recorded = await restarted.recordSubmission(id, recovered.lease.token, 42);
  assert.equal(recorded.jobId, '42');
  assert.equal(recorded.state, 'running');
  assert.deepEqual(await store.findByClientRef(id), recorded);
  assert.equal(await restarted.findByClientRef('unknown'), null);
});

test('key-created-once-and-stable', async (t) => {
  const { store, reopen, local, keyFile } = fixture(t);
  const racers = await Promise.all(Array.from({ length: 2 }, () => worker(local, `
    store.ensureKey();
    process.stdout.write(store.sign({ z: 1, a: [{ y: 2, b: 3 }] }));
  `)));
  const key = fs.readFileSync(keyFile);
  assert.equal(key.length, 32);
  assert.equal(reopen().ensureKey(), undefined);
  const expected = createHmac('sha256', key).update('{"a":[{"b":3,"y":2}],"z":1}').digest('hex');
  assert.deepEqual(racers.map(({ stdout }) => stdout), [expected, expected]);
  assert.equal(store.sign({ hmac: 'ignored', a: [{ b: 3, y: 2 }], z: 1 }), expected);
  assert.ok(fs.readFileSync(keyFile).equals(key));
  if (process.platform === 'win32') {
    const icacls = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'icacls.exe');
    const acl = execFileSync(icacls, [keyFile], { encoding: 'utf8', windowsHide: true });
    const grants = acl.split(/\r?\n/u).filter((line) => /:\([^)]*\)/u.test(line));
    assert.equal(grants.length, 1);
    assert.match(grants[0], /:\(F\)\s*$/u);
  } else {
    assert.equal(fs.statSync(keyFile).mode & 0o777, 0o600);
  }
});

test('mark-consumed-persists', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  assert.equal(await store.markConsumed(id), false);
  await store.claim(id, 100);
  const attempts = await Promise.all([store.markConsumed(id), reopen().markConsumed(id)]);
  assert.deepEqual(attempts.sort(), [false, true]);
  assert.equal((await reopen().getRequest(id)).consumed, true);
  assert.equal(await reopen().markConsumed(id), false);
  advance(100);
  assert.equal(await reopen().claim(id, 100), null);
});

test('expired-consumed-lease-fails-the-request', async (t) => {
  const { store, reopen, advance } = fixture(t);
  const { id } = await store.createRequest(action);
  const working = await store.claim(id, 100);
  assert.equal(await store.markConsumed(id), true);
  advance(99);
  assert.equal(await reopen().claim(id, 100), null);
  assert.deepEqual(await store.getRequest(id), { ...working, consumed: true });
  advance(1);
  assert.equal(await reopen().claim(id, 100), null);
  assert.deepEqual(await reopen().getRequest(id), {
    ...working, consumed: true, status: 'Failed', state: null, lease: null,
    result: { reason: 'lease expired after attestation consumed' },
  });
});

test('verify-checks-the-signed-result-and-fails-closed', (t) => {
  const { store, reopen, keyFile } = fixture(t);
  assert.equal(typeof verify, 'function');
  const result = { requestId: 'request', nested: { b: false, a: 1 } };
  const hmac = store.sign(result);
  assert.equal(reopen().verify({ hmac, nested: { a: 1, b: false }, requestId: 'request' }), true);
  assert.equal(store.verify({ ...result, requestId: 'tampered', hmac }), false);
  assert.equal(store.verify({ ...result, hmac: hmac.slice(2) }), false);
  assert.equal(store.verify({ ...result, hmac: `${hmac}00` }), false);
  assert.equal(store.verify({ ...result, hmac: `g${hmac.slice(1)}` }), false);
  assert.equal(store.verify(result), false);
  assert.equal(store.verify(null), false);
  assert.equal(store.verify({ ...result, value: undefined, hmac }), false);
  fs.unlinkSync(keyFile);
  assert.equal(store.verify({ ...result, hmac }), false);
  assert.equal(fs.existsSync(keyFile), false);
});

test('sign-rejects-ambiguous-json-values', (t) => {
  const { store } = fixture(t);
  for (const value of [NaN, Infinity, -Infinity, Number.MAX_SAFE_INTEGER + 1, Number.MIN_SAFE_INTEGER - 1]) {
    assert.throws(() => store.sign({ value }), /finite numbers and safe integers/u);
  }
  for (const value of [undefined, [undefined], new Date(0), new Map(), Object.create({ inherited: 1 })]) {
    assert.throws(() => store.sign({ value }), /only JSON values and plain objects/u);
  }
  assert.throws(() => store.sign({ value: Array(1) }), /dense JSON arrays/u);
  assert.throws(() => store.sign({ value: Object.assign([1], { extra: undefined }) }), /dense JSON arrays/u);
  assert.throws(() => store.sign({ [Symbol('value')]: 1 }), /string property keys/u);
  assert.throws(() => store.sign(Object.defineProperty({}, 'toJSON', { value: () => null })), /JSON data properties/u);
  assert.throws(() => store.sign({ get value() { return 1; } }), /JSON data properties/u);
  for (const value of [null, undefined, 'result', 1, false, []]) {
    assert.throws(() => store.sign(value), /dispatch result must be a plain object/u);
  }
  assert.match(store.sign({ values: [null, 0.5, Number.MAX_SAFE_INTEGER] }), /^[a-f0-9]{64}$/u);
});

test('invalid-key-length-is-refused', (t) => {
  const { store, keyFile } = fixture(t);
  const result = { requestId: 'request' };
  const hmac = store.sign(result);
  const key = fs.readFileSync(keyFile);
  fs.writeFileSync(keyFile, key.subarray(0, 31));
  assert.throws(() => store.sign(result), { message: 'Invalid dispatch key' });
  assert.equal(store.verify({ ...result, hmac }), false);
});

test('key-never-in-listing', async (t) => {
  const { store, reopen, keyFile, requests } = fixture(t);
  const request = await store.createRequest(action);
  assert.equal(store.ensureKey(), undefined);
  assert.match(store.sign({ requestId: request.id }), /^[a-f0-9]{64}$/u);
  const listed = await reopen().listRequests();
  assert.deepEqual(listed, [request]);
  assert.deepEqual(fs.readdirSync(requests), [`${request.id}.json`]);
  const json = JSON.stringify(listed);
  assert.equal(json.includes('dispatch.key'), false);
  const key = fs.readFileSync(keyFile);
  assert.equal(json.includes(key.toString('hex')), false);
  assert.equal(json.includes(key.toString('base64')), false);
  for (const name of fs.readdirSync(requests)) {
    const bytes = fs.readFileSync(path.join(requests, name));
    assert.equal(bytes.includes(key), false);
    assert.equal(bytes.includes(key.toString('hex')), false);
    assert.equal(bytes.includes(key.toString('base64')), false);
  }
  const invalidKey = Buffer.concat([key, Buffer.from('extra')]);
  fs.writeFileSync(keyFile, invalidKey);
  assert.throws(() => store.sign({ requestId: request.id }), (error) => {
    const message = Buffer.from(error.message);
    for (const secret of [key, invalidKey]) {
      assert.equal(message.includes(secret), false);
      assert.equal(message.includes(secret.toString('hex')), false);
      assert.equal(message.includes(secret.toString('base64')), false);
    }
    return true;
  });
});

function writeLockMarker(requests, id, name) {
  const owner = path.join(requests, `${id}.lock`, 'owner');
  fs.mkdirSync(owner, { recursive: true });
  const marker = path.join(owner, name);
  fs.writeFileSync(marker, '');
  return marker;
}

test('dead-lock-owner-is-recovered', async (t) => {
  const { store, local, requests } = fixture(t);
  const { id } = await store.createRequest(action);
  const { stdout: pid } = await worker(local, 'process.stdout.write(String(process.pid));');
  writeLockMarker(requests, id, `${pid}-dead-owner`);
  assert.equal((await store.claim(id, 100)).status, 'Working');
  assert.deepEqual(fs.readdirSync(requests), [`${id}.json`]);
});

test('old-lock-marker-is-recovered-even-for-a-live-pid', async (t) => {
  const { store, requests } = fixture(t);
  const { id } = await store.createRequest(action);
  const marker = writeLockMarker(requests, id, `${process.pid}-old-owner`);
  const old = new Date(Date.now() - 61_000);
  fs.utimesSync(marker, old, old);
  assert.equal((await store.claim(id, 100)).status, 'Working');
  assert.deepEqual(fs.readdirSync(requests), [`${id}.json`]);
});

test('nonnumeric-lock-owner-is-recovered', async (t) => {
  const { store, requests } = fixture(t);
  const { id } = await store.createRequest(action);
  writeLockMarker(requests, id, 'unknown-owner');
  assert.equal((await store.claim(id, 100)).status, 'Working');
  assert.deepEqual(fs.readdirSync(requests), [`${id}.json`]);
});

test('lock-release-errors-do-not-mask-a-successful-write', async (t) => {
  const { store, reopen } = fixture(t);
  const releaseError = new Error('Simulated lock release failure');
  const release = t.mock.method(fs, 'unlinkSync', () => { throw releaseError; });
  const written = await store.createRequest(action);
  assert.equal(written.status, 'Queued');
  assert.deepEqual(await reopen().getRequest(written.id), written);
  await assert.rejects(store.createRequest({ actionKey: 'invalid status', status: 'Working' }), releaseError);
  assert.equal(release.mock.callCount(), 2);
  assert.deepEqual(await reopen().listRequests(), [written]);
});

test('invalid-localappdata-fails-on-use', async () => {
  for (const local of ['', 'relative-folder']) {
    const { stdout } = await exec(process.execPath, ['--input-type=module', '--eval', `
      import assert from 'node:assert/strict';
      process.env.LOCALAPPDATA = process.argv[1];
      const { createStore, listRequests, ensureKey } = await import(${JSON.stringify(storeUrl)});
      const custom = createStore({ env: { LOCALAPPDATA: process.argv[1] } });
      const message = /LOCALAPPDATA must be a non-empty absolute path/u;
      await assert.rejects(listRequests(), message);
      await assert.rejects(custom.listRequests(), message);
      assert.throws(ensureKey, message);
      assert.throws(custom.ensureKey, message);
      process.stdout.write('checked');
    `, local], { windowsHide: true, timeout: 120000 });
    assert.equal(stdout, 'checked');
  }
});
