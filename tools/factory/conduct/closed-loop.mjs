// The Factory follows up its own stuck work on every watchdog pass, without a Claude session: it closes stopped jobs whose question was
// answered elsewhere, looks at every open pull request that stands still (red checks, a conflict, green and nobody merging) and does one
// bounded thing about it, and watches free disk space. Bounds, per pull request and commit: one re-run, when the machine failed and
// not the change or the Home Stretch run of the same commit passed (a flaky test), and up to three when only a broken develop failed it and develop is green again; two comments whatever the reason, the second SECOND_NOTICE after the first, counted on GitHub itself; then the hourly report lists it until it moves. It never merges,
// approves, pushes, closes a pull request, or starts a stopped job again, except that a merge job that gave up on red checks looks again once the same commit is green (BL-1571). The newest full CI run on develop, which a release waits for, is
// re-run once when a time limit or a lost machine ended it (BL-1387; asked at most three times when GitHub refuses); a re-run is never a pass, the release still needs it green. State: followup.json in the factory folder.
import fs from 'node:fs';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { findRoot } from '../lib/cli-util.mjs';
import { isPaused } from '../lib/control.mjs';
import { claimsDir } from '../lib/claims.mjs';
import { claimedThreads, overtaken } from '../watchdog/lib/alerts.mjs';
import { readJson, writeAtomic } from '../watchdog/lib/jobs.mjs';
import { closePacket, listPackets, settleStep } from '../watchdog/lib/packets.mjs';
import { causesOf } from '../learn/ci-lessons.mjs';
import { redStreak } from '../../ci/develop-health.mjs';
import { FILE as BACKLOG, mergeBacklog, nextSteps } from '../../ci/merge-backlog.mjs';

const REPO = 'abhinavjp/unravis';
const MINUTE = 60_000; const HOUR = 60 * MINUTE;
export const GRACE = { red: 30 * MINUTE, conflict: 3 * HOUR, idle: 3 * HOUR };
export const SECOND_NOTICE = 3 * HOUR;
const KEEP = 30 * 24 * HOUR; // How long what was done about a commit is remembered after its pull request left the list.
const PER_PASS = { look: 6, act: 3 }; // A pass is short; what does not fit waits for the next one.
export const LOW_GB = 20; // Said in the report.
export const FLOOR_GB = 8; // Below this no heavy run starts: a new screen check here, a pre-push run in tools/ci/heavy-slot.mjs.
const RED = new Set(['FAILURE', 'TIMED_OUT', 'STARTUP_FAILURE', 'CANCELLED']);
const MACHINE = new Set(['cancelled', 'timed_out', 'startup_failure']);
const RERUNS = 3; // How often a re-run of develop is asked for while GitHub does not start it.
const HEALTH = 'Develop is healthy, or this repairs it'; // The step of the fast gate that fails while develop is broken (tools/ci/develop-health.mjs).
const ADVISORY = new Set(['lint', 'go-cover']); // fast-build does not wait for these, so they never hold a pull request.
const SUMS = new Set(['fast-build', 'linux-gates', 'build']); // These jobs add the others up, so they are red whenever another job is.
// GitHub's own words on a job it ended. A job somebody cancelled has none of these.
const ENDED = /exceeded the maximum execution time|lost communication with the server|runner has received a shutdown signal/iu;

