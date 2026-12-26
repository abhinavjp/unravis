import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseBacklog } from '../completeness/lib/backlog.mjs';
import { buildQueue, parseDependencies } from './queue.mjs';
import { classify, TIERS } from './lib/priority.mjs';
import { FactoryError, findRoot, parseArgs, parseJson, requireAllowed, requireValid } from './lib/cli-util.mjs';
import * as state from './lib/state.mjs';
import { addEntry, readLedger, reportLedger } from './lib/ledger.mjs';
import { listTasks, logFile, readIndex, resolveLogDir, sanitizeTaskName, tailFile } from './tasklog/lib/tasklog.mjs';
import { readReservations, refuseReserved, release, reserve, reservedIds } from './lib/reservations.mjs';
import { answered, heldElsewhere, onGitHub, readElsewhere } from './lib/elsewhere.mjs';
import { canClaim, checkedOutElsewhere, claim, claimedByOthers, claimsDir, currentBranch, describe, heldIds, readClaims, releaseClaims, tickedIds, withClaims } from './lib/claims.mjs';

// Standalone scripts that own their arguments: `factory queue`, `factory sync`, `factory auto-start`, `factory sweep`.
const scripts = {
  queue: 'queue.mjs',
  sync: 'sync.mjs',
  'auto-start': 'auto-start.mjs',
  sweep: 'sweep/sweep.mjs',
  census: 'census/census.mjs',
  conduct: 'conduct/conduct.mjs',
  report: 'conduct/hourly-report.mjs',
  autonomy: 'conduct/autonomy.mjs',
  plan: 'conduct/conduct.mjs',
  attest: 'attest/attest.mjs',
  dispatch: 'dispatch/dispatch.mjs',
  touch: 'touch/touch.mjs',
  board: 'board/server.mjs',
};
scripts.board = 'board/cli.mjs';

function runScript(command, args, script = scripts[command]) {
  if (command === 'plan') args = ['--plan', ...args];
  const file = fileURLToPath(new URL(script, import.meta.url));
  const result = spawnSync(process.execPath, [file, ...args], { windowsHide: true, stdio: 'inherit' });
  if (result.error) throw new FactoryError(`Cannot run ${script}: ${result.error.message}`);
  process.exitCode = result.status ?? 2;
}

// A missing or broken item is reported by the change itself, which then gives the claim back.
function linksOf(root, item) {
  try { return state.readState(root, item).links; } catch { return null; }
}

