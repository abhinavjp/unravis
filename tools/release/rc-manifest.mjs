import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { scopeItems, parseTarget, checkReleaseScope } from './check-release-scope.mjs';
import { groupItems, checkFeatureGroups, parseAllowances } from './check-feature-groups.mjs';
import { rcStatus } from './rc-status.mjs';
import { parseBacklog, blCommits, git } from '../requirements/lib/sources.mjs';

const order = (a,b) => a < b ? -1 : a > b ? 1 : 0;
const clean = s => String(s ?? '').replace(/\s+/g, ' ').trim();
const idPattern = /\b(?:BL-(?:[A-Z]+-)?\d+[a-z]?(?:\.\d+)?|[A-Z][A-Z0-9]*-\d+)\b/g;

// All inputs are injectable; the CLI supplies the same readers used by the other gates.
export function manifest({ backlogText, scope, target, ref = 'origin/develop', now, commits = () => [], backlogRecords = [], requirements = [], groups = groupItems(backlogText), allowances = [] }) {
  if (typeof backlogText !== 'string' || !scope || Array.isArray(scope) || typeof scope !== 'object' || !parseTarget(target) || !Number.isFinite(Date.parse(now))) throw Error('invalid manifest input');
  const parsed = scopeItems(backlogText), lines = backlogText.split(/\r?\n/), byId = new Map(), scopes = new Map(), approved = new Map();
  for (const it of parsed) { if (byId.has(it.id)) throw Error(`duplicate backlog item ${it.id}`); byId.set(it.id, it); }
  for (const [key, val] of Object.entries(scope)) if (/^rc\.\d+$/.test(key)) {
    if (!val || !Array.isArray(val.items)) throw Error(`invalid scope ${key}`);
    for (const item of val.items) { if (!item || typeof item.id !== 'string' || !item.id) throw Error(`invalid item in ${key}`); if (!scopes.has(item.id)) scopes.set(item.id, []); scopes.get(item.id).push({ ...item, rc: Number(key.slice(3)) }); }
  }
  for (const r of requirements) if (r && r.approved) {
    const id = r.covering_item || r.source?.backlog || r.id;
    if (typeof id === 'string' && id) { if (!approved.has(id)) approved.set(id, []); approved.get(id).push(r); }
  }
  const bodies = new Map(parsed.map(it => { let body = lines[it.line - 1]; for (let i = it.line; i < lines.length && /^\s+\S/.test(lines[i]); i++) body += ' ' + lines[i].trim(); return [it.id, body]; }));
  const records = new Map(backlogRecords.map(x => [x.id, x]));
  const ids = new Set([...parsed.filter(x => !x.merged && !x.dropped).map(x => x.id), ...scopes.keys(), ...approved.keys(), ...groups.map(x => x.id)]);
  const status = rcStatus({ backlogText, scope, target, ref, now, commits, preflight: true });
  const statusMap = new Map(status.items.map(x => [x.id, x]));
  const groupMap = new Map(groups.map(x => [x.id, x]));
  const items = [...ids].sort(order).map(id => {
    const it = byId.get(id), body = bodies.get(id) ?? '', rs = scopes.get(id) ?? [], group = groupMap.get(id), mates = group ? groups.filter(x => x.group === group.group && x.id !== id).map(x => x.id).sort(order) : [];
    const ownerAsk = !!(it?.ownerAsk || records.get(id)?.ownerAsk || approved.has(id));
    const cls = it?.must || ownerAsk || rs.some(x => x.rc <= target) || statusMap.get(id)?.class === 'Blocker' ? 'Blocker' : 'Target';
    const commit = (commits(id) ?? []).find(c => c.code > 0 && (c.subject.match(/\bBL-(?:[A-Z]+-)?\d+[a-z]?(?:\.\d+)?\b/g) ?? []).includes(id));
    const state = !it ? 'unknown' : it.merged ? 'merged' : it.dropped ? 'dropped' : 'open';
    const title = clean(body.replace(/^\s*- \[[ xX~]\] \*{0,2}[^\s*]+\*{0,2}\s*/, '').replace(/^\[[^\]]*\]\s*/, '').split(/\s*;\s*(?:Merged|Moved|Dropped|Owner-ack|Test):/)[0]) || rs[0]?.title || approved.get(id)?.[0]?.subject || id;
    const moves = [...body.matchAll(/\bMoved:\s*rc\.(\d+)\s*->\s*rc\.(\d+)/gi)];
    const deps = [...body.matchAll(/\b(?:Depends on|Depends|Needs|After):\s*([^.;]+)/gi)].flatMap(m => { const text = clean(m[1]); const ids = [...text.matchAll(idPattern)].map(x => x[0]); return ids.length ? ids : /^(?:none|n\/a)$/i.test(text) ? [] : [text]; });
    const approvals = status.preflight.approvals.filter(x => x.id === id).map(x => x.line);
    if (/\b(?:safety approval|safety review|safety sign.?off)\b/i.test(body)) approvals.push('safety approval or review');
    if (/\bOwner-ack:/i.test(body)) approvals.push('Owner-ack recorded; owner decision required for further moves');
    return { id, title, rc: it?.rc ?? null, scopeRc: rs.map(x => x.rc).sort((a,b) => a-b), class: cls, state, commit: commit ? { sha: commit.sha.slice(0,7), subject: commit.subject } : null, group: group?.group ?? null, groupMembers: mates, groupMemberStates: mates.map(id => ({ id, state: groups.find(g => g.id === id)?.state ?? 'unknown' })), dependencies: [...new Set(deps)].sort(order).map(x => ({ id:x })), approvalsNeeded: [...new Set(approvals)], deferrals: (body.match(/\bMoved:/gi) ?? []).length, priority: (body.match(/\bMoved:/gi) ?? []).length >= 2 ? 'raised' : 'normal', ownerDecision: (body.match(/\bMoved:/gi) ?? []).length >= 3 && cls === 'Target' ? 'needs an owner decision' : null, findings: [], _moves: moves.map(m => [Number(m[1]),Number(m[2])]), _ownerAsk: ownerAsk };
  });
  const map = new Map(items.map(x => [x.id,x]));
  for (const x of items) {
    const it = byId.get(x.id), rs = scopes.get(x.id) ?? [], add = (code, detail) => x.findings.push({ code, detail });
    const taggedMate = x.groupMembers.some(id => byId.get(id)?.rc != null);
    if (x.rc === null && (rs.length || x._ownerAsk || it?.ownerAck || taggedMate)) add('MISSING-TAG', 'approved, scoped, owner-requested, acknowledged, or grouped with a tagged item without a backlog rc tag');
    const promises = [x.rc, ...x.scopeRc].filter(n => n !== null);
    if (x.state === 'open' && promises.some(n => n <= target) && !x.commit) add('NO-IMPLEMENTATION', `no implementing commit on ${ref}`);
    if (new Set(x.scopeRc).size > 1) add('CONFLICT', 'item appears in multiple rc scopes');
    if (x.rc !== null && x.scopeRc.some(n => n !== x.rc)) add('CONFLICT', 'backlog tag differs from scope');
    if ((x.state === 'dropped' || /\bDropped:/i.test(bodies.get(x.id) ?? '')) && rs.length) add('CONFLICT', 'dropped item is in scope');
    for (const id of x.groupMembers) { const y = map.get(id), xr = x.rc ?? x.scopeRc[0], yr = y?.rc ?? y?.scopeRc[0]; if (xr != null && yr != null && xr !== yr && ![...x._moves, ...y._moves].some(([a,b]) => (a === xr && b === yr) || (a === yr && b === xr))) add('CONFLICT', `group member ${id} is promised to rc.${yr} without a matching move`); }
    for (const d of x.dependencies) { const dep = map.get(d.id) ?? (byId.has(d.id) ? { state: byId.get(d.id).merged ? 'merged' : byId.get(d.id).dropped ? 'dropped' : 'open', rc: byId.get(d.id).rc, scopeRc: (scopes.get(d.id) ?? []).map(v => v.rc) } : null); d.state = dep?.state ?? 'unknown'; d.rc = dep?.rc ?? dep?.scopeRc?.[0] ?? null; if (d.state !== 'merged' && !((x.rc ?? x.scopeRc[0]) != null && d.rc !== null && d.rc <= (x.rc ?? x.scopeRc[0]))) add('UNRESOLVED-DEP', `${d.id} is ${d.state} and not promised by this item's rc`); }
  }
  // A dependency chain in either direction prevents automatic movement: its schedule needs review.
  const neighbors = new Map(items.map(x => [x.id,new Set()]));
  for (const x of items) { for (const d of x.dependencies) if (neighbors.has(d.id)) { neighbors.get(x.id).add(d.id); neighbors.get(d.id).add(x.id); } for (const id of x.groupMembers) if (neighbors.has(id)) { neighbors.get(x.id).add(id); neighbors.get(id).add(x.id); } }
  const proposals = [];
  for (const x of items) {
    if (x.class !== 'Target' || x.state !== 'open' || x.rc === null || x.rc > target || x.commit || x.deferrals >= 3 || x.approvalsNeeded.length || x.groupMembers.some(id => map.get(id)?.class === 'Blocker')) continue;
    const visited = new Set([x.id]), queue = [x.id]; while (queue.length) for (const id of neighbors.get(queue.shift()) ?? []) if (!visited.has(id)) { visited.add(id); queue.push(id); }
    if ([...visited].some(id => { const y = map.get(id); return y && (y.findings.some(f => f.code === 'UNRESOLVED-DEP') || (id !== x.id && (y.class === 'Blocker' || (y.rc !== null && y.rc <= target)))); })) continue;
    proposals.push({ id:x.id, from:x.rc, to:target+1, justification:`no commit on ${ref} names ${x.id} by slot; Target; no dependent chain in rc.${target}`, timesDeferred:x.deferrals+1, date:now.slice(0,10) });
  }
  for (const x of items) { delete x._moves; delete x._ownerAsk; }
  items.sort((a,b) => order(a.class === 'Blocker' && a.findings.length ? 0 : 1, b.class === 'Blocker' && b.findings.length ? 0 : 1) || order(a.id,b.id));
  const counts = Object.fromEntries(['MISSING-TAG','NO-IMPLEMENTATION','UNRESOLVED-DEP','CONFLICT'].map(code => [code, items.reduce((n,x) => n + x.findings.filter(f => f.code === code).length,0)]));
  return { target, ref, generated:now, counts, exitCode:items.some(x => x.class === 'Blocker' && x.findings.length) ? 1 : 0, dependencyFields: /\b(?:Depends on|Depends|Needs|After):/i.test(backlogText) ? 'Declared dependency fields and group relations' : 'No declared dependency fields in backlog; group relations only', featureGroups:checkFeatureGroups({backlogText, allowances, today:now.slice(0,10)}), scopeCheck:checkReleaseScope({backlogText,target}), items, proposals };
}

