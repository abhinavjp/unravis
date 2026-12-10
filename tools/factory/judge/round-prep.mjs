// Validate a judge's draft before it is published by the decision app.
// Usage: node tools/factory/judge/round-prep.mjs --check <round.json> <item> <round-revision>
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { isObject, validateRound } from '../../decisions/lib/round.mjs';

const topKeys = new Set(['origin', 'because', 'item', 'roundId', 'revision', 'storageKey', 'title',
  'subtitle', 'build', 'purposeLine', 'minutes', 'steps', 'glossary', 'coverLine', 'blockHeader',
  'footerLine', 'finalInstruction', 'idOrder', 'rounds', 'questions', 'deps', 'images', 'evidence']);
const evidenceFields = {
  shadowWeek: (value) => typeof value === 'string' && Boolean(value.trim()),
  tenPlanCounter: (value) => Number.isSafeInteger(value) && value >= 0,
  reviewVerdicts: (value) => typeof value === 'string' && Boolean(value.trim()),
};

export function validateRoundPrep(round, { item, revision } = {}) {
  const { problems } = validateRound(round);
  const errors = problems.map(({ path: field, message }) => `${field}: ${message}`);
  if (typeof item !== 'string' || !/^[a-z0-9][a-z0-9-]*$/u.test(item) ||
      !Object.hasOwn(round ?? {}, 'item') || round.item !== item) {
    errors.push('item must match the expected item');
  }
  if (!Number.isSafeInteger(revision) || revision < 1 ||
      !Object.hasOwn(round ?? {}, 'revision') || round.revision !== revision) {
    errors.push('revision must match the expected round revision');
  }
  if (isObject(round)) {
    for (const key of Object.keys(round)) {
      if (!topKeys.has(key)) errors.push(`unknown top-level field: ${key}`);
    }
  }
  const evidence = round?.evidence;
  if (!isObject(evidence)) errors.push('evidence sections are required');
  else {
    for (const key of Object.keys(evidence)) {
      if (!Object.hasOwn(evidenceFields, key)) errors.push(`unknown evidence section: ${key}`);
    }
    for (const [key, validValue] of Object.entries(evidenceFields)) {
      const section = evidence[key];
      const valid = isObject(section) && (
        section.status === 'unknown' && Object.keys(section).length === 1 ||
        section.status === 'known' && Object.keys(section).length === 2 &&
          Object.hasOwn(section, 'value') && validValue(section.value)
      );
      if (!valid) errors.push(`evidence.${key} must have a known value or unknown status`);
    }
  }
  if (!Array.isArray(round?.questions) || round.questions.length < 3 || round.questions.length > 5) {
    errors.push('a decision round needs 3 to 5 questions');
  }
  if (!Array.isArray(round?.rounds) || round.rounds.length !== 1) {
    errors.push('exactly one decision round is required');
  }
  for (const question of Array.isArray(round?.questions) ? round.questions : []) {
    if (question?.allowCustom === false || question?.allowNotSure === false) {
      errors.push(`${question?.id ?? 'question'}: custom and not-sure must be allowed`);
    }
  }
  return { ok: errors.length === 0, errors };
}

export function main(args) {
  if (args.length !== 4 || args[0] !== '--check' || !/^[1-9]\d*$/u.test(args[3]) ||
      !Number.isSafeInteger(Number(args[3]))) {
    process.stderr.write('usage: round-prep.mjs --check <round.json> <item> <round-revision>\n');
    return 2;
  }
  try {
    const result = validateRoundPrep(JSON.parse(fs.readFileSync(args[1], 'utf8')),
      { item: args[2], revision: Number(args[3]) });
    if (!result.ok) {
      for (const error of result.errors) process.stderr.write(`round: ${error}\n`);
      return 1;
    }
    process.stdout.write('round: OK\n');
    return 0;
  } catch (error) {
    process.stderr.write(`round: cannot read draft: ${error.message}\n`);
    return 1;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  process.exitCode = main(process.argv.slice(2));
}
