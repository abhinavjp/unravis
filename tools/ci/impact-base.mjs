// Which commit is the last one whose full state is known green, so a push to develop can check only what changed since then.
//   node tools/ci/impact-base.mjs [--repo owner/name] [--head HEAD] [--max-age-hours 24]     prints key=value lines (also to $GITHUB_OUTPUT)
// The base is the head_sha of the newest successful run of ci.yml on develop (a run is successful only when every job in it passed, the
// skipped ones included, so a green run at commit M means "everything is green at M" by induction from the last unselected run).
// Anything doubtful returns base= (empty) and the caller runs everything: no run found, the newest green run is older than the limit,
// the commit is not an ancestor of head (a force-push), or gh is unavailable.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';

/** Pure choice. runs: [{head_sha, conclusion, status, created_at, event, head_branch}], newest first. Returns { base, reason }. */
export function pickBase(runs, nowMs, { maxAgeHours = 24, branch = 'develop', isAncestor = () => true, exclude = '' } = {}) {
  // NaN (a mistyped --max-age-hours) compares false with every age and would accept a green run of any age: a doubt, so run everything.
  if (!(maxAgeHours > 0)) return { base: '', reason: `the age limit ${maxAgeHours} is not a positive number of hours` };
  for (const r of runs) {
    if (r.head_branch !== branch || r.head_sha === exclude) continue;
    if (r.event === 'workflow_dispatch') continue; // a manual run may run only part of the jobs (regenerate baselines), so it proves nothing
    if (r.status !== 'completed' || r.conclusion !== 'success') continue;
    const age = nowMs - Date.parse(r.created_at);
    if (!(age >= 0)) return { base: '', reason: `run ${r.head_sha.slice(0, 9)} has no usable time` };
    if (age > maxAgeHours * 3600e3) return { base: '', reason: `the newest green run (${r.head_sha.slice(0, 9)}) is ${(age / 3600e3).toFixed(1)} h old, over the ${maxAgeHours} h limit` };
    if (!isAncestor(r.head_sha)) return { base: '', reason: `the newest green run (${r.head_sha.slice(0, 9)}) is not an ancestor of this commit` };
    return { base: r.head_sha, reason: `newest green run on ${branch}: ${r.head_sha.slice(0, 9)}, ${(age / 3600e3).toFixed(1)} h old` };
  }
  return { base: '', reason: `no successful run of ci.yml on ${branch} found` };
}

function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  const repo = opt('--repo', process.env.GITHUB_REPOSITORY || '');
  const head = execFileSync('git', ['rev-parse', opt('--head', 'HEAD')], { windowsHide: true, encoding: 'utf8' }).trim();
  const maxAgeHours = Number(opt('--max-age-hours', '24'));
  const emit = (k, v) => { console.log(`${k}=${v}`); if (process.env.GITHUB_OUTPUT) fs.appendFileSync(process.env.GITHUB_OUTPUT, `${k}=${v}\n`); };
  let result;
  try {
    const out = execFileSync('gh', ['api', `repos/${repo}/actions/workflows/ci.yml/runs?branch=develop&status=success&per_page=30`], { windowsHide: true, encoding: 'utf8', maxBuffer: 32 << 20 });
    const runs = JSON.parse(out).workflow_runs || [];
    const isAncestor = (sha) => {
      try { execFileSync('git', ['cat-file', '-e', `${sha}^{commit}`], { windowsHide: true, stdio: 'ignore' }); } catch { try { execFileSync('git', ['fetch', '--no-tags', '--depth=1', 'origin', sha], { windowsHide: true, stdio: 'ignore' }); } catch { return false; } }
      try { execFileSync('git', ['merge-base', '--is-ancestor', sha, head], { windowsHide: true, stdio: 'ignore' }); return true; } catch { return false; }
    };
    result = pickBase(runs, Date.now(), { maxAgeHours, isAncestor, exclude: head });
  } catch (e) {
    result = { base: '', reason: `could not ask GitHub for the last green run (${String(e.message).split('\n')[0]})` };
  }
  console.log(result.reason);
  emit('base', result.base); emit('base_reason', result.reason);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
