// Picture check: each side is cropped to the region the snapshot says the screen occupies, so the page behind a dialog never counts.
// Text boxes are masked and a vertical scroll offset is tolerated, so only changes outside the text count.

// Placeholder, to be tuned. A gate may override it with gate.pictureLimit.
export const pictureLimit = { delta: 24, pixels: 24, band: 8, maxShift: 480, pad: 2 };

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

function bandCount(a, b, y, shiftedY, rows, delta) {
  let count = 0;
  for (let row = 0; row < rows; row++) {
    let at = 4 * ((y + row) * a.width);
    let to = 4 * ((shiftedY + row) * b.width);
    for (let x = 0; x < a.width; x++, at += 4, to += 4) {
      const sum = Math.abs(a.data[at] - b.data[to]) + Math.abs(a.data[at + 1] - b.data[to + 1]) + Math.abs(a.data[at + 2] - b.data[to + 2]);
      if (sum > delta) count++;
    }
  }
  return count;
}

export function pictureDifference({ PNG, protoImage, builtImage, protoRegions, builtRegions, protoText = [], builtText = [], limit = pictureLimit }) {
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
  let changed = 0;
  let total = 0;
  for (let y = 0; y + limit.band <= height; y += limit.band) {
    const fixed = bandCount(protoCrop, builtCrop, y, y, limit.band, limit.delta);
    const moved = shift && y + shift >= 0 && y + shift + limit.band <= height
      ? bandCount(protoCrop, builtCrop, y, y + shift, limit.band, limit.delta) : fixed;
    changed += Math.min(fixed, moved);
    total += limit.band * width;
  }
  return { checked: true, boxes: { proto, built }, sizeDiffers, shift, width, height, changed, total, fraction: total ? changed / total : 0, textMasked };
}

export function pictureFailure(result, limit = pictureLimit) {
  if (!result.checked || result.changed <= limit.pixels) return null;
  return { kind: 'picture', proto: null, built: null, severity: 'FAIL',
    detail: result.changed + ' pixels outside the text differ (limit ' + limit.pixels + ')' + (result.shift ? ', after allowing a scroll offset of ' + result.shift + ' px' : '') };
}
