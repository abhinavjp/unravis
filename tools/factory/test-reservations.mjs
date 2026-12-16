import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { readReservations, refuseReserved, release, reserve, reservedIds } from './lib/reservations.mjs';
import { parseLinks } from './lib/state.mjs';
import { buildQueue } from './queue.mjs';

const temp = () => fs.mkdtempSync(path.join(os.tmpdir(), 'reservations-'));
const at = new Date('2026-12-16T12:00:00Z');

test('a reserved id is refused to everyone but its executor, until released', () => {
  const root = temp();
  reserve(root, { executor: 'codex', pack: 'salt', items: ['BL-1', 'BL-2'], today: at });
  assert.throws(() => refuseReserved(root, ['BL-1'], undefined), /reserved for codex/);
  refuseReserved(root, ['BL-1'], 'codex');
  assert.throws(() => reserve(root, { executor: 'other', pack: 'x', items: ['BL-2'], today: at }), /already reserved/);
  assert.throws(() => release(root, { pack: 'salt', items: ['BL-1'], reason: ' ', today: at }), /needs a reason/);
  release(root, { pack: 'salt', items: ['BL-1'], reason: 'harness gone', today: at });
  refuseReserved(root, ['BL-1'], undefined);
  assert.throws(() => refuseReserved(root, ['BL-2']), /reserved for codex/);
  assert.equal(readReservations(root).reservations.length, 2);
});

test('an expired lease is flagged but still holds', () => {
  const root = temp();
  reserve(root, { executor: 'codex', pack: 'p', items: ['BL-1'], days: 1, today: at });
  assert.equal(reservedIds(readReservations(root), new Date('2026-12-20')).get('BL-1').expired, true);
});

test('two-part ids such as sweep and feature ids can be claimed', () => {
  assert.deepEqual(parseLinks({ bl: 'BL-CF-05,SWP-1123-1' }).backlog, ['BL-CF-05', 'SWP-1123-1']);
  assert.throws(() => parseLinks({ bl: 'SWP' }), /Invalid --bl/);
});

test('the queue never offers a reserved item', () => {
  const backlogText = '## Planned now\n- [ ] **BL-1** one\n- [ ] **BL-2** two\n';
  const queue = buildQueue({ backlogText, reserved: new Map([['BL-1', {}]]) });
  assert.deepEqual(queue.ready.map((r) => r.id), ['BL-2']);
});
