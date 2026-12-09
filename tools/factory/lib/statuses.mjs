import { itemName } from './cli-util.mjs';
import { effectiveLevel, isPaused, runCommand } from './control.mjs';

const REPO = 'repos/{owner}/{repo}';
const PREFIX = 'factory/';
const HEARTBEAT = 'factory/conductor';
const STATES = new Set(['error', 'failure', 'pending', 'success']);

const validSha = (sha) => typeof sha === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(sha);
const truncate = (reason) => Array.from(reason).slice(0, 140).join('');
const manualSuffix = ' (hand-recorded)';
const description = (reason, manual) => manual
  ? Array.from(reason).slice(0, 140 - manualSuffix.length).join('') + manualSuffix
  : truncate(reason);
const unknown = (reason) => ({ result: 'unknown', reason });
const refused = (reason) => ({ result: 'refused', reason });

function sameStatus(previous, next) {
  return previous?.state === next.state && (previous.description ?? '') === next.description &&
    (previous.target_url || null) === next.target_url;
}

// The synchronous runner takes command, args and repository root and returns a spawnSync result.
export function createStatuses({ root = process.cwd(), run = runCommand, act = false, env = process.env } = {}) {
  function output(command, args) {
    try {
      const result = run(command, args, root);
      if (!result.error && result.status === 0 && typeof result.stdout === 'string') return result.stdout;
    } catch {
      // Never return command errors or stderr, which may contain credentials.
    }
    return null;
  }

  function getStatuses(sha) {
    if (!validSha(sha)) return refused('invalid SHA');
    const json = output('gh', ['api', `${REPO}/commits/${sha}/statuses?per_page=100`, '--paginate', '--slurp']);
    if (json === null) return unknown('could not read commit statuses');

    try {
      const pages = JSON.parse(json);
      if (!Array.isArray(pages) || pages.length === 0 || !pages.every(Array.isArray)) {
        return unknown('invalid commit status response');
      }
      const latest = new Map();
      // GitHub lists statuses newest first across pages.
      for (const status of pages.flat()) {
        if (typeof status?.context !== 'string') return unknown('invalid commit status response');
        if (!status.context.startsWith(PREFIX) || latest.has(status.context)) continue;
        if (!STATES.has(status.state) || (status.description != null && typeof status.description !== 'string') ||
            (status.target_url != null && typeof status.target_url !== 'string')) {
          return unknown('invalid commit status response');
        }
        latest.set(status.context, status);
      }
      return { result: 'ok', statuses: [...latest.values()] };
    } catch {
      return unknown('invalid commit status response');
    }
  }

  function gateRefusal() {
    if (isPaused(env)) return refused('paused');
    if (effectiveLevel({ root, run }) < 1) return refused('effective autonomy below level 1');
    if (act !== true) return { result: 'dry-run' };
  }

  function publish(sha, next, previous) {
    if (next.context === HEARTBEAT) {
      if (isPaused(env)) next.description = 'paused';
    } else {
      // Check again at the write boundary after the status read or a previous carry.
      const blocked = gateRefusal();
      if (blocked) return blocked;
      if (isPaused(env)) return refused('paused');
    }
    if (sameStatus(previous, next)) return { result: 'unchanged' };

    const args = ['api', `${REPO}/statuses/${sha}`, '--method', 'POST',
      '-f', `context=${next.context}`, '-f', `state=${next.state}`, '-f', `description=${next.description}`];
    if (next.target_url) args.push('-f', `target_url=${next.target_url}`);
    return output('gh', args) === null ? unknown('could not write commit status') : { result: 'written' };
  }

  function setStatus(sha, gate, state, reason = '', url = null, { manual = false } = {}) {
    if (!validSha(sha)) return refused('invalid SHA');
    const name = typeof gate === 'string' && gate.startsWith(PREFIX) ? gate.slice(PREFIX.length) : gate;
    if (!itemName(name) || !STATES.has(state) || typeof reason !== 'string' ||
        (url !== null && typeof url !== 'string') || typeof manual !== 'boolean') return refused('invalid commit status');
    const context = PREFIX + name;
    if (context !== HEARTBEAT) {
      const blocked = gateRefusal();
      if (blocked) return blocked;
    }

    const current = getStatuses(sha);
    if (current.result !== 'ok') return current;
    const next = { context, state, description: description(reason, manual), target_url: url || null };
    return publish(sha, next, current.statuses.find((status) => status.context === context));
  }

  function carryForward(oldSha, newSha) {
    if (!validSha(oldSha) || !validSha(newSha)) return refused('invalid SHA');
    const blocked = gateRefusal();
    if (blocked) return blocked;
    const diff = output('git', ['diff', '--name-only', '-z', '--no-renames', '--no-ext-diff',
      '--ignore-submodules=none', '--no-relative', oldSha, newSha, '--']);
    if (diff === null || (diff !== '' && !diff.endsWith('\0'))) return unknown('could not read changed files');
    const files = diff.split('\0').slice(0, -1);
    if (files.some((file) => file.startsWith('docs/ci/') || file.startsWith('docs/factory/vision/evidence/') ||
        /^\.forge\/[^/]+\/state\.json$/u.test(file) || file === 'tools/factory/autonomy.json')) {
      return refused('changes touch gate or authority files');
    }
    if (!files.every((file) => file.startsWith('docs/') || file.startsWith('.forge/'))) {
      return refused('changes outside docs/ or .forge/');
    }
    if (oldSha === newSha) return { result: 'ok', carried: [] };

    const source = getStatuses(oldSha);
    if (source.result !== 'ok') return source;
    const target = getStatuses(newSha);
    if (target.result !== 'ok') return target;
    const existing = new Set(target.statuses.map((status) => status.context));
    const carried = [];
    for (const status of source.statuses) {
      if (status.context === HEARTBEAT || existing.has(status.context) || !itemName(status.context.slice(PREFIX.length))) continue;
      const next = {
        context: status.context, state: status.state, target_url: status.target_url || null,
        description: status.description?.endsWith(manualSuffix)
          ? description(`carried-from ${oldSha}: ${status.description.slice(0, -manualSuffix.length)}`, true)
          : truncate(`carried-from ${oldSha}: ${status.description ?? ''}`),
      };
      const current = getStatuses(newSha);
      if (current.result !== 'ok') return { ...current, carried };
      if (current.statuses.some((entry) => entry.context === status.context)) continue;
      const outcome = publish(newSha, next);
      if (outcome.result !== 'written') return { ...outcome, carried };
      carried.push(status.context);
    }
    return { result: 'ok', carried };
  }

  return { setStatus, getStatuses, carryForward };
}

export const { setStatus, getStatuses, carryForward } = createStatuses();
