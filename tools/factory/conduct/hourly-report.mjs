// Hourly factory report in UAE time. Deterministic (no AI) and independent of any Claude session: the watchdog
// scheduled task runs it with --write after the conductor; it writes at most one report per UAE hour.
// Every line says how far it can be trusted: [verified] read now or fresh, [stale] old reading, [unknown] no reading.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { promisify } from 'node:util';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';
import { isPaused } from '../lib/control.mjs';
import { closedFile, isDone, readClosed } from '../lib/derived-done.mjs';
import { listItems, readState } from '../lib/state.mjs';
import { showToast, withdrawToast } from '../watchdog/lib/alerts.mjs';
import { deliverySections, readDelivery } from './delivery.mjs';
import { claimsDir, releaseAbandoned } from '../lib/claims.mjs';
import { headline } from './headline.mjs';
import { writeUrgency } from './pr-urgency.mjs';
import { FLOOR_GB, followLines, freeSpace } from './closed-loop.mjs';
import { screenLines } from '../../prototypes/screen-check.mjs';
import { listTasks, readIndex, resolveLogDir } from '../tasklog/lib/tasklog.mjs';

const HOUR_MS = 3600000;
const UAE_OFFSET_MS = 4 * HOUR_MS; // The UAE has no daylight saving.
const FRESH_MS = 30 * 60 * 1000; // The sweep and conductor run every ten minutes.
const KEEP_REPORTS = 14 * 24;
const LIST_CAP = 5;
const DEVELOP_NOTICE = 'develop-broken';
const FOLLOW_UP = fileURLToPath(new URL('./closed-loop.mjs', import.meta.url));
const SCREEN_CHECK = fileURLToPath(new URL('../../prototypes/screen-check.mjs', import.meta.url));
const LESSONS = fileURLToPath(new URL('../learn/ci-lessons.mjs', import.meta.url));
const LIMITS = fileURLToPath(new URL('../../ci/near-limits.mjs', import.meta.url));
const LIMITS_MS = 2 * 60_000;
const LESSONS_MS = 5 * 60_000; // Its first call reads a week of runs. The scheduled task itself may run 15 minutes.
const REPORT_NAME = /^report-(\d{4}-\d\d-\d\dT\d\d)\.json$/u;

const list = (value) => Array.isArray(value) ? value : [];
const clean = (value, max = 200) => String(value ?? '').replace(/\s+/gu, ' ').trim().slice(0, max);
export const uaeHour = (ms) => new Date(ms + UAE_OFFSET_MS).toISOString().slice(0, 13);
export const uaeTime = (ms) => new Date(ms + UAE_OFFSET_MS).toISOString().slice(0, 16).replace('T', ' ');

function factoryDir(env) {
  return path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory');
}
export const reportDir = (env = process.env) => path.join(factoryDir(env), 'board', 'reports');

function readJson(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8').replace(/^﻿/u, '')); } catch { return null; }
}

// Label of a reading taken at `at`: verified when fresh, stale when old, unknown when it has no usable time.
function labelOf(at, now) {
  const time = typeof at === 'string' ? Date.parse(at) : NaN;
  if (!Number.isFinite(time) || time > now + 5 * 60 * 1000) return 'unknown';
  return now - time <= FRESH_MS ? 'verified' : 'stale';
}

const execFileAsync = promisify(execFile);
async function runRead(command, args, cwd, timeout = 20000) {
  const { stdout } = await execFileAsync(command, args, { cwd, windowsHide: true, timeout,
    maxBuffer: 4 * 1024 * 1024, encoding: 'utf8', env: { ...process.env, GIT_OPTIONAL_LOCKS: '0', GIT_TERMINAL_PROMPT: '0' } });
  return stdout;
}

export function latestRc(lsRemote) {
  let best = null;
  for (const match of String(lsRemote).matchAll(/refs\/tags\/(v(\d+)\.(\d+)\.(\d+)-rc\.(\d+))(?:\^\{\})?$/gmu)) {
    const rank = match.slice(2).map(Number);
    if (!best || rank.some((n, i) => n > best.rank[i] && rank.slice(0, i).every((v, j) => v === best.rank[j]))) {
      best = { tag: match[1], rank };
    }
  }
  return best?.tag ?? null;
}

const isReleasePr = (pr) => pr.baseRefName === 'master' || /^(promote|release)\//u.test(pr.headRefName ?? '');

