// Merge a reviewed pull request once its required check is green, with no AI session open (docs/factory/DURABLE-DEVELOPMENT.md).
//
//   node tools/factory/watchdog/merge-when-green.mjs register --pr <n> --head <40-hex sha> --reviewed-by "<who>" --review "<verdict and where it is>"
//   node merge-when-green.mjs check|merge --pr <n> --head <sha>      what the packet's two steps run
//
// The decision to merge is made by whoever registers, for one exact commit; this only carries it out. A new commit needs a new review
// and a new registration. register copies this file into the packet's own folder, so a later change to develop cannot alter a merge that
// is already queued (the packet runner hashes the copy); it therefore imports nothing from the repository.
//
// Exit codes: 0 ready / merged, 8 not yet (checks running, GitHub unreachable), 1 stop and tell a person.
// It never uses --admin or --auto, and never merges to anything but develop: admins are not held by branch protection here, so the
// required check is confirmed by this script on the exact commit. The release lock holds merges to master only, and a release candidate is
// pinned to its own commit, so a merge to develop does not wait for a release.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const REPO = 'abhinavjp/unravis';
export const BASE = 'develop';
export const REQUIRED_CHECK = 'fast-build';
const ACTIONS_APP_ID = 15368; // GitHub Actions: a check of the same name from anywhere else does not count
export const READY = 0;
export const STOP = 1;
export const PENDING = 8;
const SHA = /^[0-9a-f]{40}$/u;

export class Transient extends Error {}

// The packet runner stops a check after 30 s, so its three reads get 8 s each; the merge itself gets longer.
export function runGh(args, timeout = args[0] === 'api' ? 8_000 : 60_000) {
  const result = spawnSync('gh', args, { encoding: 'utf8', windowsHide: true, timeout, maxBuffer: 8 * 1024 * 1024 });
  return { code: result.status ?? 1, stdout: result.stdout ?? '', stderr: `${result.stderr ?? ''}${result.error ? ` ${result.error.code ?? result.error.message}` : ''}` };
}

const TRANSIENT = /HTTP (?:5\d\d|429)|rate limit|timed? ?out|ETIMEDOUT|ECONNRESET|ECONNREFUSED|EOF|no such host|dial tcp|connection (?:reset|refused)|error connecting|wsarecv|forcibly closed|read tcp|deadline exceeded|GOAWAY|TLS handshake|Something went wrong/iu;

function read(gh, endpoint) {
  const out = gh(['api', '-H', 'Cache-Control: no-cache', endpoint]);
  if (out.code !== 0) {
    if (TRANSIENT.test(out.stderr)) throw new Transient(`GitHub did not answer (${out.stderr.trim().slice(0, 200)})`);
    throw new Error(`gh api ${endpoint}: ${out.stderr.trim().slice(0, 300)}`);
  }
  try { return JSON.parse(out.stdout); } catch { throw new Transient(`${endpoint}: the answer was not complete JSON`); }
}

