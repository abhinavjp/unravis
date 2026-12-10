import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createHash } from 'node:crypto';
import { createStore } from '../dispatch/store.mjs';
import { runCheck, tickWithEvidence } from './check.mjs';

const check = 'git --no-optional-locks rev-parse --verify HEAD';
const revision = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

async function fixture(t) {
  const root = fs.mkdtempSync(path.resolve(os.tmpdir(), 'factory-check-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, 'docs'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** Test item\n');
  const env = { LOCALAPPDATA: root };
  const now = () => Date.parse('2026-12-10T12:00:00Z');
  const store = createStore({ env, now });
  const run = (command, args) => {
    assert.equal(command, 'git');
    if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level: 2 }));
    if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    if (args[0] === 'status') return ok();
    if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
    return { status: 1, stdout: '' };
  };
  let calls = 0;
  let lastSpec;
  const transport = {
    kind: 'pc',
    async canEnforce(spec) { lastSpec = spec; return true; },
    async run(spec) {
      calls++;
      assert.equal(spec.authorize(), true);
      return { status: 0, stdout: `${revision}\n`, stderr: '' };
    },
  };
  const options = { root, env, run, store, now, transport };
  async function request(command = check, backlog = 'BL-1') {
    const created = await store.createRequest({ actionKey: `item/check/${command}/${backlog}`, kind: 'check',
      context: { item: 'item', rev: revision, check: command, backlog } });
    return store.claim(created.id, 60_000);
  }
  const log = () => fs.readFileSync(path.join(root, 'Unravis', 'factory', 'checks', 'checks.jsonl'), 'utf8')
    .trim().split('\n').map((line) => JSON.parse(line));
  return { root, env, options, transport, store, request, log, calls: () => calls, spec: () => lastSpec };
}

test('write-command-refused', async (t) => {
  const f = await fixture(t);
  const request = await f.request('git reset --hard');
  assert.deepEqual(await runCheck(request, f.options), { result: 'refused', reason: 'command not allow-listed' });
  assert.equal(f.calls(), 0);
  assert.equal(f.log().at(-1).reason, 'command not allow-listed');
  assert.ok(!JSON.stringify(f.log()).includes('git reset --hard'));
});

test('allowed-command-output-attached', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const result = await runCheck(request, f.options);
  assert.equal(result.result, 'done');
  assert.equal(f.calls(), 1);
  assert.deepEqual(f.spec(), { command: 'git', args: ['--no-optional-locks', 'rev-parse', '--verify', 'HEAD'],
    cwd: path.resolve(f.root), shell: false, readOnly: true, writeTools: false });
  const data = fs.readFileSync(result.evidence.path, 'utf8');
  const record = JSON.parse(data);
  assert.equal(createHash('sha256').update(data).digest('hex'), result.evidence.sha256);
  assert.equal(record.stdout, `${revision}\n`);
  assert.equal(record.backlog, 'BL-1');
  assert.equal(record.requestId, request.id);
  assert.equal(f.store.verify(record), true);
  assert.equal(f.log().at(-1).reason, 'evidence attached');
});

test('tick-needs-evidence', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  let ticks = 0;
  const options = { ...f.options, assess: async () => true, tick: async ({ backlog, authorize }) => {
    assert.equal(backlog, 'BL-1');
    assert.equal(authorize(), true);
    ticks++;
    return true;
  } };
  assert.equal((await tickWithEvidence(request, null, options)).result, 'refused');
  const result = await runCheck(request, f.options);
  assert.equal((await tickWithEvidence(request, result.evidence, { ...options, assess: async () => false })).result, 'refused');
  assert.equal((await tickWithEvidence(request, { ...result.evidence, sha256: '0'.repeat(64) }, options)).result, 'refused');
  assert.equal(ticks, 0);
  assert.equal((await tickWithEvidence(request, result.evidence, options)).result, 'ticked');
  assert.equal(ticks, 1);
  assert.equal((await tickWithEvidence(request, result.evidence, options)).reason, 'tick already attempted or unavailable');
  assert.equal(ticks, 1);
  assert.equal(fs.readFileSync(path.join(f.root, 'docs', 'BACKLOG.md'), 'utf8'),
    '## Planned now\n- [ ] **BL-1** Test item\n');
});

test('unknown-command-refused', async (t) => {
  const f = await fixture(t);
  for (const command of ['git status', `${check} && git reset --hard`, `${check} `]) {
    const request = await f.request(command);
    assert.equal((await runCheck(request, f.options)).reason, 'command not allow-listed');
  }
  assert.equal(f.calls(), 0);
  assert.equal(f.log().filter((entry) => entry.reason === 'command not allow-listed').length, 3);
});

test('paused-no-check-run', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const dir = path.join(f.root, 'Unravis', 'factory');
  fs.writeFileSync(path.join(dir, 'PAUSE'), '');
  assert.equal((await runCheck(request, f.options)).reason, 'paused');
  assert.equal(f.calls(), 0);
  assert.equal(f.log().at(-1).reason, 'paused');
});

