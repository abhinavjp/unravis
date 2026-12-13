#!/usr/bin/env node
// Deterministic candidate matching: owner requirement statements -> backlog items (TF-IDF), with shipping facts per item.
//   node tools/requirements/match.mjs <classified-dir> <out-dir> [ref=origin/develop]
import { readFileSync, readdirSync, writeFileSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { commitToRc, blCommits, parseBacklog, mentions } from './lib/sources.mjs';

const [, , cdir, out, ref = 'origin/develop'] = process.argv;
const STOP = new Set('the a an and or of to in on for is are be it this that with as at by from not no do does should must can will we you i they have has had was were so if then than when where which what how why all any each every also more most only into out up down over under again unravis nachi blackbox'.split(' '));
const tok = s => (s.toLowerCase().match(/[a-z][a-z0-9-]{2,}/g) ?? []).filter(w => !STOP.has(w));
const reqs = readdirSync(cdir).filter(f => f.endsWith('.jsonl')).flatMap(f => readFileSync(join(cdir, f), 'utf8').split('\n').filter(Boolean).map(JSON.parse));
const items = parseBacklog();
const rcMap = commitToRc(); const bc = blCommits(ref, rcMap);
const tests = mentions(['tools/e2e', 'internal', 'cmd', 'tools/ci', 'web/src'], ['_test.go', '.spec.ts', '.test.ts', 'test.mjs', '.test.tsx']);
const protos = mentions(['docs/prototypes', 'web/prototype'], ['.md', '.html', '.json']);
const facts = new Map();
for (const i of items) {
  const c = bc.get(i.id) ?? []; const code = c.filter(x => x.code > 0 && x.inSubject); // body-only mentions are not implementation evidence
  const rcs = code.map(x => x.rc).filter(Boolean);
  facts.set(i.id, { id: i.id, ticked: i.ticked, targetRc: i.targetRc, tag: i.tag, commits: c.length, codeCommits: code.length, implFiles: [...new Set(code.flatMap(x => x.fileList).filter(f => !/^(docs|\.forge|\.claude)\//.test(f)).map(f => f.replace(/\/[^/]+$/, '/*')))].slice(0, 6), implSha: code.slice(0, 3).map(x => x.sha.slice(0, 8)), testFileList: (tests.get(i.id) ?? []).slice(0, 4), firstCodeRc: rcs.length ? Math.min(...rcs) : null, mergedUnreleased: code.some(x => !x.rc), testCommits: c.filter(x => x.tests > 0).length, testFiles: (tests.get(i.id) ?? []).length, protoFiles: (protos.get(i.id) ?? []).slice(0, 3), text: i.text.slice(0, 600), line: i.line });
}
const docs = items.map(i => ({ id: i.id, t: tok(i.text) }));
const df = new Map(); for (const d of docs) for (const w of new Set(d.t)) df.set(w, (df.get(w) ?? 0) + 1);
const idf = w => Math.log(1 + docs.length / (1 + (df.get(w) ?? 0)));
const vec = ws => { const m = new Map(); for (const w of ws) m.set(w, (m.get(w) ?? 0) + 1); let n = 0; for (const [w, c] of m) { const v = (1 + Math.log(c)) * idf(w); m.set(w, v); n += v * v; } return { m, n: Math.sqrt(n) || 1 }; };
const dv = docs.map(d => ({ id: d.id, ...vec(d.t) }));
const rows = [];
for (const r of reqs) {
  const v = vec(tok(`${r.subject} ${r.requirement} ${r.quote}`));
  const explicit = new Set([...(r.bl ?? [])].filter(id => facts.has(id)));
  const scored = dv.map(d => { let s = 0; for (const [w, x] of v.m) { const y = d.m.get(w); if (y) s += x * y; } return { id: d.id, s: s / (v.n * d.n) + (explicit.has(d.id) ? 1 : 0) }; })
    .sort((a, b) => b.s - a.s).slice(0, 5).filter(x => x.s > 0.08);
  rows.push({ ...r, candidates: scored.map(x => ({ ...facts.get(x.id), score: +x.s.toFixed(3) })) });
}
mkdirSync(out, { recursive: true });
writeFileSync(join(out, 'candidates.jsonl'), rows.map(r => JSON.stringify(r)).join('\n'));
writeFileSync(join(out, 'bl-facts.json'), JSON.stringify([...facts.values()]));
console.log(`${rows.length} requirements, ${rows.filter(r => r.candidates.length).length} with candidates, ${facts.size} backlog items`);
