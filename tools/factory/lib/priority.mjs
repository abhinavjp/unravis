// Which backlog item comes first (owner order, 23 Dec 2026). The one place that decides it: the queue, the claim check, the hourly
// report and the dashboard all ask here. Pure apart from loadMap. It must not import claims.mjs: the installed watchdog uses it.
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

export const TIERS = {
  1: 'Urgent bugs, security, data integrity and release blockers',
  2: 'Blackbox recording, coverage, reading back and charts',
  3: 'Everything else',
};
const MAP_FILE = fileURLToPath(new URL('../priority-map.json', import.meta.url));
export const loadMap = (file = MAP_FILE) => JSON.parse(fs.readFileSync(file, 'utf8'));

// The first [ ... ] of an item: where its author states how serious it is. The body text is not read, so a mention decides nothing.
const leadTag = (body = '') => /^\s*\[([^\]]*)\]/.exec(body)?.[1] ?? '';

// "Must" alone is not urgent: most planned features are Musts.
export function tierFromTag(body) {
  const tag = leadTag(body);
  if (/\b(?:urgent|release blocker|regression|data loss)\b/i.test(tag)) return 1;
  if (/\b(?:defect|data integrity)\b/i.test(tag) && /\b(?:Must|High|Critical)\b/i.test(tag)) return 1;
  if (/\bsecurity\b/i.test(tag) && !/\bLow\b/i.test(tag) && /\b(?:Must|High|Critical|Medium)\b/i.test(tag)) return 1;
  return null;
}

// An item the owner has parked in its own text, inside a section that is otherwise open.
export const isDeferred = (body = '') => /\bDEFERRED\b/.test(body) || /\bdeferred\b|owner['’]s go/i.test(leadTag(body));

const longest = (rows, title) => rows.filter((r) => title.startsWith(r.starts)).sort((a, b) => b.starts.length - a.starts.length)[0];

// The ### heading above each line of the backlog, by line number. A ## heading clears it.
export function subsections(text = '') {
  const at = [];
  let now = '';
  text.split(/\r?\n/).forEach((line, i) => {
    const m = /^(#{2,4})\s+(.*)/.exec(line);
    if (m) now = m[1].length === 2 ? '' : m[2];
    at[i + 1] = now;
  });
  return at;
}

// parsed: parseBacklog(text). dependsOn(body) gives the ids an item waits for. Returns id -> {tier, why, known}.
// An open item that a more urgent open item waits for takes that item's tier: the blocker is the urgent work.
export function classify(parsed, { text = '', map = loadMap(), dependsOn = () => [] } = {}) {
  const heads = subsections(text);
  const byId = new Map();
  for (const row of map.items) for (const id of row.ids) byId.set(id, row);
  const out = new Map();
  for (const item of parsed) {
    const own = byId.get(item.id);
    const tag = tierFromTag(item.body);
    const sub = longest(map.subsections, heads[item.number] ?? '');
    const section = longest(map.sections, item.section ?? '');
    const known = Boolean(own || tag || sub || section);
    out.set(item.id, own ? { tier: own.tier, why: own.why, known }
      : tag ? { tier: tag, why: `tagged ${leadTag(item.body).slice(0, 60)}`, known }
        : { tier: (sub ?? section)?.tier ?? 3, why: null, known });
  }
  const open = parsed.filter((i) => !i.ticked);
  const deps = new Map(open.map((i) => [i.id, dependsOn(i.body).filter((d) => d !== i.id)]));
  for (let changed = true; changed;) {
    changed = false;
    for (const i of open) {
      if (isDeferred(i.body)) continue;
      const mine = out.get(i.id);
      for (const d of deps.get(i.id)) {
        const theirs = out.get(d);
        if (theirs && theirs.tier > mine.tier) { out.set(d, { ...theirs, tier: mine.tier, why: `${i.id} waits for it` }); changed = true; }
      }
    }
  }
  return out;
}
