// Picture check: each side is cropped to the region the snapshot says the screen occupies, so the page behind a dialog never counts.
// Text boxes are masked and a vertical scroll offset is tolerated, so only changes outside the text count. Blocks (mean colour of 8x8 pixels) rather than pixels, so 1 px anti-aliasing noise cancels.

// `blocks` is the number of changed 8x8 blocks a state may have by default. A gate may override it with gate.pictureLimit, or per screen with gate.pictureLimitFor.
export const pictureLimit = { blockDelta: 70, blocks: 2, band: 8, block: 8, maxShift: 480, pad: 2 };

export function unionBox(regions, width, height) {
  let left = Infinity;
  let top = Infinity;
  let right = -Infinity;
  let bottom = -Infinity;
  for (const region of Object.values(regions ?? {})) {
    if (!region) continue;
    left = Math.min(left, region.x);
    top = Math.min(top, region.y);
    right = Math.max(right, region.x + region.width);
    bottom = Math.max(bottom, region.y + region.height);
  }
  if (!Number.isFinite(left + top + right + bottom)) return null;
  const x = Math.max(0, Math.round(left));
  const y = Math.max(0, Math.round(top));
  const x2 = Math.min(width, Math.round(right));
  const y2 = Math.min(height, Math.round(bottom));
  return x2 > x && y2 > y ? { x, y, width: x2 - x, height: y2 - y } : null;
}

export function cropImage(PNG, image, box) {
  const crop = new PNG({ width: box.width, height: box.height });
  PNG.bitblt(image, crop, box.x, box.y, box.width, box.height, 0, 0);
  return crop;
}

function rowLuminance(image) {
  const { width, height, data } = image;
  const rows = new Array(height);
  for (let y = 0; y < height; y++) {
    let sum = 0;
    for (let x = 0; x < width; x++) {
      const at = 4 * (y * width + x);
      sum += (data[at] + data[at + 1] + data[at + 2]) / 3;
    }
    rows[y] = sum / width;
  }
  return rows;
}

// Row profiles that already agree to within this many luminance levels on average are not scrolled; without the floor a small patch on a
// mostly blank screen is best "explained" by a shift that moves it out of the overlap, which would hide it.
const scrollFloor = 2;

// The integer shift s that best lines proto row y up with built row y + s.
function scrollShift(protoRows, builtRows, maxShift) {
  const height = Math.min(protoRows.length, builtRows.length);
  let best = 0;
  let bestCost = Infinity;
  for (let step = 0; step <= maxShift; step++) {
    for (const shift of step ? [step, -step] : [0]) {
      const from = Math.max(0, -shift);
      const to = Math.min(height, height - shift);
      if (to - from < 40) continue;
      let cost = 0;
      for (let y = from; y < to; y++) cost += Math.abs(protoRows[y] - builtRows[y + shift]);
      cost /= to - from;
      if (!shift && cost <= scrollFloor) return 0;
      if (cost < bestCost) { bestCost = cost; best = shift; }
    }
  }
  return best;
}

function maskText(image, boxes, origin, pad) {
  let painted = 0;
  for (const [bx, by, bw, bh] of boxes) {
    const left = Math.max(0, bx - origin.x - pad);
    const top = Math.max(0, by - origin.y - pad);
    const right = Math.min(image.width, bx - origin.x + bw + pad);
    const bottom = Math.min(image.height, by - origin.y + bh + pad);
    if (right <= left || bottom <= top) continue;
    painted++;
    for (let y = top; y < bottom; y++) {
      for (let x = left; x < right; x++) image.data.set([128, 128, 128, 255], 4 * (y * image.width + x));
    }
  }
  return painted;
}

// Per-block RGB sums of the rows y .. y + rows of an image, written to out (3 values per block, blocks of `size` columns, the last may be narrower).
function blockSums(data, width, y, rows, size, out) {
  out.fill(0);
  for (let row = 0; row < rows; row++) {
    let at = 4 * ((y + row) * width);
    for (let x = 0, block = 0; x < width; block++) {
      const end = Math.min(width, x + size);
      let r = 0;
      let g = 0;
      let b = 0;
      for (; x < end; x++, at += 4) { r += data[at]; g += data[at + 1]; b += data[at + 2]; }
      const o = 3 * block;
      out[o] += r; out[o + 1] += g; out[o + 2] += b;
    }
  }
}

