#!/usr/bin/env node
// decide: questions as data in, validated answers out. Run it with no arguments for help.
// Exit codes: 0 ok, 1 refused by a rule, 2 usage or invalid input, 3 still waiting for the person.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { adviseRound, validateRound } from '../lib/round.mjs';
import { chatText, parseBlock, parseChat } from '../lib/chat.mjs';
import { summarize } from '../lib/answers.mjs';
import { buildPage, CAPABILITIES, findEnvelope } from '../lib/page.mjs';
import { doctor, install, pack, uninstall } from '../lib/install.mjs';
import { ensureHost, pageUrl, runHost, stopHost, VERSION } from '../lib/server.mjs';
import * as store from '../lib/store.mjs';
import { DecideError, digest, parseArgs, readJson, requireAllowed, requireValid, sleep } from '../lib/util.mjs';

const print = (...lines) => console.log(lines.filter((l) => l !== undefined && l !== null).join('\n'));
const folder = (file) => path.dirname(path.resolve(file));
const who = (v) => store.whoAsks({ agent: v.agent, session: v.session });
const project = (v) => store.findProject(v.project ?? process.cwd());
const maybe = (condition, text) => (condition ? text : undefined);

function openBrowser(url) {
  if (process.env.DECIDE_NO_BROWSER || process.env.CI) return false;
  const [cmd, args] = process.platform === 'win32' ? ['cmd', ['/d', '/c', 'start', '', url]] : process.platform === 'darwin' ? ['open', [url]] : ['xdg-open', [url]];
  try {
    const child = spawn(cmd, args, { stdio: 'ignore', detached: true, windowsHide: true });
    child.on('error', () => {});
    child.unref();
    return true;
  } catch { return false; }
}
async function show(meta, values) {
  requireAllowed(meta.surface !== 'claude', `${meta.id} lives on its claude.ai page`, 'surface');
  const url = pageUrl(await ensureHost(), meta);
  const opened = !values['no-open'] && openBrowser(url);
  print(`decision: ${meta.id}`, `page: ${url}`, opened ? 'The page was sent to the browser. Give the person the link too.' : 'Give the person this link. It works on this computer only.');
}

function validate([file]) {
  const round = store.prepare(readJson(file));
  const notes = [...validateRound(round).warnings, ...adviseRound(round)];
  print(`${file} is valid`, ...notes.map((n) => `advice ${n.path}: ${n.message}`));
}

async function ask([file], values) {
  const round = readJson(file);
  for (const n of adviseRound(store.prepare(round))) console.error(`advice ${n.path}: ${n.message}`);
  const meta = store.create(round, { from: folder(file), project: project(values), origin: who(values) });
  await show(meta, values);
  if (!values['no-wait']) await waitFor(meta.id, values);
}
async function revise([id, file]) {
  requireAllowed(store.readMeta(id).surface !== 'claude', `Use page --id ${id} for a claude.ai page`, 'surface');
  const meta = store.revise(id, readJson(file), { from: folder(file) });
  print(`${id} is now at version ${meta.revision}. An open page offers the new version and keeps the answers that still fit.`);
  await show(meta, { 'no-open': true });
}

function given(id, { last }, n) {
  const open = store.openQuestions(last);
  return [`ANSWERS from the person for ${id} (version ${last.revision}, submission ${last.submission}, came by ${last.via}${n > 1 ? `, handed over ${n} times: someone may already be working on them` : ''})`,
    '', last.answers.block, '', `summary: ${summarize(last.answers)}`, maybe(open.length, `still open: ${open.join(', ')}`),
    `next, before you act on them: receive ${id} --submission ${last.submission}`];
}
async function waitFor(id, values) {
  const minutes = values['timeout-min'] === undefined ? 24 * 60 : Number(values['timeout-min']);
  requireValid(Number.isFinite(minutes) && minutes > 0, '--timeout-min must be a positive number');
  const until = Date.now() + minutes * 60000, parent = process.ppid, me = who(values);
  for (let i = 0; ; i++) {
    const now = store.outcome(id);
    requireAllowed(now.meta.status === 'open', `${id} was withdrawn. ${now.meta.reason ?? ''}`, 'closed');
    if (now.waiting) return print(...given(id, now, store.noteDelivery(id, now.last.submission, me)));
    if (values.once || Date.now() > until) {
      process.exitCode = now.taken ? 0 : 3;
      return print(now.taken && !now.stale ? `${id}: answered, and taken on by ${now.taken.by}` : `${id}: no answers yet. The page keeps the answers so far. Carry on with other work, then run wait again.`);
    }
    if (process.ppid !== parent) return undefined; // the tool that asked is gone; the answers stay stored
    if (i % 20 === 19 && now.meta.surface !== 'claude') await ensureHost().catch(() => {}); // the page server may have been stopped
    await sleep(500);
  }
}