/** Reads everything again from GitHub and says ready, pending, stop or merged. */
export function assess({ pr, head, gh = runGh }) {
  const pull = read(gh, `repos/${REPO}/pulls/${pr}`);
  if (pull.merged) {
    return pull.head.sha === head ? { state: 'merged', reason: `#${pr} is merged at ${head.slice(0, 9)} (${pull.merge_commit_sha})` }
      : { state: 'stop', reason: `#${pr} was merged at ${pull.head.sha}, not at the reviewed ${head}` };
  }
  if (pull.state !== 'open') return { state: 'stop', reason: `#${pr} is closed without a merge` };
  if (pull.head.sha !== head) return { state: 'stop', reason: `#${pr} moved to ${pull.head.sha} after the review of ${head}; review it and register again` };
  if (pull.base.ref !== BASE) return { state: 'stop', reason: `#${pr} targets ${pull.base.ref}, not ${BASE}` };
  if (pull.head.repo?.full_name !== REPO) return { state: 'stop', reason: `#${pr} comes from another repository` };
  // The unattended worker's branches: a person merges those, after reading the exact commit.
  if (/-factory$/iu.test(pull.head.ref ?? '')) return { state: 'stop', reason: `#${pr} was made by the unattended worker; a person merges it` };
  if (pull.draft) return { state: 'stop', reason: `#${pr} is a draft` };
  // Before the check is read: GitHub starts no pull_request run on a conflicting PR, so waiting for one would never end.
  if (pull.mergeable === false) return { state: 'stop', reason: `#${pr} conflicts with ${BASE}` };

  const reviews = read(gh, `repos/${REPO}/pulls/${pr}/reviews?per_page=100`);
  if (reviews.length >= 100) return { state: 'stop', reason: `#${pr} has 100 or more reviews; this reads only the first 100` };
  const latest = new Map();
  for (const r of reviews) if (['APPROVED', 'CHANGES_REQUESTED', 'DISMISSED'].includes(r.state)) latest.set(r.user?.login, r.state);
  const objector = [...latest].find(([, state]) => state === 'CHANGES_REQUESTED');
  if (objector) return { state: 'stop', reason: `${objector[0]} requested changes on #${pr}` };

  const runs = read(gh, `repos/${REPO}/commits/${head}/check-runs?check_name=${REQUIRED_CHECK}&filter=latest&per_page=100`).check_runs
    .filter((run) => run.name === REQUIRED_CHECK && run.app?.id === ACTIONS_APP_ID && run.head_sha === head);
  if (!runs.length) return { state: 'pending', reason: `${REQUIRED_CHECK} has not started on ${head.slice(0, 9)}` };
  if (runs.some((run) => run.status !== 'completed')) return { state: 'pending', reason: `${REQUIRED_CHECK} is running` };
  const bad = runs.find((run) => run.conclusion !== 'success');
  if (bad) return { state: 'stop', reason: `${REQUIRED_CHECK} ended ${bad.conclusion} on ${head.slice(0, 9)}` };

  if (pull.mergeable !== true) return { state: 'pending', reason: 'GitHub is still working out whether it merges cleanly' };

  return { state: 'ready', reason: `#${pr} is reviewed and ${REQUIRED_CHECK} is green at ${head.slice(0, 9)}` };
}

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

export function check({ pr, head, gh = runGh, print = console.log }) {
  try {
    const now = assess({ pr, head, gh });
    print(now.reason);
    return now.state === 'pending' ? PENDING : now.state === 'stop' ? STOP : READY;
  } catch (error) {
    print(error.message);
    return error instanceof Transient ? PENDING : STOP;
  }
}

/**
 * Every try starts by reading the pull request again, so a merge that landed while GitHub's answer was lost is seen as merged and is
 * never sent twice; --match-head-commit makes GitHub refuse if a commit arrives in between.
 */
export async function merge({ pr, head, gh = runGh, print = console.log, sleep = wait, delays = [5, 15, 30, 60, 120, 240, 300, 300] }) {
  let last = '';
  for (let attempt = 0; attempt <= delays.length; attempt++) {
    if (attempt) await sleep(delays[attempt - 1] * 1000);
    try {
      const now = assess({ pr, head, gh });
      print(now.reason);
      if (now.state === 'merged') return READY;
      if (now.state === 'stop') return STOP;
      last = now.reason;
      if (now.state === 'pending') continue;
      const out = gh(['pr', 'merge', String(pr), '--repo', REPO, '--merge', '--match-head-commit', head]);
      last = `gh pr merge exited ${out.code}: ${out.stderr.trim().slice(0, 300)}`;
      print(last);
    } catch (error) {
      last = error.message;
      print(last);
      if (!(error instanceof Transient)) return STOP;
    }
  }
  // The last command may have landed: look once more before calling it a failure.
  try { if (assess({ pr, head, gh }).state === 'merged') { print(`#${pr} is merged`); return READY; } } catch { /* reported below */ }
  print(`gave up: ${last}`);
  return STOP;
}

