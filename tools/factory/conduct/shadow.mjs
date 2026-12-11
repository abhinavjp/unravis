import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import stages from '../stages.json' with { type: 'json' };

const dayMs = 86400000;
const maxLine = 1024 * 1024;
const maxDay = 32 * 1024 * 1024;
const maxDays = 31;
const zeroHash = '0'.repeat(64);
const lineHash = (bytes) => createHash('sha256').update(bytes).digest('hex');
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const object = (value) => value && typeof value === 'object' && !Array.isArray(value);
const rows = (value) => Array.isArray(value) ? value.filter(object) : [];
const strings = (value, keys) => Object.fromEntries(keys.filter((key) => typeof value[key] === 'string').map((key) => [key, value[key]]));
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
      return { name, state };
    });
    result.push({ item: current.item, from: current.stage, head, gates });
  }
  return { complete: Boolean(complete), items: result };
}

function validRecord(row) {
  if (!object(row) || row.version !== 1 || !validTime(row.timestamp) || !Number.isSafeInteger(row.seq) || row.seq < 1 ||
      typeof row.prev !== 'string' || !/^[a-f0-9]{64}$/u.test(row.prev)) return false;
  if (row.type === 'gap') return typeof row.reason === 'string' && Boolean(row.reason);
  return typeof row.scheduled === 'boolean' && Array.isArray(row.plan) &&
    row.plan.every((action) => object(action) && typeof action.key === 'string' && Boolean(action.key)) &&
    new Set(row.plan.map((action) => action.key)).size === row.plan.length &&
    object(row.opportunities) && typeof row.opportunities.complete === 'boolean' &&
    Array.isArray(row.opportunities.items) && row.opportunities.items.every((move) =>
      object(move) && typeof move.item === 'string' && sha(move.head) &&
      Array.isArray(move.gates) && Array.isArray(stages.requiredGates[move.from]) &&
      move.gates.length === stages.requiredGates[move.from].length &&
      move.gates.every((gate, index) => gate?.name === stages.requiredGates[move.from][index] &&
        ['success', 'failure', 'error', 'pending', 'unknown'].includes(gate.state)));
}

// Stream lines and discard oversized contents while retaining their exact hashes.
function readDay(file) {
  let fd;
  try { fd = fs.openSync(file, 'r'); } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile()) throw new Error('invalid shadow day');
    const buffer = Buffer.alloc(64 * 1024);
    const lines = [];
    let chunks = [], length = 0, hash = createHash('sha256'), bytes;
    const finish = (terminated) => {
      let row = null;
      if (terminated && length <= maxLine) {
        try { row = JSON.parse(Buffer.concat(chunks, length).toString('utf8')); } catch { /* malformed */ }
      }
      const repairedHash = terminated ? null : hash.copy().update('\n').digest('hex');
      lines.push({ row, hash: hash.digest('hex'), terminated, repairedHash });
      chunks = []; length = 0; hash = createHash('sha256');
    };
    while ((bytes = fs.readSync(fd, buffer, 0, buffer.length, null)) > 0) {
      let start = 0;
      while (start < bytes) {
        const end = buffer.indexOf(10, start);
        const terminated = end !== -1 && end < bytes;
        const stop = terminated ? end + 1 : bytes;
        const part = buffer.subarray(start, stop);
        hash.update(part);
        length += part.length;
        if (length <= maxLine) chunks.push(Buffer.from(part));
        else chunks = [];
        if (terminated) finish(true);
        start = stop;
      }
    }
    if (length) finish(false);
    return lines;
  } finally { fs.closeSync(fd); }
}

function readTail(file) {
  try {
    const tail = JSON.parse(fs.readFileSync(file, 'utf8'));
    return Number.isSafeInteger(tail.seq) && tail.seq > 0 && /^[a-f0-9]{64}$/u.test(tail.hash) ? tail : null;
  } catch (error) {
    if (error.code && error.code !== 'ENOENT') throw error;
    return null;
  }
}

function tailMatches(lines, tail) {
  return Boolean(lines?.length && tail && tail.seq === lines.length && tail.hash === lines.at(-1).hash);
}

function priorHash(directory, day) {
  const previous = new Date(Date.parse(`${day}T00:00:00.000Z`) - dayMs).toISOString().slice(0, 10);
  return readDay(path.join(directory, `${previous}.jsonl`))?.at(-1)?.hash ?? zeroHash;
}

