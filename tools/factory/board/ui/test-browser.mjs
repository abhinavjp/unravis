import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
import { pathToFileURL } from 'node:url';
import { createBoardServer } from '../server.mjs';
import { fixtureSnapshot, partialFixtureSnapshot } from '../../../prototypes/gates/factory-board/built-fixtures.mjs';
import { previews, routes } from '../../../prototypes/gates/factory-board/index.mjs';

const require = createRequire(import.meta.url);
async function browserEngine() {
  const bases = [require];
  if (process.env.PRECHECK_NODE_MODULES) {
    const dir = path.resolve(process.env.PRECHECK_NODE_MODULES);
    bases.push(createRequire(path.join(path.basename(dir) === 'node_modules' ? path.dirname(dir) : dir, 'noop.js')));
  }
  for (const name of [process.env.PRECHECK_PLAYWRIGHT, 'playwright', 'playwright-core'].filter(Boolean)) {
    for (const resolver of bases) {
      try {
        const module = await import(pathToFileURL(resolver.resolve(name)).href);
        const engine = module.chromium ?? module.default?.chromium;
        if (engine) return engine;
      } catch { /* Try the next installed dependency. */ }
    }
  }
  return null;
}
const engine = await browserEngine();
const browserAvailable = engine && await engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined })
  .then(async (browser) => { await browser.close(); return true; }, () => false);

test('complete raw capture keeps prototype navigation and remains read-only', { skip: !browserAvailable && 'Playwright or Chromium is unavailable' }, async () => {
  const server = createBoardServer({ getSnapshot: fixtureSnapshot });
  const address = await server.listen();
  const browser = await engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined });
  const page = await browser.newPage();
  const url = `http://127.0.0.1:${address.port}/`;
  try {
    await page.goto(url + '#/overview');
    await page.locator('#proto-cur').waitFor();
    assert.equal(await page.locator('[data-testid=state-line] .sw').innerText(), 'Needs you');
    assert.equal(await page.locator('#ask').isDisabled(), false);
    await page.locator('#ask').click();
    assert.match(await page.locator('#dlg').innerText(), /Read-only board: this draft cannot be saved or sent/);
    assert.equal(await page.locator('#composer button[type=submit]').isDisabled(), true);
    await page.goto(url + '#/decisions?pv=needs');
    await page.locator('#proto-cur').waitFor();
    const form = page.locator('#answer-form');
    assert.equal(await form.locator('button[type=submit]').isDisabled(), true);
    const before = await page.locator('#main').innerText();
    for (let i = 0; i < 2; i++) await form.evaluate((node) => node.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })));
    assert.equal(await page.locator('#main').innerText(), before);
    assert.equal(await page.evaluate(() => localStorage.length), 0);
    await page.goto(url + '#/approve/factory-complete');
    await page.locator('#proto-cur').waitFor();
    assert.equal(await page.locator('[data-approve-open]').isDisabled(), true);
    assert.equal(await page.locator('[data-changes-open]').isDisabled(), true);
  } finally {
    await browser.close();
    await server.close();
  }
});

test('served board preserves navigation and blocks writes', { skip: !browserAvailable && 'Playwright or Chromium is unavailable' }, async () => {
  const server = createBoardServer({ getSnapshot: partialFixtureSnapshot });
  const address = await server.listen();
  const browser = await engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined });
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  const url = `http://127.0.0.1:${address.port}/`;
  try {
    await page.goto(url + '#/overview?pv=needs');
    await page.locator('#proto-cur').waitFor();
    const sampleApproval = page.locator('.cols4 a.ci[data-item="import-popup"]');
    assert.match(await sampleApproval.innerText(), /Waits for your approval/);
    assert.match(await sampleApproval.innerText(), /sample/);
    await page.locator('.cols4 a.ci').first().click();
    const panel = page.locator('#panel:not([hidden])');
    await panel.locator('[data-testid=pane]').waitFor();
    assert.match(await panel.innerText(), /checks/i);
    await panel.locator('.ptop [data-panel-close]').click();
    assert.equal(await page.locator('#panel').isHidden(), true);

    await page.goto(url + '#/work/blackbox-wizard-popup');
    await page.locator('#proto-cur').waitFor();
    await page.locator('[data-filter=blocked]').click();
    assert.equal(await page.locator('[data-filter=blocked]').getAttribute('aria-pressed'), 'true');

    await page.goto(url + '#/decisions?pv=needs');
    await page.locator('#proto-cur').waitFor();
    const form = page.locator('#answer-form');
    assert.equal(await form.count(), 1);
    assert.equal(await form.locator('button[type=submit]').isDisabled(), true);
    const before = await page.locator('#main').innerText();
    for (let i = 0; i < 2; i++) await form.evaluate((node) => node.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })));
    assert.equal(await page.locator('#main').innerText(), before);
    assert.equal(await page.evaluate(() => localStorage.length), 0);
    await page.reload();
    await page.locator('#proto-cur').waitFor();
    assert.equal(await page.locator('#answer-form').count(), 1);
    await page.goto(url + '#/approve/factory-complete');
    await page.locator('#proto-cur').waitFor();
    assert.equal(await page.locator('#ask').isDisabled(), true);
    assert.equal(await page.locator('[data-approve-open]').isDisabled(), true);
    assert.equal(await page.locator('[data-changes-open]').isDisabled(), true);
    await page.goto(url + '#/jobs?pv=first');
    await page.locator('#proto-cur').waitFor();
    assert.doesNotMatch(await page.locator('#main').innerText(), /The hub does not answer\. The counts/);
    await page.goto(url + '#/health?pv=first');
    await page.locator('#proto-cur').waitFor();
    assert.doesNotMatch(await page.locator('#h-n').locator('..').innerText(), /Hub does not answer/);
    await page.goto(url + '#/efficiency?pv=first');
    await page.locator('#proto-cur').waitFor();
    assert.doesNotMatch(await page.locator('#main').innerText(), /GitHub could not be read/);
    await page.goto(url + '#/overview?pv=healthy');
    await page.locator('#proto-cur').waitFor();
    assert.match(await page.locator('[data-testid=three-speed]').innerText(), /4 min check, 12 min full CI\s*sample/);
    await page.goto(url + '#/efficiency?pv=healthy');
    await page.locator('#proto-cur').waitFor();
    assert.match(await page.locator('#h-sp').locator('..').innerText(), /4 min slowest 1 in 10 \(sample\)/);
    assert.doesNotMatch(await page.locator('#h-sp').locator('..').innerText(), /n = null runs/);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(url + '#/overview');
    await page.locator('#proto-cur').waitFor();
    await page.locator('.cols4 a.ci').first().click();
    assert.equal(await page.locator('#panel').isVisible(), true);
    await page.locator('#panel .ptop [data-panel-close]').click();
    assert.equal(await page.locator('#panel').isHidden(), true);
    await page.evaluate(() => document.fonts.ready);
    for (const width of [390, 1024, 1440, 1920]) {
      await page.setViewportSize({ width, height: 900 });
      for (const preview of previews) for (const route of routes) {
        const hash = `#/${route}${preview === 'real' ? '' : '?pv=' + preview}`;
        await page.evaluate((next) => new Promise((resolve) => {
          if (location.hash === next) return resolve();
          window.addEventListener('hashchange', resolve, { once: true });
          location.hash = next;
        }), hash);
        const [scroll, client] = await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.clientWidth]);
        assert.ok(scroll <= client, `${preview} ${route}: ${scroll} > ${client}`);
      }
    }
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
    await server.close();
  }
});
