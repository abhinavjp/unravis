// Lists the next Must and Should items nobody is visibly working on. Read-only.
// Run it from a checkout of origin/develop:  node <path-to-this-file> [--limit N] [--id BL-123]
// It re-reads today's BACKLOG.md, work items and open pull requests, so the snapshot's status is never trusted alone.
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const arg = (name) => { const i = process.argv.indexOf(name); return i > 0 ? process.argv[i + 1] : ''; };
const data = JSON.parse(readFileSync(fileURLToPath(new URL('groomed.json', import.meta.url)), 'utf8'));
const has = (text, id) => new RegExp(`(?<![\\w-])${id}(?![\\w-])`, 'i').test(text);
const lines = readFileSync('docs/BACKLOG.md', 'utf8').split(/\r?\n/);
const open = new Set(lines.filter((l) => l.startsWith('- [ ]')).map((l) => (l.match(/^- \[ \] (?:\*\*)?([\w-]+)/) ?? [])[1]));
let prs;
try {
  prs = JSON.parse(execFileSync('gh', ['pr', 'list', '--state', 'open', '--limit', '200', '--json', 'number,title,headRefName'], { encoding: 'utf8' }));
} catch {
  console.error('STOP: cannot list open pull requests (is `gh` installed and signed in?). Claims cannot be checked, so do not claim anything.');
  process.exit(1);
}
const work = (existsSync('.forge') ? readdirSync('.forge') : []).flatMap((name) => {
  const file = `.forge/${name}/state.json`;
  if (!existsSync(file)) return [];
  const s = JSON.parse(readFileSync(file, 'utf8'));
  return (s.links?.backlog ?? []).map((id) => ({ id, name, stage: s.stage }));
});
const holders = (id) => [
  ...prs.filter((p) => has(`${p.title} ${p.headRefName}`, id)).map((p) => `open PR ${p.number}`),
  ...work.filter((w) => w.id === id).map((w) => `work item ${w.name} (${w.stage}; may be finished, check its PR)`),
];

// Lines that say they are waiting on a person are not ready to build.
const GATED = /wizard answer|waits? for (?:the )?(?:owner|nachi)|needs (?:the )?(?:owner|nachi)|owner (?:answer|go|decision) (?:is )?(?:open|needed|owed|pending)|open (?:owner )?(?:wizard|question)/i;
const gated = new Set(lines.filter((l) => l.startsWith('- [ ]') && GATED.test(l)).map((l) => (l.match(/^- \[ \] (?:\*\*)?([\w-]+)/) ?? [])[1]));

if (arg('--id')) {
  const item = data.items.find((i) => i.id === arg('--id'));
  if (!item) { console.log('Not in the snapshot: read its line in docs/BACKLOG.md.'); process.exit(0); }
  console.log(JSON.stringify({ ...item, stillOpen: open.has(item.id), waitsOnOwner: gated.has(item.id), heldBy: holders(item.id) }, null, 2));
  process.exit(0);
}
const rank = { Must: 0, Should: 1 };
const ready = data.items
  .filter((i) => i.moscow in rank && ['Unclaimed', 'Partial'].includes(i.status) && open.has(i.id) && !gated.has(i.id) && !holders(i.id).length)
  .filter((i) => !i.depends.some((d) => open.has(d)) && !/only the owner|same work as|probably obsolete/i.test(i.flag ?? ''))
  // Requirements-audit lines (BL-AUD) quote broad owner wishes; they need scoping first, so they come after concrete items.
  .sort((a, b) => rank[a.moscow] - rank[b.moscow] || Number(a.id.startsWith('BL-AUD')) - Number(b.id.startsWith('BL-AUD')) || (a.status === 'Partial' ? 0 : 1) - (b.status === 'Partial' ? 0 : 1) || (a.rc || 'rc.999').localeCompare(b.rc || 'rc.999', 'en', { numeric: true }));
console.log(`${ready.length} ready items (snapshot ${data.head.slice(0, 9)}; claims checked now)`);
for (const i of ready.slice(0, Number(arg('--limit') || 15))) console.log(`${i.id}\t${i.moscow}\t${i.status}\t${i.rc || '-'}\t${i.title}`);
