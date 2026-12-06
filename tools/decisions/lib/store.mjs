import fs from 'node:fs';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { itemName, localPath, lstat, parseJson, requireAllowed, requireValid } from '../../factory/lib/cli-util.mjs';
import { recordDecision, readState } from '../../factory/lib/state.mjs';
import { requireRound } from './round.mjs';
import { orderedQuestions, requireAnswers, summarize } from './answers.mjs';

const ROUND_ID = /^R[1-9][0-9]*$/u;

export function requireRoundId(roundId) {
  requireValid(ROUND_ID.test(String(roundId)), `Invalid round id: ${roundId} (expected R1, R2, ...)`);
  return roundId;
}

export function decisionsDir(root, item, { create = false } = {}) {
  requireValid(itemName(item), `Invalid item name: ${item}`);
  requireAllowed(lstat(localPath(root, '.forge', item))?.isDirectory(), `No work item folder .forge/${item}`);
  const dir = localPath(root, '.forge', item, 'decisions');
  if (create) fs.mkdirSync(dir, { recursive: true });
  return dir;
}

export const roundFile = (root, item, roundId) =>
  path.join(decisionsDir(root, item), `${requireRoundId(roundId)}.round.json`);
export const answersFile = (root, item, roundId) =>
  path.join(decisionsDir(root, item), `${requireRoundId(roundId)}.answers.json`);
export const relative = (root, file) => path.relative(root, file).split(path.sep).join('/');

function writeAtomic(file, text) {
  const temp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temp, text, { flag: 'wx' });
    fs.renameSync(temp, file);
  } finally {
    fs.rmSync(temp, { force: true });
  }
}
export const writeJson = (file, value) => writeAtomic(file, JSON.stringify(value, null, 2) + '\n');

export function readRound(root, item, roundId) {
  const file = roundFile(root, item, roundId);
  requireValid(lstat(file)?.isFile(), `No round ${roundId} for ${item}. Run publish first.`);
  const round = parseJson(fs.readFileSync(file, 'utf8'), file);
  requireRound(round);
  return round;
}

export function roundIds(root, item) {
  const dir = decisionsDir(root, item);
  if (!lstat(dir)) return [];
  const ids = fs.readdirSync(dir).map((name) => /^(R[1-9][0-9]*)\.round\.json$/u.exec(name)?.[1]).filter(Boolean);
  return ids.sort((a, b) => Number(a.slice(1)) - Number(b.slice(1)));
}

// Returns { path, roundId, revision, warnings }.
export function publish(root, item, round, { roundId } = {}) {
  requireAllowed(round?.item === undefined || round.item === item, `Round is for item ${round?.item}, not ${item}`);
  const dir = decisionsDir(root, item, { create: true });
  const existing = roundIds(root, item);
  const next = { ...round, item };
  if (roundId === undefined) {
    next.roundId = `R${existing.length ? Number(existing.at(-1).slice(1)) + 1 : 1}`;
    next.revision = 1;
  } else {
    requireAllowed(existing.includes(requireRoundId(roundId)), `Round ${roundId} does not exist for ${item}`);
    const old = readRound(root, item, roundId);
    next.roundId = roundId;
    next.revision = old.revision + 1;
    const keep = path.join(dir, `${roundId}.r${old.revision}.round.json`);
    requireAllowed(!lstat(keep), `Previous revision file already exists: ${keep}`);
    fs.copyFileSync(roundFile(root, item, roundId), keep);
  }
  const warnings = requireRound(next);
  const file = roundFile(root, item, next.roundId);
  writeJson(file, next);
  return { path: file, roundId: next.roundId, revision: next.revision, warnings };
}

const stamp = () => new Date().toISOString().replace(/[-:.]/gu, '');

// The one place answers are stored and routed to the work item. Used by `submit`, the server and `from-chat`.
export function submitAnswers(root, item, answers) {
  requireValid(answers !== null && typeof answers === 'object', 'Answers must be a JSON object');
  const round = readRound(root, item, answers.roundId);
  requireAnswers(answers, round, item);
  readState(root, item);
  const file = answersFile(root, item, round.roundId);
  if (lstat(file)) fs.renameSync(file, file.replace(/\.answers\.json$/u, `.answers.${stamp()}.json`));
  writeJson(file, answers);
  const summary = summarize(answers);
  recordDecision(root, item, relative(root, file), summary);
  return { path: file, summary };
}

// One entry per round: answered/total from the stored answers when they match the latest revision.
export function roundStatus(root, item, roundId) {
  const round = readRound(root, item, roundId);
  const questions = orderedQuestions(round);
  const file = answersFile(root, item, roundId);
  let answers = null;
  if (lstat(file)) answers = parseJson(fs.readFileSync(file, 'utf8'), file);
  const stale = answers !== null && answers.revision !== round.revision;
  const done = new Set(answers && !stale
    ? answers.answers.filter((a) => ['answered', 'custom'].includes(a.status)).map((a) => a.questionId) : []);
  return { item, roundId, revision: round.revision, total: questions.length, answered: done.size,
    stale: stale ? answers.revision : null, unanswered: questions.filter((q) => !done.has(q.id)).map((q) => q.id) };
}

export function itemsWithRounds(root) {
  const forge = localPath(root, '.forge');
  if (!lstat(forge)) return [];
  return fs.readdirSync(forge, { withFileTypes: true })
    .filter((e) => e.isDirectory() && itemName(e.name) && roundIds(root, e.name).length)
    .map((e) => e.name).sort();
}
