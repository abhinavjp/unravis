import { nonempty } from '../../factory/lib/cli-util.mjs';
import { makeAnswers, orderedQuestions, pickedIn } from './answers.mjs';
import { applies } from './round.mjs';

const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';
const escapeRegExp = (text) => text.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&');
const pointLine = (label, list, mark) => (list ?? []).map((text) => `${mark} ${label}: ${text}`);

function choiceLines(q) {
  return q.choices.flatMap((c, i) => {
    const head = `   ${LETTERS[i]}) ${c.label}${c.recommended ? ' (recommended)' : ''}${c.means ? ` - ${c.means}` : ''}`;
    return [head, ...pointLine('pro', c.pros, '     +'), ...pointLine('con', c.cons, '     -')];
  });
}

// The letters of a bulk question's "all" and "except" options.
const bulkLetter = (q, kind) => LETTERS[q.choices.findIndex((c) => c.bulk === kind)];

function replyHint(q, n) {
  const first = q.items?.[0]?.id ?? 'item';
  if (q.kind === 'multi') return `Q${n}=A,C (one or more letters)`;
  if (q.kind === 'perItem') return `Q${n}=${first}:A, ${q.items[1]?.id ?? 'item2'}:B (a letter for every item)`;
  if (q.kind === 'bulk') {
    const all = `Q${n}=${bulkLetter(q, 'all') ?? 'A'}`, except = bulkLetter(q, 'except');
    return except ? `${all}, or Q${n}=${except} except ${first} (each item named after "except" is not approved)` : all;
  }
  return `Q${n}=A`;
}

// "Q2=A": a real answer to this question, for the example at the end.
function sampleReply(q, n) {
  const except = q.kind === 'bulk' && bulkLetter(q, 'except');
  if (except) return `Q${n}=${except} except ${q.items[0].id}`;
  if (q.kind === 'perItem') return `Q${n}=${q.items.map((it) => `${it.id}:A`).join(', ')}`;
  return `Q${n}=A`;
}

function questionText(q, n, numbers) {
  const lines = [`Q${n} [${q.id}] ${q.title}`, ...[q.context, q.example].filter(Boolean).map((text) => `   ${text}`)];
  if (q.showIf) lines.push(`   Only if you pick ${q.showIf.choices.map((id) => numbers.get(q.showIf.question).letter(id)).join(' or ')} in Q${numbers.get(q.showIf.question).n}.`);
  lines.push(...choiceLines(q));
  if (q.items && q.kind !== 'single') lines.push('   Items: ' + q.items.map((it) => `${it.id} (${it.label})`).join('; '));
  lines.push(`   Recommendation: ${q.recommendation}`, `   Reply: ${replyHint(q, n)}`);
  if (q.allowCustom !== false) lines.push(`   Or: Q${n}=custom: your own answer`);
  if (q.allowNotSure !== false) lines.push(`   Or: Q${n}=notsure (I want more explanation)`);
  if (q.allowLater !== false) lines.push(`   Or: Q${n}=later (${q.later ?? 'nothing is approved; it stays open'})`);
  return lines.join('\n');
}

export function chatText(round) {
  const out = [`${round.title} (${round.item ?? 'no item'} ${round.roundId ?? ''} revision ${round.revision ?? '?'})`, ''];
  const questions = orderedQuestions(round);
  const numbers = new Map(questions.map((q, i) => [q.id, { n: i + 1, letter: (id) => LETTERS[q.choices.findIndex((c) => c.id === id)] }]));
  questions.forEach((q, i) => out.push(questionText(q, i + 1, numbers), ''));
  // The example is made from this round's own unconditional questions, so every part of it can be read back.
  const readable = (reply) => !parseChat(round, reply).problems.length;
  const sample = questions.map((q, i) => ({ q, n: i + 1 })).filter(({ q }) => !q.showIf).slice(0, 4).map(({ q, n }, i) => {
    const plain = [sampleReply(q, n), `Q${n}=notsure`, `Q${n}=later`];
    return [...(i === 2 ? [`Q${n}=custom: free text`] : i === 3 ? [`Q${n}=notsure`] : []), ...plain].find(readable);
  }).filter(Boolean);
  out.push('Reply in one message, for example:', `  ${[...sample, 'note Q1: why'].join('; ')}`,
    'Anything I cannot read stays NOT ANSWERED (not approved). Unanswered questions are never treated as yes.');
  return out.join('\n');
}

function splitStatements(text, questions) {
  const keys = questions.flatMap((q, i) => [`q${i + 1}`, q.id]).sort((a, b) => b.length - a.length).map(escapeRegExp);
  const pattern = new RegExp(`(?<=^|[\\s;,])(note\\s+)?(${keys.join('|')})\\s*[=:]`, 'giu');
  const found = [...text.matchAll(pattern)];
  const stray = (found.length ? text.slice(0, found[0].index) : text).replace(/[\s;,]+/gu, ' ').trim();
  const parts = found.map((m, i) => ({
    note: Boolean(m[1]), key: m[2].toLowerCase(),
    value: text.slice(m.index + m[0].length, found[i + 1]?.index ?? text.length).replace(/[\s;,]+$/u, '').trim(),
  }));
  return { parts, stray };
}

