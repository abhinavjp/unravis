import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { gate, init, readState } from './lib/state.mjs';
import { createStatuses } from './lib/statuses.mjs';

test('status-suffix-hand-recorded', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'statuses-labels-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  const paths = ['tools/factory/lib', 'tools/factory/conduct'];
  const hashes = Object.fromEntries(paths.map((name) => [name, 'a'.repeat(40)]));
  const old = '1'.repeat(40), next = '2'.repeat(40);
  const pages = new Map(), writes = [];
  const ok = (stdout) => ({ status: 0, stdout });
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok('{"level":1}');
      if (args[0] === 'show' && args[1].endsWith('autonomy-l1.json')) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      if (args[0] === 'status') return ok('');
      if (args[0] === 'rev-parse') return ok(hashes[args[1].slice(5)] + '\n');
      if (args[0] === 'diff') return ok('docs/notes.md\0');
      return { status: 1, stdout: '' };
    }
    assert.equal(command, 'gh');
    if (args.includes('POST')) {
      const sha = args[1].split('/').at(-1);
      const status = Object.fromEntries(args.filter((arg) => arg.includes('=')).map((arg) => {
        const i = arg.indexOf('=');
        return [arg.slice(0, i), arg.slice(i + 1)];
      }));
      writes.push(status);
      pages.set(sha, [status, ...(pages.get(sha) ?? [])]);
      return ok('{}');
    }
    const sha = args[1].split('/')[4];
    return ok(JSON.stringify([pages.get(sha) ?? []]));
  };
  const statuses = createStatuses({ root, env: { LOCALAPPDATA: root }, run, act: true });
  fs.writeFileSync(path.join(root, 'proof.txt'), 'evidence\n');
  init(root, 'item', 'Fixture');
  gate(root, 'item', 'merge-sentinel', 'pass', { evidence: ['proof.txt'], manual: true });
  const record = readState(root, 'item').stages.discover.gates[0];
  const reason = '🧪'.repeat(150);
  assert.equal(statuses.setStatus(old, record.name, 'success', reason, 'https://example.invalid/evidence', record).result, 'written');
  assert.ok(writes[0].description.endsWith(' (hand-recorded)'));
  assert.equal(Array.from(writes[0].description).length, 140);
  assert.equal(statuses.setStatus(old, record.name, 'success', reason, 'https://example.invalid/evidence', record).result, 'unchanged');
  assert.equal(statuses.carryForward(old, next).result, 'ok');
  assert.match(writes[1].description, /^carried-from 1{40}: /u);
  assert.ok(writes[1].description.endsWith(' (hand-recorded)'));
  assert.equal(Array.from(writes[1].description).length, 140);
  assert.equal(statuses.setStatus(next, 'merge-sentinel', 'success', 'attested', null).result, 'written');
  assert.equal(writes[2].description, 'attested');
  assert.equal(statuses.setStatus(next, 'prepush', 'success', 'passed', null, { manual: 'true' }).result, 'refused');
  assert.equal(writes.length, 3);
});
