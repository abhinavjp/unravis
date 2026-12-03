// BBCHK-3, BBFLOW-1, BBFLOW-8, BBFLOW-13, BBFLOW-16, BBFLOW-17 and BBWHY-1: the fidelity pass against the approved prototype
// (web/prototype/blackbox-flow-real.html, tools/prototypes/fidelity-blackbox-flow.mjs). The screens the prototype shows that no spec looked at yet:
//   BBFLOW-17  The SQL Server figures step keeps the thirteen figures behind one fold, so the starting point is on screen first.
//   BBWHY-1    The status "Why you see this" line sits under the headline, before the Connections section it explains.
//   BBCHK-3    The Check box of the Redis step of the Place wizard, and a failed check read at phone width.
//   BBFLOW-8 / BBFLOW-13 / BBFLOW-1 / BBFLOW-16  The cards, Change, the name rule and the Zip screen again at 390 px, where the layout is narrower.
// Every test runs the two widths the owner uses: 1440 (desktop, wins when the two disagree) and 390 (phone).
// MOCK: GET /api/blackbox is passed through and changed (the demo has no failing database), POST /api/blackbox/check-connection is answered with the
// recorder's own sentences, and the zip test answers validate and pack as bb-flow-consistency.spec.ts does. Nothing is checked on a live SQL Server, Redis or MongoDB.
import { test, expect, type Page, type Locator } from '../support/fixtures';

const WIDTHS = [1440, 390] as const;
const pop = (page: Page) => page.locator('dialog.pop[open]');
const stepTitle = (page: Page) => pop(page).locator('h2').first();
type Json = any;

async function openDrawer(page: Page) {
  const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
  if (await direct.isVisible()) await direct.click();
  else {
    // Below 1100 px the header folds Blackbox into its More menu.
    await page.getByRole('button', { name: /^More/ }).first().click();
    await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
  }
  const dialog = page.getByRole('dialog', { name: 'Blackbox' });
  await expect(dialog.getByRole('button', { name: /^Open status: / }).first()).toBeVisible();
  return dialog;
}

async function openStatus(page: Page, name: string) {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Open status: ' + name }).click();
  const region = dialog.getByRole('region', { name });
  await expect(region).toBeVisible();
  const tour = page.locator('section.tour-pop[role="dialog"]');
  if (await tour.waitFor({ state: 'visible', timeout: 1500 }).then(() => true, () => false)) await tour.getByRole('button', { name: 'Skip tour' }).click();
  return region;
}

/** Opens the app at desktop size, so the sign-in launch works, then moves to the width under test and reloads into it. */
async function atWidth(page: Page, width: number) {
  await page.setViewportSize({ width, height: width < 600 ? 844 : 900 });
  await page.reload();
}

/** Passes GET /api/blackbox through and lets the test change the answer. */
async function mockList(page: Page, change: (json: Json) => void) {
  await page.route(/\/api\/blackbox(\/this-pc)?(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const json = await res.json();
    change(json);
    await route.fulfill({ response: res, json });
  });
}
const item = (json: Json, name: string) => (json.items ?? []).find((i: Json) => i.name === name);

/** The page and the pop-up do not scroll sideways. */
async function noSideScroll(page: Page, scope: Locator) {
  const over = await scope.evaluate((el) => el.scrollWidth - el.clientWidth);
  expect(over, 'the pop-up has no sideways scroll').toBeLessThanOrEqual(1);
  const body = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(body, 'the page has no sideways scroll').toBeLessThanOrEqual(1);
}

async function openPlace(page: Page) {
  const dialog = await openDrawer(page);
  await dialog.getByRole('button', { name: 'Place a Blackbox' }).click();
  await expect(stepTitle(page)).toHaveText('What do you call this Blackbox?');
  return dialog;
}
async function toAnotherServer(page: Page, name: string) {
  await pop(page).getByLabel('Name', { exact: true }).fill(name);
  await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  await expect(stepTitle(page)).toHaveText('Where should it run?');
  await page.getByText('On another server', { exact: true }).click();
}
async function nextUntil(page: Page, title: string) {
  for (let i = 0; i < 9 && (await stepTitle(page).innerText()) !== title; i++) {
    await pop(page).getByRole('button', { name: 'Next', exact: true }).click();
  }
  await expect(stepTitle(page)).toHaveText(title);
}