function letterIndex(q, token) {
  const i = LETTERS.indexOf(token.toUpperCase());
  return token.length === 1 && i >= 0 && i < q.choices.length ? i : -1;
}

function parseChoice(q, value) {
  const [head, ...rest] = value.split(/\s+except\s+/iu);
  const tokens = head.split(/[\s,&]+|\band\b/iu).filter(Boolean);
  const picks = tokens.map((t) => letterIndex(q, t));
  if (!tokens.length || picks.includes(-1)) throw new Error(`cannot read "${value}" as option letters`);
  const chosen = [...new Set(picks)].map((i) => q.choices[i]);
  if (q.kind !== 'multi' && chosen.length !== 1) throw new Error('this question takes exactly one option');
  if (chosen.length > 1 && chosen.some((c) => c.exclusive)) throw new Error('an exclusive option cannot be combined with others');
  const fields = { status: 'answered', selected: q.choices.filter((c) => chosen.includes(c)).map((c) => c.id) };
  if (rest.length) {
    if (!(q.kind === 'bulk' && chosen[0].bulk === 'except')) throw new Error('"except" only applies to a bulk option that allows exceptions');
    const ids = rest.join(' ').split(/[\s,&]+/u).filter(Boolean);
    const exceptions = {};
    for (const id of ids) {
      const item = q.items.find((it) => it.id.toLowerCase() === id.toLowerCase());
      if (!item) throw new Error(`unknown item "${id}"`);
      exceptions[item.id] = true;
    }
    fields.exceptions = exceptions;
  }
  return fields;
}

function parsePerItem(q, value) {
  const perItem = {};
  const tokens = value.split(/[\s,]+/u).filter(Boolean);
  if (!tokens.length) throw new Error('needs item:letter pairs');
  for (const token of tokens) {
    const m = /^([^:=]+)[:=]([A-Za-z])$/u.exec(token);
    const item = m && q.items.find((it) => it.id.toLowerCase() === m[1].toLowerCase());
    const i = m ? letterIndex(q, m[2]) : -1;
    if (!item || i < 0) throw new Error(`cannot read "${token}" as item:letter`);
    perItem[item.id] = q.choices[i].id;
  }
  const missing = q.items.filter((it) => !perItem[it.id]).map((it) => it.id);
  return { status: missing.length ? 'unanswered' : 'answered', perItem, missing };
}

function parseValue(q, value) {
  const custom = /^custom\b\s*:?\s*(.*)$/isu.exec(value);
  if (custom) {
    if (q.allowCustom === false) throw new Error('custom answers are not allowed here');
    const [text, ...rest] = custom[1].split(/[;\n]/u);
    if (!nonempty(text)) throw new Error('custom answer needs text');
    return { status: 'custom', custom: text, extra: rest.join(' ').trim() };
  }
  if (/^(not[\s-]?sure|\?)$/iu.test(value)) {
    if (q.allowNotSure === false) throw new Error('"not sure" is not allowed here');
    return { status: 'not-sure' };
  }
  if (/^(decide\s+)?later$/iu.test(value)) {
    if (q.allowLater === false) throw new Error('"later" is not allowed here');
    return { status: 'later' };
  }
  return q.kind === 'perItem' ? parsePerItem(q, value) : parseChoice(q, value);
}

// Returns { answers, problems }. Anything not understood is reported and the question stays unanswered.
export function parseChat(round, text) {
  const questions = orderedQuestions(round);
  const lookup = new Map(questions.flatMap((q, i) => [[`q${i + 1}`, q], [q.id.toLowerCase(), q]]));
  const { parts, stray } = splitStatements(text, questions);
  const fields = {}, problems = [], given = new Set();
  if (stray) problems.push(`ignored text: "${stray}"`);
  for (const part of parts) {
    const q = lookup.get(part.key);
    if (part.note) {
      fields[q.id] = { ...fields[q.id], note: part.value };
      continue;
    }
    if (given.has(q.id)) {
      problems.push(`${q.id}: answered twice; left unanswered`);
      fields[q.id] = { note: fields[q.id].note ?? '' };
      continue;
    }
    given.add(q.id);
    try {
      const { missing = [], extra = '', ...parsed } = parseValue(q, part.value);
      if (extra) problems.push(`${q.id}: ignored text after the custom answer: "${extra}"`);
      if (missing.length) problems.push(`${q.id}: no answer for ${missing.join(', ')}`);
      fields[q.id] = { ...fields[q.id], ...parsed };
    } catch (error) {
      problems.push(`${q.id}: ${error.message}; left unanswered`);
    }
  }
  for (const q of questions) {
    if (given.has(q.id) && !applies(round, q, pickedIn(fields))) problems.push(`${q.id}: not needed after your answer to ${q.showIf.question}; ignored`);
  }
  return { answers: makeAnswers(round, fields), problems };
}
