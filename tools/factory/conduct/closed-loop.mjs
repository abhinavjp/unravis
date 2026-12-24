// The Factory follows up its own stuck work on every watchdog pass, without a Claude session: it closes stopped jobs whose question was
// answered elsewhere, looks at every open pull request that stands still (red checks, a conflict, green and nobody merging) and does one
// bounded thing about it, and watches free disk space. Bounds, per pull request and commit: one re-run, and only when the machine failed and
// not the change; two comments, the second SECOND_NOTICE after the first; then the hourly report lists it until it moves. It never merges,
// approves, pushes, closes a pull request, or starts a stopped job again. State: followup.json in the factory folder.
import fs from 'node:fs';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { findRoot } from '../lib/cli-util.mjs';
import { isPaused } from '../lib/control.mjs';
import { claimedThreads, overtaken } from '../watchdog/lib/alerts.mjs';
import { readJson, writeAtomic } from '../watchdog/lib/jobs.mjs';
import { closePacket, listPackets } from '../watchdog/lib/packets.mjs';
import { causesOf } from '../learn/ci-lessons.mjs';

const REPO = 'abhinavjp/unravis';
const MINUTE = 60_000; const HOUR = 60 * MINUTE;
export const GRACE = { red: 30 * MINUTE, conflict: 3 * HOUR, idle: 3 * HOUR };
export const SECOND_NOTICE = 3 * HOUR;
const PER_PASS = { look: 6, act: 3 }; // A pass is short; what does not fit waits for the next one.
export const LOW_GB = 20; // Said in the report.
export const FLOOR_GB = 8; // Below this no heavy run starts: a new screen check here, a pre-push run in tools/ci/heavy-slot.mjs.
const RED = new Set(['FAILURE', 'TIMED_OUT', 'STARTUP_FAILURE', 'CANCELLED']);
const MACHINE = new Set(['cancelled', 'timed_out', 'startup_failure']);

