#!/usr/bin/env node
// Release-scope reconciliation: completeness BEFORE correctness.
// A release may not be cut while anything committed to it is absent from the code or from the built artifact.
// It does not look at tests or at the screens that exist; it starts from what SHOULD exist.
//   node tools/requirements/check.mjs --rc 91 [--exe path/to/unravis.exe] [--scope docs/requirements/rc-scope.json] [--ref HEAD] [--json]
// Rules:
//   S1 every backlog item whose tag says rc.N is in the scope file for rc.N, or has a cited deferral (owner message id).
//   S2 every scope item is implemented: a commit whose subject names the id and changes non-doc, non-test code is on the ref.
//   S3 every marker of every scope item (UI string, CLI verb, route) is present in the built artifact (--exe).
//   S4 every deferral and every scope approval cites an owner message id (cmsg_...) so "approved" is never a claim.
//   S5 prototype coverage may not fall below docs/requirements/screens.json baselines; mustHave strings must be present.
import { readFileSync, existsSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { blCommits, parseBacklog, git } from './lib/sources.mjs';
import { coverage, loadHaystack } from './proto-coverage.mjs';

export function check({ rc, exe, scopePath = 'docs/requirements/rc-scope.json', ref = 'HEAD', screensPath = 'docs/requirements/screens.json', backlogPath = 'docs/BACKLOG.md', commits, requireArtifact = false }) {
  const problems = [];
  const scopeAll = existsSync(scopePath) ? JSON.parse(readFileSync(scopePath, 'utf8')) : {};
  const scope = scopeAll[`rc.${rc}`] ?? { items: [], deferrals: [] };
  const inScope = new Map(scope.items.map(i => [i.id, i]));
  const deferred = new Map((scope.deferrals ?? []).map(d => [d.id, d]));
  const bc = commits ?? blCommits(ref, new Map());
  const backlog = parseBacklog(backlogPath);
  const cmsg = v => typeof v === 'string' && /^cmsg_[A-Za-z0-9]+$/.test(v);
  // S1
  for (const it of backlog) if (it.targetRc === rc && !it.ticked && !inScope.has(it.id) && !deferred.has(it.id))
    problems.push({ rule: 'S1', id: it.id, msg: `${it.id} is tagged rc.${rc} in the backlog but is neither in the rc.${rc} scope nor deferred with an owner citation (silently omitted)` });
  // S4
  const ownerIds = new Set(backlog.filter(b => b.ownerAsk).map(b => b.id));
  for (const d of scope.deferrals ?? []) if (!cmsg(d.ref) && !(d.ref === 'agent-plan' && !ownerIds.has(d.id))) problems.push({ rule: 'S4', id: d.id, msg: `deferral of ${d.id} cites no owner message id (cmsg_...); only an item the owner never asked for may be deferred as ref "agent-plan"` });
  for (const i of scope.items) if (!cmsg(i.approvedRef)) problems.push({ rule: 'S4', id: i.id, msg: `scope item ${i.id} cites no owner message id as its approval (approvedRef)` });
  // S2 / S3
  const hay = exe && existsSync(exe) ? loadHaystack(exe) : null;
  for (const i of scope.items) {
    if (i.kind !== 'doc' && /^BL-/.test(i.id)) {
      const c = (bc.get(i.id) ?? []).filter(x => x.code > 0 && x.inSubject);
      if (!c.length) problems.push({ rule: 'S2', id: i.id, msg: `${i.id} (${i.title ?? ''}) has no implementing commit: nothing in code changed under a commit that names it` });
    }
    for (const m of i.markers ?? []) {
      if (!hay) { if (requireArtifact) problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: marker "${m}" cannot be checked, no --exe given` }); continue; }
      const n = m.toLowerCase().replace(/\s+/g, ' ');
      if (!hay.includes(n)) problems.push({ rule: 'S3', id: i.id, msg: `${i.id}: "${m}" is not in the built artifact` });
    }
    if (!(i.markers ?? []).length && i.kind !== 'doc') problems.push({ rule: 'S3', id: i.id, msg: `${i.id} has no markers: say which UI string, CLI verb or route proves it shipped` });
  }
  // S5
  if (hay && existsSync(screensPath)) for (const s of JSON.parse(readFileSync(screensPath, 'utf8')).screens ?? []) {
    if (!existsSync(s.prototype)) { problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: prototype file ${s.prototype} is missing` }); continue; }
    const r = coverage(s.prototype, hay);
    if (r.pct < s.minPct) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: only ${r.pct}% of the approved prototype's text is in the artifact (baseline ${s.minPct}%)` });
    for (const m of s.mustHave ?? []) if (!hay.includes(m.toLowerCase())) problems.push({ rule: 'S5', id: s.slug, msg: `${s.slug}: approved text "${m}" is not in the artifact` });
  }
  return problems;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2); const g = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
  const rcArg = g('--rc'); const rc = rcArg === 'auto' ? Math.max(0, ...git('tag', '--list', 'v0.1.0-rc.*').split('\n').map(t => Number(t.split('rc.')[1])).filter(Number.isFinite)) + 1 : Number(rcArg); if (!rc) { console.error('usage: check.mjs --rc <n> [--exe <unravis.exe>] [--scope file] [--ref ref] [--json]'); process.exit(2); }
  const p = check({ rc, exe: g('--exe'), scopePath: g('--scope', 'docs/requirements/rc-scope.json'), ref: g('--ref', 'HEAD'), requireArtifact: a.includes('--require-artifact') });
  if (a.includes('--json')) console.log(JSON.stringify(p, null, 1)); else for (const x of p) console.error(`${x.rule} ${x.msg}`);
  console.log(p.length ? `rc.${rc} scope check FAILED: ${p.length} problem(s)` : `rc.${rc} scope check passed`);
  process.exit(p.length ? 1 : 0);
}