// Called once per completed pass under the conductor's existing single-flight lock.
export function recordPass({ plan, facts, timestamp = facts?.generatedAt, scheduled = false }, { directory = shadowDir() } = {}) {
  if (!validTime(timestamp) || !Array.isArray(plan) || typeof scheduled !== 'boolean' ||
      plan.some((entry) => !object(entry) || typeof entry.key !== 'string' || !entry.key) ||
      new Set(plan.map((entry) => entry.key)).size !== plan.length) throw new Error('invalid shadow pass');
  fs.mkdirSync(directory, { recursive: true });
  const day = timestamp.slice(0, 10);
  const file = path.join(directory, `${day}.jsonl`);
  const tailFile = path.join(directory, `${day}.tail`);
  try {
    if (fs.statSync(file).size > maxDay) return { recorded: false, reason: 'day-cap' };
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  const lines = readDay(file);
  const lastPass = lines?.findLast(({ row }) => validRecord(row) && row.type !== 'gap')?.row;
  if (lastPass && timestamp <= lastPass.timestamp) return { recorded: false, reason: 'non-increasing timestamp' };
  const safeTail = !lines?.length ? !fs.existsSync(tailFile) : tailMatches(lines, readTail(tailFile));
  const fd = fs.openSync(file, 'a+', 0o600);
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile()) throw new Error('invalid shadow day');
    let prev = lines?.at(-1)?.hash ?? priorHash(directory, day);
    let repair = '';
    if (stat.size) {
      const last = Buffer.alloc(1);
      fs.readSync(fd, last, 0, 1, stat.size - 1);
      if (last[0] !== 10) {
        repair = '\n';
        prev = lines.at(-1).repairedHash;
      }
    }
    const seq = (lines?.length ?? 0) + 1;
    const filteredPlan = plan.map((action) => ({
      ...strings(action, ['id', 'key', 'kind', 'item']),
      ...(object(action.command) ? { command: strings(action.command, ['type', 'from', 'head']) } : {}),
    }));
    let record = { version: 1, timestamp, scheduled, plan: filteredPlan, opportunities: opportunities(facts), seq, prev };
    let line = `${JSON.stringify(record)}\n`;
    let reason = Buffer.byteLength(line) > maxLine ? 'size-limit'
      : stat.size + Buffer.byteLength(repair) + Buffer.byteLength(line) > maxDay ? 'day-cap' : null;
    if (reason) {
      record = { version: 1, type: 'gap', timestamp, reason, seq, prev };
      line = `${JSON.stringify(record)}\n`;
    }
    if (stat.size + Buffer.byteLength(repair) + Buffer.byteLength(line) > maxDay) {
      return { recorded: false, reason };
    }
    fs.writeFileSync(fd, repair + line);
    // Never replace a mismatched checkpoint and thereby hide a truncated tail.
    if (safeTail) fs.writeFileSync(tailFile, JSON.stringify({ seq, hash: lineHash(Buffer.from(line)) }), { mode: 0o600 });
    return reason ? { recorded: false, reason } : record;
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

// A planned advance has the stable key shape ["<item>","advance","<stage>"].
function plannedAdvanceKey(key) {
  try { const parsed = JSON.parse(key); return Array.isArray(parsed) && parsed[1] === 'advance'; } catch { return false; }
}

// Reality consists of independently observed, timestamped outcomes with evidence.
// An outcome is {at, key, result: 'done'|'wrong'|'owner-invalidation',
// reason?, actor?, evidence, item?, from?, head?, passTimestamp?}. Advance
// outcomes also bind item, stage and head. A later correction must name its
// passTimestamp; otherwise an outcome could refer to a later identical plan.
// A 'wrong' advance is a false advance only for reason 'derivation-error'.
// realityCompleteThrough is supplied only when the source's coverage is known
// complete through that time. An absent history is not evidence of no moves.
export function reportShadow({ directory = shadowDir(), from, to, asOf = to, reality = [], realityCompleteThrough = null,
  cadence = 10 * 60 * 1000, minCoverage = 0.9, matchWindow = dayMs } = {}) {
  if (!validTime(from) || !validTime(to) || !validTime(asOf) || from >= to || asOf < to ||
      Date.parse(to) - Date.parse(from) > maxDays * dayMs || !Array.isArray(reality) || reality.length > 10000 ||
      !Number.isFinite(cadence) || cadence <= 0 || !Number.isFinite(minCoverage) || minCoverage < 0 || minCoverage > 1 ||
      !Number.isFinite(matchWindow) || matchWindow <= 0 ||
      realityCompleteThrough !== null && (!validTime(realityCompleteThrough) || realityCompleteThrough > asOf)) {
    throw new Error('invalid shadow report window or reality');
  }
  const events = new Map();
  const eventIds = new Set();
  for (const event of reality) {
    if (!object(event) || !validTime(event.at) || typeof event.key !== 'string' || !event.key ||
        !['done', 'wrong', 'owner-invalidation'].includes(event.result) ||
        typeof event.evidence !== 'string' || !event.evidence.trim() ||
        event.passTimestamp !== undefined && (!validTime(event.passTimestamp) || event.passTimestamp >= event.at) ||
        event.result === 'wrong' && !['derivation-error', 'wrong-plan'].includes(event.reason)) {
      throw new Error('invalid shadow reality');
    }
    if (event.at > asOf) continue;
    // Duplicate observations of the same outcome are not separate moves.
    const eventId = JSON.stringify([event.at, event.key, event.result, event.item, event.from, event.head]);
    if (event.result === 'done' && eventIds.has(eventId)) continue;
    if (event.result === 'done') eventIds.add(eventId);
    const list = events.get(event.key) ?? [];
    list.push(event);
    events.set(event.key, list);
  }
  for (const list of events.values()) list.sort((a, b) => a.at.localeCompare(b.at));
  const report = { from, to, asOf, realityCompleteThrough, passes: 0, scheduledPasses: 0, correctPlans: 0, wrongPlans: 0,
    falseAdvances: 0, missedObviousMoves: 0, ownerInvalidations: 0, pendingPlans: 0, incompletePasses: 0,
    unknownMatches: 0, malformedLines: { count: 0, lines: [] }, chainBreaks: [], gapDays: [],
    expectedPasses: Math.ceil((Date.parse(to) - Date.parse(from)) / cadence),
    missedPasses: { count: 0, gaps: [] }, gapRecords: 0, advancePlans: 0, rows: [] };
  const seen = new Set();
  const consumed = new Set();
  const occupied = new Set();
  const timestamps = [];
  const days = [];
  const firstDay = Math.floor(Date.parse(from) / dayMs) * dayMs;
  for (let day = firstDay; day < Date.parse(to); day += dayMs) {
    const date = new Date(day).toISOString().slice(0, 10);
    const file = path.join(directory, `${date}.jsonl`);
    const lines = readDay(file);
    const tailFile = path.join(directory, `${date}.tail`);
    const tail = readTail(tailFile);
    days.push({ date, present: Boolean(lines?.length), checkpoint: fs.existsSync(tailFile) });
    if (!lines?.length) continue;
    let prev = priorHash(directory, date);
    let lastTimestamp = '';
    for (const [index, line] of lines.entries()) {
      const pass = line.row;
      const seq = index + 1;
      if (!object(pass) || pass.seq !== seq || pass.prev !== prev) report.chainBreaks.push({ day: date, seq });
      prev = line.hash;
      if (!line.terminated || !validRecord(pass) || pass.timestamp.slice(0, 10) !== date ||
          pass.type !== 'gap' && (seen.has(pass.timestamp) || pass.timestamp <= lastTimestamp)) {
        report.malformedLines.count++;
        if (report.malformedLines.lines.length < 20) report.malformedLines.lines.push({ file, line: seq });
        continue;
      }
      if (pass.type === 'gap') { report.gapRecords++; continue; }
      seen.add(pass.timestamp);
      lastTimestamp = pass.timestamp;
      if (pass.timestamp < from || pass.timestamp >= to) continue;
      timestamps.push(pass.timestamp);
      occupied.add(Math.floor((Date.parse(pass.timestamp) - Date.parse(from)) / cadence));
      const row = { timestamp: pass.timestamp, scheduled: pass.scheduled, correctPlans: 0, wrongPlans: 0,
        falseAdvances: 0, missedObviousMoves: 0, ownerInvalidations: 0, pendingPlans: 0,
        complete: pass.opportunities.complete && realityCompleteThrough === asOf, comparisons: [] };
      const actions = rows(pass.plan);
      for (const action of actions) {
        const advance = action.kind === 'auto' && action.command?.type === 'advance';
        if (advance) report.advancePlans++;
        const matches = (events.get(action.key) ?? []).filter((entry) => entry.at > pass.timestamp &&
          (entry.result !== 'done' || Date.parse(entry.at) - Date.parse(pass.timestamp) <= matchWindow) &&
          (entry.result !== 'done' || !consumed.has(entry)) &&
          (entry.passTimestamp === undefined || entry.passTimestamp === pass.timestamp) &&
          (!advance || sameMove(action, entry)));
        // Only an explicitly pass-bound correction can supersede an outcome.
        const event = matches.find((entry) => entry.result === 'wrong' && entry.passTimestamp === pass.timestamp) ?? matches[0];
        let result = event?.result ?? 'pending';
        if (result === 'done') {
          consumed.add(event);
          if (typeof event.actor !== 'string' || !event.actor.trim() || event.actor.trim().toLowerCase() === 'unknown') {
            report.unknownMatches++;
            result = 'pending';
          }
        }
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
        if (move.gates.some((gate) => gate.state === 'unknown')) row.complete = false;
        if (!move.gates.every((gate) => gate.state === 'success') || actions.some((action) => sameMove(action, move))) continue;
        // Reality carries the planner's stable advance key even when it missed the move.
        const key = JSON.stringify([move.item, 'advance', move.from]);
        const event = (events.get(key) ?? []).find((entry) => entry.at > pass.timestamp &&
          Date.parse(entry.at) - Date.parse(pass.timestamp) <= matchWindow &&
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
    if (!tailMatches(lines, tail)) report.chainBreaks.push({ day: date, seq: lines.length });
  }
  const first = days.findIndex((day) => day.present || day.checkpoint);
  const last = days.findLastIndex((day) => day.present || day.checkpoint);
  report.gapDays = days.filter((day, index) => !day.present &&
    (day.checkpoint || index > first && index < last)).map((day) => day.date);
  report.missedPasses.count = Math.max(0, report.expectedPasses - occupied.size);
  const bounds = [from, ...timestamps, to];
  let gapCount = 0;
  for (let index = 1; index < bounds.length; index++) {
    if (Date.parse(bounds[index]) - Date.parse(bounds[index - 1]) > 2 * cadence) {
      gapCount++;
      if (report.missedPasses.gaps.length < 20) {
        report.missedPasses.gaps.push({ from: bounds[index - 1], to: bounds[index] });
      }
    }
  }
  // steady: the watcher ran without breaks or gaps; says nothing about whether each pass's gate results were known.
  // Gap-free continuity is accepted in place of bucket density for steady; complete keeps requiring density.
  report.coverage = occupied.size / report.expectedPasses;
  const covered = report.coverage >= minCoverage;
  const continuous = gapCount === 0;
  const steadyBase = report.passes > 0 &&
    !report.malformedLines.count && !report.chainBreaks.length && !report.gapDays.length && !report.gapRecords;
  const steadyStrict = steadyBase && covered;
  report.steady = steadyBase && (covered || continuous);
  report.complete = steadyStrict && report.incompletePasses === 0;
  return report;
}

// Compatible with the autonomy verifier's compact per-pass evidence. Never
// turn pending comparisons or unknown coverage into a clean evidence log.
// { steady: true } accepts incomplete rows only for a steady window with no planned advance.
export function compactShadowLog(report, { steady = false } = {}) {
  const allowed = steady && report?.steady === true && report.advancePlans === 0;
  if (!(allowed || report?.complete) || !Array.isArray(report.rows) || !report.rows.length ||
      (!allowed && report.rows.some((row) => !row.complete))) throw new Error('shadow report is incomplete');
  return `${report.rows.map(({ timestamp, scheduled, falseAdvances }) =>
    JSON.stringify({ timestamp, scheduled, falseAdvances })).join('\n')}\n`;
}

export function formatShadowReport(report) {
  return [`Shadow report: ${report.from} to ${report.to} (reality through ${report.asOf})`,
    `Passes: ${report.passes} (scheduled: ${report.scheduledPasses})`,
    `Coverage: ${(report.coverage * 100).toFixed(1)}%`,
    `False advances: ${report.falseAdvances}`, `Missed obvious moves: ${report.missedObviousMoves}`,
    `Wrong plans: ${report.wrongPlans}`, `Correct plans: ${report.correctPlans}`,
    `Owner invalidations: ${report.ownerInvalidations}`, `Pending plans: ${report.pendingPlans}`,
    `Incomplete passes: ${report.incompletePasses}`].join('\n');
}