const exec = (command, args) => new Promise((resolve) => {
  execFile(command, args, { encoding: 'utf8', timeout: 30_000, windowsHide: true, maxBuffer: 64 * 1024 * 1024 },
    (error, stdout, stderr) => resolve({ code: error ? (Number.isInteger(error.code) ? error.code : 1) : 0, out: String(stdout ?? ''), err: String(stderr ?? '') }));
});
const json = (r) => { try { return r.code === 0 ? JSON.parse(r.out) : null; } catch { return null; } };
const line = (text, max) => String(text ?? '').replace(/[\u0000-\u001f\u007f]+/gu, ' ').replace(/[`@<>]/gu, '').replace(/\s+/gu, ' ').trim().slice(0, max);

export const stateFile = (dir) => path.join(dir, 'followup.json');
export const readState = (dir) => {
  const s = readJson(stateFile(dir));
  return s?.schema === 1 && s.pulls && Array.isArray(s.solved) && Array.isArray(s.closed) ? s : { schema: 1, pulls: {}, solved: [], closed: [] };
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
  if (p.mergeable === 'CONFLICTING') return { kind: 'conflict', since: seen?.kind === 'conflict' ? Date.parse(seen.since) : now };
  if (!checks.length || checks.some((c) => c.status !== 'COMPLETED')) return null; // It has not answered yet.
  const last = checks.toSorted((a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt))[0];
  const since = Date.parse(last.completedAt);
  if (RED.has(last.conclusion)) return { kind: 'red', since, run: /\/actions\/runs\/(\d+)/u.exec(last.detailsUrl ?? '')?.[1] ?? null };
  if (last.conclusion === 'SUCCESS' && p.mergeable === 'MERGEABLE' && !registered) return { kind: 'idle', since };
  return null;
}

/** What failed in a run: the causes, whether it was the machine and not the change, and which attempt this was. null = could not be read. */
export async function diagnose(id, run = exec) {
  const r = json(await run('gh', ['run', 'view', id, '-R', REPO, '--json', 'jobs,workflowName,attempt,status']));
  if (!r?.jobs || r.status !== 'completed') return null; // Not readable, or already running again.
  const bad = r.jobs.filter((j) => j.name !== 'fast-build' && (j.conclusion === 'failure' || MACHINE.has(j.conclusion))); // fast-build only adds the others up.
  const failed = bad.filter((j) => j.conclusion === 'failure');
  if (!failed.length) return { machine: bad.length > 0, attempt: r.attempt, causes: bad.map((j) => `${line(j.name, 80)}: ${j.conclusion.replace('_', ' ')}`).slice(0, 3) };
  const causes = [];
  for (const j of failed.slice(0, 3)) {
    const log = await run('gh', ['api', `repos/${REPO}/actions/jobs/${j.databaseId}/logs`]);
    const steps = (j.steps ?? []).filter((s) => s.conclusion === 'failure').map((s) => s.name);
    causes.push(...(log.code === 0 ? causesOf({ workflow: r.workflowName, job: j.name, steps }, log.out) : [`${j.name}: ${steps[0] ?? 'failed'}`]).map((c) => line(c, 160)));
  }
  return { machine: false, attempt: r.attempt, causes: [...new Set(causes)].slice(0, 5) };
}

const WHAT = { red: 'its required checks failed', conflict: 'it conflicts with develop', idle: 'its checks are green, and it is not registered to merge' };
const TODO = {
  red: 'Fix the cause below, run `tools/ci/prepush.sh`, push, and register the new commit once it is reviewed.',
  conflict: 'Merge develop into the branch, solve the conflict, and push.',
  idle: 'Have this commit reviewed and register it with `merge-when-green.mjs`, or make it a draft with the reason it waits.',
};
export function comment(p, e, owner, now) {
  const second = e.notices.length > 0;
  const at = (ms) => `${new Date(ms).toISOString().slice(0, 16).replace('T', ' ')} UTC`;
  return [`<!-- factory-follow-up ${e.head} -->`,
    `**Factory follow-up${second ? ', second and last' : ''}:** this pull request stands still: ${WHAT[e.kind]} (since ${at(Date.parse(e.since))}).`,
    ...(e.causes?.length ? ['', 'Cause:', ...e.causes.map((c) => `- \`${c}\``)] : []),
    ...(e.rerun ? ['', 'It was re-run once, because the machine failed and not the change. That did not help.'] : []),
    '', `Next: ${TODO[e.kind]}`,
    `Owner: ${owner ? `${line(owner.thread, 80)} (branch ${line(p.headRefName, 80)})` : `nobody has claimed it; branch ${line(p.headRefName, 80)}`}.`,
    second ? 'It has not moved since the first comment. The hourly report lists it as standing still until it does.' : `Without a new commit by ${at(now + SECOND_NOTICE)}, this is raised once more and then listed in every hourly report.`,
  ].join('\n');
}

/** One bounded step for every pull request that stands still. */
export async function followPulls({ state, pulls, claims, registered, act, run = exec, now, save = () => {} }) {
  const done = []; let acts = 0;
  const iso = new Date(now).toISOString();
  for (const p of pulls) {
    const key = String(p.number); const seen = state.pulls[key];
    const why = stuck(p, { now, registered: registered(p), seen });
    if (!why) continue;
    const same = seen?.head === p.headRefOid && seen.kind === why.kind;
    // A re-run keeps its record: the same commit is red again, not for the first time.
    const e = state.pulls[key] = same ? { ...seen, seenAt: iso } : { head: p.headRefOid, kind: why.kind, since: new Date(why.since).toISOString(), seenAt: iso, notices: [], tries: 0 };
    e.title = line(p.title, 100); e.bot = Boolean(p.author?.is_bot);
    const owner = claims.find((c) => c.branch === p.headRefName || String(c.pr ?? '') === key);
    e.owner = owner ? line(owner.thread, 80) : null;
    if (!act || now - why.since < GRACE[why.kind] || acts >= PER_PASS.act) continue;
    if (why.kind === 'red' && why.run && e.run !== why.run) {
      const d = await diagnose(why.run, run);
      if (!d) continue; // GitHub did not answer; the next pass asks again.
      acts++; e.run = why.run; e.causes = d.causes;
      if (d.machine && d.attempt === 1 && !e.rerun) {
        if ((await run('gh', ['run', 'rerun', why.run, '-R', REPO, '--failed'])).code === 0) { e.rerun = iso; done.push(`re-ran the checks of ${key}: ${d.causes[0]}`); e.run = null; save(); continue; }
      }
    }
    if (e.bot || e.notices.length >= 2 || e.tries >= 4) continue; // Nobody reads a comment on an update robot's pull request: the report has it.
    if (e.notices.length === 1 && now - Date.parse(e.notices[0]) < SECOND_NOTICE) continue;
    acts++; e.tries++;
    if ((await run('gh', ['pr', 'comment', key, '-R', REPO, '--body', comment(p, e, owner, now)])).code === 0) { e.notices.push(iso); done.push(`told the owner of ${key}: ${e.causes?.[0] ?? why.kind}`); }
    save(); // At once: a pass that is stopped later must not say it again.
  }
  // Gone from the list, a newer commit, or answered: it moved. A check that is running again has not answered yet.
  for (const [key, e] of Object.entries(state.pulls)) {
    if (e.seenAt === iso) continue;
    const p = pulls.find((x) => String(x.number) === key);
    const busy = p && p.headRefOid === e.head && !p.isDraft && (p.mergeable === 'UNKNOWN' || !(p.statusCheckRollup ?? []).some((c) => c.name === 'fast-build') || p.statusCheckRollup.some((c) => c.name === 'fast-build' && c.status !== 'COMPLETED'));
    if (busy) continue;
    delete state.pulls[key];
    if (e.notices.length || e.rerun) state.solved.push({ pr: Number(key), kind: e.kind, since: e.since, at: iso, notices: e.notices.length, rerun: Boolean(e.rerun) });
  }
  return done;
}

