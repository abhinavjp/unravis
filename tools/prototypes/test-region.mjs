import test from 'node:test';
import assert from 'node:assert/strict';
import { imageDependencies } from './gate/runtime.mjs';
import { pictureDifference, pictureFailure, pictureLimit, unionBox } from './gate/region.mjs';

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
const compare = (protoImage, builtImage, protoRegions, builtRegions = protoRegions, extra = {}) =>
  pictureDifference({ PNG, protoImage, builtImage, protoRegions, builtRegions, ...extra });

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

test('glyph-like noise inside a text box is masked and outside it is counted', () => {
  const protoImage = image(300, 200);
  const builtImage = image(300, 200);
  for (let at = 0; at < 48; at += 8) {
    paint(protoImage, 16 + at, 18, 4, 12, [0, 0, 0]);
    if (at % 16 === 0) paint(builtImage, 20 + at, 18, 4, 12, [0, 0, 0]);
  }
  const masked = compare(protoImage, builtImage, box(0, 0, 200, 100), box(0, 0, 200, 100), { protoText: [[16, 16, 50, 16]], builtText: [[16, 16, 50, 16]] });
  assert.equal(masked.changed, 0);
  assert.equal(masked.textMasked, 2);
  assert.ok(compare(protoImage, builtImage, box(0, 0, 200, 100)).changed > pictureLimit.blocks);
});

test('a patch outside text is counted in blocks and judged against the block limit', () => {
  const built = image(300, 200);
  paint(built, 48, 16, 16, 8, [200, 0, 0]);
  const result = compare(image(300, 200), built, box(0, 0, 200, 100));
  assert.equal(result.changed, 2);
  assert.equal(result.blocks, 8);
  assert.equal(pictureFailure(result, { ...pictureLimit, blocks: 2 }), null);
  const failure = pictureFailure(result, { ...pictureLimit, blocks: 1 });
  assert.equal(failure.kind, 'picture');
  assert.equal(failure.severity, 'FAIL');
  assert.equal(failure.detail, '2 blocks of 8x8 px outside the text differ (limit 1), within the area x 48 y 16 w 16 h 8 of the prototype');
});

test('a small patch is under the default limit', () => {
  const built = image(500, 400);
  paint(built, 100, 100, 3, 3, [0, 0, 0]);
  const result = compare(image(500, 400), built, box(0, 0, 400, 300));
  assert.ok(result.changed <= 1);
  assert.equal(pictureFailure(result), null);
});

// A rectangle with a 1 px border; the built side has the edge anti-aliased differently (border grey, corners and a sub-pixel shift).
test('1 px anti-aliased edge noise passes', () => {
  const protoImage = image(400, 300);
  const builtImage = image(400, 300);
  paint(protoImage, 40, 40, 200, 100, [60, 60, 60]);
  paint(protoImage, 41, 41, 198, 98, [255, 255, 255]);
  paint(builtImage, 40, 40, 200, 100, [150, 150, 150]);
  paint(builtImage, 41, 41, 198, 98, [255, 255, 255]);
  paint(builtImage, 40, 40, 2, 2, [255, 255, 255]);
  paint(builtImage, 238, 138, 2, 2, [255, 255, 255]);
  const result = compare(protoImage, builtImage, box(0, 0, 400, 300));
  assert.ok(result.changed <= pictureLimit.blocks, 'changed ' + result.changed);
  assert.equal(pictureFailure(result), null);
});

test('a missing 12x12 dark tick fails, and so does the tick moved 3 px', () => {
  const protoImage = image(400, 300);
  const builtImage = image(400, 300);
  paint(protoImage, 102, 102, 12, 12, [20, 20, 20]);
  const missing = compare(protoImage, builtImage, box(0, 0, 400, 300));
  assert.ok(missing.changed >= 2, 'changed ' + missing.changed);
  assert.ok(pictureFailure(missing));
  paint(builtImage, 105, 102, 12, 12, [20, 20, 20]);
  const moved = compare(protoImage, builtImage, box(0, 0, 400, 300), box(0, 0, 400, 300), {});
  assert.ok(moved.changed > pictureLimit.blocks, 'changed ' + moved.changed);
  assert.ok(pictureFailure(moved));
});

test('the same content at different box offsets does not differ', () => {
  const proto = image(300, 200);
  const built = image(300, 200);
  paint(proto, 20, 5, 30, 20, [10, 120, 200]);
  paint(built, 20, 22, 30, 20, [10, 120, 200]);
  const result = compare(proto, built, box(16, 0, 100, 60), box(16, 17, 100, 60));
  assert.equal(result.sizeDiffers, false);
  assert.equal(result.changed, 0);
});

test('a change below the block delta is not counted', () => {
  const built = image(100, 100, [100, 100, 100]);
  paint(built, 0, 0, 100, 100, [103, 103, 103]);
  assert.equal(compare(image(100, 100, [100, 100, 100]), built, box(0, 0, 100, 100)).changed, 0);
});