export function applyProposals(backlogText, proposals, target) {
  const lines = backlogText.split(/\r?\n/), originals = new Map(scopeItems(backlogText).map(x => [x.id,x]));
  for (const p of proposals) { const it = originals.get(p.id); if (!it || it.rc !== p.from || it.must || it.ownerAsk || it.merged || it.dropped) throw Error(`unsafe proposal ${p.id}`); let line = lines[it.line-1]; const tag = /^(\s*- \[[ xX~]\] \*{0,2}[^\s*]+\*{0,2}\s*\[[^\]]*?)(\brc\.\d+)(?!\d)/i; if (!tag.test(line)) throw Error(`cannot edit tag for ${p.id}`); line = line.replace(tag, `$1rc.${p.to}`); let end = it.line-1; while (end+1 < lines.length && /^\s+\S/.test(lines[end+1])) end++; lines[it.line-1] = line; lines[end] += `; Moved: rc.${p.from} -> rc.${p.to}; ${p.justification}`; }
  const text = lines.join(backlogText.includes('\r\n') ? '\r\n' : '\n');
  const check = checkReleaseScope({backlogText:text, baseText:backlogText, target});
  for (const p of proposals) if (check.errors.some(e => e.startsWith(`${p.id} `))) throw Error(`scope checker rejected move for ${p.id}`);
  return text;
}
export function markdown(r) {
  const repeat = r.items.filter(x => x.deferrals >= 2).sort((a,b) => b.deferrals-a.deferrals || order(a.id,b.id));
  const escape = s => clean(s).replace(/\|/g,'\\|');
  return [`# RC ${r.target} manifest`, `Ref: ${r.ref}; generated: ${r.generated}`, r.dependencyFields, '', '## Repeatedly deferred', ...(repeat.length ? repeat.map(x => `- ${x.id}: ${x.deferrals} moves; priority ${x.priority}${x.ownerDecision ? `; ${x.ownerDecision}` : ''}`) : ['- none']), '', '## Items (Blocker findings first)', '| ID | Title | Tag | Scope | Class | State | Commit | Group and other members | Dependencies | Approvals needed | Findings |', '| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |', ...r.items.map(x => `| ${escape(x.id)} | ${escape(x.title)} | ${x.rc === null ? 'none' : `rc.${x.rc}`} | ${x.scopeRc.map(n=>`rc.${n}`).join(', ') || 'none'} | ${x.class} | ${x.state} | ${escape(x.commit ? `${x.commit.sha} ${x.commit.subject}` : 'none')} | ${escape(x.group ? `${x.group}: ${x.groupMemberStates.map(m => `${m.id} (${m.state})`).join(', ') || 'none'}` : 'none')} | ${escape(x.dependencies.map(d=>`${d.id} (${d.state}, ${d.rc === null ? 'no rc' : `rc.${d.rc}`})`).join('; ') || 'none')} | ${escape(x.approvalsNeeded.join('; ') || 'none')} | ${escape(x.findings.map(f=>`${f.code}: ${f.detail}`).join('; ') || 'none')} |`), '', '## Reschedule proposals', ...(r.proposals.length ? r.proposals.map(p=>`- ${p.id}: rc.${p.from} -> rc.${p.to}; ${p.justification}`) : ['- none']), ''].join('\n');
}
function main() {
  try {
    const args=process.argv.slice(2), opts={}, flags=new Set(['--json','--propose-reschedule','--apply']);
    for (let i=0;i<args.length;i++) { const k=args[i]; if (flags.has(k)) { opts[k]=true; continue; } if (!['--target','--ref','--now','--write','--log'].includes(k) || !args[i+1] || args[i+1].startsWith('--')) throw Error(`invalid option ${k}`); opts[k]=args[++i]; }
    if (opts['--apply'] && !opts['--propose-reschedule']) throw Error('--apply requires --propose-reschedule');
    const target=parseTarget(opts['--target']), now=opts['--now'] ?? new Date().toISOString(), ref=opts['--ref'] ?? 'origin/develop';
    if (!target || !Number.isFinite(Date.parse(now))) throw Error('invalid target or time');
    const backlogText=fs.readFileSync('docs/BACKLOG.md','utf8'), scope=JSON.parse(fs.readFileSync('docs/requirements/rc-scope.json','utf8'));
    for (const file of fs.readdirSync('docs/requirements').filter(f=>f.endsWith('.json')).sort()) JSON.parse(fs.readFileSync(path.join('docs/requirements',file),'utf8'));
    const requirements=fs.readFileSync('docs/audit/requirements.jsonl','utf8').split(/\r?\n/).filter(Boolean).map(line=>JSON.parse(line));
    const allowances=parseAllowances(fs.readFileSync('tools/release/partial-groups.txt','utf8'));
    git('rev-parse','--verify',`${ref}^{commit}`);
    const commitMap=blCommits(ref,new Map());
    const r=manifest({backlogText,scope,target,ref,now,requirements,allowances,backlogRecords:parseBacklog(),commits:id=>commitMap.get(id)});
    if (!opts['--propose-reschedule']) r.proposals=[];
    if (opts['--apply'] && r.proposals.length) {
      const logPath=opts['--log'] ?? 'docs/releases/RESCHEDULE-LOG.json', log=fs.existsSync(logPath) ? JSON.parse(fs.readFileSync(logPath,'utf8')) : [];
      if (!Array.isArray(log)) throw Error('reschedule log must be an array');
      const edited=applyProposals(backlogText,r.proposals,target);
      fs.mkdirSync(path.dirname(logPath),{recursive:true});
      fs.writeFileSync(logPath,JSON.stringify([...log,...r.proposals],null,2)+'\n');
      fs.writeFileSync('docs/BACKLOG.md',edited);
    }
    if (opts['--write']) fs.writeFileSync(opts['--write'],markdown(r));
    process.stdout.write(opts['--json'] ? JSON.stringify(r,null,2)+'\n' : markdown(r)); process.exitCode=r.exitCode;
  } catch(e) { console.error(`rc-manifest: cannot judge: ${clean(e.stderr || e.message || e)}`); process.exitCode=2; }
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
