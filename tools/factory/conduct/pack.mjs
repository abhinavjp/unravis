import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { approved } from './autonomy.mjs';
import { compactShadowLog, formatShadowReport, realityFromFacts, reportShadow, shadowDir } from './shadow.mjs';
import { runCommand } from '../lib/control.mjs';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';
import { observe } from '../observe/index.mjs';
import { createRunner } from '../observe/lib.mjs';

const defaultOut = 'docs/factory/vision/evidence';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const day = 86400000;
const hash = (text) => createHash('sha256').update(text).digest('hex');
const validHash = (value) => /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value ?? '');

function git(run, root, args) {
  const result = run('git', args, root);
  if (result.error || result.status !== 0 || typeof result.stdout !== 'string') throw new Error(`Cannot read git ${args[0]}`);
  return result.stdout;
}

function subject(level, root, run) {
  const selected = paths.slice(0, level === 1 ? 2 : 4);
  if (git(run, root, ['status', '--porcelain', '--untracked-files=all', '--', ...selected]) !== '') {
    throw new Error('Evidence subject has uncommitted changes; commit the code before collecting evidence');
  }
  const trees = Object.fromEntries(selected.map((file) => {
    const tree = git(run, root, ['rev-parse', `HEAD:${file}`]).trim();
    if (!validHash(tree)) throw new Error(`Cannot read tree hash for ${file}`);
    return [file, tree];
  }));
  return { paths: selected, treeHash: trees };
}

function write(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = path.join(path.dirname(file), `.${path.basename(file)}.${randomUUID()}.tmp`);
  try {
    fs.writeFileSync(temp, data, { flag: 'wx' });
    fs.renameSync(temp, file);
  } finally { fs.rmSync(temp, { force: true }); }
}

function counts(report, rule) {
  const times = report.rows.map((row) => Date.parse(row.timestamp));
  const days = new Set(report.rows.map((row) => row.timestamp.slice(0, 10))).size;
  const bounds = times.reduce((range, time) => ({ min: Math.min(range.min, time), max: Math.max(range.max, time) }),
    { min: Infinity, max: -Infinity });
  const span = times.length ? bounds.max - bounds.min : 0;
  if (times.length < 100) throw new Error(`Shadow has ${times.length} rows; at least 100 rows are required`);
  if (rule === 'seven-day' && days < 7) throw new Error(`Shadow has ${days} distinct days; at least 7 days are required`);
  const needed = rule === 'seven-day' ? 7 * day : day;
  if (span < needed) throw new Error(`Shadow spans ${(span / day).toFixed(2)} days; at least ${rule === 'seven-day' ? '7 days' : '24 hours'} are required`);
  if (report.falseAdvances !== 0) throw new Error(`Shadow contains ${report.falseAdvances} false advances`);
  return { passes: times.length, distinctDays: days, windowDays: span / day };
}

function replayEvidence(out, root, run, expectedSha = null) {
  let report;
  let replayText;
  try { replayText = fs.readFileSync(path.join(out, 'replay-report.json'), 'utf8'); report = JSON.parse(replayText); } catch {
    throw new Error('Replay report JSON is missing or unreadable');
  }
  if (!fs.existsSync(path.join(out, 'replay-report.md'))) throw new Error('Replay report Markdown is missing');
  const head = git(run, root, ['rev-parse', 'origin/develop']).trim();
  // At draft time the replay must be of the current develop tip. At finalize the owner's approving round has moved the tip,
  // so the report must be the very file the draft hashed and its base must still be part of develop.
  if (expectedSha !== null && hash(replayText) !== expectedSha) throw new Error('Replay report changed since the evidence draft');
  if (expectedSha !== null) {
    const ancestor = run('git', ['merge-base', '--is-ancestor', report.base, 'origin/develop'], root);
    if (ancestor.error || ancestor.status !== 0) throw new Error('Replay base is not part of develop');
  }
  if (!validHash(head) || (expectedSha === null && report.base !== head) || !Number.isSafeInteger(report.requested) || report.requested < 1 ||
      !Number.isSafeInteger(report.reviewed) || report.reviewed < 0 || report.reviewed > report.requested ||
      !['matched', 'mismatched', 'unverifiable'].every((key) => Number.isSafeInteger(report[key]) && report[key] >= 0) ||
      report.matched + report.mismatched + report.unverifiable !== report.reviewed ||
      !Array.isArray(report.results) || report.results.length !== report.reviewed ||
      !['matched', 'mismatched', 'unverifiable'].every((key) =>
        report.results.filter((entry) => entry?.result === key).length === report[key])) throw new Error('Replay report is invalid or stale');
  if (report.mismatched) throw new Error(`Replay contains ${report.mismatched} false advances`);
  return report;
}

