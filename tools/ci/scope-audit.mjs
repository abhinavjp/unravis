// The safety net of impact selection. On a FULL run (master, the promotion pull request, the nightly), for every failing Go package or e2e spec:
// would the selection of the commits since the last green full state have included it? If not, the map is missing a dependency and the run says so.
//   node tools/ci/scope-audit.mjs --base <sha> [--head HEAD] [--logs <file>]... [--history <file>] [--report <file>]
// --logs        text of the failing jobs (`gh run view <id> --log-failed`, or a `go test -json` file). Failing packages are read from
//               `FAIL <package> 12.3s` lines and from {"Action":"fail","Package":...} lines; failing e2e specs from `<name>.spec.ts:<line>` lines of a failed run.
// Exit 1 with "wrongly skipped: <package or spec>, add path X to the map" for each miss. Exit 0 and one history line otherwise (recall = caught / failing).
// No failures, or no base, is a pass: there is nothing to audit.
import fs from 'node:fs';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { computeImpact, loadContext } from './impact.mjs';

/** Failing packages and specs from log text. Pure. */
export function parseFailures(text, allPackages = [], allSpecs = []) {
  const pkgs = new Set(), specs = new Set();
  const known = new Set(allPackages);
  for (const line of text.split(/\r?\n/)) {
    const j = line.indexOf('{"');
    if (j >= 0 && line.includes('"Action"')) {
      try { const o = JSON.parse(line.slice(j)); if (o.Action === 'fail' && o.Package && !o.Test) pkgs.add(o.Package); continue; } catch { /* not json */ }
    }
    let m = line.match(/(?:^|\s)FAIL\s+([\w.\/-]+)(?:\s+[\d.]+s|\s+\[(?:build|setup) failed\])/);
    if (m) { pkgs.add(m[1]); continue; }
    m = line.match(/(?:^|[\s/\\])([\w.-]+\.spec\.ts):\d+/);
    if (m && /\b(failed|✘|Error|\d+\) )/.test(line)) specs.add(m[1]);
  }
  return { packages: [...pkgs].filter((p) => !known.size || known.has(p)).sort(), specs: [...specs].filter((s) => !allSpecs.length || allSpecs.includes(s)).sort() };
}

/** Which failures the selection left out. Pure. */
export function audit(failures, impact) {
  const missed = [];
  if (impact.widen) return { missed, caught: failures.packages.length + failures.specs.length, total: failures.packages.length + failures.specs.length };
  for (const p of failures.packages) if (!impact.packages.includes(p)) missed.push({ kind: 'package', name: p });
  for (const s of failures.specs) if (!impact.e2e.all && !impact.e2e.specs.includes(s)) missed.push({ kind: 'spec', name: s });
  const total = failures.packages.length + failures.specs.length;
  return { missed, caught: total - missed.length, total };
}

function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  const logs = a.flatMap((x, i) => (x === '--logs' ? [a[i + 1]] : [])).filter((f) => f && fs.existsSync(f));
  const base = opt('--base', ''), head = opt('--head', 'HEAD');
  const ctx = loadContext(process.cwd());
  const failures = parseFailures(logs.map((f) => fs.readFileSync(f, 'utf8')).join('\n'), ctx.allPackages, ctx.allSpecs);
  const total = failures.packages.length + failures.specs.length;
  if (total === 0) { console.log('scope-audit: no failing package or spec, nothing to audit.'); return; }
  console.log(`scope-audit: failing now: ${[...failures.packages, ...failures.specs].join(', ')}`);
  if (!base) { console.log('scope-audit: no known-green base commit, so no selection to compare with.'); return; }
  const files = execFileSync('git', ['diff', '--no-renames', '--name-only', base, head], { windowsHide: true, encoding: 'utf8', maxBuffer: 64 << 20 }).split('\n').filter(Boolean);
  const impact = computeImpact(files, ctx);
  const r = audit(failures, impact);
  const rep = opt('--report', '');
  if (rep) fs.writeFileSync(rep, JSON.stringify({ base, head, files: files.length, widen: impact.widen, failures, ...r }, null, 1));
  const hp = opt('--history', '');
  if (hp) {
    const prev = fs.existsSync(hp) ? fs.readFileSync(hp, 'utf8').split('\n').filter(Boolean) : [];
    const line = JSON.stringify({ at: new Date().toISOString(), kind: 'scope-audit', head, base, failing: r.total, caught: r.caught, recall: r.total ? r.caught / r.total : 1 });
    fs.writeFileSync(hp, [...prev, line].slice(-200).join('\n') + '\n');
  }
  console.log(`scope-audit: ${r.caught} of ${r.total} failures were inside the selection of ${files.length} changed files (recall ${r.total ? Math.round((100 * r.caught) / r.total) : 100}%).`);
  if (r.missed.length) {
    for (const m of r.missed) console.error(`::error::wrongly skipped: ${m.kind} ${m.name}, add the path that changed to tools/ci/impact-map.json (changed: ${files.slice(0, 12).join(', ')}${files.length > 12 ? ', ...' : ''})`);
    process.exit(1);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
