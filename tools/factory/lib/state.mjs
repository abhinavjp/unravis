import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import {
  exactKeys, itemName, localPath, lstat, nonempty, parseJson, requireAllowed,
  requireValid, utc, withLock,
} from './cli-util.mjs';

const { order, optional, requiredGates } = JSON.parse(fs.readFileSync(new URL('../stages.json', import.meta.url), 'utf8'));
const { enforcedFrom, records } = JSON.parse(fs.readFileSync(new URL('../evidence-cutover.json', import.meta.url), 'utf8'));
const grandfathered = new Set(records);
export const STATE_KEYS = ['schema', 'item', 'title', 'stage', 'stages', 'handoff', 'blockers', 'decisions', 'history'];
const LINK_KEYS = ['pr', 'branch', 'thread', 'backlog'];
export const BACKLOG_ID = /^[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-[A-Z]*[0-9]+[a-z]?$/u;
const STAGE_KEYS = ['status', 'gates', 'updatedAt'];
const CLOSED_BY_KEYS = ['pr', 'mergeSha', 'unmetGates'];
const GATE_KEYS = ['name', 'result', 'evidence', 'rev', 'at', 'note'];
const MANUAL_CUTOVER = '2026-12-09T00:00:00Z';
const ATTESTED_GATES = new Set(['goal-recorded', 'goldfish-review', 'owner-approved', 'spec-complete', 'plan-complete', 'merge-sentinel']);
const HANDOFF_KEYS = ['summary', 'next', 'updatedAt'];
const BLOCKER_KEYS = ['id', 'text', 'since', 'resolvedAt'];
const DECISION_KEYS = ['ref', 'summary'];
const HISTORY_KEYS = ['at', 'event', 'stage', 'detail'];
const RESULTS = ['pass', 'fail', 'uncertain', 'skipped', 'error'];
const SHA = /^[0-9a-f]{4,64}$/iu;
const FULL_SHA = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/iu;
const GATE_RESULT_PREFIX = 'gate-result:';
const GATE_RESULT_REF = /^gate-result:sha256:([0-9a-fA-F]{64})$/u;
export const SYNC_EVIDENCE_DIR = 'sync-evidence';
const stageName = (value) => order.includes(value) || value === 'done';
const ordered = (object, keys) => Object.fromEntries(keys.map((key) => [key, object[key]]));
const orderedGate = (gate) => ordered(gate, Object.hasOwn(gate, 'manual') ? [...GATE_KEYS, 'manual'] : GATE_KEYS);

export function unmetGates(state) {
  if (state.stage === 'done') return [];
  return unmetStageGates(state.stages[state.stage], state.stage);
}

function unmetStageGates(entry, stage) {
  const latest = new Map(entry.gates.map((gate) => [gate.name, gate]));
  return requiredGates[stage].filter((name) => {
    const gate = latest.get(name);
    return gate?.result !== 'pass' || !gate.evidence.some(nonempty);
  });
}

function openBlockers(state) {
  return state.blockers.filter((blocker) => blocker.resolvedAt === null);
}

function validateGate(gate, label) {
  const hasManual = gate !== null && typeof gate === 'object' && Object.hasOwn(gate, 'manual');
  exactKeys(gate, hasManual ? [...GATE_KEYS, 'manual'] : GATE_KEYS, label);
  requireValid(nonempty(gate.name), `${label} has an empty name`);
  requireValid(RESULTS.includes(gate.result), `${label} has an invalid result`);
  requireValid(Array.isArray(gate.evidence) && gate.evidence.every((ref) => typeof ref === 'string'),
    `${label} evidence must be an array of strings`);
  requireValid(gate.rev === null || (typeof gate.rev === 'string' && SHA.test(gate.rev)), `${label} has an invalid Git SHA`);
  requireValid(utc(gate.at), `${label} has an invalid UTC timestamp`);
  requireValid(gate.note === null || typeof gate.note === 'string', `${label} note must be a string or null`);
  requireValid(hasManual ? typeof gate.manual === 'boolean'
    : !ATTESTED_GATES.has(gate.name) || Date.parse(gate.at) < Date.parse(MANUAL_CUTOVER),
  `${label} manual must be a boolean for attested records from 2026-12-09`);
}

export function evidenceEnforced() {
  const from = process.env.FACTORY_EVIDENCE_ENFORCED_FROM ?? enforcedFrom;
  if (from === null) return false;
  requireValid(/^\d{4}-\d\d-\d\d$/u.test(from) && utc(`${from}T00:00:00Z`), 'Evidence enforcement requires an ISO date (YYYY-MM-DD)');
  return new Date().toISOString().slice(0, 10) >= from;
}

function gitDirectory(cwd, ...args) {
  const result = spawnSync('git', ['rev-parse', ...args], { cwd, encoding: 'utf8', windowsHide: true, timeout: 10000 });
  return result.status === 0 ? path.resolve(cwd, result.stdout.trim()) : null;
}

function resolvesEvidence(ref, context) {
  if (!nonempty(ref)) return false;
  const digest = GATE_RESULT_REF.exec(ref)?.[1]?.toLowerCase();
  if (ref.startsWith(GATE_RESULT_PREFIX) && !digest) return false;
  if (context.root === undefined) context.root = gitDirectory(fileURLToPath(new URL('.', import.meta.url)), '--show-toplevel');
  const { root } = context;
  try {
    if (digest) {
      if (!root) return true;
      context.archive ??= gitDirectory(root, '--git-path', `factory/${SYNC_EVIDENCE_DIR}`) ??
        path.join(root, '.git', 'factory', SYNC_EVIDENCE_DIR);
      const file = path.join(context.archive, `${digest}.json`);
      const stat = fs.statSync(file, { throwIfNoEntry: false });
      return !stat || (stat.isFile() && createHash('sha256').update(fs.readFileSync(file)).digest('hex') === digest);
    }

    const segments = ref.split(/[\\/]/u);
    if (!root || path.posix.isAbsolute(ref) || path.win32.isAbsolute(ref) || ref.includes(':') || segments.includes('..')) return false;
    const realRoot = fs.realpathSync(root);
    const file = fs.realpathSync(path.resolve(realRoot, ...segments));
    const relative = path.relative(realRoot, file);
    return relative !== '..' && !relative.startsWith(`..${path.sep}`) && !path.isAbsolute(relative) && fs.statSync(file).isFile();
  } catch {
    return false;
  }
}

function validateGateEvidence(context, item, stage, index, gate, label) {
  if (context.enforced) {
    // Bind the snapshot to the item, stage and position so a copied record cannot reuse its exemption.
    const hash = createHash('sha256').update(JSON.stringify([item, stage, index, orderedGate(gate)])).digest('hex');
    if (grandfathered.has(hash)) return;
    requireValid(gate.evidence.length > 0, `${label} (${gate.name} at ${gate.at}) has no evidence`);
  }
  for (const ref of gate.evidence) {
    if (context.enforced || ref.startsWith(GATE_RESULT_PREFIX)) {
      requireValid(resolvesEvidence(ref, context), `${label} (${gate.name} at ${gate.at}) has unresolved evidence ${JSON.stringify(ref)}`);
    }
  }
}

function validateClosedBy(closedBy, label, stage) {
  exactKeys(closedBy, CLOSED_BY_KEYS, label);
  const { pr, mergeSha, unmetGates } = closedBy;
  requireValid(Number.isSafeInteger(pr) && pr >= 1, `${label} pr must be a positive integer`);
  requireValid(typeof mergeSha === 'string' && FULL_SHA.test(mergeSha), `${label} has an invalid mergeSha`);
  requireValid(Array.isArray(unmetGates) && [...unmetGates].every(nonempty) && new Set(unmetGates).size === unmetGates.length,
    `${label} unmetGates must be an array of unique nonblank gate names`);
  if (stage !== undefined) {
    requireValid(unmetGates.every((gate) => requiredGates[stage].includes(gate)),
      `${label} unmetGates contains a non-required gate for ${stage}`);
  }
}

function validateStage(state, name, index, current, evidence) {
  const entry = state.stages[name];
  const label = `Stage ${name}`;
  const hasClosure = entry !== null && typeof entry === 'object' && Object.hasOwn(entry, 'closedBy');
  exactKeys(entry, hasClosure ? [...STAGE_KEYS, 'closedBy'] : STAGE_KEYS, label);
  const allowed = index < current ? ['passed', 'not-needed', 'skipped']
    : index === current ? ['active'] : ['pending', 'invalidated', 'not-needed'];
  requireValid(allowed.includes(entry.status), `${label} has invalid status ${entry.status} for current stage ${state.stage}`);
  requireValid(entry.status !== 'not-needed' || optional.includes(name), `${label} cannot be skipped`);
  requireValid(utc(entry.updatedAt), `${label} has an invalid UTC timestamp`);
  requireValid(Array.isArray(entry.gates), `${label} gates must be an array`);
  entry.gates.forEach((gate, i) => {
    const gateLabel = `${label} gate ${i + 1}`;
    validateGate(gate, gateLabel);
    validateGateEvidence(evidence, state.item, name, i, gate, gateLabel);
  });
  if (hasClosure) {
    requireValid(entry.status === 'passed', `${label} must be passed to have closedBy`);
    validateClosedBy(entry.closedBy, `${label} closedBy`, name);
    const unmet = unmetStageGates(entry, name);
    const listed = new Set(entry.closedBy.unmetGates);
    requireValid(unmet.length === listed.size && unmet.every((gate) => listed.has(gate)),
      `${label} closedBy unmet gates do not match recorded gates`);
  } else if (entry.status === 'pending' || entry.status === 'invalidated' || entry.status === 'skipped') {
    requireValid(entry.gates.length === 0, `${label} has gate records while ${entry.status}`);
  } else if (entry.status === 'passed') {
    const unmet = unmetStageGates(entry, name);
    requireValid(unmet.length === 0, `${label} is passed with unmet gates: ${unmet.join(', ')}`);
  }
}

function validateLinks(links) {
  exactKeys(links, LINK_KEYS, 'Links');
  requireValid(links.pr === null || (Number.isInteger(links.pr) && links.pr >= 1), 'Links pr must be an integer >= 1 or null');
  for (const key of ['branch', 'thread']) {
    requireValid(links[key] === null || nonempty(links[key]), `Links ${key} must be a nonblank string or null`);
  }
  requireValid(Array.isArray(links.backlog) && links.backlog.every((id) => typeof id === 'string' && BACKLOG_ID.test(id)),
    'Links backlog must be an array of ids like BL-123');
  requireValid(links.backlog.every((id, i) => i === 0 || links.backlog[i - 1] < id),
    'Links backlog must be unique and sorted');
}

export function validateState(state, expectedItem = state?.item, root) {
  exactKeys(state, state !== null && typeof state === 'object' && Object.hasOwn(state, 'links')
    ? [...STATE_KEYS, 'links'] : STATE_KEYS, 'State');
  if (Object.hasOwn(state, 'links')) validateLinks(state.links);
  requireValid(state.schema === 1, 'Invalid state schema version');
  requireValid(itemName(state.item) && state.item === expectedItem, 'Invalid item or item does not match its folder');
  requireValid(nonempty(state.title), 'Title is required');
  requireValid(stageName(state.stage), 'Invalid current stage');
  exactKeys(state.stages, order, 'Stages');
  const current = state.stage === 'done' ? order.length : order.indexOf(state.stage);
  const evidence = { root, enforced: evidenceEnforced() };
  order.forEach((name, index) => validateStage(state, name, index, current, evidence));

  if (state.handoff !== null) {
    exactKeys(state.handoff, HANDOFF_KEYS, 'Handoff');
    const { summary, next, updatedAt } = state.handoff;
    requireValid(nonempty(summary) && nonempty(next) && utc(updatedAt), 'Invalid handoff');
  }
  for (const key of ['blockers', 'decisions', 'history']) {
    requireValid(Array.isArray(state[key]), `${key} must be an array`);
  }
  state.blockers.forEach((blocker, index) => {
    exactKeys(blocker, BLOCKER_KEYS, 'Blocker');
    requireValid(blocker.id === `B${index + 1}`, `Invalid blocker ID: ${blocker.id}`);
    requireValid(nonempty(blocker.text) && utc(blocker.since) &&
      (blocker.resolvedAt === null || utc(blocker.resolvedAt)), `Invalid blocker ${blocker.id}`);
  });
  for (const decision of state.decisions) {
    exactKeys(decision, DECISION_KEYS, 'Decision');
    requireValid(nonempty(decision.ref) && nonempty(decision.summary), 'Invalid decision');
  }
  for (const entry of state.history) {
    exactKeys(entry, HISTORY_KEYS, 'History entry');
    requireValid(utc(entry.at) && nonempty(entry.event) && stageName(entry.stage) &&
      typeof entry.detail === 'string', 'Invalid history entry');
  }
  return state;
}

function stateFile(root, item) {
  requireValid(itemName(item), `Invalid item name: ${item}`);
  return localPath(root, '.forge', item, 'state.json');
}

export function readState(root, item) {
  const file = stateFile(root, item);
  try {
    return validateState(parseJson(fs.readFileSync(file, 'utf8'), 'Invalid JSON'), item, root);
  } catch (error) {
    throw new Error(`${file}: ${error.message}`);
  }
}

export function listItems(root) {
  const forge = localPath(root, '.forge');
  if (!lstat(forge)) return [];
  return fs.readdirSync(forge, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && lstat(path.join(forge, entry.name, 'state.json')))
    .map((entry) => entry.name)
    .sort();
}

export function stateStatus(state) {
  const manual = handRecordedGates(state);
  const summary = { item: state.item, stage: state.stage + (manual.length ? ` | ${manual.map(({ name }) => `${name} (hand-recorded)`).join(', ')}` : ''),
    unmetGates: unmetGates(state).length, openBlockers: openBlockers(state).length };
  // The CLI prints stage directly; keep the machine-readable stage unmodified.
  if (manual.length) Object.defineProperty(summary, 'toJSON', {
    value: () => ({ ...summary, stage: state.stage, handRecorded: manual }),
  });
  return summary;
}

export function handRecordedGates(state) {
  return order.flatMap((stage) => {
    const latest = new Map(state.stages[stage].gates.map((gate) => [gate.name, gate]));
    return [...latest.values()].filter((gate) => gate.manual === true).map(({ name, result }) => ({ stage, name, result }));
  });
}

function writeState(root, file, state) {
  validateState(state, state.item, root);
  const stable = ordered(state, STATE_KEYS);
  if (state.links) stable.links = ordered(state.links, LINK_KEYS);
  stable.stages = ordered(state.stages, order);
  for (const name of order) {
    const stage = ordered(state.stages[name], STAGE_KEYS);
    stage.gates = stage.gates.map(orderedGate);
    if (state.stages[name].closedBy) stage.closedBy = ordered(state.stages[name].closedBy, CLOSED_BY_KEYS);
    stable.stages[name] = stage;
  }
  if (stable.handoff) stable.handoff = ordered(stable.handoff, HANDOFF_KEYS);
  stable.blockers = stable.blockers.map((blocker) => ordered(blocker, BLOCKER_KEYS));
  stable.decisions = stable.decisions.map((decision) => ordered(decision, DECISION_KEYS));
  stable.history = stable.history.map((entry) => ordered(entry, HISTORY_KEYS));
  const temp = `${file}.${randomUUID()}.tmp`;
  const fd = fs.openSync(temp, 'wx');
  try {
    try {
      fs.writeFileSync(fd, JSON.stringify(stable, null, 2) + '\n', 'utf8');
    } finally {
      fs.closeSync(fd);
    }
    fs.renameSync(temp, file);
  } finally {
    fs.rmSync(temp, { force: true });
  }
  return stable;
}

function record(state, at, event, stage, detail) {
  state.history.push({ at, event, stage, detail });
}

const NO_LINKS = { pr: null, branch: null, thread: null, backlog: [] };

// Parse raw option strings into a partial links object; throws exit 2 on bad input.
export function parseLinks({ pr, branch, thread, bl } = {}) {
  const found = {};
  if (pr !== undefined) {
    requireValid(/^[1-9][0-9]*$/u.test(pr) && Number.isSafeInteger(Number(pr)), `Invalid --pr: ${pr}`);
    found.pr = Number(pr);
  }
  for (const [key, value] of [['branch', branch], ['thread', thread]]) {
    if (value === undefined) continue;
    requireValid(nonempty(value), `Invalid --${key}`);
    found[key] = value;
  }
  if (bl !== undefined) {
    const ids = bl.split(',');
    for (const id of ids) requireValid(BACKLOG_ID.test(id), `Invalid --bl id: ${id}`);
    found.backlog = [...new Set(ids)].sort();
  }
  return found;
}

function mergeLinks(base, found) {
  const merged = { ...NO_LINKS, ...base, ...found };
  merged.backlog = [...new Set([...(base?.backlog ?? []), ...(found.backlog ?? [])])].sort();
  return merged;
}

export function init(root, item, title, { links, stage: startStage } = {}) {
  requireValid(nonempty(title), '--title is required');
  const stageOption = startStage ?? order[0];
  requireValid(stageOption === order[0] || stageOption === 'implement', `Unsupported --stage: ${stageOption}`);
  const file = stateFile(root, item);
  requireAllowed(!lstat(file), `State already exists for ${item}`);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  return withLock(file, () => {
    requireAllowed(!lstat(file), `State already exists for ${item}`);
    const at = new Date().toISOString();
    const stage = stageOption;
    const light = stage !== order[0];
    const skipped = light ? ['discover', 'spec', 'plan'] : [];
    const status = (name) => skipped.includes(name) ? 'skipped'
      : light && optional.includes(name) && order.indexOf(name) < order.indexOf(stage) ? 'not-needed'
        : name === stage ? 'active' : 'pending';
    const stages = Object.fromEntries(order.map((name) => [name, { status: status(name), gates: [], updatedAt: at }]));
    const state = { schema: 1, item, title, stage, stages, handoff: null, blockers: [], decisions: [], history: [] };
    if (links) state.links = mergeLinks(null, links);
    record(state, at, 'initialized', order[0], title);
    for (const name of order.slice(0, order.indexOf(stage))) {
      if (skipped.includes(name)) record(state, at, 'skipped', name, `started at ${stage} (light work item)`);
      else record(state, at, 'skipped', name, `not needed: started at ${stage} (light work item)`);
    }
    if (links && Object.keys(links).length) record(state, at, 'linked', stage, JSON.stringify(state.links));
    return writeState(root, file, state);
  });
}

export function link(root, item, found) {
  requireValid(Object.keys(found).length > 0, 'Supply at least one of --pr, --branch, --thread, --bl');
  return mutate(root, item, 'linked', (state) => {
    state.links = mergeLinks(state.links, found);
    return [state.stage, JSON.stringify(state.links)];
  });
}

export function nextSteps(state) {
  if (state.stage === 'done') return { item: state.item, stage: 'done', gates: [], then: null };
  const unmet = unmetGates(state);
  const command = (name) => ATTESTED_GATES.has(name)
    ? 'request an attestation by queuing a dispatcher request for this item, gate and revision, then run node tools/factory/factory.mjs attest <request-id>'
    : `node tools/factory/factory.mjs gate ${state.item} ${name} pass --evidence <path>`;
  return {
    item: state.item, stage: state.stage,
    required: requiredGates[state.stage], gates: unmet.map((name) => ({ gate: name, command: command(name) })),
    then: `node tools/factory/factory.mjs advance ${state.item}`,
  };
}

function mutate(root, item, event, change) {
  const file = stateFile(root, item);
  requireValid(lstat(path.dirname(file))?.isDirectory(), `State not found for ${item}`);
  return withLock(file, () => {
    const state = readState(root, item);
    const at = new Date().toISOString();
    const result = change(state, at);
    // Null is an explicit no-op: existing mutations returning [stage, detail] still write and record history.
    if (result === null) return state;
    const [stage, detail] = result;
    record(state, at, event, stage, detail);
    return writeState(root, file, state);
  });
}

export function recordDecision(root, item, ref, summary) {
  requireValid(nonempty(ref) && nonempty(summary), 'Decision ref and summary are required');
  return mutate(root, item, 'decision recorded', (state) => {
    state.decisions.push({ ref, summary });
    return [state.stage, summary];
  });
}

function setStage(state, name, status, at) {
  Object.assign(state.stages[name], { status, updatedAt: at });
}

function activateNext(state, at) {
  const later = order.slice(order.indexOf(state.stage) + 1);
  state.stage = later.find((name) => state.stages[name].status !== 'not-needed') ?? 'done';
  if (state.stage !== 'done') setStage(state, state.stage, 'active', at);
}

export function gate(root, item, name, result, { evidence = [], rev = null, note = null, manual = false } = {}) {
  return mutate(root, item, 'gate', (state, at) => {
    requireAllowed(state.stage !== 'done', 'No current stage for a gate');
    requireAllowed(!ATTESTED_GATES.has(name) || manual === true,
      `Request an attestation for ${name} by queuing a dispatcher request for this item, gate and revision, then run node tools/factory/factory.mjs attest <request-id>; to record by hand, pass --manual`);
    const entry = { name, result, evidence, rev, at, note, manual };
    validateGate(entry, 'Gate');
    state.stages[state.stage].gates.push(entry);
    state.stages[state.stage].updatedAt = at;
    return [state.stage, `${name}: ${result}${manual ? ' (hand-recorded)' : ''}`];
  });
}

export function advance(root, item) {
  return mutate(root, item, 'advanced', (state, at) => {
    const stage = state.stage;
    requireAllowed(stage !== 'done', 'Work item is already done');
    const unmet = unmetGates(state);
    const blockers = openBlockers(state);
    const reasons = [];
    if (unmet.length) reasons.push(`unmet gates: ${unmet.join(', ')}`);
    if (blockers.length) reasons.push(`open blockers: ${blockers.map(({ id }) => id).join(', ')}`);
    requireAllowed(reasons.length === 0, `Cannot advance ${stage}: ${reasons.join('. ')}`);
    setStage(state, stage, 'passed', at);
    activateNext(state, at);
    return [stage, `Advanced to ${state.stage}`];
  });
}

function verifyDevelopAncestor(root, { mergeSha }) {
  const result = spawnSync('git', ['merge-base', '--is-ancestor', mergeSha, 'refs/remotes/origin/develop'],
    { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 10000 });
  if (result.status === 0) return { merged: true };
  if (result.status === 1) {
    const shallow = spawnSync('git', ['rev-parse', '--is-shallow-repository'],
      { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 10000 });
    if (shallow.status === 0 && shallow.stdout.trim() === 'false') return { merged: false };
  }
  return { merged: null };
}

// Record a verified merge, deriving unmet gates solely from the local stage records.
export function closeOnMerge(root, item, { pr, mergeSha }, { verifyMerge = (value) => verifyDevelopAncestor(root, value) } = {}) {
  validateClosedBy({ pr, mergeSha, unmetGates: [] }, 'Merge record');
  return mutate(root, item, 'closed on merge', (state, at) => {
    requireAllowed(state.links?.pr === pr, `PR ${pr} does not match the linked PR`);
    const recorded = state.stages.merge.closedBy;
    if (state.stage === 'done' && recorded) {
      requireAllowed(recorded.pr === pr && recorded.mergeSha.toLowerCase() === mergeSha.toLowerCase(),
        'Work item is already closed by a different merge');
    }
    let verification;
    try {
      verification = verifyMerge({ pr, mergeSha });
    } catch {
      verification = null;
    }
    requireAllowed(verification?.merged === true,
      verification?.merged === false ? `PR ${pr} is not merged into origin/develop` : `Merge verification unknown for PR ${pr}`);
    if (state.stage === 'done' && recorded) return null;
    for (const name of order) {
      const entry = state.stages[name];
      if (['not-needed', 'skipped'].includes(entry.status) && name !== 'merge') continue;
      const unmet = unmetStageGates(entry, name);
      if (entry.status === 'passed' && name !== 'merge') continue;
      entry.closedBy = { pr, mergeSha, unmetGates: unmet };
      setStage(state, name, 'passed', at);
    }
    state.stage = 'done';
    return ['done', `PR #${pr} merged at ${mergeSha}`];
  });
}

export function skip(root, item, stage, reason) {
  requireValid(order.includes(stage), `Unknown stage: ${stage}`);
  requireValid(nonempty(reason), '--reason is required');
  return mutate(root, item, 'skipped', (state, at) => {
    requireAllowed(optional.includes(stage), `Stage ${stage} is required`);
    requireAllowed(state.stages[stage].status !== 'passed', `Stage ${stage} has already passed`);
    setStage(state, stage, 'not-needed', at);
    if (state.stage === stage) activateNext(state, at);
    return [stage, reason];
  });
}

export function invalidate(root, item, from, reason) {
  requireValid(order.includes(from), `Unknown stage: ${from}`);
  requireValid(nonempty(reason), '--reason is required');
  return mutate(root, item, 'invalidated', (state, at) => {
    const index = order.indexOf(from);
    requireAllowed(order.slice(0, index).every((name) =>
      ['passed', 'not-needed', 'skipped'].includes(state.stages[name].status)), `Cannot invalidate from ${from} with unfinished earlier stages`);
    // Keep the removed records in the history detail, whose shape is a string.
    const archive = { reason, stages: {} };
    for (const name of order.slice(index)) {
      const entry = state.stages[name];
      archive.stages[name] = entry.gates.map(orderedGate);
      if (entry.closedBy) {
        archive.closedBy ??= {};
        archive.closedBy[name] = ordered(entry.closedBy, CLOSED_BY_KEYS);
        delete entry.closedBy;
      }
      entry.gates = [];
      setStage(state, name, name === from ? 'active' : 'invalidated', at);
    }
    state.stage = from;
    return [from, JSON.stringify(archive)];
  });
}

export function handoff(root, item, summary, next) {
  requireValid(nonempty(summary) && nonempty(next), '--summary and --next are required');
  return mutate(root, item, 'handoff', (state, at) => {
    state.handoff = { summary, next, updatedAt: at };
    return [state.stage, summary];
  });
}

export function block(root, item, text) {
  requireValid(nonempty(text), 'Blocker text is required');
  return mutate(root, item, 'blocked', (state, at) => {
    const id = `B${state.blockers.length + 1}`;
    state.blockers.push({ id, text, since: at, resolvedAt: null });
    return [state.stage, id];
  });
}

export function unblock(root, item, id) {
  requireValid(/^B[1-9][0-9]*$/u.test(id), `Invalid blocker ID: ${id}`);
  return mutate(root, item, 'unblocked', (state, at) => {
    const blocker = openBlockers(state).find((entry) => entry.id === id);
    requireAllowed(blocker, `No open blocker ${id}`);
    blocker.resolvedAt = at;
    return [state.stage, id];
  });
}