// Takes the shared claim for the ids being linked, then runs the change (lib/claims.mjs). A new branch, thread or pull request number
// also reaches the claims the item already has. The item's branch comes from its committed state, which every branch carries after a
// merge, so a second branch must never act for the first one without saying so.
function claimed(root, item, links, current, action) {
  const branch = links.branch ?? current?.branch ?? currentBranch(root);
  const from = links.branch && current ? current.branch ?? currentBranch(root) : undefined;
  let ids = links.backlog ?? [];
  if (ids.length && !links.branch && canClaim(current?.branch) && claimsDir(root)) {
    const here = currentBranch(root);
    requireAllowed(here === current.branch || !canClaim(here), `${item} belongs to ${current.branch}, but this folder is on ${here}. `
      + `Run this in the folder of ${current.branch}, or say whose claim it is with --branch.`);
  }
  let rest = [];
  if (current && (links.branch || links.pr || links.thread)) {
    // auto-start may have claimed more ids for this item than are linked to it.
    const more = readClaims(root).filter((c) => c.item === item && [branch, from].includes(c.branch)).map((c) => c.id);
    rest = [...new Set([...(current.backlog ?? []), ...more])].filter((id) => !ids.includes(id));
  }
  if (rest.length) {
    const others = claimedByOthers(root, rest, { branch, from });
    for (const [id, c] of others) console.error(`note: ${id} is not claimed for ${branch}: ${describe(c)} holds it (factory claim list)`);
    const known = new Map(readClaims(root, { ids: rest }).map((c) => [c.id, c.state]));
    // An id that could not be claimed before (the item was started on develop) is claimed now. A released or ended claim stays so.
    ids = [...ids, ...rest.filter((id) => !others.has(id) && known.get(id) !== 'done' && (known.has(id) || (links.branch && !canClaim(from))))];
    const loose = links.branch && canClaim(branch) && claimsDir(root) ? rest.filter((id) => !others.has(id) && !known.has(id) && !ids.includes(id)) : [];
    if (loose.length) {
      const finished = tickedIds(root); // a finished item needs no claim
      loose.splice(0, loose.length, ...loose.filter((id) => !finished?.has(id)));
    }
    if (loose.length) console.error(`note: ${loose.join(', ')} is not claimed. To claim: factory link ${item} --bl ${loose.join(',')} --branch ${branch}`);
  }
  if (ids.length && !canClaim(branch) && claimsDir(root)) {
    console.error(`note: ${ids.join(', ')} not claimed for other worktrees: ${branch || 'no branch'} belongs to nobody. Pass --branch.`);
  }
  const moving = from && from !== branch ? readClaims(root, { ids }).filter((c) => c.state !== 'done' && c.branch === from).map((c) => c.id) : [];
  const folder = moving.length ? checkedOutElsewhere(root, from) : null;
  requireAllowed(!folder, `${moving.join(', ')} is being built on ${from}, which is checked out in ${folder}. Run this there, or if that work `
    + `was given up: factory claim release --bl ${moving.join(',')} --reason "...", then: factory link ${item} --bl ${moving.join(',')} --branch ${branch}`);
  const result = withClaims(root, ids, { branch, from, item, thread: links.thread ?? current?.thread, pr: links.pr, priorityReason: links.priorityReason }, action);
  if (moving.length) console.error(`note: ${moving.join(', ')} moved from ${from} to ${branch}`);
  return result;
}

// Owner order, 23 Dec 2026: no new claim on everyday work while urgent or Blackbox work is free, unless the reason is given (BL-1269).
// The reason is kept in the claim and shown in the hourly report. Claims this branch already holds are left alone.
function requirePriority(root, ids, branch, reason, movedFrom = null) {
  const file = path.join(root, 'docs', 'BACKLOG.md');
  if (!ids.length || !claimsDir(root) || !fs.existsSync(file)) return undefined;
  const held = new Set(readClaims(root, { ids }).filter((c) => c.state !== 'done' && (c.branch === branch || (movedFrom && c.branch === movedFrom))).map((c) => c.id));
  const text = fs.readFileSync(file, 'utf8');
  const tiers = classify(parseBacklog(text), { text, dependsOn: parseDependencies });
  const low = ids.filter((id) => !held.has(id) && tiers.get(id)?.tier === 3);
  if (!low.length) return undefined;
  const { ready } = buildQueue({ backlogText: text, limit: 1, reserved: heldIds(root, reservedIds(readReservations(root))) });
  const next = ready[0];
  if (!next || next.tier === 3) return undefined;
  requireAllowed(reason?.trim(), `${low.join(', ')} is priority 3 (${TIERS[3].toLowerCase()}), and more urgent work is free. Next: ${next.id}, priority ${next.tier}. `
    + 'See the list with: factory queue. To take it anyway, say why it cannot wait: --reason "..."');
  return reason.trim();
}

