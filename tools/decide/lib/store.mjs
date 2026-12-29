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
import { DONE, requireAnswers } from './answers.mjs';
import { fingerprints } from './render.mjs';
import { requireRound, restsOn, roundFiles, strictProblems } from './round.mjs';
import { createOnce, DecideError, digest, nonempty, readJson, readJsonIf, requireAllowed, requireValid, token, withLock, writeJson } from './util.mjs';

export const PROTOCOL = 1;
export const home = () => path.resolve(process.env.DECIDE_HOME || path.join(os.homedir(), '.decide'));
const dataDir = () => path.join(home(), 'data');
const ID = /^[a-z0-9][a-z0-9-]{0,79}$/u;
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
export const prints = (id, revision = readMeta(id).revision) => readJson(path.join(decisionDir(id), `r${revision}`, 'prints.json'));
export const roundDigest = (round) => digest(round);

export function listDecisions(projectKey) {
  return (projectKey ? [projectKey] : names(dataDir())).flatMap((project) => names(path.join(dataDir(), project))
    .map((id) => readJsonIf(path.join(dataDir(), project, id, 'meta.json'))).filter(Boolean))
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

function saveVersion(dir, round, revision, from) {
  const target = path.join(dir, `r${revision}`), hashes = {};
  for (const file of roundFiles(round)) {
    const source = path.resolve(from, file), real = fs.existsSync(source) && fs.realpathSync(source);
    requireValid(real, `Missing picture or prototype: ${file} (looked in ${from})`);
    requireValid(real.startsWith(fs.realpathSync(from) + path.sep), `Outside the round's folder: ${file}`);
    const to = path.join(target, 'files', file);
    fs.mkdirSync(path.dirname(to), { recursive: true });
    fs.copyFileSync(real, to);
    hashes[file] = digest(fs.readFileSync(to).toString('base64'));
  }
  writeJson(path.join(target, 'prints.json'), fingerprints(round, hashes));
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
  const wrong = strictProblems(next, requireRound(next));
  requireValid(!wrong.length, wrong.map((p) => `${p.path}: ${p.message}`).join('\n'));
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
  const twin = listDecisions(project.key).find((m) => m.status === 'open' && m.title === round.title && !submissionsOf(path.join(dataDir(), project.key, m.id)).length);
  requireAllowed(!twin, `These questions are already open as ${twin?.id}. Use open to show them again, revise to change them, or withdraw first.`, 'already-open');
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
    // Two sets of answers that arrive in the wrong order: the later one already said that it takes this one's place.
    requireAllowed(!submissionsOf(dir).some((s) => s.replaces === envelope.submission), 'Newer answers replaced these before they arrived', 'replaced');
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
      if (first.session && first.session === mine.session) return { ...first, again: true }; // the same session, after an interruption
      throw new DecideError(`Already taken on by ${first.by} at ${first.at}. Do not act on them again; run "approved" before each approved step.`, 1, 'already-received');
    }
    return mine;
  });
}

// ---------- what may be done ----------
const linesOf = (submission) => submission.answers.answers.flatMap((a) => a.ids.map((output) => ({ question: a.questionId, output, status: a.status, text: a.out[output], note: a.note,
  picked: a.status === 'answered' || Boolean(a.perItem[output]) }))); // an item picked in a question that is only partly answered
// A question that is still word for word what the person answered, with everything it rests on, keeps its answer through a new version.
function stillAsked(id, question, from, to) {
  if (from === to) return true;
  const was = prints(id, from), is = prints(id, to), round = readRound(id, to), byId = new Map(round.questions.map((q) => [q.id, q]));
  const same = (name) => was[name] !== undefined && was[name] === is[name] && restsOn(byId.get(name)).every(same);
  return same(question);
}
// The same question asked in another round of this project: by a telling id or by its words.
const sameQuestion = (a, b) => (a.question === b.question && telling(a.question)) || a.title.trim().toLowerCase() === b.title.trim().toLowerCase();

