// Post-merge failure audit: when the full CI run after a push to develop fails, is it a real escape from the
// pull request gate, a flaky test, or the network? Reads GitHub through `gh`, prints a report, changes nothing.
//   node tools/ci/selection-audit.mjs [--limit 200] [--repo owner/name] [--workflow ci.yml] [--branch develop]
//        [--quarantine docs/ci/flaky-tests.txt] [--out report.md] [--json]
// Classes of a failing run, in order of precedence:
//   network        the log shows a network error and has no "--- FAIL:" line;
//   quarantined    every failing test is listed in the quarantine file (docs/ci/flaky-tests.txt);
//   escape-suspect the same test failed in two failing runs that are neighbours in time and <= 24 h apart
//                  (a persistent break, so the pull request gate probably let it through);
//   flake-suspect  anything else.
// Cancelled runs are "superseded" (the newest push wins by design) and are not classified. Network runs have no
// tests, so they are left out when looking for neighbours. Failure rate = failure / (success + failure).
// Exit 0 when a report was produced; 2 on a usage error or when `gh` fails (message on stderr).
import fs from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const LOG_CAP = 8 * 1024 * 1024;
const DAY_MS = 24 * 60 * 60 * 1000;
const CLASSES = ['network', 'quarantined', 'escape-suspect', 'flake-suspect'];
const NETWORK_PATTERNS = ['read "https://', 'Get "https://', 'TLS handshake timeout', 'i/o timeout', 'connection reset by peer', 'unexpected EOF'];

// ---- pure core ----

// Test names from "--- FAIL: <Name> (0.98s)" lines (also when go test indents them under "    | ") and from the
// compare step's "NEW FAILURE <package>.<Test>" lines (reduced to the Test name), sorted, unique, subtests kept ("A/B").
// A line only counts when the marker starts the output text (after an optional `gh` log prefix and a timestamp),
// so `+ echo '--- FAIL: X'` or `run: echo "--- FAIL: X"` is ignored.
export function parseFailedTests(logText) {
  const names = new Set();
  for (const raw of String(logText || '').split('\n')) {
    for (const marker of ['--- FAIL: ', 'NEW FAILURE ']) {
      const i = raw.indexOf(marker);
      if (i < 0) continue;
      const before = raw.slice(0, i).replace(/^.*?\d{4}-\d\d-\d\dT[\d:.]+Z/, '').replace(/^[^\t]*\t[^\t]*\t/, '');
      if (before.replace(/[\s|]/g, '') !== '') continue;
      const m = /^(\S+)/.exec(raw.slice(i + marker.length).replace(/\r$/, ''));
      if (!m) continue;
      names.add(marker === 'NEW FAILURE ' ? (/\.((?:Test|Example|Fuzz|Benchmark)[^.]*)$/.exec(m[1])?.[1] ?? m[1]) : m[1]);
    }
  }
  return [...names].sort();
}

// True when the log shows a network error and no test failed.
export function networkCause(logText) {
  const t = String(logText || '');
  return NETWORK_PATTERNS.some((p) => t.includes(p)) && parseFailedTests(t).length === 0;
}

// runs: newest first. Returns { classified: [{ ...run, class }], superseded } (classified keeps the input order).
export function classify(runs, { quarantined = new Set() } = {}) {
  const failing = runs.filter((r) => r.conclusion === 'failure');
  const superseded = runs.filter((r) => r.conclusion === 'cancelled').length;
  const when = (r) => Date.parse(r.createdAt);
  const repeat = new Set();
  const byTime = failing.filter((r) => !r.network).sort((a, b) => when(a) - when(b));
  for (let i = 1; i < byTime.length; i++) {
    const a = byTime[i - 1], b = byTime[i];
    if (when(b) - when(a) > DAY_MS) continue;
    const seen = new Set(a.tests || []);
    if ((b.tests || []).some((t) => seen.has(t))) { repeat.add(a); repeat.add(b); }
  }
  const classified = failing.map((r) => {
    const tests = r.tests || [];
    let cls;
    if (r.network) cls = 'network';
    else if (tests.length > 0 && tests.every((t) => quarantined.has(t))) cls = 'quarantined';
    else if (repeat.has(r)) cls = 'escape-suspect';
    else cls = 'flake-suspect';
    return { ...r, class: cls };
  });
  return { classified, superseded };
}