const RANK = { verified: 0, stale: 1, unknown: 2 };
const worst = (...labels) => labels.reduce((a, b) => RANK[b] > RANK[a] ? b : a);

// The work items come from the runtime checkout, which the task refreshes to origin/develop before the conductor.
// A checkout that is not at that tip was not refreshed (or develop moved since): its figures are not current.
async function checkoutState({ root, run }) {
  try {
    const head = (await run('git', ['rev-parse', 'HEAD'], root)).trim();
    const tip = (await run('git', ['ls-remote', 'origin', 'refs/heads/develop'], root)).split(/\s/u)[0];
    if (!/^[a-f\d]{40,64}$/iu.test(head) || !/^[a-f\d]{40,64}$/iu.test(tip)) return 'unknown';
    return head === tip ? 'verified' : 'stale';
  } catch { return 'unknown'; }
}

// Addresses in an error line can carry hosts, paths or keys.
const redactUrls = (text) => String(text).replace(/\b[a-z][a-z\d+.-]*:\/\/[^\s"'<>]+/giu, '<url>');

// Everything outside the factory's own files. A failed read is null, never an empty list.
// What repeats in delivery, read from GitHub by ci-lessons.mjs (docs/factory/CI-LESSONS.md); null when it could not be read.
async function readLines({ root, run }, script, timeout) {
  try {
    const lines = (await run(process.execPath, [script, '--summary'], root, timeout)).split(/\r?\n/u).map((line) => clean(line, 300)).filter(Boolean);
    return lines.length ? lines : null;
  } catch { return null; }
}

async function readRemote({ root, run, since }) {
  const read = async (fn) => { try { return await fn(); } catch { return null; } };
  const [rc, open, merged, runs] = await Promise.all([
    read(async () => latestRc(await run('git', ['ls-remote', '--tags', 'origin', 'v*-rc.*'], root))),
    read(async () => JSON.parse(await run('gh', ['pr', 'list', '--state', 'open', '--limit', '100',
      '--json', 'number,title,baseRefName,headRefName,headRefOid,isDraft,mergeable,updatedAt,statusCheckRollup'], root))),
    read(async () => JSON.parse(await run('gh', ['pr', 'list', '--state', 'merged', '--base', 'develop', '--limit', '50',
      '--search', `merged:>=${new Date(since).toISOString().slice(0, 19)}Z`, '--json', 'number,title,mergedAt'], root))),
    read(async () => JSON.parse(await run('gh', ['run', 'list', '--branch', 'develop', '--limit', '60',
      '--json', 'workflowName,event,status,conclusion,headSha,createdAt,url'], root))),
  ]);
  return {
    rcTag: rc,
    releasePrs: Array.isArray(open) ? open.filter(isReleasePr) : null,
    pulls: Array.isArray(open) ? open : null,
    runs: Array.isArray(runs) ? runs : null,
    merged: Array.isArray(merged) ? merged.filter((pr) => Date.parse(pr.mergedAt) >= since) : null,
  };
}

function readItems(root, env) {
  try {
    const names = listItems(root);
    if (!names.length) return null;
    const closed = readClosed(closedFile(env));
    const items = {};
    let unreadable = 0;
    for (const name of names) {
      try {
        const state = readState(root, name);
        items[name] = { stage: state.stage, done: isDone(state, closed),
          blockers: state.blockers.filter((b) => b.resolvedAt === null).map((b) => clean(b.text)) };
      } catch { unreadable++; }
    }
    return { items, unreadable };
  } catch { return null; }
}

function failedHubJobs(dir, since) {
  try {
    const text = fs.readFileSync(path.join(dir, 'ledger-auto.jsonl'), 'utf8');
    const failed = new Map();
    for (const line of text.split('\n')) {
      if (!line.includes(' failed')) continue;
      let entry;
      try { entry = JSON.parse(line); } catch { continue; }
      const note = /^hub:\S+ failed(?:: (.*))?$/u.exec(entry.notes ?? '');
      if (note && Date.parse(entry.at) >= since) failed.set(entry.id, `${entry.id} (${clean(entry.lane, 40)}): ${clean(redactUrls(note[1] ?? 'no reason recorded'), 120)}`);
    }
    return [...failed.values()];
  } catch { return null; }
}

function failedTasks(env, now) {
  try {
    const tasks = listTasks(readIndex(resolveLogDir(env)));
    if (!tasks.length) return null;
    return tasks.filter((task) => Number.isInteger(task.exitCode) && task.exitCode !== 0 && !(now - Date.parse(task.lastStart) > 24 * HOUR_MS))
      .map((task) => `scheduled task ${task.task}: last run exit ${task.exitCode} at ${task.lastStart ?? 'unknown time'}`);
  } catch { return null; }
}

function latestSummary(dir) {
  try {
    const name = fs.readdirSync(path.join(dir, 'board')).filter((n) => /^summary-\d{4}-\d\d-\d\d\.json$/u.test(n)).sort().at(-1);
    const value = name ? readJson(path.join(dir, 'board', name)) : null;
    return value && Array.isArray(value.decisions) ? value : null;
  } catch { return null; }
}

export function previousReport(directory, hour) {
  try {
    const name = fs.readdirSync(directory).filter((n) => REPORT_NAME.exec(n)?.[1] < hour).sort().at(-1);
    return name ? readJson(path.join(directory, name)) : null;
  } catch { return null; }
}

function usageLines(status, now) {
  const usage = status?.usage;
  const lines = [['unknown', "Owner's own Claude account usage: not measured (the factory has no source for it)."]];
  if (!usage || usage.freshness === undefined) {
    lines.push(['unknown', usage ? 'Runner Hub lane usage: status.json was written by an older sweep with no source or time; its figures are not used.'
      : 'Runner Hub lane usage: status.json is unreadable.']);
    return lines;
  }
  const pct = (value) => Number.isFinite(value) ? `${value}%` : 'unknown';
  if (usage.freshness === 'current') {
    const age = Date.parse(usage.observedAt);
    const label = Number.isFinite(age) && labelOf(status.generatedAt, now) === 'verified' && now - age <= HOUR_MS + FRESH_MS ? 'verified' : 'stale';
    lines.push([label, `Runner Hub lanes (not the owner's account), highest lane: 5 h ${pct(usage.fiveHourPct)} (${usage.fiveHourLane ?? 'no current reading'}), `
      + `7 d ${pct(usage.sevenDayPct)} (${usage.sevenDayLane ?? 'no current reading'}); `
      + `${Number.isFinite(age) ? `read by the hub ${uaeTime(age)} UAE` : 'read time unknown'}${label === 'verified' ? '' : ' (at least this much until the window resets)'}; `
      + `${usage.lanes?.current ?? '?'} of ${usage.lanes?.reported ?? '?'} lanes current.`]);
  } else {
    lines.push([usage.freshness === 'stale' ? 'stale' : 'unknown',
      `Runner Hub lane usage: no current reading (${usage.freshness === 'stale' ? 'the hub only has old readings' : 'none available'}).`]);
    const last = usage.lastReading;
    if (last && Number.isFinite(Date.parse(last.observedAt))) {
      lines.push(['stale', `Runner Hub lanes, last reading from ${uaeTime(Date.parse(last.observedAt))} UAE: 5 h ${pct(last.fiveHourPct)}, 7 d ${pct(last.sevenDayPct)}. Not acted on.`]);
    }
  }
  return lines;
}

// Changes between two item snapshots.
export function itemChanges(before, after) {
  const out = { started: [], resolved: [], moved: [], blocked: [], unblocked: [] };
  for (const [name, item] of Object.entries(after)) {
    const old = before[name];
    if (!old) (item.done ? out.resolved : out.started).push(`${name} (${item.done ? 'new and already done' : `new, ${item.stage}`})`);
    else if (item.done && !old.done) out.resolved.push(name);
    else if (!item.done && item.stage !== old.stage) out.moved.push(`${name}: ${old.stage} -> ${item.stage}`);
    for (const text of item.blockers) if (!list(old?.blockers).includes(text)) out.blocked.push(`${name}: ${text}`);
    for (const text of list(old?.blockers)) if (!item.blockers.includes(text)) out.unblocked.push(`${name}: ${text}`);
  }
  return out;
}

export async function buildReport({ root, env = process.env, now = Date.now(), run = runRead, previous = null, abandoned = null }) {
  const dir = factoryDir(env);
  const status = readJson(path.join(dir, 'status.json'));
  const liveness = readJson(path.join(dir, 'liveness.json'));
  const conductor = readJson(path.join(dir, 'conductor.json'));
  const escalation = readJson(path.join(dir, 'escalation.json'));
  const summary = latestSummary(dir);
  const previousAt = Date.parse(previous?.generatedAt);
  const since = Number.isFinite(previousAt) ? previousAt : now - HOUR_MS;
  const [remote, checkout, lessons, limits] = await Promise.all([readRemote({ root, run, since }), checkoutState({ root, run }), readLines({ root, run }, LESSONS, LESSONS_MS),
    readLines({ root, run }, LIMITS, LIMITS_MS)]);
  const read = readItems(root, env);
  // Work items and what is done (closed.json) are only as current as the checkout and the conductor pass.
  const passLabel = labelOf(conductor?.passTime, now);
  const itemsLabel = worst(checkout, passLabel);
  const paused = isPaused(env);

  const sections = [];
  const section = (title) => { const lines = []; sections.push({ title, lines }); return (label, text) => lines.push({ label, text }); };
  const addList = (add, label, title, values, cap = LIST_CAP) => {
    for (const value of values.slice(0, cap)) add(label, `${title}: ${value}`);
    if (values.length > cap) add(label, `${title}: ${values.length - cap} more not listed.`);
  };

  const top = headline({ dir, slotFile: path.join(dir, '..', 'rcslot', 'status.json'), escalation, runs: remote.runs, pulls: remote.pulls, now });
  sections.push({ title: 'Right now', lines: top.lines });

  const state = section('State');
  if (paused) state('verified', 'The factory is PAUSED.');
  if (read) {
    const open = Object.values(read.items).filter((item) => !item.done);
    const stages = {};
    for (const item of open) stages[item.stage] = (stages[item.stage] ?? 0) + 1;
    state(itemsLabel, `Work items: ${open.length} open (${Object.entries(stages).map(([k, v]) => `${k} ${v}`).join(', ') || 'none'}), ${Object.keys(read.items).length - open.length} done.`);
    if (read.unreadable) state('unknown', `${read.unreadable} work item state file(s) could not be read.`);
  } else state('unknown', 'Work items could not be read.');
  if (checkout !== 'verified') {
    state(checkout, checkout === 'stale' ? 'The checkout is not at origin/develop: its refresh failed, or develop has moved since.'
      : 'Whether the checkout was refreshed to origin/develop could not be checked.');
  }
  if (passLabel !== 'verified') state(passLabel, 'The last conductor pass is old or unreadable, so work item figures may be behind.');
  if (liveness?.lastSuccessfulAt) state(labelOf(liveness.lastSuccessfulAt, now), `Conductor last succeeded ${uaeTime(Date.parse(liveness.lastSuccessfulAt))} UAE.`);
  else state('unknown', 'Conductor liveness is not recorded.');
  if (status?.generatedAt) state(labelOf(status.generatedAt, now), `Hub sweep last wrote ${uaeTime(Date.parse(status.generatedAt))} UAE, result ${status.hubSweep?.lastResult ?? 'unknown'}.`);
  else state('unknown', 'status.json is unreadable.');
  for (const [label, text] of usageLines(status, now)) state(label, text);

  // A checkout on another commit lists other work items: comparing it reported 70 changes that never happened (23 Dec 2026).
  const comparable = checkout === 'verified';
  const itemsHour = previous?.itemsHour ?? previous?.hour;
  const changed = section(previous ? `Changes since the report of ${itemsHour.replace('T', ' ')}:00 UAE` : 'Changes (first report: no earlier one to compare with)');
  if (read && previous?.items && !comparable) {
    changed('unknown', 'Work item changes are not compared: the checkout is not at origin/develop.');
  } else if (read && previous?.items) {
    const diff = itemChanges(previous.items, read.items);
    addList(changed, itemsLabel, 'Started', diff.started);
    addList(changed, itemsLabel, 'Resolved', diff.resolved);
    addList(changed, itemsLabel, 'Moved', diff.moved);
    addList(changed, itemsLabel, 'Newly blocked', diff.blocked);
    addList(changed, itemsLabel, 'Unblocked', diff.unblocked);
    if (!Object.values(diff).some((values) => values.length)) changed(itemsLabel, 'No work item changed.');
  } else changed('unknown', 'Work item changes cannot be compared.');

  const progress = section('Verified progress');
  const sinceText = `since ${uaeTime(since)} UAE`;
  if (!remote.merged) progress('unknown', 'Merged pull requests could not be read from GitHub.');
  else if (!remote.merged.length) progress('verified', `No pull request merged into develop ${sinceText}.`);
  else addList(progress, 'verified', `Merged into develop ${sinceText}`, remote.merged.map((pr) => `#${pr.number} ${clean(pr.title, 100)}`));

  const stalled = section('Stalled or failed');
  if (read) {
    addList(stalled, itemsLabel, 'Blocked', Object.entries(read.items).filter(([, item]) => !item.done)
      .flatMap(([name, item]) => item.blockers.map((text) => `${name}: ${text}`)));
  } else stalled('unknown', 'Blockers cannot be read.');
  if (status?.items) {
    addList(stalled, worst(labelOf(status.generatedAt, now), checkout), 'No movement', list(status.items.stale)
      .filter((entry) => !read?.items[entry.item]?.done).map((entry) => `${entry.item} (${entry.stage}, ${entry.days} days)`));
  }
  // A merge packet that stopped on an old commit stays open after its pull request merged another way: nothing is left to do there.
  const mergedPulls = new Set([...list(readJson(path.join(dir, 'merged-pulls.json'))), ...list(remote.merged)].map((pr) => String(pr?.number)));
  const open = Array.isArray(escalation?.open)
    ? escalation.open.filter((entry) => !mergedPulls.has(/^packet:merge-pr-(\d+)-/u.exec(entry.id ?? '')?.[1])) : null;
  if (open) {
    addList(stalled, labelOf(escalation.generatedAt, now), 'Watchdog escalation',
      open.map((entry) => `${entry.id} (${entry.class}): ${clean(list(entry.evidence)[0] ?? 'no evidence recorded', 160)}`
        + `${entry.suggestedAction ? ` Next: ${clean(entry.suggestedAction, 160)}` : ''}`), Infinity); // Each one waits for a person: never cut.
  } else stalled('unknown', 'Watchdog escalations cannot be read.');
  if (conductor) {
    addList(stalled, labelOf(conductor.passTime, now), 'Conductor finding', list(conductor.health).map((entry) => `${entry.kind}: ${clean(entry.reason, 160)}`));
    if (conductor.error) stalled(labelOf(conductor.passTime, now), `Conductor failed: ${clean(conductor.error, 160)}`);
  } else stalled('unknown', 'The last conductor pass cannot be read.');
  const jobs = failedHubJobs(dir, since);
  // A short failure list is only as good as its source: an old sweep may have missed jobs.
  const sweptLabel = labelOf(readJson(path.join(dir, 'sweep.json'))?.lastRunAt, now);
  if (jobs) addList(stalled, sweptLabel, `Hub job failed ${sinceText}`, jobs);
  if (!jobs || sweptLabel !== 'verified') stalled(jobs ? sweptLabel : 'unknown', 'Failed hub jobs may be missing: the hub sweep record is old or unreadable.');
  const tasks = failedTasks(env, now);
  if (tasks) addList(stalled, 'verified', 'Failed', tasks);
  else stalled('unknown', 'Scheduled task results cannot be read.');
  if (!sections.at(-1).lines.length) {
    const complete = read && open && conductor && status?.items && sweptLabel === 'verified';
    stalled(complete ? worst(itemsLabel, labelOf(status.generatedAt, now), labelOf(escalation.generatedAt, now)) : 'unknown',
      'Nothing recorded as stalled or failed.');
  }

  const repeats = section('What keeps going wrong');
  if (lessons) for (const line of lessons) repeats('verified', line.replace(/^- /u, ''));
  else repeats('unknown', 'Repeating failures could not be read from GitHub.');

  const close = section('Close to a time limit');
  if (limits) for (const line of limits) close('verified', line.replace(/^- /u, ''));
  else close('unknown', 'Check times could not be read from GitHub.');

  const release = section('Release');
  if (remote.rcTag) release('verified', `Latest release candidate tag: ${remote.rcTag}${previous?.rcTag && previous.rcTag !== remote.rcTag ? ` (was ${previous.rcTag})` : ''}.`);
  else release('unknown', 'The latest release candidate tag could not be read.');
  if (!remote.releasePrs) release('unknown', 'Open release pull requests could not be read.');
  else if (!remote.releasePrs.length) release('verified', 'No release pull request is open.');
  else addList(release, 'verified', 'Open release PR', remote.releasePrs.map((pr) => `#${pr.number} ${clean(pr.title, 100)} -> ${pr.baseRefName}${pr.isDraft ? ' (draft)' : ''}`));

  // A changed screen without a current attestation stops the next release (tools/prototypes/screen-check.mjs).
  const waiting = screenLines(dir, now);
  if (waiting.problem) release('unknown', clean(waiting.problem, 400));
  for (const line of waiting.lines) release(labelOf(waiting.checkedAt, now), clean(line.text, 400));

  const delivery = await readDelivery({ root, factory: dir, now, run, tag: remote.rcTag });
  const told = deliverySections({ ...delivery, abandoned }, now);
  for (const [label, text] of told.release) release(label, clean(text, 600));
  for (const [title, lines] of [['Progress by priority', told.priorities], ['Inactive workers and corrections', told.workers]]) {
    const add = section(title);
    for (const [label, text] of lines) add(label, clean(text, 600));
  }

  const still = section('Standing still');
  for (const [label, text] of followLines(dir, now)) still(label, clean(text, 600));

  const next = section('Next actions');
  if (summary) {
    // The summary is dated by the UTC day, so it is compared with the UTC day, not the UAE one of the heading.
    const label = worst(summary.date === new Date(now).toISOString().slice(0, 10) ? 'verified' : 'stale', passLabel);
    addList(next, label, 'Your decision is needed', summary.decisions.map((entry) => `${entry.item ?? 'factory'}: ${clean(entry.why, 160)}`));
  }
  if (read) {
    addList(next, itemsLabel, 'Unblock', Object.entries(read.items).filter(([, item]) => !item.done && item.blockers.length).map(([name]) => name));
  }
  if (remote.releasePrs?.length) next('verified', `Review ${remote.releasePrs.length} open release pull request(s).`);
  if (!sections.at(-1).lines.length) next(summary && read && open ? worst(itemsLabel, labelOf(escalation.generatedAt, now)) : 'unknown', 'No action is recorded.');

  const hour = uaeHour(now);
  const markdown = [`# Unravis factory report, ${uaeTime(now)} UAE (UTC+4)`,
    ...sections.flatMap(({ title, lines }) => ['', `## ${title}`, ...lines.map((line) => `- [${line.label}] ${line.text}`)]), ''].join('\n');
  // What the next report compares with. An unreadable source keeps the last known value.
  const record = { schema: 1, hour, generatedAt: new Date(now).toISOString(),
    items: read && comparable ? read.items : previous?.items ?? null, itemsHour: read && comparable ? hour : itemsHour ?? null,
    bottleneck: top.bottleneck, develop: top.develop, rcTag: remote.rcTag ?? previous?.rcTag ?? null, sections, delivery: told };
  return { hour, markdown, record };
}

function writeAtomic(file, text) {
  const temporary = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temporary, text, { flag: 'wx', mode: 0o600 });
    fs.renameSync(temporary, file);
  } finally {
    fs.rmSync(temporary, { force: true });
  }
}

