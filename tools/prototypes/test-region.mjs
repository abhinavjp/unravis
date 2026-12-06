import test from 'node:test';
import assert from 'node:assert/strict';
import { imageDependencies } from './gate/runtime.mjs';
import { pictureDifference, pictureFailure, unionBox } from './gate/region.mjs';

const { PNG } = await imageDependencies();

function image(width, height, color = [255, 255, 255]) {
  const png = new PNG({ width, height });
  for (let at = 0; at < png.data.length; at += 4) png.data.set([...color, 255], at);
  return png;
}
function paint(png, x, y, width, height, color) {
  for (let row = y; row < y + height; row++) for (let column = x; column < x + width; column++) png.data.set([...color, 255], 4 * (row * png.width + column));
}
const box = (x, y, width, height) => ({ body: { x, y, width, height } });
const compare = (protoImage, builtImage, protoRegions, builtRegions = protoRegions, limit) =>
  pictureDifference({ PNG, protoImage, builtImage, protoRegions, builtRegions, ...(limit && { limit }) });

test('unionBox unions, rounds, clamps and returns null for none', () => {
  assert.deepEqual(unionBox({ header: { x: 10.4, y: -5, width: 100, height: 20 }, footer: { x: 0, y: 50, width: 80, height: 30.2 } }, 500, 500),
    { x: 0, y: 0, width: 110, height: 80 });
  assert.deepEqual(unionBox({ body: { x: 400, y: 0, width: 300, height: 50 }, header: undefined }, 500, 500), { x: 400, y: 0, width: 100, height: 50 });
  assert.equal(unionBox({}, 500, 500), null);
  assert.equal(unionBox({ body: { x: 600, y: 0, width: 10, height: 10 } }, 500, 500), null);
});

test('identical images do not differ', () => {
  const result = compare(image(300, 200), image(300, 200), box(0, 0, 200, 100));
  assert.equal(result.checked, true);
  assert.equal(result.changed, 0);
  assert.equal(pictureFailure(result), null);
});

test('a solid square is counted and judged against the limit', () => {
  const built = image(300, 200);
  paint(built, 50, 20, 10, 10, [200, 0, 0]);
  const result = compare(image(300, 200), built, box(0, 0, 200, 100));
  assert.equal(result.changed, 100);
  assert.equal(pictureFailure(result, { delta: 24, fraction: 0.01 }), null);
  const failure = pictureFailure(result, { delta: 24, fraction: 0.001 });
  assert.equal(failure.kind, 'picture');
  assert.equal(failure.severity, 'FAIL');
  assert.match(failure.detail, /^100 of 20000 pixels \(0\.500%\) in the screen differ; limit 0\.100%$/);
});

test('a small patch is caught only by a tight limit', () => {
  const built = image(500, 400);
  paint(built, 100, 100, 3, 3, [0, 0, 0]);
  const result = compare(image(500, 400), built, box(0, 0, 400, 300));
  assert.equal(result.changed, 9);
  assert.equal(result.fraction, 0.000075);
  assert.ok(pictureFailure(result, { delta: 24, fraction: 0.00005 }));
  assert.equal(pictureFailure(result, { delta: 24, fraction: 0.0005 }), null);
});

test('the same content at different offsets does not differ', () => {
  const proto = image(300, 200);
  const built = image(300, 200);
  paint(proto, 20, 5, 30, 20, [10, 120, 200]);
  paint(built, 20, 22, 30, 20, [10, 120, 200]);
  const result = compare(proto, built, box(16, 0, 100, 60), box(16, 17, 100, 60));
  assert.equal(result.sizeDiffers, false);
  assert.equal(result.changed, 0);
});

test('a change below the delta is not counted', () => {
  const built = image(100, 100, [100, 100, 100]);
  paint(built, 0, 0, 100, 100, [103, 103, 103]);
  assert.equal(compare(image(100, 100, [100, 100, 100]), built, box(0, 0, 100, 100)).changed, 0);
});

test('unequal boxes are compared at the common minimum size', () => {
  const result = compare(image(300, 200), image(300, 200), box(0, 0, 200, 100), box(10, 10, 150, 120));
  assert.equal(result.sizeDiffers, true);
  assert.equal(result.width, 150);
  assert.equal(result.height, 100);
  assert.equal(result.total, 15000);
});

test('a region missing on one side is not checked', () => {
  const result = compare(image(100, 100), image(100, 100), box(0, 0, 50, 50), {});
  assert.deepEqual(result, { checked: false, reason: 'no region' });
  assert.equal(pictureFailure(result), null);
});
