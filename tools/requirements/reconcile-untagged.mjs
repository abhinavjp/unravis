#!/usr/bin/env node
// Reconcile untagged commitments (Q19 check 7):
//   (a) Every item in rc-scope.json rc.<N> `items` must carry the rc.<N> tag in docs/BACKLOG.md
//       (S1 already checks the reverse direction: rc.<N> in BACKLOG -> rc-scope.json).
//   (b) Every BACKLOG item with a Must or `owner ask` tag and no rc tag and no Merged/Dropped/Moved
//       is reported as INFO "mandatory, untagged" (ids capped at 20 + total count).
//   node tools/requirements/reconcile-untagged.mjs --rc <n> [--scope file] [--backlog file] [--json]
import { existsSync, readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const ITEM_RE = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;
const MAX_INFO_IDS = 20;

export function parseBacklogItems(backlogText) {
  const items = [];
  let fenced = false;
  let cur = null;
  for (const line of String(backlogText ?? '').split(/\r?\n/)) {
    if (/^\s*```/.test(line)) { fenced = !fenced; cur = null; continue; }
    if (fenced) continue;
    const m = ITEM_RE.exec(line);
    if (m) {
      cur = { id: m[3], mark: m[2].toLowerCase(), body: m[4] };
      items.push(cur);
      continue;
    }
    if (cur && /^\s+\S/.test(line)) cur.body += ' ' + line.trim();
    else cur = null;
  }
  return items.map((it) => {
    const tagBlock = it.body.match(/^\s*\[([^\]]*)\]/)?.[1] ?? '';
    const tags = tagBlock.split(',').map((t) => t.trim().toLowerCase()).filter(Boolean);
    const rcMatch = tags.map((t) => /(?:^|[\s(])rc\.(\d+)(?!\d)/.exec(t)).find(Boolean);
    const rc = rcMatch ? Number(rcMatch[1]) : null;
    const must = tags.includes('must');
    const ownerAsk = tags.some((t) => t.startsWith('owner ask'));
    const ticked = it.mark === 'x' || it.mark === '~';
    const hasLifecycleField = /\b(?:Merged|Dropped|Moved):/i.test(it.body);
    return { id: it.id, rc, must, ownerAsk, ticked, hasLifecycleField };
  });
}

export function formatMandatoryUntagged(ids, cap = MAX_INFO_IDS) {
  const total = ids.length;
  if (!total) return '';
  const shown = ids.slice(0, cap);
  const suffix = total > cap ? ` (+${total - cap} more, total ${total})` : '';
  return `mandatory, untagged (${total}): ${shown.join(', ')}${suffix}`;
}

export function reconcileUntagged({
  rc,
  scopePath = 'docs/requirements/rc-scope.json',
  backlogPath = 'docs/BACKLOG.md',
  scopeData = null,
  backlogText = null,
}) {
  const scopeAll = scopeData ?? (existsSync(scopePath) ? JSON.parse(readFileSync(scopePath, 'utf8')) : {});
  const text = backlogText ?? readFileSync(backlogPath, 'utf8');
  const parsed = parseBacklogItems(text);
  const byId = new Map();
  for (const it of parsed) if (!byId.has(it.id)) byId.set(it.id, it);

  const scope = scopeAll[`rc.${rc}`] ?? { items: [] };
  const untaggedInScope = [];
  for (const sc of scope.items ?? []) {
    const b = byId.get(sc.id);
    if (!b) {
      untaggedInScope.push({
        id: sc.id,
        actualRc: null,
        missingFromBacklog: true,
        msg: `${sc.id} is in rc.${rc} scope (rc-scope.json) but is missing from docs/BACKLOG.md`,
      });
    } else if (b.rc !== rc) {
      const actual = b.rc !== null ? `rc.${b.rc}` : 'no rc tag';
      untaggedInScope.push({
        id: sc.id,
        actualRc: b.rc,
        missingFromBacklog: false,
        msg: `${sc.id} is in rc.${rc} scope (rc-scope.json) but carries ${actual} in docs/BACKLOG.md`,
      });
    }
  }

  const mandatoryUntagged = [];
  for (const b of parsed) {
    if ((b.must || b.ownerAsk) && b.rc === null && !b.ticked && !b.hasLifecycleField) {
      mandatoryUntagged.push(b.id);
    }
  }

  return {
    rc,
    ok: untaggedInScope.length === 0,
    untaggedInScope,
    mandatoryUntagged,
    mandatoryUntaggedCount: mandatoryUntagged.length,
    infoText: formatMandatoryUntagged(mandatoryUntagged),
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2);
  const g = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
  const rc = Number(g('--rc'));
  if (!Number.isInteger(rc) || rc <= 0) {
    console.error('usage: reconcile-untagged.mjs --rc <n> [--scope file] [--backlog file] [--json]');
    process.exit(2);
  }
  const scopePath = g('--scope', 'docs/requirements/rc-scope.json');
  const backlogPath = g('--backlog', 'docs/BACKLOG.md');
  if (!existsSync(backlogPath)) {
    console.error(`reconcile-untagged: backlog file not found: ${backlogPath}`);
    process.exit(2);
  }
  let res;
  try {
    res = reconcileUntagged({ rc, scopePath, backlogPath });
  } catch (e) {
    console.error(`reconcile-untagged: ${e.message}`);
    process.exit(2);
  }
  if (a.includes('--json')) {
    console.log(JSON.stringify(res, null, 2));
  } else {
    for (const u of res.untaggedInScope) console.error(`UNTAGGED-IN-SCOPE ${u.msg}`);
    if (res.infoText) console.log(`INFO ${res.infoText}`);
    console.log(res.ok ? `rc.${rc} untagged reconciliation passed` : `rc.${rc} untagged reconciliation FAILED: ${res.untaggedInScope.length} item(s)`);
  }
  process.exit(res.ok ? 0 : 1);
}