// Is this exact step approved now? Refuses with the reason unless the newest answers say APPROVE for it.
export function approval(id, output, seen = []) {
  const { meta, last, taken } = outcome(id);
  const refuse = (condition, message, reason) => requireAllowed(!condition, `NOT APPROVED: ${message}`, reason);
  refuse(!last, 'no answers yet', 'none');
  refuse(meta.status !== 'open', `the questions were withdrawn. ${meta.reason ?? ''}`, 'closed');
  refuse(!taken, 'answers are waiting that nobody has taken on yet: run "receive" first and read them', 'not-received');
  const line = linesOf(last).find((l) => l.output === output);
  refuse(!line, `no answer line ${output}. Lines: ${linesOf(last).map((l) => l.output).join(', ')}`, 'unknown');
  refuse(!stillAsked(id, line.question, last.revision, meta.revision), 'the question changed after it was answered; wait for the new answers', 'stale');
  refuse(!line.picked || !line.text.startsWith('APPROVE'), line.text, line.status);
  const asked = readRound(id, last.revision).questions.find((q) => q.id === line.question);
  for (const other of listDecisions(meta.project).filter((m) => m.id !== id && m.status === 'open')) {
    const { last: theirs } = outcome(other.id), again = readRound(other.id, theirs?.revision ?? other.revision).questions.find((q) => sameQuestion({ question: q.id, title: q.title }, { question: asked.id, title: asked.title }));
    if (!again) continue;
    refuse(!theirs && other.createdAt > last.storedAt, `asked again in ${other.id}, which has no answer yet`, 'reopened');
    refuse(theirs && theirs.storedAt > last.storedAt, `answered again in ${other.id}: use that answer`, 'superseded');
  }
  const answer = last.answers.answers.find((a) => a.questionId === line.question), chosen = asked.choices.filter((c) => answer.selected.includes(c.id) || answer.perItem[output] === c.id);
  for (const need of chosen.flatMap((c) => c.needs ?? []).filter((n) => !seen.includes(n))) {
    try { approval(id, need, [...seen, output]); } catch (error) { refuse(true, `it also needs ${need}. ${error.message}`, 'needs'); }
  }
  return { decision: id, output, text: line.text, note: line.note, submission: last.submission, at: last.storedAt, via: last.via };
}

export function record(projectKey) {
  return listDecisions(projectKey).flatMap((meta) => {
    const { last, taken } = outcome(meta.id);
    if (!last) return [];
    const round = readRound(meta.id, last.revision), questions = new Map(round.questions.map((q) => [q.id, q]));
    return linesOf(last).map((l) => ({ decision: meta.id, project: meta.project, at: last.storedAt, via: last.via, ...l, title: questions.get(l.question).title,
      rests: restsOn(questions.get(l.question)), checked: questions.get(l.question).basis?.checked ?? [], stale: !stillAsked(meta.id, l.question, last.revision, meta.revision), received: Boolean(taken), withdrawn: meta.status !== 'open' }));
  }).sort((a, b) => a.at.localeCompare(b.at));
}
export const settledAnswers = (projectKey) => record(projectKey).filter((l) => l.status === 'answered' && !l.stale && !l.withdrawn);
// What a new version leaves standing, for whoever changed the questions.
export function keptBy(id) {
  const { meta, last } = outcome(id), round = readRound(id);
  const changed = round.questions.filter((q) => !last || last.revision === meta.revision || !stillAsked(id, q.id, last.revision, meta.revision)).map((q) => q.id);
  return { answered: Boolean(last), changed };
}
export const customAnswers = (submission) => submission.answers.answers.filter((a) => a.status === 'custom').map((a) => a.questionId);
export const openQuestions = (submission) => submission.answers.answers.filter((a) => !DONE.includes(a.status)).map((a) => a.questionId);