// What the owner is shown: only a develop that broke. A queue, a busy PC or another bottleneck is routine and stays in the report (BL-1322);
// the watchdog tells about a stopped release and a red pull request.
export function reportNotice(record, previous) {
  // An hour that could not be read changes nothing: the last known state still counts, so the same break is told once.
  const before = previous?.lastDevelop ?? previous?.develop ?? 'unknown';
  record.lastDevelop = ['green', 'broken'].includes(record.develop) ? record.develop : before;
  if (record.develop !== 'broken' || before === 'broken') return null;
  return { id: DEVELOP_NOTICE, title: 'Unravis: develop is broken', text: clean(record.bottleneck.text, 200), url: null };
}

// Before the hour's report: ends the claims nobody works on any more (BL-1316). Never stops the report.
async function endAbandoned({ root, now, run = runRead }) {
  try {
    if (!claimsDir(root)) return null;
    const pulls = JSON.parse(await run('gh', ['pr', 'list', '--repo', 'abhinavjp/unravis', '--state', 'open', '--limit', '1000', '--json', 'headRefName,title'], root));
    return releaseAbandoned(root, { openBranches: new Set(pulls.map((pr) => pr.headRefName)), openTitles: pulls.map((pr) => `${pr.headRefName} ${pr.title}`), now });
  } catch (error) { return { released: [], kept: [], failed: clean(error.message) }; }
}