async function liveFacts(root) {
  const runner = createRunner();
  return observe({ runner: {
    git: (args) => runner.git(args, { cwd: root, windowsHide: true }),
    gh: (args) => runner.gh(args, { cwd: root, windowsHide: true }),
    fetch: runner.fetch,
  } });
}

export async function pack({ level, directory, out = defaultOut, rule = 'seven-day', finalize = false, round, from } = {},
  { root = process.cwd(), run = runCommand, getFacts = liveFacts, reality = realityFromFacts, now = Date.now } = {}) {
  if (!['seven-day', 'replay-24h'].includes(rule)) throw new Error('Rule must be seven-day or replay-24h');
  const dest = path.resolve(root, out);
  const draft = path.join(dest, 'autonomy-l1.draft.json');
  const final = path.join(dest, 'autonomy-l1.json');
  if (finalize) {
    if (level !== undefined && level !== 1) throw new Error('Finalize applies only to L1');
    if (fs.existsSync(final)) throw new Error('Final L1 evidence already exists; it will not be overwritten');
    if (!approved(round, root, run)) throw new Error('A committed round approving FAC-L1 is required');
    let evidence;
    try { evidence = JSON.parse(fs.readFileSync(draft, 'utf8')); } catch { throw new Error('L1 draft is missing or unreadable'); }
    const current = subject(1, root, run);
    if (JSON.stringify(evidence.subject) !== JSON.stringify(current)) throw new Error('L1 draft subject is stale');
    let log;
    try { log = fs.readFileSync(path.join(dest, 'shadow-log.jsonl'), 'utf8'); } catch { throw new Error('Shadow log is missing'); }
    if (hash(log) !== evidence.shadowLogSha256 || evidence.ownerRound !== null || Object.hasOwn(evidence, 'ownerDecision')) {
      throw new Error('L1 draft or shadow log is invalid');
    }
    const rows = log.trimEnd().split('\n').map((line) => JSON.parse(line));
    if (rows.some((row) => !Number.isSafeInteger(row.falseAdvances) || row.falseAdvances < 0 ||
      typeof row.timestamp !== 'string' || !Number.isFinite(Date.parse(row.timestamp)) ||
      new Date(row.timestamp).toISOString() !== row.timestamp || Date.parse(row.timestamp) > now()) ||
      new Set(rows.map((row) => row.timestamp)).size !== rows.length) throw new Error('Shadow log is invalid');
    counts({ rows, falseAdvances: rows.reduce((sum, row) => sum + row.falseAdvances, 0) }, evidence.rule);
    if (evidence.rule === 'replay-24h') replayEvidence(dest, root, run, evidence.replaySha256 ?? '');
    if (!['seven-day', 'replay-24h'].includes(evidence.rule) || !fs.existsSync(path.join(dest, 'shadow-week-report.md'))) {
      throw new Error('L1 draft rule or report is invalid');
    }
    write(draft, `${JSON.stringify({ ...evidence, ownerRound: round }, null, 2)}\n`);
    // Linking is exclusive even if another process creates the final after our check.
    fs.linkSync(draft, final);
    fs.unlinkSync(draft);
    return `Finalized L1 evidence for ${round}${evidence.rule === 'replay-24h' ? '' : ''}`;
  }
  if (![1, 2].includes(level)) throw new Error('Level must be 1 or 2');
  if (round !== undefined) throw new Error('--round requires --finalize');
  if (fs.existsSync(path.join(dest, `autonomy-l${level}.json`))) {
    throw new Error(`Final L${level} evidence already exists; its supporting files will not be overwritten`);
  }
  const bound = subject(level, root, run);
  if (level === 2) {
    let result = run(process.execPath, ['--test', 'tools/factory/dispatch'], root);
    // Node 22 treats a directory argument as a module. Retry only that specific
    // loader failure, with the dispatcher test files explicitly enumerated.
    if (result.status !== 0 && /Cannot find module .*tools[\\/]+factory[\\/]+dispatch['"]/u.test(result.stdout ?? '') &&
        /^# Subtest: tools[\\/]+factory[\\/]+dispatch\s*$/mu.test(result.stdout ?? '')) {
      const folder = path.join(root, 'tools/factory/dispatch');
      const files = fs.readdirSync(folder, { recursive: true, withFileTypes: true })
        .filter((entry) => entry.isFile() && (/^test-.*\.mjs$/u.test(entry.name) || /\.test\.mjs$/u.test(entry.name)))
        .map((entry) => path.relative(root, path.join(entry.parentPath, entry.name))).sort();
      if (!files.length) throw new Error('No dispatcher test files found');
      result = run(process.execPath, ['--test', ...files], root);
    }
    // The verifier treats "# todo" as a directive, including Node's harmless
    // zero-count summary. Omit only that summary, never a real TODO directive.
    const tap = (result.stdout ?? '').replace(/^# todo 0\r?\n/gmu, '');
    const tree = bound.treeHash['tools/factory/dispatch'];
    const content = `${tap}${tap.endsWith('\n') ? '' : '\n'}tree: ${tree}\n`;
    write(path.join(dest, 'dispatcher-result.tap'), content);
    if (result.error || result.status !== 0 || !/^# pass [1-9]\d*\s*$/mu.test(tap) ||
        !/^# fail 0\s*$/mu.test(tap) || !/^ok \d+ - /mu.test(tap) || /^not ok\b/mu.test(tap) ||
        /#\s*(?:SKIP|TODO)\b/iu.test(tap) || /^tree:/mu.test(tap)) throw new Error('Dispatcher tests failed or produced incomplete TAP');
    if (JSON.stringify(bound) !== JSON.stringify(subject(level, root, run))) throw new Error('Evidence subject changed during dispatcher tests');
    const ref = path.relative(root, path.join(dest, 'dispatcher-result.tap')).split(path.sep).join('/');
    write(path.join(dest, 'autonomy-l2.draft.json'), `${JSON.stringify({ subject: bound,
      dispatcherResult: { path: ref, sha256: hash(content), treeHash: tree } }, null, 2)}\n`);
    return 'L2 draft created; final evidence was not changed';
  }
  const facts = await getFacts(root);
  const observed = reality(facts);
  const asOf = new Date(now()).toISOString();
  const dir = directory ? path.resolve(root, directory) : shadowDir();
  let days = [];
  try { days = fs.readdirSync(dir).filter((name) => /^\d{4}-\d\d-\d\d\.jsonl$/u.test(name)).sort(); }
  catch (error) { if (error.code !== 'ENOENT') throw error; }
  let windowFrom = null;
  if (from !== undefined) {
    windowFrom = Date.parse(from);
    if (typeof from !== 'string' || !/^\d{4}-\d\d-\d\dT/u.test(from) || !Number.isFinite(windowFrom) || windowFrom >= Date.parse(asOf)) {
      throw new Error('from must be an ISO timestamp before now');
    }
  }
  const earliest = Math.min(Date.parse(asOf) - 1,
    Math.max(Date.parse(`${days[0]?.slice(0, 10)}T00:00:00.000Z`) || Date.parse(asOf) - day,
      Date.parse(asOf) - 30 * day, windowFrom ?? -Infinity));
  const through = observed.complete === true ? asOf : null;
  const args = { directory: dir, from: new Date(earliest).toISOString(), to: asOf, asOf,
    reality: observed.events, realityCompleteThrough: through };
  let report = reportShadow(args);
  if (report.rows.length) {
    args.from = report.rows[0].timestamp;
    args.to = new Date(Date.parse(report.rows.at(-1).timestamp) + 1).toISOString();
    report = reportShadow(args);
  }
  // Zero false advances is a claim about planned advances. Under replay-24h a window without any needs no reality coverage, so the
  // hash-chained rows alone prove it; chain breaks and malformed lines still refuse via report.complete.
  const realityRequired = rule !== 'replay-24h' || report.advancePlans > 0;
  if (!realityRequired && observed.complete !== true) {
    args.realityCompleteThrough = asOf;
    report = reportShadow(args);
  }
  const coverage = observed.complete === true ? 'complete'
    : realityRequired ? 'unknown, counts are partial' : 'not needed, the window contains no planned advances';
  const unknownRows = rule === 'replay-24h' && !realityRequired
    ? `Rows with unknown gate results: ${report.incompletePasses} of ${report.passes}. Planned advances in the window: 0. ` +
      'The shadow log proves steady running only; correctness rests on replay-report.json.\n' : '';
  write(path.join(dest, 'shadow-week-report.md'), `${formatShadowReport(report)}\nReality coverage: ${coverage}\n${unknownRows}` +
    (windowFrom === null ? '' : `Window start chosen by the operator: ${new Date(windowFrom).toISOString()}.\n`));
  const totals = counts(report, rule);
  const replay = rule === 'replay-24h' ? replayEvidence(dest, root, run) : null;
  const replayText = replay ? fs.readFileSync(path.join(dest, 'replay-report.json'), 'utf8') : null;
  if (realityRequired && observed.complete !== true) throw new Error('Shadow reality coverage is unknown; zero false advances cannot be proven');
  const log = compactShadowLog(report, rule === 'replay-24h' && !realityRequired ? { steady: true } : {});
  if (JSON.stringify(bound) !== JSON.stringify(subject(1, root, run))) throw new Error('Evidence subject changed during shadow report');
  write(path.join(dest, 'shadow-log.jsonl'), log);
  write(draft, `${JSON.stringify({ subject: bound, ...totals, advancePlans: report.advancePlans, realityRequired, incompleteRows: report.incompletePasses, rule, ...(windowFrom === null ? {} : { windowFrom: new Date(windowFrom).toISOString() }), ...(replayText ? { replaySha256: hash(replayText) } : {}), shadowLogSha256: hash(log),
    falseAdvances: report.falseAdvances, ownerRound: null }, null, 2)}\n`);
  return `L1 draft created${replay ? `; replay: ${replay.matched} matched (${replay.synthetic} on synthetic items), ${replay.unverifiable} unverifiable (not passes)` : ''}`;
}

export async function main(args) {
  const { values } = parseArgs(args, { level: 'value', 'shadow-dir': 'value', out: 'value', rule: 'value', from: 'value',
    finalize: 'flag', round: 'value' }, [0]);
  if (values.level !== undefined && !/^[12]$/u.test(values.level)) throw new Error('Level must be 1 or 2');
  const root = findRoot(values.root);
  const run = (command, argv, cwd) => command === process.execPath
    ? spawnSync(command, argv, { cwd, encoding: 'utf8', windowsHide: true, timeout: 300000, maxBuffer: 32 * 1024 * 1024 })
    : runCommand(command, argv, cwd);
  return pack({ level: values.level === undefined ? undefined : Number(values.level), directory: values['shadow-dir'],
    out: values.out, rule: values.rule, from: values.from, finalize: values.finalize, round: values.round }, { root, run });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((message) => console.log(message)).catch((error) => {
    console.error(error.message);
    process.exitCode = 1;
  });
}
