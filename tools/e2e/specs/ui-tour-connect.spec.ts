// The Connect step of the Blackbox tour: Redis or MongoDB needs access, the status pop-up shows one spotlight on the card's button.
// Every scenario runs at 1440x900 and 390x844. The demo has no real Redis or Mongo, so the test answers (page.route), like ui-connect-redis.spec.ts and ui-connect-mongo.spec.ts:
//   MOCK: GET /api/blackbox and GET /api/blackbox/this-pc  the real answer with the Redis/Mongo part of "this PC" replaced by the state of the scenario
// The tour, the status pop-up, the cards and the saved memory (localStorage 'unravis.bbConnect.<id>') are the real ones.
import { test, expect, type Locator, type Page } from '../support/fixtures';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import type { ApiFn } from '../support/api';

test.use({ demoOptions: { cases: false } });
test.describe.configure({ timeout: 150_000 });
// The mocked list answer fetches the real one; a fetch still in flight when a test ends is not a failure of the test.
test.afterEach(async ({ page }) => { await page.unrouteAll({ behavior: 'ignoreErrors' }); });

const VPS = [{ width: 1440, height: 900 }, { width: 390, height: 844 }];
const NAME = 'web-a';
const SHOTS = join(__dirname, '..', 'report', 'ui-shots');

/** A full-page screenshot per theme, taken after every colour transition of the theme flip has ended. */
async function shot(page: Page, id: string) {
  mkdirSync(SHOTS, { recursive: true });
  const width = page.viewportSize()!.width;
  const before = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  for (const theme of ['dark', 'light']) {
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme);
    await page.evaluate(async () => {
      for (let i = 0; i < 120; i++) {
        await new Promise((r) => requestAnimationFrame(() => r(0)));
        if (document.getAnimations().length === 0) return;
      }
    });
    await page.waitForTimeout(150);
    await page.screenshot({ path: join(SHOTS, id + '-' + width + '-' + theme + '.png'), fullPage: true });
  }
  await page.evaluate((t) => (t === null ? document.documentElement.removeAttribute('data-theme') : document.documentElement.setAttribute('data-theme', t)), before);
}
const STORE = 'unravis.bbConnect.';
const CHARTS_STORE = 'unravis.bbCharts.';

const STATE = {
  redisNeeds: { redisState: 'password-needed', redisHasCredential: false, redisAclPossible: true, redisVersion: 7, redisShowScript: false, redisSay: '' },
  redisOk: { redisState: 'ok', redisHasCredential: true, redisAclPossible: true, redisVersion: 7, redisShowScript: false, redisSay: '' },
  mongoNeeds: { mongoState: 'credential-needed', mongoHasCredential: false, mongoVersion: 7, mongoShowScript: false, mongoWide: false, mongoSay: '' },
  mongoOk: { mongoState: 'ok', mongoHasCredential: true, mongoVersion: 7, mongoShowScript: false, mongoWide: false, mongoSay: '' }
};

/** Answers the two "this PC" reads from the real answer with `patch` merged in. Returns a setter for the next scenario. */
async function mockThisPc(page: Page, api: ApiFn, patch: Record<string, unknown>): Promise<(next: Record<string, unknown>) => void> {
  const base = (await api('GET', '/api/blackbox/this-pc')).json as any;
  let pc = patch;
  const merged = () => {
    const settings = { ...(base.settings ?? {}) };
    settings.redis = settings.redis ?? { port: 6379, profile: 'standard', slowlog: true, latency: true, clients: true };
    settings.mongo = settings.mongo ?? { port: 27017, ops: true, slow: true };
    return { ...base, settings, ...pc };
  };
  await page.route('**/api/blackbox', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const json = await res.json();
    json.thisPc = merged();
    await route.fulfill({ response: res, json });
  });
  await page.route('**/api/blackbox/this-pc', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    await route.fulfill({ json: merged() });
  });
  return (next) => { pc = next; };
}

const tourOf = (page: Page) => page.locator('section.tour-pop[role="dialog"]');
const countOf = (tour: Locator) => tour.getByText(/^\d+ of \d+$/);

async function openDrawer(page: Page): Promise<Locator> {
  const drawer = page.getByRole('dialog', { name: 'Blackbox', exact: true });
  if (!(await drawer.isVisible())) {
    const button = page.getByRole('button', { name: 'Blackbox', exact: true });
    if (await button.isVisible()) await button.click();
    else {
      await page.getByRole('button', { name: /^More(?! detail)/ }).first().click();
      await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
    }
  }
  await expect(drawer.getByRole('button', { name: 'Open status: ' + NAME, exact: true })).toBeVisible();
  return drawer;
}

/** Opens the status pop-up of this PC from the list, the way a person does. */
const statusOf = (page: Page) => page.getByRole('dialog', { name: NAME + ' This PC', exact: true });

async function openStatus(page: Page): Promise<Locator> {
  const drawer = await openDrawer(page);
  await drawer.getByRole('button', { name: 'Open status: ' + NAME, exact: true }).click();
  const status = statusOf(page);
  await expect(status).toBeVisible();
  return status;
}

