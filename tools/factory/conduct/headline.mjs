// "Right now", the first section of the hourly report: is develop broken, what holds delivery back most, and how long
// checks on this PC wait. Read from files the factory already writes plus two GitHub reads the report passes in. No AI.
// A source that cannot be read is said to be unknown; it is never counted as fine.
import fs from 'node:fs';
import path from 'node:path';
import { rcPackets, readSlot, wentOn } from '../watchdog/lib/release-stall.mjs';

const MINUTE = 60000, HOUR = 60 * MINUTE;
export const WINDOW = 3 * HOUR; // Local checks looked at.
export const LIMITS = { waitSecs: 600, waitShare: 0.25, minRuns: 2, cpuPct: 85, freeRamGB: 6, queuedMs: 15 * MINUTE, idleMs: 24 * HOUR, readyMs: 2 * HOUR, slotMs: 3 * HOUR };
const RED = new Set(['failure', 'timed_out', 'startup_failure']);
const lower = (value) => String(value ?? '').toLowerCase();
const short = (value, max = 160) => String(value ?? '').replace(/\s+/gu, ' ').trim().slice(0, max);
const mins = (secs) => `${Math.round(secs / 60)} min`;
const span = (ms) => ms < 2 * HOUR ? `${Math.max(1, Math.round(ms / MINUTE))} min` : `${Math.round(ms / HOUR)} h`;
const median = (values) => {
  const v = values.toSorted((a, b) => a - b), m = v.length >> 1;
  return v.length ? (v.length % 2 ? v[m] : (v[m - 1] + v[m]) / 2) : null;
};

