#!/usr/bin/env node
// For owner requirements with weak/no backlog trace: find the git commits (after the ask) most similar to the requirement.
//   node tools/requirements/commit-candidates.mjs <requirements.jsonl> <out.jsonl> [ref]
import { readFileSync, writeFileSync } from 'node:fs';
import { git, commitToRc } from './lib/sources.mjs';
const [, , reqFile, outFile, ref = 'origin/develop'] = process.argv;
const STOP = new Set('the a an and or of to in on for is are be it this that with as at by from not no do does should must can will we you i they have has had was were so if then than when where which what how why all any each every also more most only into out up down over under again unravis blackbox merge pull request'.split(' '));
const tok = s => (s.toLowerCase().match(/[a-z][a-z0-9]{2,}/g) ?? []).filter(w => !STOP.has(w));
const rc = commitToRc();
const raw = git('log', ref, '--no-merges', '--format=%x01%H%x02%aI%x02%s%x02%b').split('\x01').filter(Boolean).map(r => { const [sha, date, subject, body = ''] = r.split('\x02'); return { sha, date, subject, rc: rc.get(sha) ?? null, t: tok(`${subject} ${subject} ${body.slice(0, 400)}`) }; });
const df = new Map(); for (const c of raw) for (const w of new Set(c.t)) df.set(w, (df.get(w) ?? 0) + 1);
const idf = w => Math.log(1 + raw.length / (1 + (df.get(w) ?? 0)));
const vec = ws => { const m = new Map(); for (const w of ws) m.set(w, (m.get(w) ?? 0) + 1); let n = 0; for (const [w, c] of m) { const v = (1 + Math.log(c)) * idf(w); m.set(w, v); n += v * v; } return { m, n: Math.sqrt(n) || 1 }; };
const cv = raw.map(c => ({ ...c, ...vec(c.t) }));
const reqs = readFileSync(reqFile, 'utf8').split('\n').filter(Boolean).map(JSON.parse);
const out = reqs.map(r => {
  const v = vec(tok(`${r.subject} ${r.requirement}`)); const since = r.approved?.at ?? '';
  const top = cv.filter(c => c.date >= since).map(c => { let s = 0; for (const [w, x] of v.m) { const y = c.m.get(w); if (y) s += x * y; } return { sha: c.sha.slice(0, 8), date: c.date.slice(0, 10), rc: c.rc, subject: c.subject.slice(0, 140), s: +(s / (v.n * c.n)).toFixed(3) }; }).sort((a, b) => b.s - a.s).slice(0, 4);
  return { id: r.id, t: since.slice(0, 10), subject: r.subject, requirement: r.requirement, quote: r.quote, commits: top };
});
writeFileSync(outFile, out.map(x => JSON.stringify(x)).join('\n'));
console.log(out.length);
