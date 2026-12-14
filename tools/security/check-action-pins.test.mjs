import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { checkText } from './check-action-pins.mjs';

const sha = 'a'.repeat(40);
test('tag-pinned action fails', () => assert.equal(checkText('    - uses: actions/checkout@v4\n').length, 1));
test('branch-pinned action fails', () => assert.equal(checkText('      uses: foo/bar@main\n').length, 1));
test('sha-pinned action passes', () => assert.equal(checkText(`      - uses: actions/checkout@${sha} # v4\n`).length, 0));
test('local action passes', () => assert.equal(checkText('      uses: ./.github/actions/x\n').length, 0));
test('aquasecurity is banned even when pinned', () => assert.equal(checkText(`      uses: aquasecurity/trivy-action@${sha}\n`).length, 1));
test('bad-workflow fixture fails', () => assert.ok(checkText(readFileSync(new URL('../../testdata/bad-workflow.yml', import.meta.url), 'utf8')).length >= 1));
test('a quoted uses key is read too', () => {
  assert.equal(checkText('      - "uses": actions/checkout@v4\n').length, 1);
  assert.equal(checkText(`      - 'uses': actions/checkout@${sha}\n`).length, 0);
});
test('a one-line flow mapping is read too', () => {
  assert.equal(checkText('      - { name: co, uses: actions/checkout@v4 }\n').length, 1);
  assert.equal(checkText(`      - { name: co, uses: actions/checkout@${sha} }\n`).length, 0);
});
test('a comment or a run line that mentions uses is not a step', () => {
  assert.equal(checkText('      # uses: actions/checkout@v4\n').length, 0);
  assert.equal(checkText('        run: echo uses: actions/checkout@v4\n').length, 0);
});
test('a one-line flow sequence is read too', () => {
  assert.equal(checkText('    steps: [{ uses: actions/checkout@v4 }]\n').length, 1);
  assert.equal(checkText('    steps: [{ uses: actions/checkout@v4 }, { uses: foo/bar@main }]\n').length, 2);
  assert.equal(checkText(`    steps: [{ uses: actions/checkout@${sha} }]\n`).length, 0);
});