// One report per UAE hour; a later run in the same hour does nothing.
export async function writeReport({ root, env = process.env, now = Date.now(), run } = {}) {
  const directory = reportDir(env);
  const hour = uaeHour(now);
  const json = path.join(directory, `report-${hour}.json`);
  if (fs.existsSync(json)) return { written: false, reason: 'exists', file: json };
  const previous = previousReport(directory, hour);
  const abandoned = await endAbandoned({ root, now, run });
  const report = await buildReport({ root, env, now, run, previous, abandoned });
  fs.mkdirSync(directory, { recursive: true });
  const notice = reportNotice(report.record, previous); // Before the write: it records the state of develop.
  const markdown = path.join(directory, `report-${hour}.md`);
  writeAtomic(markdown, report.markdown);
  writeAtomic(path.join(directory, 'latest.md'), report.markdown);
  writeAtomic(json, `${JSON.stringify(report.record)}\n`); // Last: it marks the hour as written.
  const old = fs.readdirSync(directory).filter((n) => REPORT_NAME.test(n)).sort().slice(0, -KEEP_REPORTS);
  for (const name of old) for (const file of [name, name.replace(/json$/u, 'md')]) fs.rmSync(path.join(directory, file), { force: true });
  return { written: true, file: markdown, json, record: report.record, notice, developGreen: report.record.develop === 'green' };
}