// Compares the proto band at y with the built band at y + offset. A block changes when the summed |mean difference| over R, G, B exceeds blockDelta;
// the pixel count is the same on both sides, so the test is done on sums. Changed block columns are written to hits; returns their count.
function changedBlocks(a, b, widths, size, rows, blockDelta, hits) {
  let count = 0;
  for (let block = 0; block < widths.length; block++) {
    const o = 3 * block;
    const sum = Math.abs(a[o] - b[o]) + Math.abs(a[o + 1] - b[o + 1]) + Math.abs(a[o + 2] - b[o + 2]);
    if (sum > blockDelta * widths[block] * rows) { hits[count++] = block; }
  }
  return count;
}

export function pictureDifference({ PNG, protoImage, builtImage, protoRegions, builtRegions, protoText = [], builtText = [], protoCovers = [], builtCovers = [], limit = pictureLimit }) {
  const proto = unionBox(protoRegions, protoImage.width, protoImage.height);
  const built = unionBox(builtRegions, builtImage.width, builtImage.height);
  if (!proto || !built) return { checked: false, reason: 'no region' };
  const width = Math.min(proto.width, built.width);
  const height = Math.min(proto.height, built.height);
  const sizeDiffers = proto.width !== built.width || proto.height !== built.height;
  const protoCrop = cropImage(PNG, protoImage, { ...proto, width, height });
  const builtCrop = cropImage(PNG, builtImage, { ...built, width, height });
  const shift = scrollShift(rowLuminance(protoCrop), rowLuminance(builtCrop), limit.maxShift);
  const textMasked = maskText(protoCrop, protoText, proto, limit.pad) + maskText(builtCrop, builtText, built, limit.pad);
  // A cover (sticky footer, open modal) hides a different part of each page when the pages scroll differently: hide the same crop-relative area on both sides, whichever side it came from.
  const covered = [...protoCovers.map((c) => [c, proto]), ...builtCovers.map((c) => [c, built])].map(([c, origin]) => [Math.floor(c.x - origin.x), Math.floor(c.y - origin.y), Math.ceil(c.width) + 1, Math.ceil(c.height) + 1]);
  for (const area of covered) { maskText(protoCrop, [area], { x: 0, y: 0 }, 0); maskText(builtCrop, [area], { x: 0, y: 0 }, 0); }
  const { band, block: size, blockDelta } = limit;
  const columns = Math.ceil(width / size);
  const widths = Array.from({ length: columns }, (_, i) => Math.min(size, width - i * size));
  const protoSums = new Int32Array(3 * columns);
  const builtSums = new Int32Array(3 * columns);
  const hits = new Int32Array(columns);
  const bestHits = new Int32Array(columns);
  // The estimate can be 1 px off the true scroll offset, so allow +-1 px around it; with no shift only 0, so small real displacements are not absorbed.
  const offsets = shift ? [0, shift - 1, shift, shift + 1, -shift + 1, -shift, -shift - 1] : [0];
  let changed = 0;
  let total = 0;
  let left = Infinity;
  let top = Infinity;
  let right = -Infinity;
  let bottom = -Infinity;
  for (let y = 0; y + band <= height; y += band) {
    blockSums(protoCrop.data, width, y, band, size, protoSums);
    let best = Infinity;
    let bestCount = 0;
    for (const offset of offsets) {
      if (y + offset < 0 || y + offset + band > height) continue;
      blockSums(builtCrop.data, width, y + offset, band, size, builtSums);
      const count = changedBlocks(protoSums, builtSums, widths, size, band, blockDelta, hits);
      if (count < best) { best = count; bestCount = count; bestHits.set(hits); }
    }
    if (best === Infinity) best = 0;
    changed += best;
    total += columns;
    for (let i = 0; i < bestCount; i++) {
      const x = bestHits[i] * size;
      left = Math.min(left, x);
      right = Math.max(right, x + widths[bestHits[i]]);
      top = Math.min(top, y);
      bottom = Math.max(bottom, y + band);
    }
  }
  const changedBox = changed ? { x: proto.x + left, y: proto.y + top, width: right - left, height: bottom - top } : null;
  return { checked: true, boxes: { proto, built }, sizeDiffers, shift, width, height, blocks: size, changed, total, fraction: total ? changed / total : 0, textMasked, changedBox };
}

export function pictureFailure(result, limit = pictureLimit) {
  if (!result.checked || result.changed <= limit.blocks) return null;
  const at = result.changedBox;
  const where = at ? ', within the area x ' + at.x + ' y ' + at.y + ' w ' + at.width + ' h ' + at.height + ' of the prototype' : '';
  return { kind: 'picture', proto: null, built: null, severity: 'FAIL',
    detail: result.changed + ' blocks of ' + result.blocks + 'x' + result.blocks + ' px outside the text differ (limit ' + limit.blocks + ')' + (limit.measured ? ' (measured baseline for this screen)' : '') + where +
      (result.shift ? ', after allowing a scroll offset of ' + result.shift + ' px' : '') };
}
