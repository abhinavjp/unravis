// What GitHub says about a promotion that stopped (BL-1302). Read only: five or six GET requests, nothing is created, re-run or merged.
// The factory asks this before it runs a stopped promote step again (tools/factory/watchdog/lib/promote-recovery.mjs). The answer comes from the
// state of the repository, never from the text of a log.
//
//   merged      master already contains the commit: the promotion did its work before it stopped
//   rearm       nothing is merged and nothing forbids another run; Promote-Develop.ps1 reuses its own branch and pull request, with every gate again
//   wait        not decided yet: a check is still running, the release lock is held, or GitHub is still catching up with a push
//   red         this commit cannot be promoted (its build failed, or it conflicts with master): a newer develop commit has to be frozen
//   person      somebody or something outside the factory changed the promotion; it is not touched
//   unreadable  a request failed or gave an answer this script does not know; never read as any of the above

export const VERDICTS = Object.freeze(['merged', 'rearm', 'wait', 'red', 'person', 'unreadable']);
/** The branch ReleaseLib.ps1 keeps lock.json on ($script:ReleaseLockBranch; test-promote-state.mjs compares the two). */
export const RELEASE_LOCK_BRANCH = 'release-lock';
const SHA = /^[0-9a-f]{40}$/u;

class Unreadable extends Error {}

/** One GET. `missing` is what a clean 404 means; without it a 404 is unreadable like any other failure. */
function get(gh, route, missing) {
  const r = gh(['api', '--method', 'GET', route]);
  if (r.code !== 0) {
    if (missing !== undefined && /\(HTTP 404\)/u.test(r.err ?? '')) return missing;
    throw new Unreadable(`GitHub did not answer ${route.split('?')[0]} (exit ${r.code})`);
  }
  try { return JSON.parse(r.out); } catch { throw new Unreadable(`GitHub's answer for ${route.split('?')[0]} is not JSON`); }
}

const list = (value, what) => { if (!Array.isArray(value)) throw new Unreadable(`${what} is not a list`); return value; };

/** true / false, or an Unreadable error: master contains the commit. */
function contains(gh, repo, sha) {
  const status = get(gh, `repos/${repo}/compare/${sha}...master`)?.status;
  if (status === 'ahead' || status === 'identical') return true;
  if (status === 'behind' || status === 'diverged') return false;
  throw new Unreadable('the comparison with master has no known status');
}

/** true, false, or null when GitHub could not say. */
export function masterContains({ sha, repo }, gh) {
  try { return contains(gh, repo, sha); } catch (error) { if (error instanceof Unreadable) return null; throw error; }
}

// A held lock whose holder gave no sign of life for longer than its lease is taken over by the next run (ReleaseLib.ps1), so it stops nothing.
function lockHolds(gh, repo, nowMs) {
  const file = get(gh, `repos/${repo}/contents/lock.json?ref=${RELEASE_LOCK_BRANCH}`, null);
  if (file === null) return false;
  let lock;
  try { lock = JSON.parse(Buffer.from(String(file.content ?? ''), 'base64').toString('utf8').replace(/^\uFEFF/u, '')); } catch { throw new Unreadable('the release lock is not readable'); }
  if (lock?.state !== 'held' || !lock.holdMerges) return false;
  const age = nowMs - Date.parse(lock.heartbeat);
  const lease = Number(lock.lease_minutes) * 60_000;
  return !(Number.isFinite(age) && lease > 0 && age > lease);
}