// Owner order, 26 Dec 2026: look across every session, developer and handler before work is taken (BL-1397). A new claim on an item that
// another pull request builds or built needs a reason, and so does one made while GitHub cannot be read. Returns the reason to keep.
function requireNobodyElse(root, ids, branch, reason, movedFrom = null) {
  if (!ids.length || !claimsDir(root) || !onGitHub(root)) return undefined;
  const mine = new Set(readClaims(root, { ids }).filter((c) => c.state !== 'done' && (c.branch === branch || (movedFrom && c.branch === movedFrom))).map((c) => c.id));
  const fresh = ids.filter((id) => !mine.has(id));
  if (!fresh.length) return undefined;
  const why = reason?.trim();
  const seen = readElsewhere(root);
  if (!seen) {
    requireAllowed(why, `GitHub could not be read, so nobody knows whether ${fresh.join(', ')} is already being built elsewhere. Try again, or say why it cannot wait: --reason "..."`);
    console.error(`note: ${fresh.join(', ')} taken without looking at GitHub: ${why}`);
    return why;
  }
  const found = fresh.map((id) => [id, heldElsewhere(seen, id, branch)]);
  for (const [id, { notes }] of found) for (const n of notes) console.error(`note: ${id}: ${n}`);
  const held = found.filter(([, f]) => f.holders.length);
  if (!held.length) return undefined;
  const text = held.map(([id, { holders }]) => `${id}: ${holders.map((h) => h.text).join('; ')}`).join('\n');
  requireAllowed(held.every(([, { holders }]) => answered(holders, why)),
    `Already taken or built elsewhere:\n${text}\nRead it first and continue it there. If something is left to build, say what, and name the pull request: --reason "${held[0][1].holders[0].number} left ... open"`);
  console.error(`note: taken anyway (${why}):\n${text}`);
  return why;
}

const commands = {
  init: [[1], { title: 'value' }, ([item], values, root) => state.init(root, item, values.title)],
  start: [[1], { title: 'value', pr: 'value', branch: 'value', thread: 'value', bl: 'value', stage: 'value', executor: 'value', reason: 'value' },
    ([item], values, root) => {
      const links = state.parseLinks(values);
      refuseReserved(root, links?.backlog ?? [], values.executor);
      const priorityReason = requirePriority(root, links.backlog ?? [], links.branch ?? currentBranch(root), values.reason);
      const other = requireNobodyElse(root, links.backlog ?? [], links.branch ?? currentBranch(root), values.reason);
      return claimed(root, item, { ...links, priorityReason: priorityReason ?? other }, null, () => state.init(root, item, values.title, { links, stage: values.stage }));
    }],
  link: [[1], { pr: 'value', branch: 'value', thread: 'value', bl: 'value', executor: 'value', reason: 'value' },
    ([item], values, root) => {
      const links = state.parseLinks(values);
      refuseReserved(root, links?.backlog ?? [], values.executor);
      const old = linksOf(root, item);
      const priorityReason = requirePriority(root, links?.backlog ?? [], links?.branch ?? old?.branch ?? currentBranch(root), values.reason, old ? old.branch ?? currentBranch(root) : null);
      const other = requireNobodyElse(root, links?.backlog ?? [], links?.branch ?? old?.branch ?? currentBranch(root), values.reason, old ? old.branch ?? currentBranch(root) : null);
      return claimed(root, item, { ...links, priorityReason: priorityReason ?? other }, old, () => state.link(root, item, links));
    }],
  gate: [[3], { evidence: 'repeat', rev: 'value', note: 'value', manual: 'flag' }, (args, values, root) => state.gate(root, ...args, values)],
  advance: [[1], {}, ([item], _, root) => state.advance(root, item)],
  skip: [[2], { reason: 'value' }, (args, values, root) => state.skip(root, ...args, values.reason)],
  invalidate: [[1], { from: 'value', reason: 'value' },
    ([item], values, root) => state.invalidate(root, item, values.from, values.reason)],
  handoff: [[1], { summary: 'value', next: 'value' },
    ([item], values, root) => state.handoff(root, item, values.summary, values.next)],
  block: [[2], {}, (args, _, root) => state.block(root, ...args)],
  unblock: [[2], {}, (args, _, root) => state.unblock(root, ...args)],
};

function printJson(value) {
  console.log(JSON.stringify(value, null, 2));
}

function nextText(steps) {
  if (steps.stage === 'done') return `${steps.item} done | nothing left to do`;
  const lines = [`${steps.item} ${steps.stage} | required gates: ${steps.required.join(', ')}`];
  if (steps.gates.length === 0) lines.push('all required gates passed');
  for (const { gate, command } of steps.gates) lines.push(`${gate}: ${command}`);
  lines.push(`then: ${steps.then}`);
  return lines.join('\n');
}

function next(args) {
  const { positionals: [item], values } = parseArgs(args, { json: 'flag' }, [1]);
  const steps = state.nextSteps(state.readState(findRoot(values.root), item));
  if (values.json) printJson(steps);
  else console.log(nextText(steps));
}