async function closeStatus(page: Page) {
  await statusOf(page).getByRole('button', { name: 'Close', exact: true }).last().click();
  await expect(statusOf(page)).toHaveCount(0);
  await expect(page.getByRole('dialog', { name: 'Blackbox', exact: true })).toBeVisible();
}

async function recorderMore(page: Page) {
  const drawer = await openDrawer(page);
  const row = drawer.getByRole('listitem').filter({
    has: page.getByRole('button', { name: 'Open status: ' + NAME, exact: true })
  });
  const more = row.getByText('More about this recorder', { exact: true });
  if (!(await more.evaluate((summary) => (summary.parentElement as HTMLDetailsElement).open))) await more.click();
  return row;
}

/** A fresh page for one width: nothing remembered, the state of the scenario, the Blackbox loaded. */
async function fresh(page: Page, vp: { width: number; height: number }) {
  await page.setViewportSize(vp);
  await page.evaluate(() => localStorage.clear());
  await page.reload();
  await expect(page.getByRole('button', { name: /^(Blackbox|More)$/ }).first()).toBeVisible();
}

/** What the page remembers for the Connect step: the saved first-reading time per server, and how many records there are. */
const connectMemory = (page: Page) => page.evaluate((prefix) => {
  const out: Record<string, string | null> = {};
  for (let i = 0; i < localStorage.length; i++) {
    const k = localStorage.key(i)!;
    if (!k.startsWith(prefix)) continue;
    try { out[k.slice(prefix.length)] = JSON.parse(localStorage.getItem(k) ?? '{}')?.tourSeen?.recordingStart ?? null; } catch { out[k.slice(prefix.length)] = null; }
  }
  return out;
}, STORE);

/** The tour is on the Redis card's button: the lit ring sits over it. */
async function expectRingOver(page: Page, target: Locator) {
  const ring = page.locator('.tour-ring');
  await expect(ring).toBeVisible();
  const [r, t] = await Promise.all([ring.boundingBox(), target.boundingBox()]);
  expect(r && t, 'ring and button are on screen').toBeTruthy();
  expect(Math.abs(r!.x - (t!.x - 4)) <= 6 && Math.abs(r!.y - (t!.y - 4)) <= 6, 'the ring is over the card button').toBe(true);
}

const CONNECT_REDIS = { title: 'Connect Redis', body: 'Redis was found on this server and the recorder cannot read it yet. Press Save and check.' };

test('UIT-CTOUR-01: opening the status of a server whose Redis needs access starts the one Connect step by itself, Done remembers it, and it does not come back', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisNeeds, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    const status = await openStatus(page);
    const tour = tourOf(page);
    await expect(tour).toBeVisible();
    await expect(countOf(tour)).toHaveText('1 of 1');
    await expect(tour.getByRole('heading', { name: CONNECT_REDIS.title })).toBeVisible();
    await expect(tour.locator('p:not(.tour-sr)', { hasText: CONNECT_REDIS.body })).toBeVisible();
    await expect(tour.getByRole('button', { name: 'Done' })).toBeVisible();
    await expectRingOver(page, status.locator('[data-tour="connect-access"]'));
    await shot(page, 'ctour-01-redis-connect');
    expect(await connectMemory(page), 'nothing is remembered until it is finished').toEqual({});

    await tour.getByRole('button', { name: 'Done' }).click();
    await expect(tour).toHaveCount(0);
    // An automatic tour returns focus to the status overview heading.
    await expect(status.getByRole('heading', { level: 3 })).toBeFocused();
    const seen = await connectMemory(page);
    expect(Object.keys(seen), 'one record, for this server').toHaveLength(1);
    expect(Object.values(seen)[0]).toMatch(/^\d{4}-\d{2}-\d{2}T/);
    const chartsMemory = await page.evaluate((p) => Object.keys(localStorage).filter((k) => k.startsWith(p)), CHARTS_STORE);
    expect(chartsMemory, 'the charts tour memory is not touched').toEqual([]);

    await closeStatus(page);
    await openStatus(page);
    await page.waitForTimeout(400);
    await expect(tourOf(page), 'not again on a repeat visit').toHaveCount(0);
    await page.reload();
    await openStatus(page);
    await page.waitForTimeout(400);
    await expect(tourOf(page), 'still remembered after a reload').toHaveCount(0);
  }
});

test('UIT-CTOUR-02: Esc closes the Connect step for later: nothing is remembered and it comes back the next visit', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisNeeds, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    const status = await openStatus(page);
    await expect(tourOf(page)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    await expect(status, 'Esc closed the tour and nothing behind it').toBeVisible();
    await expect(status.getByRole('heading', { level: 3 })).toBeFocused();
    expect(await connectMemory(page)).toEqual({});
    await closeStatus(page);
    await openStatus(page);
    await expect(tourOf(page), 'it comes back').toBeVisible();
    await expect(countOf(tourOf(page))).toHaveText('1 of 1');
  }
});

