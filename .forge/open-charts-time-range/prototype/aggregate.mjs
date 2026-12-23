// Real recorder files -> small JSON (10-min buckets). No process names leave the machine.
import fs from 'node:fs'; import path from 'node:path';
const dir = process.argv[2] || 'D:/UnravisBlackbox', STEP = 600e3;
const b = new Map(); let first = Infinity, last = 0, n = 0; const gaps = []; let prev = 0;
for (const f of fs.readdirSync(dir).filter(f => /^bb-\d{8}-\d\d\.ndjson$/.test(f)).sort()) {
  for (const line of fs.readFileSync(path.join(dir, f), 'utf8').split('\n')) {
    let s; try { s = JSON.parse(line); } catch { continue; }
    const t = Date.parse(s.t); if (!t) continue;
    n++; first = Math.min(first, t); last = Math.max(last, t);
    if (prev && t - prev > 60e3) gaps.push([prev, t]); prev = t;
    const k = Math.floor(t / STEP) * STEP, x = b.get(k) || [0, 0, 0, 0];
    x[0]++; x[1] += s.cpu || 0; x[2] += s.memCommitPct || 0; x[4] = (x[4] || 0) + (s.memCommitPct != null ? 1 : 0); x[3] += s.diskMs || 0; b.set(k, x);
  }
}
const pts = [...b].sort((a, c) => a[0] - c[0]).map(([t, [c, cpu, mem, disk, mc]]) => [t, +(cpu / c).toFixed(1), mc ? +(mem / mc).toFixed(1) : null, +(disk / c).toFixed(2), c]);
fs.writeFileSync(new URL('data.json', import.meta.url), JSON.stringify({ first, last, samples: n, keepDays: 7, step: STEP, gaps, pts }));
console.log({ n, buckets: pts.length, gaps: gaps.length, first: new Date(first).toISOString(), last: new Date(last).toISOString() });
