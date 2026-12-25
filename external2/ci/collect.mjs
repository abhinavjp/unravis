// CI vehicle only (external2/fidelity-ci, never merged into develop). Copies the evidence a reviewer has to open into a small tree that a
// job commits to the external2/evidence branch: the gate's JSON and HTML, every image a sheet or the delta page shows, and every shot
// of a state that did not pass; or, for the specs, the screenshots and error-context.md of each test. Traces and videos are left out.
// Usage: node collect.mjs gate <out-dir> <dest> | node collect.mjs specs <e2e-dir> <dest>. Stops copying images past MAX_BYTES and lists the rest.
import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { gzipSync } from 'node:zlib';

const MAX_BYTES = 500 * 1024 * 1024;
const [mode, from, to] = process.argv.slice(2);
let bytes = 0;
const skipped = [];
const copied = new Set();
const copy = (rel, base = from) => {
  if (copied.has(rel)) return;
  const src = path.join(base, rel);
  if (!existsSync(src) || !statSync(src).isFile()) return;
  const size = statSync(src).size;
  if (/\.(png|jpe?g|webp)$/i.test(rel) && bytes + size > MAX_BYTES) { skipped.push(rel); return; }
  bytes += size;
  copied.add(rel);
  mkdirSync(path.dirname(path.join(to, rel)), { recursive: true });
  // GitHub refuses a file over 100 MB: a large report goes in gzipped (gunzip it to read it).
  if (size > 90 * 1024 * 1024) { writeFileSync(path.join(to, rel + '.gz'), gzipSync(readFileSync(src), { level: 9 })); return; }
  cpSync(src, path.join(to, rel));
};
const walk = (dir, out = []) => {
  if (!existsSync(dir)) return out;
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) walk(p, out); else out.push(p);
  }
  return out;
};

if (mode === 'gate') {
  const files = walk(from).map((f) => path.relative(from, f));
  for (const f of files) if (/\.(json|html|txt|log|md)$/i.test(f) && !f.includes(path.sep + 'cache' + path.sep)) copy(f);
  // The pictures of every review sheet first: a reviewer has to see each of them before a sheet's verdict is recorded, and the
  // cap below would otherwise drop most of them.
  const sheetReport = existsSync(path.join(from, 'report.json')) ? JSON.parse(readFileSync(path.join(from, 'report.json'), 'utf8')) : null;
  for (const sheet of Object.values(sheetReport?.sheets ?? {})) for (const e of sheet.entries ?? []) if (e.shot) copy(path.normalize(e.shot));
  // Every image an HTML page of the run shows, relative to that page.
  for (const f of files.filter((f) => f.endsWith('.html'))) {
    const html = readFileSync(path.join(from, f), 'utf8');
    for (const m of html.matchAll(/<img[^>]*\ssrc="([^"]+)"/g)) {
      const rel = path.normalize(path.join(path.dirname(f), decodeURIComponent(m[1])));
      if (!rel.startsWith('..')) copy(rel);
    }
  }
  // Every shot of a state that did not pass, or that has a failing difference.
  const report = existsSync(path.join(from, 'report.json')) ? JSON.parse(readFileSync(path.join(from, 'report.json'), 'utf8')) : null;
  for (const s of report?.states ?? []) {
    if (s.status === 'PASS' && !(s.diffs ?? []).some((d) => d.severity === 'FAIL')) continue;
    for (const side of ['pair', 'proto', 'built']) if (s.shots?.[side]) copy(s.shots[side]);
  }
} else if (mode === 'verdicts') {
  for (const f of ['report.json', 'verdicts.json', 'report.html']) copy(f);
} else if (mode === 'specs') {
  for (const f of walk(from).map((f) => path.relative(from, f))) {
    if (/(^|\/)node_modules\//.test(f) || /\.(zip|webm)$/i.test(f)) continue;
    if (/^report\//.test(f) || (/^test-results\//.test(f) && /\.(png|md|json)$/i.test(f))) copy(f);
  }
} else {
  throw new Error('mode is gate or specs');
}
mkdirSync(to, { recursive: true });
writeFileSync(path.join(to, 'COLLECTED.txt'), copied.size + ' files, ' + Math.round(bytes / 1048576) + ' MB\n' +
  (skipped.length ? 'Not copied (over ' + MAX_BYTES / 1048576 + ' MB):\n' + skipped.join('\n') + '\n' : ''));
console.log('collected ' + copied.size + ' files, ' + Math.round(bytes / 1048576) + ' MB, skipped ' + skipped.length);
