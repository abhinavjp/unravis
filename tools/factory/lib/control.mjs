import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const TRUSTED_REF = 'origin/develop';
const AUTONOMY_FILE = 'tools/factory/autonomy.json';
const LEVEL_PATHS = [
  [],
  ['tools/factory/lib', 'tools/factory/conduct'],
  ['tools/factory/dispatch', 'tools/factory/attest'],
  ['tools/factory/merge'],
];
const MAX_LEVEL = LEVEL_PATHS.length - 1;

export function runCommand(command, args, root, spawn = spawnSync) {
  const env = { ...process.env, GH_PROMPT_DISABLED: '1' };
  for (const key of Object.keys(env)) {
    if (/^GH_(REPO|HOST)$/iu.test(key)) delete env[key];
  }
  return spawn(command, args, {
    cwd: root, encoding: 'utf8', timeout: 30000, maxBuffer: 16 * 1024 * 1024, windowsHide: true, env,
  });
}

/**
 * The owner's per-actor switches for what autonomy level 2 allows (continuity.json "levelTwo"). Level 2 itself is the policy
 * (docs/factory/vision/SPEC.md 2.6); these only narrow it, so replenishment (its own switch) can run at L2 while every other L2
 * actor stays asleep. An absent file or key keeps today's behaviour (on); an unreadable file switches every actor off.
 */
export const LEVEL_TWO_ACTORS = ['claudeRequests', 'implement', 'check', 'verify', 'dispatch', 'merge'];
export function levelTwoSwitches(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  const file = path.join(path.resolve(env.WATCHDOG_STATE_DIR ?? path.join(local, 'Unravis', 'factory')), 'continuity.json');
  let l2 = {};
  try { l2 = JSON.parse(fs.readFileSync(file, 'utf8'))?.levelTwo ?? {}; } catch (error) {
    if (error.code !== 'ENOENT') return Object.fromEntries(LEVEL_TWO_ACTORS.map((name) => [name, false]));
  }
  return Object.fromEntries(LEVEL_TWO_ACTORS.map((name) => [name, l2?.[name] !== false]));
}
export const actorAllowed = (env, actor) => levelTwoSwitches(env)[actor] === true;

export function isPaused(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  try {
    if (!path.isAbsolute(local)) return true;
    fs.lstatSync(path.join(local, 'Unravis', 'factory', 'PAUSE'));
    return true;
  } catch (error) {
    return error.code !== 'ENOENT';
  }
}

function gitOutput(run, root, args) {
  try {
    const result = run('git', args, root);
    if (!result.error && result.status === 0 && typeof result.stdout === 'string') return result.stdout;
  } catch {
    // Unreadable authority grants no permission.
  }
  return null;
}

function trustedJson(run, root, file) {
  try {
    return JSON.parse(gitOutput(run, root, ['show', `${TRUSTED_REF}:${file}`]));
  } catch {
    return null;
  }
}

function validLevel(level) {
  return Number.isInteger(level) && level >= 0 && level <= MAX_LEVEL ? level : 0;
}

export function autonomyLevel({ root = process.cwd(), run = runCommand } = {}) {
  const trusted = validLevel(trustedJson(run, root, AUTONOMY_FILE)?.level);
  if (trusted === 0) return 0;

  // The working file can lower the trusted ceiling immediately.
  try {
    const workingFile = path.join(root, AUTONOMY_FILE);
    if (!fs.lstatSync(workingFile, { throwIfNoEntry: false })) return trusted;
    const working = JSON.parse(fs.readFileSync(workingFile, 'utf8'));
    return Math.min(trusted, validLevel(working?.level));
  } catch {
    return 0;
  }
}

export function effectiveLevel({ root = process.cwd(), run = runCommand } = {}) {
  const requested = autonomyLevel({ root, run });
  if (requested === 0) return 0;

  for (let level = MAX_LEVEL; level >= 1; level--) {
    const evidence = trustedJson(run, root, `docs/factory/vision/evidence/autonomy-l${level}.json`);
    const hashes = evidence?.subject?.treeHash;
    if (!hashes || typeof hashes !== 'object' || Array.isArray(hashes)) continue;

    // The directory entries bind their entire subtrees. The evidence supplies only hashes.
    const paths = LEVEL_PATHS.slice(1, level + 1).flat();
    if (gitOutput(run, root, ['status', '--porcelain', '--untracked-files=all', '--', ...paths]) !== '') continue;
    const valid = paths.every((file) => {
      if (!Object.hasOwn(hashes, file) || typeof hashes[file] !== 'string') return false;
      const hash = gitOutput(run, root, ['rev-parse', `HEAD:${file}`])?.trim();
      return Boolean(hash) && hash === hashes[file];
    });
    if (valid) return Math.min(requested, level);
  }
  return 0;
}
