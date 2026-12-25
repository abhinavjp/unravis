import { FactoryError, itemName, nonempty, requireAllowed, requireValid, utc } from '../../factory/lib/cli-util.mjs';
import { applies, isObject, questionIds } from './round.mjs';

export const ANSWERS_LIMIT = 1024 * 1024;
export const NOT_ANSWERED = 'NOT ANSWERED (not approved)';
export const NOT_SURE = 'NOT SURE (wants more explanation)';
export const LATER = 'DECIDE LATER (not approved)';
export const NOT_ASKED = 'NOT ASKED (it depends on an earlier answer)';
export const CHECK_AGAIN = 'CHECK AGAIN (an earlier answer changed; not approved)';
export const STATUSES = ['answered', 'custom', 'not-sure', 'unanswered', 'later', 'not-asked', 'check-again'];
// Nothing more to ask the person. 'later' stays open, and none of these but 'answered' can hold an approval.
export const DONE = ['answered', 'custom', 'not-asked'];
// The one text each status without an answer may emit.
const FIXED = { 'not-sure': NOT_SURE, later: LATER, 'not-asked': NOT_ASKED, 'check-again': CHECK_AGAIN };
const ANSWER_KEYS = ['questionId', 'ids', 'status', 'selected', 'perItem', 'exceptions', 'custom', 'note', 'out'];
const TOP_KEYS = ['schema', 'item', 'roundId', 'revision', 'submittedAt', 'buildId', 'answers', 'block'];

const one = (s) => String(s ?? '').replace(/\s+/gu, ' ').trim();
const trunc = (s, n) => {
  const text = one(s);
  return text.length > n ? text.slice(0, n - 1).replace(/\s+$/u, '') + '…' : text;
};
const choiceOf = (q, id) => (q.choices ?? []).find((c) => c.id === id);

// Same text the page puts in the answer block for a chosen option.
function outFor(choice, id) {
  if (choice.outById && choice.outById[id] != null) return String(choice.outById[id]);
  if (choice.out != null) return String(choice.out);
  return String(choice.label ?? '');
}

function lineText(q, a, id, first) {
  if (FIXED[a.status]) return FIXED[a.status];
  if (a.status === 'custom') return id === first ? 'CUSTOM - ' + one(a.custom) : 'CUSTOM - same as ' + first;
  if (q.kind === 'perItem') {
    const choice = choiceOf(q, a.perItem[id]);
    return choice ? outFor(choice, id) : NOT_ANSWERED;
  }
  if (a.status !== 'answered') return NOT_ANSWERED;
  if (q.kind === 'multi') {
    return q.choices.filter((c) => a.selected.includes(c.id)).map((c) => outFor(c, id)).join(', ');
  }
  const choice = choiceOf(q, a.selected[0]);
  if (q.kind === 'bulk') {
    if (choice.bulk === 'none' || (choice.bulk === 'except' && a.exceptions[id])) return 'NOT APPROVED (discuss)';
    return choice.out != null ? outFor(choice, id) : 'APPROVE';
  }
  return outFor(choice, id);
}

// fields: status, selected, perItem, exceptions, custom, note (all optional).
export function buildAnswer(q, fields = {}) {
  const a = { status: 'unanswered', selected: [], perItem: {}, exceptions: {}, custom: '', note: '', ...fields };
  a.note = one(a.note);
  a.custom = one(a.custom);
  const ids = questionIds(q);
  const out = {};
  for (const id of ids) out[id] = lineText(q, a, id, ids[0]) + (id === ids[0] && a.note ? ` (note: ${one(a.note)})` : '');
  return { questionId: q.id, ids, status: a.status, selected: a.selected, perItem: a.perItem,
    exceptions: a.exceptions, custom: a.custom, note: a.note, out };
}

export function orderedQuestions(round) {
  const byId = new Map(round.questions.map((q) => [q.id, q]));
  return round.rounds.flatMap((r) => r.questionIds.map((id) => byId.get(id)).filter(Boolean));
}

export function blockText(round, answers) {
  const emitted = {};
  for (const a of answers) Object.assign(emitted, a.out);
  const ids = [...(round.idOrder ?? [])];
  for (const id of Object.keys(emitted)) if (!ids.includes(id)) ids.push(id);
  const lines = [round.blockHeader ?? '', ...ids.map((id) => `${id}: ${emitted[id] ?? NOT_ANSWERED}`)];
  if (round.footerLine) lines.push('', round.footerLine);
  return lines.join('\n');
}

export const pickedIn = (byQuestion) => (id) => (byQuestion[id]?.status === 'answered' ? byQuestion[id].selected ?? [] : []);