for (const w of WIDTHS) {
  test(`BBFLOW-17: the SQL figures sit behind one fold, closed at first, and the starting points stay on screen at ${w} px wide`, async ({ page }) => {
    await atWidth(page, w);
    await openPlace(page);
    await toAnotherServer(page, 'bb-fid-figures');
    await nextUntil(page, 'SQL Server figures');
    const fold = pop(page).locator('[data-sql-figures]');
    await expect(fold).toBeVisible();
    await expect(fold.locator(':scope > summary')).toHaveText(/^Show the \d+ figures that are read$/);
    await expect(fold).not.toHaveAttribute('open', '');
    await expect(fold.locator('.stats')).toBeHidden();
    // The one choice is already in view; nothing had to be opened to reach it.
    await expect(pop(page).getByRole('group', { name: 'Starting point' }).getByRole('radio')).toHaveCount(3);
    await expect(pop(page).getByRole('radio', { name: /^Standard/ })).toBeVisible();
    // Opening the fold lists the figures; closing it puts them away again.
    await fold.locator(':scope > summary').click();
    await expect(fold).toHaveAttribute('open', '');
    await expect(fold.locator('.stats')).toBeVisible();
    await noSideScroll(page, pop(page));
    await fold.locator(':scope > summary').click();
    await expect(fold.locator('.stats')).toBeHidden();
  });

  test(`BBWHY-1: the status Why line sits under the headline and above Connections, on this PC and on another server, at ${w} px wide`, async ({ page }) => {
    await atWidth(page, w);
    for (const [name, which, words] of [['web-a', 'this-pc', /this PC/i], ['web-b', 'other', /another server/i]] as const) {
      await atWidth(page, w);
      const region = await openStatus(page, name);
      const why = region.locator('[data-why][data-why-surface="status"]');
      await expect(why).toHaveCount(1);
      await expect(why).toContainText(words);
      await expect(why).toHaveAttribute('data-why', which === 'this-pc' ? 'this-pc' : 'another-server');
      const head = region.getByRole('heading', { name: 'Connections' });
      await expect(head).toBeVisible();
      const [a, b] = [await why.boundingBox(), await head.boundingBox()];
      expect(a && b && a.y + a.height <= b.y + 1, 'the Why line ends before the Connections heading starts').toBe(true);
      // Nothing about the cards repeats it: it is one line for the whole status screen.
      await expect(region.locator('[data-card] [data-why]')).toHaveCount(0);
      await noSideScroll(page, pop(page));
    }
  });

  test(`BBFLOW-8: another server's three cards, How to set it up and Copy the fix read whole at ${w} px wide`, async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await atWidth(page, w);
    const region = await openStatus(page, 'web-b');
    for (const id of ['sql', 'redis', 'mongo']) await expect(region.locator(`[data-card="${id}"]`)).toBeVisible();
    const sql = region.locator('[data-card="sql"]');
    await sql.getByRole('button', { name: 'How to set it up' }).click();
    const how = sql.locator('[data-help="sql"]');
    await expect(how).toContainText('An admin on that server does these steps');
    await how.getByRole('button', { name: 'Copy the fix' }).click();
    await expect(how.locator('[data-help-note="sql"]')).toContainText('Copied.');
    await noSideScroll(page, pop(page));
  });

  test(`BBFLOW-13: Change on the SQL Server card opens the step with today's values at ${w} px wide, and Close asks nothing`, async ({ page }) => {
    await mockList(page, (json) => {
      const pc = json.thisPc;
      pc.sqlInstalled = true; pc.sqlRunning = true;
      item(json, 'web-a').facts = { ...item(json, 'web-a').facts, sql: { enabled: true, state: 'on', lastOK: '2026-10-20T08:59:55Z' } };
      pc.settings = { ...pc.settings, sql: { profile: 'deep' }, redis: { profile: 'everything', port: 6380 } };
    });
    await atWidth(page, w);
    const region = await openStatus(page, 'web-a');
    await region.locator('[data-card-change="sql"]').click();
    const step = pop(page).locator('[data-change-step="sql"]');
    await expect(pop(page).getByRole('heading', { name: 'Change SQL Server' })).toBeVisible();
    await expect(step.getByRole('radio', { name: /^Deep/ })).toBeChecked();
    await expect(step.locator('[data-locked-why]')).toBeVisible();
    await expect(pop(page).last().locator('[data-why="this-pc"][data-why-surface="change"]')).toBeVisible();
    await expect(pop(page).locator('[data-change-save]')).toBeDisabled();
    await noSideScroll(page, pop(page).last());
    await pop(page).locator('[data-change-close]').click();
    await expect(page.locator('[data-change-step]')).toHaveCount(0);
  });

  test(`BBFLOW-1: the name rule message and the dashed offer read the same in the Place wizard at ${w} px wide`, async ({ page }) => {
    await atWidth(page, w);
    await openPlace(page);
    const name = pop(page).getByLabel('Name', { exact: true });
    await name.fill('bad name');
    await expect(pop(page).getByText('No spaces. Use a dash instead.')).toBeVisible();
    await expect(pop(page).getByText('Up to 63 characters. Letters, numbers and dashes. No spaces. Start with a letter or number.')).toBeVisible();
    await expect(pop(page).getByTestId('name-suggest')).toHaveText('Use bad-name?');
    await noSideScroll(page, pop(page));
    await pop(page).getByTestId('name-suggest').click();
    await expect(name).toHaveValue('bad-name');
    await expect(pop(page).getByText('No spaces. Use a dash instead.')).toHaveCount(0);
  });

  test(`BBFLOW-16: the Zip file built screen gives the four numbered steps at ${w} px wide`, async ({ page }) => {
    await page.route('**/api/blackbox/validate', (route) => route.fulfill({ status: 200, json: { ok: true } }));
    const EMPTY_ZIP = Buffer.from('504b0506000000000000000000000000000000000000', 'hex');
    await page.route('**/api/blackbox/pack', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback();
      await route.fulfill({ status: 200, headers: { 'Content-Type': 'application/zip', 'Content-Disposition': 'attachment; filename=unravis-blackbox-bb-fid-zip.zip', 'Content-Length': String(EMPTY_ZIP.length), 'Cache-Control': 'no-store' }, body: EMPTY_ZIP });
    });
    await atWidth(page, w);
    await openPlace(page);
    await toAnotherServer(page, 'bb-fid-zip');
    await nextUntil(page, 'Check it, then finish');
    await Promise.all([page.waitForEvent('download'), pop(page).getByRole('button', { name: 'Build the pack' }).click()]);
    await expect(stepTitle(page)).toHaveText('Zip file built');
    const steps = pop(page).locator('ol.steps > li');
    await expect(steps).toHaveCount(4);
    await expect(steps.nth(3)).toContainText('The install prints the read key once, on that server.');
    await noSideScroll(page, pop(page));
  });

  test(`BBCHK-3: the Check box of the Redis step asks the address and password typed there, shows the plain answer, and keeps the password out of the page at ${w} px wide`, async ({ page }) => {
    const asked: Json[] = [];
    await page.route('**/api/blackbox/check-connection', async (route) => {
      const body = route.request().postDataJSON();
      asked.push(body);
      await route.fulfill({
        status: 200, contentType: 'application/json',
        body: JSON.stringify({ kind: body.kind, tookMs: 300, ok: false, reasonCode: 'login_refused', plain: 'Redis was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired.', nextStep: { label: 'Enter the password again', action: 'open-wizard-login' } })
      });
    });
    await atWidth(page, w);
    await openPlace(page);
    await toAnotherServer(page, 'bb-fid-redis');
    await nextUntil(page, 'Redis');
    const box = pop(page).locator('[data-check="redis"][data-check-scope="wizard"]');
    await expect(box.getByRole('heading', { name: 'Check connection' })).toBeVisible();
    await expect(box).toContainText('Optional. This PC tries the address and password now. Read-only. Nothing is saved. Nothing is checked on its own.');
    // Nothing is asked until the button is pressed.
    expect(asked).toHaveLength(0);
    await box.getByLabel('Server', { exact: true }).fill('10.0.0.7');
    await box.getByLabel('Redis password').fill('typed-for-one-check');
    await box.getByRole('button', { name: /^Check connection/ }).click();
    await expect(box.locator('[data-check-state]').first()).toHaveText('✕Failed');
    await expect(box.locator('[data-check-sentence]')).toContainText('Wrong password.');
    expect(asked).toHaveLength(1);
    expect(asked[0].kind).toBe('redis');
    // The password was for this one call: the box is empty again and the text is nowhere on the page.
    await expect(box.getByLabel('Redis password')).toHaveValue('');
    expect(await page.content()).not.toContain('typed-for-one-check');
    await noSideScroll(page, pop(page));
  });

  test(`BBCHK-3: a failed SQL Server check on this PC reads whole, with its Fix line and What was checked, at ${w} px wide`, async ({ page }) => {
    await mockList(page, (json) => { if (json.thisPc) json.thisPc.sqlInstalled = true; else if ('installed' in json) json.sqlInstalled = true; });
    await page.route('**/api/blackbox/check-connection', (route) => route.fulfill({
      status: 200, contentType: 'application/json',
      body: JSON.stringify({ kind: 'sql', tookMs: 200, ok: false, reasonCode: 'permission_missing', plain: 'The sign-in works, but this login is missing a right the Blackbox needs to read. A server admin has to grant it.', nextStep: { label: 'Copy the fix for the server admin', action: 'copy-fix-script' } })
    }));
    await atWidth(page, w);
    const region = await openStatus(page, 'web-a');
    const sql = region.locator('[data-check="sql"]');
    await sql.getByRole('button', { name: /^Check connection/ }).click();
    await expect(sql.locator('[data-check-state]').first()).toHaveText('✕Failed');
    await expect(sql.locator('[data-check-sentence]')).toContainText('Access not granted.');
    await expect(sql.locator('[data-check-fix]')).toBeVisible();
    await sql.getByRole('button', { name: 'What was checked' }).click();
    await expect(sql).toContainText('A right is missing. Nothing was changed.');
    await noSideScroll(page, pop(page));
  });
}
