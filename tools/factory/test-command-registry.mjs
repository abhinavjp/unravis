import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const factory = new URL('./factory.mjs', import.meta.url);
const source = readFileSync(factory, 'utf8');
const map = source.match(/const scripts = \{([\s\S]*?)\};/);
const entry = /^\s*(?:([\w-]+)|'([\w-]+)'):\s*'([^']+)',\s*$/;

test('scripts-one-per-line', () => {
  assert.ok(map, 'scripts map must exist');
  const lines = map[1].trim().split(/\r?\n/);
  assert.ok(lines.length > 0);
  for (const line of lines) assert.match(line, entry);
});

test('every-script-file-exists', () => {
  assert.ok(map, 'scripts map must exist');
  const lines = map[1].trim().split(/\r?\n/);
  for (const line of lines) {
    const match = line.match(entry);
    assert.ok(match, `invalid script entry: ${line}`);
    assert.ok(existsSync(new URL(match[3], factory)), `missing script for ${match[1] ?? match[2]}`);
  }
});

test('existing-commands-unchanged', () => {
  assert.ok(map, 'scripts map must exist');
  const entries = map[1].trim().split(/\r?\n/).map((line) => {
    const match = line.match(entry);
    assert.ok(match, `invalid script entry: ${line}`);
    return [match[1] ?? match[2], match[3]];
  });
  // New commands are appended after these four (one per line); the four originals keep their order and files.
  assert.deepEqual(entries.slice(0, 4), [
    ['queue', 'queue.mjs'],
    ['sync', 'sync.mjs'],
    ['auto-start', 'auto-start.mjs'],
    ['sweep', 'sweep/sweep.mjs'],
  ]);
  const result = spawnSync(process.execPath, [fileURLToPath(factory), 'validate'], { encoding: 'utf8' });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
});