test('UIT-CTOUR-03: the recorder tutorial button replays only the Connect step, even after it was seen, and regains focus', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisNeeds, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    const launcher = (await recorderMore(page)).getByRole('button', { name: 'Start the tutorial', exact: true });
    const status = statusOf(page);
    await launcher.click();
    await tourOf(page).getByRole('button', { name: 'Done' }).click();
    await expect(tourOf(page)).toHaveCount(0);
    expect(Object.keys(await connectMemory(page))).toHaveLength(1);

    await launcher.click();
    const tour = tourOf(page);
    await expect(tour).toBeVisible();
    await expect(countOf(tour)).toHaveText('1 of 1');
    await expect(tour.getByRole('heading', { name: CONNECT_REDIS.title })).toBeVisible();
    await expect(status.getByRole('heading', { name: 'Redis', exact: true })).toBeVisible();
    await tour.getByRole('button', { name: 'Done' }).click();
    await expect(tour).toHaveCount(0);
    await expect(status).toHaveCount(0);
    await expect(launcher).toBeFocused();

    await launcher.click();
    await expect(tourOf(page)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    await expect(status).toHaveCount(0);
    await expect(launcher, 'focus returns to the launcher after Esc too').toBeFocused();
  }
});

test('UIT-CTOUR-04: when MongoDB needs access and Redis is fine, the step is worded for MongoDB and points at its card button', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisOk, ...STATE.mongoNeeds });
  for (const vp of VPS) {
    await fresh(page, vp);
    const status = await openStatus(page);
    const tour = tourOf(page);
    await expect(tour.getByRole('heading', { name: 'Connect MongoDB' })).toBeVisible();
    await expect(tour.getByText(/^MongoDB was found on this server and the recorder cannot read it yet\. Press Save and check\.$/)).toBeVisible();
    await expectRingOver(page, status.locator('[data-tour="connect-access"]'));
    await shot(page, 'ctour-04-mongo-connect');
  }
});

test('UIT-CTOUR-05: nothing needs action: no step by itself, and the recorder tutorial button runs the full tour', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisOk, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    await openStatus(page);
    await page.waitForTimeout(500);
    await expect(tourOf(page), 'no tour by itself').toHaveCount(0);
    expect(await connectMemory(page)).toEqual({});
    await closeStatus(page);
    await (await recorderMore(page)).getByRole('button', { name: 'Start the tutorial', exact: true }).click();
    const tour = tourOf(page);
    await expect(tour).toBeVisible();
    const total = Number(((await countOf(tour).textContent()) ?? '').match(/of (\d+)/)![1]);
    expect(total, 'the full tour, not one step').toBeGreaterThan(1);
    // The first steps only: the later ones need a recording to chart, which this scenario does not serve.
    for (let i = 0; i < 3; i++) {
      await expect(tour.getByRole('heading', { name: /^Connect |needs a look$/ })).toHaveCount(0);
      await tour.getByRole('button', { name: 'Next' }).click();
      await expect(tour).toBeVisible();
    }
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
  }
});

test('UIT-CTOUR-06: the full tour from the Blackbox panel holds the Connect step right after "Check recording status" when Redis needs access', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisNeeds, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    const drawer = await openDrawer(page);
    await drawer.getByRole('button', { name: 'Start the tutorial', exact: true }).click();
    const tour = tourOf(page);
    await expect(tour).toBeVisible();
    const titles: string[] = [];
    for (let i = 0; i < 14; i++) {
      titles.push(((await tour.getByRole('heading').textContent()) ?? '').trim());
      const last = await tour.getByRole('button', { name: 'Done' }).isVisible();
      if (last) break;
      await tour.getByRole('button', { name: 'Next' }).click();
      await page.waitForTimeout(150);
    }
    const at = titles.indexOf('Check recording status');
    expect(at, 'the recording status step is in the tour: ' + titles.join(' | ')).toBeGreaterThanOrEqual(0);
    expect(titles[at + 1], titles.join(' | ')).toBe(CONNECT_REDIS.title);
    await tour.getByRole('button', { name: 'Done' }).click();
    await expect(tourOf(page)).toHaveCount(0);
    expect(Object.keys(await connectMemory(page)), 'finishing the full tour also marks the Connect step seen').toHaveLength(1);
  }
});

test('UIT-CTOUR-07: a Connect step is not started over the Redis pop-up, and no side scroll while it shows', async ({ page, api }) => {
  await mockThisPc(page, api, { ...STATE.redisNeeds, ...STATE.mongoOk });
  for (const vp of VPS) {
    await fresh(page, vp);
    const row = await recorderMore(page);
    await row.getByRole('button', { name: 'Start the tutorial', exact: true }).click();
    await expect(tourOf(page)).toBeVisible();
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    expect(wide, 'the page scrolls sideways').toBeLessThanOrEqual(0);
    await page.keyboard.press('Escape');
    await expect(tourOf(page)).toHaveCount(0);
    await expect(statusOf(page)).toHaveCount(0);
    await row.getByRole('button', { name: 'Connect', exact: true }).click();
    await expect(page.getByRole('dialog', { name: 'Connect Redis to the recorder', exact: true })).toBeVisible();
    await page.waitForTimeout(400);
    await expect(tourOf(page), 'no tour over the Connect pop-up').toHaveCount(0);
  }
});
