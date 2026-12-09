import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import stages from '../stages.json' with { type: 'json' };

const dayMs = 86400000;
const maxLine = 1024 * 1024;
const maxDay = 32 * 1024 * 1024;
const maxDays = 31;
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const object = (value) => value && typeof value === 'object' && !Array.isArray(value);
const rows = (value) => Array.isArray(value) ? value.filter(object) : [];
const validTime = (value) => typeof value === 'string' && Number.isFinite(Date.parse(value)) &&
  new Date(value).toISOString() === value;

export function shadowDir(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory', 'shadow');
}

// Capture the status at the observed head, not the planner's own gate verdict.
// A truncated read, missing head, ambiguous link or missing status stays unknown.
function opportunities(facts) {
  const github = facts?.github?.value ?? facts?.github;
  const git = facts?.git;
  const pulls = rows(github?.pulls).filter((pr) => pr.state === 'open');
  const snapshots = rows(git?.snapshots);
  const base = snapshots.find((entry) => entry.ref === 'origin/develop');
  let complete = Array.isArray(github?.pulls) && !github?.unknown && github?.truncated?.pulls === false &&
    object(base?.items) && !base.error && !git?.headsUnknown;
  const candidates = new Map();
  for (const entry of Object.values(object(base?.items) ? base.items : {})) {
    if (object(entry?.value) && typeof entry.value.item === 'string') candidates.set(entry.value.item, entry.value);
    else complete = false;
  }
  for (const pr of pulls) {
    const snapshot = snapshots.find((entry) => entry.ref === pr.head?.sha);
    if (!sha(pr.head?.sha) || !snapshot || snapshot.error || snapshot.comparison?.unknown || !object(snapshot.items)) {
      complete = false;
      continue;
    }
    for (const entry of Object.values(snapshot.items)) {
      const state = entry?.value;
      if (!object(state) || typeof state.item !== 'string') { complete = false; continue; }
      if (state.links?.pr != null && state.links.pr === pr.number ||
          state.links?.branch && state.links.branch === pr.head?.ref ||
          rows(git?.links).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha)) {
        if (!candidates.has(state.item)) candidates.set(state.item, state);
      }
    }
  }
  const result = [];
  for (const state of candidates.values()) {
    if (!stages.order.includes(state.stage)) {
      if (state.stage !== 'done') complete = false;
      continue;
    }
    const matches = pulls.filter((pr) => state.links?.pr != null ? pr.number === state.links.pr
      : state.links?.branch && state.links.branch === pr.head?.ref ||
        rows(git?.links).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha));
    if (matches.length > 1) { complete = false; continue; }
    if (!matches.length) continue;
    const pr = matches[0], head = pr.head?.sha;
    const snapshot = snapshots.find((entry) => entry.ref === head);
    const observed = snapshot?.items?.[state.item];
    if (!sha(head) || snapshot?.error || snapshot?.comparison?.unknown || !object(observed?.value) ||
        observed.value.item !== state.item ||
        rows(git?.divergences).some((entry) => entry.item === state.item && entry.head === head)) {
      complete = false;
      continue;
    }
    const current = observed.value;
    const required = stages.requiredGates[current.stage];
    if (!Array.isArray(required) || !required.length) { complete = false; continue; }
    const statuses = github?.heads?.[head]?.statuses;
    const readable = github?.truncated?.heads?.[head]?.statuses === false && Array.isArray(statuses);
    const gates = required.map((name) => {
      const status = readable ? statuses.find((entry) => entry?.context === `factory/${name}`) : null;
      const state = ['success', 'failure', 'error', 'pending'].includes(status?.state) ? status.state : 'unknown';
      if (state === 'unknown') complete = false;
      return { name, state, evidence: typeof status?.target_url === 'string' ? status.target_url : null };
    });
    result.push({ item: current.item, from: current.stage, head, gates });
  }
  return { complete: Boolean(complete), items: result };
}

