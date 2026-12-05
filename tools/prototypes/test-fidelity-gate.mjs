// No npm invocation needed: node --test tools/prototypes/test-fidelity-gate.mjs
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { options, run } from './fidelity-gate.mjs';
import { planCaptures, validCoverage } from './gate/coverage.mjs';
import { signature, structuralDiff } from './gate/diff.mjs';
import { withPageRetry } from './gate/driver.mjs';
import { crawlKey } from './gate/enumerate.mjs';
import { readJson, root, urlFor, writeJson } from './gate/runtime.mjs';
import { mergeVerdicts, readiness, sheetCandidates, verdictKey } from './gate/verdicts.mjs';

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

test('end to end: folds and help are replayed, missing controls block, and approvals can pass', async () => {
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
