// Compare planned stage advances with the work-item portion of factory queue.
// Usage: node tools/factory/conduct/compare-queue.mjs <plan.json>
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';

const object = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const name = (value) => typeof value === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(value);

export function compare(plan, queue) {
  const actions = Array.isArray(plan) ? plan : plan?.actions;
  if (!Array.isArray(actions) || !actions.every(object)) throw new Error('invalid plan actions');
  if (!Array.isArray(plan) && (!object(plan) || plan.mode !== 'dry-run' || plan.writes !== 0 ||
      !Array.isArray(plan.unknownSources) || typeof plan.observedAt !== 'string' ||
      !Number.isFinite(Date.parse(plan.observedAt)))) throw new Error('invalid dry-run plan metadata');
  if (Array.isArray(plan) && !actions.length) throw new Error('empty action list has no observation metadata');
  if (!object(queue) || !Array.isArray(queue.workItems) || !object(queue.counts) ||
      queue.counts.workItems !== queue.workItems.length) throw new Error('invalid or incomplete queue');
  const ready = new Map();
  const seen = new Set();
  for (const row of queue.workItems) {
    if (!object(row) || !name(row.item) || !name(row.stage) || !['active', 'blocked'].includes(row.state) ||
        !(row.next === null || typeof row.next === 'string' && row.next.length > 0) ||
        !Array.isArray(row.blockers) || seen.has(row.item) ||
        (row.state === 'active') !== (row.blockers.length === 0)) throw new Error('invalid queue work item');
    seen.add(row.item);
    if (row.state === 'active' && row.next === null) ready.set(row.item, row.stage);
  }
  const advances = new Map();
  const unknown = [];
  if (!Array.isArray(plan) && plan.unknownSources.length) unknown.push('plan reports unknown sources');
  for (const entry of actions) {
    if (!['auto', 'claude', 'you', 'wait', 'note'].includes(entry.kind) || typeof entry.key !== 'string' ||
        !(object(entry.command) || object(entry.requestTemplate))) throw new Error('invalid plan action');
    if (entry.kind === 'wait') {
      let key;
      try { key = JSON.parse(entry.key); } catch { key = null; }
      if (Array.isArray(key) && key[0] === 'observation' && ['git', 'github', 'facts-time-unknown'].includes(key[1])) {
        unknown.push(typeof entry.why === 'string' ? entry.why : 'required observation is unknown');
      } else if (entry.item && typeof entry.why === 'string' &&
          /\b(?:unknown|unavailable|unreadable|incomplete|unverified|ambiguous|diverged|truncated)\b/iu.test(entry.why)) {
        unknown.push(`${entry.item}: ${entry.why}`);
      }
    }
    if (entry.command?.type !== 'advance') continue;
    if (entry.kind !== 'auto' || !name(entry.item) || !name(entry.command.from) || advances.has(entry.item)) {
      throw new Error('invalid or duplicate plan advance');
    }
    advances.set(entry.item, entry.command.from);
  }
  const lines = [`Queue ready advances: ${ready.size}; plan advances: ${advances.size}`];
  let differences = 0;
  for (const [item, stage] of [...ready].sort(([a], [b]) => a.localeCompare(b))) {
    if (!advances.has(item)) {
      const reasons = actions.filter((entry) => entry.item === item && entry.kind === 'wait' && typeof entry.why === 'string')
        .map((entry) => entry.why);
      lines.push(`Only in queue: ${item} (${stage}): ${reasons.length ? reasons.join('; ') : 'no plan advance; reason not observed'}`);
      differences++;
    } else if (advances.get(item) !== stage) {
      lines.push(`Stage differs: ${item}: queue ${stage}, plan ${advances.get(item)}`);
      differences++;
    }
  }
  for (const [item, stage] of [...advances].sort(([a], [b]) => a.localeCompare(b))) {
    if (!ready.has(item)) {
      const row = queue.workItems.find((entry) => entry.item === item);
      const reason = !row ? 'item absent from queue' : row.state === 'blocked' ? 'queue item is blocked' : `queue next gate: ${row.next}`;
      lines.push(`Only in plan: ${item} (${stage}): ${reason}`);
      differences++;
    }
  }
  for (const reason of [...new Set(unknown)]) lines.push(`Unknown: ${reason}`);
  lines.push(differences || unknown.length ? 'Comparison failed' : 'Advance lists agree');
  return { ok: differences === 0 && unknown.length === 0, lines };
}

export function main(args, { run = spawnSync, cwd = process.cwd(), output = process.stdout, error = process.stderr } = {}) {
  try {
    if (args.length !== 1) throw new Error('Usage: node tools/factory/conduct/compare-queue.mjs <plan.json>');
    const plan = JSON.parse(fs.readFileSync(path.resolve(cwd, args[0]), 'utf8'));
    const result = run(process.execPath, [path.resolve(cwd, 'tools/factory/factory.mjs'), 'queue', '--json'],
      { cwd, encoding: 'utf8', windowsHide: true, timeout: 30000, maxBuffer: 16 * 1024 * 1024 });
    if (result.error || result.status !== 0 || result.stderr?.trim()) throw new Error('queue unavailable or incomplete');
    const comparison = compare(plan, JSON.parse(result.stdout));
    output.write(`${comparison.lines.join('\n')}\n`);
    return comparison.ok ? 0 : 1;
  } catch (err) {
    error.write(`compare-queue: ${err.message}\n`);
    return 2;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  process.exitCode = main(process.argv.slice(2));
}
