// A project's look, as data: { name, accent, ground, ink, font, radius, logo }. Everything is optional.
// The page needs readable text whatever the project picks, so the colours are worked out here and the contrast is
// enforced by code: a pale or dark accent is moved until text on it reads, never trusted as given.
import { requireValid } from './util.mjs';

export const DEFAULT_ACCENT = '#ffd23f'; // highlighter pen
const FONTS = {
  legible: '"Atkinson Hyperlegible Next","Atkinson Hyperlegible","Segoe UI",system-ui,sans-serif',
  system: 'system-ui,-apple-system,"Segoe UI",Roboto,sans-serif',
  serif: 'Charter,"Bitstream Charter","Iowan Old Style",Cambria,Georgia,serif',
};
const KEYS = { name: isText, accent: isHex, ground: isHex, ink: isHex, font: (v) => Object.hasOwn(FONTS, v), radius: (v) => Number.isInteger(v) && v >= 0 && v <= 20,
  logo: (v) => isText(v) && /^data:image\/(?:png|jpeg|webp|svg\+xml)[;,]/u.test(v) && v.length < 200000 };
function isText(v) { return typeof v === 'string' && v.trim().length > 0; }
function isHex(v) { return typeof v === 'string' && /^#[0-9a-f]{6}$/iu.test(v); }

export function themeProblems(theme) {
  if (theme === undefined || theme === null) return [];
  if (typeof theme !== 'object' || Array.isArray(theme)) return ['theme must be an object'];
  return Object.entries(theme).flatMap(([key, value]) => (!KEYS[key] ? [`theme.${key} is not a theme setting (${Object.keys(KEYS).join(', ')})`]
    : KEYS[key](value) ? [] : [`theme.${key} has an invalid value`]));
}

// ---------- colour maths: sRGB hex <-> OKLCH, and WCAG 2 contrast ----------
const channels = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
const toLinear = (c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const toGamma = (c) => (c <= 0.0031308 ? c * 12.92 : 1.055 * c ** (1 / 2.4) - 0.055);
export function contrast(a, b) {
  const lum = (hex) => { const [r, g, bl] = channels(hex).map(toLinear); return 0.2126 * r + 0.7152 * g + 0.0722 * bl; };
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}
function toLch(hex) {
  const [r, g, b] = channels(hex).map(toLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return { L: 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, C: Math.hypot(A, B), H: Math.atan2(B, A) };
}
function toHex({ L, C, H }) {
  for (let c = C; ; c -= 0.005) { // less colour until it exists on a screen
    const a = Math.max(c, 0) * Math.cos(H), b = Math.max(c, 0) * Math.sin(H);
    const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3, m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3, s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
    const rgb = [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s];
    if (c <= 0 || rgb.every((v) => v >= -0.0005 && v <= 1.0005)) {
      return '#' + rgb.map((v) => Math.round(Math.min(1, Math.max(0, toGamma(Math.min(1, Math.max(0, v))))) * 255).toString(16).padStart(2, '0')).join('');
    }
  }
}
// Lightens or darkens a colour until it reaches the contrast against another one.
function reach(hex, against, ratio) {
  const lch = toLch(hex), up = contrast('#ffffff', against) > contrast('#000000', against) ? 0.01 : -0.01;
  let out = hex;
  for (let i = 0; i < 100 && contrast(out, against) < ratio; i++) { lch.L = Math.min(1, Math.max(0, lch.L + up)); out = toHex(lch); }
  return out;
}

// A ground in the middle of the range suits neither black nor white text: move it to the nearer end.
function settle(ground) {
  const lch = toLch(ground), by = lch.L >= 0.6 ? 0.01 : -0.01;
  let out = ground;
  while (Math.max(contrast(out, '#ffffff'), contrast(out, '#000000')) < 14) { lch.L += by; lch.C = Math.max(0, lch.C - 0.002); out = toHex(lch); }
  return out;
}

export function palette(theme = {}) {
  const problems = themeProblems(theme);
  requireValid(!problems.length, problems.join('\n'));
  const accent = toLch(theme.accent ?? DEFAULT_ACCENT), H = accent.H, tint = Math.min(accent.C, 0.012);
  const mode = (dark) => {
    const bg = dark ? toHex({ L: 0.205, C: tint, H }) : settle(theme.ground ?? '#ffffff');
    const flip = !dark && contrast('#ffffff', bg) > contrast('#000000', bg); // a dark ground chosen by the project
    const night = dark || flip;
    const ink = reach(!dark && theme.ink ? theme.ink : night ? '#f3f4f6' : '#191b1f', bg, 12);
    const step = (by) => { const c = toLch(bg); return toHex({ L: night ? c.L + by : c.L - by, C: c.C, H: c.H }); };
    const mark = reach(toHex({ L: Math.max(accent.L, 0.82), C: Math.min(accent.C, 0.17), H }), '#191b1f', 9);
    return { bg, surface: step(night ? 0.035 : 0.018), sunk: step(night ? 0.07 : 0.045), line: step(night ? 0.13 : 0.13),
      ink, muted: reach(step(night ? 0.55 : 0.5), step(0.07), 5), edge: reach(step(night ? 0.35 : 0.35), bg, 3.2),
      mark, 'on-mark': '#191b1f', 'mark-soft': toHex(night ? { L: 0.32, C: Math.min(accent.C, 0.05), H } : { L: 0.972, C: Math.min(accent.C, 0.04), H }),
      warn: reach(night ? '#ffb86b' : '#8a4b00', step(0.07), 5), 'warn-soft': night ? '#3a2a14' : '#fff1dc',
      bad: reach(night ? '#ff9a8f' : '#a3231a', step(0.07), 5), 'bad-soft': night ? '#3f1f1c' : '#ffe9e6' };
  };
  return { light: mode(false), dark: mode(true) };
}

export function themeCss(theme = {}) {
  const { light, dark } = palette(theme);
  const vars = (set) => Object.entries(set).map(([key, value]) => `--${key}:${value}`).join(';');
  const shared = `--font:${FONTS[theme.font ?? 'legible']};--radius:${theme.radius ?? 10}px`;
  return `:root{color-scheme:light;${shared};${vars(light)}}\n@media (prefers-color-scheme:dark){:root:not([data-theme=light]){color-scheme:dark;${vars(dark)}}}\n:root[data-theme=dark]{color-scheme:dark;${vars(dark)}}`;
}
