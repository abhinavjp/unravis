// Splits every open Must and Should item into exactly one owner and checks the split. Writes allocation.json.
// Usage (repo root, after build.mjs): node docs/backlog/groom/allocation.mjs [--files open-pr-files.json]
// open-pr-files.json: {"<pr number>": ["path", ...]}
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { readReservations, reservedIds } from '../../../tools/factory/lib/reservations.mjs';

const DIR = 'docs/backlog/groom/';
const json = (file) => JSON.parse(readFileSync(file, 'utf8'));
const data = json(DIR + 'groomed.json');
const verified = json(DIR + 'verified.json');
const held = reservedIds(readReservations('.'));
const prFiles = process.argv.includes('--files') ? json(process.argv[process.argv.indexOf('--files') + 1]) : {};
const open = new Set(data.items.map((i) => i.id));

// Lines that say a person still has to answer something first.
const GATED = /wizard answer|waits? for (?:the )?(?:owner|nachi|same status-words)|wait for the (?:same )?status-words|needs (?:the )?(?:owner|nachi)|owner (?:answer|go|decision) (?:is )?(?:open|needed|owed|pending)|open (?:owner )?(?:wizard|question)/i;
const gated = new Set(readFileSync('docs/BACKLOG.md', 'utf8').split(/\r?\n/).filter((l) => l.startsWith('- [ ]') && GATED.test(l))
  .map((l) => (l.match(/^- \[ \] (?:\*\*)?([\w-]+)/) ?? [])[1]));

const rows = data.items.filter((i) => ['Must', 'Should'].includes(i.moscow)).map((i) => {
  const unmet = i.depends.filter((d) => open.has(d));
  let owner = 'Claude: build';
  let why = i.why;
  if (held.has(i.id)) [owner, why] = ['External harness', held.get(i.id).package];
  else if (i.status === 'Claimed') owner = 'Claude: in flight';
  else if (gated.has(i.id)) [owner, why] = ['Deferred or blocked', 'its backlog line waits on an owner answer'];
  else if (i.status === 'Blocked') owner = 'Deferred or blocked';
  else if (i.status === 'Built, unverified') owner = 'Claude: verify on live data';
  else if (unmet.length) [owner, why] = ['Deferred or blocked', `waits for ${unmet.join(', ')}`];
  return { id: i.id, moscow: i.moscow, owner, why, depends: unmet, title: i.title };
});

const problems = [];
const byId = new Map(rows.map((r) => [r.id, r]));
for (const [id, r] of held) {
  const row = byId.get(id);
  if (!row) { problems.push(`${id}: reserved but not an open Must or Should item`); continue; }
  const item = data.items.find((i) => i.id === id);
  if (item.status === 'Claimed') problems.push(`${id}: reserved and already claimed (${item.why})`);
  if (row.depends.length) problems.push(`${id}: reserved but waits for ${row.depends.join(', ')}`);
  if (verified[id]?.state === 'built' || (verified[id] && verified[id].gate !== 'none')) problems.push(`${id}: reserved but ${verified[id].state}/${verified[id].gate}`);
  if (!r.package) problems.push(`${id}: no package`);
}
for (const row of rows) for (const d of row.depends) {
  if (byId.get(d)?.owner === 'External harness' && row.owner !== 'External harness') problems.push(`${row.id} (${row.owner}) waits for external ${d}`);
}
// Files the external packages are expected to touch, against each other and against open pull requests.
const areas = new Map();
for (const [id, r] of held) for (const f of verified[id]?.files ?? []) areas.set(f, [...(areas.get(f) ?? []), { id, pack: r.package }]);
const overlaps = [];
for (const [file, users] of areas) {
  if (new Set(users.map((u) => u.pack)).size > 1) overlaps.push(`${file}: packages ${[...new Set(users.map((u) => u.pack))].join(' and ')}`);
  for (const [pr, files] of Object.entries(prFiles)) if (files.includes(file)) overlaps.push(`${file}: open PR ${pr} also changes it (${users.map((u) => u.id).join(', ')})`);
}

// Unmerged work: local worktree branches and remote branches committed to in the last 14 days.
const git = (...args) => execFileSync('git', args, { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 }).split('\n').filter(Boolean);
const own = /project-thread-gfg6eg|\/(develop|master|HEAD)$|^(origin|master|develop)$/;
const since = Date.now() / 1000 - 14 * 86400;
const branches = new Set([
  ...git('worktree', 'list', '--porcelain').filter((l) => l.startsWith('branch ')).map((l) => l.replace('branch refs/heads/', '')),
  ...git('for-each-ref', '--format=%(refname:short) %(committerdate:unix)', 'refs/remotes/origin').map((l) => l.split(' ')).filter(([, t]) => Number(t) > since).map(([n]) => n),
].filter((b) => !own.test(b)));
for (const branch of branches) {
  let files;
  try { files = new Set(git('diff', '--name-only', `origin/develop...${branch}`)); } catch { continue; } // unrelated history, such as a feed branch
  const hit = [...areas].filter(([file]) => files.has(file)).map(([file, users]) => `${file} (${users.map((u) => u.id).join(', ')})`);
  if (hit.length) overlaps.push(`branch ${branch}, last ${git('log', '-1', '--format=%cs', branch)[0]}: ${hit.join('; ')}`);
}

const counts = rows.reduce((a, r) => ((a[r.owner] = (a[r.owner] ?? 0) + 1), a), {});
// The Blackbox section is hand kept (owner, next action, acceptance per open row): carry it over, without the closed rows.
let blackbox;
try { blackbox = json(DIR + 'allocation.json').blackbox; } catch { blackbox = undefined; }
if (blackbox) blackbox.rows = blackbox.rows.filter((r) => open.has(r.id));
writeFileSync(DIR + 'allocation.json', JSON.stringify({ head: data.head, counts, problems, overlaps, rows, blackbox }, null, 0).replaceAll('},{', '},\n{') + '\n');
console.log({ counts, total: rows.length, problems, overlaps });
