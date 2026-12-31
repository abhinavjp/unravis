// The external harness's work list: only the items reserved for it, with today's state. Read-only.
// Run it from a checkout of origin/develop:  node docs/backlog/groom/pick.mjs [--executor external-2] [--id BL-123]
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { names } from '../../../tools/factory/lib/elsewhere.mjs';

const beside = (name) => JSON.parse(readFileSync(fileURLToPath(new URL(name, import.meta.url)), 'utf8'));
const executor = process.argv.includes('--executor') ? process.argv[process.argv.indexOf('--executor') + 1] : 'external';
const data = beside('groomed.json');
const reservations = beside('../../factory/reservations.json').reservations.filter((r) => r.executor === executor && !r.releasedAt);
const today = new Date().toISOString().slice(0, 10);
const open = new Set(readFileSync('docs/BACKLOG.md', 'utf8').split(/\r?\n/)
  .map((l) => (l.match(/^- \[ \] (?:\*\*)?([\w-]+)/) ?? [])[1]));
let prs;
try {
  prs = JSON.parse(execFileSync('gh', ['pr', 'list', '--state', 'open', '--limit', '200', '--json', 'number,title,headRefName'], { encoding: 'utf8' }));
} catch {
  console.error('STOP: cannot list open pull requests (is `gh` installed and signed in?). Claims cannot be checked, so do not claim anything.');
  process.exit(1);
}
const holders = (id) => prs.filter((p) => names(p.title, id) || names(p.headRefName, id)).map((p) => `PR ${p.number} (${p.headRefName})`);

const wanted = process.argv.includes('--id') ? process.argv[process.argv.indexOf('--id') + 1] : '';
for (const r of reservations) {
  if (!wanted) console.log(`\n${r.package} (reserved until ${r.expiresAt}${r.expiresAt < today ? ', EXPIRED: ask nachi before starting' : ''})`);
  for (const id of r.items.filter((i) => !wanted || i === wanted)) {
    const item = data.items.find((i) => i.id === id);
    const state = !open.has(id) ? 'done or dropped' : holders(id).length ? `claimed: ${holders(id).join(', ')}` : 'yours, not started';
    if (wanted) console.log(JSON.stringify({ ...item, package: r.package, state }, null, 2));
    else console.log(`  ${id}\t${item?.moscow ?? '?'}\t${state}\t${item?.title ?? ''}`);
  }
}
if (wanted && !reservations.some((r) => r.items.includes(wanted))) console.log(`${wanted} is NOT yours. Do not work on it.`);
