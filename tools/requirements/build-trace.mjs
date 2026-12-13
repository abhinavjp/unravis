#!/usr/bin/env node
// Builds the requirements ledger and trace from: owner statements (classified), judged coverage, backlog facts
// (git: implementing commits, first rc, tests), prototype string coverage and the prototype registry.
//   node tools/requirements/build-trace.mjs --cache .audit-cache --out docs/audit
// Output: requirements.jsonl (one record per requirement), owner-rules.jsonl, REQUIREMENTS-TRACE.md, gaps.json
import { readFileSync, readdirSync, writeFileSync, existsSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';

const a = process.argv.slice(2); const arg = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
const cache = arg('--cache', '.audit-cache'), out = arg('--out', 'docs/audit'), latest = Number(arg('--latest-rc', 90));
const jl = f => (existsSync(f) ? readFileSync(f, 'utf8').split('\n').filter(Boolean).map(JSON.parse) : []);
const dirJl = d => (existsSync(d) ? readdirSync(d).filter(f => f.endsWith('.jsonl')).flatMap(f => jl(join(d, f))) : []);
const statements = dirJl(join(cache, 'classified'));
const judged = new Map(dirJl(join(cache, 'judged')).map(j => [j.msg, j]));
const verified = new Map(dirJl(join(cache, 'verified')).map(v => [v.id, v]));
const facts = new Map(JSON.parse(readFileSync(join(cache, 'match/bl-facts.json'), 'utf8')).map(f => [f.id, f]));
const protocov = existsSync(join(cache, 'protocov.json')) ? JSON.parse(readFileSync(join(cache, 'protocov.json'), 'utf8')) : [];
const registry = JSON.parse(readFileSync('docs/prototypes/registry.json', 'utf8')).screens.map(s => s.slug);

const kindOf = t => /\b(cli|command line|unravis-blackbox [a-z-]+)\b/i.test(t) ? 'cli' : /\bmcp\b/i.test(t) ? 'mcp'
  : /\bdefault|starts on|selected by default|ticked by default\b/i.test(t) ? 'default'
  : /\b(screen|dialog|page|pop-?up|wizard|window|modal|drawer|panel)\b/i.test(t) ? 'screen'
  : /\b(click|button|tick|checkbox|picker|select|toggle|tooltip|copy)\b/i.test(t) ? 'interaction'
  : /\b(state|empty|loading|error message|banner|badge)\b/i.test(t) ? 'state' : 'journey';

// Backlog item facts -> shipped state (evidence based, never from the tick alone)
function shipState(f, verdict) {
  if (!f) return { trace: 'untracked', status: 'planned', why: 'no backlog item carries this requirement' };
  const txt = f.text;
  if (/\(?DEFERRED\b|deferred, owner go|waits for the owner'?s go/i.test(txt)) return { trace: 'deferred', status: 'deferred', why: 'backlog marks it deferred' };
  if (/\bBLOCKED\b|blocked on|blocked by/i.test(txt)) return { trace: 'blocked', status: 'blocked', why: 'backlog marks it blocked' };
  if (f.codeCommits === 0) return { trace: f.ticked ? 'closed-without-code' : 'missing', status: 'planned', why: f.ticked ? 'ticked but no commit naming the id changes code' : 'no commit naming the id changes code' };
  if (f.mergedUnreleased && !f.firstCodeRc) return { trace: 'merged-not-released', status: 'planned', why: 'code merged to develop after the last rc' };
  if (verdict === 'partial') return { trace: 'partial', status: 'planned', why: 'built, but the owner statement asks for more than the item delivers' };
  if (/stays unticked|NOT live-verified|not built, not live|only the (backend|warn)/i.test(txt) && !f.ticked) return { trace: 'partial', status: 'planned', why: 'item text itself says part is not built or not live-verified' };
  return { trace: f.ticked ? 'shipped' : 'shipped-unverified', status: 'built', why: f.ticked ? 'code in rc and ticked' : 'code in rc; item not ticked (not live-verified)' };
}

const reqs = [], rules = [], seenBl = new Set();
for (const s of statements) {
  const j = judged.get(s.msg); const baseId = s.msg.replace(/^cmsg_0154i2a1DFEjyop1DCimMhQM/, '').slice(0, 14);
  const rec = { id: `OWN-${baseId}${s.msg.includes('#') ? '#' + s.msg.split('#')[1] : ''}`.replace('#', '-'), owner_kind: s.kind, area: s.area, scope: s.scope, subject: s.subject, requirement: s.requirement, quote: s.quote };
  if (!j || j.verdict === 'not_a_requirement') continue;
  if (j.verdict === 'process_only' || s.kind === 'rule' || s.area === 'ops') { rules.push({ ...rec, source: { type: 'decision', ref: s.msg }, approved: { by: 'nachi', at: s.t, ref: s.msg }, enforced_by: null }); continue; }
  const f = j.bl ? facts.get(j.bl) : null;
  const wiz = (s.quote + ' ' + s.subject).match(/\bBL-?(\d{3,4})\b/); const f2 = f ?? (wiz ? facts.get(`BL-${wiz[1]}`) : null);
  const st = j.verdict === 'none' && !f2 ? shipState(null) : shipState(f2, j.verdict);
  if (f2) seenBl.add(f2.id);
  const v = verified.get(rec.id); let tr = s.kind === 'rejection' ? 'rejected-by-owner' : st.trace, stat = s.kind === 'rejection' ? 'unapproved' : st.status, why = st.why, shippedRc = f2?.firstCodeRc ? `rc.${f2.firstCodeRc}` : null, gap = j.gap || '';
  const selfContradicted = f2 && !f2.ticked && /\bnot built\b|\btoday the [^.]{0,80}\b(start|show|ask|refus)/i.test(f2.text);
  if (v && !(selfContradicted && v.verdict === 'delivered') && ['untracked', 'missing', 'closed-without-code', 'partial'].includes(st.trace) && s.kind !== 'rejection') {
    const hasSha = /\b[0-9a-f]{7,40}\b/.test(v.evidence);
    const m = v.verdict === 'delivered' && f2 && st.trace !== 'untracked' ? (hasSha ? ['delivered-untraced', 'built'] : ['disputed', 'planned']) : { delivered: ['shipped-unverified', 'built'], partial: ['partial', 'planned'], not_found: [st.trace === 'untracked' ? 'untracked-not-found' : st.trace, 'planned'], superseded: ['superseded', 'deferred'], one_off: ['one-off', 'built'] }[v.verdict];
    if (m) { tr = m[0]; stat = m[1]; why = (tr === 'disputed' ? 'DISPUTED (backlog item has no implementing commit but a checker claims delivery without a commit; needs a packaged-app test): ' : tr === 'delivered-untraced' ? 'delivered, but no commit names the backlog id: ' : 'git/binary check: ') + v.evidence; if (v.rc) shippedRc = `rc.${v.rc}`; if (v.gap) gap = v.gap; }
  }
  reqs.push({
    id: rec.id, kind: kindOf(`${s.subject} ${s.requirement}`),
    source: { type: s.kind === 'decision' || s.kind === 'approval' ? 'decision' : 'backlog', ref: s.msg.split('#')[0], backlog: f2?.id ?? null },
    approved: { by: 'nachi', at: s.t, ref: s.msg.split('#')[0], how: s.kind },
    release: f2?.targetRc ? `rc.${f2.targetRc}` : null,
    status: stat,
    impl: f2?.implFiles ?? [], test: f2?.testFileList ?? [], evidence: [...(f2?.implSha ?? []).map(x => `commit:${x}`), ...(f2?.protoFiles ?? [])],
    trace: tr, shipped_rc: shippedRc,
    owner_scope: s.scope, owner_kind: s.kind, area: s.area, subject: s.subject, requirement: s.requirement, quote: s.quote,
    covering_item: f2?.id ?? null, gap, why, judge: j.verdict, confidence: j.verdict === 'none' ? 'candidate' : 'matched',
  });
}
// backlog items that no owner statement reached: tracked work, approval = the item says owner ask
for (const f of facts.values()) {
  if (seenBl.has(f.id)) continue;
  const st = shipState(f); const ownerAsk = /owner (ask|request|decision|order|rule|wish)|approved/i.test(f.text);
  reqs.push({ id: f.id, kind: kindOf(f.text), source: { type: 'backlog', ref: `docs/BACKLOG.md:${f.line}`, backlog: f.id },
    approved: ownerAsk ? { by: 'nachi', at: (f.text.match(/20\d\d-\d\d-\d\d/) ?? [null])[0], ref: 'backlog text says owner ask', how: 'backlog' } : { by: null, at: null, ref: null },
    release: f.targetRc ? `rc.${f.targetRc}` : null, status: !ownerAsk && st.status !== 'built' ? 'unapproved' : st.status,
    impl: f.implFiles, test: f.testFileList, evidence: [...f.implSha.map(x => `commit:${x}`), ...f.protoFiles],
    trace: st.trace, shipped_rc: f.firstCodeRc ? `rc.${f.firstCodeRc}` : null, subject: f.text.replace(/^\[[^\]]*\]\s*/, '').slice(0, 100), why: st.why, covering_item: f.id, confidence: 'backlog' });
}
// screens: every prototype's strings must exist in the artifact; each registry gap is its own requirement
for (const p of protocov) {
  const slug = p.prototype.split('/').pop().replace(/-?PROTOTYPE\.html$|\.html$/, '');
  const gated = registry.some(r => p.prototype.includes(r) || slug.includes(r));
  reqs.push({ id: `SCREEN-${slug}`, kind: 'screen', source: { type: 'prototype', ref: p.prototype }, approved: { by: 'nachi', at: null, ref: 'approved prototype (see docs/prototypes/contracts)', how: 'prototype' },
    release: null, status: p.pct >= 95 ? 'built' : 'planned', impl: [], test: [], evidence: [p.prototype], trace: p.pct >= 95 ? 'shipped-unverified' : 'partial',
    shipped_rc: `rc.${latest}`, subject: `prototype text present in rc.${latest}: ${p.found}/${p.total} (${p.pct}%)`, why: gated ? 'fidelity gate registered' : 'NOT in the fidelity registry: no gate checks this screen',
    gap: p.missingStrings.slice(0, 25).join(' | '), gated, confidence: 'string-scan' });
}
mkdirSync(out, { recursive: true });
writeFileSync(join(out, 'requirements.jsonl'), reqs.map(r => JSON.stringify(r)).join('\n') + '\n');
writeFileSync(join(out, 'owner-rules.jsonl'), rules.map(r => JSON.stringify(r)).join('\n') + '\n');
const count = (arr, k) => arr.reduce((m, r) => (m[r[k]] = (m[r[k]] ?? 0) + 1, m), {});
const summary = { total: reqs.length, byTrace: count(reqs, 'trace'), byStatus: count(reqs, 'status'), ownerStatements: statements.length, rules: rules.length, latest };
writeFileSync(join(out, 'summary.json'), JSON.stringify(summary, null, 1));
console.log(JSON.stringify(summary));
