import { test } from 'node:test';
import assert from 'node:assert/strict';
import { consistencyDiffs } from './gate/consistency.mjs';

// FID-5: the screen the owner found on 5 Dec 2026, lines in reading order.
const struck = ['Disk space', 'Free', 'Not read', 'Recordings use', '135 MB of 2 GB allowed', 'Recordings use 135 MB, and may use up to 2 GB. The drive has 312.6 GB free.'];

test('FID-5 "Not read" beside a drive the same screen says has 312.6 GB free fails', () => {
  const hits = consistencyDiffs(struck);
  assert.equal(hits.length, 1);
  assert.match(hits[0].built, /R1 unread beside read: Free: Not read/);
  assert.equal(hits[0].severity, 'FAIL');
});

test('FID-5 the card saying "Not read" with a free-space number under it fails', () => {
  const hits = consistencyDiffs(['Disk space', 'Not read', '57% free. Recording stops below 10% free.']);
  assert.ok(hits.some((hit) => hit.built.startsWith('R2')));
});

test('FID-5 a consistent screen passes, and a floor is not a free reading', () => {
  const ok = ['Disk space', 'All fine', '63% free. Recording stops below 10% free.', 'Drive', 'D:', 'Free', '63% (349.6 GB)', 'Stops writing below', '10% free',
    'Recordings use 100 MB, and may use up to 2 GB. The drive has 349.6 GB free.'];
  assert.deepEqual(consistencyDiffs(ok), []);
});

test('FID-5 one measure shown with two numbers fails', () => {
  const hits = consistencyDiffs(['63% free. Recording stops below 10% free.', 'Free', '57% (312.6 GB)', 'The drive has 349.6 GB free.']);
  assert.ok(hits.some((hit) => hit.built.startsWith('R3 free percent')));
  assert.ok(hits.some((hit) => hit.built.startsWith('R3 free GB')));
});

test('FID-5 a row that is unread with nothing else said about it passes', () => {
  assert.deepEqual(consistencyDiffs(['Signs in with', 'Not read', 'Reads', 'Health numbers only']), []);
  assert.deepEqual(consistencyDiffs(['Disk space', 'Not read', 'The recorder does not report this.']), []);
});
