// The GitHub Actions freeze (docs/ci/ACTIONS-EXIT.md): the last test is the check itself on this repository.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { BASELINE, problems, read, scan } from './check-actions-frozen.mjs';

const WF = `name: x
on:
  push:
    branches: [develop]
  schedule:
    - cron: '1 * * * *'
jobs:
  a:
    runs-on: \${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-24.04, windows-2022]
`;

test('triggers and runner labels are read, block and inline forms', () => {
  assert.deepEqual(read(WF), { triggers: ['push', 'schedule'], runners: ['ubuntu-24.04', 'windows-2022'] });
  assert.deepEqual(read('on: [push, pull_request]\njobs:\n  a:\n    runs-on:\n      - self-hosted\n      - linux\n'), { triggers: ['pull_request', 'push'], runners: ['linux', 'self-hosted'] });
});

test('a new workflow, a new trigger, a paid or unknown runner and a reusable workflow are refused', () => {
  const base = { 'a.yml': ['push', 'schedule'] };
  const ok = read(WF);
  assert.deepEqual(problems({ 'a.yml': ok }, base), []);
  assert.match(problems({ 'a.yml': ok, 'b.yml': ok }, base)[0], /b\.yml: a new GitHub Actions workflow/u);
  assert.match(problems({ 'a.yml': { ...ok, triggers: [...ok.triggers, 'pull_request'] } }, base)[0], /new trigger "pull_request"/u);
  for (const runs of ['ubuntu-latest-8-cores', 'macos-14', '${{ vars.RUNNER }}']) {
    assert.equal(problems({ 'a.yml': read(WF.replace('ubuntu-24.04,', `'${runs}',`)) }, base).length, 1, runs);
  }
  assert.match(problems({ 'a.yml': read(`${WF}  b:\n    uses: o/r/.github/workflows/w.yml@main\n`) }, base)[0], /reusable:o\/r/u);
});

test('the list only shrinks: a removed workflow or trigger must leave it', () => {
  assert.equal(problems({}, { 'a.yml': ['push'] }).length, 1);
  assert.equal(problems({ 'a.yml': { triggers: [], runners: [] } }, { 'a.yml': ['push'] }).length, 1);
});

test('this repository adds nothing to GitHub Actions', () => {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
  assert.deepEqual(problems(scan(root), JSON.parse(fs.readFileSync(BASELINE, 'utf8'))), []);
});
