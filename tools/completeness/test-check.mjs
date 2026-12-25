import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { analyze } from './check.mjs';
import { itemContext } from './lib/analyze.mjs';
import { BACKLOG, NOTES, parseBacklog } from './lib/backlog.mjs';
import { parseArgs, scan } from './lib/cli.mjs';
import { ALLOW, ENTRYPOINTS, GROUP_CHECK, REACH, prepareFactory } from './lib/factory.mjs';
import { git, repository, standalone } from './lib/repository.mjs';
import { GO_TIMEOUT_SECONDS, SPEC_TIMEOUT_SECONDS, TIMED_OUT, specEnv, specEvidence, tailOf, testVerdicts } from './lib/specs.mjs';

const check = fileURLToPath(new URL('./check.mjs', import.meta.url));
const spec = 'tools/e2e/specs/flow.spec.ts';
const goSpec = 'internal/server/flow_test.go';
const fragment = 'docs/whatsnew/fragments/flow.json';
const routeFile = 'internal/server/server.go';
const baselineFile = 'tools/completeness/baseline.json';
const rulesFile = 'tools/completeness/rules.json';
const route = 'POST /api/flow/go';
const routeCode = 'bbRoute("/api/flow/go", bbExact("/api/flow/go"), bbM(http.MethodPost, run))';
const valid = '- [x] **BL-2** Demo-only-verified; Group: flow-group; Path: home > Open; Test: ' + spec + '; Merged: PR #12, rc.78';
const backend = '- [x] **BL-1** [Must, backend only] Implements `' + route + '`; Group: flow-group';
const withTitle = (text) => '# Backlog\r\n## Release scope\r\n' + text;
const note = (text) => JSON.stringify({ schema: 1, highlights: [{ text }] });
const matchRule = (result, rule) => result.findings.filter((finding) => finding.rule === rule);

async function evaluate(files, { mode = 'release', changed = new Map(), baseline, verdicts, prBody } = {}) {
  const read = (file) => files[file];
  const paths = Object.keys(files).sort();
  const input = {
    mode, read, files: paths, changed, today: '2026-12-02', baseline, verdicts, prBody,
    previousFiles: [], previousRead: () => undefined, fragments: paths.filter((file) => file === fragment),
  };
  const { items, scope } = itemContext(input);
  input.factory = await prepareFactory({ read, has: (file) => Object.hasOwn(files, file) },
    { items, scope, release: mode === 'release', today: input.today, fragments: input.fragments });
  return analyze(input);
}

const files = {
  [BACKLOG]: withTitle(backend + '\r\n' + valid + '\r\n'),
  [routeFile]: routeCode,
  [spec]: 'test("BL-2: opens from home", () => {});',
  [fragment]: note(route + '.'),
  [NOTES]: JSON.stringify({ releases: [{ headline: 'BL-1' }, { headline: 'Some old release' }] }),
};
const failed = await evaluate(files);
assert.deepEqual([...new Set(failed.findings.map((finding) => finding.rule))], ['R1', 'R2', 'R3', 'R4', 'R5', 'R6']);
assert.equal(failed.items[0].section, 'Release scope');
assert.match(matchRule(failed, 'R3')[0].question, /Where is the button\? POST \/api\/flow\/go/);
assert(matchRule(failed, 'R5').some((finding) => finding.subject === fragment + '#BL-1'));
assert(matchRule(failed, 'R5').some((finding) => finding.subject === NOTES + '#BL-1'));
assert(failed.findings.every((finding) => finding.factory.includes('factory: stub, module not landed')));
const baselined = Object.fromEntries(failed.findings.map(({ id, rule, subject, note }) => [id, { rule, subject, note }]));
assert.deepEqual((await evaluate(files, { baseline: baselined })).questions, []);
assert.equal((await evaluate(files, { baseline: baselined })).findings.length, failed.findings.length);

