// Compares a Playwright JSON report of the e2e suite (tools/e2e) with tools/ci/e2e-linux-known-failures.txt.
//   node tools/ci/compare-e2e-failures.mjs --json report.json --baseline tools/ci/e2e-linux-known-failures.txt [--out summary.md]
// Sharded run: pass --json once per shard (--json r1.json --json r2.json ...). The reports are merged into one result: tests, failures, skips and
// run errors are summed, the baseline and --max-skipped apply to the sum. Every file must be there and be valid JSON (a missing or unreadable
// shard report is exit 2, never a pass), and every file must hold at least one test unless --allow-empty-inputs is given (only for a by-hand run
// with a title filter, where a shard can honestly have nothing to run). The same file twice is exit 2.
// Failure name: "<spec file> > <test title>". A test that fails, times out or is interrupted counts. A skipped test does not.
// A test that passed only on a retry (flaky) counts as a failure too: the suite runs with no retries, so a flaky test is a bug to fix.
// A test with no result at all (never started: the run was interrupted) or with an interrupted result counts as a failure. An error
// in the report itself (for example the demo app failing to stop at the end) is "RUN ERROR" and fails the run, listed or not.
// --max-skipped N fails the run when more than N tests skipped (a change that makes many tests skip must not stay green).
// A shard reaching its config.maxFailures limit always fails, even with only known failures. Its unrun tests (including omitted
// tests counted in JSON stats) are reported separately and never pass or mark baseline entries fixed.
// Exit 0: no failure outside the baseline. Exit 1: prints "NEW FAILURE <name>" per line. Exit 2: bad input, or a report with no
// tests in it (an empty run must not look green). A baseline line that now passes prints a ::notice:: and is NOT an error (trim by hand).
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

/** Walks the report and returns every test with its file, title and final status. */
export function readReport(report) {
  const tests = [];
  // Describe titles are part of the name, so two tests with one title in different groups stay apart. The file-level suite has the file name as title.
  const walk = (suite, file, path) => {
    const f = suite.file || file;
    for (const spec of suite.specs || []) {
      for (const t of spec.tests || []) {
        const results = t.results || [];
        let status = t.status;
        // A test that never started (no result) or was interrupted did not pass, whatever its status says.
        const unrun = ['skipped', 'interrupted'].includes(status) || results.length === 0 || results.some((r) => ['skipped', 'interrupted'].includes(r.status));
        if (results.length === 0 || results.some((r) => r.status === 'interrupted')) status = 'unexpected';
        else if (results.every((r) => r.status === 'skipped')) status = 'skipped';
        else if (!['expected', 'unexpected', 'flaky', 'skipped'].includes(status)) status = 'unexpected';
        tests.push({ name: [spec.file || f, ...path, spec.title].join(' > '), status, unrun,
          failed: t.status === 'unexpected' && results.some((r) => ['failed', 'timedOut'].includes(r.status)) });
      }
    }
    for (const child of suite.suites || []) walk(child, f, child.title ? [...path, child.title] : path);
  };
  for (const suite of report.suites || []) walk(suite, suite.file || '', []);
  return tests;
}

/** Merges the JSON reports of the shards of one run into one report: suites and run errors are joined. */
export function mergeReports(reports) {
  return { suites: reports.flatMap((r) => r.suites || []), errors: reports.flatMap((r) => r.errors || []),
    stoppedShards: reports.flatMap((r, i) => stoppedShards(r, r.shard ?? i + 1)) };
}

// JSON stats also count selected tests omitted from the suites of an incomplete report.
function stoppedShards(report, shard = 1) {
  if (report.stoppedShards) return report.stoppedShards;
  const limit = report.config?.maxFailures;
  const tests = readReport(report);
  const failures = Math.max(tests.filter(t => t.failed).length, report.stats?.unexpected ?? 0);
  if (!Number.isSafeInteger(limit) || limit <= 0 || failures < limit) return [];
  const stats = report.stats;
  const statsTotal = stats ? ['expected', 'unexpected', 'flaky', 'skipped'].reduce((n, key) => n + (stats[key] ?? 0), 0) : 0;
  const total = Math.max(tests.length, statsTotal);
  const unrun = tests.filter(t => t.unrun).length + total - tests.length;
  return [`shard ${shard} stopped after ${limit} failures (E2E_MAX_FAILURES): ${unrun} of ${total} tests did not run`];
}