// byQuestion: { questionId: fields } for the questions that were answered; the rest stay unanswered.
export function makeAnswers(round, byQuestion = {}, submittedAt = new Date().toISOString()) {
  const answers = orderedQuestions(round).map((q) => buildAnswer(q, applies(round, q, pickedIn(byQuestion)) ? byQuestion[q.id] : { status: 'not-asked' }));
  return { schema: 1, item: round.item, roundId: round.roundId, revision: round.revision, submittedAt,
    buildId: round.build, answers, block: blockText(round, answers) };
}

export function summarize(answers) {
  const count = (...names) => answers.answers.filter((a) => names.includes(a.status)).length;
  const extra = [['later', 'to decide later'], ['check-again', 'to check again'], ['not-asked', 'not needed']]
    .filter(([name]) => count(name)).map(([name, words]) => `, ${count(name)} ${words}`).join('');
  return `${count('answered', 'custom')} answered, ${count('not-sure')} not-sure, ${count('unanswered')} unanswered${extra}`;
}

// Refuses (exit 1) when the answers belong to another item, round or revision.
export function checkTarget(answers, round, item) {
  requireValid(isObject(answers), 'Answers must be a JSON object');
  requireAllowed(answers.item === item && round.item === item, `Answers are for item ${answers.item}, not ${item}`);
  requireAllowed(answers.roundId === round.roundId, `Answers are for round ${answers.roundId}, not ${round.roundId}`);
  requireAllowed(answers.revision === round.revision,
    `Answers are for revision ${answers.revision} but the latest ${round.roundId} is revision ${round.revision}. Answer the latest page again.`);
}

const startsWith = (out, prefix) => Object.values(out).every((text) => typeof text === 'string' && text.startsWith(prefix));
const sameList = (a, b) => Array.isArray(a) && a.length === b.length && a.every((v, i) => v === b[i]);

function checkSelection(q, a, path, add) {
  const choiceIds = new Set((q.choices ?? []).map((c) => c.id));
  const itemIds = new Set((q.items ?? []).map((it) => it.id));
  const perItemKind = q.kind === 'perItem';
  if (!Array.isArray(a.selected) || !a.selected.every((id) => choiceIds.has(id)) || new Set(a.selected).size !== a.selected.length) {
    return add(`${path}.selected`, 'must list distinct existing choice ids');
  }
  if (!isObject(a.perItem) || !Object.entries(a.perItem).every(([k, v]) => itemIds.has(k) && choiceIds.has(v))) {
    return add(`${path}.perItem`, 'must map existing item ids to existing choice ids');
  }
  if (!isObject(a.exceptions) || !Object.entries(a.exceptions).every(([k, v]) => itemIds.has(k) && v === true)) {
    return add(`${path}.exceptions`, 'must map existing item ids to true');
  }
  const n = a.selected.length, per = Object.keys(a.perItem).length;
  if (perItemKind && n) add(`${path}.selected`, 'must be empty for perItem questions');
  if (!perItemKind && per) add(`${path}.perItem`, 'is only for perItem questions');
  if (Object.keys(a.exceptions).length && !(q.kind === 'bulk' && choiceOf(q, a.selected[0])?.bulk === 'except')) {
    add(`${path}.exceptions`, 'only allowed when the selected bulk choice is "except"');
  }
  if (a.status === 'answered') {
    const ok = perItemKind ? per === q.items.length : q.kind === 'multi' ? n >= 1 : n === 1;
    if (!ok) add(`${path}.status`, 'answered but the selection is incomplete');
  } else if (n || (!perItemKind && per) || Object.keys(a.exceptions).length) {
    add(`${path}.selected`, `must be empty when status is ${a.status}`);
  }
  if (a.status !== 'answered' && a.status !== 'unanswered' && per) add(`${path}.perItem`, `must be empty when status is ${a.status}`);
}

function checkOut(q, a, path, add) {
  const ids = questionIds(q);
  if (!isObject(a.out) || !sameList(Object.keys(a.out), ids) || !Object.values(a.out).every((t) => typeof t === 'string')) {
    return add(`${path}.out`, 'must hold one text per output id of the question');
  }
  if (FIXED[a.status] && !startsWith(a.out, FIXED[a.status])) add(`${path}.out`, `${a.status} must emit ${FIXED[a.status]}`);
  if (a.status === 'custom' && !startsWith(a.out, 'CUSTOM')) add(`${path}.out`, 'custom must emit CUSTOM text');
  if (a.status !== 'unanswered') return;
  const unapproved = q.kind === 'perItem'
    ? ids.every((id) => a.perItem[id] || String(a.out[id]).startsWith(NOT_ANSWERED))
    : startsWith(a.out, NOT_ANSWERED);
  if (!unapproved) add(`${path}.out`, 'unanswered must emit NOT ANSWERED (not approved)');
}

