#!/usr/bin/env node
// Measures wall time per workflow, job and step from recent GitHub Actions runs.
// Usage: node tools/ci/gate-times.mjs [--runs N] [--workflows "CI,Fast gate"] [--steps] [--json out.json]
// Needs `gh` logged in. Read-only. Output is markdown tables (median / p90 / max, seconds).
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';

const args = process.argv.slice(2);
const opt = (n, d) => { const i = args.indexOf(n); return i >= 0 ? args[i + 1] : d; };
const N = Number(opt('--runs', '12'));
const only = opt('--workflows', '').split(',').map((s) => s.trim()).filter(Boolean);
const withSteps = args.includes('--steps');
const jsonOut = opt('--json', '');
const repo = execFileSync('gh', ['repo', 'view', '--json', 'nameWithOwner', '-q', '.nameWithOwner'], { windowsHide: true, encoding: 'utf8' }).trim();

const gh = (path) => JSON.parse(execFileSync('gh', ['api', path, '--paginate', '--slurp'], { windowsHide: true, encoding: 'utf8', maxBuffer: 1 << 28 }));
const secs = (a, b) => (a && b ? (new Date(b) - new Date(a)) / 1000 : null);
const q = (xs, p) => { if (!xs.length) return null; const s = [...xs].sort((a, b) => a - b); return s[Math.min(s.length - 1, Math.floor(p * s.length))]; };
const stat = (xs) => ({ n: xs.length, med: q(xs, 0.5), p90: q(xs, 0.9), max: q(xs, 1) });
const f = (x) => (x == null ? '-' : Math.round(x));

const wfs = gh(`repos/${repo}/actions/workflows`).flatMap((p) => p.workflows).filter((w) => w.state === 'active');
const out = {};
for (const w of wfs) {
  if (only.length && !only.includes(w.name)) continue;
  const allRuns = gh(`repos/${repo}/actions/workflows/${w.id}/runs?per_page=${N}&status=completed`)
    .flatMap((p) => p.workflow_runs).slice(0, N).filter((r) => ['success', 'failure'].includes(r.conclusion));
  // One block per event kind: a pull request, a push and a schedule do different amounts of work, so mixing them hides changes.
  for (const ev of [...new Set(allRuns.map((r) => r.event))]) {
  const runs = allRuns.filter((r) => r.event === ev);
  const wall = [];
  const jobs = {};
  for (const r of runs) {
    wall.push(secs(r.run_started_at, r.updated_at));
    const js = gh(`repos/${repo}/actions/runs/${r.id}/jobs?per_page=100`).flatMap((p) => p.jobs);
    for (const j of js) {
      if (j.conclusion !== 'success' && j.conclusion !== 'failure') continue;
      const e = (jobs[j.name] ||= { t: [], steps: {} });
      e.t.push(secs(j.started_at, j.completed_at));
      if (withSteps) for (const s of j.steps || []) (e.steps[s.name] ||= []).push(secs(s.started_at, s.completed_at));
    }
  }
  out[`${w.name} [${ev}]`] = { runs: runs.length, events: [ev], wall: stat(wall.filter((x) => x != null)),
    jobs: Object.fromEntries(Object.entries(jobs).map(([k, v]) => [k, { ...stat(v.t.filter((x) => x != null)), steps: Object.fromEntries(Object.entries(v.steps).map(([s, t]) => [s, stat(t.filter((x) => x != null))])) }])) };
  }
}
for (const [name, w] of Object.entries(out)) {
  console.log(`\n### ${name} (${w.runs} runs, events: ${w.events.join('/')}) wall-clock med ${f(w.wall.med)}s, p90 ${f(w.wall.p90)}s, max ${f(w.wall.max)}s\n`);
  console.log('| Job | n | median s | p90 s | max s |\n|---|---|---|---|---|');
  for (const [j, v] of Object.entries(w.jobs).sort((a, b) => (b[1].med ?? 0) - (a[1].med ?? 0))) {
    console.log(`| ${j} | ${v.n} | ${f(v.med)} | ${f(v.p90)} | ${f(v.max)} |`);
    if (withSteps) for (const [s, st] of Object.entries(v.steps).filter(([, st]) => (st.med ?? 0) >= 15).sort((a, b) => b[1].med - a[1].med)) console.log(`|   step: ${s} | ${st.n} | ${f(st.med)} | ${f(st.p90)} | ${f(st.max)} |`);
  }
}
if (jsonOut) writeFileSync(jsonOut, JSON.stringify(out, null, 1));
