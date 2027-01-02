// No npm invocation needed: node --test tools/prototypes/test-fidelity-gate.mjs
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { cp, mkdir, mkdtemp, readFile, readdir, rm, stat, utimes, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { options, run } from './fidelity-gate.mjs';
import { planCaptures, validCoverage } from './gate/coverage.mjs';
import { signature, structuralDiff } from './gate/diff.mjs';
import { brokenLimit, captureIsolated, captureStateNamed, watchWorker, missingSnapshotFailure, shouldComparePictures } from './gate/capture.mjs';
import { checkEnvironment, demoStillAnswers } from './gate/health.mjs';
import { entryFailureText, runPath, takeScreenshot, withPageRetry } from './gate/driver.mjs';
import { crawlKey, depthFor, depthLimit } from './gate/enumerate.mjs';
import { cacheKey, loadEnumeration, loadProto, openCache, protoCodeHash, saveEnumeration, saveProto } from './gate/cache.mjs';
import { affectedScreens, carryVerdicts, changedMask, deltaStates, evaluateBaseline, evaluateCarryBaseline, pairsEquivalent, reusedVerdicts, reusePlan,
  seedVerdicts, stateReusable, diffShape, stateSeal, captureCodeHash, captureView, takeReused, withoutApprovals } from './gate/incremental.mjs';
import { safeShot } from './gate/runtime.mjs';
import { printSummary, writeReports, writeSheets } from './gate/report.mjs';
import { chromium, readJson, root, sha256, urlFor, workerCount, writeJson } from './gate/runtime.mjs';
import { classify } from './gates/blackbox-status/deps.mjs';
import { configureBuilt } from './gates/blackbox-status/built-fixtures.mjs';
import { configureBuilt as configureCauseBuilt, finishReading as finishCauseReading } from './gates/blackbox-investigate/built-fixtures.mjs';
import { fixtures as blackboxFixtures, hooks as blackboxHooks, recordingDepth } from './gates/blackbox-status/index.mjs';
import { mergeVerdicts, readiness, sheetCandidates, verdictKey } from './gate/verdicts.mjs';
import { coverDeviations } from './gate/deviations.mjs';
import { deviations as blackboxDeviations } from './gates/blackbox-status/deviations.mjs';

const protoPath = 'tools/prototypes/testdata/gate-dialog.html';
const gate = {
  slug: 'test', protoPath, fixtures: () => [{ data: 'sample' }],
  hooks: {
    containers: Object.fromEntries(['proto', 'built'].map((side) => [side, [{ key: 'dialog', selector: 'dialog[open]' }]])),
    stepKind: (control) => control.name === 'Storage help' ? 'help' : undefined
  }
};

const original = {
  type: 'dialog', headings: [{ text: 'Recorder', level: 2 }, { text: 'Files', level: 3 }],
  lines: ['Recorder', 'Files'],
  controls: [
    { role: 'button', name: 'Recorder', disabled: false },
    { role: 'button', name: 'Files', disabled: false },
    { role: 'summary', name: 'File history', disabled: false, expanded: false }
  ],
  fields: [], regions: {}, scrollAreas: 1, actionVisible: true
};

for (const [label, mutate, kind] of [
  ['extra block', (s) => s.lines.push('Legacy block'), 'visible text lines'],
  ['missing control', (s) => s.controls.pop(), 'controls in order'],
  ['reordered cards', (s) => s.controls.reverse(), 'controls in order'],
  ['changed label', (s) => { s.controls[0].name = 'Recording'; }, 'controls in order'],
  ['expanded fold', (s) => { s.controls[2].expanded = true; }, 'details and summaries'],
  ['reordered headings', (s) => s.headings.reverse(), 'headings in order'],
  ['main row out of view', (s) => { s.actionVisible = false; }, 'action row visible at 390']
]) {
  test('structural failure for ' + label, () => {
    const built = structuredClone(original);
    mutate(built);
    assert.ok(structuralDiff(original, built).some((diff) => diff.kind === kind && diff.severity === 'FAIL'));
  });
}

test('bounding boxes are informational', () => {
  const built = structuredClone(original);
  built.regions.header = { x: 25 };
  assert.deepEqual(structuralDiff(original, built), [{ kind: 'header bounding box', proto: null, built: { x: 25 }, severity: 'INFO' }]);
});

const reviewedState = {
  id: 'dialog-1', screenId: 'dialog', kind: 'screen', theme: 'dark', viewport: '1440',
  structure: { proto: 'proto-structure', built: 'built-structure' },
  builtHash: 'built-one', pairHash: 'pair-one', status: 'PASS', diffs: []
};
const key = verdictKey(reviewedState);
const matches = { verdict: 'matches', note: 'Reviewed', builtHash: 'built-one', pairHash: 'pair-one' };
const fullPlan = planCaptures([reviewedState], ['dark', 'light'], ['1440', '390']);
const passReport = {
  gate: 'test', mode: 'compare', expectedCaptures: 4, enumeratedCount: 1,
  summary: { states: 4, fail: 0, missing: 0, unreproducible: 0, controlExclusions: [], notExercised: fullPlan.notExercised },
  states: [reviewedState, ...fullPlan.captures.map((job) => ({ ...reviewedState, ...job }))],
  uncoveredControls: [], capsHit: []
};
const fullVerdicts = Object.fromEntries(passReport.states.map((state) => [verdictKey(state), matches]));

test('verdicts merge existing entries and reset changed screenshots', () => {
  const existing = { [key]: matches, archived: { verdict: 'differs: missing footer', note: 'Keep history' } };
  const added = { ...reviewedState, id: 'dialog-2' };
  const merged = mergeVerdicts(existing, [reviewedState, added]);
  assert.equal(merged[key], matches);
  assert.equal(merged.archived, existing.archived);
  assert.deepEqual(merged[verdictKey(added)], { verdict: '', note: '', builtHash: 'built-one', pairHash: 'pair-one' });
  const updated = mergeVerdicts(merged, [{ ...reviewedState, builtHash: 'built-two' }]);
  assert.deepEqual(updated[key], { verdict: '', note: 'Reviewed', builtHash: 'built-two', pairHash: 'pair-one' });
});

test('readiness requires exact, current matches and full coverage', () => {
  assert.deepEqual(readiness(passReport, fullVerdicts, gate), []);
  for (const verdict of ['differs: label', ' matches', 'matches ', '']) {
    assert.ok(readiness(passReport, { ...fullVerdicts, [key]: { ...matches, verdict } }, gate).length);
  }
  assert.ok(readiness(passReport, { ...fullVerdicts, [key]: { ...matches, pairHash: 'stale' } }, gate).length);
  for (const flag of [{ incomplete: true }, { uncoveredControls: [{}] }, { capsHit: [{}] }, { expectedCaptures: 2 }]) {
    assert.ok(readiness({ ...passReport, ...flag }, fullVerdicts, gate).length);
  }
  const unexplained = { ...passReport, summary: { ...passReport.summary, controlExclusions: [{ name: 'Skip', reason: '' }] } };
  assert.ok(readiness(unexplained, fullVerdicts, gate).length);
});

test('crawl keys ignore theme and fixture property order', () => {
  const steps = [{ role: 'button', name: 'Open status' }];
  assert.equal(crawlKey({ who: 'pc', data: 'real', theme: 'dark' }, steps),
    crawlKey({ theme: 'light', data: 'real', who: 'pc' }, steps));
  assert.notEqual(crawlKey({ who: 'other', data: 'real' }, steps), crawlKey({ who: 'pc', data: 'real' }, steps));
  assert.notEqual(crawlKey({ who: 'pc', data: 'real' }), crawlKey({ who: 'pc', data: 'real' }, steps));
});

test('Encryption fields have form scripts with valid, invalid and empty cases keyed to their ids', () => {
  const scripts = blackboxHooks.formScripts;
  for (const [key, label] of [['r-sn', 'Redis server name'], ['r-ca', 'Redis CA path'], ['m-ca', 'MongoDB CA path']]) {
    const found = scripts.filter(({ cases }) => Object.hasOwn(cases.valid ?? {}, key));
    assert.equal(found.length, 1, label + ' has exactly one script');
    const { cases } = found[0];
    assert.ok(cases.valid[key], label + ' valid is a value');
    assert.ok(cases.invalid[key] && cases.invalid[key] !== cases.valid[key], label + ' invalid differs from valid');
    assert.equal(cases.empty[key], '', label + ' empty is empty');
  }
  const [redis] = scripts.filter(({ cases }) => Object.hasOwn(cases.valid ?? {}, 'r-sn'));
  assert.deepEqual(Object.keys(redis.cases.empty).sort(), ['r-ca', 'r-sn']);
  const [mongo] = scripts.filter(({ cases }) => Object.hasOwn(cases.valid ?? {}, 'm-ca'));
  assert.deepEqual(Object.keys(mongo.cases.empty), ['m-ca']);
  // A key that is in no script is what the gate reports as "No form script fills this field".
  const keys = new Set(scripts.flatMap(({ cases }) => Object.values(cases).flatMap(Object.keys)));
  for (const key of ['r-port', 'r-usr', 'r-pw', 'm-uri', 'm-usr', 'm-pw', 'm-auth', 'r-sn', 'r-ca', 'm-ca']) assert.ok(keys.has(key), key);
});

test('the recording-settings path is enumerated for fixtures of this PC and still capped for the others', () => {
  const pathLength = 8; // Open status, Set up recording, Start recording, Back, What to record Standard, Everything, Save and restart, What to record Everything.
  const gate = { hooks: blackboxHooks };
  assert.equal(depthLimit, 8);
  const all = blackboxFixtures();
  const raised = all.filter((fixture) => depthFor(gate, fixture) > depthLimit);
  const kept = all.filter((fixture) => depthFor(gate, fixture) === depthLimit);
  assert.ok(raised.length > 0 && kept.length > 0);
  for (const fixture of raised) {
    assert.equal(fixture.who, 'pc');
    assert.equal(fixture.screen, 'status');
    // The clicks on the last screen of the path are queued at depth pathLength + 1, which must be within the limit.
    assert.ok(depthFor(gate, fixture) >= pathLength + 1);
    assert.equal(depthFor(gate, fixture), recordingDepth);
  }
  for (const fixture of kept) assert.ok(fixture.who !== 'pc' || fixture.screen !== 'status');
  // The hook only raises: a lower value or no hook leaves the default, and a caller's own limit is kept.
  assert.equal(depthFor({ hooks: {} }, {}), depthLimit);
  assert.equal(depthFor({ hooks: { depthFor: () => 3 } }, {}), depthLimit);
  assert.equal(depthFor({ hooks: { depthFor: () => 12 } }, {}, 4), 12);
  assert.equal(depthFor({ hooks: {} }, {}, 4), 4);
});

test('typed values and marked data digits do not split the crawl screen', () => {
  const screen = { ...structuredClone(original), lines: ['Port #', 'SQL Server 2022'],
    rawLines: ['Port 6379', 'SQL Server 2022'] };
  screen.controls.push({ role: 'textbox', name: 'User', value: 'admin' },
    { role: 'button', name: 'Port 6379', structuralName: 'Port #' });
  const edited = structuredClone(screen);
  edited.controls.at(-2).value = 'wrong';
  edited.controls.at(-1).name = 'Port 6380';
  edited.rawLines[0] = 'Port 6380';
  assert.equal(signature(screen).stateHash, signature(edited).stateHash);
  edited.lines.push('Invalid credentials');
  assert.notEqual(signature(screen).stateHash, signature(edited).stateHash);
});

test('a skipped capture requires an identical baseline structure and an exercised cover', () => {
  const peer = { ...reviewedState, id: 'peer' };
  const different = { ...reviewedState, id: 'different', structure: { ...reviewedState.structure, built: 'different' } };
  const overview = { ...reviewedState, id: 'overview', kind: 'overview' };
  const newKind = { ...reviewedState, id: 'new-kind', kind: 'help' };
  const base = [reviewedState, peer, different, overview, newKind];
  const { captures, notExercised } = planCaptures(base, ['dark', 'light'], ['1440', '390']);
  assert.deepEqual(notExercised[1].skipped, [{ id: peer.id, coverId: reviewedState.id }]);
  assert.equal(captures.length, 12);
  const report = { ...passReport, enumeratedCount: base.length,
    states: [...base, ...captures.map((job) => ({ ...base.find(({ id }) => id === job.id), ...job }))],
    summary: { ...passReport.summary, notExercised } };
  report.expectedCaptures = report.summary.states = report.states.length;
  const verdicts = Object.fromEntries(report.states.map((state) => [verdictKey(state), matches]));
  assert.deepEqual(readiness(report, verdicts, gate), []);
  const invalid = structuredClone(report);
  invalid.summary.notExercised[1].skipped[0].coverId = different.id;
  assert.equal(validCoverage(invalid), false);
  assert.ok(readiness(invalid, verdicts, gate).includes('Missing captures without an identical dark/1440 covering state'));
  const missing = structuredClone(report);
  missing.states = missing.states.filter((state) => state.id !== reviewedState.id || state.viewport !== '390');
  assert.equal(validCoverage(missing), false);
});

test('sheet approval requires the displayed image hash and refuses a structural FAIL', () => {
  const cover = { ...reviewedState, shots: { pair: 'shots/cover.png' } };
  const entries = [{ id: cover.id, theme: cover.theme, viewport: cover.viewport, pairHash: cover.pairHash, shot: cover.shots.pair }];
  const states = [cover,
    { ...cover, id: 'same', diffs: [{ severity: 'INFO' }] },
    { ...cover, id: 'failed', diffs: [{ severity: 'FAIL' }] },
    { ...cover, id: 'missing', status: 'MISSING' },
    { ...cover, id: 'updated', pairHash: 'changed' },
    { ...cover, id: 'other-screen', screenId: 'another' }];
  const report = { states, sheets: { dialog: { entries } } };
  assert.deepEqual(sheetCandidates(report, 'dialog').map(({ state }) => state.id), [cover.id, 'same']);
});

test('page crash replays and retries once, and a second crash becomes a tooling error', async () => {
  const path = [{ role: 'button', name: 'Open' }];
  const replayed = [];
  const initial = { id: 'initial' };
  const replacement = { id: 'replacement' };
  const getPage = async () => initial;
  const reopen = async () => replacement;
  const recovered = await withPageRetry(getPage, reopen, async (page) => {
    replayed.push([page.id, path]);
    if (page === initial) throw new Error('page.evaluate: Target crashed');
    return 'visible';
  });
  assert.deepEqual(replayed, [[initial.id, path], [replacement.id, path]]);
  assert.deepEqual(recovered, { value: 'visible' });
  let attempts = 0;
  const closed = await withPageRetry(getPage, reopen, async () => {
    attempts++;
    throw new Error('page.evaluate: Target page, context or browser has been closed');
  });
  assert.equal(attempts, 2);
  assert.match(closed.toolingError, /closed/);
  await assert.rejects(withPageRetry(getPage, reopen, async () => { throw new Error('bad selector'); }), /bad selector/);
});

test('bad CLI arguments exit 2', () => {
  const result = spawnSync(process.execPath, ['tools/prototypes/fidelity-gate.mjs', '--unknown'], { cwd: root, encoding: 'utf8' });
  assert.equal(result.status, 2, result.stderr);
  assert.match(result.stderr, /tooling error.*Unknown option/);
});

// The real gate needs Playwright and a browser; without them this one test is skipped and everything else still runs.
const browserMissing = await chromium().then((browser) => browser.close().then(() => false), () => 'Playwright or a browser is not installed');

test('end to end: folds and help are replayed, missing controls block, and approvals can pass', { skip: browserMissing }, async () => {
  const out = await mkdtemp(path.join(tmpdir(), 'fidelity-gate-test-'));
  try {
    const broken = path.join(out, 'broken');
    const args = ['--gate', gate.slug, '--out', broken, '--viewports', '390', '--themes', 'dark'];
    assert.equal(await run(options([...args, '--built', urlFor('tools/prototypes/testdata/gate-missing-help.html')]), gate), 1);
    const report = await readJson(path.join(broken, 'report.json'));
    const enumerated = await readJson(path.join(broken, 'enumerated.json'));
    assert.ok(enumerated.some(({ kind }) => kind === 'fold'));
    assert.ok(enumerated.some(({ kind }) => kind === 'help'));
    const initial = enumerated.find(({ path: steps }) => steps.length === 0);
    const fold = enumerated.find(({ kind, path: steps }) => kind === 'fold' && steps.length === 1);
    const help = enumerated.find(({ kind, path: steps }) => kind === 'help' && steps.length === 1);
    assert.notEqual(initial.signature.textHash, fold.signature.textHash);
    assert.notEqual(initial.signature.textHash, help.signature.textHash);
    assert.deepEqual(report.uncoveredControls, []);
    assert.deepEqual(report.capsHit, []);
    const missing = report.states.find(({ status, path: steps }) => status === 'MISSING' && steps.length === 1);
    assert.ok(missing, JSON.stringify(report.summary));
    assert.match(missing.diffs.find(({ kind }) => kind === 'built path').built, /MISSING at step 1: button "Storage help"/);
    for (const shot of Object.values(missing.shots)) assert.ok((await readFile(path.join(broken, shot))).length);

    const good = path.join(out, 'good');
    const full = ['--gate', gate.slug, '--out', good];
    assert.equal(await run(options([...full, '--built', urlFor(protoPath)]), gate), 1);
    const goodReport = await readJson(path.join(good, 'report.json'));
    const [sheetId] = Object.keys(goodReport.sheets);
    assert.match(await readFile(path.join(good, 'sheets', sheetId + '.html'), 'utf8'), /dark.*1440/);
    assert.equal(await run(options([...full, '--accept-sheet', sheetId, '--note', 'Opened the sheet']), gate), 0);
    const verdictFile = path.join(good, 'verdicts.json');
    const verdicts = await readJson(verdictFile);
    for (const entry of Object.values(verdicts)) entry.verdict = 'matches';
    await writeJson(verdictFile, verdicts);
    assert.equal(await run(options([...full, '--check-verdicts']), gate), 0);
  } finally {
    await rm(out, { recursive: true, force: true });
  }
});

test('a capture that never returns is recorded as a tooling error, never a pass', async () => {
  const streak = { count: 0 };
  let attempts = 0;
  const result = await captureIsolated(() => { attempts += 1; return new Promise(() => {}); },
    { id: 's1', signature: {}, path: [] }, 'dark', 1440, { streak, reset: () => {}, limitMs: 20 });
  assert.equal(result.status, 'TOOLING-ERROR');
  assert.match(result.diffs[0].built, /did not finish within/);
  assert.equal(attempts, 2);
  assert.equal(streak.count, 1);
});

test('a page that will not close gets no second try', async () => {
  let attempts = 0;
  const result = await captureIsolated(() => { attempts += 1; return new Promise(() => {}); },
    { id: 's1', signature: {}, path: [] }, 'dark', 1440, { streak: { count: 0 }, reset: () => new Promise(() => {}), limitMs: 20, closeLimitMs: 20 });
  assert.equal(result.status, 'TOOLING-ERROR');
  assert.equal(attempts, 1);
});

test('a capture worker that exits with results missing fails the run', async () => {
  const { EventEmitter } = await import('node:events');
  const early = new EventEmitter();
  const watch = watchWorker(early, 2, () => {}, 1000);
  early.emit('exit', 0);
  await assert.rejects(watch, /exited 0 with 2 captures left/);
});

test('a silent capture worker fails the run; one that only hangs after its last result does not', async () => {
  const { EventEmitter } = await import('node:events');
  const silent = new EventEmitter();
  await assert.rejects(watchWorker(silent, 2, () => {}, 20), /reported nothing for .* 2 captures left/);
  const finished = new EventEmitter();
  const seen = [];
  const watch = watchWorker(finished, 1, (message) => seen.push(message), 20, 20);
  finished.emit('message', 'a');
  await watch;
  assert.deepEqual(seen, ['a']);
});

// ---- incremental gate: synthetic data only --------------------------------------------------------------------------------------

const temporary = async (use) => {
  const directory = await mkdtemp(path.join(tmpdir(), 'fidelity-incremental-'));
  try { return await use(directory); } finally { await rm(directory, { recursive: true, force: true }); }
};

test('classify: docs and tests are none, component files give screen prefixes, anything unknown is all', () => {
  for (const file of ['docs/prototypes/PIPELINE.md', 'README.md', 'internal/store/x_test.go', 'web/tests/a.spec.ts', 'tools/e2e/run.ts', 'tools/prototypes/attest.mjs']) {
    assert.deepEqual(classify(file), { screens: 'none' }, file);
  }
  assert.deepEqual(classify('web/src/components/BlackboxStatusRedisForm.tsx'), { screens: ['redis', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/lib/redisClient.ts'), { screens: ['redis', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusMongoGuide.tsx'), { screens: ['mongodb', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/lib/sqlGrant.ts'), { screens: ['sql-server', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusDiskSpaceCard.tsx'), { screens: ['disk-space', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/lib/timeZone.ts'), { screens: ['time-zone', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusOverview.tsx'), { screens: ['overview'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusList.tsx'), { screens: ['list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusCaseWizard.tsx'), { screens: ['case'] });
  // The real component and library names of this repo.
  assert.deepEqual(classify('web/src/components/BlackboxRedisConnect.svelte'), { screens: ['redis', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/lib/blackboxMongoFlow.ts'), { screens: ['mongodb', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxSqlCollect.svelte'), { screens: ['sql-server', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxRecorderFacts.svelte'), { screens: ['recorder', 'overview', 'list-row'] });
  assert.deepEqual(classify('web/src/components/BlackboxStatusDetail.svelte'), { screens: 'all' });
  assert.deepEqual(classify('web/src/lib/blackboxDriveFacts.ts'), { screens: 'all' });
  for (const file of ['web/src/App.tsx', 'web/src/lib/profiles.ts', 'web/src/components/BlackboxStatusNew.tsx', 'web/dist/index.js', 'internal/x.go',
    'cmd/main.go', 'go.mod', 'package.json', 'web/src/theme.css', 'web/index.html', '.github/workflows/ci.yml', 'tools/prototypes/gates/blackbox-status/index.mjs',
    'tools/prototypes/gate/capture.mjs', 'tools/prototypes/fidelity-gate.mjs', 'something/unheard-of.bin']) {
    assert.deepEqual(classify(file), { screens: 'all' }, file);
  }
});

test('affected screens: unknown, throwing or oddly shaped answers force a full run', () => {
  const plan = affectedScreens(['docs/a.md', 'web/src/lib/redis.ts', 'web/src/components/BlackboxStatusMongoX.tsx'], classify);
  assert.deepEqual({ full: plan.full, prefixes: plan.prefixes.sort() }, { full: false, prefixes: ['list-row', 'mongodb', 'overview', 'redis'] });
  assert.equal(affectedScreens([], classify).full, false);
  assert.equal(affectedScreens(['docs/a.md', 'web/src/App.tsx'], classify).full, true);
  assert.equal(affectedScreens(['x'], () => { throw new Error('boom'); }).full, true);
  for (const answer of [undefined, null, {}, { screens: [] }, { screens: [1] }, { screens: 'some' }, { screens: '' }]) {
    assert.equal(affectedScreens(['x'], () => answer).full, true, JSON.stringify(answer));
  }
  assert.equal(affectedScreens(['x'], undefined).full, true);
  assert.equal(affectedScreens(null, classify).full, true, 'unknown change set');
  assert.equal(affectedScreens(['web\\src\\lib\\redis.ts'], classify).full, false, 'backslash paths are normalised');
});

const baselineState = (id, screenId, extra = {}) => {
  const hashes = { protoHash: 'p-' + id, builtHash: 'b-' + id, pairHash: 'x-' + id };
  return { id, screenId, kind: 'screen', theme: 'dark', viewport: '1440', fixture: { who: 'pc' }, path: [{ name: id }],
    status: 'PASS', diffs: [], ...hashes, shots: { proto: 'shots/' + id + '-p.png', built: 'shots/' + id + '-b.png', pair: 'shots/' + id + '-x.png' }, ...extra };
};
const baselineStates = [baselineState('r1', 'redis form'), baselineState('r2', 'redis guide'), baselineState('o1', 'overview'), baselineState('m1', 'mongodb form')];
const cleanBaseline = {
  gate: 'test', mode: 'compare', protoSha256: 'proto-a', gateCodeHash: 'code-a', captureCodeHash: 'cap-a', stateSeal: stateSeal(baselineStates), builtCommit: 'abc', builtDirty: false, incomplete: false,
  expectedCaptures: 4, states: baselineStates, uncoveredControls: [], capsHit: [], toolingErrors: [],
  summary: { states: 4, fail: 0, missing: 0, unreproducible: 0, 'tooling-error': 0 }
};
const accepts = (changes) => evaluateBaseline({ report: { ...cleanBaseline, ...changes }, verdicts: {}, slug: 'test', protoSha256: 'proto-a', captureCodeHash: 'cap-a' });

test('a baseline is ignored unless it is a complete comparison for the same prototype, built clean by the same capture code and still sealed', () => {
  assert.equal(accepts({}).ok, true);
  assert.match(accepts({ protoSha256: 'proto-b' }).reason, /prototype changed/);
  assert.match(accepts({ captureCodeHash: 'cap-b' }).reason, /capture code changed/);
  assert.match(accepts({ captureCodeHash: undefined }).reason, /capture code changed/);
  assert.match(accepts({ incomplete: true }).reason, /incomplete/);
  assert.match(accepts({ expectedCaptures: 5 }).reason, /incomplete/);
  assert.match(accepts({ mode: 'enumerate' }).reason, /not a comparison/);
  assert.match(accepts({ builtDirty: true }).reason, /dirty/);
  assert.match(accepts({ builtDirty: undefined }).reason, /dirty/);
  assert.match(accepts({ stateSeal: undefined }).reason, /seal/);
  assert.match(accepts({ states: [{ ...baselineStates[0], status: 'PASS', diffs: [], pairHash: 'forged' }, ...baselineStates.slice(1)] }).reason, /seal/, 'a state edited after the run');
  assert.match(accepts({ states: baselineStates.slice(1), summary: { ...cleanBaseline.summary, states: 3 }, expectedCaptures: 3 }).reason, /seal/, 'a state removed after the run');
  assert.equal(evaluateBaseline({ report: null, verdicts: {}, slug: 'test', protoSha256: 'proto-a', captureCodeHash: 'cap-a' }).ok, false);
  assert.equal(evaluateBaseline({ report: cleanBaseline, verdicts: null, slug: 'test', protoSha256: 'proto-a', captureCodeHash: 'cap-a' }).ok, false);
});

test('a baseline that is not clean is still usable, but only its own clean PASS states are ever reused', () => {
  const failing = { ...baselineStates[0], status: 'FAIL', diffs: [{ severity: 'FAIL' }] };
  const mixed = [failing, ...baselineStates.slice(1)];
  const mixedBaseline = { ...cleanBaseline, states: mixed, stateSeal: stateSeal(mixed), summary: { ...cleanBaseline.summary, fail: 1 }, uncoveredControls: [{}], capsHit: [{}] };
  assert.equal(accepts(mixedBaseline).ok, true);
  assert.equal(stateReusable(baselineStates[1]), true);
  for (const bad of [{ status: 'FAIL' }, { status: 'MISSING' }, { status: 'UNREPRODUCIBLE' }, { status: 'TOOLING-ERROR' }, { diffs: [{ severity: 'FAIL' }] }, { diffs: undefined },
    { pairHash: undefined }, { builtHash: undefined }, { protoHash: undefined }, { shots: undefined }]) {
    assert.equal(stateReusable({ ...baselineStates[1], ...bad }), false, JSON.stringify(bad));
  }
  assert.equal(stateReusable(null), false);
  const jobs = mixed.map((state) => ({ state: { id: state.id, kind: 'screen', fixture: { who: 'pc' }, path: state.path, signature: { screenId: state.screenId } }, theme: 'dark', viewport: '1440' }));
  const reused = reusePlan({ baselineReport: mixedBaseline, plan: affectedScreens(['docs/a.md'], classify), jobs }).map((old) => old?.id ?? null);
  assert.deepEqual(reused, [null, 'r2', 'o1', 'm1'], 'the failed state is recaptured, the clean ones are reused');
});

test('the capture code hash ignores what only the report side reads, and nothing the capture reads', async () => {
  const deviation = { id: 'DEV-1', approved: false, note: 'a', scope: (state) => state.screenId === 'x', kinds: ['visible text lines'], pattern: /a/ };
  assert.deepEqual(captureView([deviation]), captureView([{ ...deviation, approved: true }]), 'approval is a decision, not a capture');
  assert.notDeepEqual(captureView([deviation]), captureView([{ ...deviation, note: 'another' }]), 'a limit copies its note into the diff');
  for (const change of [{ scope: (state) => state.screenId === 'y' }, { kinds: ['controls in order'] }, { pattern: /b/ }, { after: ['DEV-0'] }, { limit: true }, { id: 'DEV-2' }, { everything: () => true }]) {
    assert.notDeepEqual(captureView([deviation]), captureView([{ ...deviation, ...change }]), Object.keys(change)[0] + ' changes what is covered');
  }
  const gate = { slug: 'none-such', hooks: {}, deviations: [deviation] };
  const same = await captureCodeHash('none-such', gate);
  assert.equal(await captureCodeHash('none-such', { ...gate, deviations: [{ ...deviation, approved: true }] }), same);
  assert.notEqual(await captureCodeHash('none-such', { ...gate, deviations: [{ ...deviation, pattern: /zz/ }] }), same);
  assert.notEqual(await captureCodeHash('none-such', { ...gate, hooks: { captureContext: () => 1 } }), same);
});

test('reuse bookkeeping: only untouched screens with an identical state are reused, and their files are verified', async () => {
  const jobs = [...baselineStates.map((state) => ({ state: { id: state.id, kind: 'screen', fixture: { who: 'pc' }, path: state.path, signature: { screenId: state.screenId } },
    theme: 'dark', viewport: '1440' })),
  { state: { id: 'new', kind: 'screen', fixture: { who: 'pc' }, path: [], signature: { screenId: 'overview' } }, theme: 'dark', viewport: '1440' }];
  const plan = affectedScreens(['web/src/lib/redis.ts'], classify);
  const reused = reusePlan({ baselineReport: cleanBaseline, plan, jobs }).map((old) => old?.id ?? null);
  assert.deepEqual(reused, [null, null, null, 'm1', null], 'redis screens, the overview that summarises them and a state missing from the baseline are recaptured');
  const none = reusePlan({ baselineReport: cleanBaseline, plan: affectedScreens(['docs/a.md'], classify), jobs }).map((old) => old?.id ?? null);
  assert.deepEqual(none, ['r1', 'r2', 'o1', 'm1', null]);
  assert.deepEqual(reusePlan({ baselineReport: cleanBaseline, plan: affectedScreens(['go.mod'], classify), jobs }).filter(Boolean), []);
  const moved = structuredClone(jobs);
  moved[2].state.path = [{ name: 'different' }];
  assert.equal(reusePlan({ baselineReport: cleanBaseline, plan: affectedScreens([], classify), jobs: moved })[2], null, 'a changed path is not the same state');

  await temporary(async (directory) => {
    const from = path.join(directory, 'baseline');
    const to = path.join(directory, 'new');
    await Promise.all([mkdir(path.join(from, 'shots'), { recursive: true }), mkdir(path.join(to, 'shots'), { recursive: true })]);
    const old = baselineState('o1', 'overview');
    for (const side of ['proto', 'built', 'pair']) {
      old[side + 'Hash'] = sha256(side + ' bytes');
      await writeFile(path.join(from, old.shots[side]), side + ' bytes');
    }
    const taken = await takeReused(old, from, to);
    assert.equal(taken.reused, true);
    assert.equal(await readFile(path.join(to, old.shots.pair), 'utf8'), 'pair bytes');
    assert.equal(old.reused, undefined, 'the baseline state is not mutated');
    await writeFile(path.join(from, old.shots.built), 'tampered');
    assert.equal(await takeReused(old, from, to), null, 'a file that no longer matches its recorded hash is recaptured');
    assert.equal(await takeReused(baselineState('gone', 'overview'), from, to), null, 'a missing file is recaptured');
    assert.equal(await takeReused({ ...old, shots: { ...old.shots, pair: 'shots/../escape.png' } }, from, to), null);
  });

  const states = [{ ...baselineStates[2], reused: true }, { ...baselineStates[0] }, { ...baselineStates[3], reused: true, pairHash: 'changed' }];
  const verdict = (state) => ({ verdict: 'matches', note: 'read', pairHash: state.pairHash, builtHash: state.builtHash });
  const verdicts = Object.fromEntries(baselineStates.map((state) => [verdictKey(state), verdict(state)]));
  assert.deepEqual(Object.keys(reusedVerdicts(states, verdicts)), [verdictKey(baselineStates[2])],
    'a reused state counts only when the copied verdict still names its pictures; recaptured states are not seeded here');
  const summary = { reused: states.filter(({ reused: flag }) => flag).length, recaptured: states.filter(({ reused: flag }) => !flag).length };
  assert.deepEqual(summary, { reused: 2, recaptured: 1 });
});

test('seeding keeps current verdicts and fills only stale or empty ones', () => {
  const current = { verdict: 'matches', note: 'new', pairHash: 'a', builtHash: 'b' };
  const seeded = seedVerdicts({ one: current, two: { verdict: '', pairHash: 'a', builtHash: 'b' }, three: { ...current, pairHash: 'old' } },
    { one: { ...current, note: 'seed' }, two: { ...current, note: 'seed' }, three: { ...current, note: 'seed' }, four: { ...current, note: 'seed' } });
  assert.deepEqual(Object.fromEntries(Object.entries(seeded).map(([key, value]) => [key, value.note])),
    { one: 'new', two: 'seed', three: 'seed', four: 'seed' });
});

const image = (width, height, paint = () => [10, 20, 30]) => {
  const data = Buffer.alloc(width * height * 4);
  for (let at = 0; at < width * height; at++) data.set([...paint(at % width, Math.floor(at / width)), 255], at * 4);
  return { width, height, data };
};

test('pairsEquivalent: identical and sub-pixel noise pass, a real change or a size change does not', () => {
  const width = 200;
  const height = 100; // 20000 pixels, so 0.02 percent is 4 pixels
  const base = image(width, height);
  assert.equal(pairsEquivalent(base, image(width, height)), true);
  const nudged = (count, amount) => image(width, height, (x, y) => y === 0 && x < count ? [10 + amount, 20, 30] : [10, 20, 30]);
  assert.equal(pairsEquivalent(base, nudged(4, 30)), true, 'exactly at the limit');
  assert.equal(pairsEquivalent(base, nudged(5, 30)), false, 'one pixel over the limit');
  assert.equal(pairsEquivalent(base, nudged(1000, 24)), true, 'summed delta of exactly 24 is not counted');
  assert.equal(pairsEquivalent(base, nudged(1000, 25)), false);
  const channels = (red) => image(width, height, (x, y) => y === 0 && x < 1000 ? [10 + red, 28, 38] : [10, 20, 30]);
  assert.equal(pairsEquivalent(base, channels(8)), true, 'the channel deltas are summed: 8 + 8 + 8 = 24 is still inside');
  assert.equal(pairsEquivalent(base, channels(9)), false, '9 + 8 + 8 = 25 is over');
  const block = image(width, height, (x, y) => x < 20 && y < 20 ? [250, 250, 250] : [10, 20, 30]);
  assert.equal(pairsEquivalent(base, block), false, 'a changed block of 400 pixels');
  assert.equal(pairsEquivalent(base, image(width, height + 1)), false);
  assert.equal(pairsEquivalent(base, image(width + 1, height)), false);
});

test('carry-over copies a baseline verdict only for an unchanged structure and a noise-level pair', async () => {
  await temporary(async (directory) => {
    const from = path.join(directory, 'baseline');
    const to = path.join(directory, 'new');
    await Promise.all([mkdir(path.join(from, 'shots'), { recursive: true }), mkdir(path.join(to, 'shots'), { recursive: true })]);
    // Synthetic "png": width, height, then raw RGBA, decoded by the injected decoder.
    const encode = ({ width, height, data }) => Buffer.concat([Buffer.from(Uint32Array.of(width, height).buffer), data]);
    const decode = (buffer) => ({ width: buffer.readUInt32LE(0), height: buffer.readUInt32LE(4), data: buffer.subarray(8) });
    const flat = image(200, 100);
    const noisy = image(200, 100, (x, y) => y === 0 && x < 3 ? [200, 20, 30] : [10, 20, 30]);
    const changed = image(200, 100, (x, y) => x < 30 && y < 30 ? [200, 200, 200] : [10, 20, 30]);
    const seen = [['same', flat, flat], ['noise', flat, noisy], ['real', flat, changed], ['structure', flat, noisy], ['brandnew', flat, flat], ['unread', flat, flat]];
    const baseline = [];
    const states = [];
    const verdicts = {};
    for (const [id, before, after] of seen) {
      const old = baselineState(id, 'overview', { pairHash: sha256(encode(before)), builtHash: 'built-' + id, shots: { pair: 'shots/' + id + '.png' } });
      const state = { ...old, pairHash: id === 'same' ? old.pairHash : sha256(encode(after)), builtHash: id === 'same' ? old.builtHash : 'newbuilt-' + id };
      if (id === 'structure') state.diffs = [{ kind: 'headings in order', severity: 'INFO' }];
      if (id !== 'brandnew') baseline.push(old);
      if (id !== 'unread') verdicts[verdictKey(old)] = { verdict: 'matches', note: 'read ' + id, pairHash: old.pairHash, builtHash: old.builtHash };
      states.push(state);
      await writeFile(path.join(from, old.shots.pair), encode(before));
      await writeFile(path.join(to, state.shots.pair), encode(after));
    }
    const { carried, stats } = await carryVerdicts({ states, baselineStates: baseline, baselineVerdicts: verdicts, baselineDirectory: from, directory: to, decode });
    assert.deepEqual(Object.keys(carried).map((key) => key.split('|')[0]).sort(), ['noise', 'same']);
    assert.deepEqual(stats, { exact: 1, noise: 1 });
    const noise = carried[verdictKey(states[1])];
    assert.equal(noise.carried, 'noise');
    assert.equal(noise.verdict, 'matches');
    assert.equal(noise.pairHash, states[1].pairHash, 'the carried verdict names the new pictures');
    assert.equal(noise.builtHash, 'newbuilt-noise');
    assert.equal(carried[verdictKey(states[0])].carried, undefined, 'identical pictures are not noise');
    const reused = states.map((state) => ({ ...state, reused: true }));
    assert.deepEqual((await carryVerdicts({ states: reused, baselineStates: baseline, baselineVerdicts: verdicts, baselineDirectory: from, directory: to, decode })).carried, {});
    // A carried state is then ready: readiness reads the verdict like any other.
    assert.equal(readiness(passReport, { ...fullVerdicts, [key]: { ...matches, carried: 'noise', noiseFraction: 0 } }, gate).length, 0);
  });
});

// ---- carrying reviewed verdicts across a gate-code change (FID-25) ----------------------------------------------------------------
const carryAccepts = (changes, input = {}) => evaluateCarryBaseline({ report: { ...cleanBaseline, ...changes }, verdicts: {}, slug: 'test', protoSha256: 'proto-a', ...input });

test('a carry baseline needs only a complete, clean comparison of this gate and prototype; gate code and a dirty build do not matter', () => {
  assert.equal(carryAccepts({}).ok, true);
  assert.equal(carryAccepts({ gateCodeHash: 'code-b' }).ok, true, 'gate code changed');
  assert.equal(carryAccepts({ gateCodeHash: undefined }).ok, true, 'gate code not recorded');
  assert.equal(carryAccepts({ builtDirty: true }).ok, true, 'built from a dirty tree');
  assert.equal(carryAccepts({ builtDirty: undefined }).ok, true);
  assert.equal(carryAccepts({ gateCodeHash: 'code-b', builtDirty: true }).ok, true, 'both at once, as in the PR 693 baseline');
  assert.equal(carryAccepts({}, { slug: 'other' }).ok, false, 'another gate');
  assert.match(carryAccepts({ mode: 'enumerate' }).reason, /not a comparison/);
  assert.equal(carryAccepts({ protoSha256: 'proto-b' }).ok, true, 'a baseline made with another prototype is accepted for the carry question');
  assert.equal(carryAccepts({}, { protoSha256: 'proto-b' }).ok, true);
  assert.match(carryAccepts({ incomplete: true }).reason, /incomplete/);
  assert.match(carryAccepts({ expectedCaptures: 5 }).reason, /incomplete/);
  assert.match(carryAccepts({ states: [] }).reason, /incomplete/);
  for (const [name, change] of Object.entries({
    fail: { summary: { ...cleanBaseline.summary, fail: 1 } },
    missing: { summary: { ...cleanBaseline.summary, missing: 1 } },
    unreproducible: { summary: { ...cleanBaseline.summary, unreproducible: 1 } },
    'tooling-error': { summary: { ...cleanBaseline.summary, 'tooling-error': 1 } },
    'a failing state': { states: [{ ...baselineStates[0], status: 'FAIL' }, ...baselineStates.slice(1)] },
    'a FAIL diff': { states: [{ ...baselineStates[0], diffs: [{ severity: 'FAIL' }] }, ...baselineStates.slice(1)] },
    'tooling errors': { toolingErrors: [{}] },
    'uncovered controls': { uncoveredControls: [{}] },
    'a missing uncovered list': { uncoveredControls: undefined },
    caps: { capsHit: [{}] }
  })) assert.equal(carryAccepts(change).ok, false, name);
  assert.equal(evaluateCarryBaseline({ report: null, verdicts: {}, slug: 'test', protoSha256: 'proto-a' }).ok, false);
  assert.equal(evaluateCarryBaseline({ report: cleanBaseline, verdicts: null, slug: 'test', protoSha256: 'proto-a' }).ok, false);
  // Reuse, which skips recapturing, stays as strict as before for the very same baselines.
  for (const changes of [{ captureCodeHash: 'cap-b' }, { builtDirty: true }, { captureCodeHash: 'cap-b', builtDirty: true }]) {
    assert.equal(accepts(changes).ok, false, JSON.stringify(changes));
    assert.equal(carryAccepts(changes).ok, true, JSON.stringify(changes));
  }
  // Report-side code (the gate code hash) no longer blocks reuse; only the capture path does.
  assert.equal(accepts({ gateCodeHash: 'code-b' }).ok, true);
});

// Synthetic "png": width, height, then raw RGBA, decoded by the injected decoder.
const encodeRaw = ({ width, height, data }) => Buffer.concat([Buffer.from(Uint32Array.of(width, height).buffer), data]);
const decodeRaw = (buffer) => ({ width: buffer.readUInt32LE(0), height: buffer.readUInt32LE(4), data: buffer.subarray(8) });

test('across a gate-code change a verdict is carried only onto the same picture within the noise limit and the same structure', async () => {
  await temporary(async (directory) => {
    const from = path.join(directory, 'baseline');
    const to = path.join(directory, 'new');
    await Promise.all([mkdir(path.join(from, 'shots'), { recursive: true }), mkdir(path.join(to, 'shots'), { recursive: true })]);
    const flat = image(200, 100);
    const noisy = image(200, 100, (x, y) => y === 0 && x < 3 ? [200, 20, 30] : [10, 20, 30]);
    const changed = image(200, 100, (x, y) => x < 30 && y < 30 ? [200, 200, 200] : [10, 20, 30]);
    const info = [{ kind: 'headings in order', severity: 'INFO' }];
    const cases = [
      ['same', flat, flat], ['noise', flat, noisy], ['real', flat, changed], ['shape', flat, flat, { diffs: info }],
      ['failing', flat, flat, { status: 'FAIL', diffs: [{ kind: 'controls in order', severity: 'FAIL' }] }],
      ['brandnew', flat, flat], ['unread', flat, flat], ['oldfail', flat, flat], ['resized', flat, image(200, 101)],
      // Guards that no other case reaches first: each of these has the same structure and a pair within noise (or identical).
      ['failnodiffs', flat, noisy, { status: 'FAIL' }], ['otherpair', flat, noisy], ['chained', flat, noisy], ['outside', flat, noisy],
      ['tampered', flat, noisy], ['emptyverdict', flat, flat]
    ];
    const baseline = [];
    const states = [];
    const verdicts = {};
    for (const [id, before, after, change = {}] of cases) {
      const old = baselineState(id, 'overview', { pairHash: sha256(encodeRaw(before)), builtHash: 'built-' + id, shots: { pair: 'shots/' + id + '.png' } });
      const exact = id === 'same';
      const state = { ...old, pairHash: exact ? old.pairHash : sha256(encodeRaw(after)), builtHash: exact ? old.builtHash : 'newbuilt-' + id, ...change };
      if (id === 'outside') old.shots = { pair: 'shots/../../outside.png' };
      if (id === 'tampered') old.pairHash = 'not-the-hash-of-the-file';
      if (id !== 'brandnew') baseline.push(id === 'oldfail' ? { ...old, status: 'FAIL' } : old);
      if (id !== 'unread') verdicts[verdictKey(old)] = { verdict: 'matches', note: 'read ' + id, pairHash: old.pairHash, builtHash: old.builtHash };
      if (id === 'otherpair') verdicts[verdictKey(old)].pairHash = 'a-different-pair';
      if (id === 'chained') verdicts[verdictKey(old)].carried = 'noise';
      if (id === 'emptyverdict') verdicts[verdictKey(old)] = { pairHash: old.pairHash, builtHash: old.builtHash };
      states.push(state);
      await writeFile(id === 'outside' ? path.join(directory, 'outside.png') : path.join(from, old.shots.pair), encodeRaw(before)); // the 'outside' picture really exists, one folder above the baseline, with the right hash
      await writeFile(path.join(to, state.shots.pair), encodeRaw(after));
    }
    const run = (gateCodeChanged) => carryVerdicts({ states, baselineStates: baseline, baselineVerdicts: verdicts, baselineDirectory: from, directory: to,
      decode: decodeRaw, gateCodeChanged });
    const { carried, stats } = await run(true);
    assert.deepEqual(Object.keys(carried).map((key) => key.split('|')[0]).sort(), ['noise', 'same'],
      'a real change, another shape, a FAIL, a baseline FAIL, a missing baseline state, no verdict, a size change, a verdict for another pair, a verdict that was already carried by noise, a picture outside the baseline folder, a baseline picture that is not the file the verdict names and an empty verdict are all left for a person');
    assert.deepEqual(stats, { exact: 1, noise: 1 });
    const exact = carried[verdictKey(states[0])];
    assert.equal(exact.carried, undefined, 'identical pictures are not noise');
    assert.equal(exact.carriedAcrossGateCode, true);
    const noise = carried[verdictKey(states[1])];
    assert.equal(noise.carried, 'noise');
    assert.equal(noise.carriedAcrossGateCode, true);
    assert.equal(noise.pairHash, states[1].pairHash, 'the carried verdict names the new pictures');
    assert.equal(noise.builtHash, 'newbuilt-noise');
    // With the same gate code the verdicts carry exactly as before and are not marked.
    const same = await run(false);
    assert.deepEqual(same.stats, { exact: 1, noise: 1 });
    for (const verdict of Object.values(same.carried)) assert.equal('carriedAcrossGateCode' in verdict, false);
    // A carried verdict is ready like any other.
    assert.equal(readiness(passReport, { ...fullVerdicts, [key]: { ...matches, carried: 'noise', carriedAcrossGateCode: true, noiseFraction: 0 } }, gate).length, 0);
  });
});

test('evaluateCarryBaseline accepts another prototype and says so; evaluateBaseline still refuses it', () => {
  const other = carryAccepts({ protoSha256: 'proto-b' });
  assert.deepEqual(other, { ok: true, reason: '', protoChanged: true });
  assert.equal(carryAccepts({}).protoChanged, false);
  assert.equal(carryAccepts({}, { protoSha256: 'proto-b' }).protoChanged, true);
  assert.match(accepts({ protoSha256: 'proto-b' }).reason, /prototype changed/);
  assert.equal(accepts({ protoSha256: 'proto-b' }).ok, false);
  assert.equal(carryAccepts({ protoSha256: 'proto-b', mode: 'enumerate' }).ok, false, 'the other checks still apply');
});

test('across a prototype change only byte-identical pairs of an unchanged prototype are carried', async () => {
  await temporary(async (directory) => {
    const from = path.join(directory, 'baseline');
    const to = path.join(directory, 'new');
    await Promise.all([mkdir(path.join(from, 'shots'), { recursive: true }), mkdir(path.join(to, 'shots'), { recursive: true })]);
    const flat = image(200, 100);
    const noisy = image(200, 100, (x, y) => y === 0 && x < 3 ? [200, 20, 30] : [10, 20, 30]);
    const cases = [['same', flat, flat], ['noise', flat, noisy], ['otherproto', flat, flat, { protoHash: 'p-changed' }], ['noproto', flat, flat, { protoHash: undefined }]];
    const baseline = [];
    const states = [];
    const verdicts = {};
    for (const [id, before, after, change = {}] of cases) {
      const old = baselineState(id, 'overview', { pairHash: sha256(encodeRaw(before)), builtHash: 'built-' + id, shots: { pair: 'shots/' + id + '.png' } });
      const same = after === flat;
      const state = { ...old, pairHash: sha256(encodeRaw(after)), builtHash: same ? old.builtHash : 'newbuilt-' + id, ...change };
      if (id === 'noproto') old.protoHash = undefined;
      baseline.push(old);
      verdicts[verdictKey(old)] = { verdict: 'matches', note: 'read ' + id, pairHash: old.pairHash, builtHash: old.builtHash };
      states.push(state);
      await writeFile(path.join(from, old.shots.pair), encodeRaw(before));
      await writeFile(path.join(to, state.shots.pair), encodeRaw(after));
    }
    const run = (protoChanged) => carryVerdicts({ states, baselineStates: baseline, baselineVerdicts: verdicts, baselineDirectory: from, directory: to, decode: decodeRaw, protoChanged });
    const across = await run(true);
    assert.deepEqual(Object.keys(across.carried).map((key) => key.split('|')[0]), ['same'], 'noise, a changed protoHash and a missing protoHash are not carried');
    assert.deepEqual(across.stats, { exact: 1, noise: 0 });
    assert.equal(across.carried[verdictKey(states[0])].carriedAcrossPrototype, true);
    assert.equal(across.carried[verdictKey(states[0])].carried, undefined);
    // Without a prototype change the same input carries as before: the noise state and the protoHash-differing exact state too, unmarked.
    const plain = await run(false);
    assert.deepEqual(Object.keys(plain.carried).map((key) => key.split('|')[0]).sort(), ['noise', 'noproto', 'otherproto', 'same']);
    assert.deepEqual(plain.stats, { exact: 3, noise: 1 });
    for (const verdict of Object.values(plain.carried)) assert.equal('carriedAcrossPrototype' in verdict, false);
  });
});

test('a full run reuses only the clean PASS states of an unclean baseline, and refuses or recaptures anything tampered with', { skip: browserMissing }, async () => {
  const out = await mkdtemp(path.join(tmpdir(), 'fidelity-reuse-'));
  try {
    const narrow = { ...gate, classify: () => ({ screens: 'none' }) };
    const first = path.join(out, 'first');
    const args = (directory) => ['--gate', gate.slug, '--out', directory, '--built', urlFor(protoPath)];
    const changed = path.join(out, 'changed.txt');
    await writeFile(changed, 'docs/note.md\n');
    assert.equal(await run(options(args(first)), narrow), 1);
    const original = await readJson(path.join(first, 'report.json'));
    assert.ok(original.captureCodeHash && original.stateSeal, 'a run records its capture code hash and its seal');
    assert.ok(original.states.length >= 3, 'the tests need a few states');
    const baselineFrom = async (edit) => {
      const directory = path.join(out, 'baseline-' + Math.random().toString(36).slice(2));
      await cp(first, directory, { recursive: true });
      const report = structuredClone(original);
      report.builtCommit = 'abc';
      report.builtDirty = false;
      edit(report, directory);
      await writeJson(path.join(directory, 'report.json'), report);
      return directory;
    };
    const reseal = (report) => { report.stateSeal = stateSeal(report.states); };
    const secondRun = async (baseline, name) => {
      const directory = path.join(out, name);
      await run(options([...args(directory), '--baseline', baseline, '--changed-files', changed]), narrow);
      return readJson(path.join(directory, 'report.json'));
    };
    const total = original.states.length;

    // 1. Nothing touched, clean baseline: every state is reused and the result matches.
    const clean = await secondRun(await baselineFrom(() => {}), 'reuse-all');
    assert.equal(clean.incremental.used, true, clean.incremental.reason);
    assert.equal(clean.summary.reused, total);
    assert.deepEqual(clean.states.map(({ id, status, pairHash }) => [id, status, pairHash]), original.states.map(({ id, status, pairHash }) => [id, status, pairHash]));
    assert.equal(clean.captureCodeHash, original.captureCodeHash);

    // 2. A baseline with one FAIL is still used: that state is recaptured (and passes now), the others are reused.
    const unclean = await secondRun(await baselineFrom((report) => {
      report.states[0] = { ...report.states[0], status: 'FAIL', diffs: [{ severity: 'FAIL', kind: 'x' }] };
      report.summary.fail = 1; report.summary.pass -= 1; reseal(report);
    }), 'reuse-most');
    assert.equal(unclean.incremental.used, true, unclean.incremental.reason);
    assert.equal(unclean.summary.recaptured, 1);
    assert.equal(unclean.summary.reused, total - 1);
    assert.equal(unclean.states[0].reused, undefined);
    assert.equal(unclean.states[0].status, original.states[0].status, 'the recaptured state is judged afresh');

    // 3. A baseline edited after the run (a FAIL turned into a PASS, or a state dropped) no longer matches its seal: nothing is reused.
    for (const [name, edit] of Object.entries({
      'a changed hash': (report) => { report.states[1] = { ...report.states[1], pairHash: 'forged' }; },
      'a removed state': (report) => { report.states = report.states.slice(1); report.summary.states -= 1; report.expectedCaptures -= 1; }
    })) {
      const refused = await secondRun(await baselineFrom(edit), 'forged-' + name.replaceAll(' ', '-'));
      assert.equal(refused.incremental.used, false, name);
      assert.match(refused.incremental.reason, /seal/, name);
      assert.equal(refused.summary.reused, 0, name);
    }

    // 4. Someone who rewrites the report AND its seal still cannot make a wrong picture count: the file is checked against its recorded hash.
    const picture = await baselineFrom((report, directory) => {
      report.states[1] = { ...report.states[1], pairHash: 'rewritten' }; reseal(report);
    });
    const rewritten = await secondRun(picture, 'resealed');
    assert.equal(rewritten.incremental.used, true);
    assert.equal(rewritten.summary.recaptured, 1, 'the state whose recorded hash does not match its picture file is recaptured');
    assert.equal(rewritten.states[1].pairHash, original.states[1].pairHash);

    // 5. Report-side code changing does not throw the baseline away; a changed capture path does.
    const reportSide = await secondRun(await baselineFrom((report) => { report.gateCodeHash = 'older-report-side-code'; }), 'report-side-change');
    assert.equal(reportSide.incremental.used, true, 'report-side code changed, captures did not: ' + reportSide.incremental.reason);
    const capture = await secondRun(await baselineFrom((report) => { report.captureCodeHash = 'older-capture-code'; }), 'capture-change');
    assert.equal(capture.incremental.used, false);
    assert.match(capture.incremental.reason, /capture code changed/);
  } finally {
    await rm(out, { recursive: true, force: true });
  }
});

test('a full run with only a carry baseline recaptures every state and carries reviewed verdicts across the gate-code change', { skip: browserMissing }, async () => {
  const out = await mkdtemp(path.join(tmpdir(), 'fidelity-carry-'));
  try {
    const first = path.join(out, 'first');
    const second = path.join(out, 'second');
    const base = (directory) => ['--gate', gate.slug, '--out', directory];
    const args = (directory) => [...base(directory), '--built', urlFor(protoPath)];
    assert.equal(await run(options(args(first)), gate), 1);
    const firstReport = await readJson(path.join(first, 'report.json'));
    const verdictFile = path.join(first, 'verdicts.json');
    const reviewed = await readJson(verdictFile);
    for (const entry of Object.values(reviewed)) { entry.verdict = 'matches'; entry.note = 'Read by a person'; }
    await writeJson(verdictFile, reviewed);
    assert.equal(await run(options([...base(first), '--check-verdicts']), gate), 0);
    // Make the baseline look like PR 693's: older gate code, built from a dirty tree. Reuse must refuse it; carrying must not.
    await writeJson(path.join(first, 'report.json'), { ...firstReport, gateCodeHash: 'older-gate-code', captureCodeHash: 'older-capture-code', builtDirty: true });

    assert.equal(await run(options([...args(second), '--baseline', first]), gate), 0, 'every pair carried, so nothing is left to read');
    const report = await readJson(path.join(second, 'report.json'));
    assert.equal(report.incremental.used, false);
    assert.match(report.incremental.reason, /capture code changed/);
    assert.equal(report.summary.reused, 0, 'a carry never skips a capture');
    assert.equal(report.summary.recaptured, report.states.length);
    assert.equal(report.incremental.carry.gateCodeChanged, true);
    assert.equal(report.incremental.carry.baselineBuiltDirty, true);
    assert.equal(report.incremental.carry.exact + report.incremental.carry.noise, report.states.length);
    const verdicts = await readJson(path.join(second, 'verdicts.json'));
    assert.equal(Object.keys(verdicts).length, report.states.length);
    for (const entry of Object.values(verdicts)) {
      assert.equal(entry.verdict, 'matches');
      assert.equal(entry.carriedAcrossGateCode, true);
    }
    // A baseline made with another prototype is accepted for the carry, but only byte-identical pairs of an unchanged per-state prototype carry,
    // and each carried verdict says it crossed a prototype change. (Here the pictures really are identical, so every pair carries.)
    await writeJson(path.join(first, 'report.json'), { ...firstReport, gateCodeHash: 'older-gate-code', builtDirty: true, protoSha256: 'another-prototype' });
    assert.equal(await run(options([...args(path.join(out, 'third')), '--baseline', first]), gate), 0);
    const third = await readJson(path.join(out, 'third', 'report.json'));
    assert.equal(third.incremental.carry.protoChanged, true);
    assert.equal(third.incremental.carry.noise, 0, 'no noise carry across a prototype change');
    assert.equal(third.incremental.carry.exact, third.states.length);
    for (const entry of Object.values(await readJson(path.join(out, 'third', 'verdicts.json')))) assert.equal(entry.carriedAcrossPrototype, true);
  } finally {
    await rm(out, { recursive: true, force: true });
  }
});

test('delta lists unread states and visibly moved carried ones, and says so when nothing changed', async () => {
  const states = baselineStates.map((state) => ({ ...state }));
  const verdict = (state, extra = {}) => ({ verdict: 'matches', note: '', pairHash: state.pairHash, builtHash: state.builtHash, ...extra });
  const verdicts = {
    [verdictKey(states[0])]: verdict(states[0]),
    [verdictKey(states[1])]: verdict(states[1], { carried: 'noise', noiseFraction: 0.00001 }),
    [verdictKey(states[2])]: verdict(states[2], { carried: 'noise', noiseFraction: 0.00019 }),
    [verdictKey(states[3])]: { verdict: '', note: '', pairHash: states[3].pairHash, builtHash: states[3].builtHash }
  };
  assert.deepEqual(deltaStates({ states }, verdicts, baselineStates).map(({ id }) => id), ['o1', 'm1']);
  const mask = changedMask(image(4, 1), image(4, 1, (x) => x === 2 ? [255, 255, 255] : [10, 20, 30]));
  assert.equal(mask.changed, 1);
  assert.deepEqual([...mask.data.subarray(8, 12)], [220, 20, 40, 255]);

  await temporary(async (directory) => {
    const report = { states: [], summary: { notExercised: [] } };
    report.states = states;
    const everyVerdict = Object.fromEntries(states.map((state) => [verdictKey(state), verdict(state)]));
    const empty = await writeSheets(directory, report, { verdicts: everyVerdict, baseline: { report: cleanBaseline, directory }, images: null });
    assert.deepEqual(Object.keys(empty).sort(), ['mongodb form', 'overview', 'redis form', 'redis guide']);
    assert.match(await readFile(path.join(directory, 'delta.html'), 'utf8'), /No state changed visibly/);
    assert.equal(report.delta.states, 0);
    await writeSheets(directory, { ...report, states: states.map((state) => ({ ...state, shots: { ...state.shots } })) }, { verdicts, baseline: { report: cleanBaseline, directory }, images: null });
    const html = await readFile(path.join(directory, 'delta.html'), 'utf8');
    assert.match(html, /2 states to read/);
    assert.match(html, /Baseline pair/);
    assert.match(html, /New pair/);
    await writeSheets(directory, report, undefined);
    assert.match(await readFile(path.join(directory, 'delta.html'), 'utf8'), /No baseline run was used/);
  });
});

test('timing is printed in the summary and in the markdown and html headers', async () => {
  const timing = { enumerateS: 1.5, captureProtoS: 2.25, captureBuiltS: 3.75, diffS: 0.5, reportS: 0.25, totalS: 4.5 };
  const report = { ...passReport, gate: 'test', protoSha256: 'p', timing, sheets: {}, uncoveredControls: [], capsHit: [],
    summary: { ...passReport.summary, pass: 4, fail: 0, missing: 0, unreproducible: 0, reused: 3, recaptured: 1, pairs: 0 } };
  const lines = [];
  const log = console.log;
  console.log = (line) => lines.push(line);
  try { printSummary(report, '/tmp/x', []); } finally { console.log = log; }
  assert.ok(lines.some((line) => /enumerate 1\.5 s.*prototype capture 2\.25 s.*built capture 3\.75 s.*diff 0\.5 s.*report 0\.25 s.*total 4\.5 s/.test(line)), lines.join('\n'));
  assert.ok(lines.some((line) => /reused 3 \| recaptured 1/.test(line)));
  await temporary(async (directory) => {
    await writeReports(directory, structuredClone({ ...report, states: [] }), {});
    const written = await readJson(path.join(directory, 'report.json'));
    for (const field of ['enumerateS', 'captureProtoS', 'captureBuiltS', 'diffS', 'reportS', 'totalS']) assert.equal(typeof written.timing[field], 'number', field);
    assert.match(await readFile(path.join(directory, 'report.md'), 'utf8'), /Timing: enumerate 1\.5 s/);
    assert.match(await readFile(path.join(directory, 'report.html'), 'utf8'), /Timing: enumerate 1\.5 s/);
  });
});

test('worker count defaults to 60 percent of the cores and GATE_WORKERS overrides it', () => {
  assert.equal(workerCount({}, 10), 6);
  assert.equal(workerCount({}, 1), 1);
  assert.equal(workerCount({ GATE_WORKERS: '' }, 10), 6);
  assert.equal(workerCount({ GATE_WORKERS: '12' }, 10), 12);
  assert.equal(workerCount({ GATE_WORKERS: '64' }, 10), 64);
  for (const bad of ['0', '65', '2.5', '-1', 'many', ' 4']) assert.throws(() => workerCount({ GATE_WORKERS: bad }, 10), /GATE_WORKERS/, bad);
});

test('option parsing: cache, baseline and changed-files are comparison options only', () => {
  const base = ['--gate', 'test', '--out', '/tmp/o'];
  const parsed = options([...base, '--built', 'http://localhost/', '--cache', '/tmp/c', '--baseline', '/tmp/b', '--changed-files', '/tmp/list']);
  assert.deepEqual([parsed.cache, parsed.baseline, parsed.changedFiles], ['/tmp/c', '/tmp/b', '/tmp/list']);
  assert.throws(() => options([...base, '--built', 'http://localhost/', '--changed-files', '/tmp/list']), /needs --baseline/);
  assert.throws(() => options([...base, '--check-verdicts', '--baseline', '/tmp/b']), /does not take/);
  assert.throws(() => options([...base, '--enumerate-only', '--baseline', '/tmp/b']), /apply to a comparison/);
  assert.throws(() => options([...base, '--built', 'http://localhost/', '--baseline', '/tmp/o']), /different directory/);
});

test('cache key changes with a prototype byte, a fixture, or a prototype-side gate file, but not a built-side file', async () => {
  await temporary(async (directory) => {
    const files = ['gate/enumerate.mjs', 'gate/driver.mjs', 'gate/capture.mjs', 'gate/diff.mjs', 'gate/runtime.mjs', 'gates/test/index.mjs', 'gates/test/built-fixtures.mjs',
      'gate/report.mjs', 'gates/test/deviations.mjs'];
    for (const file of files) {
      await mkdir(path.join(directory, path.dirname(file)), { recursive: true });
      await writeFile(path.join(directory, file), '// ' + file + '\n');
    }
    const base = pathToFileURL(directory + path.sep);
    const fixtures = [{ who: 'pc' }];
    const keyFor = async (protoBytes = 'prototype', list = fixtures) => cacheKey({ protoBytes: Buffer.from(protoBytes), codeHash: await protoCodeHash('test', gate, base), fixtures: list });
    const original = await keyFor();
    assert.equal(await keyFor(), original, 'stable');
    assert.notEqual(await keyFor('prototypf'), original, 'one prototype byte');
    assert.notEqual(await keyFor('prototype', [{ who: 'other' }]), original, 'fixture list');
    for (const file of ['gate/enumerate.mjs', 'gate/driver.mjs', 'gate/capture.mjs', 'gate/diff.mjs', 'gate/runtime.mjs', 'gates/test/index.mjs']) {
      await writeFile(path.join(directory, file), '// changed\n');
      assert.notEqual(await keyFor(), original, file);
      await writeFile(path.join(directory, file), '// ' + file + '\n');
      assert.equal(await keyFor(), original, 'restored ' + file);
    }
    for (const file of ['gates/test/built-fixtures.mjs', 'gate/report.mjs', 'gates/test/deviations.mjs']) {
      await writeFile(path.join(directory, file), '// changed\n');
      assert.equal(await keyFor(), original, file + ' is built side only');
    }
  });
});

test('cache entries round-trip, reject a damaged picture, and leave no temporary files', async () => {
  await temporary(async (directory) => {
    const cache = openCache(directory, 'key-one');
    const state = { id: 's1', fixture: { who: 'pc' }, path: [{ name: 'Open' }] };
    const dimensions = { theme: 'dark', viewport: '1440' };
    assert.equal(await loadEnumeration(cache), null);
    assert.equal(await loadProto(cache, state, dimensions), null);
    await saveEnumeration(cache, [state], { uncoveredControls: [], capsHit: [], toolingErrors: [] });
    assert.deepEqual((await loadEnumeration(cache)).states, [state]);
    const image = Buffer.from('png bytes');
    const saved = await saveProto(cache, state, dimensions, { result: { missing: 0 }, snapshot: { lines: ['a'], gone: undefined }, image, diagnostics: 'ignored' });
    assert.deepEqual(saved.snapshot, { lines: ['a'] }, 'a miss hands on exactly what a hit will read');
    const hit = await loadProto(cache, state, dimensions);
    assert.deepEqual({ ...hit, image: hit.image.toString() }, { result: { missing: 0 }, snapshot: { lines: ['a'] }, image: 'png bytes', diagnostics: null });
    assert.equal(await loadProto(cache, state, { theme: 'light', viewport: '1440' }), null, 'another theme is another entry');
    assert.equal(await loadProto(cache, { ...state, path: [] }, dimensions), null, 'another path is another entry');
    const folder = path.join(cache.dir, 'states');
    const [png] = (await readdir(folder)).filter((name) => name.endsWith('.png'));
    await writeFile(path.join(folder, png), 'damaged');
    assert.equal(await loadProto(cache, state, dimensions), null);
    // Two runs filling the same entry at once end with one valid entry and no temp leftovers.
    await Promise.all([1, 2, 3, 4].map(() => saveProto(cache, state, dimensions, { result: {}, snapshot: {}, image })));
    assert.ok(await loadProto(cache, state, dimensions));
    assert.deepEqual([...(await readdir(folder)), ...(await readdir(cache.dir))].filter((name) => name.endsWith('.tmp')), []);
  });
});

test('the deviations source counts except the approval flag, so a changed helper is a changed capture', () => {
  const source = `const endsOn = (s) => s.at(-1) === 'x';\nexport const deviations = [\n  { id: 'LIM-1', approved: false, note: 'n', applies: endsOn },\n  { id: 'DEV-1', approved: true /* nachi 12 Dec 2026, message cmsg_1 */, note: 'm' }\n];`;
  const approved = source.replace("approved: false", "approved: true /* nachi 13 Dec 2026 07:56 UTC, message cmsg_2 */");
  assert.equal(withoutApprovals(approved), withoutApprovals(source), 'approving an entry and recording who did');
  assert.notEqual(withoutApprovals(source.replace("=== 'x'", "!== 'x'")), withoutApprovals(source), 'a helper changed');
  assert.notEqual(withoutApprovals(source.replace("note: 'n'", "note: 'other'")), withoutApprovals(source), 'a note changed');
  assert.notEqual(withoutApprovals(source.replace("id: 'DEV-1'", "id: 'DEV-2'")), withoutApprovals(source));
});

test('a recorded picture path must stay inside shots/, as a plain forward-slash path', () => {
  assert.equal(safeShot('shots/a-dark-1440-pair.png'), true);
  for (const bad of [undefined, 42, '', 'shots/', 'shots/../x.png', 'shots/..\\..\\x.png', 'shots\\x.png', 'shots/a\\b.png', '/shots/x.png', 'C:/x.png', 'shots/C:x.png', 'shots//x.png', 'shots/./x.png', 'other/x.png', 'shots/a\0b.png']) {
    assert.equal(safeShot(bad), false, JSON.stringify(bad));
  }
});

test('only tools that cannot reach a built screen are classified as touching none', () => {
  for (const file of ['tools/ci/impact.mjs', 'tools/instant/matrix.mjs', 'tools/factory/x.mjs', 'tools/prototypes/test-attest.mjs', 'tools/prototypes/attest.mjs']) assert.equal(classify(file).screens, 'none', file);
  for (const file of ['tools/e2e/support/bbStatus.ts', 'tools/e2e/support/launcher.ts', 'tools/prototypes/gate/capture.mjs', 'tools/prototypes/fidelity-gate.mjs', 'tools/prototypes/gates/blackbox-status/deviations.mjs', 'tools/unknown/x.mjs']) {
    assert.equal(classify(file).screens, 'all', file);
  }
});

test('a built entry failure is never picture-compared and a failed job is named', async () => {
  const ok = { protoResult: {}, builtResult: {}, limit: false, deviations: [], protoSnapshot: { regions: [] }, builtSnapshot: { regions: [] } };
  assert.equal(shouldComparePictures(ok), true);
  assert.equal(shouldComparePictures({ ...ok, builtResult: { entryFailure: 'no entry' } }), false);
  assert.equal(shouldComparePictures({ ...ok, builtSnapshot: null }), false);
  assert.equal(shouldComparePictures({ ...ok, protoSnapshot: null }), false);
  assert.equal(shouldComparePictures({ ...ok, deviations: ['D-1'] }), false);
  const cause = new TypeError('boom');
  await assert.rejects(captureStateNamed(() => Promise.reject(cause), { id: 's7', signature: { screenId: 'home' } }, 'dark', '1440'), (error) => {
    assert.ok(error.message.startsWith('state s7 dark 1440 (screen home): boom'));
    assert.equal(error.cause, cause);
    return true;
  });
  assert.equal(await captureStateNamed(async () => 5, { id: 's' }, 'dark', '1440'), 5);
});

test('a missing page snapshot fails unless something already explains it', () => {
  const ok = { protoResult: {}, builtResult: {}, limit: false, protoSnapshot: { regions: [] }, builtSnapshot: { regions: [] } };
  assert.equal(missingSnapshotFailure(ok), null);
  assert.equal(missingSnapshotFailure({ ...ok, builtSnapshot: null }), 'no page snapshot was taken for the built page');
  assert.equal(missingSnapshotFailure({ ...ok, protoSnapshot: null }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...ok, builtResult: { entryFailure: 'no entry' }, builtSnapshot: null }), null);
  assert.equal(missingSnapshotFailure({ ...ok, builtResult: { missing: 1 }, builtSnapshot: null }), null);
  assert.equal(missingSnapshotFailure({ ...ok, protoResult: { missing: 1 }, protoSnapshot: null }), null);
  assert.equal(missingSnapshotFailure({ ...ok, limit: { id: 'L-1' }, builtSnapshot: null }), null);
  // An explanation on one side never hides a missing snapshot on the other side.
  const both = { ...ok, protoSnapshot: null, builtSnapshot: null };
  assert.equal(missingSnapshotFailure({ ...ok, limit: { id: 'L-1' }, protoSnapshot: null }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...ok, builtResult: { missing: 1 }, protoSnapshot: null }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...ok, builtResult: { entryFailure: 'x' }, protoSnapshot: null }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...ok, builtResult: { unreproducible: 'x' }, protoSnapshot: null }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...ok, protoResult: { missing: 1 }, builtSnapshot: null }), 'no page snapshot was taken for the built page');
  assert.equal(missingSnapshotFailure(both), 'no page snapshot was taken for the prototype and built page');
  assert.equal(missingSnapshotFailure({ ...both, protoResult: { missing: 1 } }), 'no page snapshot was taken for the built page');
  assert.equal(missingSnapshotFailure({ ...both, limit: { id: 'L-1' } }), 'no page snapshot was taken for the prototype page');
  assert.equal(missingSnapshotFailure({ ...both, protoResult: { missing: 1 }, limit: { id: 'L-1' } }), null);
});

test('an entry failure always has non-empty text', async () => {
  const fallback = 'the built page did not reach its entry step';
  assert.equal(entryFailureText(new Error()), fallback);
  assert.equal(entryFailureText(new Error('\nsecond line')), fallback);
  assert.equal(entryFailureText(new Error('first\nsecond')), 'first');
  // Through the real entry path: an empty-message openBuilt error still yields a truthy entryFailure.
  const page = { goto: async () => null };
  const gate = { protoPath: 'x.html', hooks: { openBuilt: async () => { throw new Error(); } } };
  const result = await runPath(page, 'built', {}, [], { gate, builtUrl: 'http://localhost/', containerHints: [] });
  assert.equal(result.entryFailure, fallback);
});

// A gate's resolveStep hook (BL-1008 P-11): where a control's name depends on the screen width, the gate may hand the driver the control
// to press. Its locator is used on both sides; nothing returned keeps the name lookup; a step inside a group is never resolved.
test('resolveStep: a gate-found control is pressed on both sides, and the name lookup stays the default', async () => {
  for (const side of ['proto', 'built']) {
    const pressed = [], asked = [];
    const control = (name) => ({ waitFor: async () => {}, count: async () => 1, click: async () => { pressed.push(name); },
      evaluateAll: async (fn) => { pressed.push(name); return true; }, nth: () => control(name) });
    const scope = { getByRole: (role, { name }) => control(name), locator: () => scope };
    const page = { goto: async () => ({ ok: () => true }), evaluate: async () => -1, locator: () => scope };
    const gate = { protoPath: 'x.html', hooks: {
      containers: { proto: [], built: [] },
      resolveStep: async (p, s, fixture, step, where) => { asked.push(step.name); assert.equal(s, side); assert.equal(where, scope); return step.name === 'Wide name' ? control('narrow control') : undefined; }
    } };
    const steps = [{ role: 'button', name: 'Wide name', action: 'click' }, { role: 'button', name: 'Plain', action: 'click' }];
    const result = await runPath(page, side, {}, steps, { gate, builtUrl: 'http://localhost/', containerHints: new Map() });
    assert.equal(result.missing, undefined, side + ': ' + result.message);
    assert.deepEqual(pressed, ['narrow control', 'Plain'], side);
    assert.deepEqual(asked, ['Wide name', 'Plain'], side);
  }
  // A step inside a group (an option of a select) is never handed to the hook.
  const asked = [];
  const option = { waitFor: async () => {}, evaluate: async () => 0, nth: () => option };
  const select = { selectOption: async () => {}, nth: () => select, getByRole: () => option };
  const scope = { getByRole: (role) => (role === 'combobox' ? select : option) };
  const page = { goto: async () => ({ ok: () => true }), evaluate: async () => -1, locator: () => scope };
  const gate = { protoPath: 'x.html', hooks: { containers: { proto: [], built: [] }, resolveStep: async (p, s, f, step) => { asked.push(step.name); } } };
  const steps = [{ role: 'option', name: 'Two', group: { role: 'combobox', name: 'Pick' }, action: 'select' }];
  const result = await runPath(page, 'built', {}, steps, { gate, builtUrl: 'http://localhost/', containerHints: new Map() });
  assert.equal(result.missing, undefined, result.message);
  assert.deepEqual(asked, []);
});

// DEV-20 (the "Check this PC" doctor buttons) and DEV-21 (what they push around, only after DEV-20 covered something).
const doctorGate = { deviations: blackboxDeviations };
const doctorState = () => ({ screenId: 'overview', fixture: { who: 'pc', data: 'real', prob: 'none', outcome: 'pass', drives: 'real', screen: 'status' }, viewport: '1440', theme: 'dark', path: [{ name: 'Open status: web' }] });
const fail = (kind, proto, built) => ({ kind, severity: 'FAIL', proto, built });
const button = (name) => ({ role: 'button', name, disabled: false, expanded: null, checked: null, selected: null });
const doctorDiffs = (name = 'Find out why') => [
  fail('controls in order', [], [button(name)]),
  fail('visible text lines', [], [name]),
  fail('element styles', ['div.hl-act[0] flexWrap: nowrap', 'div.hl-act[0] justifyContent: normal'], ['div.hl-act[0] flexWrap: wrap', 'div.hl-act[0] justifyContent: flex-end']),
  fail('picture', null, null)
];

test('DEV-20 and DEV-21 cover the Find out why button, its knock-on style and the picture', () => {
  const diffs = doctorDiffs();
  const used = coverDeviations(doctorGate, doctorState(), diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['DEVIATION', 'DEVIATION', 'DEVIATION', 'DEVIATION']);
  assert.deepEqual(diffs.map((d) => d.deviation), ['DEV-20', 'DEV-20', 'DEV-21', 'DEV-21']);
  assert.deepEqual([...used].sort(), ['DEV-20', 'DEV-21']);
});

test('an extra uncovered difference stays a FAIL while the doctor differences are covered', () => {
  const diffs = [...doctorDiffs(), fail('element styles', ['details.lv-more[0] size: 304x44'], ['details.lv-more[0] size: 304x32'])];
  coverDeviations(doctorGate, doctorState(), diffs);
  assert.equal(diffs[4].severity, 'FAIL');
  assert.equal(diffs[4].deviation, undefined);
  assert.deepEqual(diffs.slice(0, 4).map((d) => d.severity), ['DEVIATION', 'DEVIATION', 'DEVIATION', 'DEVIATION']);
  assert.ok(diffs.some((d) => d.severity === 'FAIL'), 'the state still fails overall');
});

test('a picture difference with no doctor control stays a FAIL', () => {
  const diffs = [fail('picture', null, null), fail('element styles', ['div.hl-act[0] flexWrap: nowrap'], ['div.hl-act[0] flexWrap: wrap'])];
  const used = coverDeviations(doctorGate, doctorState(), diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['FAIL', 'FAIL']);
  assert.deepEqual(used, []);
});

test('a button with a different name is not covered by DEV-20, and so DEV-21 does not apply either', () => {
  for (const name of ['Check this PCs', 'Find out why now', 'check this PC']) {
    const diffs = doctorDiffs(name);
    const used = coverDeviations(doctorGate, doctorState(), diffs);
    assert.equal(diffs[0].severity, 'FAIL', name);
    assert.equal(diffs[1].severity, 'FAIL', name);
    assert.equal(diffs[3].severity, 'FAIL', name);
    assert.deepEqual(used, [], name);
  }
});

test('DEV-20 covers all four doctor buttons and not the case guide', () => {
  for (const name of ['Find out why', 'Not sure why? Check this PC', 'Not sure why it stopped? Check this PC', 'Check this PC']) {
    const diffs = [fail('controls in order', [], [button(name)]), fail('visible text lines', [], [name])];
    coverDeviations(doctorGate, doctorState(), diffs);
    assert.deepEqual(diffs.map((d) => d.deviation), ['DEV-20', 'DEV-20'], name);
  }
  const diffs = [fail('visible text lines', [], ['Check this PC'])];
  coverDeviations(doctorGate, { ...doctorState(), screenId: 'case' }, diffs);
  assert.equal(diffs[0].severity, 'FAIL');
});

// DEV-22: the same wrapping button row on the overview of another server, where no doctor button is shown.
const rowStyle = () => fail('element styles', ['div.hl-act[0] flexWrap: nowrap', 'div.hl-act[0] justifyContent: normal'], ['div.hl-act[0] flexWrap: wrap', 'div.hl-act[0] justifyContent: flex-end']);
const otherState = () => ({ ...doctorState(), fixture: { ...doctorState().fixture, who: 'other' } });

test('DEV-22 covers the wrapping button row on the other-server overview', () => {
  for (const viewport of ['1440', '390']) {
    const diffs = [rowStyle()];
    const used = coverDeviations(doctorGate, { ...otherState(), viewport }, diffs);
    assert.equal(diffs[0].severity, 'DEVIATION', viewport);
    assert.equal(diffs[0].deviation, 'DEV-22', viewport);
    assert.deepEqual(used, ['DEV-22'], viewport);
  }
});

test('DEV-22 does not cover the same row style on a this-PC overview', () => {
  const diffs = [rowStyle()];
  const used = coverDeviations(doctorGate, doctorState(), diffs);
  assert.equal(diffs[0].severity, 'FAIL');
  assert.deepEqual(used, []);
});

test('DEV-22 does not cover a size difference of the button row on the other-server overview', () => {
  const diffs = [rowStyle(), fail('element styles', ['div.hl-act[0] size: 311x44'], ['div.hl-act[0] size: 311x72'])];
  coverDeviations(doctorGate, otherState(), diffs);
  assert.equal(diffs[1].severity, 'FAIL');
  assert.equal(diffs[1].deviation, undefined);
  assert.ok(diffs.some((d) => d.severity === 'FAIL'), 'the state still fails overall');
});

// DEV-21 sizes: any size of the button row and the headline boxes is a knock-on, but only where DEV-20 fired on a status screen.
const sizeDiffs = () => [
  fail('element styles', ['div.hl-act[0] size: 311x44'], ['div.hl-act[0] size: 311x72']),
  fail('element styles', ['div.good.headline[0] size: 358x158'], ['div.good.headline[0] size: 358x186'])
];

test('DEV-21 covers any size of the button row and good headline when a doctor button is shown', () => {
  const diffs = [fail('controls in order', [], [button('Find out why')]), ...sizeDiffs()];
  coverDeviations(doctorGate, { ...doctorState(), viewport: '390' }, diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['DEVIATION', 'DEVIATION', 'DEVIATION']);
  assert.deepEqual(diffs.map((d) => d.deviation), ['DEV-20', 'DEV-21', 'DEV-21']);
});

test('the same size differences without a doctor control stay a FAIL', () => {
  const diffs = sizeDiffs();
  const used = coverDeviations(doctorGate, { ...doctorState(), viewport: '390' }, diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['FAIL', 'FAIL']);
  assert.deepEqual(used, []);
});

test('DEV-21 size differences stay a FAIL in the case screen', () => {
  const diffs = [fail('element styles', ['div.hl-act[0] size: 311x44'], ['div.hl-act[0] size: 311x72']), ...sizeDiffs()];
  coverDeviations(doctorGate, { ...doctorState(), screenId: 'case', viewport: '390' }, diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['FAIL', 'FAIL', 'FAIL']);
});

// DEV-21 residuals: the shifted quiet-button numbering, the taller dialog and its scroll area (only where DEV-20 fired).
const withDoctor = (...diffs) => [fail('controls in order', [], [button('Find out why')]), ...diffs];
const quietDiffs = (fontSize = '14px') => [
  fail('element styles', ['button.btn.quiet[1] fontSize: 13px'], ['button.btn.quiet[1] fontSize: ' + fontSize]),
  fail('element styles', ['button.btn.quiet[2] lineHeight: 19.5px'], ['button.btn.quiet[2] lineHeight: 21px'])
];

test('DEV-21 covers the shifted quiet-button font size and line height only with a doctor button', () => {
  const diffs = withDoctor(...quietDiffs());
  coverDeviations(doctorGate, doctorState(), diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['DEVIATION', 'DEVIATION', 'DEVIATION']);
  assert.deepEqual(diffs.slice(1).map((d) => d.deviation), ['DEV-21', 'DEV-21']);
  const plain = quietDiffs();
  coverDeviations(doctorGate, doctorState(), plain);
  assert.deepEqual(plain.map((d) => d.severity), ['FAIL', 'FAIL']);
});

test('a quiet-button font size of 16px stays a FAIL', () => {
  const diffs = withDoctor(...quietDiffs('16px'));
  coverDeviations(doctorGate, doctorState(), diffs);
  assert.deepEqual(diffs.map((d) => d.severity), ['DEVIATION', 'FAIL', 'DEVIATION']);
});

test('DEV-21 covers the pop-up body size without an excluded-size list, only with a doctor button', () => {
  const size = () => fail('element styles', ['div.pop-body[0] size: 978x674'], ['div.pop-body[0] size: 978x714']);
  const diffs = withDoctor(size());
  coverDeviations(doctorGate, doctorState(), diffs);
  assert.equal(diffs[1].severity, 'DEVIATION');
  assert.equal(diffs[1].deviation, 'DEV-21');
  const plain = [size()];
  coverDeviations(doctorGate, doctorState(), plain);
  assert.equal(plain[0].severity, 'FAIL');
});

test('DEV-21 covers nested scroll areas 0 to 1 and nothing else', () => {
  const scroll = (proto, built) => fail('nested scroll areas', proto, built);
  const diffs = withDoctor(scroll(0, 1));
  coverDeviations(doctorGate, doctorState(), diffs);
  assert.equal(diffs[1].severity, 'DEVIATION');
  assert.equal(diffs[1].deviation, 'DEV-21');
  for (const [proto, built] of [[1, 0], [0, 2]]) {
    const other = withDoctor(scroll(proto, built));
    coverDeviations(doctorGate, doctorState(), other);
    assert.equal(other[1].severity, 'FAIL', proto + '->' + built);
  }
  const plain = [scroll(0, 1)];
  coverDeviations(doctorGate, doctorState(), plain);
  assert.equal(plain[0].severity, 'FAIL');
});

// DEV-22 sizes: other-server overview, on a phone only.
const phoneSizes = () => [
  fail('element styles', ['div.hl-act[0] size: 311x44'], ['div.hl-act[0] size: 311x72']),
  fail('element styles', ['button.btn[0] size: 303x44'], ['button.btn[0] size: 311x44'])
];

test('the other-server overview sizes are covered at 390 and stay a FAIL at 1440', () => {
  const phone = phoneSizes();
  coverDeviations(doctorGate, { ...otherState(), viewport: '390' }, phone);
  assert.deepEqual(phone.map((d) => d.severity), ['DEVIATION', 'DEVIATION']);
  const wide = phoneSizes();
  coverDeviations(doctorGate, { ...otherState(), viewport: '1440' }, wide);
  assert.deepEqual(wide.map((d) => d.severity), ['FAIL', 'FAIL']);
});

test('a different button width on the other-server overview at 390 stays a FAIL', () => {
  const diffs = [fail('element styles', ['button.btn[0] size: 303x44'], ['button.btn[0] size: 400x44'])];
  coverDeviations(doctorGate, { ...otherState(), viewport: '390' }, diffs);
  assert.equal(diffs[0].severity, 'FAIL');
});

// DEV-23: the scrolled test result after Test only on the SQL saved-connection form (awaiting nachi).
test('DEV-23 covers the picture only after Test only on the saved-connection form, and is approved', () => {
  const sqlState = (last) => ({ ...doctorState(), screenId: 'sql-server-form-use-a-saved-connection-x', path: [{ name: 'Open status: web' }, { name: last }] });
  const covered = [fail('picture', null, null)];
  const used = coverDeviations(doctorGate, sqlState('Test only'), covered);
  assert.equal(covered[0].severity, 'DEVIATION');
  assert.deepEqual(used, ['DEV-23']);
  const back = [fail('picture', null, null)];
  coverDeviations(doctorGate, sqlState('Back'), back);
  assert.equal(back[0].severity, 'FAIL');
  assert.equal(blackboxDeviations.find((d) => d.id === 'DEV-23').approved, true);
});

// DEV-21 at 390 px: the Open status button is 148 px wide beside the doctor button.
test('DEV-21 covers the 148 px Open status button only with a doctor button, and not 149', () => {
  const state = { ...doctorState(), viewport: '390' };
  const diffs = [fail('controls in order', [], [button('Find out why')]), fail('element styles', ['button.btn[0] size: 303x44'], ['button.btn[0] size: 148x44'])];
  coverDeviations(doctorGate, state, diffs);
  assert.equal(diffs[1].deviation, 'DEV-21');
  const other = [fail('controls in order', [], [button('Find out why')]), fail('element styles', ['button.btn[0] size: 303x44'], ['button.btn[0] size: 149x44'])];
  coverDeviations(doctorGate, state, other);
  assert.equal(other[1].severity, 'FAIL');
});

// DEV-21b: the 52 px taller warning headline at 390 px beside the approved Coverage button.
test('DEV-21b covers only the pinned warning headline heights, at 390 px, on the overview, after DEV-20', () => {
  const state = (viewport = '390', screenId = 'overview') => ({ ...doctorState(), screenId, viewport });
  const diffs = (from = 219, to = 271, element = 'div.headline.warn') => [fail('controls in order', [], [button('Find out why')]), fail('element styles', [`${element}[0] size: 358x${from}`], [`${element}[0] size: 358x${to}`])];
  for (const [from, to] of [[219, 271], [238, 290]]) {
    const ok = diffs(from, to);
    coverDeviations(doctorGate, state(), ok);
    assert.equal(ok[1].deviation, 'DEV-21b');
  }
  for (const [at, list] of [[state('1440'), diffs()], [state('390', 'redis'), diffs()], [state(), diffs(219, 272)], [state(), diffs(219, 271, 'div.wrap')], [state(), diffs().slice(1)]]) {
    coverDeviations(doctorGate, at, list);
    assert.equal(list.at(-1).severity, 'FAIL');
  }
});

// DEV-24 and DEV-24b: "(example)" sample connection names on the SQL saved-connection form.
const exampleState = (screenId = 'sql-server-form-use-a-saved-connection-x', viewport = '1440', picked = 'Billing server (example) (password saved)') => ({ ...doctorState(), screenId, viewport, path: [{ name: 'Open status: web' }, { name: picked }] });
const exampleDiffs = () => [fail('visible text lines', ['Replaced what you typed with Billing server.'], ['Replaced what you typed with Billing server (example).']), fail('picture', null, null)];
test('DEV-24 covers the example label and picture on the saved-connection form only, and only that text', () => {
  const diffs = exampleDiffs();
  const used = coverDeviations(doctorGate, exampleState(), diffs);
  assert.deepEqual(diffs.map((d) => d.deviation), ['DEV-24', 'DEV-24']);
  assert.deepEqual(used, ['DEV-24']);
  const elsewhere = exampleDiffs();
  coverDeviations(doctorGate, exampleState('overview'), elsewhere);
  assert.equal(elsewhere[0].severity, 'FAIL');
  const different = [fail('visible text lines', ['Replaced what you typed with Billing server.'], ['Replaced what you typed with Other (example).'])];
  coverDeviations(doctorGate, exampleState(), different);
  assert.equal(different[0].severity, 'FAIL');
  // Without the label in the picked saved connection the picture stays a FAIL: DEV-24 never hides another picture difference on this screen.
  const unlabeled = exampleDiffs();
  coverDeviations(doctorGate, exampleState('sql-server-form-use-a-saved-connection-x', '1440', 'Orders reporting (password saved)'), unlabeled);
  assert.ok(unlabeled.every((d) => d.severity === 'FAIL'));
  assert.equal(blackboxDeviations.find((d) => d.id === 'DEV-24').approved, true);
});

test('DEV-24b covers the four sizes only at 390 px, after DEV-24, and no other element', () => {
  const sizes = () => ['div.detail-wrap', 'div.fields', 'div.fld', 'span.hint'].map((e) => fail('element styles', [`${e}[0] size: 1x1`], [`${e}[0] size: 1x2`]));
  const at390 = [...exampleDiffs(), ...sizes()];
  coverDeviations(doctorGate, exampleState('sql-server-form-use-a-saved-connection-x', '390'), at390);
  assert.deepEqual(at390.slice(2).map((d) => d.deviation), ['DEV-24b', 'DEV-24b', 'DEV-24b', 'DEV-24b']);
  const at1440 = [...exampleDiffs(), ...sizes()];
  coverDeviations(doctorGate, exampleState(), at1440);
  assert.ok(at1440.slice(2).every((d) => d.severity === 'FAIL'));
  const noBase = sizes();
  coverDeviations(doctorGate, exampleState('sql-server-form-use-a-saved-connection-x', '390'), noBase);
  assert.ok(noBase.every((d) => d.severity === 'FAIL'));
  const pop = [...exampleDiffs(), fail('element styles', ['div.pop-body[0] size: 1x1'], ['div.pop-body[0] size: 1x2'])];
  coverDeviations(doctorGate, exampleState('sql-server-form-use-a-saved-connection-x', '390'), pop);
  assert.equal(pop[2].severity, 'FAIL');
});

// retryMissing: independent of Playwright; uses only ./gate/retry.mjs
{
  const { retryMissing } = await import('./gate/retry.mjs');
  const job = (n) => ({ n });
  // script[callNumber][jobN] is the result for that job in that call; a batch maps each job to its scripted result.
  const stub = (script) => { const calls = []; const fn = async (batch) => { calls.push(batch); return batch.map((j) => script[calls.length - 1][j.n]); }; fn.calls = calls; return fn; };
  const missing = (id) => ({ id, status: 'MISSING' });

  test('retryMissing by default recaptures a MISSING state once and records retries 1, never twice', async () => {
    const results = [{ id: 'a', status: 'PASS' }, missing('b'), { id: 'c', status: 'FAIL' }];
    const jobs = [job(0), job(1), job(2)];
    const recapture = stub([{ 1: missing('b') }, { 1: { id: 'b', status: 'PASS' } }]);
    const out = await retryMissing({ jobs, results, recapture });
    assert.equal(recapture.calls.length, 1);
    assert.deepEqual(recapture.calls[0], [jobs[1]]);
    assert.equal(out[1].status, 'MISSING');
    assert.equal(out[1].retries, 1);
    assert.equal(out[0], results[0]);
    assert.equal(out[2], results[2]);
  });

  test('retryMissing with attempts: 2 gives retries 2 to a state that recovers on round 2', async () => {
    const jobs = [job(0)];
    const recapture = stub([{ 0: missing('b') }, { 0: { id: 'b', status: 'PASS' } }]);
    const out = await retryMissing({ jobs, results: [missing('b')], recapture, attempts: 2 });
    assert.equal(recapture.calls.length, 2);
    assert.equal(out[0].status, 'PASS');
    assert.equal(out[0].retries, 2);
  });

  test('retryMissing recaptures three MISSING states in ONE recapture call, in order', async () => {
    const jobs = [job(0), job(1), job(2)];
    const recapture = stub([{ 0: { id: 'x', status: 'PASS' }, 1: { id: 'y', status: 'PASS' }, 2: missing('z') }]);
    const out = await retryMissing({ jobs, results: [missing('x'), missing('y'), missing('z')], recapture });
    assert.equal(recapture.calls.length, 1);
    assert.deepEqual(recapture.calls[0], jobs);
    assert.deepEqual(out.map((r) => [r.status, r.retries]), [['PASS', 1], ['PASS', 1], ['MISSING', 1]]);
  });

  test('retryMissing never recaptures FAIL, PASS, UNREPRODUCIBLE or TOOLING-ERROR', async () => {
    const results = ['FAIL', 'PASS', 'UNREPRODUCIBLE', 'TOOLING-ERROR'].map((status, i) => ({ id: String(i), status }));
    let called = 0;
    const out = await retryMissing({ jobs: results.map(job), results, recapture: async () => { called++; return []; } });
    assert.equal(called, 0);
    results.forEach((result, i) => assert.equal(out[i], result));
  });

  test('retryMissing propagates a recapture error unchanged', async () => {
    const error = new Error('browser died');
    await assert.rejects(retryMissing({ jobs: [job(0)], results: [missing('b')], recapture: async () => { throw error; } }), (thrown) => thrown === error);
  });

  test('retryMissing with attempts: 0 changes nothing', async () => {
    const results = [missing('b')];
    let called = 0;
    const out = await retryMissing({ jobs: [job(0)], results, attempts: 0, recapture: async () => { called++; return []; } });
    assert.equal(called, 0);
    assert.equal(out[0], results[0]);
    assert.equal(out[0].retries, undefined);
  });

  test('retryMissing leaves the rest unchanged when recapture returns fewer results than jobs', async () => {
    const results = [missing('a'), missing('b')];
    const out = await retryMissing({ jobs: [job(0), job(1)], results, recapture: async () => [{ id: 'a', status: 'PASS' }] });
    assert.equal(out[0].status, 'PASS');
    assert.equal(out[0].retries, 1);
    assert.equal(out[1], results[1]);
  });
}

// A built-fixture SQL set-up is refused (409) only when the same denied login is tried again; it must never throw a ReferenceError.
test('built fixtures: sql/setup refuses only the same denied login again', async () => {
  const setup = async (fixture, body) => {
    const routes = [];
    const page = { route: async (matcher, handler) => { routes.push([matcher, handler]); }, locator: () => ({ count: async () => 0 }) };
    await configureBuilt(page, fixture, 'http://localhost:1/');
    const handler = routes.find(([matcher]) => matcher instanceof RegExp && matcher.test('/api/blackbox/this-pc/sql/setup'))[1];
    let fulfilled = null;
    let fell = false;
    await handler({ request: () => ({ method: () => 'POST', postDataJSON: () => body }), fulfill: async (value) => { fulfilled = value; }, fallback: async () => { fell = true; } });
    return { fulfilled, fell };
  };
  const body = { mode: 'login', server: 'sql01', username: 'blackbox_reader' };
  const same = await setup({ who: 'pc', data: 'sample', prob: 'sqlperm', outcome: 'same' }, body);
  assert.equal(same.fulfilled?.status, 409);
  assert.equal(same.fulfilled.json.reason, 'access');
  for (const fixture of [{ prob: 'sqlperm', outcome: 'pass' }, { prob: 'sqlperm', outcome: 'other' }, { prob: 'redis', outcome: 'same' }]) {
    const result = await setup({ who: 'pc', data: 'sample', ...fixture }, body);
    assert.equal(result.fulfilled, null, JSON.stringify(fixture));
    assert.equal(result.fell, true, JSON.stringify(fixture));
  }
});

// The denied "No access" card names the login the prototype names (sqlWho): the recorder's own Windows account on this PC for
// "SQL permission missing", the same Windows account for the "many problems" data; a login typed in this visit then replaces it.
test('built fixtures: denied SQL answers the login the prototype card names', async () => {
  // Playwright offers a request to the most recently registered matching route first, so the route that answers is the LAST regex
  // matching the URL (configureBuilt's own, registered after the shared stubWorld routes), not the first.
  const lastRoute = (routes, url) => routes.findLast(([m]) => m instanceof RegExp && m.test(url))[1];
  const answer = async (fixture, setupBody) => {
    const routes = [];
    const page = { route: async (matcher, handler) => { routes.push([matcher, handler]); }, locator: () => ({ count: async () => 0 }) };
    await configureBuilt(page, fixture, 'http://localhost:1/');
    if (setupBody) {
      const setup = lastRoute(routes, '/api/blackbox/this-pc/sql/setup');
      await setup({ request: () => ({ method: () => 'POST', postDataJSON: () => setupBody }), fulfill: async () => {}, fallback: async () => {} });
    }
    const status = lastRoute(routes, '/api/blackbox/this-pc');
    let json = null;
    const base = { thisPc: { name: 'web-a', settings: {} }, items: [] };
    await status({ request: () => ({ method: () => 'GET' }), fetch: async () => ({ ok: () => true, json: async () => base }), fulfill: async (v) => { json = v.json; }, fallback: async () => {} });
    return json.thisPc;
  };
  for (const outcome of ['pass', 'other', 'same']) {
    const pc = await answer({ who: 'pc', data: 'real', prob: 'sqlperm', outcome });
    assert.equal(pc.sqlSignIn, 'windows', outcome);
    assert.equal(pc.sqlSignInFrom, 'recorder', outcome);
    assert.equal(pc.sqlLogin, 'NT SERVICE\\UnravisBlackboxSql', outcome);
    assert.equal(pc.sqlState, 'needs-grant', outcome);
  }
  const many = await answer({ who: 'pc', data: 'many', prob: 'none', outcome: 'pass' });
  assert.deepEqual([many.sqlSignIn, many.sqlLogin, many.sqlServer], ['windows', 'NT SERVICE\\UnravisBlackboxSql', 'sql01']);
  const typed = await answer({ who: 'pc', data: 'real', prob: 'sqlperm', outcome: 'other' }, { mode: 'login', server: 'sql01', username: 'other_login' });
  assert.deepEqual([typed.sqlSignIn, typed.sqlLogin], ['sql', 'other_login']);
});

test('the built fixture answers sqlServer sql01 for every denied SQL card (prototype sqlOpen g ? sql01)', async () => {
  const fixture = await readFile(new URL('./gates/blackbox-status/built-fixtures.mjs', import.meta.url), 'utf8');
  assert.match(fixture, /sqlDenied \? \{ sqlServer: 'sql01' \}/);
});

test('a whole-area deviation that lists picture covers the picture of that area only', async () => {
  const { wholeAreaPictures } = await import('./gate/capture.mjs');
  const inside = (state) => state.path.some((step) => step.name === 'Window');
  const gate = { deviations: [{ id: 'A', kinds: ['picture'], everything: inside }, { id: 'B', kinds: ['element styles'], everything: inside }, { id: 'C', kinds: ['picture'], pattern: /x/ }] };
  assert.deepEqual(wholeAreaPictures(gate, { path: [{ name: 'Window' }] }), ['A']);
  assert.deepEqual(wholeAreaPictures(gate, { path: [{ name: 'Other' }] }), []);
});

test('a picture the busy browser refuses is taken again, and never skipped', async () => {
  const refused = () => new Error('page.screenshot: Protocol error (Page.captureScreenshot): Unable to capture screenshot');
  const page = (failures, error = refused) => ({ calls: 0, async screenshot(options) {
    this.calls += 1; this.options = options;
    if (this.calls <= failures) throw error();
    return 'picture';
  } });
  const waits = [];
  const wait = async (ms) => { waits.push(ms); };
  const busy = page(2);
  assert.equal(await takeScreenshot(busy, { animations: 'disabled' }, wait), 'picture');
  assert.deepEqual([busy.calls, busy.options, waits], [3, { animations: 'disabled' }, [2000, 4000]]);
  const stuck = page(Infinity);
  await assert.rejects(takeScreenshot(stuck, {}, wait), /Unable to capture screenshot/);
  assert.equal(stuck.calls, 5);
  const other = page(Infinity, () => new Error('Timeout 30000ms exceeded'));
  await assert.rejects(takeScreenshot(other, {}, wait), /Timeout/);
  assert.equal(other.calls, 1);
});

test('every picture the gate captures goes through the retry', async () => {
  const source = await readFile(new URL('./gate/capture.mjs', import.meta.url), 'utf8');
  assert.doesNotMatch(source, /\.screenshot\(/);
});

test('a state that cannot be captured becomes a blocking tooling error, and a broken PC still ends the run', async () => {
  const streak = { count: 0 };
  let resets = 0;
  const reset = async () => { resets += 1; };
  const state = { id: 's1', signature: { screenId: 'x', title: 'X' }, fixture: {}, path: [] };
  let calls = 0;
  const once = await captureIsolated(async () => { if (++calls === 1) throw new Error('page gone'); return { status: 'PASS' }; }, state, 'dark', 1440, { streak, reset });
  assert.deepEqual([once.status, calls, resets], ['PASS', 2, 1]);
  const bad = async () => { throw new Error('route.fetch: connect ENOBUFS'); };
  const result = await captureIsolated(bad, state, 'dark', 1440, { streak, reset });
  assert.equal(result.status, 'TOOLING-ERROR');
  assert.match(result.diffs[0].built, /ENOBUFS/);
  assert.equal(result.diffs[0].severity, 'FAIL');
  await assert.rejects(captureIsolated(bad, state, 'dark', 1440, { streak, reset, alive: () => false }), /ENOBUFS/);
  streak.count = brokenLimit - 1;
  await assert.rejects(captureIsolated(bad, state, 'dark', 1440, { streak, reset }), /ENOBUFS/);
});

test('the environment check stops on a full disk before any page is opened', async () => {
  const browser = { newContext: () => assert.fail('no page is opened') };
  await assert.rejects(checkEnvironment(browser, 'http://127.0.0.1:1/', '.', { freeSpace: async () => ({ bavail: 1, bsize: 4096 }) }), /GB free/);
});

test('a demo that stopped answering part way is named, and only a working case list is accepted', async () => {
  const demo = { base: 'http://127.0.0.1:1', token: 'T' };
  assert.equal(await demoStillAnswers(demo, async (url, { headers }) => ({ status: url.endsWith('/api/cases') && headers['X-Audit-Token'] === 'T' ? 200 : 500 })), '');
  assert.match(await demoStillAnswers(demo, async () => ({ status: 500 })), /stopped answering.*500/);
  assert.match(await demoStillAnswers(demo, async () => { throw new Error('connect refused'); }), /connect refused/);
});

test('the demo data folder stays young while the demo lives, so a temp cleaner leaves it alone', async () => {
  const { keepFresh } = await import('../e2e/support/launcher.ts');
  const dir = await mkdtemp(path.join(tmpdir(), 'fidelity-fresh-'));
  try {
    const old = new Date(Date.now() - 3 * 3600_000);
    await utimes(dir, old, old);
    const stop = keepFresh(dir, 10);
    await new Promise((done) => setTimeout(done, 100));
    stop();
    assert.ok(Date.now() - (await stat(dir)).mtimeMs < 60_000);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test('a killed run is continued from its journal, and anything changed or damaged is captured again', { skip: browserMissing }, async () => {
  const out = await mkdtemp(path.join(tmpdir(), 'fidelity-journal-'));
  try {
    const args = ['--gate', gate.slug, '--out', out, '--built', urlFor(protoPath)];
    const again = async () => { await run(options(args), gate); return readJson(path.join(out, 'report.json')); };
    const first = await again();
    assert.equal(stateSeal(first.states), first.stateSeal, 'a written report still matches its seal');
    const clean = first.states.filter((state) => state.status === 'PASS');
    assert.ok(clean.length >= 3);
    const journal = path.join(out, 'journal.jsonl');
    const lines = (await readFile(journal, 'utf8')).trim().split('\n');
    assert.equal(lines.length - 1, clean.length, 'only clean states are kept');
    // Killed half way through writing a line, and one kept picture damaged afterwards.
    await writeFile(journal, lines.slice(0, 3).join('\n') + '\n' + lines[3].slice(0, 40));
    const damaged = JSON.parse(lines[1]).state;
    await writeFile(path.join(out, damaged.shots.built), 'not a picture');
    const second = await again();
    assert.equal(second.summary.resumed, 1);
    assert.equal(second.states.length, first.states.length);
    const outcome = (report) => report.states.map((s) => [s.id, s.theme, s.viewport, s.status, s.pairHash]);
    assert.deepEqual(outcome(second), outcome(first));
    assert.equal(second.stateSeal, first.stateSeal);
    const third = await again();
    assert.equal(third.summary.resumed, clean.length);
    assert.equal(third.summary.recaptured, first.states.length - clean.length);
    // A different built app: nothing is taken over.
    await run(options(['--gate', gate.slug, '--out', out, '--built', urlFor('tools/prototypes/testdata/gate-missing-help.html')]), gate);
    assert.equal((await readJson(path.join(out, 'report.json'))).summary.resumed, 0);
  } finally {
    await rm(out, { recursive: true, force: true });
  }
});

test('comparing the shape of two states does not reorder their deviations, which would break the seal of a written report', () => {
  const state = { diffs: [{ kind: 'text', severity: 'WARN', deviations: ['b', 'a'] }] };
  const before = stateSeal([state]);
  assert.deepEqual(diffShape(state), ['text|WARN|a|b']);
  assert.equal(stateSeal([state]), before);
});

// A container that is one sentence has nothing classed inside it, so nothing of its look was read: a sentence 13 px high on one side and
// 14 px on the other passed (blackbox-investigate, "Not read" and "No events"). `own` reads the container's own look.
test('a one-element container is compared by its own look when it asks for it (own), not only by its text', { skip: browserMissing }, async () => {
  const { inspect } = await import('./gate/diff.mjs');
  const browser = await chromium();
  try {
    const side = async (style) => {
      const page = await browser.newPage();
      await page.setContent('<main><h4>Files</h4><p style="margin:7px 0;max-width:300px;' + style + '">Not read</p></main>');
      return { page, plain: await inspect(page, { key: 'line', selector: 'h4 + p' }), own: await inspect(page, { key: 'line', selector: 'h4 + p', own: true }) };
    };
    const proto = await side('font-size:14px'), small = await side('font-size:13px'), same = await side('font-size:14px;margin:0;max-width:none');
    // Without `own` the difference is not seen: this was the gap.
    assert.deepEqual(structuralDiff(proto.plain, small.plain).filter((diff) => diff.severity === 'FAIL'), []);
    const found = structuralDiff(proto.own, small.own).filter((diff) => diff.severity === 'FAIL');
    assert.equal(found.length, 1);
    assert.ok(found[0].proto.includes('container fontSize: 14px') && found[0].built.includes('container fontSize: 13px'), JSON.stringify(found[0]));
    // Where the sentence stands among its neighbours (margins, the column's width) is not its look.
    assert.deepEqual(structuralDiff(proto.own, same.own).filter((diff) => diff.severity === 'FAIL'), []);
    for (const { page } of [proto, small, same]) await page.close();
  } finally { await browser.close(); }
});

// The walk of a container reads classed elements only. A span without a class around the sentence could carry another look (colour,
// weight, size) while the container itself stayed as approved, and the one-line screen passed.
test('a one-element container that asks for its own look (own) is not hidden by a wrapping element without a class', { skip: browserMissing }, async () => {
  const { inspect } = await import('./gate/diff.mjs');
  const browser = await chromium();
  try {
    const side = async (inner) => {
      const page = await browser.newPage();
      await page.setContent('<main><h4>Files</h4><p style="font-size:14px;color:rgb(10,10,10)">' + inner + '</p></main>');
      return { page, own: await inspect(page, { key: 'line', selector: 'h4 + p', own: true }) };
    };
    const fails = (a, b) => structuralDiff(a.own, b.own).filter((diff) => diff.severity === 'FAIL');
    const proto = await side('Not read'), again = await side('Not read');
    const wrapped = await side('<span style="color:rgb(200,0,0);font-weight:700">Not read</span>');
    const plainWrap = await side('<span>Not read</span>');
    const part = await side('Not <span style="text-decoration:line-through">read</span>');
    assert.deepEqual(fails(proto, again), []);
    // The same words in another colour and weight, inside a span the walk does not read.
    const found = fails(proto, wrapped);
    assert.equal(found.length, 1, JSON.stringify(found));
    assert.ok(found[0].proto.some((line) => line.startsWith('container text: ')) && found[0].proto.some((line) => line === 'container inside: '), JSON.stringify(found[0]));
    assert.ok(found[0].built.includes('container inside: span'), JSON.stringify(found[0]));
    // A wrapper with the same look is still an element one side has and the other has not; a part of the sentence drawn another way too.
    assert.equal(fails(proto, plainWrap).length, 1);
    assert.equal(fails(proto, part).length, 1);
    // The same wrapper on both sides, drawn the same, is the same screen; drawn differently it is not.
    assert.deepEqual(fails(wrapped, await side('<span style="color:rgb(200,0,0);font-weight:700">Not read</span>')), []);
    assert.equal(fails(wrapped, plainWrap).length, 1);
  } finally { await browser.close(); }
});

// "Find the cause": a staged "Reading" or "Read failed" must not hide a time the prototype has no answer for.
test('blackbox-investigate fixtures: a time the prototype has no answer for is refused with 422 in every state, also a staged one', async () => {
  const ask = async (sit, start, end, raw) => {
    const routes = [];
    const page = { route: async (matcher, handler) => { routes.push([matcher, handler]); } };
    await configureCauseBuilt(page, { screen: 'charts', sit });
    const handler = routes.find(([matcher]) => typeof matcher === 'string' && matcher.endsWith('/suspects'))[1];
    const sent = [];
    const route = { request: () => ({ postData: () => raw ?? JSON.stringify({ start, end }) }), fulfill: async (value) => { sent.push(value); } };
    await handler(route);
    return { page, sent };
  };
  const known = ['2026-12-25T14:05:00.000Z', '2026-12-25T14:30:00.000Z'];
  // A time outside the prototype's recording (it starts on 24 Dec 03:00): no state has an answer for it.
  const unknown = ['2026-11-01T14:05:00.000Z', '2026-11-01T14:30:00.000Z'];
  for (const sit of ['found', 'quiet', 'sqloff', 'locked', 'partial', 'stale', 'loading', 'failed']) {
    const { page, sent } = await ask(sit, ...unknown);
    assert.deepEqual([sit, sent.length, sent[0]?.status, page.__pending], [sit, 1, 422, null]);
    assert.equal(sent[0].headers?.['x-fidelity-expected'], undefined, sit);
    assert.match(JSON.parse(sent[0].body).error, /the prototype has no answer for 2026-11-01T14:05:00\.000Z to 2026-11-01T14:30:00\.000Z\./);
  }
  for (const sit of ['loading', 'failed']) assert.equal((await ask(sit, null, null, 'not json')).sent[0].status, 422);
  // A time the prototype knows is staged as before: "Reading" hangs until the range changes, "Read failed" answers 500 as expected.
  const reading = await ask('loading', ...known);
  assert.deepEqual([reading.sent.length, reading.page.__pending?.asked], [0, { start: known[0], end: known[1] }]);
  const pending = reading.page.__pending;
  await finishCauseReading(reading.page);
  assert.equal(reading.sent.length, 1);
  assert.ok(Array.isArray(reading.sent[0].json.suspects) && pending.asked.start === reading.sent[0].json.start);
  const failed = await ask('failed', ...known);
  assert.deepEqual([failed.sent[0].status, failed.sent[0].headers['x-fidelity-expected']], [500, '1']);
  assert.ok(Array.isArray((await ask('found', ...known)).sent[0].json.suspects));
});

// Third review of 27 Dec 2026 (P1). The own look listed the elements inside a container and read the look of its text only through
// `visible`, which a display:contents element never passes (it has no box): a part of the sentence inside such a span was read as the
// container's own text, whatever the span did to it, and the span was not listed.
test('a one-element container (own): a display:contents element inside it is listed, and the text in it is read with its own look', { skip: browserMissing }, async () => {
  const { inspect } = await import('./gate/diff.mjs');
  const browser = await chromium();
  try {
    const side = async (inner) => {
      const page = await browser.newPage();
      await page.setContent('<main><h4>Files</h4><p style="font-size:14px;color:rgb(10,10,10)">' + inner + '</p></main>');
      const own = await inspect(page, { key: 'line', selector: 'h4 + p', own: true });
      await page.close();
      return own;
    };
    const fails = (a, b) => structuralDiff(a, b).filter((diff) => diff.severity === 'FAIL');
    const proto = await side('Not read');
    assert.deepEqual(fails(proto, await side('Not read')), []);
    // A part of the sentence drawn another way, or not drawn at all, inside a span without a box. The text lines are the same.
    for (const style of ['color:rgb(200,0,0);font-weight:700', 'font-size:0', 'font-size:0.5px', 'color:transparent', '']) {
      const built = await side('Not <span style="display:contents;' + style + '">read</span>');
      assert.deepEqual(built.lines, proto.lines, style);
      const found = fails(proto, built);
      assert.equal(found.length, 1, style + ' ' + JSON.stringify(found));
      assert.ok(found[0].built.includes('container inside: span'), style + ' ' + JSON.stringify(found[0]));
    }
    // The whole sentence in such a span, also one inside another.
    assert.equal(fails(proto, await side('<span style="display:contents">Not read</span>')).length, 1);
    assert.equal(fails(proto, await side('<span style="display:contents"><span style="display:contents;color:rgb(200,0,0)">Not read</span></span>')).length, 1);
    const hidden = await side('Not <span style="display:contents;font-size:0">read</span>');
    assert.match(hidden.styles[0].text, /not drawn/);
    // The same span on both sides, drawn the same, is the same screen; drawn differently it is not.
    const red = 'Not <span style="display:contents;color:rgb(200,0,0)">read</span>';
    assert.deepEqual(fails(await side(red), await side(red)), []);
    assert.equal(fails(await side(red), await side('Not <span style="display:contents;color:rgb(0,0,200)">read</span>')).length, 1);
    // An element that is not on the page at all (display:none) is still no part of the look, with or without a box of its own.
    assert.deepEqual(fails(proto, await side('Not read<span style="display:none">, never</span>')), []);
    assert.deepEqual(fails(proto, await side('Not read<span hidden><span style="display:contents">, never</span></span>')), []);
  } finally { await browser.close(); }
});

// `visible` asks the browser whether an element is there (not display:none, not visibility:hidden, opacity not 0) and has a size. A
// sentence at opacity .01, cut away by an element around it, or moved off the page passed: nobody can read it. The own look now
// judges whether the text is really drawn: opacity (its own and of everything around it), visibility, display, size and clipping.
test('a one-element container (own): a sentence nobody can see (nearly transparent, hidden, no size, clipped, off the page) is a difference', { skip: browserMissing }, async () => {
  const { inspect } = await import('./gate/diff.mjs');
  const browser = await chromium();
  try {
    const side = async (style, { inner = 'Not read', around = '', selector = 'h4 + p' } = {}) => {
      const page = await browser.newPage();
      await page.setContent('<main style="' + around + '"><h4>Files</h4><p style="font-size:14px;color:rgb(10,10,10);' + style + '">' + inner + '</p></main>');
      const own = await inspect(page, { key: 'line', selector, own: true });
      await page.close();
      return own;
    };
    const fails = (a, b) => structuralDiff(a, b).filter((diff) => diff.severity === 'FAIL');
    const proto = await side('');
    assert.deepEqual(fails(proto, await side('')), []);
    const differs = async (name, built) => assert.ok(fails(proto, await built).length >= 1, name);
    // Opacity: the sentence's own, an element's around it, and a part of the sentence. Not only 0.
    await differs('opacity .01', side('opacity:.01'));
    await differs('opacity .5', side('opacity:.5'));
    await differs('opacity 0', side('opacity:0'));
    await differs('opacity around', side('', { around: 'opacity:.01' }));
    await differs('opacity of a part', side('', { inner: 'Not <span style="opacity:.01">read</span>' }));
    const faint = await side('opacity:.01');
    assert.deepEqual(faint.lines, proto.lines);
    assert.match(faint.styles[0].text, /opacity 0\.01/);
    // Visibility and display.
    await differs('visibility', side('visibility:hidden'));
    await differs('visibility around', side('', { around: 'visibility:hidden' }));
    await differs('visibility of a part', side('', { inner: 'Not <span style="visibility:hidden">read</span>' }));
    await differs('display of a part', side('', { inner: 'Not <span style="display:none">read</span>' }));
    // No size.
    await differs('no height', side('height:0;overflow:hidden'));
    await differs('no font size', side('font-size:0'));
    await differs('no size of a part', side('', { inner: 'Not <span style="display:inline-block;width:0;overflow:hidden">read</span>' }));
    // Clipped: by the sentence itself, by an element around it, by a clip path, or moved off the page.
    await differs('clip path', side('clip-path:inset(0 0 100% 0)'));
    await differs('clip path of a part', side('', { inner: 'Not <span style="display:inline-block;clip-path:circle(0)">read</span>' }));
    await differs('cut by the element around it', side('', { around: 'height:0;overflow:hidden' }));
    await differs('cut narrow by the element around it', side('white-space:nowrap', { around: 'width:3px;overflow:hidden' }));
    await differs('pushed out of its own box', side('text-indent:-999px;overflow:hidden'));
    await differs('off the page', side('position:absolute;left:-9999px'));
    const cut = await side('', { around: 'height:0;overflow:hidden' });
    assert.deepEqual(cut.lines, proto.lines);
    assert.match(cut.styles[0].text, /not drawn/);
    // What is the same on both sides is the same screen: a faded sentence, and a sentence in a box that scrolls or that cuts nothing.
    assert.deepEqual(fails(await side('opacity:.5'), await side('opacity:.5')), []);
    assert.deepEqual(fails(proto, await side('', { around: 'height:400px;overflow:auto' })), []);
    assert.deepEqual(fails(proto, await side('', { around: 'overflow:hidden' })), []);
    // A window in the top layer (a modal dialog) is not cut or faded by what is around it in the document; a fixed box is not cut by it.
    const page = await browser.newPage();
    await page.setContent('<div style="height:0;overflow:hidden;opacity:.01"><dialog style="margin:0;border:0;padding:0"><h4>Files</h4><p style="font-size:14px;color:rgb(10,10,10)">Not read</p></dialog></div>' +
      '<div style="height:0;overflow:hidden"><section style="position:fixed;top:200px;left:10px"><h5>Files</h5><p style="font-size:14px;color:rgb(10,10,10)">Not read</p></section></div>');
    await page.evaluate(() => document.querySelector('dialog').showModal());
    for (const selector of ['dialog h4 + p', 'section h5 + p']) {
      const own = await inspect(page, { key: 'line', selector, own: true });
      assert.equal(own.styles[0].text, proto.styles[0].text, selector);
    }
    await page.close();
  } finally { await browser.close(); }
});

// The fixture gave the answer of the nearest 5 minute time for any time that was sent, so an app that sent 14:07 for a typed 14:05
// got an answer and passed.
test('blackbox-investigate fixtures: a time that is not exactly a time the prototype answers is refused, however near it is', async () => {
  const { answerOf, T0 } = await import('./gates/blackbox-investigate/built-fixtures.mjs');
  const ask = async (sit, start, end) => {
    const routes = [];
    const page = { route: async (matcher, handler) => { routes.push([matcher, handler]); } };
    await configureCauseBuilt(page, { screen: 'charts', sit });
    const handler = routes.find(([matcher]) => typeof matcher === 'string' && matcher.endsWith('/suspects'))[1];
    const sent = [];
    await handler({ request: () => ({ postData: () => JSON.stringify({ start, end }) }), fulfill: async (value) => { sent.push(value); } });
    return { page, sent };
  };
  const day = (hm) => '2026-12-25T' + hm + 'Z';
  const exact = [day('14:05:00.000'), day('14:30:00.000')];
  const wrong = [
    [day('14:07:00.000'), exact[1]], [day('14:04:00.000'), exact[1]], [day('14:06:00.000'), exact[1]], [exact[0], day('14:28:00.000')], [exact[0], day('14:31:00.000')],
    [exact[0], day('14:32:00.000')], [day('14:03:00.000'), day('14:28:00.000')],
    // Seconds and milliseconds off: the boxes hold whole minutes, so the app sends whole minutes.
    [day('14:05:20.000'), exact[1]], [exact[0], day('14:29:45.000')], [day('14:05:00.001'), exact[1]], [exact[0], day('14:30:00.001')], [day('14:04:59.999'), exact[1]]
  ];
  for (const sit of ['found', 'quiet', 'sqloff', 'locked', 'partial', 'stale', 'loading', 'failed']) {
    const right = await ask(sit, ...exact);
    if (sit === 'loading') assert.deepEqual(right.page.__pending?.asked, { start: exact[0], end: exact[1] });
    else if (sit === 'failed') assert.equal(right.sent[0].status, 500);
    else assert.deepEqual([right.sent[0].json.start, right.sent[0].json.end, Array.isArray(right.sent[0].json.suspects)], [...exact, true], sit);
    for (const [start, end] of wrong) {
      const { page, sent } = await ask(sit, start, end);
      assert.deepEqual([sit, start, end, sent.length, sent[0]?.status, page.__pending], [sit, start, end, 1, 422, null]);
      assert.equal(sent[0].headers?.['x-fidelity-expected'], undefined);
      assert.ok(JSON.parse(sent[0].body).error.includes('the prototype has no answer for ' + start + ' to ' + end + '.'));
    }
  }
  for (const [start, end] of wrong) assert.equal(answerOf('found', Date.parse(start), Date.parse(end)), null, start + ' ' + end);
  assert.ok(answerOf('found', T0 + 2105 * 60_000, T0 + 2130 * 60_000));
});