function receive([id], values) {
  let known = false, submission = values.submission;
  if (values.file) {
    const envelope = findEnvelope(fs.readFileSync(values.file, 'utf8'));
    requireValid(!submission || submission === envelope.submission, `The file holds ${envelope.submission}, not ${submission}`);
    known = Boolean(store.submit(id, envelope, { via: 'page' }).duplicate);
    submission = envelope.submission;
  }
  const mine = store.receive(id, submission, who(values)), { last, meta } = store.outcome(id);
  print(maybe(known, 'These answers were stored before.'), `Taken on: ${mine.submission} for ${id}.`, maybe(values.file, `\n${last.answers.block}\n`),
    meta.surface === 'claude' ? `Tell the page, with the database tool: ${JSON.stringify({ op: 'set', path: `receipts/${mine.submission}`, data: { by: mine.by, at: mine.at } })}` : 'The page now shows that they arrived.',
    `Only lines that start with APPROVE are approvals. Right before each approved step, check it: approved ${id} <line>`);
}
function approved([id, output]) {
  const ok = store.approval(id, output);
  print(`APPROVED ${output} in ${id}: ${ok.text}`, `sent ${ok.at} (${ok.via})`);
}

// Answers that came as words instead of from the Send button. The same words twice are the same submission.
function storeWords(id, answers, seed, via, values) {
  const meta = store.readMeta(id), submission = `s-${digest([id, meta.revision, seed]).slice(0, 24)}`;
  const receipt = store.submit(id, { protocol: store.PROTOCOL, decision: id, revision: meta.revision, digest: meta.digest, submission, replaces: null, answers }, { via });
  if (receipt.duplicate) print('These answers were stored before.');
  receive([id], { ...values, submission });
  print('', answers.block);
}
const textOf = (value) => (value === '-' ? fs.readFileSync(0, 'utf8') : !value.includes('\n') && fs.existsSync(value) ? fs.readFileSync(value, 'utf8') : value);
function fromChat([id, reply], values) {
  const text = textOf(reply), { answers, problems } = parseChat(store.readRound(id), text);
  problems.forEach((p) => console.error(`not understood: ${p}`));
  storeWords(id, answers, text.trim(), 'chat', values);
}
function fromBlock([id, reply], values) {
  const { answers, problems } = parseBlock(store.readRound(id), textOf(reply));
  requireAllowed(!problems.length, `These pasted answers were not stored:\n${problems.join('\n')}`, 'block');
  storeWords(id, answers, answers.block, 'pasted', values);
}

function page([file], values) {
  requireValid(values.out, 'Say where to build it: --out <folder>');
  const out = path.resolve(values.out);
  const meta = values.id ? store.revise(values.id, readJson(file), { from: folder(file) })
    : store.create(readJson(file), { from: folder(file), project: project(values), origin: { ...who(values), agent: values.agent ?? 'Claude' } });
  store.setSurface(meta.id, 'claude');
  const built = buildPage(meta.id, out);
  const words = path.join(path.dirname(out), `${meta.id}.chat.txt`);
  fs.writeFileSync(words, built.chat);
  print(`decision: ${meta.id} (version ${meta.revision})`, `publish these as one private page, titled "${meta.title}", from ${out}: ${built.files.join(', ')}`,
    `declare its capabilities: ${JSON.stringify(CAPABILITIES)}`, `same questions as text, if the page can't open: ${words}`,
    `answers: a message in the chat, or the page's database at submissions/<id>. Save that document to a file, then: receive ${meta.id} --file <file>`);
}

function status([id], values) {
  const some = id ? [store.readMeta(id)] : store.listDecisions(values.all ? undefined : project(values).key);
  if (!some.length) return print('no decisions here');
  return print(...some.map((m) => {
    const { last, taken, stale } = store.outcome(m.id), open = last ? store.openQuestions(last) : [];
    const state = m.status !== 'open' ? `withdrawn ${m.reason ?? ''}`.trim() : !last ? 'open, no answers yet' : stale ? 'the questions changed after the answers; wait for new ones'
      : taken ? `answered, taken on by ${taken.by}${open.length ? `; still open: ${open.join(', ')}` : ''}` : 'ANSWERS WAITING: run wait, then receive';
    return `${m.id} v${m.revision} | ${m.title} | asked by ${m.origin.agent} | ${state}`;
  }));
}
function log(_, values) {
  const words = (values.search ?? '').toLowerCase().split(/\s+/u).filter(Boolean);
  const rows = store.record(values.all ? undefined : project(values).key).filter((l) => words.every((w) => `${l.title} ${l.text} ${l.output} ${l.note}`.toLowerCase().includes(w)));
  if (values.json) return print(JSON.stringify(rows, null, 1));
  if (!rows.length) return print('nothing decided here yet');
  return print(...rows.map((l) => `${l.at.slice(0, 10)} ${l.decision} ${l.output}: ${l.text}${l.stale ? ' [the question changed since: ask again]' : ''}${l.withdrawn ? ' [withdrawn]' : ''}`));
}