/** Develop's state from its push runs. A workflow is broken when its newest finished run failed; cancelled runs say nothing. */
export function developState(runs) {
  if (!Array.isArray(runs)) return { state: 'unknown', broken: [] };
  const groups = Map.groupBy(runs.filter((r) => r.event === 'push' && ['Fast gate', 'CI'].includes(r.workflowName)), (r) => r.workflowName);
  const broken = [];
  let finished = 0;
  for (const [name, all] of groups) {
    const done = all.filter((r) => RED.has(lower(r.conclusion)) || lower(r.conclusion) === 'success').toSorted((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
    if (done.length) finished++;
    if (!done.length || lower(done[0].conclusion) === 'success') continue;
    const green = done.findIndex((r) => lower(r.conclusion) === 'success');
    const first = done[green < 0 ? done.length - 1 : green - 1];
    broken.push({ name, since: Date.parse(first.createdAt), atLeast: green < 0, sha: String(first.headSha ?? '').slice(0, 9), url: done[0].url });
  }
  // Both workflows must have answered before develop is called green.
  return { state: broken.length ? 'broken' : finished === 2 ? 'green' : 'unknown', broken };
}

/** Longest hosted check that is still waiting for a machine. */
export function hostedQueue(runs, now) {
  if (!Array.isArray(runs)) return null;
  const waits = runs.filter((r) => ['queued', 'waiting', 'requested'].includes(lower(r.status))).map((r) => now - Date.parse(r.createdAt)).filter(Number.isFinite);
  return { count: waits.length, longestMs: Math.max(0, ...waits) };
}

/** Seconds a step's log says it waited. The locks print a running total every 30 s, so this is at most half a minute low. */
export function waitedSecs(log) {
  let lock = 0, slot = 0;
  for (const m of log.matchAll(/^exclusive: waiting for .*?waited (?:(\d+)h)?(?:(\d+)m)?(\d+)s/gmu)) lock = Math.max(lock, (m[1] ?? 0) * 3600 + (m[2] ?? 0) * 60 + Number(m[3]));
  for (const m of log.matchAll(/^heavy-slot: .* waits for (?:one of|memory) .*?, (\d+)s so far/gmu)) slot = Math.max(slot, Number(m[1]));
  return lock + slot;
}

const BEHIND = /branch is \d+ commit\(s\) behind /u;

/** Pre-push checks that ended in the window: how many failed and where, and how long they waited for a turn. */
export function localChecks(dir, now, window = WINDOW) {
  let names;
  try { names = fs.readdirSync(path.join(dir, 'gate-history')); } catch { return null; }
  // Names start with the time the record was written, so older ones are skipped without being opened.
  const from = new Date(now - window).toISOString().replaceAll(':', '-');
  const runs = [];
  let behind = 0;
  for (const name of names.filter((n) => n.endsWith('.json') && n >= from)) {
    let record;
    try { record = JSON.parse(fs.readFileSync(path.join(dir, 'gate-history', name), 'utf8')); } catch { continue; }
    if (record.verdict === 'running' || !Number.isFinite(record.secs) || !Array.isArray(record.steps)) continue;
    // `failing` names only the first failed step, and a full run goes on after step 1. So a branch that was behind develop is set apart only
    // when nothing else failed; otherwise the run counts, under the first other step that failed.
    let step = record.verdict === 'fail' ? String(record.failing?.step ?? 'unknown') : null;
    if (step === '1' && BEHIND.test([record.failing.tail].flat().join('\n'))) {
      const other = record.steps.find((s) => s.status === 'failed' && String(s.id) !== '1');
      if (!other) { behind++; continue; }
      step = String(other.id);
    }
    let waited = 0;
    for (const step of record.steps) {
      if (!step.logFile || !(step.secs > 20)) continue;
      try { waited += Math.min(step.secs, waitedSecs(fs.readFileSync(path.join(dir, 'gate-logs', path.win32.basename(step.logFile)), 'utf8'))); } catch { /* log already cleaned up */ }
    }
    runs.push({ secs: record.secs, waited, failed: step });
  }
  const steps = {};
  for (const { failed } of runs) if (failed) steps[failed] = (steps[failed] ?? 0) + 1;
  const total = runs.reduce((sum, r) => sum + r.secs, 0);
  return { runs: runs.length, behind, failed: runs.filter((r) => r.failed).length, medianSecs: median(runs.map((r) => r.secs)), medianWait: median(runs.map((r) => r.waited)),
    longestWait: Math.max(0, ...runs.map((r) => r.waited)), waitShare: total ? runs.reduce((sum, r) => sum + r.waited, 0) / total : 0,
    steps: Object.entries(steps).toSorted((a, b) => b[1] - a[1]) };
}

/** Average load over the last hour, from the resource guard's five-minute samples. */
export function machineLoad(dir, now) {
  try {
    const rows = fs.readFileSync(path.join(dir, 'resource', 'samples.csv'), 'utf8').trim().split(/\r?\n/u);
    const head = rows[0].split(','), at = (row, key) => row[head.indexOf(key)];
    // The guard writes UTC without saying so; Date.parse would read it as this PC's own time.
    const recent = rows.slice(-14).map((r) => r.split(',')).filter((r) => { const age = now - Date.parse(`${at(r, 'ts').replace(/Z$/u, '')}Z`); return age >= -MINUTE && age <= HOUR; });
    const cpu = recent.map((r) => Number(at(r, 'cpu'))), ram = recent.map((r) => Number(at(r, 'freeRamGB')));
    if (!recent.length || [...cpu, ...ram].some((n) => !Number.isFinite(n))) return null;
    return { cpu: Math.round(cpu.reduce((a, b) => a + b, 0) / cpu.length), ram: Math.min(...ram) };
  } catch { return null; }
}

// Pull requests registered for the merge without AI (watchdog/merge-when-green.mjs), as "<number>-<first 9 of the commit>".
function registeredMerges(dir) {
  // A merge that somebody stopped, or that was replaced, merges nothing.
  const ended = (name) => {
    const packet = path.join(dir, 'packets', `merge-${name}`);
    if (fs.existsSync(path.join(packet, 'stop'))) return true;
    try { return Boolean(JSON.parse(fs.readFileSync(path.join(packet, 'progress.json'), 'utf8')).supersededAt); } catch { return false; }
  };
  try { return new Set(fs.readdirSync(path.join(dir, 'merge-when-green')).filter((name) => !ended(name)).map((name) => name.replace(/^pr-/u, ''))); } catch (error) { return error.code === 'ENOENT' ? new Set() : null; }
}

/** Open pull requests to develop that wait for somebody: red, in conflict with develop, green with nobody merging them, or no change for a day. */
export function stuckPulls(pulls, now, registered = null) {
  if (!Array.isArray(pulls)) return null;
  const red = [], idle = [], conflict = [], ready = [];
  for (const p of pulls.filter((x) => x.baseRefName === 'develop' && !x.isDraft)) {
    const checks = (p.statusCheckRollup ?? []).filter((c) => c.name === 'fast-build');
    const last = checks.toSorted((a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt))[0];
    if (last && checks.every((c) => c.status === 'COMPLETED') && RED.has(lower(last.conclusion))) red.push(p.number);
    else if (p.mergeable === 'CONFLICTING') conflict.push(p.number);
    else if (registered && p.mergeable === 'MERGEABLE' && last && checks.every((c) => lower(c.conclusion) === 'success') && p.headRefOid &&
      !registered.has(`${p.number}-${p.headRefOid.slice(0, 9)}`) && now - Date.parse(p.updatedAt) > LIMITS.readyMs) ready.push(p.number);
    else if (now - Date.parse(p.updatedAt) > LIMITS.idleMs) idle.push(p.number);
  }
  return { red, conflict, ready, idle };
}

// Releases that stand still or wait for a person, whatever their id looks like (watchdog/lib/release-stall.mjs, release-resume.mjs).
const RELEASE_CLASSES = new Set(['release-stalled', 'release-needs-person']);

/** The one thing that holds delivery back most, in this fixed order: a broken develop stops everybody, a stopped release stops shipping. */
export function bottleneck({ develop, slot, packets, load, checks, hosted, stuck }) {
  if (develop.state === 'broken') return { key: 'develop', text: 'develop is broken. Nothing else should be merged before it is fixed.' };
  if (packets?.length) return { key: 'release', text: `a release step stopped: ${packets[0]}.` };
  if (slot?.failed) return { key: 'release', text: `the last release slot failed: ${slot.reason}` };
  if (load && (load.cpu >= LIMITS.cpuPct || load.ram < LIMITS.freeRamGB)) return { key: 'pc', text: `this PC is full (CPU ${load.cpu}% on average, lowest free memory ${load.ram} GB in the last hour).` };
  if (checks && checks.runs >= LIMITS.minRuns && checks.failed * 2 > checks.runs) return { key: 'failures', text: `local checks fail: ${checks.failed} of ${checks.runs} in the last 3 hours, most often step ${checks.steps[0][0]}.` };
  if (checks && checks.runs >= LIMITS.minRuns && (checks.medianWait >= LIMITS.waitSecs || checks.waitShare >= LIMITS.waitShare)) return { key: 'queue', text: `local checks wait for each other: ${Math.round(checks.waitShare * 100)}% of their time went on waiting, up to ${mins(checks.longestWait)} in one run.` };
  if (hosted?.count && hosted.longestMs >= LIMITS.queuedMs) return { key: 'hosted', text: `checks on develop wait for a machine: ${hosted.count} waiting, the longest for ${span(hosted.longestMs)}.` };
  if (stuck?.red.length) return { key: 'red', text: `${stuck.red.length} pull request(s) with failed checks wait for a fix.` };
  const missing = [develop.state === 'unknown' && 'develop', !load && 'PC load', !checks && 'local checks', !hosted && 'hosted checks', !stuck && 'pull requests', !packets && 'release steps', !slot && 'release slot'].filter(Boolean);
  return missing.length ? { key: 'unknown', text: `none found, but these could not be read: ${missing.join(', ')}.` } : { key: 'none', text: 'none found.' };
}

export function headline({ dir, slotFile, escalation, runs, pulls, now }) {
  const develop = developState(runs), hosted = hostedQueue(runs, now), checks = localChecks(dir, now), load = machineLoad(dir, now), stuck = stuckPulls(pulls, now, registeredMerges(dir));
  let slot = null;
  try {
    const value = JSON.parse(fs.readFileSync(slotFile, 'utf8').replace(/^\uFEFF/u, ''));
    // Slots run every two hours: an older result says nothing about now.
    if (now - Date.parse(value.at) <= LIMITS.slotMs) slot = { failed: value.outcome === 'failed', outcome: short(value.outcome, 40), at: Date.parse(value.at), reason: short(String(value.reason ?? '').split(/\r?\n/u)[0].replace(/[:\s}]*Node\.js v[\d.]+\s*$/u, '')) };
    // The slot may have stopped on a release that the factory continued afterwards; its file keeps the old words until its next run.
    const went = slot?.failed ? wentOn(readSlot(path.dirname(slotFile)), rcPackets(path.join(dir, 'packets'), path.join(dir, 'jobs')), now) : null;
    if (went) Object.assign(slot, { failed: !went.live, outcome: `${slot.outcome}, but its release went on after that (now ${went.state})`, reason: `its release went on after that and is now ${went.state}, but no slot has run since.` });
  } catch { /* unknown */ }
  const fresh = now - Date.parse(escalation?.generatedAt) <= HOUR && Array.isArray(escalation.open);
  const packets = fresh ? escalation.open.filter((e) => RELEASE_CLASSES.has(e.class) || /(?:^|:)rc-\d/u.test(e.id ?? ''))
    .map((e) => {
      // A standing release puts its cause class first (release-stall.mjs); the reason a reader needs comes after it.
      const reason = RELEASE_CLASSES.has(e.class) ? e.evidence?.find((x) => !/^cause class:/u.test(x)) : null;
      return reason ? short(reason, 160) : short(e.id, 80);
    }) : null;
  const neck = bottleneck({ develop, slot, packets, load, checks, hosted, stuck });
  const lines = [];
  const add = (label, text) => lines.push({ label, text });
  for (const b of develop.broken) add('verified', `DEVELOP IS BROKEN: ${b.name} has failed for ${b.atLeast ? 'at least ' : ''}${span(now - b.since)}, first seen on ${b.sha}. Fix this first: ${b.url}`);
  add(neck.key === 'unknown' ? 'unknown' : 'verified', `Bottleneck: ${neck.text}`);
  if (develop.state !== 'broken') add(develop.state === 'green' ? 'verified' : 'unknown', develop.state === 'green' ? 'Develop is green.' : 'Whether develop is green could not be read.');
  if (!checks) add('unknown', 'Local checks could not be read.');
  else if (!checks.runs) add('verified', 'No local check ran to an end in the last 3 hours.');
  else add('verified', `Local checks, last 3 hours: ${checks.runs} ended, ${checks.failed} failed${checks.steps.length ? ` (${checks.steps.slice(0, 3).map(([s, n]) => `step ${s}: ${n}`).join(', ')})` : ''}. Typical run ${mins(checks.medianSecs)}, of which ${mins(checks.medianWait)} waiting.`);
  if (checks?.behind) add('verified', `Local checks refused only because the branch was behind develop: ${checks.behind}. They are not counted above.`);
  add(load ? 'verified' : 'unknown', load ? `This PC, last hour: CPU ${load.cpu}% on average, lowest free memory ${load.ram} GB.` : 'PC load could not be read.');
  add(slot ? 'verified' : 'unknown', slot ? `Last release slot, ${span(now - slot.at)} ago: ${slot.outcome}.` : 'No release slot result from the last 3 hours.');
  if (stuck?.red.length) add('verified', `Pull requests with failed checks: ${stuck.red.map((n) => `#${n}`).join(', ')}.`);
  if (stuck?.conflict.length) add('verified', `Pull requests in conflict with develop: ${stuck.conflict.map((n) => `#${n}`).join(', ')}.`);
  if (stuck?.ready.length) add('verified', `Pull requests that passed the required check and that nobody is merging: ${stuck.ready.map((n) => `#${n}`).join(', ')}.`);
  if (stuck?.idle.length) add('verified', `Pull requests without any change for a day: ${stuck.idle.map((n) => `#${n}`).join(', ')}.`);
  return { bottleneck: neck, develop: develop.state, lines };
}