function printStatus({ item, stage, unmetGates, openBlockers }) {
  console.log(`${item} ${stage} | unmet gates ${unmetGates} | open blockers ${openBlockers}`);
}

function inspectStates(command, args) {
  const { positionals: [item], values } = parseArgs(args, { json: 'flag' }, [0, 1]);
  const root = findRoot(values.root);
  const items = item === undefined ? state.listItems(root) : [item];
  const states = [];
  const errors = [];
  for (const name of items) {
    try {
      states.push(state.readState(root, name));
    } catch (error) {
      errors.push(error.message);
    }
  }
  if (errors.length) throw new FactoryError(errors.join('\n'));
  if (command === 'validate') {
    if (values.json) printJson({ valid: states.length, items });
    else console.log(`Validated ${states.length} state file(s)`);
  } else if (values.json) {
    printJson(item === undefined ? states.map(state.stateStatus) : states[0]);
  } else {
    states.map(state.stateStatus).forEach(printStatus);
    if (item !== undefined) {
      const [current] = states;
      const unmet = state.unmetGates(current);
      const skipped = Object.entries(current.stages).filter(([, entry]) => entry.status === 'skipped').map(([name]) => name);
      if (skipped.length) console.log(`Skipped stages (not passed): ${skipped.join(', ')}`);
      if (unmet.length) console.log(`Unmet gates: ${unmet.join(', ')}`);
      for (const blocker of current.blockers.filter((entry) => entry.resolvedAt === null)) {
        console.log(`${blocker.id} ${blocker.text}`);
      }
      if (current.handoff) console.log(`${current.handoff.summary}\nNext: ${current.handoff.next}`);
    }
  }
}

function printReport(groups) {
  for (const group of groups) {
    const { harness, model, effort, taskType, n, accepted, firstPassRate, firstPassObserved } = group;
    console.log(`${harness} | model ${model ?? 'unobservable'} | effort ${effort ?? 'unobservable'} | ${taskType}`);
    console.log(`  n ${n}, accepted ${accepted}`);
    console.log(`  first-pass rate ${firstPassRate === null ? 'unobservable' : firstPassRate} (${firstPassObserved} observed)`);
    for (const key of ['retries', 'scopeViolations']) {
      const { sum, observed } = group[key];
      console.log(`  ${key} sum ${sum ?? 'unobservable'} (${observed} observed)`);
    }
    const missing = Object.entries(group.unobservable).map(([metric, count]) => `${metric} ${count}`);
    console.log(`  unobservable counts: ${missing.join(', ')}`);
    for (const key of ['tokens', 'minutes']) {
      const { mean, usable, accepted: total } = group.perAcceptedTask[key];
      console.log(`  mean ${key} per accepted task: ${mean ?? 'unobservable'} (${usable} of ${total} accepted rows usable)`);
    }
    const cost = group.perAcceptedTask.costUsd;
    console.log(`  cost per accepted task: ${cost.mean ?? 'unobservable'} (${cost.usable} of ${cost.accepted} rows have cost)`);
    console.log(`  lane ${group.lane ?? 'unknown'} cost estimate per accepted outcome: ${group.costEstimate.mean ?? 'unknown'} (${group.costEstimate.excluded} rows excluded; ${group.costEstimate.usable} included)`);
    console.log(`  rows without action id: ${group.withoutActionId}`);
  }
}

// `factory reserve list|add|release`: backlog ids held for an executor outside this factory (lib/reservations.mjs).
function reserveCommand(command, args) {
  const { values } = parseArgs(args, { executor: 'value', package: 'value', bl: 'value', days: 'value', reason: 'value' }, [0]);
  const root = findRoot(values.root);
  const items = (values.bl ?? '').split(',').map((id) => id.trim()).filter(Boolean);
  if (command === 'add') {
    reserve(root, { executor: values.executor, pack: values.package, items, days: values.days ? Number(values.days) : 14 });
  } else if (command === 'release') release(root, { pack: values.package, items, reason: values.reason });
  else requireValid(command === 'list', 'Usage: factory reserve list | add --executor E --package P --bl BL-1,BL-2 [--days 14] | release --package P [--bl ids] --reason "why"');
  const today = new Date().toISOString().slice(0, 10);
  for (const r of readReservations(root).reservations.filter((entry) => !entry.releasedAt)) {
    console.log(`${r.package} | ${r.executor} | until ${r.expiresAt}${r.expiresAt < today ? ' (EXPIRED: release it or extend it)' : ''} | ${r.items.join(' ')}`);
  }
}

