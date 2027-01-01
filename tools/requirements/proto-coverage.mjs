#!/usr/bin/env node
// Completeness-first check: does everything an approved prototype SHOWS exist in the shipped artifact?
// Extracts the UI strings (buttons, labels, headings, options, table heads, aria/placeholder/title text and
// UI-sounding string literals in script) from each prototype and looks for them in the built binary.
// It never looks at tests or built screens first: a screen that was never built shows up as missing strings.
//   node tools/requirements/proto-coverage.mjs --exe <unravis.exe> [--json out.json] [prototype.html ...]
import { readFileSync, writeFileSync } from 'node:fs';

export const norm = s => s.replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;|&apos;/g, "'").replace(/&nbsp;/g, ' ')
  .replace(/[‘’]/g, "'").replace(/[“”]/g, '"').replace(/\\u2019/g, "'").replace(/\\(['"`])/g, '$1').replace(/\s+/g, ' ').trim().toLowerCase();

const TAGS = 'button|label|h[1-6]|th|legend|summary|option|a|figcaption|dt|caption|li|p|span|div|td';
const strip = h => h.replace(/<[^>]+>/g, ' ');

export function extractStrings(html) {
  const out = new Map(); // normalized -> original
  const add = (raw, kind) => {
    const t = norm(strip(raw));
    if (t.length < 5 || t.length > 120) return;
    if (!/[a-z]{3}/.test(t) || /^[\d\s.,:%/\-–]+$/.test(t)) return;
    if (/prototype|pretend|owner decision|decisions for the owner|not part of unravis|mock|fake data|sample data|real names and ports|colour theme|layout unconfirmed/.test(t)) return;
    if (/[{}<>]|=>|function|var\(|px;|rgba?\(|\.(js|css|png|svg)\b|^#|data-|aria-|\$\{/.test(t)) return;
    if (!out.has(t)) out.set(t, { text: raw.replace(/\s+/g, ' ').trim().slice(0, 120), kind });
  };
  const body = html.replace(/<style[\s\S]*?<\/style>/gi, '');
  const scripts = [...body.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/gi)].map(m => m[1]);
  const markup = body.replace(/<script[\s\S]*?<\/script>/gi, '');
  for (const m of markup.matchAll(new RegExp(`<(${TAGS})\\b[^>]*>([\\s\\S]*?)</\\1>`, 'gi'))) {
    const inner = m[2]; if (/<(button|label|h[1-6]|th|p|div|ul|table|section|li)\b/i.test(inner)) continue; // leaf text only
    add(inner, m[1].toLowerCase());
  }
  for (const m of markup.matchAll(/\b(?:aria-label|placeholder|title|alt)="([^"]{5,120})"/gi)) add(m[1], 'attr');
  for (const s of scripts) for (const m of s.matchAll(/(["'`])((?:\\.|(?!\1)[^\\\n]){8,120})\1/g)) {
    const v = m[2]; if (/^[A-Z][a-z]+(\s|[,.'’!?-])/.test(v) && /\s/.test(v)) add(v, 'js');
  }
  return out;
}

export function coverage(htmlPath, haystack) {
  const strings = extractStrings(readFileSync(htmlPath, 'utf8'));
  const found = [], missing = [];
  for (const [n, meta] of strings) {
    const w = n.split(' '); const windows = []; if (w.length >= 5) for (let i = 0; i + 3 <= w.length; i++) windows.push(w.slice(i, i + 3).join(' '));
    const probes = [n, n.slice(0, Math.max(14, Math.floor(n.length * 0.6))), ...(w.length >= 5 ? [windows.filter(x => haystack.includes(x)).length >= Math.ceil(windows.length / 2) ? windows[0] : '\u0000'] : [])];
    (probes.some(p => p !== '\u0000' && (haystack.includes(p) || (p === windows[0] && w.length >= 5))) ? found : missing).push(meta.text);
  }
  return { prototype: htmlPath.replace(/\\/g, '/'), total: strings.size, found: found.length, missing: missing.length, pct: strings.size ? Math.round(100 * found.length / strings.size) : 100, missingStrings: missing };
}

// Only runs of printable text (6+ chars) are kept: a Go binary is 85% machine code, and searching all of it made every probe 8x slower with identical results (measured on rc.89: 51 MB -> 9 MB, 29 s -> 3.6 s for one prototype).
export function loadHaystack(exe) { return (readFileSync(exe, 'utf8').match(/[\t\r\n\x20-\x7e\u00a0-\ufffc]{6,}/g) ?? []).join('\n').toLowerCase().replace(/[\u2018\u2019]/g, "'").replace(/[\u201c\u201d]/g, '"').replace(/\\(['"`])/g, '$1').replace(/&amp;/g, '&').replace(/\s+/g, ' '); }

if (process.argv[1] && import.meta.url.endsWith(process.argv[1].replace(/\\/g, '/').split('/').pop())) {
  const a = process.argv.slice(2); const exe = a[a.indexOf('--exe') + 1]; const ji = a.indexOf('--json');
  const files = a.filter((x, i) => x.endsWith('.html') && a[i - 1] !== '--exe');
  const hay = loadHaystack(exe);
  const res = files.map(f => coverage(f, hay));
  for (const r of res) console.log(`${String(r.pct).padStart(3)}%  ${r.found}/${r.total}  ${r.prototype}`);
  if (ji >= 0) writeFileSync(a[ji + 1], JSON.stringify(res, null, 1));
}
