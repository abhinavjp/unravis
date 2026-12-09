import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { historyDir, validate } from '../lib/gate-result.mjs';

// Nearest-rank p90 and the midpoint median of the observed seconds.
function stats(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const middle = Math.floor(sorted.length / 2);
  return { n: sorted.length, median: sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2,
    p90: sorted[Math.ceil(sorted.length * 0.9) - 1] };
}
const summary = (values) => values.length ? stats(values) : { n: 0 };
const measured = (step) => !['na', 'skipped', 'ended-early'].includes(step.status);

export function readHistory({ dir = historyDir(), limit = 20 } = {}) {
  const results = [];
  results.limit = limit;
  results.skipped = [];
  let entries;
  try { entries = fs.readdirSync(dir, { withFileTypes: true }); }
  catch (error) { if (error.code === 'ENOENT') return results; throw error; }
  const names = entries.filter((entry) => entry.isFile() && /^\d{4}-\d\d-\d\dT[\d-]+\.\d{3}Z-[a-f\d]{12}\.json$/i.test(entry.name))
    .map((entry) => entry.name).sort().reverse().slice(0, limit);
  for (const name of names) {
    try {
      const result = JSON.parse(fs.readFileSync(path.join(dir, name), 'utf8'));
      const errors = validate(result);
      if (errors.length || result.verdict === 'running') throw new Error(errors.join('; ') || 'unfinished run');
      results.push(result);
    } catch (error) { results.skipped.push({ name, reason: error.message }); }
  }
  return results;
}

export function reportTiming(results, { limit = results.limit ?? 20 } = {}) {
  const steps = new Map();
  for (const result of results) for (const step of result.steps) {
    if (!measured(step)) continue;
    const key = `${result.scope}\0${step.id}`;
    if (!steps.has(key)) steps.set(key, { scope: result.scope, id: step.id, seconds: [] });
    steps.get(key).seconds.push(step.secs);
  }
  return { runs: results.length, limit, skipped: results.skipped ?? [],
    steps: [...steps.values()].map(({ scope, id, seconds }) => ({ scope, id, ...stats(seconds) }))
      .sort((a, b) => a.scope.localeCompare(b.scope) || a.id.localeCompare(b.id, undefined, { numeric: true })),
    totals: ['scoped', 'full'].map((scope) => {
      const eligible = results.filter((result) => result.scope === scope && ['pass', 'fail', 'uncertain'].includes(result.verdict)
        && !result.steps.some((step) => step.status === 'ended-early'));
      const budget = scope === 'scoped' ? 300 : 900;
      const contributors = new Map();
      for (const result of eligible.filter((item) => item.secs > budget)) for (const step of result.steps.filter(measured)) {
        contributors.set(step.id, (contributors.get(step.id) ?? 0) + step.secs);
      }
      return { scope, ...summary(eligible.map((result) => result.secs)),
        passOnly: summary(eligible.filter((result) => result.verdict === 'pass').map((result) => result.secs)),
        verdicts: Object.fromEntries(['pass', 'fail', 'uncertain'].map((verdict) => [verdict, eligible.filter((result) => result.verdict === verdict).length])),
        contributors: [...contributors].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], undefined, { numeric: true })).slice(0, 3).map(([id]) => id) };
    }) };
}

export function formatTiming(report) {
  const lines = [`Timing trend: ${report.runs} runs (latest ${report.limit} history files)`,
    'Total population: completed runs with pass, fail or uncertain verdicts; excludes running and ended-early runs.'];
  if (!report.steps.length) lines.push('Per-step seconds: no data');
  for (const step of report.steps) lines.push(`${step.scope} Step ${step.id}: median ${step.median}s; p90 ${step.p90}s (n=${step.n})`);
  for (const [scope, minutes] of [['scoped', 5], ['full', 15]]) {
    const total = report.totals.find((item) => item.scope === scope);
    const pass = total.passOnly;
    lines.push(`${scope} ${minutes}-minute budget (${minutes * 60}s): ${total.n ? `total median ${total.median}s; p90 ${total.p90}s (n=${total.n}); p90 ${total.p90 > minutes * 60 ? 'breaches budget' : 'within budget'}` : 'total no data'}; verdicts: pass=${total.verdicts.pass}, fail=${total.verdicts.fail}, uncertain=${total.verdicts.uncertain}; pass-only: ${pass.n ? `median ${pass.median}s; p90 ${pass.p90}s (n=${pass.n})` : 'no data'}; top steps in breaching runs: ${total.contributors.length ? total.contributors.join(', ') : 'none'}`);
  }
  if (report.skipped.length) {
    lines.push('Skipped history files (warning):');
    for (const item of report.skipped) lines.push(`  ${item.name}: ${item.reason}`);
  }
  return lines.join('\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { process.stdout.write(formatTiming(reportTiming(readHistory())) + '\n'); }
  catch (error) { process.stderr.write(`Timing error: ${error.message}\n`); process.exitCode = 1; }
}
