// Where decisions live: ~/.decide/data/<project>/<decision>/ (or DECIDE_HOME), outside every repository.
//   meta.json                 who asked (tool, session, folder), revision, open or closed
//   r<n>/round.json, files/   each version of the questions, with its pictures
//   draft.json                answers so far, kept by the page
//   submissions/<id>.json     what the person sent, validated, never changed afterwards
//   delivered/<id>.<n>.json   each time a waiting tool was given them
//   received/<id>.json        the one tool that took them on (created once; a second taker is refused)
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { DONE, pickedIn, requireAnswers, summarize } from './answers.mjs';
import { applies, requireRound, restsOn, roundFiles } from './round.mjs';
import { createOnce, DecideError, digest, nonempty, readJson, readJsonIf, requireAllowed, requireValid, token, withLock, writeJson } from './util.mjs';

export const PROTOCOL = 1;
export const home = () => path.resolve(process.env.DECIDE_HOME || path.join(os.homedir(), '.decide'));
const dataDir = () => path.join(home(), 'data');
const ID = /^[a-z0-9][a-z0-9-]{2,79}$/u;
const SUBMISSION = /^[a-z0-9][a-z0-9-]{5,63}$/u;
const slug = (text, max = 32) => String(text).toLowerCase().normalize('NFKD').replace(/[^a-z0-9]+/gu, '-').replace(/^-+|-+$/gu, '').slice(0, max).replace(/-+$/u, '');
const now = () => new Date().toISOString();

// ---------- project ----------
// A project is its git repository (all its worktrees together) or, without git, its folder. .decide.json at its top may
// name it and give it a look: { "project": "...", "theme": {...} }.
export function findProject(cwd = process.cwd()) {
  let dir = fs.realpathSync(cwd), config = null, top = null;
  for (let at = dir; ; at = path.dirname(at)) {
    const file = path.join(at, '.decide.json');
    if (fs.existsSync(file)) { config = readJson(file); top = at; break; }
    if (fs.existsSync(path.join(at, '.git'))) { top = at; break; }
    if (path.dirname(at) === at) break;
  }
  requireValid(config === null || (typeof config === 'object' && !Array.isArray(config)), '.decide.json must hold an object');
  dir = top ?? dir;
  let identity = dir;
  try {
    identity = execFileSync('git', ['rev-parse', '--path-format=absolute', '--git-common-dir'], { cwd: dir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true, timeout: 5000 }).trim() || dir;
  } catch { /* no git here */ }
  const base = path.basename(identity) === '.git' ? path.basename(path.dirname(identity)) : path.basename(dir);
  const name = nonempty(config?.project) ? config.project : base;
  const key = nonempty(config?.project) ? slug(name) : `${slug(name) || 'project'}-${digest(identity.toLowerCase()).slice(0, 6)}`;
  requireValid(ID.test(key), `The project name gives no usable id: ${name}`);
  return { key, name, dir, theme: config?.theme };
}

// ---------- who is asking ----------
const HARNESSES = [
  ['claude-code', 'Claude Code', (e) => e.CLAUDECODE === '1', 'CLAUDE_CODE_SESSION_ID'],
  ['codex', 'Codex', (e) => e.CODEX_THREAD_ID || e.CODEX_SANDBOX || e.CODEX_CI, 'CODEX_THREAD_ID'],
  ['gemini-cli', 'Gemini CLI', (e) => e.GEMINI_CLI],
  ['antigravity', 'Antigravity', (e) => e.ANTIGRAVITY_AGENT],
  ['copilot-cli', 'Copilot', (e) => e.COPILOT_CLI || e.COPILOT_AGENT_SESSION_ID, 'COPILOT_AGENT_SESSION_ID'],
  ['opencode', 'OpenCode', (e) => e.OPENCODE],
  ['cursor', 'Cursor', (e) => e.CURSOR_AGENT],
];
export function whoAsks({ agent, session } = {}, env = process.env) {
  const found = HARNESSES.find(([, , test]) => test(env));
  return { harness: found?.[0] ?? 'unknown', agent: agent ?? env.DECIDE_AGENT ?? found?.[1] ?? 'your AI tool',
    session: session ?? env.DECIDE_SESSION ?? (found && env[found[3]]) ?? null };
}