const clean = {
  ...files, [BACKLOG]: withTitle(backend.replace('[x]', '[ ]') + '; Merged: PR #11, rc.78\r\n' + valid),
  'web/src/Button.ts': 'fetch("/api/flow/go")', [fragment]: note('BL-2 and flow-group'),
  [NOTES]: JSON.stringify({ releases: [{ headline: 'BL-2' }, { headline: 'BL-1' }] }),
};
assert.deepEqual((await evaluate(clean)).findings, []);
assert.deepEqual((await evaluate({ ...clean, [fragment]: note('BL-20, flow-group-other, /api/flow/go/extra') })).findings, []);
// A parity line such as "MCP: no, <reason>" or "Code mode: later: BL-9" names no tool, so the word "no" in a note links nothing.
const parityWords = { ...clean, [BACKLOG]: clean[BACKLOG] + '\r\n- [ ] **BL-3** A screen. Parity: CLI exists. MCP: no, written reason. Code mode: later: BL-9 reason', [fragment]: note('BL-2 and flow-group: there is no change here, later it grows') };
assert.equal(matchRule(await evaluate(parityWords), 'R5').length, 0);
assert.deepEqual((await evaluate(files, { mode: 'pr', changed: new Map([[BACKLOG, [[4, 4]]]]) })).findings
  .filter((finding) => finding.rule !== 'R5'), []);
const implied = await evaluate({
  [BACKLOG]: '- [x] **BL-1** Change the app.',
  [routeFile]: routeCode,
}, { mode: 'agent', changed: new Map([[BACKLOG, [[1, 1]]], [routeFile, null]]), prBody: 'BL-1 implements ' + route });
assert.equal(matchRule(implied, 'R2').length, 1);

