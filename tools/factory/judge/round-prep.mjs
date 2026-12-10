// Validate a judge's draft before it is published by the decision app.
// Usage: node tools/factory/judge/round-prep.mjs <round.json>
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { validateRound } from '../../decisions/lib/round.mjs';

export function validateRoundPrep(round) {
  const { problems } = validateRound(round);
  const errors = problems.map(({ path: field, message }) => `${field}: ${message}`);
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
  if (args.length !== 1) {
    process.stderr.write('usage: round-prep.mjs <round.json>\n');
    return 2;
  }
  try {
    const result = validateRoundPrep(JSON.parse(fs.readFileSync(args[0], 'utf8')));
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
