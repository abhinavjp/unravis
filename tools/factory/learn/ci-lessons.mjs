// What goes wrong again and again in delivery, from GitHub alone. No AI, read only, incremental (BL-REV-04; docs/factory/CI-LESSONS.md).
//   node tools/factory/learn/ci-lessons.mjs [--days 7] [--cap 60] [--state <file>] [--json] [--summary]
// Each call reads only what is new: runs since the last call, the logs of failed jobs not seen before (at most --cap; the rest next time) and the
// timing of newly merged pull requests. --summary prints the few lines for the hourly report. Exit 0 = report made, 2 = GitHub could not be read.
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const HOUR = 3600000, DAY = 24 * HOUR;
const REPO = process.env.GITHUB_REPOSITORY || 'abhinavjp/unravis';
export const REPEATS = 3; // A cause seen in this many runs is a pattern and not an accident.
export const ENOUGH = 30; // Gate runs after a fix before it is judged.
const ROLLUP = new Set(['fast-build', 'build', 'linux-gates']); // These only repeat the result of other jobs.
const statePath = (env = process.env) => path.join(env.LOCALAPPDATA || path.join(os.homedir(), '.local', 'share'), 'Unravis', 'factory', 'learn', 'ci-lessons.json');

const uniq = (list) => [...new Set(list)];
const median = (list) => { if (!list.length) return null; const s = [...list].sort((a, b) => a - b); return s[Math.floor(s.length / 2)]; };