// `factory claim list|add|release`: who is building what, across every worktree of this PC (lib/claims.mjs).
function claimCommand(command, args) {
  const { values } = parseArgs(args, { bl: 'value', branch: 'value', thread: 'value', pr: 'value', executor: 'value', reason: 'value', json: 'flag' }, [0]);
  const root = findRoot(values.root);
  requireValid(claimsDir(root), 'Run this from the top folder of a git checkout');
  if (command === 'add') {
    const links = state.parseLinks(values);
    requireValid(links.backlog?.length, 'claim add needs --bl');
    refuseReserved(root, links.backlog, values.executor);
    const branch = links.branch ?? currentBranch(root);
    requireValid(canClaim(branch), `claim add needs --branch (${branch || 'no branch'} belongs to nobody)`);
    const priorityReason = requirePriority(root, links.backlog, branch, values.reason);
    const other = requireNobodyElse(root, links.backlog, branch, values.reason);
    claim(root, links.backlog, { branch, thread: links.thread, pr: links.pr, priorityReason: priorityReason ?? other });
  } else if (command === 'release') releaseClaims(root, state.parseLinks({ bl: values.bl }).backlog ?? [], values.reason);
  else requireValid(command === 'list', 'Usage: factory claim list [--json] | add --bl BL-1,BL-2 [--branch B] [--thread T] [--pr N] [--reason "why it cannot wait"] | release --bl BL-1 --reason "why"');
  const claims = readClaims(root);
  if (values.json) return printJson(claims);
  if (!claims.length) console.log('no claims');
  for (const c of claims) console.log(`${c.id} | ${c.state} | ${c.branch === 'HEAD' ? `detached HEAD in ${c.worktree}` : c.branch}${c.branchGone ? ' (branch not found here)' : ''}${c.pr ? ` | pull request ${c.pr}` : ''}${c.thread ? ` | ${c.thread}` : ''} | since ${c.at ?? 'unknown'}`);
}

function ledger(command, args) {
  if (command === 'add') {
    const { values } = parseArgs(args, { json: 'value', file: 'value' }, [0]);
    requireValid((values.json === undefined) !== (values.file === undefined), 'Supply exactly one of --json or --file');
    const root = findRoot(values.root);
    const input = values.json ?? fs.readFileSync(values.file, 'utf8');
    console.log(addEntry(root, parseJson(input, 'Ledger input')));
    return;
  }
  requireValid(command === 'validate' || command === 'report', `Unknown ledger command: ${command ?? '(missing)'}`);
  const { values } = parseArgs(args, { json: 'flag' }, [0]);
  const entries = readLedger(findRoot(values.root));
  if (command === 'validate') {
    if (values.json) printJson({ valid: entries.length });
    else console.log(entries.length ? `Validated ${entries.length} ledger entries` : 'no entries');
  } else if (entries.length === 0) {
    if (values.json) printJson([]);
    else console.log('no entries');
  } else {
    const report = reportLedger(entries);
    if (values.json) printJson(report);
    else printReport(report);
  }
}

const LOGS_USAGE = 'Usage: factory logs [<task>] [--tail N] [--json] [--list] [--log-dir DIR]';
const LOGS_HELP = [
  'Show the output of the unattended factory tasks (scheduled tasks and hooks) from their log files.',
  '',
  LOGS_USAGE,
  '',
  '  <task>         name of one task (omit to list all tasks)',
  '  --tail N       how many last lines (default 40)',
  '  --json         machine-readable output',
  '  --list         list tasks only',
  '  --log-dir DIR  read another log folder (tests)',
  '',
  'Examples:',
  '  factory logs',
  '  factory logs factory-watchdog --tail 20',
  '  factory logs --json',
  '',
  'Logs live in %LOCALAPPDATA%\\Unravis\\factory\\logs.',
].join('\n');