const round = (n, d) => Math.round(n * 10 ** d) / 10 ** d;

export function summarize(classified, allRuns) {
  const count = (c) => allRuns.filter((r) => r.conclusion === c).length;
  const success = count('success'), failure = count('failure'), cancelled = count('cancelled');
  const classes = Object.fromEntries(CLASSES.map((c) => [c, classified.filter((r) => r.class === c).length]));
  const perTest = new Map();
  for (const r of classified) for (const t of new Set(r.tests || [])) {
    if (!perTest.has(t)) perTest.set(t, { runs: 0, classes: new Set() });
    const e = perTest.get(t); e.runs++; e.classes.add(r.class);
  }
  const topTests = [...perTest].map(([test, e]) => ({ test, failingRuns: e.runs, classes: CLASSES.filter((c) => e.classes.has(c)) }))
    .sort((a, b) => b.failingRuns - a.failingRuns || (a.test < b.test ? -1 : 1)).slice(0, 10);
  const ms = classified.reduce((s, r) => s + Math.max(0, Date.parse(r.updatedAt) - Date.parse(r.createdAt) || 0), 0);
  return {
    totals: { runs: allRuns.length, success, failure, cancelled },
    failureRate: success + failure > 0 ? round(failure / (success + failure), 4) : null,
    classes,
    topTests,
    failingMinutes: round(ms / 60000, 1),
    failures: classified.map((r) => ({ id: r.id, sha: r.sha, createdAt: r.createdAt, class: r.class, failedJobs: r.failedJobs || [], tests: r.tests || [] })),
  };
}

export function renderJson(s) { return JSON.stringify(s, null, 2) + '\n'; }

export function renderMarkdown(s) {
  const pct = s.failureRate === null ? 'n/a' : `${(s.failureRate * 100).toFixed(1)}%`;
  const L = ['# Post-merge failure audit', '',
    '| | count |', '|---|---|',
    `| runs | ${s.totals.runs} |`, `| success | ${s.totals.success} |`, `| failure | ${s.totals.failure} |`,
    `| cancelled (superseded) | ${s.totals.cancelled} |`, '',
    `Failure rate: ${pct} (failure / (success + failure))`, '',
    `CI time spent in failing runs: ${s.failingMinutes} minutes`, '',
    '## Failures by class', '', '| class | runs |', '|---|---|',
    ...CLASSES.map((c) => `| ${c} | ${s.classes[c]} |`), '',
    '## Top failing tests', ''];
  if (s.topTests.length === 0) L.push('none');
  else L.push('| test | failing runs | classes |', '|---|---|---|', ...s.topTests.map((t) => `| ${t.test} | ${t.failingRuns} | ${t.classes.join(', ')} |`));
  L.push('', '## Failing runs', '');
  if (s.failures.length === 0) L.push('none');
  else L.push('| run | sha | created | class | failed jobs | tests |', '|---|---|---|---|---|---|',
    ...s.failures.map((f) => `| ${f.id} | ${String(f.sha || '').slice(0, 7)} | ${f.createdAt} | ${f.class} | ${f.failedJobs.join(', ')} | ${f.tests.join(', ')} |`));
  return L.join('\n') + '\n';
}

// ---- I/O shell ----

// Quarantine lines are "<package>.<Test> BL-id until=... reason"; logs only name "<Test>", so both forms are added.
export function readQuarantine(file) {
  const set = new Set();
  if (!file || !fs.existsSync(file)) return set;
  for (const raw of fs.readFileSync(file, 'utf8').split('\n')) {
    const line = raw.trim(); if (!line || line.startsWith('#')) continue;
    const tok = line.split(/\s+/)[0];
    set.add(tok);
    const m = /\.((?:Test|Example|Fuzz|Benchmark)[^.]*)$/.exec(tok);
    if (m) set.add(m[1]);
  }
  return set;
}