test('unequal boxes are compared at the common minimum size', () => {
  const result = compare(image(300, 200), image(300, 200), box(0, 0, 200, 100), box(10, 10, 150, 120));
  assert.equal(result.sizeDiffers, true);
  assert.equal(result.width, 150);
  assert.equal(result.height, 100);
  assert.equal(result.total, 19 * 12);
});

test('a region missing on one side is not checked', () => {
  const result = compare(image(100, 100), image(100, 100), box(0, 0, 50, 50), {});
  assert.deepEqual(result, { checked: false, reason: 'no region' });
  assert.equal(pictureFailure(result), null);
});

// A fixed 40-row header, then irregular 10-row stripes; the built side is scrolled 30 rows.
const stripes = [[200, 30, 30], [30, 160, 40], [40, 60, 220], [230, 200, 40], [120, 120, 120], [20, 20, 20]];
function scrolled(offset, count = 29) {
  const png = image(300, 400);
  paint(png, 0, 0, 300, 40, [20, 40, 90]);
  for (let index = 0; index < count; index++) paint(png, 0, 40 + offset + 10 * index, 300, 10, stripes[(index * 7 + (index >> 1)) % 6]);
  paint(png, 0, 40 + offset + 150, 300, 6, [255, 0, 255]);
  return png;
}

test('a pure scroll offset is tolerated', () => {
  const result = compare(scrolled(0), scrolled(30), box(0, 0, 300, 400));
  assert.equal(result.shift, 30);
  assert.equal(result.changed, 0);
  assert.equal(pictureFailure(result), null);
});

test('a patch in the scrolled area is still counted', () => {
  const built = scrolled(30);
  paint(built, 100, 200, 16, 16, [0, 0, 0]);
  const result = compare(scrolled(0), built, box(0, 0, 300, 400));
  assert.equal(result.shift, 30);
  assert.ok(result.changed > pictureLimit.blocks);
  assert.match(pictureFailure(result).detail, /, after allowing a scroll offset of 30 px$/);
});

test('a true scroll offset of 16 with an estimate of 15 or 16 passes', () => {
  const result = compare(scrolled(0), scrolled(16), box(0, 0, 300, 400));
  assert.ok([15, 16].includes(result.shift), 'shift ' + result.shift);
  assert.equal(pictureFailure(result), null, 'changed ' + result.changed);
  // maxShift 15 forces the estimate to 15 while the true offset is 16.
  const off = compare(scrolled(0), scrolled(16), box(0, 0, 300, 400), box(0, 0, 300, 400), { limit: { ...pictureLimit, maxShift: 15 } });
  assert.equal(off.shift, 15);
  assert.equal(pictureFailure(off, { ...pictureLimit }), null, 'changed ' + off.changed);
});

test('the input images are not modified', () => {
  const protoImage = image(300, 200);
  const builtImage = image(300, 200, [250, 250, 250]);
  const before = [Buffer.from(protoImage.data), Buffer.from(builtImage.data)];
  const result = compare(protoImage, builtImage, box(0, 0, 200, 100), box(0, 0, 200, 100), { protoText: [[0, 0, 300, 200]], builtText: [[0, 0, 300, 200]] });
  assert.equal(result.textMasked, 2);
  assert.ok(protoImage.data.equals(before[0]));
  assert.ok(builtImage.data.equals(before[1]));
});

test('a whole-page scroll shift of 37 px passes', () => {
  const result = compare(scrolled(0, 24), scrolled(37, 24), box(0, 0, 300, 400));
  assert.equal(result.shift, 37);
  assert.equal(pictureFailure(result), null);
});

test('a sticky footer that does not shift while the body shifts passes', () => {
  const page = (offset) => {
    const png = scrolled(offset, 24);
    paint(png, 0, 372, 300, 28, [240, 240, 255]);
    paint(png, 20, 376, 60, 20, [0, 90, 0]);
    paint(png, 120, 380, 100, 12, [180, 0, 90]);
    return png;
  };
  const result = compare(page(0), page(30), box(0, 0, 300, 400));
  assert.equal(result.shift, 30);
  assert.equal(pictureFailure(result), null, 'changed ' + result.changed);
});

test('different glyph pixels inside a masked text box pass', () => {
  const protoImage = image(300, 200);
  const builtImage = image(300, 200);
  paint(protoImage, 22, 22, 30, 10, [0, 0, 0]);
  paint(builtImage, 30, 24, 20, 12, [0, 0, 0]);
  const text = [[20, 20, 40, 20]];
  const result = compare(protoImage, builtImage, box(0, 0, 200, 100), box(0, 0, 200, 100), { protoText: text, builtText: text });
  assert.equal(result.changed, 0);
  assert.equal(pictureFailure(result), null);
});

test('the check stays fast on a 1440x900 crop', () => {
  const protoImage = image(1440, 900);
  const builtImage = image(1440, 900);
  paint(builtImage, 300, 300, 400, 300, [90, 10, 10]);
  compare(protoImage, builtImage, box(0, 0, 1440, 900));
  const start = performance.now();
  compare(protoImage, builtImage, box(0, 0, 1440, 900));
  assert.ok(performance.now() - start < 200);
});
