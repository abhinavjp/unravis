import { itemName, nonempty, requireValid } from '../../factory/lib/cli-util.mjs';

export const ROUND_LIMIT = 6 * 1024 * 1024;
export const isObject = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const isString = (value) => typeof value === 'string';
const isBoolean = (value) => typeof value === 'boolean';
const isList = (value, check) => Array.isArray(value) && value.every(check);
const strings = (value) => isList(value, isString);
const ids = (value) => isList(value, nonempty) && new Set(value).size === value.length;
const tuple = (value, second) => Array.isArray(value) && value.length === 2 && isString(value[0]) && second(value[1]);
const isNumber = (value) => typeof value === 'number' && Number.isFinite(value);
const isOutput = (value) => value === null || ['string', 'boolean'].includes(typeof value) || isNumber(value);
const dataImage = (value) => /^data:image\/[a-z\d.+-]+[;,]/iu.test(value);
const relativeImage = (value) => !/[:\\]|^\/|^\s|^\S*\s$/u.test(value) && /\/|\.[a-z\d]+(?:[?#]|$)/iu.test(value);
const unsafeHtml = /<\s*(?:iframe|object|embed|base|meta|link)\b|\bon[a-z]+\s*=|javascript\s*:/iu;

export const questionIds = (q) => q.kind === 'bulk' || q.kind === 'perItem'
  ? q.items.map((it) => it.id) : q.ids;

// The earlier questions a question rests on: its condition (showIf) and the answers it was worked out from (dependsOn).
export const restsOn = (q) => [...(q.showIf ? [q.showIf.question] : []), ...(q.dependsOn ?? [])];

// Is the question asked at all? showIf wants the earlier question answered with one of the listed choices.
// picked(questionId) returns the chosen ids of an answered question, and [] for anything else.
export function applies(round, q, picked) {
  if (!q.showIf) return true;
  const parent = round.questions.find((p) => p.id === q.showIf.question);
  return Boolean(parent) && applies(round, parent, picked) && picked(parent.id).some((id) => q.showIf.choices.includes(id));
}

export function validateRound(round) {
  const problems = [], warnings = [];
  const add = (path, message) => problems.push({ path, message });
  const check = (condition, path, message) => { if (!condition) add(path, message); };
  function fields(value, path, required, optional = {}) {
    if (!isObject(value)) {
      add(path, 'must be an object');
      return false;
    }
    for (const [key, test] of Object.entries(required)) {
      check(Object.hasOwn(value, key) && test(value[key]), `${path}.${key}`, 'is required and must be valid');
    }
    for (const [key, test] of Object.entries(optional)) {
      check(!Object.hasOwn(value, key) || test(value[key]), `${path}.${key}`, 'has an invalid value');
    }
    return true;
  }
  function list(value, path, visit) {
    if (Array.isArray(value)) value.forEach((entry, i) => visit(entry, `${path}[${i}]`));
  }
  function image(value, path) {
    if (!nonempty(value)) return;
    check(Object.hasOwn(round.images ?? {}, value) || dataImage(value) || relativeImage(value),
      path, `unknown image key or unsupported source: ${value.slice(0, 100)}`);
  }
  function compare(c, path) {
    if (!fields(c, path, {}, { heading: isString, caption: isString, stack: isBoolean,
      proto: isString, protoNote: isString, built: isString, builtNote: isString, builtText: isObject })) return;
    image(c.proto, `${path}.proto`);
    image(c.built, `${path}.built`);
    if (c.builtText !== undefined) fields(c.builtText, `${path}.builtText`, {}, { title: isString, lines: strings });
  }
  function widget(w, path) {
    switch (w?.type) {
      case 'image':
        fields(w, path, { src: nonempty, alt: isString, kind: (v) => ['screenshot', 'mockup', 'diagram'].includes(v) },
          { caption: isString });
        image(w.src, `${path}.src`);
        break;
      case 'table':
        fields(w, path, { headers: (v) => strings(v) && v.length > 0, rows: (v) => isList(v, strings) });
        list(w.rows, `${path}.rows`, (row, rowPath) => check(row?.length === w.headers?.length,
          rowPath, 'must have the same number of cells as headers'));
        break;
      case 'callout':
        fields(w, path, { tone: (v) => ['info', 'warn'].includes(v), text: isString });
        break;
      default: add(`${path}.type`, 'must be image, table, or callout');
    }
  }
  function unique(entries, path, label) {
    const seen = new Set();
    list(entries, path, (entry, entryPath) => {
      if (!nonempty(entry?.id)) return;
      check(!seen.has(entry.id), `${entryPath}.id`, `duplicate ${label} id: ${entry.id}`);
      seen.add(entry.id);
    });
    return seen;
  }
  function question(q, path) {
    if (!fields(q, path, { id: nonempty, kind: (v) => ['single', 'multi', 'bulk', 'perItem'].includes(v),
      title: nonempty, recommendation: nonempty, choices: (v) => Array.isArray(v) && v.length > 0 }, {
      ids, visual: isString, example: isString, why: isString, explain: isString, details: isString, because: nonempty,
      compare: Array.isArray, items: Array.isArray, widgets: Array.isArray, allowCustom: isBoolean, allowNotSure: isBoolean,
      allowLater: isBoolean, later: isString, context: isString, basis: isObject, showIf: isObject, dependsOn: ids,
    })) return;
    if (round.origin === 'claude-asks') {
      check(nonempty(q.because), `${path}.because`, 'is required for claude-asks');
      if (isString(q.because)) check(!/<[^>]*>/u.test(q.because), `${path}.because`, 'must be plain text');
    } else {
      check(!Object.hasOwn(q, 'because'), `${path}.because`, 'requires claude-asks origin');
    }
    const itemKind = ['bulk', 'perItem'].includes(q.kind);
    if (itemKind) check(Array.isArray(q.items) && q.items.length > 0, `${path}.items`, 'requires at least one item');
    else check(ids(q.ids) && q.ids.length > 0, `${path}.ids`, 'requires at least one output id');
    unique(q.choices, `${path}.choices`, 'choice');
    if (q.kind === 'single' && Array.isArray(q.choices)) {
      check(q.choices.filter((c) => c?.recommended === true).length <= 1, `${path}.choices`, 'at most one recommended choice');
    }
    list(q.choices, `${path}.choices`, (c, cPath) => fields(c, cPath, { id: nonempty, label: nonempty }, {
      means: isString, out: isOutput, outById: (v) => isObject(v) && Object.values(v).every(isOutput),
      recommended: isBoolean, exclusive: isBoolean, cost: isString, ratings: (v) => isList(v, (r) => tuple(r, isNumber)),
      pros: strings, cons: strings, then: isString, bulk: (v) => ['all', 'except', 'none'].includes(v), image: isObject,
    }));
    list(q.choices, `${path}.choices`, (c, cPath) => { if (isObject(c?.image)) widget({ type: 'image', ...c.image }, `${cPath}.image`); });
    unique(q.items, `${path}.items`, 'item');
    list(q.items, `${path}.items`, (it, itPath) => {
      if (!fields(it, itPath, { id: nonempty, label: nonempty }, { text: isString, thumb: isString, compare: Array.isArray })) return;
      image(it.thumb, `${itPath}.thumb`);
      list(it.compare, `${itPath}.compare`, compare);
    });
    if (isObject(q.basis)) fields(q.basis, `${path}.basis`, { checked: (v) => strings(v) && v.length > 0 }, { unsure: strings });
    if (isObject(q.showIf)) fields(q.showIf, `${path}.showIf`, { question: nonempty, choices: (v) => ids(v) && v.length > 0 });
    list(q.compare, `${path}.compare`, compare);
    list(q.widgets, `${path}.widgets`, widget);
  }
  function scan(value, path, html = false) {
    if (isString(value)) {
      check(!/<script/iu.test(value) && (!html || !unsafeHtml.test(value)), path, 'contains unsafe HTML');
    } else if (value && typeof value === 'object') {
      for (const [key, child] of Object.entries(value)) {
        const childPath = Array.isArray(value) ? `${path}[${key}]` : `${path}.${key}`;
        check(key !== '__proto__', childPath, 'reserved JSON property');
        const htmlField = (path === '$' && key === 'finalInstruction') ||
          (/^\$\.questions\[\d+\]$/u.test(path) && ['visual', 'explain', 'details'].includes(key));
        scan(child, childPath, htmlField);
      }
    }
  }
  if (!isObject(round)) return { problems: [{ path: '$', message: 'must be an object' }], warnings };
  try {
    if (Buffer.byteLength(JSON.stringify(round)) >= ROUND_LIMIT) {
      return { problems: [{ path: '$', message: 'must be under 6 MB' }], warnings };
    }
    scan(round, '$');
  } catch {
    return { problems: [{ path: '$', message: 'must be serializable JSON' }], warnings };
  }
  fields(round, '$', {
    storageKey: nonempty, title: nonempty, build: isString, minutes: (v) => isNumber(v) && v >= 0,
    rounds: (v) => Array.isArray(v) && v.length > 0, questions: (v) => Array.isArray(v) && v.length > 0,
  }, {
    origin: (v) => v === 'claude-asks', because: nonempty,
    item: itemName, roundId: nonempty, revision: (v) => Number.isSafeInteger(v) && v >= 1,
    subtitle: isString, purposeLine: isString, steps: strings, glossary: (v) => isList(v, (g) => tuple(g, isString)),
    coverLine: isString, blockHeader: isString, footerLine: isString, finalInstruction: isString,
    idOrder: ids, deps: Array.isArray, images: (v) => isObject(v) && Object.values(v).every((src) => isString(src) && dataImage(src)),
  });
  if (round.origin === 'claude-asks') {
    check(nonempty(round.because), '$.because', 'is required for claude-asks');
    if (isString(round.because)) check(!/<[^>]*>/u.test(round.because), '$.because', 'must be plain text');
  } else {
    check(!Object.hasOwn(round, 'because'), '$.because', 'requires claude-asks origin');
  }
  const questions = unique(round.questions, '$.questions', 'question'), assigned = new Set(), outputs = new Set();
  unique(round.rounds, '$.rounds', 'section');
  list(round.questions, '$.questions', (q, path) => {
    question(q, path);
    if (!isObject(q)) return;
    if (['bulk', 'perItem'].includes(q.kind)) list(q.items, `${path}.items`, (it) => outputs.add(it?.id));
    else list(q.ids, `${path}.ids`, (id) => outputs.add(id));
  });
  list(round.rounds, '$.rounds', (r, path) => {
    if (!fields(r, path, { id: (v) => nonempty(v) || (Number.isSafeInteger(v) && v >= 0), title: nonempty, questionIds: ids }, { intro: isString })) return;
    if (Array.isArray(r.questionIds) && (r.questionIds.length < 3 || r.questionIds.length > 5)) {
      warnings.push({ path: `${path}.questionIds`, message: 'a round should have 3 to 5 questions' });
    }
    list(r.questionIds, `${path}.questionIds`, (id, idPath) => {
      check(questions.has(id), idPath, `unknown question id: ${String(id)}`);
      check(!assigned.has(id), idPath, `question ${String(id)} is assigned more than once`);
      assigned.add(id);
    });
  });
  list(round.questions, '$.questions', (q, path) => {
    if (nonempty(q?.id)) check(assigned.has(q.id), `${path}.id`, `question ${q.id} is in no round`);
  });
  // An answer can only rest on a question that comes before it, so no chain can loop.
  const order = (Array.isArray(round.rounds) ? round.rounds : []).flatMap((r) => (Array.isArray(r?.questionIds) ? r.questionIds : []));
  list(round.questions, '$.questions', (q, path) => {
    if (!isObject(q)) return;
    const before = (id) => order.includes(id) && order.indexOf(id) < order.indexOf(q.id);
    list(q.dependsOn, `${path}.dependsOn`, (id, idPath) => check(before(id), idPath, `must be an earlier question: ${String(id)}`));
    if (isObject(q.showIf)) {
      const parent = round.questions.find((p) => p?.id === q.showIf.question);
      check(before(q.showIf.question), `${path}.showIf.question`, `must be an earlier question: ${String(q.showIf.question)}`);
      check(parent?.kind !== 'perItem', `${path}.showIf.question`, 'cannot be a perItem question');
      list(q.showIf.choices, `${path}.showIf.choices`, (id, idPath) => check(parent?.choices?.some?.((c) => c?.id === id), idPath, `unknown choice: ${String(id)}`));
    }
    if (!nonempty(q.context) && !nonempty(q.example)) warnings.push({ path, message: 'say why it matters here (context) or give an example' });
    if (!isObject(q.basis)) warnings.push({ path: `${path}.basis`, message: 'say what was checked, so the person can see how the pick was made' });
  });
  list(round.deps, '$.deps', (d, path) => {
    if (!fields(d, path, { ids, note: isString })) return;
    list(d.ids, `${path}.ids`, (id, idPath) => check(outputs.has(id), idPath, `unknown output id: ${String(id)}`));
  });
  return { problems, warnings };
}

export function requireRound(round) {
  const { problems, warnings } = validateRound(round);
  requireValid(!problems.length, problems.map(({ path, message }) => `${path}: ${message}`).join('\n'));
  return warnings;
}
