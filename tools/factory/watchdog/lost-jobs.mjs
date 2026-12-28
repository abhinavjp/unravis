// BL-1652: a GitHub job that hung while checking out the code ran no test, but it still turns fast-build red and stops the merge entry.
// This starts such a run again once and re-arms the entry. It is not "run again until green":
// - only when every failed job of the FIRST attempt was stopped by GitHub's own time limit in the checkout step, with nothing of ours run
//   (fast-build and go-cover fail only because that job's result is missing);
// - one failed test, or a run somebody cancelled, and nothing is started;
// - GitHub's attempt number is the memory: a second attempt is judged like any other and is never started again from here.
// The watchdog runs it as its own short program from the factory's copy of develop, like the merge entries: node lost-jobs.mjs --state <folder>
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { REPO, REQUIRED_CHECK, runGh } from './merge-when-green.mjs';
import { readJson } from './lib/jobs.mjs';
import { listPackets, settleStep } from './lib/packets.mjs';

const ACTIONS_APP_ID = 15368;
const CHECKOUT = 'Check out the code';
const FOLLOWERS = new Set([REQUIRED_CHECK, 'go-cover']);
const FINE = new Set(['success', 'skipped', 'neutral']);

function api(gh, endpoint) {
  const out = gh(['api', '-H', 'Cache-Control: no-cache', endpoint]);
  if (out.code !== 0) throw new Error(`GitHub did not answer: ${out.stderr.trim().slice(0, 200)}`);
  return JSON.parse(out.stdout);
}

/** True when the job was stopped in its checkout step and nothing after it ran. */
export function stoppedAtCheckout(job) {
  const steps = job.steps ?? [];
  const at = steps.findIndex((step) => step.name === CHECKOUT);
  return job.conclusion === 'cancelled' && at >= 0 && steps[at].conclusion === 'cancelled'
    && steps.slice(0, at).every((step) => step.name === 'Set up job')
    && steps.slice(at + 1).every((step) => step.conclusion === 'skipped' || /^(?:Post |Complete job$)/u.test(step.name));
}

/** The jobs of a finished attempt that GitHub lost, or [] when anything else failed too. */
export function lostJobs(jobs, timedOut) {
  if (jobs.some((job) => job.status !== 'completed')) return [];
  const bad = jobs.filter((job) => !FINE.has(job.conclusion));
  const lost = bad.filter(stoppedAtCheckout);
  if (!lost.length || bad.some((job) => !lost.includes(job) && !(FOLLOWERS.has(job.name) && job.conclusion === 'failure'))) return [];
  return lost.every(timedOut) ? lost : [];
}

/** When the entry's own check last gave up on a red fast-build; null for every other reason to stop. */
function gaveUpAt(progress) {
  const last = (progress?.history ?? []).filter((entry) => entry.step === 'green').at(-1);
  return progress?.steps?.green?.status === 'escalated' && new RegExp(`${REQUIRED_CHECK} ended \\w+ on `, 'u').test(last?.text ?? '')
    ? Date.parse(last.at) : null;
}

/** Looks at every merge entry that stopped on a red fast-build. Returns what was done, one line each. */
export async function recoverLostJobs({ packetsDir, now = Date.now(), gh = runGh }) {
  const actions = [];
  for (const id of listPackets(packetsDir)) {
    const dir = path.join(packetsDir, id);
    if (fs.existsSync(path.join(dir, 'stop'))) continue;
    const packet = readJson(path.join(dir, 'packet.json'));
    const progress = readJson(path.join(dir, 'progress.json'));
    const stoppedAt = packet?.mergeWhenGreen && !progress?.completedAt && !progress?.supersededAt ? gaveUpAt(progress) : null;
    if (!stoppedAt) continue;
    try {
      const { pr, head } = packet.mergeWhenGreen;
      const pull = api(gh, `repos/${REPO}/pulls/${pr}`);
      if (pull.state !== 'open' || pull.head.sha !== head) continue;
      const checks = api(gh, `repos/${REPO}/commits/${head}/check-runs?check_name=${REQUIRED_CHECK}&filter=latest&per_page=100`).check_runs
        .filter((check) => check.name === REQUIRED_CHECK && check.app?.id === ACTIONS_APP_ID && check.head_sha === head);
      // The check of a run that was just started again is gone until the run gets to it: then only the entry's own link is left to look for.
      const runs = checks.length ? [...new Set(checks.map((check) => /\/actions\/runs\/(\d+)\//u.exec(check.details_url ?? '')?.[1]))]
        : api(gh, `repos/${REPO}/actions/runs?head_sha=${head}&event=pull_request&per_page=100`).workflow_runs
          .filter((run) => run.path?.startsWith('.github/workflows/fast-gate.yml')).map((run) => String(run.id));
      if (runs.length !== 1 || !runs[0]) continue;
      const run = api(gh, `repos/${REPO}/actions/runs/${runs[0]}`);
      if (run.run_attempt > 2 || (run.run_attempt === 1 && run.status !== 'completed')) continue;
      // Attempt 2 that started after the entry gave up: the start worked, only the re-arming is missing. Any later red is a real answer.
      if (run.run_attempt === 2 && !(Date.parse(run.run_started_at) > stoppedAt)) continue;
      const { jobs, total_count: total } = api(gh, `repos/${REPO}/actions/runs/${run.id}/attempts/1/jobs?per_page=100`);
      if (total > jobs.length) continue;
      const lost = lostJobs(jobs, (job) => api(gh, `repos/${REPO}/check-runs/${job.id}/annotations`)
        .some((note) => /exceeded the maximum execution time/iu.test(note.message ?? '')));
      if (!lost.length) continue;
      if (run.run_attempt === 1) {
        const out = gh(['api', '-X', 'POST', `repos/${REPO}/actions/runs/${run.id}/rerun-failed-jobs`]);
        if (out.code !== 0) throw new Error(`run ${run.id} could not be started again: ${out.stderr.trim().slice(0, 200)}`);
      }
      const names = lost.map((job) => job.name).join(', ');
      await settleStep(packetsDir, id, 'green', 'retry', `GitHub stopped ${names} in the checkout, no test had run; run ${run.id} was started again once`, now);
      actions.push({ command: `start lost GitHub jobs again for ${id}`, result: `started (${names}, run ${run.id})` });
    } catch (error) {
      actions.push({ command: `start lost GitHub jobs again for ${id}`, result: `failed: ${error.message}` });
    }
  }
  return actions;
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === fs.realpathSync(fileURLToPath(import.meta.url))) {
  const [flag, state] = process.argv.slice(2);
  if (flag !== '--state' || !state) {
    console.error('usage: node lost-jobs.mjs --state <factory state folder>');
    process.exitCode = 2;
  } else console.log(JSON.stringify(await recoverLostJobs({ packetsDir: path.join(state, 'packets') })));
}
