import test from 'node:test';
import assert from 'node:assert/strict';
import { imageDependencies } from './gate/runtime.mjs';
import { pictureDifference, pictureFailure, pictureLimit } from './gate/region.mjs';
import { pictureBaselines, pictureLimitFor } from './gates/blackbox-status/picture-baselines.mjs';
import * as gate from './gates/blackbox-status/index.mjs';

const { PNG } = await imageDependencies();
const image = () => { const p = new PNG({ width: 400, height: 300 }); p.data.fill(255); return p; };
const paint = (png, x, y, w, h) => { for (let r = y; r < y + h; r++) for (let c = x; c < x + w; c++) png.data.set([0, 0, 0, 255], 4 * (r * png.width + c)); };
const regions = { body: { x: 0, y: 0, width: 400, height: 300 } };
// n isolated 8x8 patches, each changing exactly one block.
const withBlocks = (n) => { const built = image(); for (let i = 0; i < n; i++) paint(built, 16 + 24 * i, 16, 8, 8); return built; };
const judge = (screenId, n) => {
  const limit = pictureLimitFor(screenId);
  const result = pictureDifference({ PNG, protoImage: image(), builtImage: withBlocks(n), protoRegions: regions, builtRegions: regions, limit });
  assert.equal(result.changed, n);
  return pictureFailure(result, limit);
};

test('default limit is 2 blocks', () => assert.equal(pictureLimit.blocks, 2));

test('pictureLimitFor matches by prefix with a hash suffix', () => {
  assert.equal(pictureLimitFor('redis-1a2b3c').blocks, 3);
  assert.equal(pictureLimitFor('disk-space-form-all-drives-every-drive-in-this-pc-including-ab12').blocks, 3);
  assert.equal(pictureLimitFor('recorder-form-recommended-process-list-iis-log-catalogue-iis-ff00').blocks, 5);
  assert.equal(pictureLimitFor('mongodb-9f9f').blocks, 3);
  assert.deepEqual(pictureLimitFor('redis-1a2b3c'), { ...pictureLimit, blocks: 3, measured: true });
});

test('an unknown screen keeps the default and is never lowered', () => {
  for (const id of ['overview-abc', 'disk-space-abc', 'recorder-abc', undefined, '']) assert.equal(pictureLimitFor(id).blocks, pictureLimit.blocks);
  assert.equal(pictureLimitFor('x', { ...pictureLimit, blocks: 4 }).blocks, 4);
  for (const [prefix, blocks] of pictureBaselines) assert.ok(blocks >= pictureLimit.blocks, prefix);
});

test('the gate exports pictureLimitFor', () => assert.equal(gate.pictureLimitFor, pictureLimitFor));

test('baseline-3 screen: 3 changed blocks pass, 6 fail with the baseline note', () => {
  const id = 'disk-space-form-all-drives-every-drive-in-this-pc-including-ab12';
  assert.equal(judge(id, 3), null);
  const failure = judge(id, 6);
  assert.match(failure.detail, /^6 blocks of 8x8 px outside the text differ \(limit 3\) \(measured baseline for this screen\)/);
});

test('an unknown screen fails at 3 changed blocks, without the baseline note', () => {
  const failure = judge('overview-abc', 3);
  assert.match(failure.detail, /\(limit 2\)/);
  assert.doesNotMatch(failure.detail, /measured baseline/);
});

test('the screens with a measured anti-aliasing difference get their baseline, longer SQL guide prefixes first', () => {
  assert.equal(pictureLimitFor('sql-server-guide-give-the-login-access').blocks, 5);
  assert.equal(pictureLimitFor('sql-server-guide-create-the-login-first').blocks, 5);
  assert.equal(pictureLimitFor('sql-server').blocks, 6);
  assert.equal(pictureLimitFor('gaps').blocks, 4);
  assert.equal(pictureLimitFor('time-zone').blocks, 4);
  assert.equal(pictureLimitFor('case').blocks, 2);
  // 'sql-server' is also the start of the SQL forms and the other guides, which keep the default.
  assert.equal(pictureLimitFor('sql-server-form-standard-the-13-windows-counters-and-the-7-a-70a4c1').blocks, 3);
  assert.equal(pictureLimitFor('sql-server-guide-ask-a-sql-server-admin').blocks, 2);
  assert.equal(pictureLimitFor('gaps-extra').blocks, 2);
});

test('SQL "Use a saved connection" form: "(example)" label baseline of 11 blocks, other SQL screens unchanged', () => {
  const prefix = 'sql-server-form-use-a-saved-connection-server-name-authentic';
  for (const suffix of ['-b915cc', '-7be07c']) assert.equal(pictureLimitFor(prefix + suffix).blocks, 11);
  assert.equal(judge(prefix + '-b915cc', 11), null);
  assert.ok(judge(prefix + '-b915cc', 12));
  assert.equal(pictureLimitFor(prefix + '-251891').blocks, 2, 'the other variant of the form keeps the default');
  assert.equal(pictureLimitFor('sql-server-guide-give-the-login-access-ab12').blocks, 5);
  assert.equal(pictureLimitFor('sql-server').blocks, 6);
});

test('a cover (sticky footer, open modal) is hidden on both sides, whichever side it sits on', () => {
  const limit = pictureLimitFor('case');
  const proto = image();
  const built = image();
  // The built page has a footer-like block that the prototype page lacks, and the prototype has a different block elsewhere.
  for (let i = 0; i < 6; i++) paint(built, 16 + 24 * i, 250, 8, 8);
  for (let i = 0; i < 6; i++) paint(proto, 16 + 24 * i, 100, 8, 8);
  const without = pictureDifference({ PNG, protoImage: proto, builtImage: built, protoRegions: regions, builtRegions: regions, limit });
  assert.ok(pictureFailure(without, limit));
  const covered = pictureDifference({ PNG, protoImage: proto, builtImage: built, protoRegions: regions, builtRegions: regions, limit,
    protoCovers: [{ x: 0, y: 96, width: 400, height: 16 }], builtCovers: [{ x: 0, y: 246, width: 400, height: 16 }] });
  assert.equal(covered.changed, 0);
  assert.equal(pictureFailure(covered, limit), null);
});
