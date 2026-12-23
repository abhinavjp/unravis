// A broken develop is repaired before anything else is merged on top of it (owner ask 2026-12-23, BL-REV-03; docs/ci/PR-TEXT.md).
// Run:  node tools/ci/develop-health.mjs [--pr-body-file <file>]      needs `gh` with actions: read, and GITHUB_REPOSITORY
//
// Full CI (ci.yml) runs only after the merge, so a pull request can be green while develop is red. From 20 Dec 10:27 to 21 Dec 07:41 UTC
// develop failed 19 times for one cause while 19 pull requests merged. Exit 1 = develop has failed at least STREAK full runs in a row over
// at least HOURS hours, and this pull request does not say why it may go in. Short breaks do not block: a fix is normally under way.
// The pull request that repairs develop, or one that cannot wait, has a line in its description:   Develop-red: <what it repairs, or why it cannot wait>
// If GitHub cannot be read, the check passes with a warning: that says nothing about the change.
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

export const STREAK = 3;
export const HOURS = 2;
const REASON = 12;

/** runs: newest first, as GitHub lists them. A cancelled or unfinished run says nothing, so it neither breaks nor extends the streak. */
export function redStreak(runs) {
  const streak = [];
  for (const run of runs) {
    if (run.status !== 'completed' || !['success', 'failure', 'timed_out', 'startup_failure'].includes(run.conclusion)) continue;
    if (run.conclusion === 'success') break;
    streak.push(run);
  }
  return streak;
}

export function waiver(body) {
  const m = /^[ \t>*-]*Develop-red:[ \t]*(.+)$/im.exec(String(body ?? '').replace(/<!--[\s\S]*?-->/g, '').replace(/\r/g, ''));
  return m && m[1].trim().length >= REASON ? m[1].trim() : '';
}

/** Returns { ok, text }. */
export function judge({ runs, body, now = Date.now() }) {
  const red = redStreak(runs);
  if (!red.length) return { ok: true, text: 'develop: the newest full run passed.' };
  const first = red.at(-1);
  const hours = (now - Date.parse(first.created_at)) / 3600000;
  const what = `develop is red: ${red.length} full run(s) in a row failed, for ${hours.toFixed(1)} h, since ${first.html_url} (${String(first.head_sha).slice(0, 8)}). Newest: ${red[0].html_url}`;
  if (red.length < STREAK || hours < HOURS) return { ok: true, warn: true, text: `${what}. Not blocking yet (${STREAK} runs and ${HOURS} h).` };
  const why = waiver(body);
  if (why) return { ok: true, warn: true, text: `${what}. This pull request goes in because: ${why}` };
  return { ok: false, text: `${what}.\nRepair develop first. If this pull request repairs it, or cannot wait, add a line to the description and re-run this job:\n  Develop-red: <what it repairs, or why it cannot wait>\nWhen develop is green again, re-run this job; no commit is needed.` };
}

function main(argv) {
  const at = argv.indexOf('--pr-body-file');
  const body = at < 0 ? '' : readFileSync(argv[at + 1], 'utf8');
  const r = spawnSync('gh', ['api', `repos/${process.env.GITHUB_REPOSITORY}/actions/workflows/ci.yml/runs?branch=develop&event=push&per_page=50`], { encoding: 'utf8', windowsHide: true, maxBuffer: 64 << 20 });
  let runs;
  try { runs = JSON.parse(r.stdout).workflow_runs; } catch { /* below */ }
  if (r.status !== 0 || !Array.isArray(runs)) { console.log(`::warning::could not read develop's CI runs, so its health is unknown: ${String(r.stderr || r.error?.message || 'no answer').trim().slice(0, 200)}`); return 0; }
  const v = judge({ runs, body });
  console.log(v.ok ? (v.warn ? `::warning::${v.text}` : v.text) : `::error::${v.text.split('\n')[0]}\n${v.text}`);
  return v.ok ? 0 : 1;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = main(process.argv.slice(2));
