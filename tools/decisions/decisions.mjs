#!/usr/bin/env node
// Decision rounds: publish, serve/build a page, store answers and route them to the work item.
// Exit codes: 0 ok, 1 refused by a rule, 2 usage or invalid input.
import fs from 'node:fs';
import path from 'node:path';
import { FactoryError, findRoot, parseArgs, parseJson, requireValid } from '../factory/lib/cli-util.mjs';
import { requireAnswers } from './lib/answers.mjs';
import { validateRound } from './lib/round.mjs';
import { renderRound } from './lib/render.mjs';
import { chatText, parseChat } from './lib/chat.mjs';
import { MAX_TIMEOUT_MIN, startServer } from './lib/serve.mjs';
import * as store from './lib/store.mjs';

const readJson = (file) => parseJson(fs.readFileSync(file, 'utf8'), file);
const printAll = (warnings) => warnings.forEach(({ path: where, message }) => console.log(`warning ${where}: ${message}`));

function validate([file]) {
  const round = readJson(file);
  const { problems, warnings } = validateRound(round);
  printAll(warnings);
  if (problems.length) throw new FactoryError(problems.map((p) => `${p.path}: ${p.message}`).join('\n'));
  console.log(`${file} is valid`);
}

function publish([item, file], values, root) {
  const round = readJson(file);
  const result = store.publish(root, item, round, { roundId: values.roundId });
  printAll(result.warnings);
  console.log(result.path);
}

function build([item, roundId], values, root) {
  const html = renderRound(store.readRound(root, item, roundId));
  const out = values.out ?? path.join(store.decisionsDir(root, item), `${roundId}.html`);
  fs.writeFileSync(out, html);
  console.log(out);
  console.error('Note: generated page. Keep it out of git (it is a build output, not source).');
}

async function serve([item, roundId], values, root) {
  const timeoutMin = values['timeout-min'] === undefined ? 120 : Number(values['timeout-min']);
  const port = values.port === undefined ? 0 : Number(values.port);
  requireValid(Number.isFinite(timeoutMin) && timeoutMin > 0 && timeoutMin <= MAX_TIMEOUT_MIN,
    `--timeout-min must be a positive number of at most ${MAX_TIMEOUT_MIN} (about 24 days)`);
  requireValid(Number.isInteger(port) && port >= 0 && port < 65536, '--port must be 0-65535');
  const server = await startServer({ root, item, roundId, port, keep: Boolean(values.keep), timeoutMin });
  console.log(server.url);
  const reason = await server.done;
  console.error(reason === 'submitted' ? 'Answers stored. Server stopped.' : `Server stopped (${reason}).`);
  if (reason === 'timeout') process.exitCode = 1;
}

function submit([item, file], values, root) {
  const { path: stored, summary } = store.submitAnswers(root, item, readJson(file));
  console.log(`${stored}\n${summary}`);
}

function chat([item, roundId], values, root) {
  console.log(chatText(store.readRound(root, item, roundId)));
}

function fromChat([item, roundId, text], values, root) {
  const round = store.readRound(root, item, roundId);
  const { answers, problems } = parseChat(round, text);
  problems.forEach((p) => console.error(`not understood: ${p}`));
  requireAnswers(answers, round, item);
  const { path: stored, summary } = store.submitAnswers(root, item, answers);
  console.log(`${stored}\n${summary}`);
}

function status([item], values, root) {
  const items = item ? [item] : store.itemsWithRounds(root);
  if (!items.length) console.log('no rounds');
  for (const name of items) {
    for (const id of store.roundIds(root, name)) {
      const s = store.roundStatus(root, name, id);
      const stale = s.stale ? ` | answers are for revision ${s.stale} (stale)` : '';
      console.log(`${name} ${id} r${s.revision} | ${s.answered}/${s.total} answered${stale}`);
      if (s.unanswered.length) console.log(`  unanswered: ${s.unanswered.join(', ')}`);
    }
  }
}

const commands = {
  validate: [[1], {}, validate],
  publish: [[2], { roundId: 'value' }, publish],
  build: [[2], { out: 'value' }, build],
  serve: [[2], { port: 'value', keep: 'flag', 'timeout-min': 'value' }, serve],
  submit: [[2], {}, submit],
  chat: [[2], {}, chat],
  'from-chat': [[3], {}, fromChat],
  status: [[0, 1], {}, status],
};

async function main(args) {
  const leading = args[0] === '--root' ? args.splice(0, 2) : args[0]?.startsWith('--root=') ? args.splice(0, 1) : [];
  const command = args.shift();
  requireValid(Object.hasOwn(commands, command), `Unknown command: ${command ?? '(missing)'}. Commands: ${Object.keys(commands).join(', ')}`);
  const [count, options, run] = commands[command];
  const { positionals, values } = parseArgs([...leading, ...args], options, count);
  const needsRoot = command !== 'validate';
  await run(positionals, values, needsRoot ? findRoot(values.root) : null);
}

try {
  await main(process.argv.slice(2));
} catch (error) {
  console.error(error.message);
  process.exitCode = error instanceof FactoryError ? error.code : 2;
}
