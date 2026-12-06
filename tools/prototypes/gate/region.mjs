// Picture check: each side is cropped to the region the snapshot says the screen occupies, so the page behind a dialog never counts.
import { pixelDifference } from './incremental.mjs';

// Placeholder, to be tuned. A gate may override it with gate.pictureLimit.
export const pictureLimit = { delta: 24, fraction: 0.0005 };

const percent = (fraction) => (100 * fraction).toFixed(3);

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

export function pictureDifference({ PNG, protoImage, builtImage, protoRegions, builtRegions, limit = pictureLimit }) {
  const proto = unionBox(protoRegions, protoImage.width, protoImage.height);
  const built = unionBox(builtRegions, builtImage.width, builtImage.height);
  if (!proto || !built) return { checked: false, reason: 'no region' };
  const width = Math.min(proto.width, built.width);
  const height = Math.min(proto.height, built.height);
  const sizeDiffers = proto.width !== built.width || proto.height !== built.height;
  const { changed, total, fraction } = pixelDifference(
    cropImage(PNG, protoImage, { ...proto, width, height }), cropImage(PNG, builtImage, { ...built, width, height }), { delta: limit.delta });
  return { checked: true, boxes: { proto, built }, sizeDiffers, width, height, changed, total, fraction };
}

export function pictureFailure(result, limit = pictureLimit) {
  if (!result.checked || result.fraction <= limit.fraction) return null;
  return { kind: 'picture', proto: null, built: null, severity: 'FAIL',
    detail: result.changed + ' of ' + result.total + ' pixels (' + percent(result.fraction) + '%) in the screen differ; limit ' + percent(limit.fraction) + '%' };
}
