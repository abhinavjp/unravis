import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
import { pathToFileURL } from 'node:url';
import { createBoardServer } from '../server.mjs';
import { partialFixtureSnapshot } from '../../../prototypes/gates/factory-board/built-fixtures.mjs';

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

test('live board sends planned requests and handles a stale snapshot', { skip: !browserAvailable && 'Playwright or Chromium is unavailable' }, async () => {
  const value = await partialFixtureSnapshot();
  value.sample = false;
  value.details.plan = [
    { id: 'judge', kind: 'claude', item: 'factory-complete', why: 'Review the work',
      requestTemplate: { kind: 'judge', promptRef: 'spec' } },
    { id: 'tool', kind: 'auto', item: 'factory-complete', why: 'Run the tool', command: { type: 'advance' } },
  ];
  const server = createBoardServer({ getSnapshot: () => value });
  const address = await server.listen();
  const browser = await engine.launch({ headless: true, executablePath: process.env.PW_CHROMIUM || undefined });
  const page = await browser.newPage();
  const errors = [], calls = [];
  page.on('pageerror', (error) => errors.push(error.message));
  let stale = false;
  await page.route('**/api/actions/**', async (route) => {
    const request = route.request(), body = request.postDataJSON();
    calls.push({ url: request.url(), body, headers: request.headers() });
    if (stale) return route.fulfill({ status: 409, json: { error: 'Stale revision' } });
    const isPreview = request.url().endsWith('/ask-preview');
    return route.fulfill({ status: 200, json: { snapshot: value, revision: 'e'.repeat(64),
      ...(isPreview ? { prompt: 'Exact server request', preview: 'd'.repeat(64) }
        : { result: 'queued', requestId: 'request' }), autonomyLevel: 1, startsWhen: 'autonomy level 2' } });
  });
  try {
    await page.goto(`http://127.0.0.1:${address.port}/#/overview`);
    await page.locator('[data-testid=state-line]').waitFor();
    assert.match(await page.locator('#banner').innerText(), /^Live, read /u);
    assert.equal(await page.locator('#proto').isVisible(), false);
    assert.doesNotMatch(await page.locator('#brand').innerText(), /prototype/iu);
    assert.equal(await page.locator('#ask').isDisabled(), false);
    await page.locator('#ask').click();
    await page.locator('[data-live-plan=judge]').click();
    assert.equal(await page.locator('#dr-prompt').inputValue(), 'Exact server request');
    await page.locator('[data-live-confirm=judge]').click();
    assert.match(await page.locator('[data-testid=action-status]').innerText(), /Queued.*dispatcher may cancel/u);
    assert.equal(calls.length, 2);
    assert.match(calls[0].headers['x-board-token'], /^[a-f0-9]{64}$/u);
    assert.match(calls[0].body.revision, /^[a-f0-9]{64}$/u);
    assert.equal(calls[1].body.revision, 'e'.repeat(64));
    assert.notEqual(calls[0].body.key, calls[1].body.key);
    await page.locator('[data-close]').first().click();
    stale = true;
    await page.locator('#ask').click();
    await page.locator('[data-live-plan=judge]').click();
    await page.locator('[data-testid=action-status]').waitFor();
    assert.equal(await page.locator('[data-testid=action-status]').innerText(), 'The board changed; look again');
    assert.equal(calls.length, 3);
    for (const width of [390, 1024, 1440, 1920]) {
      await page.setViewportSize({ width, height: 900 });
      const [scroll, client] = await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.clientWidth]);
      assert.ok(scroll <= client, `${scroll} > ${client}`);
    }
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
    await server.close();
  }
});