export function compare(report, baselineText, maxSkipped = Infinity) {
  const tests = readReport(report);
  const baseline = new Set(baselineText.split('\n').map((s) => s.trim()).filter((s) => s && !s.startsWith('#')));
  const bad = new Set(['unexpected', 'flaky']);
  const failures = tests.filter((t) => bad.has(t.status)).map((t) => t.name).sort();
  const passed = new Set(tests.filter((t) => t.status === 'expected' && !t.unrun).map((t) => t.name));
  const fresh = failures.filter((f) => !baseline.has(f));
  const stale = [...baseline].filter((b) => passed.has(b));
  const count = (s) => tests.filter((t) => t.status === s).length;
  const errors = (report.errors || []).map((e) => String(e.message || e).split('\n')[0]);
  return { total: tests.length, passed: tests.filter(t => t.status === 'expected' && !t.unrun).length, skipped: count('skipped'), failures, fresh, stale, baselineSize: baseline.size, errors, stoppedShards: stoppedShards(report), tooManySkipped: count('skipped') > maxSkipped };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const args = process.argv.slice(2);
  const opt = (n) => { const i = args.indexOf(n); return i < 0 ? null : args[i + 1]; };
  const jsonFiles = args.flatMap((a, i) => (a === '--json' ? [args[i + 1]] : []));
  const baselineFile = opt('--baseline'), out = opt('--out');
  const allowEmptyInputs = args.includes('--allow-empty-inputs');
  const maxSkipped = opt('--max-skipped') === null ? Infinity : Number(opt('--max-skipped'));
  // A limit that is not a whole number (a typo, a missing value) would compare false with every count and switch the check off.
  if (maxSkipped !== Infinity && !(Number.isSafeInteger(maxSkipped) && maxSkipped >= 0 && /^\d+$/.test(opt('--max-skipped')))) {
    console.error(`--max-skipped needs a whole number of 0 or more, not ${JSON.stringify(opt('--max-skipped'))}`); process.exit(2);
  }
  if (!jsonFiles.length || jsonFiles.some((f) => !f || f.startsWith('--')) || !baselineFile) { console.error('usage: --json <report.json> [--json <more.json> ...] --baseline <file> [--out summary.md] [--max-skipped N] [--allow-empty-inputs]'); process.exit(2); }
  if (new Set(jsonFiles.map((f) => path.resolve(f))).size !== jsonFiles.length) { console.error('The same report file is given twice.'); process.exit(2); }
  const reports = [];
  for (const jsonFile of jsonFiles) {
    let one;
    try { one = JSON.parse(fs.readFileSync(jsonFile, 'utf8')); } catch (e) { console.error(`cannot read ${jsonFile}: ${e.message}`); process.exit(2); }
    if (jsonFiles.length > 1 && !allowEmptyInputs && readReport(one).length === 0) { console.error(`${jsonFile} has no tests: that shard did not run.`); process.exit(2); }
    reports.push({ ...one, shard: Number(/results-shard(\d+)\.json$/.exec(jsonFile)?.[1] ?? reports.length + 1) });
  }
  const report = mergeReports(reports);
  const baselineText = fs.existsSync(baselineFile) ? fs.readFileSync(baselineFile, 'utf8') : '';
  const r = compare(report, baselineText, maxSkipped);
  if (r.total === 0) { console.error('The report has no tests: the run did not happen.'); process.exit(2); }
  for (const s of r.stale) console.log(`::notice::baseline entry now passes, trim it from ${baselineFile}: ${s}`);
  for (const f of r.fresh) console.log(`NEW FAILURE ${f}`);
  for (const e of r.errors) console.log(`RUN ERROR ${e}`);
  for (const message of r.stoppedShards) console.log(message);
  if (r.tooManySkipped) console.log(`TOO MANY SKIPPED ${r.skipped} tests skipped, the limit is ${maxSkipped}`);
  const merged = jsonFiles.length > 1 ? `| reports merged | ${jsonFiles.length} |\n` : '';
  const summary = `### e2e failures vs baseline\n\n| | count |\n|---|---|\n${merged}| tests | ${r.total} |\n| passed | ${r.passed} |\n| skipped | ${r.skipped} |\n| failing now | ${r.failures.length} |\n| in baseline | ${r.baselineSize} |\n| new | ${r.fresh.length} |\n| baseline now passing | ${r.stale.length} |\n` + (r.stoppedShards.length ? '\n' + r.stoppedShards.join('\n') + '\n' : '');
  if (process.env.GITHUB_STEP_SUMMARY) fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, summary + (r.fresh.length ? '\n' + r.fresh.map((f) => `- NEW FAILURE \`${f}\``).join('\n') + '\n' : '') + (r.errors.length ? '\n' + r.errors.map((e) => `- RUN ERROR ${e}`).join('\n') + '\n' : '') + (r.tooManySkipped ? `\n- TOO MANY SKIPPED: ${r.skipped}, limit ${maxSkipped}\n` : ''));
  if (out) fs.writeFileSync(out, summary);
  console.log(`${r.total} tests, ${r.failures.length} failing, ${r.baselineSize} in baseline, ${r.fresh.length} new`);
  process.exit(r.fresh.length || r.errors.length || r.tooManySkipped || r.stoppedShards.length ? 1 : 0);
}