const exec = (command, args) => new Promise((resolve) => {
  execFile(command, args, { encoding: 'utf8', timeout: 30_000, windowsHide: true, maxBuffer: 64 * 1024 * 1024 },
    (error, stdout, stderr) => resolve({ code: error ? (Number.isInteger(error.code) ? error.code : 1) : 0, out: String(stdout ?? ''), err: String(stderr ?? '') }));
});
const json = (r) => { try { return r.code === 0 ? JSON.parse(r.out) : null; } catch { return null; } };
const line = (text, max) => String(text ?? '').replace(/[\u0000-\u001f\u007f]+/gu, ' ').replace(/[`@<>]/gu, '').replace(/\s+/gu, ' ').trim().slice(0, max);

export const stateFile = (dir) => path.join(dir, 'followup.json');
export const readState = (dir) => {
  const s = readJson(stateFile(dir));
  return s?.schema === 1 && s.pulls && s.done && Array.isArray(s.solved) && Array.isArray(s.closed) ? s : { schema: 1, pulls: {}, done: {}, solved: [], closed: [] };
};

/** Closes stopped jobs that need nobody any more. `pulls` null = GitHub could not be read: then no merge job is touched. */
export async function settlePackets({ dir, pulls, latest, run = exec, now }) {
  const packetsDir = path.join(dir, 'packets');
  const closed = []; let looked = 0;
  for (const id of listPackets(packetsDir)) {
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    if (!progress || progress.completedAt || progress.supersededAt) continue;
    if (!fs.existsSync(path.join(packetsDir, id, 'stop')) && !Object.values(progress.steps ?? {}).some((s) => s?.status === 'escalated')) continue;
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    let reason = null;
    if (packet?.rcCadence && overtaken(`packet:${id}`, latest)) reason = `${latest} is published, so this older release needs nobody`;
    const { pr, head } = packet?.mergeWhenGreen ?? {};
    if (pr && pulls) {
      const open = pulls.find((p) => p.number === pr);
      const merge = progress.steps.merge;
      if (open && open.headRefOid !== head && !merge?.runs && !merge?.jobId) reason = `pull request ${pr} has a newer commit than the reviewed ${head.slice(0, 9)}; that one needs its own review and registration`;
      if (!open && looked < PER_PASS.look) {
        looked++;
        const state = json(await run('gh', ['pr', 'view', String(pr), '-R', REPO, '--json', 'state']))?.state;
        if (state === 'MERGED' || state === 'CLOSED') reason = `pull request ${pr} is ${state.toLowerCase()}`;
      }
    }
    if (reason && await closePacket(packetsDir, id, reason, { now, lockWaitMs: 0 }) === 'closed') closed.push({ id, reason, at: new Date(now).toISOString() });
  }
  return closed;
}

/** Why an open pull request stands still, or null. `since` is when that began, as far as GitHub or the last look can tell. */
export function stuck(p, { now, registered, seen }) {
  if (p.isDraft) return null;
  const checks = (p.statusCheckRollup ?? []).filter((c) => c.name === 'fast-build');
  const before = seen?.kind === 'conflict' && seen.head === p.headRefOid;
  // GitHub says UNKNOWN while it works it out again, for instance after every merge into develop: that is no news.
  if (p.mergeable === 'CONFLICTING' || (p.mergeable === 'UNKNOWN' && before)) return { kind: 'conflict', since: before ? Date.parse(seen.since) : now };
  if (!checks.length || checks.some((c) => c.status !== 'COMPLETED')) return null; // It has not answered yet.
  const last = checks.toSorted((a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt))[0];
  const since = Date.parse(last.completedAt);
  if (RED.has(last.conclusion)) return { kind: 'red', since, run: /\/actions\/runs\/(\d+)/u.exec(last.detailsUrl ?? '')?.[1] ?? null };
  if (last.conclusion === 'SUCCESS' && p.mergeable === 'MERGEABLE' && !registered) return { kind: 'idle', since };
  return null;
}

/** Whether the newest finished Home Stretch run of the fast gate for this commit passed. Unread or none is no. */
export function localGreen(sha, index = path.join(process.env.LOCALAPPDATA ?? '', 'Unravis', 'ci', 'store', 'runs', 'index.jsonl')) {
  let text; try { text = fs.readFileSync(index, 'utf8'); } catch { return false; }
  const rows = text.split('\n').filter((l) => l.includes(sha)).flatMap((l) => { try { return [JSON.parse(l)]; } catch { return []; } });
  const last = rows.filter((r) => r.head_sha === sha && r.repo === REPO && r.event === 'pull_request' && r.workflow === 'fast-gate.yml' && (r.conclusion === 'success' || r.conclusion === 'failure')).at(-1);
  return last?.conclusion === 'success';
}

// The pull request body is text anybody can write: only the address of a project thread is taken from it.
const threadOf = (p) => /https:\/\/claude\.ai\/code\/project\/chan_[A-Za-z0-9]{1,64}\?thread=cmsg_[A-Za-z0-9]{1,64}/u.exec(p.body ?? '')?.[0] ?? null;

/** What failed in a run: the causes, whether it was the machine and not the change, and which attempt this was. null = could not be read. */
export async function diagnose(id, run = exec) {
  const r = json(await run('gh', ['run', 'view', id, '-R', REPO, '--json', 'jobs,workflowName,attempt,status']));
  if (!r?.jobs || r.status !== 'completed') return null; // Not readable, or already running again.
  const all = r.jobs.filter((j) => j.conclusion === 'failure' || MACHINE.has(j.conclusion));
  const own = all.filter((j) => !SUMS.has(j.name));
  const bad = own.length ? own : all.filter((j) => j.name !== 'fast-build'); // A sum that is red alone failed by itself.
  const broke = (j) => (j.steps ?? []).some((x) => x.conclusion === 'failure'); // A job goes on after a failed step, so its time limit can hide one.
  const failed = bad.filter((j) => j.conclusion === 'failure' || broke(j));
  const jobs = bad.map((j) => ({ id: j.databaseId, name: line(j.name, 80), broke: broke(j), cancelled: j.conclusion === 'cancelled' }));
  if (!failed.length) return { machine: bad.length > 0, attempt: r.attempt, jobs, causes: bad.map((j) => `${line(j.name, 80)}: ${j.conclusion.replace('_', ' ')}`).slice(0, 3) };
  const causes = [];
  for (const j of failed.slice(0, 3)) {
    const log = await run('gh', ['api', `repos/${REPO}/actions/jobs/${j.databaseId}/logs`]);
    const steps = (j.steps ?? []).filter((s) => s.conclusion === 'failure').map((s) => s.name);
    causes.push(...(log.code === 0 ? causesOf({ workflow: r.workflowName, job: j.name, steps }, log.out) : [`${j.name}: ${steps[0] ?? 'failed'}`]).map((c) => line(c, 160)));
  }
  const names = (j) => (j.steps ?? []).filter((x) => x.conclusion === 'failure').map((x) => x.name);
  // Only a broken develop stopped it: nothing in the change itself failed. A job GitHub ended beside it gets its answer from the re-run.
  const counted = failed.filter((j) => !ADVISORY.has(j.name));
  const develop = counted.length > 0 && counted.every((j) => names(j).length > 0 && names(j).every((name) => name === HEALTH));
  return { machine: false, develop, attempt: r.attempt, jobs, causes: [...new Set(causes)].slice(0, 5) };
}

/** Tries the merge of develop in git's object store only (no file, branch or index changes) and says per conflicted file what to do. null = could not be worked out. */
export async function conflictSteps(p, root, run = exec) {
  try { return await workOut(p, root, run); } catch { return null; } // One odd pull request must not stop the pass for all the others.
}
async function workOut(p, root, run) {
  const git = (...args) => run('git', ['-C', root, ...args]);
  if ((await git('fetch', '--quiet', '--no-tags', '--no-write-fetch-head', 'origin', '+refs/heads/develop:refs/remotes/origin/develop', `refs/pull/${p.number}/head`)).code !== 0) return null;
  const r = await git('merge-tree', '--write-tree', '--no-messages', '-z', p.headRefOid, 'refs/remotes/origin/develop');
  if (r.code !== 1) return null; // 0 = no conflict (GitHub is behind), anything else = git could not do it.
  const files = new Map();
  for (const entry of r.out.split('\0').slice(1)) {
    const m = /^\d+ ([0-9a-f]{40,64}) ([123])\t(.+)$/su.exec(entry);
    if (m) files.set(m[3], { ...files.get(m[3]), [m[2]]: m[1] });
  }
  if (!files.size) return null;
  let settled = null; const at = files.get(BACKLOG);
  if (at) {
    if (!at[1] || !at[2] || !at[3]) settled = { why: ['the file is missing on one side'] };
    else {
      const [base, branch, develop] = await Promise.all([at[1], at[2], at[3]].map((sha) => git('cat-file', 'blob', sha)));
      if ([base, branch, develop].some((x) => x.code !== 0)) return null;
      settled = mergeBacklog({ base: base.out, branch: branch.out, develop: develop.out });
    }
  }
  const steps = nextSteps([...files.keys()], settled).map((s) => line(s, 400));
  return { cause: `it changed the same lines as develop in ${files.size} file${files.size === 1 ? '' : 's'}: ${line([...files.keys()].slice(0, 3).join(', '), 200)}${files.size > 3 ? ', ...' : ''}`,
    steps: steps.length > 12 ? [...steps.slice(0, 12), `and ${steps.length - 12} more files`] : steps };
}

const WHAT = { red: 'its required checks failed', conflict: 'it conflicts with develop', idle: 'its checks are green, and nothing is going to merge it' };
const TODO = {
  red: 'Fix the cause below, run `tools/ci/prepush.sh`, push, and register the new commit once it is reviewed.',
  conflict: 'Merge develop into the branch, solve the conflict, and push.',
  idle: 'Have this commit reviewed and register it with `merge-when-green.mjs` (if its merge job stopped, `packet.mjs status` says why), or make it a draft with the reason it waits.',
};
export function comment(p, e, owner, now) {
  const second = e.notices > 0;
  const thread = owner === null ? threadOf(p) : null;
  const at = (ms) => `${new Date(ms).toISOString().slice(0, 16).replace('T', ' ')} UTC`;
  return [`<!-- factory-follow-up ${e.head} -->`,
    `**Factory follow-up${second ? ', second and last' : ''}:** this pull request stands still: ${WHAT[e.kind]} (since ${at(Date.parse(e.since))}).`,
    ...(e.causes?.length ? ['', 'Cause:', ...e.causes.map((c) => `- \`${c}\``)] : []),
    ...(e.rerun ? ['', `A re-run was asked for once, because ${e.flaky ? 'the same commit passed on Home Stretch' : 'the machine failed and not the change'}. It is still red.`] : []),
    '', ...(e.steps?.length ? ['Next: run `git fetch origin`, then `git merge origin/develop` on the branch, then:', ...e.steps.map((s) => `- \`${s}\``), '', 'Then commit the merge, run `tools/ci/prepush.sh` and push.'] : [`Next: ${TODO[e.kind]}`]),
    `Owner: ${owner === undefined ? 'the claims could not be read' : owner ? `${line(owner.thread, 80)} (branch ${line(p.headRefName, 80)})` : `nobody has claimed it; branch ${line(p.headRefName, 80)}${thread ? `, opened from ${thread}` : ''}`}.`,
    second ? 'It has not moved since the first comment. The hourly report lists it as standing still until it does.' : `Without a new commit by ${at(now + SECOND_NOTICE)}, this is raised once more and then listed in every hourly report.`,
  ].join('\n');
}

