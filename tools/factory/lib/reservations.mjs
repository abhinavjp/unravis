// Backlog items reserved for an executor outside this factory. A reservation is not a claim: the claim is still a work item
// linked to a branch and a pull request. docs/factory/reservations.json is the record; only `release` frees an item, so an
// expired lease is reported and never freed by itself.
import fs from 'node:fs';
import path from 'node:path';
import { FactoryError, requireValid } from './cli-util.mjs';
import { BACKLOG_ID } from './state.mjs';

export const RESERVATIONS = 'docs/factory/reservations.json';
const file = (root) => path.join(root, ...RESERVATIONS.split('/'));
const day = (date) => date.toISOString().slice(0, 10);

export function readReservations(root) {
  if (!fs.existsSync(file(root))) return { schema: 1, reservations: [] };
  let data;
  try { data = JSON.parse(fs.readFileSync(file(root), 'utf8')); } catch (error) { throw new FactoryError(`${RESERVATIONS}: ${error.message}`); }
  requireValid(data?.schema === 1 && Array.isArray(data.reservations), `${RESERVATIONS}: expected schema 1 with a reservations list`);
  for (const r of data.reservations) {
    requireValid(r?.package && r.executor && Array.isArray(r.items) && typeof r.expiresAt === 'string',
      `${RESERVATIONS}: each reservation needs package, executor, items and expiresAt`);
  }
  return data;
}

// Map of backlog id -> the reservation that holds it.
export function reservedIds(data, today = new Date()) {
  const held = new Map();
  for (const r of data.reservations) {
    if (r.releasedAt) continue;
    for (const id of r.items) held.set(id, { executor: r.executor, package: r.package, expired: r.expiresAt < day(today) });
  }
  return held;
}

export function refuseReserved(root, ids, executor) {
  const held = reservedIds(readReservations(root));
  for (const id of ids) {
    const r = held.get(id);
    requireValid(!r || r.executor === executor,
      `${id} is reserved for ${r?.executor} (${r?.package}). Do not build it. To take it over: factory reserve release --package ${r?.package} --reason "..."`);
  }
}

const write = (root, data) => {
  fs.mkdirSync(path.dirname(file(root)), { recursive: true });
  fs.writeFileSync(file(root), JSON.stringify(data, null, 2) + '\n');
};

export function reserve(root, { executor, pack, items, days = 14, today = new Date() }) {
  requireValid(executor && pack && items.length, 'reserve needs an executor, a package name and backlog ids');
  for (const id of items) requireValid(BACKLOG_ID.test(id), `Not a backlog id: ${id}`);
  requireValid(Number.isInteger(days) && days > 0, '--days must be a positive whole number');
  const data = readReservations(root);
  requireValid(!data.reservations.some((r) => r.package === pack && !r.releasedAt), `Package ${pack} is already reserved`);
  const held = reservedIds(data, today);
  for (const id of items) requireValid(!held.has(id), `${id} is already reserved for ${held.get(id)?.executor}`);
  const expires = new Date(today.getTime() + days * 86400000);
  data.reservations.push({ package: pack, executor, items, reservedAt: day(today), expiresAt: day(expires) });
  write(root, data);
}

// Frees a whole package, or only the ids named. The history of what was freed, and why, stays in the file.
export function release(root, { pack, items = [], reason, today = new Date() }) {
  requireValid(reason?.trim(), 'release needs a reason');
  const data = readReservations(root);
  const entry = data.reservations.find((r) => r.package === pack && !r.releasedAt);
  requireValid(entry, `No active reservation named ${pack}`);
  const unknown = items.filter((id) => !entry.items.includes(id));
  requireValid(!unknown.length, `Not in ${pack}: ${unknown.join(', ')}`);
  const freed = items.length ? items : entry.items;
  const kept = entry.items.filter((id) => !freed.includes(id));
  if (kept.length) {
    data.reservations.push({ ...entry, items: freed, releasedAt: day(today), reason });
    entry.items = kept;
  } else Object.assign(entry, { releasedAt: day(today), reason });
  write(root, data);
}
