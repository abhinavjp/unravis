#!/usr/bin/env node
// Merges raw measurement files into docs/ci/instant-baseline.json (the data behind INSTANT-BASELINE.md and the explorer).
//   node tools/instant/compose-baseline.mjs --bench a.json,b.json --gh gh-times.json [--out docs/ci/instant-baseline.json] [--note "text"]
// It adds nothing that was not measured: every number in the output comes from a bench json (this harness) or a gate-times json.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { root } from './bench.mjs';

const a = process.argv.slice(2);
const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
const benches = (opt('--bench', '') || '').split(',').filter(Boolean).map((p) => JSON.parse(fs.readFileSync(p, 'utf8')));
const gh = JSON.parse(fs.readFileSync(opt('--gh', ''), 'utf8'));
const out = opt('--out', path.join(root, 'docs/ci/instant-baseline.json'));
const set = JSON.parse(fs.readFileSync(path.join(root, 'tools/instant/commit-set.json'), 'utf8')).commits;

const scenarios = benches.flatMap((b) => b.scenarios.map((s) => ({ id: s.id, group: s.group, label: s.label, cold: s.cold, n: s.n, median: s.median, min: s.min, max: s.max, seconds: s.seconds, status: s.status, info: s.info })));
const selection = set.map((c) => {
  const s = scenarios.find((x) => x.id === `select-${c.id}`);
  const files = execFileSync('git', ['diff', '--no-renames', '--name-only', `${c.sha}^1`, c.sha], { cwd: root, encoding: 'utf8', windowsHide: true }).split('\n').filter(Boolean).length;
  return { id: c.id, class: c.class, sha: c.sha.slice(0, 9), files, packages: s?.info?.packages ?? '-', e2e: s?.info?.e2eSpecs ?? '-', widen: s?.info?.widen === 'true' ? 'yes: everything runs' : 'no', seconds: s?.median ?? null };
});
const ghRows = [];
const pick = (wf, label, job) => { const w = gh[wf]; if (!w) return; if (job === 'wall') ghRows.push({ label, median: w.wall.med, min: null, max: w.wall.max, n: w.wall.n }); else { const j = w.jobs[job]; if (j) ghRows.push({ label, median: j.med, min: null, max: j.max, n: j.n }); } };
pick('Fast gate [pull_request]', 'Fast gate, pull request: whole run', 'wall');
pick('Fast gate [pull_request]', '  longest job: go-tests-windows 4/4', 'go-tests-windows (4/4)');
pick('Fast gate [pull_request]', '  ci-tools', 'ci-tools');
pick('Fast gate [pull_request]', '  required check fast-build (only collects results)', 'fast-build');
pick('Fast gate [push]', 'Fast gate, push to develop: whole run', 'wall');
pick('CI [push]', 'Full CI, push: whole run', 'wall');
pick('CI [push]', '  longest job: go-tests 3/4', 'go-tests (3/4)');
pick('CI [push]', '  longest job: go-race 3/4', 'go-race (3/4)');
pick('CI [schedule]', 'Full CI, nightly: whole run', 'wall');

const first = benches[0]?.meta || {};
const loads = benches.flatMap((b) => b.meta.loadBeforeRounds || []);
const data = {
  title: 'Where every second of the feedback loop goes',
  subtitle: `Measured on ${first.host} (${first.cores} logical cores, ${first.platform}), ${first.go}, below normal priority, while other threads were running (machine CPU load before each round: ${loads.join(', ')} percent). Interleaved runs, median with min to max. Commit ${String(first.commit).slice(0, 9)}. Raw files: docs/ci/instant-baseline.json.`,
  goal: 'Target: a routine change gets trustworthy test feedback in about one second. This page is the starting line, measured; nothing here is an estimate unless it says so.',
  generated: new Date().toISOString().slice(0, 10),
  note: opt('--note', ''),
  meta: { hosts: [...new Set(benches.map((b) => b.meta.host))], go: first.go, node: first.node, cores: first.cores, loads, benchRuns: benches.map((b) => b.meta.runs) },
  groupNotes: {
    'Go tool floor': 'What the go command costs with nothing to do. Every Go-based gate pays this before it tests anything.',
    'Go test, everything cached': 'Go reuses a stored result only after it has re-linked every test binary, so a fully cached run still costs about a third of a second per package.',
    'One edit, one package': 'The developer loop: change one tracked file (appended comment, always restored), then run the package.',
    'Selection tool (impact.mjs) on the fixed commits': 'What today\'s package-level selection would run for 8 real pull requests, and what deciding that costs. Computed against the current tree.',
    'Cold Go cache (throw-away GOCACHE)': 'Empty build cache in a throw-away folder (deleted afterwards); the shared cache was never cleared.',
  },
  scenarios,
  selection,
  selectionNote: 'Selection is by package dependency, so one change in a widely imported package selects about half of the module; tools/ci and workflow changes select everything by design (wide paths).',
  github: ghRows,
  githubNote: 'Hosted-runner wall-clock from the last runs (tools/ci/gate-times.mjs). GitHub has a floor of runner start, checkout and cache restore of tens of seconds per job, so it can never be sub-second; the lever there is not running jobs at all.',
};
fs.writeFileSync(out, JSON.stringify(data, null, 1) + '\n');
console.log(`wrote ${out}: ${scenarios.length} scenarios, ${selection.length} commits, ${ghRows.length} GitHub rows`);