/** When this commit was commented on before, read from GitHub: the file here can be lost, or a pass stopped right after sending. null = unread. */
async function told(key, head, run) {
  const all = json(await run('gh', ['pr', 'view', key, '-R', REPO, '--json', 'comments']))?.comments;
  return Array.isArray(all) ? all.filter((c) => c.viewerDidAuthor === true && String(c.body ?? '').startsWith(`<!-- factory-follow-up ${head} -->`)).map((c) => c.createdAt).toSorted() : null;
}

/** Runs of a public repository cost nothing. null = could not be read. */
async function runsAreFree(run) {
  const visibility = json(await run('gh', ['repo', 'view', REPO, '--json', 'visibility']))?.visibility;
  return visibility ? visibility === 'PUBLIC' : null;
}

/** One bounded step for every pull request that stands still. */
export async function followPulls({ state, pulls, claims, registered, act, run = exec, now, root = process.cwd(), save = () => {}, rearm = async () => false, passed = localGreen }) {
  const done = []; let acts = 0; let green; let free;
  const costsNothing = async () => (free ??= await runsAreFree(run)); // null = unread: the next pass asks again.
  // The rule of the fast gate itself: the newest full run that ended passed. Unread is not green.
  const developGreen = async () => {
    const runs = json(await run('gh', ['run', 'list', '-R', REPO, '--workflow', 'ci.yml', '--branch', 'develop', '--event', 'push', '--limit', '20', '--json', 'status,conclusion']));
    return Array.isArray(runs) && runs.some((x) => x.conclusion === 'success') && !redStreak(runs).length;
  };
  const iso = new Date(now).toISOString();
  for (const p of pulls) {
    const key = String(p.number); const seen = state.pulls[key];
    const why = stuck(p, { now, registered: registered(p), seen });
    if (!why) continue;
    const same = seen?.head === p.headRefOid && seen.kind === why.kind;
    const e = state.pulls[key] = same ? { ...seen, seenAt: iso } : { head: p.headRefOid, kind: why.kind, since: new Date(why.since).toISOString(), seenAt: iso };
    // What was done counts for the commit, not for the reason, and outlives a draft or a look that did not list it.
    const did = state.done[`${key} ${p.headRefOid}`] ??= { notices: [], tries: 0, rerun: null };
    did.seenAt = iso; Object.assign(e, { notices: did.notices.length, rerun: did.rerun, healed: did.healed ?? 0, flaky: did.flaky ?? null });
    e.title = line(p.title, 100); e.bot = Boolean(p.author?.is_bot);
    const owner = claims ? claims.find((c) => c.branch === p.headRefName || String(c.pr ?? '') === key) ?? null : undefined;
    e.owner = owner ? line(owner.thread, 80) : owner;
    // A merge job gives up on red checks. When a re-run turns the same reviewed commit green, it looks again; it still checks everything itself.
    if (act && why.kind === 'idle' && (did.rearmed ?? 0) < RERUNS && await rearm(p)) {
      did.rearmed = (did.rearmed ?? 0) + 1; delete state.pulls[key]; save();
      done.push(`the merge job of ${key} looks again: its checks are green now`); continue;
    }
    if (!act || now - why.since < GRACE[why.kind] || acts >= PER_PASS.act) continue;
    if (why.kind === 'red' && why.run && e.run !== `${why.run} ${why.since}`) { // A re-run keeps its number, so the time it ended tells the attempts apart.
      const d = await diagnose(why.run, run);
      if (!d) continue; // GitHub did not answer; the next pass asks again.
      acts++; e.run = `${why.run} ${why.since}`; e.causes = d.causes; e.develop = Boolean(d.develop);
      const again = d.machine && d.attempt === 1 && !did.rerun ? await costsNothing() : false;
      if (again === null) { e.run = null; continue; }
      if (again) {
        did.rerun = iso; save(); // First written, then done: a pass stopped in between must not do it twice.
        if ((await run('gh', ['run', 'rerun', why.run, '-R', REPO, '--failed'])).code === 0) { e.rerun = iso; done.push(`re-ran the checks of ${key}: ${d.causes[0]}`); }
        e.run = null; save(); continue; // Refused, or no answer although it started: the next pass reads the run again, and a refusal then goes to the owner.
      }
    }
    // Looked at on every pass: the Home Stretch run of the commit often ends after GitHub's is already red and diagnosed.
    const flaky = why.kind === 'red' && why.run && !did.rerun && !e.develop && passed(p.headRefOid) ? await costsNothing() : false;
    if (flaky === null) continue; // Unread: the next pass asks again. A repository that is not public falls through to its owner.
    if (flaky) {
      acts++; did.rerun = iso; did.flaky = e.causes?.[0] ?? 'cause not read'; save();
      if ((await run('gh', ['run', 'rerun', why.run, '-R', REPO, '--failed'])).code === 0) { e.rerun = iso; e.flaky = did.flaky; done.push(`re-ran the checks of ${key}, which passed on Home Stretch: ${did.flaky}`); }
      e.run = null; save(); continue;
    }
    if (why.kind === 'red' && e.develop && e.healed < RERUNS) { // Its owner has nothing to fix: it waits for develop.
      if (acts >= PER_PASS.act || !(green ??= await developGreen()) || !await costsNothing()) continue;
      acts++; did.healed = e.healed += 1; e.run = null; save(); // Counted first, so a pass stopped in between cannot ask without end.
      if ((await run('gh', ['run', 'rerun', why.run, '-R', REPO, '--failed'])).code === 0) done.push(`re-ran the checks of ${key}: develop is green again`);
      continue;
    }
    if (e.bot || did.notices.length >= 2 || did.tries >= 4) continue; // Nobody reads a comment on an update robot's pull request: the report has it.
    const due = () => did.notices.length < 2 && (!did.notices.length || now - Date.parse(did.notices.at(-1)) >= SECOND_NOTICE);
    if (!due()) continue;
    acts++;
    const there = await told(key, p.headRefOid, run);
    if (!there) continue; // Without knowing what was said already, nothing is said.
    if (there.length > did.notices.length) { did.notices = there; e.notices = there.length; if (!due()) { save(); continue; } }
    if (why.kind === 'conflict') { // Worked out again for the second comment: develop has moved since.
      const c = await conflictSteps(p, root, run);
      e.causes = c ? [c.cause] : []; e.steps = c?.steps ?? [];
    }
    did.tries++; save();
    if ((await run('gh', ['pr', 'comment', key, '-R', REPO, '--body', comment(p, e, owner, now)])).code === 0) { did.notices.push(iso); e.notices = did.notices.length; done.push(`told the owner of ${key}: ${e.causes?.[0] ?? why.kind}`); }
    save();
  }
  // Gone from the list, a newer commit, or answered: it moved. A check that is running again has not answered yet.
  for (const [key, e] of Object.entries(state.pulls)) {
    if (e.seenAt === iso) continue;
    const p = pulls.find((x) => String(x.number) === key);
    const busy = p && p.headRefOid === e.head && !p.isDraft && (p.mergeable === 'UNKNOWN' || !(p.statusCheckRollup ?? []).some((c) => c.name === 'fast-build') || p.statusCheckRollup.some((c) => c.name === 'fast-build' && c.status !== 'COMPLETED'));
    if (busy) continue;
    delete state.pulls[key];
    if (e.notices || e.rerun || e.healed) state.solved.push({ pr: Number(key), kind: e.kind, since: e.since, at: iso, notices: e.notices, rerun: Boolean(e.rerun || e.healed), ...(e.flaky ? { flaky: e.flaky } : {}) });
  }
  const open = new Set(pulls.map((p) => `${p.number} ${p.headRefOid}`));
  for (const [key, d] of Object.entries(state.done)) if (!open.has(key) && now - Date.parse(d.seenAt) > KEEP) delete state.done[key];
  return done;
}