// Called once per completed pass under the conductor's existing single-flight lock.
// The complete plan and independent gate-status observations are append-only.
export function recordPass({ plan, facts, timestamp = facts?.generatedAt, scheduled = false }, { directory = shadowDir() } = {}) {
  if (!validTime(timestamp) || !Array.isArray(plan) || typeof scheduled !== 'boolean' ||
      plan.some((entry) => !object(entry) || typeof entry.key !== 'string' || !entry.key) ||
      new Set(plan.map((entry) => entry.key)).size !== plan.length) throw new Error('invalid shadow pass');
  const record = { version: 1, timestamp, scheduled, plan, opportunities: opportunities(facts) };
  const line = `${JSON.stringify(record)}\n`;
  if (Buffer.byteLength(line) > maxLine) throw new Error('shadow pass exceeds size limit');
  fs.mkdirSync(directory, { recursive: true });
  const file = path.join(directory, `${timestamp.slice(0, 10)}.jsonl`);
  const fd = fs.openSync(file, 'a', 0o600);
  try {
    if (!fs.fstatSync(fd).isFile() || fs.fstatSync(fd).size + Buffer.byteLength(line) > maxDay) throw new Error('shadow day exceeds size limit');
    fs.writeFileSync(fd, line);
  } finally { fs.closeSync(fd); }
  return record;
}

// Stream bounded daily files; a corrupt or partial record is an error, not a
// clean day. No polling and no unbounded read of the accumulated history.
function* readDay(file) {
  let fd;
  try { fd = fs.openSync(file, 'r'); } catch (error) {
    if (error.code === 'ENOENT') return;
    throw error;
  }
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > maxDay) throw new Error('invalid shadow day');
    const buffer = Buffer.alloc(64 * 1024);
    let pending = Buffer.alloc(0), bytes;
    while ((bytes = fs.readSync(fd, buffer, 0, buffer.length, null)) > 0) {
      pending = Buffer.concat([pending, buffer.subarray(0, bytes)]);
      let end;
      while ((end = pending.indexOf(10)) !== -1) {
        if (end > maxLine || end === 0) throw new Error('invalid shadow record');
        const line = pending.subarray(0, end).toString('utf8');
        pending = pending.subarray(end + 1);
        let row;
        try { row = JSON.parse(line); } catch { throw new Error('invalid shadow record'); }
        if (row?.version !== 1 || !validTime(row.timestamp) || typeof row.scheduled !== 'boolean' ||
            !Array.isArray(row.plan) || !object(row.opportunities) || typeof row.opportunities.complete !== 'boolean' ||
            !Array.isArray(row.opportunities.items)) throw new Error('invalid shadow record');
        yield row;
      }
      if (pending.length > maxLine) throw new Error('invalid shadow record');
    }
    if (pending.length) throw new Error('incomplete shadow record');
  } finally { fs.closeSync(fd); }
}

const sameMove = (action, move) => action?.kind === 'auto' && action.item === move.item &&
  action.command?.type === 'advance' && action.command.from === move.from && action.command.head === move.head;

// Extract provable advances from the observer's real state histories. The
// history does not record the actor, so it cannot prove a human move by itself.
// Incomplete, old, or revision-ambiguous records are deliberately left out.
export function realityFromFacts(facts) {
  const events = new Map();
  for (const snapshot of rows(facts?.git?.snapshots)) {
    if (snapshot.error || snapshot.comparison?.unknown || !object(snapshot.items)) continue;
    for (const observed of Object.values(snapshot.items)) {
      const state = observed?.value;
      if (!object(state) || typeof state.item !== 'string' || typeof observed.source !== 'string' || !observed.source) continue;
      for (const entry of rows(state.history)) {
        const required = stages.requiredGates[entry.stage];
        const stage = state.stages?.[entry.stage];
        if (entry.event !== 'advanced' || !validTime(entry.at) || !Array.isArray(required) ||
            stage?.status !== 'passed' || stage.updatedAt !== entry.at || !Array.isArray(stage.gates)) continue;
        const latest = new Map(rows(stage.gates).map((gate) => [gate.name, gate]));
        const gates = required.map((name) => latest.get(name));
        const head = gates[0]?.rev;
        if (!sha(head) || gates.some((gate) => gate?.result !== 'pass' || gate.rev !== head ||
            !Array.isArray(gate.evidence) || !gate.evidence.some((ref) => typeof ref === 'string' && ref.trim()))) continue;
        const key = JSON.stringify([state.item, 'advance', entry.stage]);
        const event = { at: entry.at, key, result: 'done', item: state.item, from: entry.stage, head,
          actor: 'unknown', evidence: observed.source };
        events.set(JSON.stringify([key, entry.at, head]), event);
      }
    }
  }
  return { events: [...events.values()], complete: false };
}