function checkAnswer(a, q, path, add) {
  if (!isObject(a)) return add(path, 'must be an object');
  for (const key of ANSWER_KEYS) if (!Object.hasOwn(a, key)) add(`${path}.${key}`, 'is required');
  for (const key of Object.keys(a)) if (!ANSWER_KEYS.includes(key)) add(`${path}.${key}`, 'unknown key');
  if (ANSWER_KEYS.some((key) => !Object.hasOwn(a, key))) return;
  if (!sameList(a.ids, questionIds(q))) add(`${path}.ids`, 'must equal the output ids of the question');
  if (!STATUSES.includes(a.status)) return add(`${path}.status`, `must be one of ${STATUSES.join(', ')}`);
  if (typeof a.custom !== 'string' || typeof a.note !== 'string') return add(path, 'custom and note must be strings');
  if (a.status === 'custom' && (!nonempty(a.custom) || q.allowCustom === false)) add(`${path}.custom`, 'custom answer text is required (and must be allowed)');
  if (a.status !== 'custom' && a.custom !== '') add(`${path}.custom`, 'must be empty unless status is custom');
  if (a.status === 'not-sure' && q.allowNotSure === false) add(`${path}.status`, 'not-sure is not allowed for this question');
  if (a.status === 'later' && q.allowLater === false) add(`${path}.status`, 'later is not allowed for this question');
  checkSelection(q, a, path, add);
  checkOut(q, a, path, add);
}

export function validateAnswers(answers, round) {
  const problems = [];
  const add = (path, message) => problems.push({ path, message });
  if (!isObject(answers)) return [{ path: '$', message: 'must be an object' }];
  for (const key of TOP_KEYS) if (!Object.hasOwn(answers, key)) add(`$.${key}`, 'is required');
  for (const key of Object.keys(answers)) if (!TOP_KEYS.includes(key)) add(`$.${key}`, 'unknown key');
  if (answers.schema !== 1) add('$.schema', 'must be 1');
  if (!itemName(answers.item)) add('$.item', 'must be a work item id');
  if (!utc(answers.submittedAt)) add('$.submittedAt', 'must be an ISO UTC timestamp');
  if (answers.buildId !== round.build) add('$.buildId', 'does not match the round build');
  if (typeof answers.block !== 'string') add('$.block', 'must be a string');
  if (!Array.isArray(answers.answers)) {
    add('$.answers', 'must be an array');
    return problems;
  }
  if (Buffer.byteLength(JSON.stringify(answers)) > ANSWERS_LIMIT) add('$', 'must be at most 1 MB');
  const questions = new Map(round.questions.map((q) => [q.id, q]));
  const seen = new Set();
  answers.answers.forEach((a, i) => {
    const path = `$.answers[${i}]`;
    const q = questions.get(a?.questionId);
    if (!q) return add(`${path}.questionId`, `unknown question: ${String(a?.questionId)}`);
    if (seen.has(q.id)) add(`${path}.questionId`, `question ${q.id} appears twice`);
    seen.add(q.id);
    checkAnswer(a, q, path, add);
  });
  // A question whose condition is not met holds no answer, and one whose condition is met cannot be passed off as not needed.
  const picked = pickedIn(Object.fromEntries(answers.answers.filter(isObject).map((a) => [a.questionId, { status: a.status, selected: Array.isArray(a.selected) ? a.selected : [] }])));
  answers.answers.forEach((a, i) => {
    const q = questions.get(a?.questionId);
    if (q && (a.status === 'not-asked') === applies(round, q, picked)) add(`$.answers[${i}].status`, 'does not match the condition of the question (showIf)');
  });
  // The printed text is worked out again from what was picked, so an approval cannot be written in by hand.
  if (!problems.length) {
    answers.answers.forEach((a, i) => {
      if (JSON.stringify(buildAnswer(questions.get(a.questionId), a).out) !== JSON.stringify(a.out)) add(`$.answers[${i}].out`, 'does not match what was picked');
    });
    if (answers.block !== blockText(round, answers.answers)) add('$.block', 'does not match the answers');
  }
  for (const id of questions.keys()) if (!seen.has(id)) add('$.answers', `question ${id} is missing`);
  return problems;
}

export function requireAnswers(answers, round, item) {
  checkTarget(answers, round, item);
  const problems = validateAnswers(answers, round);
  if (problems.length) throw new FactoryError(problems.map(({ path, message }) => `${path}: ${message}`).join('\n'));
}