/**
 * The newest full CI run on develop: a release waits for it to be green, and nobody else follows it up. One re-run per run, only when GitHub's own
 * words say it ended every red job and no step in them failed, and only while the repository is public, where these runs cost nothing.
 */
export async function followDevelop({ state, act, run = exec, now, save = () => {} }) {
  const list = json(await run('gh', ['run', 'list', '-R', REPO, '--workflow', 'ci.yml', '--branch', 'develop', '--event', 'push', '--limit', '1', '--json', 'databaseId,headSha,status,conclusion,attempt']));
  const unread = () => { state.developOdd = true; return []; }; // What is known stays, nothing is started, the report says so and the next pass asks again.
  if (!Array.isArray(list)) return unread();
  const newest = list[0];
  if (!newest) return [];
  const id = String(newest.databaseId); const seen = state.develop?.run === id ? state.develop : null;
  if (!seen) state.develop = null; // A newer commit has its own answer.
  if (seen) seen.now = newest.status !== 'completed' ? 'running' : newest.attempt > seen.attempt ? 'unread' : ''; // Until the new answer replaces this one below.
  if (newest.status !== 'completed') return []; // Not answered yet; what was done about this run is kept.
  if (newest.conclusion === 'success') { state.develop = null; return []; }
  if (seen && seen.attempt === newest.attempt && (seen.why !== 'machine' || seen.attempt > 1 || seen.asked >= RERUNS)) return []; // Looked at already.
  const d = await diagnose(id, run);
  if (!d) return unread();
  const ended = [];
  if (d.jobs.length && !d.jobs.some((j) => j.broke)) for (const j of d.jobs) {
    const notes = json(await run('gh', ['api', `repos/${REPO}/check-runs/${j.id}/annotations`]));
    if (!Array.isArray(notes)) return unread();
    const note = notes.map((n) => String(n?.message ?? '')).find((m) => ENDED.test(m));
    if (!note) break; // One job GitHub did not end is enough to leave the run alone.
    ended.push(`${j.name}: ${line(note, 120)}`);
  }
  const machine = d.jobs.length > 0 && ended.length === d.jobs.length;
  const why = machine ? 'machine' : (d.jobs.length || newest.conclusion === 'cancelled') && d.jobs.every((j) => j.cancelled && !j.broke) ? 'stopped' : 'fix';
  const e = state.develop = { run: id, sha: line(newest.headSha, 40), attempt: newest.attempt, why, causes: machine ? ended.slice(0, 3) : d.causes, asked: seen?.asked ?? 0, at: new Date(now).toISOString() };
  if (!act || !machine || newest.attempt !== 1 || e.asked >= RERUNS) return []; // The attempt number is GitHub's own proof that a re-run started.
  if (!await runsAreFree(run)) return [];
  e.asked += 1; save(); // Counted first, so a pass stopped in between cannot ask without end.
  if ((await run('gh', ['run', 'rerun', id, '-R', REPO, '--failed'])).code !== 0) return [];
  e.now = 'running'; // GitHub took it, and the hourly report is written in this same pass; the next pass looks again.
  return [`re-ran the develop checks of ${e.sha.slice(0, 9)}: ${e.causes[0]}`];
}
const developLine = (e) => {
  const next = e.now === 'running' ? 'It is running again now.' : e.now === 'unread' ? 'It ran again, and that result could not be read yet.' : e.why === 'fix' ? 'It needs a fix.' : e.why === 'stopped' ? 'Somebody or something stopped it, so it is not re-run by itself.'
    : e.attempt > 1 ? 'It was already re-run, and is not re-run again.' : e.asked ? `A re-run was asked ${e.asked} of ${RERUNS} times and has not started yet.` : 'Not re-run.';
  return `The full checks on develop are red at ${e.sha.slice(0, 9)}, so no release can take it: ${e.causes.join('; ') || (e.why === 'stopped' ? 'stopped before any job ended' : 'the run failed before any job ended')}. ${next}`;
};

