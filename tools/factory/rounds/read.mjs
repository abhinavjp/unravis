import fs from 'node:fs';
import path from 'node:path';
import { validateRound } from '../../decisions/lib/round.mjs';
import { requireAnswers } from '../../decisions/lib/answers.mjs';
import { unknown } from '../observe/lib.mjs';

const readJson = (file) => JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, ''));

// Each revision is listed separately; only the current revision can be pending or answered.
export function readRounds({ root = process.cwd() } = {}) {
  const forge = path.join(root, '.forge');
  let items;
  try { items = fs.readdirSync(forge, { withFileTypes: true }); } catch (error) {
    return error.code === 'ENOENT' ? [] : [unknown('rounds-unreadable')];
  }
  const result = [];
  for (const item of items.filter((entry) => entry.isDirectory()).sort((a, b) => a.name.localeCompare(b.name))) {
    const dir = path.join(forge, item.name, 'decisions');
    let names;
    try { names = fs.readdirSync(dir); } catch (error) {
      if (error.code !== 'ENOENT') result.push({ item: item.name, ...unknown('rounds-unreadable') });
      continue;
    }
    const files = names.map((name) => ({ name, match: /^(R[1-9]\d*)(?:\.r([1-9]\d*))?\.round\.json$/u.exec(name) }))
      .filter(({ match }) => match).sort((a, b) => Number(a.match[1].slice(1)) - Number(b.match[1].slice(1)) || Number(a.match[2] ?? Infinity) - Number(b.match[2] ?? Infinity));
    for (const { name, match } of files) {
      const roundId = match[1], archived = match[2] !== undefined;
      const entry = { item: item.name, roundId };
      try {
        const round = readJson(path.join(dir, name));
        if (validateRound(round).problems.length || round.item !== item.name || round.roundId !== roundId ||
            !Number.isSafeInteger(round.revision) || round.revision < 1 || (archived && round.revision !== Number(match[2]))) throw new Error('round');
        entry.revision = round.revision;
        entry.round = round;
        entry.answers = null;
        const answerFile = path.join(dir, `${roundId}.answers.json`);
        let answers;
        try { answers = readJson(answerFile); } catch (error) {
          if (error.code !== 'ENOENT') throw error;
        }
        if (answers !== undefined && (!answers || !Number.isSafeInteger(answers.revision) || answers.revision < 1)) throw new Error('answers');
        if (answers && answers.revision === round.revision) {
          requireAnswers(answers, round, item.name);
          entry.answers = answers;
        } else if (answers && !archived) {
          entry.staleRevision = answers.revision;
          if (answers.revision > round.revision) {
            entry.answersStale = unknown('answers-newer-than-round');
          } else {
            try {
              const previous = readJson(path.join(dir, `${roundId}.r${answers.revision}.round.json`));
              if (validateRound(previous).problems.length || previous.item !== item.name || previous.roundId !== roundId || previous.revision !== answers.revision) throw new Error('round');
              requireAnswers(answers, previous, item.name);
            } catch {
              entry.answersStale = unknown('stale-answers-unverifiable');
            }
          }
        }
        entry.status = archived ? 'superseded' : entry.answers && entry.answers.answers.every((answer) => ['answered', 'custom'].includes(answer.status)) ? 'answered' : 'pending';
        result.push(entry);
      } catch {
        result.push({ item: item.name, roundId, ...(archived ? { revision: Number(match[2]) } : {}), ...unknown('malformed-round') });
      }
    }
  }
  return result;
}