/** {verdict, reason, pull?, head?, run?} for the promotion of `sha` (tag: the rc this packet would publish). */
export function promoteState({ sha, repo, tag }, { gh, now = Date.now }) {
  const short = sha.slice(0, 7);
  const branch = `promote/${short}`;
  const say = (verdict, reason, extra = {}) => ({ verdict, reason, ...extra });
  try {
    if (contains(gh, repo, sha)) return say('merged', `master already contains ${short}`);
    const refs = (name) => list(get(gh, `repos/${repo}/git/matching-refs/${name}`), name).find((r) => r?.ref === `refs/${name}`);
    if (refs(`tags/${tag}`)) return say('person', `the tag ${tag} exists although ${short} is not in master`);
    if (lockHolds(gh, repo, now())) return say('wait', 'a release holds the release lock');
    const head = refs(`heads/${branch}`)?.object?.sha;
    if (head !== undefined && !SHA.test(head)) throw new Unreadable(`${branch} has no commit id`);
    const pulls = list(get(gh, `repos/${repo}/pulls?state=all&base=master&head=${repo.split('/')[0]}:${branch}&sort=created&direction=desc&per_page=20`), 'the pull request list');
    const newest = pulls.filter((p) => Number.isInteger(p?.number)).sort((a, b) => b.number - a.number)[0];
    if (!newest) return head === undefined ? say('rearm', `there is no ${branch} branch, so nothing was started`) : say('rearm', `${branch} has no pull request yet`, { head });
    // The pull request outlives its branch: a branch deleted after the merge does not make this a promotion that never started.
    const at = { pull: newest.number, ...(head === undefined ? {} : { head }) };
    // Merged, but master does not show the commit: GitHub is behind, or the merge was undone. Never a reason to run or to refreeze by itself.
    if (newest.merged_at) return say('wait', `pull request ${newest.number} is merged but master does not show ${short} yet`, { ...at, mergedPull: true });
    if (newest.state !== 'open') return say('person', `pull request ${newest.number} was closed without merging`, at);
    if (newest.head?.sha !== head) return say('wait', `pull request ${newest.number} does not show the newest commit of ${branch} yet`, at);
    const pull = get(gh, `repos/${repo}/pulls/${newest.number}`);
    if (pull.mergeable === false) return say('red', `pull request ${newest.number} conflicts with master`, at);
    const runs = get(gh, `repos/${repo}/actions/workflows/ci.yml/runs?event=pull_request&head_sha=${head}&per_page=20`);
    const run = list(runs?.workflow_runs, 'the run list').filter((r) => r?.head_sha === head).sort((a, b) => b.id - a.id)[0];
    if (!run) return say('rearm', `no build has started for pull request ${newest.number}`, at);
    at.run = run.id;
    if (run.status !== 'completed') return say('wait', `the build of pull request ${newest.number} is still running`, at);
    const jobs = list(get(gh, `repos/${repo}/actions/runs/${run.id}/jobs?filter=latest&per_page=100`)?.jobs, 'the job list').filter((j) => j?.name === 'build');
    if (jobs.length !== 1) throw new Unreadable(`run ${run.id} has ${jobs.length} build jobs`);
    if (jobs[0].conclusion === 'success') return say('rearm', `the build of pull request ${newest.number} is green now`, at);
    return say('red', `the build of pull request ${newest.number} ended with ${String(jobs[0].conclusion).replace(/[^a-z_]/gu, '').slice(0, 30)}`, at);
  } catch (error) {
    if (error instanceof Unreadable) return say('unreadable', error.message);
    throw error;
  }
}

/**
 * Closes the open promotion pull request of a commit whose release is replaced (BL-1570): left open, it makes every later release slot
 * wait for it. Only promote/<sha7> into master, and never when master already contains the commit. The branch is kept.
 * {closed: [numbers]} or {error}.
 */
export function closePromotion({ sha, repo }, { gh }) {
  const branch = `promote/${sha.slice(0, 7)}`;
  const closed = [];
  try {
    if (contains(gh, repo, sha)) return { error: 'master already contains the commit; nothing is closed' };
    const pulls = list(get(gh, `repos/${repo}/pulls?state=open&base=master&head=${repo.split('/')[0]}:${branch}&per_page=20`), 'the pull request list');
    for (const pull of pulls) {
      if (!Number.isInteger(pull?.number) || pull.head?.ref !== branch) continue;
      const r = gh(['api', '--method', 'PATCH', `repos/${repo}/pulls/${pull.number}`, '-f', 'state=closed']);
      if (r.code !== 0) return { closed, error: `pull request ${pull.number} could not be closed (exit ${r.code})` };
      closed.push(pull.number);
    }
    return { closed };
  } catch (error) {
    if (error instanceof Unreadable) return { closed, error: error.message };
    throw error;
  }
}
