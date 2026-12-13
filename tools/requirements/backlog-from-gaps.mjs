#!/usr/bin/env node
// Turns every owner requirement that is requested/approved but not delivered into one backlog line (BL-AUD-nnn), with owner thread, priority and rc tag.
//   node tools/requirements/backlog-from-gaps.mjs docs/audit/requirements.jsonl [--append docs/BACKLOG.md] [--scope docs/requirements/rc-scope.json]
import { readFileSync, appendFileSync, writeFileSync } from 'node:fs';
const [, , file, ...rest] = process.argv; const g = k => (rest.includes(k) ? rest[rest.indexOf(k) + 1] : null);
const reqs = readFileSync(file, 'utf8').split('\n').filter(Boolean).map(JSON.parse).filter(x => x.id.startsWith('OWN-'));
const BAD = new Set(['partial', 'missing', 'untracked-not-found', 'closed-without-code', 'disputed', 'untracked', 'merged-not-released']);
const backlogText = existsBacklog(g('--append'));
function existsBacklog(p) { try { return readFileSync(p, 'utf8'); } catch { return ''; } }
const ownerOf = r => {
  const t = `${r.subject} ${r.requirement}`.toLowerCase();
  if (r.area === 'factory' || /\bci\b|pipeline|release manager|factory|promote|rc cycle|gate|wizard html|decision wizard/.test(t)) return 'Run the factory improvement loop';
  if (/install|service|recorder|doctor|reliab|elevat|uac/.test(t)) return 'Harden Blackbox recorder reliability';
  if (/\bcli\b|\bmcp\b|code mode|parity/.test(t)) return 'Audit CLI, MCP and Code Mode gaps';
  return 'Backlog build and releases';
};
const DELIVERED_BY_AUDIT = /C28jtQcDpXhE/; // the traceability ask is what this change builds
const gaps = reqs.filter(r => BAD.has(r.trace) && !DELIVERED_BY_AUDIT.test(r.id)).sort((a, b) => a.approved.at.localeCompare(b.approved.at));
const prio = r => (r.owner_scope === 'immediate' ? 'Must' : ['approval', 'decision'].includes(r.owner_kind) ? 'Should' : 'Could');
const rcOf = r => (r.area === 'factory' ? '' : r.owner_scope === 'immediate' ? ', rc.91' : ['approval', 'decision'].includes(r.owner_kind) ? ', rc.92' : ', rc.93');
let next = Math.max(0, ...[...backlogText.matchAll(/BL-AUD-(\d+)/g)].map(m => Number(m[1]))) + 1;
const lines = []; const have = new Set([...backlogText.matchAll(/audit ref (OWN-[\w#-]+)/g)].map(m => m[1]));
for (const r of gaps) {
  if (have.has(r.id)) continue;
  const id = `BL-AUD-${String(next++).padStart(3, '0')}`;
  lines.push(`- [ ] **${id}** [${prio(r)}, requirements audit 2026-12-13${rcOf(r)}, owner thread: ${ownerOf(r)}, ${r.trace}] ${r.subject}. Owner words (${r.approved.at.slice(0, 16).replace('T', ' ')} UTC, ${r.approved.ref}): "${r.quote.replace(/"/g, "'")}". What is missing: ${(r.gap || r.why).replace(/\s+/g, ' ')}${r.covering_item ? ` Covering item: ${r.covering_item}.` : ' No backlog item existed.'} Done when: the behaviour is in the packaged build and its markers are in rc-scope.json (docs/requirements/README.md). audit ref ${r.id}`);
}
const all = readFileSync(file, 'utf8').split('\n').filter(Boolean).map(JSON.parse);
for (const r of all.filter(x => x.id.startsWith('SCREEN-') && x.trace === 'partial' && !have.has(x.id))) {
  const id = `BL-AUD-${String(next++).padStart(3, '0')}`; const pct = r.subject.match(/\((\d+)%/)[1];
  lines.push(`- [ ] **${id}** [Should, requirements audit 2026-12-13, rc.92, owner thread: Backlog build and releases, partial] Approved prototype ${r.source.ref} is only ${pct}% present in rc.90 (${r.subject.replace(/^prototype text present in rc\.\d+: /, '')}). ${r.gated ? '' : 'No fidelity gate covers it. '}Text the prototype shows and the binary lacks, first 25: ${r.gap.replace(/\s+/g, ' ')}. Build what the approved prototype shows or record each omission as an owner-cited deviation (docs/prototypes/drift). Done when: docs/requirements/screens.json minPct for it is raised to at least 95 or each remaining string is a cited deviation. audit ref ${r.id}`);
}
const head = `\n## Requirements audit 2026-12-13: asked or approved by the owner, not delivered (docs/audit/REQUIREMENTS-TRACE.md; nothing here needs a new owner decision)\n\n`;
if (g('--append')) appendFileSync(g('--append'), (head + lines.join('\n') + '\n').replace(/\n/g, '\r\n')); else console.log(lines.join('\n'));
console.error(`${lines.length} lines`);
