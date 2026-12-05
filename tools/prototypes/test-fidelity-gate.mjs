// No npm invocation needed: node --test tools/prototypes/test-fidelity-gate.mjs
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { options, run } from './fidelity-gate.mjs';
import { structuralDiff } from './gate/diff.mjs';
import { readJson, root, urlFor, writeJson } from './gate/runtime.mjs';
import { mergeVerdicts, readiness, verdictKey } from './gate/verdicts.mjs';

const protoPath = 'tools/prototypes/testdata/gate-dialog.html';
const gate = {
  slug: 'test', protoPath, fixtures: () => ['dark', 'light'].map((theme) => ({ theme })),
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
  id: 'dialog-1', theme: 'dark', viewport: '390', builtHash: 'built-one', pairHash: 'pair-one', status: 'PASS', diffs: []
};
const key = verdictKey(reviewedState);
const matches = { verdict: 'matches', note: 'Reviewed', builtHash: 'built-one', pairHash: 'pair-one' };
const passReport = {
  gate: 'test', mode: 'compare', expectedCaptures: 1, summary: { states: 1, fail: 0, missing: 0, unreproducible: 0, notExercised: [] },
  states: [reviewedState], uncoveredControls: [], capsHit: []
};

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
  assert.deepEqual(readiness(passReport, { [key]: matches }, gate), []);
  for (const verdict of ['differs: label', ' matches', 'matches ', '']) {
    assert.ok(readiness(passReport, { [key]: { ...matches, verdict } }, gate).length);
  }
  assert.ok(readiness(passReport, { [key]: { ...matches, pairHash: 'stale' } }, gate).length);
  for (const flag of [{ incomplete: true }, { uncoveredControls: [{}] }, { capsHit: [{}] }, { expectedCaptures: 2 }]) {
    assert.ok(readiness({ ...passReport, ...flag }, { [key]: matches }, gate).length);
  }
  const unexplained = { ...passReport, summary: { ...passReport.summary, notExercised: [{ name: 'Skip', reason: '' }] } };
  assert.ok(readiness(unexplained, { [key]: matches }, gate).length);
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
    const verdictFile = path.join(good, 'verdicts.json');
    const verdicts = await readJson(verdictFile);
    for (const entry of Object.values(verdicts)) entry.verdict = 'matches';
    await writeJson(verdictFile, verdicts);
    assert.equal(await run(options([...full, '--check-verdicts']), gate), 0);
  } finally {
    await rm(out, { recursive: true, force: true });
  }
});
