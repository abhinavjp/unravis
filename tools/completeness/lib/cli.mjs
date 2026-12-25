import { readFileSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { analyze, emptyAnalysis, itemContext } from './analyze.mjs';
import { BACKLOG, FRAGMENTS, isCalendarDate, NOTES } from './backlog.mjs';
import { consumerFile, consumerRoots, registrationFile, scanRoots } from './capabilities.mjs';
import { ALLOW, ENTRYPOINTS, FACTORY_DOCS, GROUP_CHECK, prepareFactory, REACH } from './factory.mjs';
import { diffLines, diffNames, git, repository, revision, worktreeStatus } from './repository.mjs';
import { testVerdicts } from './specs.mjs';

const BASELINE = 'tools/completeness/baseline.json';
const RULES = 'tools/completeness/rules.json';
const inputs = [BACKLOG, NOTES, ALLOW, ENTRYPOINTS, REACH, GROUP_CHECK, ...FACTORY_DOCS];
const fragmentFile = (file) => /^docs\/whatsnew\/fragments\/[^/]+\.json$/.test(file);
// specEvidence looks for sibling Go specs in this list, so test files must be in it.
const goTestFile = (file) => file.endsWith('_test.go');
const goRoots = ['internal', 'cmd', 'tools']; // where named specs live; a root-package sibling would be missed (fails closed)
const relevant = (file) => inputs.includes(file) || fragmentFile(file) || registrationFile(file)
  || consumerFile(file) || /(?:_test\.go$|^tools\/e2e\/specs\/[^/]+\.spec\.ts$)/.test(file);

export function parseArgs(args) {
  const options = { mode: 'agent', base: 'origin/develop', root: process.cwd() };
  const values = { mode: 'mode', base: 'base', head: 'head', 'pr-body-file': 'prBodyFile', root: 'root', today: 'today' };
  const switches = { json: 'json', 'run-tests': 'runTests', 'check-baseline': 'checkBaseline', 'update-baseline': 'updateBaseline', static: 'staticOnly' };
  for (let index = 0; index < args.length; index++) {
    const key = args[index].slice(2);
    if (!args[index].startsWith('--')) throw new Error('Unknown argument ' + args[index]);
    if (Object.hasOwn(values, key)) {
      const value = args[++index];
      if (!value || value.startsWith('--')) throw new Error('Missing value for --' + key);
      options[values[key]] = value;
    } else if (Object.hasOwn(switches, key)) options[switches[key]] = true;
    else throw new Error('Unknown option --' + key);
  }
  if (!['agent', 'pr', 'release'].includes(options.mode)) throw new Error('Choose --mode agent, pr or release');
  if (options.today && !isCalendarDate(options.today)) throw new Error('Choose a valid --today YYYY-MM-DD');
  if (options.checkBaseline && options.updateBaseline) throw new Error('Use one baseline operation at a time');
  options.root = resolve(options.root);
  return options;
}

function baselineOf(text) {
  if (text === undefined) return {};
  const data = JSON.parse(text);
  if (data.schema !== 1 || !data.gaps || Array.isArray(data.gaps) || typeof data.gaps !== 'object') {
    throw new Error('Invalid completeness baseline schema');
  }
  for (const [id, gap] of Object.entries(data.gaps)) {
    if (id !== gap?.rule + ':' + gap?.subject || !/^R[1-6]$/.test(gap?.rule)
      || typeof gap?.note !== 'string') throw new Error('Invalid completeness baseline gap ' + id);
  }
  return data.gaps;
}

function rulesOf(text) {
  if (text === undefined) return [];
  const data = JSON.parse(text);
  if (!data.version || typeof data.version !== 'string' || !Array.isArray(data.rules)
    || data.rules.some((rule) => typeof rule !== 'string')) throw new Error('Invalid completeness rules schema');
  return data.rules;
}

function ratchet(options, env) {
  const { root, base } = options;
  const previous = repository(root, revision(root, base));
  const current = repository(root, options.head && options.head !== 'WORKTREE' ? revision(root, options.head) : 'WORKTREE');
  // No baseline on the base yet: this change introduces the gates and seeds the baseline once.
  if (previous.read(BASELINE) === undefined) return [];
  const oldGaps = baselineOf(previous.read(BASELINE));
  const oldRules = rulesOf(previous.read(RULES));
  const newGaps = baselineOf(current.read(BASELINE));
  const newRules = new Set(rulesOf(current.read(RULES)));
  const problems = [
    ...Object.keys(newGaps).filter((id) => !Object.hasOwn(oldGaps, id)).sort()
      .map((id) => 'Why does the baseline add ' + id + '? Remove the gap or get a gate-change approval.'),
    ...oldRules.filter((id) => !newRules.has(id)).sort()
      .map((id) => 'Why was ' + id + ' removed? Restore the rule or get a gate-change approval.'),
  ];
  return env.COMPLETENESS_GATE_CHANGE === '1' ? [] : problems;
}

export function formatQuestions(result) {
  return result.questions.flatMap((finding, index) => [
    (index + 1) + '. ' + finding.question + ' [' + finding.id + ']',
    '   ' + finding.note,
    '   To close: ' + finding.close,
    '   ' + finding.factory,
  ]).join('\n');
}

export async function scan(options, dependencies = {}) {
  const { root, mode, staticOnly = false } = options;
  const selected = options.head ?? (mode === 'agent' ? 'WORKTREE' : 'HEAD');
  const head = selected === 'WORKTREE' ? selected : revision(root, selected);
  let base;
  let diff;
  if (mode !== 'release') {
    base = mode === 'agent'
      ? git(root, ['merge-base', '--', options.base, head === 'WORKTREE' ? 'HEAD' : head]).toString().trim()
      : revision(root, options.base);
    const status = mode === 'agent' && head === 'WORKTREE' ? worktreeStatus(root, base, relevant) : undefined;
    if (status?.irrelevant) return emptyAnalysis;
    diff = diffNames(root, base, head, status?.untracked);
    if (!diff.files.some(relevant)) return emptyAnalysis;
  }

  const repo = repository(root, head);
  const previous = base ? repository(root, base) : undefined;
  try {
    const days = options.today ?? git(root, ['show', '-s', '--format=%cs', head === 'WORKTREE' ? 'HEAD' : head]).toString().trim();
    const listed = repo.list([...new Set([...scanRoots, ...consumerRoots, FRAGMENTS, ...goRoots])]);
    const changedPaths = new Set(diff?.files);
    const files = listed.filter((file) => (registrationFile(file) || consumerFile(file) || fragmentFile(file) || goTestFile(file))
      && (head !== 'WORKTREE' || (diff && !changedPaths.has(file)) || repo.has(file)));
    const fragments = files.filter(fragmentFile);
    const changedFiles = diff?.files.filter(relevant) ?? [];
    const changed = diff ? diffLines(root, base, head, changedFiles, diff.untracked) : new Map();
    const previousFiles = changedFiles.some(registrationFile) ? previous.list(scanRoots).filter(registrationFile) : [];
    // Also what the rules open by name: one read for all of it, not one git process each.
    const named = head === 'WORKTREE' ? [] : repo.list(['tools/e2e/specs', BASELINE, ...inputs]);
    repo.prefetch([...files, ...named]);
    previous?.prefetch(previousFiles);
    const input = {
      mode, read: repo.read, files, changed, previousRead: previous?.read, previousFiles,
      today: days, fragments, baseline: baselineOf(repo.read(BASELINE)),
      prBody: options.prBodyFile ? readFileSync(resolve(options.prBodyFile), 'utf8') : '',
    };
    const { items, scope, specScope, specs } = itemContext(input);
    input.factory = await prepareFactory(repo, { items, scope, release: mode === 'release', today: days, fragments });
    const plans = [...specs].filter(([id, spec]) => !spec.problem && items.some((item) => item.id === id && specScope(item)));
    if (!staticOnly && plans.length) {
      const executionBase = () => revision(root, options.base, true);
      input.verdicts = testVerdicts(plans, {
        ...repo,
        changedFiles: () => {
          const baseline = base ?? executionBase();
          return diff?.files ?? (baseline ? diffNames(root, baseline, head).files : repo.list([]));
        },
      }, { ...dependencies, execute: mode === 'release' || (mode === 'pr' && options.runTests), useCache: mode === 'agent' });
    }
    return { ...analyze(input), factory: input.factory.sources, factoryDocs: input.factory.docs, specRuns: input.verdicts?.evidence };
  } finally {
    repo.dispose();
  }
}

export async function runCli(args, { env = process.env, out = console.log } = {}) {
  const options = parseArgs(args);
  if (options.checkBaseline) {
    const problems = ratchet(options, env);
    if (options.json) out(JSON.stringify({ questions: problems }, null, 2));
    else if (problems.length) out(problems.map((question, index) => (index + 1) + '. ' + question).join('\n'));
    return problems.length ? 1 : 0;
  }
  if (options.updateBaseline) {
    const scanOptions = { ...options, mode: 'release', head: options.head ?? 'WORKTREE', staticOnly: true };
    const { findings } = await scan(scanOptions);
    const current = baselineOf(repository(options.root, 'WORKTREE').read(BASELINE));
    const gaps = Object.fromEntries(findings.map(({ id, rule, subject, note }) => [id, { rule, subject, note }]));
    const added = Object.keys(gaps).filter((id) => !Object.hasOwn(current, id));
    if (added.length && env.COMPLETENESS_ALLOW_BASELINE_GROWTH !== '1') {
      if (options.json) out(JSON.stringify({ updated: false, added }, null, 2));
      else out('Baseline growth refused for ' + added.length + ' new gap(s).');
      return 1;
    }
    writeFileSync(join(options.root, BASELINE), JSON.stringify({ schema: 1, gaps }, null, 2) + '\n');
    if (options.json) out(JSON.stringify({ updated: true, total: findings.length, added }, null, 2));
    else out('Updated completeness baseline with ' + findings.length + ' gap(s).');
    return 0;
  }
  const result = await scan(options);
  if (options.json) {
    const { items, ...json } = result;
    out(JSON.stringify(json, null, 2));
  } else {
    if (result.questions.length) out(formatQuestions(result));
    for (const flaky of result.specRuns?.passedOnRetry ?? []) {
      out('Flaky spec ' + flaky.id + ': passed on retry (first run ' + flaky.firstFailure + '). First failure tail:\n'
        + flaky.tail.split('\n').map((line) => '  | ' + line).join('\n'));
    }
    if (result.specRuns?.environmentSuspected) {
      const { failed, commonFirstLine } = result.specRuns.environmentSuspected;
      out('Environment suspected: ' + failed + ' specs failed in one run, not retried. Common first line: ' + commonFirstLine);
    }
  }
  return result.questions.length ? 1 : 0;
}
