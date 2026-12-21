// The owner never follows what the worker plants (BL-1238 re-review finding 1): links, junctions, UNC-looking paths, huge and odd files.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { listFolders, pathProblem, plainFileBelow, readJsonBelow, readTail } from './safe-read.mjs';
import { readStreams } from '../conduct/cli-usage.mjs';
import { REVIEW_PATHS } from './isolation.mjs';

const base = fs.mkdtempSync(path.join(os.tmpdir(), 'safe-read-'));
const outside = fs.mkdtempSync(path.join(os.tmpdir(), 'safe-outside-'));
const EVENT = JSON.stringify({ type: 'rate_limit_event', rate_limit_info: { unifiedWindows: { five_hour: { utilization: 0.2 }, seven_day: { utilization: 0.1 } } } });
fs.writeFileSync(path.join(outside, 'secret.json'), '{"startedAt":"2026-12-21T15:00:00Z"}');
fs.writeFileSync(path.join(outside, 'log.txt'), `${EVENT}\n`);
const mk = (...parts) => { const d = path.join(base, ...parts); fs.mkdirSync(d, { recursive: true }); return d; };
const tryLink = (target, file, type) => { try { fs.symlinkSync(target, file, type); return true; } catch (error) { console.log(`# skipped: ${type} link not permitted here (${error.code})`); return false; } };

test('pure validator: UNC, device, traversal, relative, NUL and stream paths are refused before the disk is touched', () => {
  const ok = path.join(base, 'a', 'b.json');
  assert.equal(pathProblem(base, ok), null);
  for (const bad of ['\\\\host\\share\\x', '//host/share/x', '\\\\?\\C:\\x', '\\\\.\\pipe\\x', '\\\\host@SSL\\x', path.join(base, '..', 'x'), base, 'rel/x', `${ok}\0`,
    path.join(base, 'a', 'b.json:stream'), '', null, 42, 'C:x']) assert.notEqual(pathProblem(base, bad), null, String(bad));
  assert.notEqual(pathProblem('\\\\host\\share', '\\\\host\\share\\x'), null);
  assert.notEqual(pathProblem(path.join(base, 'a'), path.join(base, 'ab', 'x')), null); // sibling prefix is not inside
});

test('plain files below the base read; bounded, regular only', () => {
  const dir = mk('jobs', 'j1');
  fs.writeFileSync(path.join(dir, 'job.json'), '{"startedAt":"x"}');
  assert.deepEqual(readJsonBelow(base, path.join(dir, 'job.json')), { startedAt: 'x' });
  fs.writeFileSync(path.join(dir, 'big.log'), `${'x'.repeat(3 * 1024 * 1024)}tail`);
  assert.equal(readTail(base, path.join(dir, 'big.log'), 1024 * 1024).length, 1024 * 1024); // bounded tail
  assert.ok(readTail(base, path.join(dir, 'big.log'), 1024 * 1024).endsWith('tail'));
  assert.equal(readJsonBelow(base, path.join(dir, 'big.log')), null); // too big to be JSON
  fs.mkdirSync(path.join(dir, 'folder.json'));
  assert.equal(readTail(base, path.join(dir, 'folder.json')), null); // not a regular file
  assert.equal(readJsonBelow(base, path.join(dir, 'missing.json')), null);
  assert.equal(readTail(base, '\\\\127.0.0.1\\share\\x.json'), null);
});

test('a file symlink planted by the worker is never opened', (t) => {
  const dir = mk('jobs', 'j2');
  if (!tryLink(path.join(outside, 'secret.json'), path.join(dir, 'job.json'), 'file')) return t.skip('symlink creation not permitted');
  assert.equal(readJsonBelow(base, path.join(dir, 'job.json')), null);
  assert.equal(readTail(base, path.join(dir, 'job.json')), null);
  assert.equal(plainFileBelow(base, path.join(dir, 'job.json')), false);
});

test('a folder junction or symlink planted by the worker is never entered or listed', (t) => {
  const jobs = mk('jobs2');
  if (!tryLink(outside, path.join(jobs, 'evil'), process.platform === 'win32' ? 'junction' : 'dir')) return t.skip('junction creation not permitted');
  mk('jobs2', 'real');
  assert.deepEqual(listFolders(base, jobs), ['real']);
  assert.equal(readTail(base, path.join(jobs, 'evil', 'log.txt')), null);
  assert.equal(readJsonBelow(base, path.join(jobs, 'evil', 'secret.json')), null);
  // a linked jobs folder itself is refused too
  if (tryLink(outside, path.join(base, 'jobs3'), process.platform === 'win32' ? 'junction' : 'dir')) assert.equal(listFolders(base, path.join(base, 'jobs3')), null);
});

test('readStreams ignores linked job folders, jobs the owner never queued, future times and odd names', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'safe-iso-'));
  const now = Date.parse('2026-12-21T15:05:00Z');
  try {
    const jobs = path.join(root, 'outbox', 'jobs'), inbox = path.join(root, 'inbox');
    fs.mkdirSync(jobs, { recursive: true }); fs.mkdirSync(inbox, { recursive: true });
    const job = (name, queuedAt, startedAt) => {
      fs.mkdirSync(path.join(jobs, name), { recursive: true });
      fs.writeFileSync(path.join(jobs, name, 'job.json'), JSON.stringify({ startedAt }));
      fs.writeFileSync(path.join(jobs, name, 'log.txt'), `${EVENT}\n`);
      if (queuedAt) { fs.writeFileSync(path.join(inbox, `${name}.json`), '{}'); fs.utimesSync(path.join(inbox, `${name}.json`), new Date(queuedAt), new Date(queuedAt)); }
    };
    job('never-queued', null, new Date(now - 1000).toISOString());
    job('future', now + 3_600_000, new Date(now + 3_600_000).toISOString());
    assert.equal(readStreams({ root }, now), null);
    if (tryLink(outside, path.join(jobs, 'linked'), process.platform === 'win32' ? 'junction' : 'dir')) {
      fs.writeFileSync(path.join(inbox, 'linked.json'), '{}');
      assert.equal(readStreams({ root }, now), null);
    }
    job('good', now - 60_000, new Date(now - 30_000).toISOString());
    const e = readStreams({ root }, now);
    assert.deepEqual([e.value.pct5h, e.value.pct7d], [20, 10]);
    assert.ok(Date.parse(e.observedAt) <= now);
  } finally { fs.rmSync(root, { recursive: true, force: true }); }
});

test('cli-usage.mjs and safe-read.mjs are covered by the isolation review', () => {
  assert.ok(REVIEW_PATHS.includes('tools/factory/conduct/cli-usage.mjs'));
  assert.ok(REVIEW_PATHS.includes('tools/factory/isolation')); // safe-read.mjs lives in the reviewed folder
});

test.after(() => { fs.rmSync(base, { recursive: true, force: true }); fs.rmSync(outside, { recursive: true, force: true }); });