function defaultGh(args) {
  const r = spawnSync('gh', args, { windowsHide: true, maxBuffer: 256 * 1024 * 1024 });
  if (r.error) throw new Error(`gh ${args.slice(0, 2).join(' ')}: ${r.error.message}`);
  if (r.status !== 0) throw new Error(`gh ${args.slice(0, 2).join(' ')} exited ${r.status}: ${String(r.stderr || '').trim()}`);
  return r.stdout;
}

const USAGE = 'usage: selection-audit.mjs [--limit N] [--repo owner/name] [--workflow ci.yml] [--branch develop] [--quarantine file] [--out file] [--json]';

function parseArgs(argv) {
  const o = { limit: 200, repo: null, workflow: 'ci.yml', branch: 'develop', quarantine: 'docs/ci/flaky-tests.txt', out: null, json: false };
  const valued = { '--limit': 'limit', '--repo': 'repo', '--workflow': 'workflow', '--branch': 'branch', '--quarantine': 'quarantine', '--out': 'out' };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--json') o.json = true;
    else if (Object.hasOwn(valued, a)) {
      const v = argv[++i];
      if (v === undefined || v.startsWith('--')) throw new UsageError(`${a} needs a value`);
      o[valued[a]] = v;
    } else throw new UsageError(`unknown argument ${a}`);
  }
  if (!/^[1-9]\d*$/.test(String(o.limit))) throw new UsageError('--limit must be a positive integer');
  o.limit = Number(o.limit);
  return o;
}
class UsageError extends Error {}

const text = (v) => (Buffer.isBuffer(v) ? v : Buffer.from(String(v ?? ''), 'utf8'));

export async function main(argv, { gh = defaultGh, stdout = (s) => process.stdout.write(s), stderr = (s) => process.stderr.write(s) } = {}) {
  let o;
  try { o = parseArgs(argv); } catch (e) { stderr(`${e.message}\n${USAGE}\n`); return 2; }
  try {
    const call = (args) => text(gh(args));
    const json = (args) => JSON.parse(call(args).toString('utf8'));
    const repo = o.repo || json(['repo', 'view', '--json', 'nameWithOwner']).nameWithOwner;
    const list = json(['run', 'list', '--repo', repo, '--workflow', o.workflow, '--branch', o.branch, '--event', 'push', '--limit', String(o.limit),
      '--json', 'databaseId,conclusion,headSha,createdAt,updatedAt']);
    const runs = list.map((r) => ({ id: r.databaseId, sha: r.headSha, createdAt: r.createdAt, updatedAt: r.updatedAt, conclusion: r.conclusion, failedJobs: [], tests: [], network: false }))
      .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
    for (const r of runs) {
      if (r.conclusion !== 'failure') continue;
      const jobs = json(['run', 'view', String(r.id), '--repo', repo, '--json', 'jobs']).jobs || [];
      r.failedJobs = jobs.filter((j) => j.conclusion === 'failure').map((j) => j.name);
      const log = call(['run', 'view', String(r.id), '--repo', repo, '--log-failed']).subarray(0, LOG_CAP).toString('utf8');
      r.tests = parseFailedTests(log);
      r.network = networkCause(log);
    }
    const { classified } = classify(runs, { quarantined: readQuarantine(o.quarantine) });
    const summary = summarize(classified, runs);
    const report = o.json ? renderJson(summary) : renderMarkdown(summary);
    if (o.out) fs.writeFileSync(o.out, report); else stdout(report);
    return 0;
  } catch (e) {
    stderr(`selection-audit: ${e.message}\n`);
    return 2;
  }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === fs.realpathSync(process.argv[1])) {
  process.exit(await main(process.argv.slice(2)));
}