/** Free space of the drives the Factory writes to, in GB. A drive that cannot be read is left out. */
export function freeSpace(drives = ['C:\\', 'D:\\'], stat = fs.statfsSync) {
  return drives.flatMap((d) => { try { const s = stat(d); return [{ drive: d.slice(0, 2), freeGb: Math.round((Number(s.bavail) * Number(s.bsize)) / 2 ** 30 * 10) / 10 }]; } catch { return []; } });
}

export async function pass({ root, dir, now = Date.now(), run = exec, act = true, space = freeSpace, claims = claimedThreads(root) }) {
  const state = readState(dir);
  const latest = readJson(path.join(dir, 'alerts.json'))?.latest ?? null;
  const pulls = json(await run('gh', ['pr', 'list', '-R', REPO, '--base', 'develop', '--state', 'open', '--limit', '100', '--json', 'number,title,headRefName,headRefOid,isDraft,author,mergeable,statusCheckRollup']));
  const list = Array.isArray(pulls) && pulls.length < 100 ? pulls : null; // A cut list would read as "gone".
  const packetsDir = path.join(dir, 'packets');
  const registered = (p) => {
    const at = path.join(packetsDir, `merge-pr-${p.number}-${p.headRefOid.slice(0, 9)}`);
    return fs.existsSync(path.join(at, 'packet.json')) && !readJson(path.join(at, 'progress.json'))?.completedAt;
  };
  const closed = act ? await settlePackets({ dir, pulls: list, latest, run, now }) : [];
  state.disk = space(); state.checkedAt = new Date(now).toISOString(); state.github = Boolean(list);
  state.closed = [...state.closed, ...closed].slice(-50);
  const save = () => { if (act) writeAtomic(stateFile(dir), state); };
  save();
  const done = list ? await followPulls({ state, pulls: list, claims, registered, act, run, now, save }) : [];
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
    const did = e.notices.length > 1 ? 'raised twice, nobody has moved it' : e.notices.length ? 'its owner was told once' : e.rerun ? 're-run once' : e.bot ? 'an update robot opened it, so a person has to pick it up' : 'not raised yet';
    lines.push([label, `Pull request ${pr} (${e.title}): ${WHAT[e.kind]}, for ${hours} h; ${did}. ${e.owner ? `Owner: ${e.owner}.` : 'Nobody has claimed it.'}${e.causes?.[0] ? ` Cause: ${e.causes[0]}.` : ''}`]);
  }
  const day = (x) => now - Date.parse(x.at) < 24 * HOUR;
  const solved = s.solved.filter(day); const closed = s.closed.filter(day);
  if (solved.length) lines.push([label, `Moved again after a follow-up in the last 24 h: ${solved.map((x) => x.pr).join(', ')}.`]);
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