/** The causes in one failed job's log: what failed, in words that stay the same from run to run. */
export function causesOf({ workflow, job, steps }, log) {
  const all = String(log ?? '').split(/\r?\n/).map((l) => l.replace(/^\uFEFF?\d{4}-\d\d-\d\dT[\d:.]+Z /, ''));
  const stop = all.findIndex((l) => l.startsWith('##[error]Process completed')); // Other ##[error] lines are notes that tests print on the way.
  const lines = stop < 0 ? all : all.slice(0, stop + 1);
  const step = steps[0] ?? '';
  const pick = (re, fn = (m) => m[1]) => uniq(lines.map((l) => re.exec(l)).filter(Boolean).map(fn));
  if (workflow === 'release-scope') return [`release scope: ${/no entry for rc/.test(lines.join('\n')) ? 'the next rc has no scope entry' : 'an item is promised and not merged'}`];
  if (/^Release scripts/.test(step)) return pick(/^FAIL\s+(.+?)(?:\s{2,}|$| Scope marker)/).map((n) => `release self-test: ${n.slice(0, 80)}`).slice(0, 3);
  if (/^(Pull request text|Parity \()/.test(step)) {
    const rule = pick(/^(R\d): FAIL/).filter((r) => r !== 'R5'); // R5 is the text; the others are about the change itself.
    if (rule.length) return rule.map((r) => `Blackbox matrix ${r}: ${r === 'R3' ? 'a collector changed without its matrix row' : 'rule not met'}`);
    const named = pick(/^FAIL (.+)$/).map((n) => `${n}: the text or attestation needs an answer`);
    if (named.length) return named;
    const t = lines.join('\n'); // The form before 23 Dec 2026: one check, then stop.
    if (/attestation (stale|is missing)/.test(t)) return ['Fidelity attestation: the text or attestation needs an answer'];
    if (/names? no backlog item/.test(t)) return ['Backlog id: the text or attestation needs an answer'];
    if (/R5: FAIL/.test(t)) return ['Blackbox matrix and reuse map: the text or attestation needs an answer'];
    if (/without the owner's message id/.test(t)) return ['Approved prototypes and contracts: the text or attestation needs an answer'];
    if (/"## Parity" section|^Parity: /m.test(t)) return ['Parity: the text or attestation needs an answer'];
  }
  if (/ - lint /.test(step)) { const rules = pick(/^##\[error\]\S+: .*\((\w+)\)\s*$/); return rules.length ? rules.map((r) => `lint: ${r}`) : [`lint: ${job}`]; }
  const commands = lines.indexOf('Failed commands:') < 0 ? [] : lines.slice(lines.indexOf('Failed commands:') + 1).map((l) => /^ {2}(.+?) \(exit/.exec(l)).filter(Boolean).map((m) => `tool test: ${m[1]}`);
  if (commands.length) return uniq(commands);
  const tests = pick(/^\s*NEW FAILURE (.+)$/).concat(pick(/^\s*(?:\|\s*)?--- FAIL: (Test\w+) /));
  if (tests.length) return uniq(tests.map((t) => `test: ${t.replace(/^api-audit-explorer\//, '').replace(/^.*\.(Test\w+)$/, '$1').slice(0, 110)}`)).slice(0, 5);
  return [`${workflow} / ${job.replace(/ \(.*/, '')}: ${step || 'no failed step'}`];
}

/** Hours that develop's full CI was red between `from` and `to`, from its push runs (any order). */
export function redHours(runs, from, to) {
  const done = runs.filter((r) => ['success', 'failure'].includes(r.result)).sort((a, b) => a.at - b.at);
  let since = null, total = 0;
  const add = (a, b) => { total += Math.max(0, Math.min(b, to) - Math.max(a, from)); };
  for (const r of done) {
    if (r.result === 'failure') since ??= r.at;
    else if (since !== null) { add(since, r.at); since = null; }
  }
  if (since !== null) add(since, to);
  return total / HOUR;
}

const isGate = (r) => r.workflow === 'Fast gate' && r.event === 'pull_request' && ['success', 'failure'].includes(r.result);
const isDevelopCi = (r) => (r.workflow === 'CI' || r.workflow === '.github/workflows/ci.yml') && r.event === 'push' && r.branch === 'develop';

function tally(runs) {
  const causes = new Map();
  for (const r of runs) for (const cause of r.causes ?? []) {
    const row = causes.get(cause) ?? { cause, runs: 0, branches: new Set(), minutes: 0, last: 0 };
    row.runs++; row.branches.add(r.branch); row.minutes += r.minutes; row.last = Math.max(row.last, r.at);
    causes.set(cause, row);
  }
  return [...causes.values()].map((c) => ({ ...c, branches: c.branches.size, minutes: Math.round(c.minutes) })).sort((a, b) => b.runs - a.runs || (a.cause < b.cause ? -1 : 1));
}

/** Did a fix work? Failures per 100 runs before and after the merge. */
export function judgeFix(fix, runs, now) {
  if (!fix.mergedAt) return { ...fix, verdict: 'not merged' };
  const at = Date.parse(fix.mergedAt), re = new RegExp(fix.cause);
  const pool = runs.filter(fix.develop ? isDevelopCi : (r) => (fix.cause.startsWith('^release scope') ? r.workflow === 'release-scope' : isGate(r)));
  const side = (list) => ({ runs: list.length, hits: list.filter((r) => (r.causes ?? []).some((c) => re.test(c))).length });
  const before = side(pool.filter((r) => r.at < at)), after = side(pool.filter((r) => r.at >= at && r.at <= now));
  const rate = (s) => (s.runs ? Math.round((1000 * s.hits) / s.runs) / 10 : null);
  const enough = after.runs >= (fix.develop ? 10 : ENOUGH);
  const verdict = !enough ? 'too early' : after.hits === 0 ? 'working' : rate(after) < rate(before) / 2 ? 'better' : 'not working';
  return { ...fix, before: { ...before, per100: rate(before) }, after: { ...after, per100: rate(after) }, verdict };
}

/** Where a merged pull request spent its time (medians, minutes). The largest is the bottleneck. */
export function stages(pulls) {
  const rows = pulls.filter((p) => p.greenAt && p.firstCommitAt);
  const parts = [
    ['writing and checks before the pull request', rows.map((p) => p.openedAt - p.firstCommitAt)],
    ['pull request until the gate is green', rows.map((p) => p.greenAt - p.openedAt)],
    ['green until merged', rows.map((p) => p.mergedAt - p.greenAt)],
  ].map(([name, ms]) => ({ name, minutes: ms.length ? Math.round(Math.max(0, median(ms)) / 60000) : null }));
  return { pulls: rows.length, parts, bottleneck: rows.length ? parts.reduce((a, b) => (b.minutes > a.minutes ? b : a)).name : null };
}

export function analyse(state, { now = Date.now(), days = 7, fixes = [] } = {}) {
  const runs = Object.values(state.runs), from = now - days * DAY;
  const windowed = runs.filter((r) => r.at >= from);
  const gate = windowed.filter(isGate), failed = gate.filter((r) => r.result === 'failure');
  const day = (a, b) => stages(Object.values(state.pulls).filter((p) => p.mergedAt >= a && p.mergedAt < b));
  const causes = tally(windowed.filter((r) => r.result === 'failure'));
  const covered = (c) => fixes.find((f) => new RegExp(f.cause).test(c));
  return {
    now, days,
    gate: { runs: gate.length, failed: failed.length, minutes: median(gate.filter((r) => r.result === 'success').map((r) => r.minutes)) },
    developRedHours: { last24h: redHours(runs.filter(isDevelopCi), now - DAY, now), window: redHours(runs.filter(isDevelopCi), from, now) },
    repeating: causes.filter((c) => c.runs >= REPEATS).map((c) => ({ ...c, fix: covered(c.cause)?.id ?? null, last24h: windowed.filter((r) => r.at >= now - DAY && r.causes?.includes(c.cause)).length })),
    fixes: fixes.map((f) => judgeFix(f, runs, now)),
    flow: { last24h: day(now - DAY, now + 1), before: day(now - 2 * DAY, now - DAY) },
    unread: runs.filter((r) => r.result === 'failure' && !r.causes).length,
  };
}

export function summary(a) {
  const h = (n) => `${n.toFixed(1)} h`;
  const out = [`Merge gate, ${a.days} days: ${a.gate.failed} of ${a.gate.runs} runs failed. Develop red: ${h(a.developRedHours.last24h)} in the last 24 h, ${h(a.developRedHours.window)} in all.`];
  const { last24h: d, before: b } = a.flow;
  if (d.bottleneck) out.push(`Slowest step, ${d.pulls} pull requests merged in 24 h: ${d.bottleneck} (${d.parts.map((p) => p.minutes).join(' / ')} min median)${b.bottleneck && b.bottleneck !== d.bottleneck ? `; the day before it was: ${b.bottleneck}` : ''}.`);
  const open = a.repeating.filter((c) => !c.fix && c.last24h > 0).slice(0, 5);
  out.push(open.length ? 'Repeats in the last 24 h without a permanent fix:' : 'No repeating failure without a permanent fix in the last 24 h.');
  for (const c of open) out.push(`- ${c.cause}: ${c.runs} runs, ${c.branches} branch(es), ${c.last24h} in 24 h`);
  for (const f of a.fixes) if (f.after) out.push(`Fix ${f.id} (${f.title}): ${f.verdict}; ${f.before.per100 ?? '?'} per 100 runs before, ${f.after.per100 ?? '?'} after (${f.after.runs} runs).`);
  if (a.unread) out.push(`${a.unread} failed run(s) not read yet; the next call continues.`);
  return out.join('\n');
}

// ---- GitHub ------------------------------------------------------------------------------------------------------------------------------
const gh = (route, { raw = false } = {}) => new Promise((resolve, reject) => {
  execFile('gh', ['api', route], { encoding: 'utf8', windowsHide: true, maxBuffer: 256 << 20, timeout: 60000 }, (error, out) => {
    if (error) return reject(new Error(`gh api ${route.slice(0, 120)}: ${String(error.message).split('\n').pop().slice(0, 200)}`));
    try { resolve(raw ? out : JSON.parse(out)); } catch (e) { reject(e); }
  });
});
async function each(list, width, fn) {
  const queue = [...list];
  await Promise.all(Array.from({ length: width }, async () => { while (queue.length) await fn(queue.shift()); }));
}

const compact = (r) => ({
  id: r.id, workflow: r.name, event: r.event, branch: r.head_branch, sha: r.head_sha, at: Date.parse(r.created_at),
  result: r.status !== 'completed' ? 'running' : ['failure', 'timed_out', 'startup_failure'].includes(r.conclusion) ? 'failure' : r.conclusion,
  attempt: r.run_attempt, minutes: Math.max(0, (Date.parse(r.updated_at) - Date.parse(r.run_started_at)) / 60000),
  // GitHub names a run after the file when it could not read the workflow; there is no job and no log.
  ...(r.name.startsWith('.github/') && r.conclusion === 'failure' ? { causes: [`workflow file rejected by GitHub: ${path.basename(r.name)}`] } : {}),
});

export async function collect(state, { now = Date.now(), days = 7, cap = 60, api = gh } = {}) {
  const from = Math.max(now - days * DAY, (state.cursor ?? 0) - 6 * HOUR); // Runs of the last hours may have been running at the last call.
  for (let at = from; at < now; at += DAY / 2) { // GitHub lists at most 1,000 runs per question, so ask per half day.
    const span = `${new Date(at).toISOString().slice(0, 19)}Z..${new Date(Math.min(now, at + DAY / 2)).toISOString().slice(0, 19)}Z`;
    for (let page = 1; page <= 10; page++) {
      const { workflow_runs: list } = await api(`repos/${REPO}/actions/runs?per_page=100&page=${page}&created=${span}`);
      for (const r of list) { const old = state.runs[r.id], next = compact(r); state.runs[r.id] = old?.causes && old.attempt === next.attempt ? { ...next, causes: old.causes } : next; }
      if (list.length < 100) break;
    }
  }
  const todo = Object.values(state.runs).filter((r) => r.result === 'failure' && !r.causes).sort((a, b) => b.at - a.at).slice(0, cap);
  await each(todo, 8, async (run) => {
    const { jobs } = await api(`repos/${REPO}/actions/runs/${run.id}/jobs?per_page=100`);
    const causes = [];
    for (const job of jobs.filter((j) => j.conclusion === 'failure' && !ROLLUP.has(j.name))) {
      const log = await api(`repos/${REPO}/actions/jobs/${job.id}/logs`, { raw: true }).catch(() => ''); // Old logs are deleted; the step name still counts.
      causes.push(...causesOf({ workflow: run.workflow, job: job.name, steps: job.steps.filter((s) => s.conclusion === 'failure').map((s) => s.name) }, log));
    }
    run.causes = uniq(causes);
  });
  const pulls = [];
  for (let page = 1; page <= 10; page++) {
    const list = await api(`repos/${REPO}/pulls?state=closed&base=develop&sort=updated&direction=desc&per_page=100&page=${page}`);
    pulls.push(...list.filter((p) => p.merged_at && Date.parse(p.merged_at) >= now - days * DAY && !state.pulls[p.number]));
    if (list.length < 100 || Date.parse(list.at(-1).updated_at) < from) break;
  }
  const green = Object.values(state.runs).filter((r) => isGate(r) && r.result === 'success');
  await each(pulls.slice(0, cap), 8, async (p) => {
    const commits = await api(`repos/${REPO}/pulls/${p.number}/commits?per_page=100`);
    const passed = green.filter((r) => r.sha === p.head.sha).map((r) => r.at + r.minutes * 60000);
    state.pulls[p.number] = { openedAt: Date.parse(p.created_at), mergedAt: Date.parse(p.merged_at), greenAt: passed.length ? Math.min(...passed) : null, firstCommitAt: Math.min(...commits.map((c) => Date.parse(c.commit.author.date))) };
  });
  for (const [k, r] of Object.entries(state.runs)) if (r.at < now - 2 * days * DAY) delete state.runs[k];
  for (const [k, p] of Object.entries(state.pulls)) if (p.mergedAt < now - 2 * days * DAY) delete state.pulls[k];
  state.cursor = now;
  return state;
}

export async function main(argv, { out = console.log, api = gh, now = Date.now() } = {}) {
  const opt = (n, d) => { const i = argv.indexOf(n); return i < 0 ? d : argv[i + 1]; };
  const file = opt('--state', statePath()), days = Number(opt('--days', 7)), cap = Number(opt('--cap', 60));
  if (!(days > 0 && days <= 30) || !(cap > 0)) { out('ci-lessons: --days must be 1 to 30 and --cap positive'); return 2; }
  let state = { v: 1, cursor: 0, runs: {}, pulls: {} };
  try { const old = JSON.parse(fs.readFileSync(file, 'utf8')); if (old.v === 1) state = old; } catch { /* first call, or a damaged file: read again */ }
  try { await collect(state, { now, days, cap, api }); } catch (e) { out(`ci-lessons: GitHub could not be read: ${e.message}`); return 2; }
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, JSON.stringify(state)); fs.renameSync(temp, file);
  const fixes = JSON.parse(fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'ci-fixes.json'), 'utf8'));
  const a = analyse(state, { now, days, fixes });
  if (argv.includes('--json')) out(JSON.stringify(a, null, 1));
  else {
    out(summary(a));
    if (!argv.includes('--summary')) for (const c of a.repeating) out(`${String(c.runs).padStart(4)} runs  ${String(c.branches).padStart(2)} branches  ${String(c.minutes).padStart(5)} min  ${c.fix ?? 'no fix'}  ${c.cause}`);
  }
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = await main(process.argv.slice(2));
