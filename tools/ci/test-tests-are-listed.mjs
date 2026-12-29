// Every tool test must be started by something. On 24 December 2026 25 of the test files under tools/ were on no list, and one of them had
// been failing unseen since the promote step changed (BL-1315). A new test file goes into tools/ci/tool-tests.txt, or below with the reason.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');

/** Tests that the tool-test run cannot start, with the reason. Run them by hand when you change what they test. */
const BY_HAND = {
  'tools/decisions/test-decisions-e2e.mjs': 'opens a browser',
  'tools/decide/test/test-decide-browser.mjs': 'opens a browser',
  'tools/factory/board/ui/test-browser.mjs': 'opens a browser',
  'tools/factory/watchdog/test-watchdog-real.mjs': 'starts the real watchdog on a Windows PC',
  'tools/prototypes/test-fidelity-gate.mjs': 'needs the Playwright packages of tools/e2e',
  'tools/prototypes/test-fidelity.mjs': 'opens a browser',
  'tools/prototypes/test-picture-baselines.mjs': 'needs the Playwright packages of tools/e2e',
  'tools/prototypes/test-precheck.mjs': 'opens a browser',
  'tools/prototypes/test-region.mjs': 'needs the Playwright packages of tools/e2e',
};

/** Files whose name no starter mentions. Pure. */
export const unlisted = (files, starters, byHand) => files.filter((f) => !byHand[f] && !starters.includes(f));

test('a test file that nothing starts is found, a listed or excused one is not', () => {
  assert.deepEqual(unlisted(['tools/a/test-x.mjs', 'tools/b/test-y.mjs', 'tools/c/test-z.mjs'], '@3 node --test tools/a/test-x.mjs\n', { 'tools/b/test-y.mjs': 'r' }), ['tools/c/test-z.mjs']);
});

test('every tools/**/test-*.mjs is started by the tool-test list, a workflow or the pre-push check, or is excused by name', () => {
  const git = (...a) => execFileSync('git', a, { cwd: ROOT, encoding: 'utf8', windowsHide: true, maxBuffer: 16 << 20 }).split('\n').filter(Boolean);
  const files = git('ls-files', 'tools').filter((f) => /\/test-[^/]+\.mjs$/u.test(f));
  assert.ok(files.length > 100, 'the test files were found');
  const uncommented = (text) => text.split('\n').filter((l) => !/^\s*#/u.test(l)).join('\n');
  const read = (f) => uncommented(fs.readFileSync(path.join(ROOT, f), 'utf8'));
  const listed = ['tools/ci/tool-tests.txt', 'tools/ci/prepush.sh'];
  // Home Stretch reads tools/ci from the base of a pull request: a line the pull request adds is only in HEAD.
  const committed = (f) => { try { return uncommented(execFileSync('git', ['show', `HEAD:${f}`], { cwd: ROOT, encoding: 'utf8', windowsHide: true, maxBuffer: 16 << 20 })); } catch { return ''; } };
  const starters = [...[...listed, ...git('ls-files', '.github/workflows')].map(read), ...listed.map(committed)].join('\n');
  assert.deepEqual(unlisted(files, starters, BY_HAND), [], 'add these to tools/ci/tool-tests.txt, or to BY_HAND here with the reason');
  assert.deepEqual(Object.keys(BY_HAND).filter((f) => !files.includes(f)), [], 'BY_HAND names a file that is gone');
});
