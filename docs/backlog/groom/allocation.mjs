// Splits every open Must and Should item into exactly one owner and checks the split. Writes allocation.json.
// Usage (repo root, after build.mjs): node docs/backlog/groom/allocation.mjs [--files open-pr-files.json]
// open-pr-files.json: {"<pr number>": ["path", ...]}
import { readFileSync, writeFileSync } from 'node:fs';
import { readReservations, reservedIds } from '../../../tools/factory/lib/reservations.mjs';

const DIR = 'docs/backlog/groom/';
const json = (file) => JSON.parse(readFileSync(file, 'utf8'));
const data = json(DIR + 'groomed.json');
const verified = json(DIR + 'verified.json');
const held = reservedIds(readReservations('.'));
const prFiles = process.argv.includes('--files') ? json(process.argv[process.argv.indexOf('--files') + 1]) : {};
const open = new Set(data.items.map((i) => i.id));

const rows = data.items.filter((i) => ['Must', 'Should'].includes(i.moscow)).map((i) => {
  const unmet = i.depends.filter((d) => open.has(d));
  let owner = 'Claude: build';
  let why = i.why;
  if (held.has(i.id)) [owner, why] = ['External harness', held.get(i.id).package];
  else if (i.status === 'Claimed') owner = 'Claude: in flight';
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

const counts = rows.reduce((a, r) => ((a[r.owner] = (a[r.owner] ?? 0) + 1), a), {});
writeFileSync(DIR + 'allocation.json', JSON.stringify({ head: data.head, counts, problems, overlaps, rows }, null, 0).replaceAll('},{', '},\n{') + '\n');
console.log({ counts, total: rows.length, problems, overlaps });