export function buildPacket({ pr, head, reviewedBy, review, cwd }) {
  const args = ['--pr', String(pr), '--head', head];
  return {
    schema: 1, id: `merge-pr-${pr}-${head.slice(0, 9)}`, title: `Merge #${pr} when ${REQUIRED_CHECK} is green`, cwd, inputs: ['merge-when-green.mjs'],
    mergeWhenGreen: { pr, head, reviewedBy, review },
    steps: [
      { name: 'green', needs: 'machine', maxAttempts: 2, poll: { command: ['node', 'merge-when-green.mjs', 'check', ...args], pendingExitCodes: [PENDING], everyMinutes: 2, maxWaitMinutes: 720 } },
      { name: 'merge', needs: 'machine', mutates: true, maxAttempts: 1, timeoutMinutes: 45, command: ['node', 'merge-when-green.mjs', 'merge', ...args], check: { exitCode: 0 } },
    ],
  };
}

/** Why a packet that exists will not go on by itself, or null. */
function notRunning(dir) {
  const json = (name) => JSON.parse(fs.readFileSync(path.join(dir, name), 'utf8'));
  try { json('packet.json'); } catch { return 'its packet.json was never written completely'; }
  if (fs.existsSync(path.join(dir, 'stop'))) return 'it was stopped';
  if (!fs.existsSync(path.join(dir, 'progress.json'))) return null; // the runner has not looked at it yet
  try {
    const progress = json('progress.json');
    if (progress.supersededAt) return progress.superseded?.reason ?? 'it was replaced';
    const stuck = Object.entries(progress.steps ?? {}).find(([, step]) => step.status === 'escalated');
    return stuck ? `step ${stuck[0]} waits for a person: ${stuck[1].reason}` : null;
  } catch { return 'its progress.json cannot be read'; }
}

export async function register({ pr, head, reviewedBy, review, state, gh = runGh, print = console.log }) {
  if (!reviewedBy?.trim() || !review?.trim()) { print('refused: --reviewed-by and --review are required (who reviewed this exact commit, and the verdict)'); return STOP; }
  const now = assess({ pr, head, gh });
  if (now.state === 'stop' || now.state === 'merged') { print(`refused: ${now.reason}`); return STOP; }
  const { addPacket } = await import(new URL('./lib/packets.mjs', import.meta.url).href);
  const cwd = path.join(state, 'merge-when-green', `pr-${pr}-${head.slice(0, 9)}`);
  const packet = buildPacket({ pr, head, reviewedBy, review, cwd });
  const dir = path.join(state, 'packets', packet.id);
  if (fs.existsSync(dir)) {
    const problem = notRunning(dir);
    print(problem ? `refused: ${packet.id} is registered but will not merge (${problem}). Look at: node tools/factory/watchdog/packet.mjs status` : `already registered: ${packet.id}`);
    return problem ? STOP : READY;
  }
  fs.mkdirSync(cwd, { recursive: true });
  fs.copyFileSync(fileURLToPath(import.meta.url), path.join(cwd, 'merge-when-green.mjs'));
  addPacket(path.join(state, 'packets'), packet);
  print(`registered ${packet.id}: ${now.reason}`);
  return READY;
}

export async function main(argv, { gh = runGh, print = console.log, env = process.env } = {}) {
  const [verb, ...rest] = argv;
  const values = {};
  for (let i = 0; i < rest.length; i += 2) values[rest[i].replace(/^--/u, '')] = rest[i + 1];
  const pr = Number(values.pr);
  const head = values.head;
  if (!['check', 'merge', 'register'].includes(verb) || !Number.isSafeInteger(pr) || pr < 1 || !SHA.test(head ?? '')) {
    print('usage: merge-when-green.mjs register|check|merge --pr <number> --head <full sha> [--reviewed-by <who> --review <verdict>]');
    return STOP;
  }
  if (verb === 'check') return check({ pr, head, gh, print });
  if (verb === 'merge') return merge({ pr, head, gh, print });
  const { stateDir } = await import(new URL('./job.mjs', import.meta.url).href);
  return register({ pr, head, reviewedBy: values['reviewed-by'], review: values.review, state: stateDir(values, env), gh, print });
}

// realpath: node resolves links in import.meta.url but not in argv; without it a run through a junction does nothing and exits 0 ("ready").
if (process.argv[1] && import.meta.url === pathToFileURL(fs.realpathSync(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => { console.error(error.message); process.exitCode = STOP; });
}
