// MANUAL browser test, not for CI. Needs Playwright: set PLAYWRIGHT_DIR to a folder that contains node_modules/playwright
// (or to the node_modules folder itself). Skips with a message when it cannot be loaded.
//   PLAYWRIGHT_DIR=/path/to/e2e node tools/decisions/test-decisions-e2e.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
import { spawn } from 'node:child_process';
import { init } from '../factory/lib/state.mjs';
import * as store from './lib/store.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));

function loadPlaywright() {
  const dir = process.env.PLAYWRIGHT_DIR;
  if (!dir) return null;
  for (const base of [dir, path.join(dir, 'node_modules')]) {
    try {
      return createRequire(path.join(base, 'x.js'))('playwright');
    } catch { /* try the next location */ }
  }
  return null;
}

const playwright = loadPlaywright();
if (!playwright) {
  console.log('test-decisions-e2e skipped: set PLAYWRIGHT_DIR to a folder with playwright installed');
  process.exit(0);
}

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'decisions-e2e-'));
const shots = path.join(tmp, 'screenshots');
fs.mkdirSync(shots);
init(tmp, 'demo-item', 'Demo item');
store.publish(tmp, 'demo-item', JSON.parse(fs.readFileSync(path.join(here, 'fixtures/round-basic.json'), 'utf8')));

const server = spawn(process.execPath, [path.join(here, 'decisions.mjs'), '--root', tmp, 'serve', 'demo-item', 'R1'], { stdio: ['ignore', 'pipe', 'inherit'] });
const url = await new Promise((resolve, reject) => {
  server.stdout.once('data', (chunk) => resolve(String(chunk).trim()));
  server.once('exit', () => reject(new Error('server exited before printing a URL')));
});

const browser = await playwright.chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1100, height: 900 } });
  const id = (testid) => page.getByTestId(testid);
  const shot = async (name) => { await page.waitForTimeout(400); await page.screenshot({ path: path.join(shots, `${name}.png`), fullPage: false }); };
  await page.goto(url);
  await shot('welcome');
  await id('start').click();

  await id('choice-green').click();                       // q-color
  assert.equal(await page.locator('.chip.mock').first().textContent(), 'Mockup (not built)');
  await shot('question');
  await id('next').click();
  await id('choice-tip').click();                         // q-extras
  await id('choice-anim').click();
  await id('back').click();
  assert.equal(await id('choice-green').getAttribute('aria-checked'), 'true', 'Back keeps the answer');
  await id('next').click();
  assert.equal(await id('choice-anim').getAttribute('aria-checked'), 'true');
  await id('next').click();
  await id('choice-OUT-SIZE-A-m').click();               // q-sizes: B stays unanswered on purpose
  await id('next').click();                               // -> review
  await shot('review');
  assert.match(await id('problems').textContent(), /1 not answered/u);
  await id('to-final').click();
  await shot('final');
  assert.match(await id('block').textContent(), /OUT-SIZE-B: NOT ANSWERED \(not approved\)/u);
  const fromPage = await page.evaluate(() => window.__DECISIONS__.getAnswers());
  await id('save').click();
  await page.getByText(/^Saved to /u).waitFor();

  const file = path.join(tmp, '.forge', 'demo-item', 'decisions', 'R1.answers.json');
  const onDisk = JSON.parse(fs.readFileSync(file, 'utf8'));
  const byId = Object.fromEntries(onDisk.answers.map((a) => [a.questionId, a]));
  assert.deepEqual(byId['q-color'].selected, ['green']);
  assert.deepEqual(byId['q-extras'].selected, ['tip', 'anim']);
  assert.equal(byId['q-sizes'].status, 'unanswered');
  assert.deepEqual(byId['q-sizes'].perItem, { 'OUT-SIZE-A': 'm' });
  assert.equal(onDisk.block, fromPage.block);
  console.log('answers file:', file);
} finally {
  await browser.close();
  server.kill();
}
console.log('screenshots:', shots);
console.log('test-decisions-e2e ok');