test('pc-transport-and-authority-required', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  assert.equal((await runCheck(request, { ...f.options, transport: undefined })).reason, 'PC transport unavailable');
  assert.equal((await runCheck(request, { ...f.options, transport: { ...f.transport, kind: 'hub' } })).reason, 'PC transport unavailable');
  assert.equal((await runCheck(request, { ...f.options, transport: { ...f.transport, canEnforce: async () => false } })).reason,
    'PC transport cannot enforce read-only check');
  assert.equal((await runCheck(request, { ...f.options, run: () => ({ status: 1 }) })).reason,
    'effective autonomy below level 2');
  assert.equal(f.calls(), 0);
});

test('unknown-or-stale-output-cannot-be-evidence', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  for (const output of [null, { status: 0, stdout: `${'b'.repeat(40)}\n`, stderr: '' },
    { status: 1, stdout: `${revision}\n`, stderr: '' }, { status: 0, stdout: `${revision}\n`, stderr: 'failure' }]) {
    const transport = { ...f.transport, run: async () => output };
    assert.equal((await runCheck(request, { ...f.options, transport })).reason, 'check failed or output unknown');
  }
});

test('lost-lease-and-pause-stop-evidence-and-tick', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  let ticks = 0;
  const opts = { ...f.options, assess: async () => {
    fs.writeFileSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'), '');
    return true;
  }, tick: async () => { ticks++; return true; } };
  assert.equal((await tickWithEvidence(request, output.evidence, opts)).reason, 'paused');
  assert.equal(ticks, 0);
  fs.unlinkSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'));
  await f.store.setStatus(request.id, 'Failed', { token: request.lease.token, result: { reason: 'test' } });
  assert.equal((await runCheck(request, f.options)).reason, 'request is not running');
  assert.equal((await tickWithEvidence(request, output.evidence, { ...opts, assess: async () => true })).reason,
    'request is not running');
});

test('backlog-identifiers-and-deferred-items', async (t) => {
  const f = await fixture(t);
  fs.writeFileSync(path.join(f.root, 'docs', 'BACKLOG.md'),
    '## Planned now\n- [ ] **BL-001** Available\n- [ ] **BL-002** DEFERRED (owner go first)\n' +
    '## Backlog (deferred)\n- [ ] **BL-003** Deferred\n');
  assert.equal((await runCheck(await f.request(check, 'BL-001'), f.options)).result, 'done');
  assert.equal((await runCheck(await f.request(check, 'BL-002'), f.options)).reason, 'backlog item unavailable');
  assert.equal((await runCheck(await f.request(check, 'BL-003'), f.options)).reason, 'backlog item unavailable');
});

test('overlapping-or-uncertain-ticks-are-not-repeated', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  let ticks = 0;
  const options = { ...f.options, assess: async () => true, tick: async () => { ticks++; return false; } };
  const results = await Promise.all([
    tickWithEvidence(request, output.evidence, options), tickWithEvidence(request, output.evidence, options),
  ]);
  assert.deepEqual(results.map((result) => result.reason).sort(), ['tick already attempted or unavailable', 'tick unavailable']);
  assert.equal(ticks, 1);
  assert.equal((await tickWithEvidence(request, output.evidence, options)).reason, 'tick already attempted or unavailable');
  assert.equal(ticks, 1);
});

test('pause-is-rechecked-at-launch-and-result', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const pause = path.join(f.root, 'Unravis', 'factory', 'PAUSE');
  const before = { ...f.transport, canEnforce: async () => { fs.writeFileSync(pause, ''); return true; } };
  assert.equal((await runCheck(request, { ...f.options, transport: before })).reason, 'paused');
  assert.equal(f.calls(), 0);
  fs.unlinkSync(pause);
  const during = { ...f.transport, run: async ({ authorize }) => {
    assert.equal(authorize(), true);
    fs.writeFileSync(pause, '');
    assert.equal(authorize(), false);
    return { status: 0, stdout: `${revision}\n`, stderr: '' };
  } };
  assert.equal((await runCheck(request, { ...f.options, transport: during })).reason, 'paused');
  assert.equal(f.log().filter((entry) => entry.reason === 'evidence attached').length, 0);
});

test('tampered-evidence-cannot-authorize-tick', async (t) => {
  const f = await fixture(t);
  const request = await f.request();
  const output = await runCheck(request, f.options);
  const record = JSON.parse(fs.readFileSync(output.evidence.path, 'utf8'));
  record.item = 'another-item';
  const data = JSON.stringify(record);
  fs.writeFileSync(output.evidence.path, data);
  let ticks = 0;
  const evidence = { ...output.evidence, sha256: createHash('sha256').update(data).digest('hex') };
  const result = await tickWithEvidence(request, evidence, { ...f.options, assess: async () => true,
    tick: async () => { ticks++; return true; } });
  assert.equal(result.reason, 'evidence unavailable');
  assert.equal(ticks, 0);
});