// `factory logs [<task>] [--tail N] [--json] [--list] [--log-dir DIR]`: read-only view of the unattended task logs.
function logs(args) {
  for (const arg of args) {
    if (arg === '--') break;
    if (arg === '--help' || arg === '-h') {
      console.log(LOGS_HELP);
      return;
    }
  }
  let task;
  let values;
  let tail;
  try {
    ({ positionals: [task], values } = parseArgs(args, { tail: 'value', json: 'flag', list: 'flag', 'log-dir': 'value' }, [0, 1]));
    tail = values.tail === undefined ? 40 : Number(values.tail);
    requireValid(Number.isInteger(tail) && tail > 0, '--tail must be a positive integer');
    requireValid(task === undefined || !values.list, '--list does not take a task');
  } catch (error) {
    if (error instanceof FactoryError) throw new FactoryError(`${error.message}\n${LOGS_USAGE}`, error.code);
    throw error;
  }
  const logDir = values['log-dir'] ?? resolveLogDir();
  const index = readIndex(logDir);
  const tasks = listTasks(index);
  if (task === undefined) {
    if (values.json) printJson(index);
    else if (tasks.length === 0) console.log('No factory task logs yet.');
    else {
      for (const { task: name, lastStart, exitCode, durationMs, runs } of tasks) {
        console.log(`${name} | last start ${lastStart ?? 'unknown'} | exit ${exitCode ?? 'unknown'} | ${durationMs ?? '?'} ms | ${runs} run(s)`);
      }
    }
    return;
  }
  let name;
  try {
    name = sanitizeTaskName(task);
  } catch (error) {
    throw new FactoryError(error.message);
  }
  const lines = tailFile(logFile(logDir, name), tail);
  if (lines === null) {
    if (tasks.length === 0) {
      if (values.json) printJson({ task: name, lines: [] });
      else console.log('No factory task logs yet.');
      return;
    }
    throw new FactoryError(`No log for task: ${name}`);
  }
  if (values.json) printJson({ task: name, lines });
  else if (lines.length) console.log(lines.join('\n'));
}

function main(args) {
  const leading = args[0] === '--root' ? args.splice(0, 2)
    : args[0]?.startsWith('--root=') ? args.splice(0, 1) : [];
  const command = args.shift();
  if (command === 'autonomy' && ['pack', 'replay'].includes(args[0])) {
    const subcommand = args.shift();
    return runScript(subcommand, [...leading, ...args], `conduct/${subcommand}.mjs`);
  }
  if (Object.hasOwn(scripts, command)) return runScript(command, [...leading, ...args]);
  if (command === 'reserve') return reserveCommand(args.shift(), [...leading, ...args]);
  if (command === 'claim') return claimCommand(args.shift(), [...leading, ...args]);
  if (command === 'ledger') return ledger(args.shift(), [...leading, ...args]);
  if (command === 'logs') return logs([...leading, ...args]);
  args.unshift(...leading);
  if (command === 'status' || command === 'validate') return inspectStates(command, args);
  if (command === 'next') return next(args);
  requireValid(Object.hasOwn(commands, command), `Unknown command: ${command ?? '(missing)'}`);
  const [count, options, run] = commands[command];
  const { positionals, values } = parseArgs(args, { ...options, json: 'flag' }, count);
  const result = run(positionals, values, findRoot(values.root));
  if (values.json) printJson(result);
  else if (command === 'start') {
    console.log(`started ${result.item} at ${result.stage}`);
    console.log(nextText(state.nextSteps(result)));
  } else {
    const last = result.history.at(-1);
    console.log(`${result.item} ${result.stage} | ${last.event}${command === 'invalidate' ? '' : ` | ${last.detail}`}`);
  }
}

try {
  main(process.argv.slice(2));
} catch (error) {
  console.error(error.message);
  process.exitCode = error instanceof FactoryError ? error.code : 2;
}