// Reality consists of independently observed, timestamped outcomes with evidence.
// An outcome is {at, key, result: 'done'|'wrong'|'owner-invalidation',
// reason?, actor?, evidence, item?, from?, head?, passTimestamp?}. Advance
// outcomes also bind item, stage and head. A later correction must name its
// passTimestamp; otherwise an outcome could refer to a later identical plan.
// A 'wrong' advance is a false advance only for reason 'derivation-error'.
// realityCompleteThrough is supplied only when the source's coverage is known
// complete through that time. An absent history is not evidence of no moves.
export function reportShadow({ directory = shadowDir(), from, to, asOf = to, reality = [], realityCompleteThrough = null } = {}) {
  if (!validTime(from) || !validTime(to) || !validTime(asOf) || from >= to || asOf < to ||
      Date.parse(to) - Date.parse(from) > maxDays * dayMs || !Array.isArray(reality) || reality.length > 10000 ||
      realityCompleteThrough !== null && (!validTime(realityCompleteThrough) || realityCompleteThrough > asOf)) {
    throw new Error('invalid shadow report window or reality');
  }
  const events = new Map();
  for (const event of reality) {
    if (!object(event) || !validTime(event.at) || typeof event.key !== 'string' || !event.key ||
        !['done', 'wrong', 'owner-invalidation'].includes(event.result) ||
        typeof event.evidence !== 'string' || !event.evidence.trim() ||
        event.passTimestamp !== undefined && (!validTime(event.passTimestamp) || event.passTimestamp >= event.at) ||
        event.result === 'wrong' && !['derivation-error', 'wrong-plan'].includes(event.reason)) {
      throw new Error('invalid shadow reality');
    }
    if (event.at > asOf) continue;
    const list = events.get(event.key) ?? [];
    list.push(event);
    events.set(event.key, list);
  }
  for (const list of events.values()) list.sort((a, b) => a.at.localeCompare(b.at));
  const report = { from, to, asOf, realityCompleteThrough, passes: 0, scheduledPasses: 0, correctPlans: 0, wrongPlans: 0,
    falseAdvances: 0, missedObviousMoves: 0, ownerInvalidations: 0, pendingPlans: 0, incompletePasses: 0, rows: [] };
  const seen = new Set();
  const firstDay = Math.floor(Date.parse(from) / dayMs) * dayMs;
  for (let day = firstDay; day < Date.parse(to); day += dayMs) {
    const date = new Date(day).toISOString().slice(0, 10);
    for (const pass of readDay(path.join(directory, `${date}.jsonl`))) {
      if (pass.timestamp.slice(0, 10) !== date || seen.has(pass.timestamp)) throw new Error('duplicate or misplaced shadow pass');
      seen.add(pass.timestamp);
      if (pass.timestamp < from || pass.timestamp >= to) continue;
      const row = { timestamp: pass.timestamp, scheduled: pass.scheduled, correctPlans: 0, wrongPlans: 0,
        falseAdvances: 0, missedObviousMoves: 0, ownerInvalidations: 0, pendingPlans: 0,
        complete: pass.opportunities.complete && realityCompleteThrough === asOf, comparisons: [] };
      const actions = rows(pass.plan);
      if (actions.length !== pass.plan.length) throw new Error('invalid shadow plan');
      for (const action of actions) {
        if (typeof action.key !== 'string' || !action.key) throw new Error('invalid shadow action');
        const advance = action.kind === 'auto' && action.command?.type === 'advance';
        const matches = (events.get(action.key) ?? []).filter((entry) => entry.at > pass.timestamp &&
          (entry.passTimestamp === undefined || entry.passTimestamp === pass.timestamp) &&
          (!advance || sameMove(action, entry)));
        // Only an explicitly pass-bound correction can supersede an outcome.
        const event = matches.find((entry) => entry.result === 'wrong' && entry.passTimestamp === pass.timestamp) ?? matches[0];
        let result = event?.result ?? 'pending';
        if (result === 'done' && advance && !pass.opportunities.items.some((move) =>
          sameMove(action, move) && Array.isArray(move.gates) && move.gates.length > 0 &&
          move.gates.every((gate) => gate.state === 'success'))) result = 'pending';
        if (result === 'done') row.correctPlans++;
        else if (result === 'wrong') {
          row.wrongPlans++;
          if (advance && event.reason === 'derivation-error') row.falseAdvances++;
        } else if (result === 'owner-invalidation') row.ownerInvalidations++;
        else { row.pendingPlans++; row.complete = false; }
        row.comparisons.push({ key: action.key, result, evidence: event?.evidence ?? null });
      }
      for (const move of pass.opportunities.items) {
        if (!object(move) || typeof move.item !== 'string' || !sha(move.head) ||
            !Array.isArray(move.gates) || !stages.requiredGates[move.from] ||
            move.gates.length !== stages.requiredGates[move.from].length ||
            move.gates.some((gate, index) => gate?.name !== stages.requiredGates[move.from][index] ||
              !['success', 'failure', 'error', 'pending', 'unknown'].includes(gate.state))) throw new Error('invalid shadow opportunity');
        if (move.gates.some((gate) => gate.state === 'unknown')) row.complete = false;
        if (!move.gates.every((gate) => gate.state === 'success') || actions.some((action) => sameMove(action, move))) continue;
        // Reality carries the planner's stable advance key even when it missed the move.
        const key = JSON.stringify([move.item, 'advance', move.from]);
        const event = (events.get(key) ?? []).find((entry) => entry.at > pass.timestamp &&
          (entry.passTimestamp === undefined || entry.passTimestamp === pass.timestamp) &&
          entry.result === 'done' && entry.item === move.item &&
          entry.from === move.from && entry.head === move.head);
        if (event?.actor === 'human') {
          row.missedObviousMoves++;
          row.comparisons.push({ key, result: 'missed-obvious-move', evidence: event.evidence });
        } else if (event && event.actor !== 'factory') row.complete = false;
      }
      report.passes++;
      if (row.scheduled) report.scheduledPasses++;
      for (const key of ['correctPlans', 'wrongPlans', 'falseAdvances', 'missedObviousMoves', 'ownerInvalidations', 'pendingPlans']) report[key] += row[key];
      if (!row.complete) report.incompletePasses++;
      report.rows.push(row);
    }
  }
  report.complete = report.passes > 0 && report.incompletePasses === 0;
  return report;
}

// Compatible with the autonomy verifier's compact per-pass evidence. Never
// turn pending comparisons or unknown coverage into a clean evidence log.
export function compactShadowLog(report) {
  if (!report?.complete || !Array.isArray(report.rows) || !report.rows.length ||
      report.rows.some((row) => !row.complete)) throw new Error('shadow report is incomplete');
  return `${report.rows.map(({ timestamp, scheduled, falseAdvances }) =>
    JSON.stringify({ timestamp, scheduled, falseAdvances })).join('\n')}\n`;
}

export function formatShadowReport(report) {
  return [`Shadow report: ${report.from} to ${report.to} (reality through ${report.asOf})`,
    `Passes: ${report.passes} (scheduled: ${report.scheduledPasses})`,
    `False advances: ${report.falseAdvances}`, `Missed obvious moves: ${report.missedObviousMoves}`,
    `Wrong plans: ${report.wrongPlans}`, `Correct plans: ${report.correctPlans}`,
    `Owner invalidations: ${report.ownerInvalidations}`, `Pending plans: ${report.pendingPlans}`,
    `Incomplete passes: ${report.incompletePasses}`].join('\n');
}