const incomplete = { ...clean, [BACKLOG]: clean[BACKLOG].replace(/; Merged: PR #12, rc\.78/, '') };
assert.equal(matchRule(await evaluate(incomplete), 'R6').length, 1);
assert.equal(matchRule(await evaluate(incomplete), 'R5').length, 1);
const allow = { ...incomplete, [ALLOW]: 'flow-group | scheduled for next PR | expiry 2026-12-02\r\n' };
assert.deepEqual((await evaluate(allow)).findings, []);
assert.equal(matchRule(await evaluate({ ...allow, [ALLOW]: allow[ALLOW].replace('-02', '-01') }), 'R6').length, 1);
const flagged = { ...incomplete, [BACKLOG]: incomplete[BACKLOG] + '; Flag: off-by-default hidden-flow' };
assert.equal(matchRule(await evaluate(flagged), 'R5').length, 0);
assert.equal(matchRule(await evaluate(flagged), 'R6').length, 1, 'the R6 stub uses the factory allowance policy');
assert.equal(matchRule(await evaluate({
  ...clean, [BACKLOG]: clean[BACKLOG].replace('Demo-only-verified', 'NOT live-verified'),
}), 'R1').length, 1);
assert.equal(matchRule(await evaluate({ ...clean, [spec]: 'test("BL-20", () => {});' }), 'R4').length, 1);
assert.equal(matchRule(await evaluate(clean, { verdicts: new Map([['BL-2', TIMED_OUT]]) }), 'R4').length, 1);

const registrationCases = {
  [routeFile]: [
    'mux.HandleFunc("POST /api/mux-create", create)',
    'mux.Handle("/api/mux-index", index)',
    'const nestedPath = "/api/nested"',
    'var routes = []route{',
    '  {pattern: nestedPath, methods: map[string]routeFunc{',
    '    http.MethodGet: show,',
    '    http.MethodPost: create,',
    '  }},',
    '  srvRoute("/api/my-server", exactPath("/api/my-server"), bbM(http.MethodDelete, drop)),',
    '}',
    'func unrelated() {}',
    '// completeness: api-only for a process on this machine',
    'func use() {}',
    'mux.HandleFunc("GET /api/intentional", local)',
    '// mux.Handle("/api/no-comment", no)',
    'const example = `mux.Handle("/api/no-example", no)`',
  ].join('\n'),
  'internal/server/server_test.go': 'mux.Handle("/api/no-test", no)',
  'internal/mcp/schema.go': 'var defs = []toolDef{\n  {"audit_plan_new", "A tool", spec},\n}\n',
  'internal/mcp/sdkserver.go': 'server.AddTool(&sdk.Tool{ Name: "audit_sdk_new" }, handler)',
  'internal/mcp/codetools.go': 'const ToolRead = "audit_code_new"\nvar defs = []map[string]any{\n {"name": ToolRead},\n}',
  'internal/clicore/cmdtree/tree.go': 'cmd := &cobra.Command{Use: "flow-details FILE", Annotations: online("flows.details", "")}',
  'internal/blackbox/mycol.go': 'func init() { RegisterGroup("my-collector", true, factory) }',
  'internal/bbsql/mycol.go': 'const kind = "someExtra"\nfunc (s extra) Kind() string { return kind }\nRegisterExtraFactory(tier, func() Sampler { return &extra{} })',
  'internal/capdata/capabilities.json': JSON.stringify({ codeMode: { bindings: [{ name: 'unravis.new_binding' }] } }),
  'web/prototype/route.html': '/api/mux-create',
  'web/dist/route.js': '/api/mux-create',
  'web/src/route.spec.ts': '/api/mux-create',
  'internal/mcp/docs/route.js': '/api/mux-create',
};
const wanted = ['POST /api/mux-create', '/api/mux-index', 'GET /api/nested', 'POST /api/nested', 'DELETE /api/my-server',
  'MCP tool audit_plan_new', 'MCP tool audit_sdk_new', 'MCP tool audit_code_new', 'CLI verb flows details',
  'collector my-collector', 'collector someExtra', 'capability unravis.new_binding'].sort();
const subjects = (result) => matchRule(result, 'R3').map((finding) => finding.subject);
assert.deepEqual(subjects(await evaluate(registrationCases)), wanted);
assert.deepEqual(subjects(await evaluate({
  ...registrationCases, [ENTRYPOINTS]: JSON.stringify({ group: { routes: wanted } }),
})), []);
assert.deepEqual(subjects(await evaluate({
  ...registrationCases, 'web/src/consumer.ts': 'fetch("/api/mux-create");',
})), wanted.filter((subject) => subject !== 'POST /api/mux-create'));
assert.deepEqual(subjects(await evaluate({
  ...registrationCases, [ENTRYPOINTS]: '{}', 'web/src/consumer.ts': 'fetch("/api/mux-create");',
})), wanted, 'the factory map is authoritative once it exists');
assert.deepEqual(subjects(await evaluate({
  [routeFile]: 'mux.HandleFunc("POST /api/flow/{id}/go", goHandler)',
  'web/src/flow.ts': 'fetch(`/api/flow/${id}/go`)',
})), []);

const goItem = parseBacklog('- [x] **BL-2** Test: ' + goSpec)[0];
const goPlan = specEvidence(goItem, () => [
  '// BL-2', 'func TestBL2Flow(t *testing.T) {}', 'func TestBL20Flow(t *testing.T) {}',
].join('\r\n'));
assert.deepEqual(goPlan.args, ['test', '-json', '-count=1', './internal/server', '-run', '^(TestBL2Flow)$', '-timeout', GO_TIMEOUT_SECONDS + 's']);
// BBST-1 alone needs 52 s on a quiet PC (rc.99 stopped on a 90 s limit), and Go must report its own hang before the outer kill.
assert(SPEC_TIMEOUT_SECONDS >= 300 && GO_TIMEOUT_SECONDS < SPEC_TIMEOUT_SECONDS);
const pwPlan = specEvidence(parseBacklog(valid)[0], (file) => files[file]);
assert.deepEqual(pwPlan.args.slice(0, 3), ['test', '--config', 'playwright.config.ts']);
assert(new RegExp(pwPlan.args[3]).test('D:\\folder\\tools\\e2e\\specs\\flow.spec.ts'));
assert(new RegExp(pwPlan.args[3]).test('/home/runner/specs/flow.spec.ts'));
assert(!new RegExp(pwPlan.args[3]).test('/home/runner/specs/sibling.spec.ts'));
assert(!new RegExp(pwPlan.args[5]).test('BL-20: another test'));
// The run picks tests by title. BL-1240 had its ID only in a comment: it passed as a pull request, then stopped a release slot.
const titled = (content) => specEvidence(parseBacklog(valid)[0], () => content).problem;
for (const comment of ['// BL-2: opens', '/* BL-2 */', 'const url = "http://x"; // BL-2']) {
  assert.match(titled(comment + '\ntest("opens from home", () => {});') ?? '', /names BL-2 only in a comment/);
}
assert.equal(titled('// BL-2\nconst title = `BL-2: ${size}`;\ntest(title, () => {});'), undefined);
assert.equal(titled('test("opens", { tag: "@BL-2" }, () => {});'), undefined);
assert.equal(titled("page.route('**/api/*', stop);\ntest('BL-2: opens', () => {});\npage.route('**/x', stop);"), undefined);
assert.match(titled("// don't stop\n// BL-2\ntest('opens', () => {});") ?? '', /only in a comment/);

// The fast reader (one listing, one batch) must answer exactly what one git call per path answered.
const reading = mkdtempSync(join(tmpdir(), 'unravis-completeness-read-'));
try {
  const put = (file, text) => { mkdirSync(dirname(join(reading, file)), { recursive: true }); writeFileSync(join(reading, file), text); };
  git(reading, ['init', '--quiet']);
  put('a/b/one.mjs', "import { statSync } from 'node:fs';\nexport const one = 1;\n");
  put('a/b/two words é.txt', 'two\n\n');
  put('a/empty.txt', '');
  put('needs.mjs', "import './a/b/one.mjs';\nexport const two = 2;\n");
  git(reading, ['add', '-A']);
  git(reading, ['-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'core.autocrlf=false', 'commit', '--quiet', '-m', 'one']);
  const all = ['a/b/one.mjs', 'a/b/two words é.txt', 'a/empty.txt', 'needs.mjs'];
  const batched = repository(reading, 'HEAD');
  batched.prefetch(all);
  const single = repository(reading, 'HEAD');
  for (const file of all) assert.deepEqual(batched.bytes(file), git(reading, ['show', 'HEAD:' + file]), file);
  for (const file of [...all, 'a', 'a/b', 'a/b/', './needs.mjs', 'a//empty.txt', 'nope', 'a/nope', 'a/b/one', '']) {
    const known = git(reading, ['show', 'HEAD:' + file], { optional: true });
    assert.equal(single.has(file), known !== undefined, 'has ' + JSON.stringify(file));
    assert.deepEqual(single.bytes(file), known, 'bytes ' + JSON.stringify(file));
  }
  assert.throws(() => repository(reading, 'HEAD').prefetch(['a/empty.txt', 'needs.mjs', 'nope']), /Expected a Git blob for nope/);
  const alone = single.moduleFile('a/b/one.mjs');
  assert.equal((await import(pathToFileURL(alone).href)).one, 1);
  assert.equal(single.moduleFile('needs.mjs'), undefined, 'a module with neighbours gets the real tree');
  single.dispose();
  assert.equal(existsSync(alone), false);
} finally { rmSync(reading, { recursive: true, force: true }); }
assert.equal(standalone("import fs from 'node:fs';\nexport const a = 1;\nif (process.argv[1] && import.meta.url === x) run();\n"), true);
for (const source of ["import x from './x.mjs';", "import x from 'yaml';", 'await import(name);', "await import('./x.mjs');", 'const r = createRequire(y);',
  'const here = import.meta.url;', 'import.meta.dirname', "export { x } from '../x.mjs';"]) assert.equal(standalone(source), false, source);

const root = mkdtempSync(join(tmpdir(), 'unravis-completeness-test-'));
const put = (path, data) => {
  const file = join(root, path);
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, data);
};
const json = (path, value) => put(path, JSON.stringify(value));
const stage = (...paths) => git(root, ['add', '--', ...paths]);
const commit = (message) => git(root, ['-c', 'core.hooksPath=nonexistent-hooks', 'commit', '--quiet', '-m', message]);
function cli(args, overrides = {}) {
  const result = spawnSync(process.execPath, [check, '--root', root, ...args], {
    encoding: 'utf8', windowsHide: true,
    env: { ...process.env, COMPLETENESS_GATE_CHANGE: '0', COMPLETENESS_ALLOW_BASELINE_GROWTH: '0', ...overrides },
  });
  assert.ifError(result.error);
  assert.equal(result.stderr, '', result.stderr);
  return result;
}
const args = (mode, ...extra) => ['--mode', mode, '--base', 'base', '--json', ...extra];
const checkBaseline = ['--check-baseline', '--base', 'base'];
const id = 'R1:BL-99';
const before = { [id]: { rule: 'R1', subject: 'BL-99', note: 'existing gap' } };
const baseline = (gaps) => json(baselineFile, { schema: 1, gaps });
const rules = (rules) => json(rulesFile, { version: '1', rules });
try {
  let calls = 0;
  let contents = 'a';
  const fakeRepository = {
    changedFiles: () => ['web/src/Change.ts'],
    bytes: (file) => Buffer.from(file === spec ? files[spec] : contents),
    diskRoot: () => root,
  };
  const options = { execute: true, file: join(root, 'cache.json'), runner: (plan, cwd) => {
    assert.equal(cwd, root);
    assert.deepEqual(plan, pwPlan);
    calls++;
    return 'passed';
  } };
  const plans = [['BL-2', pwPlan]];
  assert.equal(testVerdicts(plans, fakeRepository, options).get('BL-2'), 'passed');
  assert.equal(testVerdicts(plans, fakeRepository, options).get('BL-2'), 'passed');
  assert.equal(testVerdicts(plans, fakeRepository, { ...options, execute: false, useCache: true }).get('BL-2'), 'passed');
  assert.equal(calls, 1);
  contents = 'changed';
  assert.deepEqual(testVerdicts(plans, fakeRepository, { ...options, execute: false, useCache: true }), new Map());
  assert.equal(calls, 1);
  // A hard failure (fails twice) stays failed, is not cached, and carries its tail; the next run tries again.
  const verdictsToGive = [{ verdict: 'failed', tail: 'boom' }, { verdict: 'failed', tail: 'boom again' }, 'passed'];
  const flaky = { ...options, file: join(root, 'failed-cache.json'), runner: () => verdictsToGive.shift() };
  assert.equal(testVerdicts(plans, fakeRepository, flaky).get('BL-2'), 'failed\n  | boom again');
  assert.equal(testVerdicts(plans, fakeRepository, flaky).get('BL-2'), 'passed');
  // Flaky: first failure, passing retry -> counts as passed, evidence kept with the first failure's tail.
  const once = [{ verdict: 'failed', tail: 'line1\nline2' }, 'passed'];
  const recorded = testVerdicts(plans, fakeRepository, { ...options, file: join(root, 'retry-cache.json'), runner: () => once.shift() });
  assert.equal(recorded.get('BL-2'), 'passed');
  assert.deepEqual(recorded.evidence.passedOnRetry, [{ id: 'BL-2', firstFailure: 'failed', tail: 'line1\nline2' }]);
  assert.equal(once.length, 0);
  // A timeout gets the same one retry (rc.99 stopped on a single one after its promotion); timing out twice stays an open question.
  const slow = [{ verdict: TIMED_OUT, tail: 'ok 11' }, 'passed'];
  const slowRun = testVerdicts(plans, fakeRepository, { ...options, file: join(root, 'slow-cache.json'), runner: () => slow.shift() });
  assert.equal(slowRun.get('BL-2'), 'passed');
  assert.deepEqual(slowRun.evidence.passedOnRetry, [{ id: 'BL-2', firstFailure: TIMED_OUT, tail: 'ok 11' }]);
  let hangs = 0;
  const hung = testVerdicts(plans, fakeRepository, { ...options, file: join(root, 'hung-cache.json'), runner: () => { hangs++; return { verdict: TIMED_OUT }; } });
  assert.deepEqual([hung.get('BL-2'), hangs], [TIMED_OUT, 2]);
  // Systemic: more than 5 failures together are not retried individually and report an environment cause.
  const many = Array.from({ length: 6 }, (_, index) => ['BL-' + (10 + index), pwPlan]);
  let runs = 0;
  const systemic = testVerdicts(many, fakeRepository, { ...options, file: join(root, 'systemic-cache.json'),
    runner: () => { runs++; return { verdict: 'failed', tail: 'go: toolchain not available\nmore' }; } });
  assert.equal(runs, 6);
  assert.match(systemic.get('BL-10'), /^failed; environment suspected \(6 specs failed.*go: toolchain not available/);
  assert.deepEqual(systemic.evidence.environmentSuspected, { failed: 6, commonFirstLine: 'go: toolchain not available' });
  assert.equal(systemic.evidence.passedOnRetry.length, 0);
  // Timeouts count towards the group rule and are named in it.
  const allSlow = testVerdicts(many, fakeRepository, { ...options, file: join(root, 'all-slow-cache.json'), runner: () => ({ verdict: TIMED_OUT }) });
  assert.ok(allSlow.get('BL-10').startsWith(TIMED_OUT + '; environment suspected (6 specs failed'));
  // A run cut off half way keeps the passes it already has.
  const cutFile = join(root, 'cut-cache.json');
  let started = 0;
  const other = { ...pwPlan, names: ['another test'], args: [...pwPlan.args, 'another'] };
  assert.throws(() => testVerdicts([['BL-10', pwPlan], ['BL-11', other]], fakeRepository, { ...options, file: cutFile,
    runner: () => { if (started++) throw new Error('killed'); return 'passed'; } }), /killed/);
  assert.equal(testVerdicts([['BL-10', pwPlan]], fakeRepository, { ...options, execute: false, useCache: true, file: cutFile }).get('BL-10'), 'passed');
  // A cache that cannot be written does not change the verdict.
  assert.equal(testVerdicts([['BL-10', pwPlan]], fakeRepository, { ...options, file: join(root, 'no-such-folder', 'cache.json'), runner: () => 'passed' }).get('BL-10'), 'passed');
  // Exactly 5 failures are still retried individually.
  let fiveRuns = 0;
  testVerdicts(many.slice(0, 5), fakeRepository, { ...options, file: join(root, 'five-cache.json'),
    runner: () => { fiveRuns++; return { verdict: 'failed', tail: 'x' }; } });
  assert.equal(fiveRuns, 10);
  // Untrusted output: control characters stripped, only the last 40 lines kept, long lines cut.
  const noisy = tailOf(Array.from({ length: 100 }, (_, index) => 'l' + index + '\u001b[31m\u0000red\r').join('\n') + '\n' + 'z'.repeat(1000));
  const noisyLines = noisy.split('\n');
  assert.equal(noisyLines.length, 40);
  assert.equal(noisyLines[38], 'l99red');
  assert.equal(noisyLines[39].length, 300);
  assert(!/[\u0000-\u0008\u001b]/.test(noisy));
  testVerdicts(plans, fakeRepository, options);
  assert.equal(calls, 2);

  git(root, ['init', '--quiet']);
  git(root, ['config', 'user.name', 'Completeness test']);
  git(root, ['config', 'user.email', 'completeness@example.invalid']);
  git(root, ['config', 'commit.gpgSign', 'false']);
  git(root, ['config', 'core.autocrlf', 'false']);
  put('.gitignore', 'cache.json\n*-cache.json\nuntracked.note\n');
  put(BACKLOG, withTitle('- [x] **BL-99** Legacy\r\n- [ ] **BL-2** Demo\r\n'));
  baseline(before);
  rules(['R1', 'R2', 'R3', 'R4', 'R5', 'R6']);
  stage('.');
  commit('base');
  git(root, ['tag', 'base']);
  put('untracked.note', 'irrelevant');
  assert.equal(cli(['--mode', 'agent', '--base', 'base']).stdout, '');

  put(BACKLOG, withTitle('- [x] **BL-99** Legacy\r\n- [x] **BL-2** Missing proof\r\n'));
  stage(BACKLOG);
  put(routeFile, routeCode);
  let result = cli(args('agent'));
  assert.equal(result.status, 1);
  let findings = JSON.parse(result.stdout).questions;
  assert.deepEqual(findings.map((finding) => finding.id), ['R1:BL-2', 'R3:' + route, 'R4:BL-2']);
  stage(routeFile);
  commit('add route and tick item');
  const firstHead = git(root, ['rev-parse', 'HEAD']).toString().trim();
  put('web/src/consumer.ts', 'fetch("/api/flow/go")');
  put(BACKLOG, withTitle('- [x] **BL-99** Legacy\r\n' + valid));
  put(spec, files[spec]);
  assert.equal(cli(args('agent', '--run-tests')).status, 0, 'agent checks unstaged and untracked content without running tests');
  assert.equal(cli(args('pr', '--head', 'WORKTREE')).status, 0);
  result = cli(args('agent', '--head', 'HEAD'));
  assert.equal(result.status, 1);
  assert(JSON.parse(result.stdout).questions.some((finding) => finding.id === 'R3:' + route));
  assert.equal(cli(args('pr')).status, 1, 'PR mode defaults to HEAD');

  put(REACH, [
    'export function checkBacklogReach(_text, { baselineIds, fileExists }) {',
    '  if (!baselineIds.has("BL-99") || !fileExists("' + spec + '")) throw new Error("adapter arguments");',
    '  return { ok: false, errors: [{ id: "BL-2", message: "fake factory reach finding" }] };',
    '}',
  ].join('\n'));
  result = cli(args('pr', '--head', 'WORKTREE'));
  assert.equal(result.status, 1);
  findings = JSON.parse(result.stdout).questions;
  assert.equal(findings[0].note, 'fake factory reach finding');
  assert.equal(findings[0].factory, 'factory: module ' + REACH);
  put(REACH, 'export const checkBacklogReach = () => ({ok: true, errors: []});');
  put(GROUP_CHECK, [
    'import { readFileSync } from "node:fs";',
    'export function checkFeatureGroups({ backlog, whatsnew, today }) {',
    '  if (!readFileSync(backlog, "utf8").includes("flow-group") || whatsnew.length || today !== "2026-12-02") throw new Error("group adapter arguments");',
    '  return {ok: false, errors: ["flow-group fake factory group finding"], notes: []};',
    '}',
  ].join('\n'));
  const releaseArgs = parseArgs(['--root', root, ...args('release', '--head', 'WORKTREE', '--today', '2026-12-02')]);
  let releaseRuns = 0;
  const runner = () => { releaseRuns++; return 'passed'; };
  const dependencies = { file: join(root, 'release-cache.json'), runner };
  findings = (await scan(releaseArgs, dependencies)).questions;
  assert.equal(releaseRuns, 1, 'release executes the named spec by default');
  // --static (release preflight, What's new): the same rules, and no test is ever started.
  const staticArgs = parseArgs(['--root', root, ...args('release', '--static', '--head', 'WORKTREE', '--today', '2026-12-02')]);
  const staticOut = await scan(staticArgs, { file: join(root, 'static-cache.json'), runner: () => assert.fail('--static ran a test') });
  assert(staticOut.questions.some((finding) => finding.id === 'R6:flow-group'));
  assert(findings.some((finding) => finding.id === 'R6:flow-group' && finding.factory === 'factory: module ' + GROUP_CHECK));

  assert.equal(cli(checkBaseline).status, 0);
  baseline({});
  assert.equal(cli(checkBaseline).status, 0);
  baseline({ 'R3:/api/new': { rule: 'R3', subject: '/api/new', note: 'addition' } });
  assert.equal(cli(checkBaseline).status, 1, 'a new ID fails even when the count is unchanged');
  assert.equal(cli(checkBaseline, { COMPLETENESS_GATE_CHANGE: '1' }).status, 0);
  baseline(before);
  rules(['R1', 'R2', 'R4', 'R5', 'R6']);
  assert.match(cli(checkBaseline).stdout, /Why was R3 removed/);
  assert.equal(cli(checkBaseline).status, 1);
  assert.equal(cli(checkBaseline, { COMPLETENESS_GATE_CHANGE: '1' }).status, 0);
  assert.equal(cli(['--update-baseline', '--today', '2026-12-02']).status, 1);
  assert.deepEqual(JSON.parse(readFileSync(join(root, baselineFile), 'utf8')).gaps, before);
  assert.equal(cli(['--update-baseline', '--today', '2026-12-02'], { COMPLETENESS_ALLOW_BASELINE_GROWTH: '1' }).status, 0);
  assert.equal(cli(['--update-baseline', '--today', '2026-12-02']).status, 0);

  // An explicit head uses both the data and the factory code from the committed tree.
  stage('.');
  commit('add proof and factory modules');
  put(GROUP_CHECK, 'throw new Error("the working-tree module must not load")');
  const historicalArgs = { ...releaseArgs, head: 'HEAD' };
  const historical = await scan(historicalArgs, dependencies);
  assert(historical.findings.some((finding) => finding.id === 'R6:flow-group' && finding.factory === 'factory: module ' + GROUP_CHECK));
  const prArgs = { ...historicalArgs, mode: 'pr' };
  const beforePr = releaseRuns;
  await scan(prArgs, dependencies);
  assert.equal(releaseRuns, beforePr, 'PR does not execute without --run-tests');
  await scan({ ...prArgs, runTests: true }, { ...dependencies, file: join(root, 'pr-cache.json') });
  assert.equal(releaseRuns, beforePr + 1, 'PR executes only the named spec with --run-tests');

  git(root, ['checkout', '--quiet', '--', GROUP_CHECK]);
  git(root, ['-c', 'core.hooksPath=nonexistent-hooks', 'checkout', '--quiet', '--detach', 'base']);
  put(BACKLOG, withTitle('- [x] **BL-99** Legacy\r\n- [x] **BL-2** Missing proof\r\n'));
  put(routeFile, routeCode);
  stage(BACKLOG, routeFile);
  commit('separately reproduce the first head tree');
  assert.equal(cli(args('pr', '--base', 'HEAD', '--head', firstHead)).status, 0);
  assert.equal(cli(args('agent', '--base', 'HEAD', '--head', firstHead)).status, 1);
} finally {
  assert.equal(resolve(root, '..'), resolve(tmpdir()));
  rmSync(root, { recursive: true, force: true });
}
{
  const env = specEnv({ GOTOOLCHAIN: 'local', GOSUMDB: 'off', GOPROXY: 'direct', KEEP: '1' });
  assert.deepEqual([env.GOTOOLCHAIN, env.GOPROXY, env.GOSUMDB, env.KEEP], ['auto', 'off', undefined, '1']);
}
console.log('test-completeness-check ok');
