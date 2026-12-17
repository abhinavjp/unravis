import { spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { itemName } from './cli-util.mjs';

const object = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const pullNumber = (value) => Number.isSafeInteger(value) && value > 0;
const sha = (value) => typeof value === 'string' && /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/iu.test(value);
const date = (value) => typeof value === 'string' && Number.isFinite(Date.parse(value));

export function sameRepo(pr) {
  const head = pr.head?.repo?.full_name, base = pr.base?.repo?.full_name;
  return typeof head === 'string' && head.length > 0 && head === base;
}

export function exactMatch(links, pr, github) {
  if (!pullNumber(pr?.number) || links.pr != null && links.pr !== pr.number) return false;
  if (links.pr === pr.number && github?.lookups?.numbers?.[pr.number] === true) return true;
  if (!links.branch || links.branch !== pr.head?.ref) return false;
  const lookup = github?.lookups?.branches?.[links.branch];
  return lookup?.complete === true && Array.isArray(lookup.numbers) &&
    lookup.numbers.length === 1 && lookup.numbers[0] === pr.number;
}

export function verifyDevelopAncestor(mergeSha, { root = process.cwd(), run = (command, args, cwd) =>
  spawnSync(command, args, { cwd, encoding: 'utf8', windowsHide: true, timeout: 10000 }) } = {}) {
  return run('git', ['merge-base', '--is-ancestor', mergeSha, 'refs/remotes/origin/develop'], root)?.status === 0;
}

export function verifiedMerge(state, github, { verifyAncestor = verifyDevelopAncestor } = {}) {
  if (!state?.links || github?.unknown || !Array.isArray(github?.pulls)) return null;
  const matches = github.pulls.filter((pr) => exactMatch(state.links, pr, github));
  if (matches.length !== 1) return null;
  const [pull] = matches;
  const { number: pr, merge_commit_sha: mergeSha, merged_at: mergedAt, base } = pull;
  if (!date(mergedAt) || base?.ref !== 'develop' || !sameRepo(pull) || !sha(mergeSha)) return null;
  try {
    return verifyAncestor(mergeSha) === true ? { pr, mergeSha, mergedAt } : null;
  } catch {
    return null;
  }
}

export function closedFile(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory', 'closed.json');
}

function validEntry([item, entry]) {
  return itemName(item) && object(entry) && pullNumber(entry.pr) && sha(entry.mergeSha) &&
    date(entry.mergedAt) && date(entry.verifiedAt);
}

export function readClosed(file = closedFile()) {
  try {
    const value = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (value?.schema === 1 && object(value.items) && Object.entries(value.items).every(validEntry)) return value;
  } catch { /* Missing or unreadable overlay. */ }
  return { schema: 1, items: {} };
}

export function writeClosed(file, map) {
  const existing = readClosed(file);
  const additions = Object.entries(map.items).filter(([item]) => !Object.hasOwn(existing.items, item));
  if (!additions.length) return existing;
  if (!additions.every(validEntry)) throw new Error('Invalid closed item');
  const value = { schema: 1, items: { ...existing.items, ...Object.fromEntries(additions) } };
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temp, `${JSON.stringify(value, null, 2)}\n`, { flag: 'wx', flush: true });
    fs.renameSync(temp, file);
  } finally {
    fs.rmSync(temp, { force: true });
  }
  return value;
}

export function isDone(state, closed) {
  const items = closed?.items;
  return state?.stage === 'done' || (items != null && Object.hasOwn(items, state?.item) && items[state.item] != null);
}