/** Free space of the drives the Factory writes to, in GB. A drive that cannot be read is left out. */
export function freeSpace(drives = ['C:\\', 'D:\\'], stat = fs.statfsSync) {
  return drives.flatMap((d) => { try { const s = stat(d); return [{ drive: d.slice(0, 2), freeGb: Math.round((Number(s.bavail) * Number(s.bsize)) / 2 ** 30 * 10) / 10 }]; } catch { return []; } });
}

/** The shared claims, also from a worktree such as the one the Factory runs in. null = could not be read. */
const threads = (root) => { try { const dir = claimsDir(root); return dir ? claimedThreads(root, dir) : []; } catch { return null; } };

export async function pass({ root, dir, now = Date.now(), run = exec, act = true, space = freeSpace, claims = threads(root), passed = localGreen }) {
  const state = readState(dir);
  const latest = readJson(path.join(dir, 'alerts.json'))?.latest ?? null;
  const pulls = json(await run('gh', ['pr', 'list', '-R', REPO, '--base', 'develop', '--state', 'open', '--limit', '100', '--json', 'number,title,headRefName,headRefOid,isDraft,author,body,mergeable,statusCheckRollup']));
  const list = Array.isArray(pulls) && pulls.length < 100 ? pulls : null; // A cut list would read as "gone".
  const packetsDir = path.join(dir, 'packets');
  const registered = (p) => {
    const at = path.join(packetsDir, `merge-pr-${p.number}-${p.headRefOid.slice(0, 9)}`);
    const progress = readJson(path.join(at, 'progress.json')); // A job that gave up or was stopped merges nothing.
    return fs.existsSync(path.join(at, 'packet.json')) && !progress?.completedAt && !fs.existsSync(path.join(at, 'stop')) && !Object.values(progress?.steps ?? {}).some((s) => s?.status === 'escalated');
  };
  const rearm = async (p) => {
    const id = `merge-pr-${p.number}-${p.headRefOid.slice(0, 9)}`; const at = path.join(packetsDir, id);
    const progress = readJson(path.join(at, 'progress.json')); const step = progress?.steps?.green;
    if (step?.status !== 'escalated' || !/fast-build ended \w+ on /u.test(step.reason ?? '') || progress.completedAt || fs.existsSync(path.join(at, 'stop'))) return false;
    if (readJson(path.join(at, 'packet.json'))?.mergeWhenGreen?.head !== p.headRefOid) return false;
    try { return (await settleStep(packetsDir, id, 'green', 'retry', 'the checks of this commit are green now', now)).status === 'pending'; } catch { return false; }
  };
  const closed = act ? await settlePackets({ dir, pulls: list, latest, run, now }) : [];
  state.disk = space(); state.checkedAt = new Date(now).toISOString(); state.github = Boolean(list);
  state.closed = [...state.closed, ...closed].slice(-50);
  const save = () => { if (act) writeAtomic(stateFile(dir), state); };
  save();
  const done = list ? await followPulls({ state, pulls: list, claims, registered, act, run, now, root, save, rearm, passed }) : [];
  state.developOdd = false;
  try { done.push(...await followDevelop({ state, act, run, now, save })); } catch { state.developOdd = true; } // One odd answer must not lose the rest of the pass.
  state.solved = state.solved.slice(-50);
  save();
  return { closed, done, stuck: Object.keys(state.pulls).length, disk: state.disk, github: Boolean(list) };
}

