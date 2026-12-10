import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { isWorkRequest, BOARD_RECORD_KINDS } from '../dispatch/store.mjs';

test('board-records-are-not-work', () => {
  assert.deepEqual([...BOARD_RECORD_KINDS], ['board-action', 'board-audit']);
  assert.equal(isWorkRequest({ kind: 'board-action', status: 'Working' }), false);
  assert.equal(isWorkRequest({ kind: 'board-audit', status: 'Queued' }), false);
  for (const kind of ['judge', 'implement', 'verify']) assert.equal(isWorkRequest({ kind }), true);
  assert.equal(isWorkRequest(null), true);
});

test('capacity-readers-use-the-shared-filter', () => {
  for (const file of ['../dispatch/dispatch.mjs', '../conduct/conduct.mjs', '../conduct/planner.mjs']) {
    assert.match(readFileSync(new URL(file, import.meta.url), 'utf8'), /isWorkRequest/u, file);
  }
});
