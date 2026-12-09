import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { historyDir, validate } from '../lib/gate-result.mjs';

const schema = JSON.parse(fs.readFileSync(new URL('../gate-result.schema.json', import.meta.url), 'utf8').replace(/^\uFEFF/u, ''));
const classes = new Set(schema.properties.failing.oneOf[1].properties.class.enum);
const compare = (a, b) => a < b ? -1 : a > b ? 1 : 0;

export function reportFailures({ dir = historyDir(), now = new Date(), days = 7 } = {}) {
  if (!Number.isFinite(days) || days <= 0) throw new Error('days must be a positive number');
  const counts = { pass: 0, fail: 0, uncertain: 0, running: 0, 'ended-early': 0 };
  const skipped = [], failures = new Map(), unproven = new Map();
  let entries;
  try { entries = fs.readdirSync(dir, { withFileTypes: true }); }
  catch (error) { if (error.code !== 'ENOENT') throw error; entries = []; }
  for (const entry of entries.filter((item) => item.isFile() && item.name.endsWith('.json')).sort((a, b) => compare(a.name, b.name))) {
    let result;
    try { result = JSON.parse(fs.readFileSync(path.join(dir, entry.name), 'utf8')); }
    catch (error) { skipped.push({ file: entry.name, reason: error.message }); continue; }
    // Accept future class names while still validating every other schema field.
    const className = result?.failing?.class;
    const unlisted = typeof className === 'string' && className.length > 0 && !classes.has(className);
    const checked = unlisted ? { ...result, failing: { ...result.failing, class: classes.values().next().value } } : result;
    const errors = validate(checked);
    if (!Number.isFinite(Date.parse(result?.startedAt))) errors.push('invalid startedAt');
    if (result?.verdict === 'fail' && !result.failing) errors.push('missing failing step');
    if (errors.length) { skipped.push({ file: entry.name, reason: errors.join('; ') }); continue; }
    const at = Date.parse(result.startedAt);
    if (at < now.getTime() - days * 86400000 || at > now.getTime()) continue;
    const verdict = result.verdict === 'uncertain' && result.reason === 'ended-early' ? 'ended-early' : result.verdict;
    counts[verdict]++;
    if (verdict === 'fail') {
      const key = JSON.stringify([className, result.failing.step]);
      const row = failures.get(key) ?? { class: className, step: result.failing.step, count: 0, seconds: 0, unlisted, heads: new Map() };
      row.count++;
      // The longest attempt is a deterministic representative of time per head.
      row.heads.set(result.head, Math.max(row.heads.get(result.head) ?? 0, result.secs));
      failures.set(key, row);
    } else if (verdict === 'uncertain' || verdict === 'ended-early') {
      const reason = className ?? (result.reason || (result.steps.some((s) => s.status === 'skipped') ? 'skipped steps' : result.dirty ? 'dirty worktree' : 'unspecified'));
      const row = unproven.get(reason) ?? { class: reason, count: 0, seconds: 0, unlisted };
      row.count++; row.seconds += result.secs; unproven.set(reason, row);
    }
  }
  const rows = [...failures.values()].map(({ heads, ...row }) => ({ ...row, seconds: [...heads.values()].reduce((a, b) => a + b, 0) }))
    .sort((a, b) => b.seconds - a.seconds || compare(a.class, b.class) || compare(a.step, b.step));
  const unprovenRows = [...unproven.values()].sort((a, b) => b.seconds - a.seconds || compare(a.class, b.class));
  return { runs: Object.values(counts).reduce((a, b) => a + b, 0), counts, rows, unprovenRows, skipped, days };
}

export function formatReport({ runs, counts, rows, unprovenRows, skipped, days }) {
  const lines = [];
  if (!runs) lines.push(`No data for the past ${days} days.`);
  else {
    if (!counts.fail && !counts.uncertain && !counts.running && !counts['ended-early']) lines.push(`No failures in ${runs} run(s) over the past ${days} days.`);
    else lines.push(`${counts.fail} failure(s) in ${runs} run(s) over the past ${days} days.`);
    lines.push(`Verdicts: pass ${counts.pass} | fail ${counts.fail} | uncertain ${counts.uncertain} | running ${counts.running} | ended-early ${counts['ended-early']}`);
    if (rows.length) lines.push('Failure class | Step | Runs | Lost minutes', ...rows.map((r) => `${r.unlisted ? `unknown (unlisted class: ${r.class})` : r.class} | ${r.step} | ${r.count} | ${(r.seconds / 60).toFixed(2)}`));
    if (unprovenRows.length) lines.push('Reason class | Runs | Unproven time (minutes)', ...unprovenRows.map((r) => `${r.unlisted ? `unknown (unlisted class: ${r.class})` : r.class} | ${r.count} | ${(r.seconds / 60).toFixed(2)}`));
  }
  if (skipped.length) lines.push(`Warning: skipped ${skipped.length} file(s):`, ...skipped.map((s) => `  ${s.file}: ${s.reason}`));
  return lines.join('\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const args = process.argv.slice(2); let dir, days = 7;
    while (args.length) {
      const arg = args.shift();
      if (arg === '--days') { if (!args.length) throw new Error('--days needs a value'); days = Number(args.shift()); }
      else if (arg.startsWith('-') || dir) throw new Error('usage: report.mjs [directory] [--days N]');
      else dir = arg;
    }
    process.stdout.write(formatReport(reportFailures({ dir, days })) + '\n');
  } catch (error) { process.stderr.write(`Report error: ${error.message}\n`); process.exitCode = 1; }
}