/** The report's lines: [label, text]. */
export function followLines(dir, now = Date.now()) {
  const s = readState(dir);
  if (!s.checkedAt) return [['unknown', 'The follow-up of stuck work has not run here yet.']];
  const label = now - Date.parse(s.checkedAt) < HOUR ? 'verified' : 'stale';
  const lines = [];
  if (!s.github) lines.push(['unknown', 'Open pull requests could not be read from GitHub at the last look.']);
  for (const [pr, e] of Object.entries(s.pulls)) {
    const hours = Math.floor((now - Date.parse(e.since)) / HOUR);
    const did = e.kind === 'red' && e.develop && (e.healed ?? 0) < RERUNS ? 'it waits until develop is green, then it is re-run' : e.notices > 1 ? 'raised twice, nobody has moved it' : e.notices ? 'its owner was told once' : e.rerun ? 're-run once' : e.bot ? 'an update robot opened it, so a person has to pick it up' : 'not raised yet';
    lines.push([label, `Pull request ${pr} (${e.title}): ${WHAT[e.kind]}, for ${hours} h; ${did}. ${e.owner ? `Owner: ${e.owner}.` : e.owner === undefined ? 'Its owner could not be read.' : 'Nobody has claimed it.'}${e.causes?.[0] ? ` Cause: ${e.causes[0]}.` : ''}`]);
  }
  if (s.developOdd) lines.push(['unknown', 'The full checks on develop could not be followed up at the last look.']);
  if (s.develop) lines.push([label, developLine(s.develop)]);
  const day = (x) => now - Date.parse(x.at) < 24 * HOUR;
  const solved = s.solved.filter(day); const closed = s.closed.filter(day);
  if (solved.length) lines.push([label, `Moved again after a follow-up in the last 24 h: ${solved.map((x) => x.pr).join(', ')}.`]);
  for (const x of solved.filter((s2) => s2.flaky)) lines.push([label, `Re-run because Home Stretch passed the same commit (pull request ${x.pr}): ${x.flaky}. A flaky check needs a fix.`]);
  if (closed.length) lines.push([label, `${closed.length} stopped jobs that needed nobody were closed in the last 24 h.`]);
  for (const d of s.disk ?? []) if (d.freeGb < LOW_GB) lines.push([label, `Drive ${d.drive} is getting full: ${d.freeGb} GB free.`]);
  if (!lines.length) lines.push([label, 'Nothing stands still.']);
  return lines;
}

export async function main(argv, { out = console.log, env = process.env } = {}) {
  const root = findRoot(null);
  if (isPaused(env)) { out('follow-up: the factory is paused'); return 0; }
  const r = await pass({ root, dir: path.join(env.LOCALAPPDATA, 'Unravis', 'factory'), act: !argv.includes('--dry-run') });
  out([`${r.stuck} pull requests stand still${r.github ? '' : ' (GitHub could not be read)'}`, ...r.done, ...(r.closed.length ? [`closed ${r.closed.length} stopped jobs that needed nobody`] : []),
    `free: ${r.disk.map((d) => `${d.drive} ${d.freeGb} GB`).join(', ')}`].join('; '));
  return 0;
}
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => { console.error(error.message); process.exitCode = 1; });
}