// ---------- decisions ----------
export function decisionDir(id) {
  requireValid(ID.test(String(id)), `Not a decision id: ${id}`);
  for (const project of names(dataDir())) {
    const dir = path.join(dataDir(), project, id);
    if (fs.existsSync(path.join(dir, 'meta.json'))) return dir;
  }
  throw new DecideError(`No decision ${id} in ${dataDir()}`, 1, 'unknown');
}
const names = (dir) => { try { return fs.readdirSync(dir).filter((n) => !n.startsWith('.')).sort(); } catch (error) { if (['ENOENT', 'ENOTDIR'].includes(error.code)) return []; throw error; } };
const jsonIn = (dir) => names(dir).filter((n) => n.endsWith('.json')).map((n) => readJson(path.join(dir, n)));
export const readMeta = (id) => readJson(path.join(decisionDir(id), 'meta.json'));
export const readRound = (id, revision = readMeta(id).revision) => readJson(path.join(decisionDir(id), `r${revision}`, 'round.json'));
export const filesDir = (id, revision = readMeta(id).revision) => path.join(decisionDir(id), `r${revision}`, 'files');
export const roundDigest = (round) => digest(round);

export function listDecisions(projectKey) {
  return (projectKey ? [projectKey] : names(dataDir())).flatMap((project) => names(path.join(dataDir(), project))
    .map((id) => readJsonIf(path.join(dataDir(), project, id, 'meta.json'))).filter(Boolean))
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

function saveVersion(dir, round, revision, from) {
  const target = path.join(dir, `r${revision}`);
  for (const file of roundFiles(round)) {
    const source = path.resolve(from, file), real = fs.existsSync(source) && fs.realpathSync(source);
    requireValid(real, `Missing picture or prototype: ${file} (looked in ${from})`);
    requireValid(real.startsWith(fs.realpathSync(from) + path.sep), `Outside the round's folder: ${file}`);
    const to = path.join(target, 'files', file);
    fs.mkdirSync(path.dirname(to), { recursive: true });
    fs.copyFileSync(real, to);
  }
  writeJson(path.join(target, 'round.json'), round);
}
// The first line of the printed answers names the decision and its version, so a pasted block can be told from an old one.
const settled = (round, id, revision) => ({ ...round, item: id, roundId: 'R1', revision, storageKey: `decide-${id}`,
  blockHeader: `${(round.blockHeader ?? `DECISIONS: ${round.title}`).replace(/ \[[a-z0-9-]+ v\d+\]$/u, '')} [${id} v${revision}]`,
  build: round.build ?? '', minutes: round.minutes ?? Math.max(1, Math.ceil(round.questions.length * 0.75)) });
// The short form: questions alone are one round.
const complete = (round) => (round && typeof round === 'object' && !Array.isArray(round) && !round.rounds && Array.isArray(round.questions)
  ? { ...round, rounds: [{ id: 'r1', title: round.title ?? 'Questions', questionIds: round.questions.map((q) => q?.id) }] } : round);
export function prepare(round) {
  const full = complete(round);
  requireValid(full && typeof full === 'object' && Array.isArray(full.questions), 'A round needs a title and questions');
  const questions = full.questions.map((q) => (q && !q.ids && ['single', 'multi'].includes(q.kind) ? { ...q, ids: [q.id] } : q));
  const next = settled({ ...full, questions,
    footerLine: full.footerLine ?? 'Only lines that start with APPROVE are approvals, and only for what they say.' }, 'draft-check', 1);
  requireRound(next);
  return next;
}

// A question that the person already settled in this project is not asked again unless the round says what has changed.
const telling = (id) => id.length > 4 && !/^q[-_]?\d+$/iu.test(id); // q1 says nothing about what was asked
export function alreadySettled(round, project) {
  const done = settledAnswers(project.key);
  return round.questions.filter((q) => !q.reopens).flatMap((q) => done.filter((d) => (d.question === q.id && telling(q.id)) || q.title.trim().toLowerCase() === d.title.trim().toLowerCase())
    .slice(-1).map((d) => ({ question: q.id, ...d })));
}

export function create(input, { from, project = findProject(), origin = whoAsks(), id } = {}) {
  const round = prepare(input);
  const repeats = alreadySettled(round, project);
  requireAllowed(!repeats.length, 'Already decided in this project. Use the answer, or add "reopens" to the question and say what has changed:\n'
    + repeats.map((r) => `  ${r.question}: ${r.text} (${r.decision}, ${r.at.slice(0, 10)})`).join('\n'), 'settled');
  const made = id ?? `${now().slice(0, 10).replaceAll('-', '')}-${slug(round.title, 28) || 'round'}-${token(4).toLowerCase().replace(/[^a-z0-9]/gu, '').slice(0, 4).padEnd(4, '0')}`;
  requireValid(ID.test(made), `Not a usable decision id: ${made}`);
  const dir = path.join(dataDir(), project.key, made);
  requireAllowed(!fs.existsSync(dir), `Decision ${made} already exists`);
  if (!round.theme && project.theme) round.theme = project.theme;
  const final = settled(round, made, 1);
  requireRound(final);
  saveVersion(dir, final, 1, from ?? process.cwd());
  const meta = { protocol: PROTOCOL, id: made, title: round.title, project: project.key, projectName: project.name, folder: project.dir, origin,
    revision: 1, digest: roundDigest(final), status: 'open', key: token(), createdAt: now(), updatedAt: now() };
  writeJson(path.join(dir, 'meta.json'), meta);
  return meta;
}

const change = (id, action) => { const dir = decisionDir(id); return withLock(dir, () => action(dir, readJson(path.join(dir, 'meta.json')))); };

export function revise(id, input, { from } = {}) {
  const round = prepare(input);
  return change(id, (dir, meta) => {
    requireAllowed(meta.status === 'open', `${id} is ${meta.status}`);
    const revision = meta.revision + 1, final = settled(round, id, revision);
    if (!final.theme) final.theme = readJson(path.join(dir, `r${meta.revision}`, 'round.json')).theme;
    if (!final.theme) delete final.theme;
    requireRound(final);
    saveVersion(dir, final, revision, from ?? process.cwd());
    const next = { ...meta, revision, title: round.title, digest: roundDigest(final), updatedAt: now() };
    writeJson(path.join(dir, 'meta.json'), next);
    return next;
  });
}

export function close(id, reason) {
  return change(id, (dir, meta) => {
    const next = { ...meta, status: 'withdrawn', reason: reason ?? '', updatedAt: now() };
    writeJson(path.join(dir, 'meta.json'), next);
    return next;
  });
}

// Where the page of this decision lives: this computer (default) or claude.ai.
export const setSurface = (id, surface) => change(id, (dir, meta) => writeJson(path.join(dir, 'meta.json'), { ...meta, surface }));

// ---------- answers ----------
export const submissionsOf = (dir) => jsonIn(path.join(dir, 'submissions')).sort((a, b) => a.number - b.number);
export const receivedOf = (dir, submission) => readJsonIf(path.join(dir, 'received', `${submission}.json`));

export function receiptFor(id, submission) {
  requireValid(SUBMISSION.test(String(submission)), 'Not a submission id');
  const dir = decisionDir(id), kept = readJsonIf(path.join(dir, 'submissions', `${submission}.json`));
  if (!kept) return null;
  const taken = receivedOf(dir, submission);
  return { submission, state: taken ? 'received' : 'stored', at: kept.storedAt, ...(taken && { by: taken.by, receivedAt: taken.at }) };
}

const ENVELOPE = ['protocol', 'decision', 'revision', 'digest', 'submission', 'replaces', 'answers'];
// The one door for answers, whichever way they come. The same submission twice gives the same receipt and stores nothing new.
export function submit(id, envelope, { via = 'page' } = {}) {
  requireValid(envelope && typeof envelope === 'object' && !Array.isArray(envelope), 'Not an answer envelope');
  for (const key of Object.keys(envelope)) requireValid(ENVELOPE.includes(key), `Unknown field: ${key}`);
  requireValid(envelope.protocol === PROTOCOL, `This tool reads protocol ${PROTOCOL}, not ${envelope.protocol}`, 'protocol');
  requireValid(SUBMISSION.test(String(envelope.submission)), 'Not a submission id');
  requireAllowed(envelope.decision === id, `These answers are for ${envelope.decision}, not ${id}`, 'other-decision');
  return change(id, (dir, meta) => {
    const file = path.join(dir, 'submissions', `${envelope.submission}.json`), before = readJsonIf(file);
    if (before) {
      requireAllowed(digest(before.answers.answers) === digest(envelope.answers?.answers), 'This submission id was already used for other answers', 'id-reused');
      return { ...receiptFor(id, envelope.submission), duplicate: true };
    }
    requireAllowed(meta.status === 'open', `These questions were withdrawn. ${meta.reason ?? ''}`.trim(), 'closed');
    requireAllowed(envelope.revision === meta.revision && envelope.digest === meta.digest,
      `These answers are for version ${envelope.revision}; the questions are now at version ${meta.revision}`, 'stale');
    requireAnswers(envelope.answers, readJson(path.join(dir, `r${meta.revision}`, 'round.json')), id);
    const number = submissionsOf(dir).length + 1;
    createOnce(file, { ...envelope, number, via, storedAt: now() });
    return receiptFor(id, envelope.submission);
  });
}

// The newest answers, what became of them, and whether anything waits for the tool that asked.
export function outcome(id) {
  const dir = decisionDir(id), meta = readJson(path.join(dir, 'meta.json'));
  const all = submissionsOf(dir), last = all.at(-1) ?? null;
  const taken = last && receivedOf(dir, last.submission);
  const stale = Boolean(last) && (last.revision !== meta.revision || last.digest !== meta.digest);
  return { meta, dir, last, taken, stale, waiting: Boolean(last) && !taken && !stale };
}

export function noteDelivery(id, submission, who) {
  const dir = path.join(decisionDir(id), 'delivered');
  for (let n = 1; ; n++) if (createOnce(path.join(dir, `${submission}.${n}.json`), { submission, n, ...who, at: now() })) return n;
}

// Taking the answers on. Exactly one caller wins; everyone after it is told who did, so no work is done twice.
export function receive(id, submission, who) {
  return change(id, (dir, meta) => {
    const { last } = outcome(id);
    requireAllowed(last, `No answers yet for ${id}`, 'none');
    const wanted = submission ?? last.submission;
    requireAllowed(readJsonIf(path.join(dir, 'submissions', `${wanted}.json`)), `No submission ${wanted}`, 'unknown');
    requireAllowed(wanted === last.submission, `Newer answers replaced these: use ${last.submission}`, 'replaced');
    requireAllowed(last.revision === meta.revision, 'The questions changed after these answers were sent', 'stale');
    const mine = { submission: wanted, by: who.agent, harness: who.harness, session: who.session, at: now() };
    if (!createOnce(path.join(dir, 'received', `${wanted}.json`), mine)) {
      const first = receivedOf(dir, wanted);
      throw new DecideError(`Already taken on by ${first.by} at ${first.at}. Do not act on them again; run "approved" before each approved step.`, 1, 'already-received');
    }
    return mine;
  });
}

// ---------- what may be done ----------
function lines(submission) {
  return submission.answers.answers.flatMap((a) => a.ids.map((output) => ({ question: a.questionId, output, status: a.status, text: a.out[output], note: a.note })));
}
// Is this exact step approved now? Refuses with the reason unless the newest answers say APPROVE for it.
export function approval(id, output) {
  const { meta, last, taken, stale } = outcome(id);
  const refuse = (condition, message, reason) => requireAllowed(!condition, `NOT APPROVED: ${message}`, reason);
  refuse(!last, 'no answers yet', 'none');
  refuse(meta.status !== 'open', `the questions were withdrawn. ${meta.reason ?? ''}`, 'closed');
  refuse(stale, 'the questions changed after these answers were sent; ask again', 'stale');
  refuse(!taken, 'answers are waiting that nobody has taken on yet: run "receive" first and read them', 'not-received');
  const line = lines(last).find((l) => l.output === output);
  refuse(!line, `no answer line ${output}. Lines: ${lines(last).map((l) => l.output).join(', ')}`, 'unknown');
  refuse(line.status !== 'answered' || !line.text.startsWith('APPROVE'), line.text, line.status);
  const later = settledAnswers(meta.project).filter((d) => d.output === output && d.question === line.question).at(-1);
  refuse(later && later.decision !== id && later.at > last.storedAt, `decided again in ${later?.decision}: ${later?.text}`, 'superseded');
  return { decision: id, output, text: line.text, note: line.note, submission: last.submission, at: last.storedAt, via: last.via };
}

export function record(projectKey) {
  return listDecisions(projectKey).flatMap((meta) => {
    const { last, stale, taken } = outcome(meta.id);
    if (!last) return [];
    const round = readRound(meta.id, last.revision), questions = new Map(round.questions.map((q) => [q.id, q]));
    return lines(last).map((l) => ({ decision: meta.id, project: meta.project, at: last.storedAt, via: last.via, ...l, title: questions.get(l.question).title,
      rests: restsOn(questions.get(l.question)), checked: questions.get(l.question).basis?.checked ?? [], stale, received: Boolean(taken), withdrawn: meta.status !== 'open' }));
  });
}
export const settledAnswers = (projectKey) => record(projectKey).filter((l) => l.status === 'answered' && !l.stale && !l.withdrawn);
export const openQuestions = (submission) => submission.answers.answers.filter((a) => !DONE.includes(a.status)).map((a) => a.questionId);
export { applies, pickedIn, summarize };
