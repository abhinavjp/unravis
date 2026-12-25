// Writes how urgent each open pull request is, for the Home Stretch queue (BL-1272). The tiers come from lib/priority.mjs; the queue
// (internal/localci/urgency.go) only reads the file, so there is one place that decides. Runs with every scheduled pass, no AI.
import fs from 'node:fs';
import path from 'node:path';
import { parseBacklog } from '../../completeness/lib/backlog.mjs';
import { classify } from '../lib/priority.mjs';
import { readClaims } from '../lib/claims.mjs';
import { parseDependencies } from '../queue.mjs';

export const REPO = 'abhinavjp/unravis';
const ITEM = /\b[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)+\b/g;

// The most urgent item a pull request carries decides. A release (into master) and a repair of a broken develop are tier 1.
export function tierOfPull(pr, { tiers, claims = [] }) {
  if (pr.baseRefName === 'master' || /^Develop-red:\s*\S/mu.test(pr.body ?? '')) return 1;
  const ids = new Set(String(pr.title ?? '').match(ITEM) ?? []);
  for (const c of claims) {
    if (c.state !== 'done' && (Number(c.pr) === pr.number || (c.branch && c.branch === pr.headRefName))) ids.add(c.id);
  }
  return Math.min(3, ...[...ids].map((id) => tiers.get(id)?.tier ?? 3));
}

export async function writeUrgency({ root, env = process.env, now = Date.now(), run, claims }) {
  const store = path.join(env.LOCALAPPDATA ?? '', 'Unravis', 'ci', 'store');
  if (!env.LOCALAPPDATA || !fs.existsSync(store)) return { written: false, reason: 'no Home Stretch on this PC' };
  const pulls = JSON.parse(await run('gh', ['pr', 'list', '--repo', REPO, '--state', 'open', '--limit', '200',
    '--json', 'number,title,body,baseRefName,headRefName'], root));
  const text = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8');
  const tiers = classify(parseBacklog(text), { text, dependsOn: parseDependencies });
  let held = claims;
  if (!held) { try { held = readClaims(root); } catch { held = []; } } // Titles alone still give an order.
  const out = { version: 1, repo: REPO, at: new Date(now).toISOString(),
    pulls: Object.fromEntries(pulls.map((pr) => [pr.number, tierOfPull(pr, { tiers, claims: held })])) };
  const file = path.join(store, 'urgency.json');
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, `${JSON.stringify(out)}\n`);
  fs.renameSync(temp, file);
  return { written: true, file, pulls: out.pulls };
}