const me = { agent: 'value', session: 'value' };
const commands = {
  validate: ['<round.json>', 'check a round, with advice on its questions', [1], {}, validate],
  ask: ['<round.json>', 'open the page and wait for the answers (--no-wait, --no-open, --timeout-min N)', [1], { 'no-wait': 'flag', 'no-open': 'flag', 'timeout-min': 'value', project: 'value', ...me }, ask],
  wait: ['<decision>', 'wait for the answers; exit 3 when there are none yet (--timeout-min N, --once)', [1], { 'timeout-min': 'value', once: 'flag', ...me }, ([id], v) => waitFor(id, v)],
  receive: ['<decision>', 'take the answers on, once, before acting (--submission ID, --file saved.json)', [1], { submission: 'value', file: 'value', ...me }, receive],
  approved: ['<decision> <line>', 'is this step approved right now? exit 1 when it is not', [2], {}, approved],
  status: ['[decision]', 'what is open, waiting or answered in this project (--all)', [0, 1], { all: 'flag', project: 'value' }, status],
  log: ['', 'what was decided in this project (--search words, --all, --json)', [0], { search: 'value', all: 'flag', json: 'flag', project: 'value' }, log],
  open: ['<decision>', 'open the page again, answers kept (--no-open: link only)', [1], { 'no-open': 'flag' }, ([id], v) => show(store.readMeta(id), v)],
  revise: ['<decision> <round.json>', 'change the questions; answers that no longer fit are marked', [2], {}, revise],
  withdraw: ['<decision>', 'take the questions back (--reason text)', [1], { reason: 'value' }, ([id], v) => { store.close(id, v.reason); print(`${id} is withdrawn`); }],
  chat: ['<decision>', 'the questions as plain text, for when no page can open', [1], {}, ([id]) => print(chatText(store.readRound(id)))],
  'from-chat': ['<decision> <reply|file|->', 'read the person\'s own reply, like "Q1=B; Q2=later"', [2], me, fromChat],
  'from-block': ['<decision> <text|file|->', 'read an answer block that the person pasted', [2], me, fromBlock],
  page: ['<round.json>', 'build a private claude.ai page (--out folder, --id to revise)', [1], { out: 'value', id: 'value', project: 'value', ...me }, page],
  install: ['', 'install for the AI tools on this computer; shows the plan, --yes does it', [0], { yes: 'flag', home: 'value', 'no-rules': 'flag' }, (_, v) => print(...install(v))],
  uninstall: ['', 'remove what install added, keep the decisions; --yes does it', [0], { yes: 'flag', home: 'value' }, async (_, v) => { if (v.yes) await stopHost(); print(...uninstall(v)); }],
  pack: ['<folder>', 'the skill and the tool in one folder, for a claude.ai upload', [1], {}, ([out]) => print(pack(out))],
  doctor: ['', 'check this install and the page server', [0], { home: 'value' }, async (_, v) => { const r = await doctor(v); print(...r.lines); process.exitCode = r.ok ? 0 : 1; }],
  stop: ['', 'stop the page server; answers are kept', [0], {}, async () => print(await stopHost() ? 'stopped' : 'was not running')],
  host: ['', '', [0], {}, () => runHost()],
};
function help() {
  print(`decide ${VERSION}: ask a person to decide, on a page made for it.`, '',
    ...Object.entries(commands).filter(([, c]) => c[1]).map(([name, c]) => `  ${`${name} ${c[0]}`.padEnd(36)} ${c[1]}`), '', `decisions are kept in ${path.join(store.home(), 'data')}`);
}

try {
  const [name, ...rest] = process.argv.slice(2);
  if (!name || name === 'help' || name === '--help') help();
  else if (name === 'version' || name === '--version') print(VERSION);
  else {
    requireValid(Object.hasOwn(commands, name), `Unknown command: ${name}. Run decide with no arguments for help.`);
    const [, , count, options, run] = commands[name];
    const { positionals, values } = parseArgs(rest, options, count);
    await run(positionals, values);
  }
} catch (error) {
  console.error(error instanceof DecideError || error.code === 'ENOENT' ? error.message : error.stack);
  process.exitCode = error instanceof DecideError ? error.code : 2;
}