const usage = 'Usage: factory report [--write | --dry-run] [--root <dir>]\nWithout a flag: print the latest written report. --write writes this UAE hour once. --dry-run builds and prints only.';

export async function main(args, { env = process.env, out = console.log, notify = showToast, withdraw = withdrawToast, run } = {}) {
  const { values } = parseArgs(args, { write: 'flag', 'dry-run': 'flag', root: 'value', help: 'flag' }, [0]);
  if (values.help) { out(usage); return 0; }
  if (values['dry-run']) {
    const report = await buildReport({ root: findRoot(values.root), env, run, previous: previousReport(reportDir(env), uaeHour(Date.now())) });
    out(report.markdown);
  } else if (values.write) {
    // Every pass, not once an hour: the Home Stretch queue stops using the order when the file gets old.
    try {
      const order = await writeUrgency({ root: findRoot(values.root), env, run: run ?? runRead });
      out(`queue order: ${order.written ? `${Object.keys(order.pulls).length} open pull requests` : order.reason}`);
    } catch (error) { out(`queue order: not written, ${error.message}`); }
    // Closes, re-runs or raises what stands still. A failure here never costs the report.
    try {
      const root = findRoot(values.root);
      out(`follow-up: ${clean(await (run ?? runRead)('node', [FOLLOW_UP], root, 120_000), 600)}`);
    } catch (error) { out(`follow-up: could not look, ${error.killed ? 'it was stopped after 2 minutes' : clean(error.message, 200)}`); }
    // Starts the full screen check the next release waits for. A failure here starts nothing and never costs the report.
    try {
      const root = findRoot(values.root);
      const full = freeSpace().filter((d) => d.freeGb < FLOOR_GB);
      if (full.length) throw new Error(`no new one is started while a drive is nearly full (${full.map((d) => `${d.drive} ${d.freeGb} GB free`).join(', ')})`);
      out(`screen check: ${clean(await (run ?? runRead)('node', [SCREEN_CHECK, 'detect'], root, 180_000), 300)}`);
    } catch (error) { out(`screen check: could not look, ${error.killed ? 'it was stopped after 3 minutes' : clean(error.message, 200)}`); }
    const result = await writeReport({ root: findRoot(values.root), env, run });
    out(`report: ${result.written ? 'written' : 'already written this hour'} ${result.file}`);
    if (result.notice) {
      const answer = await notify(result.notice);
      out(`report: notification ${answer}`);
      // Not on screen: the next hour's report must not take the owner as told.
      if (answer !== 'shown') writeAtomic(result.json, `${JSON.stringify({ ...result.record, lastDevelop: 'unknown' })}\n`);
    }
    // Every green hour, without remembering whether one is on screen: nothing there is a fast no-op, and a failed try is repeated.
    if (result.developGreen) out(`report: "develop is broken" notification ${await withdraw(DEVELOP_NOTICE)}`);
  } else {
    try { out(fs.readFileSync(path.join(reportDir(env), 'latest.md'), 'utf8')); } catch {
      out(`No report written yet in ${reportDir(env)}. Run: factory report --dry-run`);
    }
  }
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => {
    console.error(error.message);
    process.exitCode = 2;
  });
}
